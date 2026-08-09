package peers

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/salanium/syntropy/services/hub-agent/internal/wghost"
)

// Handler serves peer CRUD under /internal/v1/peers.
type Handler struct {
	store *Store
	wg    wghost.Config
}

// NewHandler constructs a peer Handler.
func NewHandler(store *Store, wg wghost.Config) *Handler {
	return &Handler{store: store, wg: wg}
}

// List GET /peers
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": h.store.List()})
}

// Get GET /peers/{publicKey} — path may be partial for keys containing '/'; prefer body API.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	key := pathPublicKey(r)
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "public_key required"}})
		return
	}
	p, ok := h.store.Get(key)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]string{"code": "PEER_NOT_FOUND", "message": "peer not found"}})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// UpsertBody PUT/POST /peers — preferred. Body must include public_key + allowed_ip.
// WireGuard public keys are standard base64 and often contain '/' and '+' which break path routes.
func (h *Handler) UpsertBody(w http.ResponseWriter, r *http.Request) {
	var body Peer
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "invalid json"}})
		return
	}
	body.PublicKey = strings.TrimSpace(body.PublicKey)
	if body.PublicKey == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "public_key required"}})
		return
	}
	h.upsert(w, body)
}

// UpsertPath PUT /peers/{publicKey} — legacy; fails for keys containing '/'.
func (h *Handler) UpsertPath(w http.ResponseWriter, r *http.Request) {
	key := pathPublicKey(r)
	var body Peer
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "invalid json"}})
		return
	}
	if key != "" {
		body.PublicKey = key
	}
	if strings.TrimSpace(body.PublicKey) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "public_key required"}})
		return
	}
	h.upsert(w, body)
}

func (h *Handler) upsert(w http.ResponseWriter, body Peer) {
	body.PublicKey = strings.TrimSpace(body.PublicKey)
	if body.AllowedIP == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "allowed_ip required"}})
		return
	}
	p := h.store.Upsert(body)
	if err := h.wg.ApplyPeer(p.PublicKey, p.AllowedIP, p.PersistentKeepalive); err != nil {
		slog.Error("wg host apply", "error", err, "peer", p.PublicKey)
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error": map[string]string{"code": "WG_APPLY_FAILED", "message": err.Error()},
			"peer":  p,
		})
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// DeleteBody DELETE /peers — body or ?public_key=
func (h *Handler) DeleteBody(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.URL.Query().Get("public_key"))
	if key == "" {
		var body struct {
			PublicKey string `json:"public_key"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		key = strings.TrimSpace(body.PublicKey)
	}
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "public_key required"}})
		return
	}
	h.deleteKey(w, key)
}

// DeletePath DELETE /peers/{publicKey}
func (h *Handler) DeletePath(w http.ResponseWriter, r *http.Request) {
	key := pathPublicKey(r)
	if key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{"code": "INVALID_REQUEST", "message": "public_key required"}})
		return
	}
	h.deleteKey(w, key)
}

func (h *Handler) deleteKey(w http.ResponseWriter, key string) {
	if !h.store.Delete(key) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": map[string]any{"code": "PEER_NOT_FOUND", "message": "peer not found"}})
		return
	}
	if err := h.wg.RemovePeer(key); err != nil {
		slog.Error("wg host remove", "error", err, "peer", key)
		// still deleted from store
	}
	w.WriteHeader(http.StatusNoContent)
}

// WGStatus GET /wg/status
func (h *Handler) WGStatus(w http.ResponseWriter, r *http.Request) {
	st := h.wg.GetStatus()
	writeJSON(w, http.StatusOK, st)
}

// WGPeers GET /wg/peers — live dump with handshake timestamps for fleet online detection.
func (h *Handler) WGPeers(w http.ResponseWriter, r *http.Request) {
	items, err := h.wg.ListLivePeers()
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error": map[string]string{"code": "WG_DUMP_FAILED", "message": err.Error()},
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func pathPublicKey(r *http.Request) string {
	key := chi.URLParam(r, "publicKey")
	if key == "" {
		// chi wildcard: /peers/*
		key = chi.URLParam(r, "*")
		key = strings.TrimPrefix(key, "/")
	}
	if key == "" {
		return ""
	}
	if unesc, err := url.PathUnescape(key); err == nil {
		key = unesc
	}
	return strings.TrimSpace(key)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
