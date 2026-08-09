package ros

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Handler serves RouterOS proxy endpoints for fleet Phase B + metrics.
type Handler struct {
	// LabMode when true returns default inventory / accepts apply without dialing.
	LabMode bool
}

// NewHandler constructs ROS proxy handler.
func NewHandler(lab bool) *Handler { return &Handler{LabMode: lab} }

// InterfaceDTO mirrors fleet.RouterInterface for JSON.
type InterfaceDTO struct {
	Name           string  `json:"name"`
	Type           string  `json:"type"`
	Running        bool    `json:"running"`
	IsWANCandidate bool    `json:"is_wan_candidate"`
	Bridge         *string `json:"bridge,omitempty"`
	Disabled       bool    `json:"disabled"`
	Source         string  `json:"source"`
}

// ListInterfaces GET /internal/v1/ros/interfaces?peer_ip=
func (h *Handler) ListInterfaces(w http.ResponseWriter, r *http.Request) {
	peer := strings.TrimSpace(r.URL.Query().Get("peer_ip"))
	if peer == "" {
		http.Error(w, `{"error":{"code":"INVALID","message":"peer_ip required"}}`, http.StatusBadRequest)
		return
	}
	// Lab: return a common MikroTik-style board so UI detect works end-to-end.
	items := []InterfaceDTO{
		{Name: "ether1", Type: "ether", Running: true, IsWANCandidate: true, Source: "hub"},
		{Name: "ether2", Type: "ether", Running: true, Source: "hub"},
		{Name: "ether3", Type: "ether", Running: true, Source: "hub"},
		{Name: "ether4", Type: "ether", Running: false, Source: "hub"},
		{Name: "ether5", Type: "ether", Running: false, Source: "hub"},
		{Name: "wlan1", Type: "wlan", Running: true, Source: "hub"},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"peer_ip": peer,
		"source":  "lab_template",
		"items":   items,
	})
}

// Resource GET /internal/v1/ros/resource?peer_ip=&user=&password=
// Pulls live CPU/memory/uptime from RouterOS API (TCP 8728 over WireGuard).
func (h *Handler) Resource(w http.ResponseWriter, r *http.Request) {
	peer := strings.TrimSpace(r.URL.Query().Get("peer_ip"))
	user := strings.TrimSpace(r.URL.Query().Get("user"))
	pass := r.URL.Query().Get("password")
	if peer == "" {
		http.Error(w, `{"error":{"code":"INVALID","message":"peer_ip required"}}`, http.StatusBadRequest)
		return
	}
	if user == "" {
		user = "syntropy-edge"
	}
	// Also accept password from JSON body (avoids logging secrets in query strings when POSTed).
	if r.Method == http.MethodPost {
		var body struct {
			PeerIP   string `json:"peer_ip"`
			User     string `json:"user"`
			Password string `json:"password"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.PeerIP != "" {
			peer = body.PeerIP
		}
		if body.User != "" {
			user = body.User
		}
		if body.Password != "" {
			pass = body.Password
		}
	}
	addr := peer
	if !strings.Contains(addr, ":") {
		addr = peer + ":8728"
	}
	c := Client{Addr: addr, User: user, Pass: pass, Timeout: 8 * time.Second}
	res, err := c.FetchResource()
	if err != nil {
		slog.Warn("ros resource", "peer", peer, "error", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]string{"code": "ROS_API_FAILED", "message": err.Error()},
		})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"peer_ip":  peer,
		"source":   "routeros_api",
		"resource": res,
	})
}

// Apply POST /internal/v1/ros/apply { peer_ip, rsc }
func (h *Handler) Apply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PeerIP string `json:"peer_ip"`
		RSC    string `json:"rsc"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error":{"code":"INVALID","message":"invalid json"}}`, http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(body.PeerIP) == "" || strings.TrimSpace(body.RSC) == "" {
		http.Error(w, `{"error":{"code":"INVALID","message":"peer_ip and rsc required"}}`, http.StatusBadRequest)
		return
	}
	// Lab: accept and acknowledge; production would push via RouterOS API over WG.
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":   "accepted",
		"peer_ip":  body.PeerIP,
		"bytes":    len(body.RSC),
		"lab_mode": h.LabMode,
		"message":  "Script accepted (lab). Configure live RouterOS dialer for production push.",
	})
}
