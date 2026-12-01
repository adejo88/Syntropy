package fleet

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/platform/httpx"
	"github.com/salanium/syntropy/services/api/internal/platform/middleware"
)

// GetStage2Wizard handles GET /v1/routers/{routerId}/stage2.
func (h *Handler) GetStage2Wizard(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	out, err := h.svc.GetStage2Wizard(r.Context(), c.OrgID, id)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// PutStage2Spec handles PUT /v1/routers/{routerId}/stage2/spec.
func (h *Handler) PutStage2Spec(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	var spec Stage2Spec
	if err := httpx.DecodeJSON(r, &spec); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
		return
	}
	out, err := h.svc.SaveStage2Spec(r.Context(), c.OrgID, id, spec)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// PreviewStage2 handles POST /v1/routers/{routerId}/stage2/preview.
func (h *Handler) PreviewStage2(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	incoming, err := decodeOptionalSpec(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
		return
	}
	out, err := h.svc.PreviewStage2Spec(r.Context(), c.OrgID, id, incoming)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// ApplyStage2 handles POST /v1/routers/{routerId}/stage2/apply.
// Query dry_run=1 (or JSON {"dry_run":true}) returns the plan without pushing.
func (h *Handler) ApplyStage2Handler(w http.ResponseWriter, r *http.Request) {
	c, ok := middleware.Principal(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "AUTH_UNAUTHORIZED", "Authentication required")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "routerId"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid router id")
		return
	}
	var body struct {
		Spec   *Stage2Spec `json:"spec"`
		DryRun bool        `json:"dry_run"`
		Stage2Spec
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &body); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "FLEET_INVALID_REQUEST", "invalid json")
			return
		}
	}
	dry := body.DryRun || strings.EqualFold(r.URL.Query().Get("dry_run"), "1") || strings.EqualFold(r.URL.Query().Get("dry_run"), "true")
	incoming := body.Spec
	if incoming == nil && (body.WANInterface != "" || len(body.Services) > 0) {
		cp := body.Stage2Spec
		incoming = &cp
	}
	out, err := h.svc.RequestStage2Apply(r.Context(), c.OrgID, id, incoming, dry, c.Role)
	if err != nil {
		writeFleetErr(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func decodeOptionalSpec(r *http.Request) (*Stage2Spec, error) {
	if r.Body == nil || r.ContentLength == 0 {
		return nil, nil
	}
	var wrapper struct {
		Spec *Stage2Spec `json:"spec"`
		Stage2Spec
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&wrapper); err != nil {
		return nil, err
	}
	if wrapper.Spec != nil {
		return wrapper.Spec, nil
	}
	if wrapper.WANInterface != "" || len(wrapper.Services) > 0 || wrapper.Identity != "" {
		cp := wrapper.Stage2Spec
		return &cp, nil
	}
	return nil, nil
}

func writeStage2Validation(w http.ResponseWriter, err error) bool {
	var ve *SpecValidationError
	if !errors.As(err, &ve) {
		return false
	}
	httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{
		"error":  map[string]any{"code": "FLEET_INVALID_REQUEST", "message": ve.Error()},
		"issues": ve.Issues,
	})
	return true
}
