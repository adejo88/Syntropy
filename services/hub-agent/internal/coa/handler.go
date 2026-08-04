package coa

import (
	"encoding/json"
	"net/http"
	"time"
)

// Handler stubs CoA/DM egress over WG (real UDP in later lab PR).
type Handler struct{}

// NewHandler constructs CoA handler.
func NewHandler() *Handler { return &Handler{} }

type coaRequest struct {
	TargetIP      string            `json:"target_ip"`
	NasIdentifier string            `json:"nas_identifier"`
	AcctSessionID string            `json:"acct_session_id"`
	Username      string            `json:"username"`
	Action        string            `json:"action"` // disconnect | upgrade
	Attributes    map[string]string `json:"attributes"`
}

type coaResponse struct {
	Accepted  bool   `json:"accepted"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	LatencyMS int64  `json:"latency_ms"`
}

// Post POST /internal/v1/coa
func (h *Handler) Post(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var req coaRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, coaResponse{Accepted: false, Code: "INVALID_REQUEST", Message: "invalid json"})
		return
	}
	if req.TargetIP == "" || req.Action == "" {
		writeJSON(w, http.StatusBadRequest, coaResponse{Accepted: false, Code: "INVALID_REQUEST", Message: "target_ip and action required"})
		return
	}
	// Phase 0.5 stub: acknowledge structure without UDP CoA.
	// Lab without root/WG: return timeout-like structure when action is disconnect without session.
	if req.AcctSessionID == "" && req.Action == "disconnect" {
		writeJSON(w, http.StatusOK, coaResponse{
			Accepted:  false,
			Code:      "COA_TIMEOUT",
			Message:   "stub: no acct_session_id; would timeout waiting for CoA ACK",
			LatencyMS: time.Since(start).Milliseconds(),
		})
		return
	}
	writeJSON(w, http.StatusOK, coaResponse{
		Accepted:  true,
		Code:      "COA_ACK_STUB",
		Message:   "stub accepted (no real RADIUS CoA sent)",
		LatencyMS: time.Since(start).Milliseconds(),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
