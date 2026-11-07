package customeraccounts

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/customeraccess"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
)

const sessionCookie = "__Host-syntropy_customer"
const challengeCookie = "__Host-syntropy_customer_csrf"

type Handler struct {
	svc            *Service
	origin         string
	trustedProxies []netip.Prefix
}

func NewHandler(s *Service, portalBase string) *Handler {
	u, _ := url.Parse(portalBase)
	origin := ""
	if u != nil {
		origin = u.Scheme + "://" + u.Host
	}
	return &Handler{svc: s, origin: origin}
}
func cookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Cookie")
	w.Header().Set("Referrer-Policy", "no-referrer")
}
func (h *Handler) validMutation(r *http.Request, expected string) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json" && expected != "" && r.Header.Get("Origin") == h.origin && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Customer-CSRF")), []byte(expected)) == 1
}

// Optional authenticates every supplied cookie, including legacy portal routes.
// A stale, wrong-tenant or invalid cookie must never silently become a guest.
func (h *Handler) Optional(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/v1/portal/") && !strings.HasPrefix(r.URL.Path, "/v1/captive/") {
			next.ServeHTTP(w, r)
			return
		}
		noStore(w)
		c, err := r.Cookie(sessionCookie)
		if errors.Is(err, http.ErrNoCookie) {
			next.ServeHTTP(w, r)
			return
		}
		if err != nil {
			writeError(w, errCredentials)
			return
		}
		p, err := h.svc.session(r.Context(), c.Value)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, errCredentials) {
				cookie(w, sessionCookie, "", -1)
				writeError(w, errCredentials)
			} else {
				writeError(w, err)
			}
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" && !h.validMutation(r, csrf(c.Value)) {
			httpx.WriteError(w, 403, "CUSTOMER_CSRF", "Refresh this page before trying again")
			return
		}
		ctx := auth.WithResolvedOrg(r.Context(), p.OrgID)
		next.ServeHTTP(w, r.WithContext(customeraccess.WithPrincipal(ctx, p)))
	})
}
func (h *Handler) Routes(r chi.Router) {
	r.Get("/portal/account-session", h.sessionContext)
	r.Post("/portal/account-session/logout", h.change)
	r.Route("/portal/{routerSlug}/account", func(r chi.Router) {
		r.Get("/auth-context", h.authContext)
		r.Post("/register", h.authenticate)
		r.Post("/login", h.authenticate)
		r.Post("/recovery/complete", h.completeRecovery)
		r.Group(func(r chi.Router) {
			r.Use(h.required)
			r.Get("/me", h.me)
			r.Get("/entitlements", h.entitlements)
			r.Get("/orders", h.orders)
			r.Post("/entitlements/{entitlementId}/connect", h.connect)
			r.Post("/claims", h.claim)
			r.Get("/sessions", h.sessions)
			r.Delete("/sessions/{sessionId}", h.change)
			r.Post("/logout", h.change)
			r.Post("/logout-all", h.change)
			r.Post("/password", h.change)
			r.Post("/reauth", h.change)
			r.Post("/closure", h.change)
			r.Get("/export", h.export)
		})
	})
}
func (h *Handler) required(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := customeraccess.From(r.Context())
		if !ok {
			writeError(w, errCredentials)
			return
		}
		org, _, _, err := h.svc.router(r.Context(), chi.URLParam(r, "routerSlug"))
		if err != nil {
			writeError(w, err)
			return
		}
		if org != p.OrgID {
			writeError(w, customeraccess.ErrDenied)
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithResolvedOrg(r.Context(), org)))
	})
}
func (h *Handler) authContext(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	org, _, canonical, err := h.svc.router(r.Context(), chi.URLParam(r, "routerSlug"))
	if err != nil {
		writeError(w, err)
		return
	}
	r = r.WithContext(auth.WithResolvedOrg(r.Context(), org))
	register, buy, err := h.svc.settings(r.Context(), org)
	if err != nil {
		writeError(w, err)
		return
	}
	p, ok := customeraccess.From(r.Context())
	if ok && p.OrgID != org {
		writeError(w, customeraccess.ErrDenied)
		return
	}
	var challenge string
	if c, e := r.Cookie(sessionCookie); e == nil && ok {
		challenge = csrf(c.Value)
	} else {
		c, e := r.Cookie(challengeCookie)
		if e == nil && len(c.Value) == 43 {
			challenge = c.Value
		} else {
			challenge, err = token()
			if err != nil {
				writeError(w, err)
				return
			}
			cookie(w, challengeCookie, challenge, 3600)
		}
	}
	httpx.WriteJSON(w, 200, map[string]any{"authenticated": ok, "csrf_token": challenge, "registration_enabled": register, "purchases_enabled": buy, "router_slug": canonical})
}
func (h *Handler) authenticate(w http.ResponseWriter, r *http.Request) {
	if _, ok := customeraccess.From(r.Context()); ok {
		httpx.WriteError(w, 409, "CUSTOMER_ALREADY_SIGNED_IN", "Sign out before switching accounts")
		return
	}
	c, err := r.Cookie(challengeCookie)
	if err != nil || !h.validMutation(r, c.Value) {
		httpx.WriteError(w, 403, "CUSTOMER_CSRF", "Refresh this page before trying again")
		return
	}
	var in struct {
		Phone    string `json:"phone"`
		Password string `json:"password"`
	}
	if err = decode(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	org, _, _, err := h.svc.router(r.Context(), chi.URLParam(r, "routerSlug"))
	if err != nil {
		writeError(w, err)
		return
	}
	ctx := auth.WithResolvedOrg(r.Context(), org)
	// Forwarding headers are considered only behind an explicit proxy allowlist.
	ip := h.clientIP(r)
	raw, _, err := h.svc.authenticate(ctx, org, in.Phone, in.Password, r.UserAgent(), ip, strings.HasSuffix(r.URL.Path, "/register"))
	if err != nil {
		writeError(w, err)
		return
	}
	cookie(w, sessionCookie, raw, 30*24*3600)
	cookie(w, challengeCookie, "", -1)
	httpx.WriteJSON(w, 200, map[string]any{"authenticated": true, "csrf_token": csrf(raw)})
}
func (h *Handler) change(w http.ResponseWriter, r *http.Request) {
	p, _ := customeraccess.From(r.Context())
	var in struct {
		Current string `json:"current_password"`
		Next    string `json:"new_password"`
	}
	if err := decode(w, r, &in); err != nil {
		writeError(w, err)
		return
	}
	action := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	var target uuid.UUID
	switch action {
	case "logout-all":
		action = "logout_all"
	case "closure":
		action = "close"
	}
	if id := chi.URLParam(r, "sessionId"); id != "" {
		var err error
		target, err = uuid.Parse(id)
		if err != nil {
			httpx.WriteError(w, 400, "INVALID_ID", "Invalid session")
			return
		}
		action = "revoke_session"
	}
	if err := h.svc.secureChange(r.Context(), p, action, in.Current, in.Next, target); err != nil {
		writeError(w, err)
		return
	}
	if action == "logout" || action == "logout_all" || action == "password" || action == "close" || target == p.SessionID {
		cookie(w, sessionCookie, "", -1)
	}
	httpx.WriteJSON(w, 200, map[string]bool{"ok": true})
}
func decode(w http.ResponseWriter, r *http.Request, out any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return errConflict
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errConflict
	}
	return nil
}
func writeError(w http.ResponseWriter, err error) {
	status, code, msg := 500, "CUSTOMER_UNAVAILABLE", "Account service is unavailable. Please try again"
	switch {
	case errors.Is(err, errCredentials):
		status, code, msg = 401, "CUSTOMER_AUTH_REQUIRED", errCredentials.Error()
	case errors.Is(err, customeraccess.ErrDenied):
		status, code, msg = 403, "CUSTOMER_ACCESS_DENIED", "Sign in to the account that owns this purchase"
	case errors.Is(err, errPassword):
		status, code, msg = 400, "CUSTOMER_PASSWORD", err.Error()
	case errors.Is(err, errLimited):
		status, code, msg = 429, "CUSTOMER_RATE_LIMIT", err.Error()
		w.Header().Set("Retry-After", "900")
	case errors.Is(err, errUnavailable):
		status, code, msg = 403, "CUSTOMER_DISABLED", err.Error()
	case errors.Is(err, errConflict), errors.Is(err, errReauth), errors.Is(err, errActionRequired):
		status, code, msg = 409, "CUSTOMER_ACTION_REQUIRED", err.Error()
	case errors.Is(err, errHotspotNotFound):
		status, code, msg = 404, "HOTSPOT_NOT_FOUND", errHotspotNotFound.Error()
	case errors.Is(err, pgx.ErrNoRows):
		status, code, msg = 404, "CUSTOMER_NOT_FOUND", "Account resource not found"
	}
	httpx.WriteError(w, status, code, msg)
}

func (h *Handler) sessionContext(w http.ResponseWriter, r *http.Request) {
	noStore(w)
	_, ok := customeraccess.From(r.Context())
	token := ""
	if c, err := r.Cookie(sessionCookie); err == nil && ok {
		token = csrf(c.Value)
	}
	httpx.WriteJSON(w, 200, map[string]any{"authenticated": ok, "csrf_token": token})
}

// WritePublicError lets legacy portal handlers preserve account error semantics.
func WritePublicError(w http.ResponseWriter, err error) bool {
	if errors.Is(err, customeraccess.ErrDenied) || errors.Is(err, errUnavailable) {
		writeError(w, err)
		return true
	}
	return false
}
