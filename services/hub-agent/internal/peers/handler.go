package peers

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Handler serves peer CRUD under /internal/v1/peers.
type Handler struct {
	store *Store
}

// NewHandler constructs a peer Handler.
func NewHandler(store *Store) *Handler {
	return &Handler{store: store}
}

// List GET /peers
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": h.store.List()})
}

// Get GET /peers/{publicKey}
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "publicKey")
	p, ok := h.store.Get(key)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "PEER_NOT_FOUND", "message": "peer not found"}})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// Upsert PUT /peers/{publicKey}
func (h *Handler) Upsert(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "publicKey")
	var body Peer
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "invalid json"}})
		return
	}
	body.PublicKey = key
	if body.AllowedIP == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "allowed_ip required"}})
		return
	}
	p := h.store.Upsert(body)
	writeJSON(w, http.StatusOK, p)
}

// Delete DELETE /peers/{publicKey}
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	key := chi.URLParam(r, "publicKey")
	if !h.store.Delete(key) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "PEER_NOT_FOUND", "message": "peer not found"}})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
