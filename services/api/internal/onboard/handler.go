package onboard

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// Handler serves onboarding routes.
type Handler struct{ svc *Service }

// NewHandler constructs onboard Handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// CreateOrganization handles POST /v1/onboarding/organizations (public).
func (h *Handler) CreateOrganization(w http.ResponseWriter, r *http.Request) {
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

// GetJob handles GET /v1/onboarding/jobs/{jobId} (public — job id is unguessable UUID).
func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "jobId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ONBOARD_INVALID_REQUEST", "invalid job id")
		return
	}
	job, err := h.svc.GetJob(r.Context(), id)
	if err != nil {
		writeOnboardErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, job)
}

// RetryJob handles POST /v1/onboarding/jobs/{jobId}/retry.
func (h *Handler) RetryJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "jobId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "ONBOARD_INVALID_REQUEST", "invalid job id")
		return
	}
	job, err := h.svc.RetryJob(r.Context(), id)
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
	pair, err := h.svc.CompleteTokens(r.Context(), id, req.CompleteToken)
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
