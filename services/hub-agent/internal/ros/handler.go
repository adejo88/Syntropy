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
	user := strings.TrimSpace(r.URL.Query().Get("user"))
	pass := r.URL.Query().Get("password")
	if peer == "" {
		http.Error(w, `{"error":{"code":"INVALID","message":"peer_ip required"}}`, http.StatusBadRequest)
		return
	}
	if h.LabMode {
		items := []InterfaceDTO{
			{Name: "ether1", Type: "ether", Running: true, IsWANCandidate: true, Source: "lab_template"},
			{Name: "ether2", Type: "ether", Running: true, Source: "lab_template"},
			{Name: "ether3", Type: "ether", Running: true, Source: "lab_template"},
			{Name: "ether4", Type: "ether", Running: false, Source: "lab_template"},
			{Name: "ether5", Type: "ether", Running: false, Source: "lab_template"},
			{Name: "wlan1", Type: "wlan", Running: true, Source: "lab_template"},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"peer_ip": peer,
			"source":  "lab_template",
			"items":   items,
		})
		return
	}
	if user == "" {
		user = "syntropy-edge"
	}
	addr := peer
	if !strings.Contains(addr, ":") {
		addr = peer + ":8728"
	}
	c := Client{Addr: addr, User: user, Pass: pass, Timeout: 8 * time.Second}
	live, err := c.FetchInterfaces()
	if err != nil {
		slog.Warn("ros interfaces", "peer", peer, "error", err)
		http.Error(w, `{"error":{"code":"ROS_API_FAILED","message":"live interface print failed"}}`, http.StatusBadGateway)
		return
	}
	items := make([]InterfaceDTO, 0, len(live))
	for _, it := range live {
		items = append(items, InterfaceDTO{
			Name: it.Name, Type: it.Type, Running: it.Running, Disabled: it.Disabled, Source: "routeros_api",
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"peer_ip": peer,
		"source":  "routeros_api",
		"items":   items,
	})
}

// Resource GET /internal/v1/ros/resource?peer_ip=&user=&password=
// Pulls live CPU/memory/uptime from RouterOS API (TCP 8728 over WireGuard).
func (h *Handler) Resource(w http.ResponseWriter, r *http.Request) {
	peer := strings.TrimSpace(r.URL.Query().Get("peer_ip"))
	user := strings.TrimSpace(r.URL.Query().Get("user"))
	pass := r.URL.Query().Get("password")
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
	peer = strings.TrimSpace(peer)
	if peer == "" {
		http.Error(w, `{"error":{"code":"INVALID","message":"peer_ip required"}}`, http.StatusBadRequest)
		return
	}
	if user == "" {
		user = "syntropy-edge"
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
	if !h.LabMode {
		http.Error(w, `{"error":{"code":"ROS_APPLY_UNAVAILABLE","message":"live ROS apply is not enabled; import the RSC via zero-touch"}}`, http.StatusNotImplemented)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":   "accepted",
		"peer_ip":  body.PeerIP,
		"bytes":    len(body.RSC),
		"lab_mode": true,
		"source":   "lab_template",
		"message":  "Script accepted in lab mode only. Production uses zero-touch /import.",
	})
}
