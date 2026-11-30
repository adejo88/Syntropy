package registration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

// MaxBodyBytes caps the public request bodies.
const MaxBodyBytes = 16 << 10

// Process-local limits (one API process on this VPS, like ratelimit/public.go).
var (
	submitIP     = ratelimit.New(5, time.Hour)
	submitIPDay  = ratelimit.New(20, 24*time.Hour)
	submitEmail  = ratelimit.New(3, 24*time.Hour)
	submitGlobal = ratelimit.New(300, time.Hour)
	verifyIP     = ratelimit.New(20, time.Hour)
	configIP     = ratelimit.New(120, time.Hour)
)

// GenericAccepted is the one answer every accepted-looking submission gets:
// new, duplicate, existing account, honeypot, per-email throttle.
const GenericAccepted = "Thanks. If the details are valid, we'll be in touch at the email address you gave."

// Options configures the public handler.
type Options struct {
	// TurnstileSiteKey is public and sent to the browser; Human verifies.
	TurnstileSiteKey string
	Human            HumanCheck
	PrivacyURL       string
	TermsURL         string
	// Now is a test seam.
	Now func() time.Time
}

// Handler serves /v1/public/registrations*.
type Handler struct {
	store  Store
	email  bool
	form   *FormSigner
	ipKey  []byte
	opts   Options
	logger *slog.Logger
}

// NewHandler wires the handler. secret is a server secret used only to derive
// the form-token key and the IP-hash salt.
func NewHandler(store Store, emailEnabled bool, secret []byte, opts Options) *Handler {
	f := NewFormSigner(secret)
	if opts.Now != nil {
		f.now = opts.Now
	}
	if opts.PrivacyURL == "" {
		opts.PrivacyURL = "/privacy"
	}
	return &Handler{
		store:  store,
		email:  emailEnabled,
		form:   f,
		ipKey:  derive("syntropy-registration-ip-v1", secret),
		opts:   opts,
		logger: slog.Default().With("component", "registration"),
	}
}

func (h *Handler) ipHash(ip string) []byte {
	if ip == "" {
		return nil
	}
	m := hmac.New(sha256.New, h.ipKey)
	m.Write([]byte(ip))
	return m.Sum(nil)
}

func emailKey(email string) string {
	sum := sha256.Sum256([]byte(email))
	return "email:" + string(sum[:12])
}

// Config handles GET /v1/public/registrations/config: a fresh form token and
// what the form needs to render.
func (h *Handler) Config(w http.ResponseWriter, r *http.Request) {
	if !configIP.Allow("ip:" + httpx.ClientIP(r)) {
		tooMany(w)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"form_token":         h.form.Issue(),
		"email_verification": h.email,
		"turnstile_site_key": h.opts.TurnstileSiteKey,
		"privacy_url":        h.opts.PrivacyURL,
		"terms_url":          h.opts.TermsURL,
		"consent_version":    ConsentVersion,
		"min_fill_seconds":   int(MinFillTime.Seconds()),
		"options": map[string]any{
			"states":         NigeriaStates,
			"business_types": BusinessTypes,
			"sites":          SiteBuckets,
			"routers":        RouterBuckets,
			"heard_from":     HeardFrom,
		},
	})
}

func tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "3600")
	httpx.WriteError(w, http.StatusTooManyRequests, "REGISTRATION_THROTTLED", "Too many attempts from this network. Try again in an hour.")
}

func (h *Handler) accepted(w http.ResponseWriter) {
	next := "review"
	if h.email {
		next = "verify_email"
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"ok": true, "next": next, "message": GenericAccepted})
}

// Submit handles POST /v1/public/registrations.
func (h *Handler) Submit(w http.ResponseWriter, r *http.Request) {
	ip := httpx.ClientIP(r)
	if !submitGlobal.Allow("all") || !submitIP.Allow("ip:"+ip) || !submitIPDay.Allow("ip:"+ip) {
		h.logger.Warn("registration throttled", "reason", "ip_or_global")
		tooMany(w)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	var in Input
	if err := httpx.DecodeJSON(r, &in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "REGISTRATION_TOO_LARGE", "The form is too large.")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "REGISTRATION_INVALID_REQUEST", "invalid json")
		return
	}
	// Honeypot: a person never fills it. Same answer as success, nothing stored.
	if strings.TrimSpace(in.Website) != "" {
		h.logger.Info("registration dropped", "reason", "honeypot")
		h.accepted(w)
		return
	}
	switch err := h.form.Check(in.FormToken); {
	case errors.Is(err, ErrFormTooFast):
		h.logger.Info("registration dropped", "reason", "time_trap")
		h.accepted(w)
		return
	case err != nil:
		httpx.WriteError(w, http.StatusBadRequest, "REGISTRATION_FORM_EXPIRED", "This form has expired. Reload the page and try again.")
		return
	}
	app, fieldErrs := Validate(in)
	if len(fieldErrs) > 0 {
		details := make(map[string]any, len(fieldErrs))
		for k, v := range fieldErrs {
			details[k] = v
		}
		httpx.WriteErrorDetails(w, http.StatusUnprocessableEntity, "REGISTRATION_INVALID", "Check the highlighted fields.", map[string]any{"fields": details})
		return
	}
	if h.opts.Human != nil && !h.opts.Human.Verify(r.Context(), in.TurnstileToken, ip) {
		httpx.WriteError(w, http.StatusBadRequest, "REGISTRATION_CHALLENGE_FAILED", "We couldn't confirm you're a person. Complete the check and try again.")
		return
	}
	// Per-address budget: past it, stay silent rather than reveal anything.
	if !submitEmail.Allow(emailKey(app.Email)) {
		h.logger.Info("registration dropped", "reason", "email_budget")
		h.accepted(w)
		return
	}
	outcome, err := h.store.Submit(r.Context(), app, h.ipHash(ip))
	if err != nil {
		h.logger.Error("registration submit failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "We couldn't save your application. Try again shortly.")
		return
	}
	h.logger.Info("registration submitted", "outcome", outcome)
	h.accepted(w)
}

// Verify handles POST /v1/public/registrations/verify.
func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	if !verifyIP.Allow("ip:" + httpx.ClientIP(r)) {
		tooMany(w)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var body struct {
		Token string `json:"token"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "REGISTRATION_INVALID_REQUEST", "invalid json")
		return
	}
	if err := h.store.Verify(r.Context(), body.Token); err != nil {
		if errors.Is(err, ErrInvalidToken) {
			httpx.WriteError(w, http.StatusBadRequest, "REGISTRATION_LINK_INVALID", "This link is invalid, has expired, or was already used.")
			return
		}
		h.logger.Error("registration verify failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "We couldn't confirm your email. Try again shortly.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// PurgeLoop applies the retention rules from 000082 every interval.
func PurgeLoop(ctx context.Context, run func(context.Context) (int, error), interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if n, err := run(ctx); err != nil && ctx.Err() == nil {
			slog.Error("registration retention failed", "err", err)
		} else if n > 0 {
			slog.Info("registration retention", "rows", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Purge runs one retention pass.
func (s *Service) Purge(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT syntropy_registration_purge()`).Scan(&n)
	return n, err
}
