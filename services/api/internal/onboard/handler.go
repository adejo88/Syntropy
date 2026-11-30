package onboard

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/auth"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
	"github.com/salanium/syntropy/services/api/internal/ratelimit"
)

var createLimit = ratelimit.New(10, time.Hour)

// Handler serves onboarding routes.
//
// allowSignup is the SYNTROPY_ALLOW_SIGNUP policy read at startup. When it is
// false cmd/api does not mount create/retry/get at all (404, not 403), so the
// only thing left here is telling the web bundle which page to render.
type Handler struct {
	svc               *Service
	allowSignup       bool
	allowRegistration bool
}

// NewHandler constructs onboard Handler.
func NewHandler(svc *Service, allowSignup bool) *Handler {
	return &Handler{svc: svc, allowSignup: allowSignup}
}

// WithRegistration records SYNTROPY_ALLOW_REGISTRATION for SignupState.
func (h *Handler) WithRegistration(on bool) *Handler {
	h.allowRegistration = on
	return h
}

// SignupEnabled reports whether the public self-serve routes should be mounted.
func (h *Handler) SignupEnabled() bool { return h.allowSignup }

// SignupState handles GET /v1/onboarding/signup-state (public, always mounted):
// which of the /get-started flows the deployment offers, so the page renders
// "request access" instead of a form that would 404 on submit. activation stays
// true: code redemption is the production onboarding path on locked hosts.
func (h *Handler) SignupState(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{
		"signup_enabled":       h.allowSignup,
		"activation_enabled":   true,
		"registration_enabled": h.allowRegistration,
	})
}

// ListPlans handles GET /v1/onboarding/plans (public, always mounted).
func (h *Handler) ListPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.svc.ListPlans(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Could not load plans")
		return
	}
	if plans == nil {
		plans = []Plan{}
	}
	httpx.WriteJSON(w, http.StatusOK, plans)
}

// CreateOrganization handles POST /v1/onboarding/organizations (public).
func (h *Handler) CreateOrganization(w http.ResponseWriter, r *http.Request) {
	// A2: this call mints an org, an owner, a sealed RADIUS secret and a network
	// profile from an unauthenticated request, and nothing throttled it — unlike
	// /auth/login (20/min) and /portal/redeem (two layers). Creating a tenant is a
	// rare human event, so a per-hour IP budget is generous enough to never
	// reject a real signup while still making a spray expensive.
	if !createLimit.Allow("ip:" + httpx.ClientIP(r)) {
		httpx.WriteError(w, http.StatusTooManyRequests, "ONBOARD_THROTTLED", "Too many organizations created from here. Try again later.")
		return
	}
	var req CreateRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ONBOARD_INVALID_REQUEST", "invalid json")
		return
	}
	out, err := h.svc.CreateOrganization(r.Context(), req)
	if err != nil {
		writeOnboardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, out)
}

// jobCapability pulls the provisioning capability out of the request. Header
// first so the token does not land in access logs on every 1.5 s poll; the
// query form is kept because /complete has always accepted it.
func jobCapability(r *http.Request) string {
	if t := strings.TrimSpace(r.Header.Get("X-Onboarding-Token")); t != "" {
		return t
	}
	return r.URL.Query().Get("complete_token")
}

// GetJob handles GET /v1/onboarding/jobs/{jobId} (capability-gated).
func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "jobId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ONBOARD_INVALID_REQUEST", "invalid job id")
		return
	}
	orgID, err := h.svc.VerifyJobCapability(r.Context(), id, jobCapability(r))
	if err != nil {
		writeOnboardErr(w, err)
		return
	}
	ctx := auth.WithResolvedOrg(r.Context(), orgID)
	job, err := h.svc.GetJob(ctx, id)
	if err != nil {
		writeOnboardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// RetryJob handles POST /v1/onboarding/jobs/{jobId}/retry (capability-gated:
// retry rewrites org network inventory, so an id seen in a screenshot is not
// enough to trigger it).
func (h *Handler) RetryJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "jobId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ONBOARD_INVALID_REQUEST", "invalid job id")
		return
	}
	orgID, err := h.svc.VerifyJobCapability(r.Context(), id, jobCapability(r))
	if err != nil {
		writeOnboardErr(w, err)
		return
	}
	ctx := auth.WithResolvedOrg(r.Context(), orgID)
	job, err := h.svc.RetryJob(ctx, id)
	if err != nil {
		writeOnboardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// Complete handles POST /v1/onboarding/jobs/{jobId}/complete — issues session when ready.
func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "jobId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ONBOARD_INVALID_REQUEST", "invalid job id")
		return
	}
	var req struct {
		CompleteToken string `json:"complete_token"`
	}
	_ = httpx.DecodeJSON(r, &req)
	if req.CompleteToken == "" {
		req.CompleteToken = r.URL.Query().Get("complete_token")
	}
	orgID, err := h.svc.VerifyJobCapability(r.Context(), id, req.CompleteToken)
	if err != nil {
		writeOnboardErr(w, err)
		return
	}
	ctx := auth.WithResolvedOrg(r.Context(), orgID)
	pair, err := h.svc.CompleteTokens(ctx, id, req.CompleteToken)
	if err != nil {
		writeOnboardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"access_token":  pair.AccessToken,
		"token_type":    "Bearer",
		"expires_in":    pair.ExpiresIn,
		"refresh_token": pair.RefreshToken,
		"member":        pair.Member,
	})
}

// GetNetworkProfile handles GET /v1/orgs/me/network-profile (auth).
func (h *Handler) GetNetworkProfile(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	p, err := h.svc.GetNetworkProfile(r.Context(), c.OrgID)
	if err != nil {
		writeOnboardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func writeOnboardErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "ONBOARD_NOT_FOUND", "Not found")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "ONBOARD_CONFLICT", "Email or organization already exists")
	case errors.Is(err, ErrInvalidInput):
		httpx.WriteError(w, http.StatusBadRequest, "ONBOARD_INVALID_REQUEST", err.Error())
	case errors.Is(err, ErrNotReady):
		httpx.WriteError(w, http.StatusConflict, "ONBOARD_NOT_READY", "Provisioning is not complete yet")
	case errors.Is(err, ErrUsed):
		httpx.WriteError(w, http.StatusConflict, "ONBOARD_ALREADY_COMPLETED", "Sign in with your password")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Onboarding failed")
	}
}
