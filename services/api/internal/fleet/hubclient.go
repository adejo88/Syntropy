package fleet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// HubClient talks to hub-agent IF-API-WG.
type HubClient struct {
	base   string
	token  string
	client *http.Client
	// execClient has no short total timeout: a full op batch can legally run
	// for minutes over WG (up to MaxOps × per-op budget), so ApplyOps must not
	// be cut off by the generic 15s client while the agent keeps applying.
	execClient *http.Client
}

// NewHubClient constructs a hub-agent client. Empty base disables remote calls.
func NewHubClient(base, token string) *HubClient {
	return &HubClient{
		base:       stringsTrimSlash(base),
		token:      token,
		client:     &http.Client{Timeout: 15 * time.Second},
		execClient: &http.Client{Timeout: 5 * time.Minute},
	}
}

// Enabled reports whether hub-agent is configured.
func (c *HubClient) Enabled() bool { return c != nil && c.base != "" }

// UpsertPeer PUT /internal/v1/peers with public_key in the JSON body.
// Path-based keys are unsafe: WireGuard base64 public keys often contain '/'.
func (c *HubClient) UpsertPeer(ctx context.Context, publicKey, allowedIP, routerID, orgID string) error {
	if !c.Enabled() {
		return nil
	}
	body := map[string]any{
		"public_key":           publicKey,
		"allowed_ip":           allowedIP,
		"persistent_keepalive": 25,
		"router_id":            routerID,
		"org_id":               orgID,
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.base+"/internal/v1/peers", bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Token", c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("hub-agent upsert peer: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("hub-agent upsert peer: status %d: %s", res.StatusCode, stringsTrimSpace(string(msg)))
	}
	return nil
}

// HubStorePeer is one desired-state peer from the hub-agent store, including
// the router it belongs to — the key input for rotate-time pruning.
type HubStorePeer struct {
	PublicKey string `json:"public_key"`
	AllowedIP string `json:"allowed_ip"`
	RouterID  string `json:"router_id,omitempty"`
}

// ListStorePeers reads the hub-agent desired peer list (GET /internal/v1/peers).
func (c *HubClient) ListStorePeers(ctx context.Context) ([]HubStorePeer, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("hub-agent not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/internal/v1/peers", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Hub-Token", c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("hub peers: status %d: %s", res.StatusCode, stringsTrimSpace(string(body)))
	}
	var out struct {
		Items []HubStorePeer `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// RemovePeer deletes a hub peer (store entry + wg0 removal) — used by
// bootstrap rotate to drop this router's superseded keypairs (bench-verified
// 2026-10-05: 26 orphaned peers accumulated and their allowed-ips kept
// answering for dead tunnels).
func (c *HubClient) RemovePeer(ctx context.Context, publicKey string) error {
	if !c.Enabled() {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		c.base+"/internal/v1/peers/"+url.PathEscape(publicKey), nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Hub-Token", c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("hub-agent remove peer: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode != http.StatusNotFound {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("hub-agent remove peer: status %d: %s", res.StatusCode, stringsTrimSpace(string(body)))
	}
	return nil
}

// LivePeer is a host WireGuard peer with handshake metadata.
type LivePeer struct {
	PublicKey         string     `json:"public_key"`
	Endpoint          string     `json:"endpoint,omitempty"`
	AllowedIPs        string     `json:"allowed_ips,omitempty"`
	LastHandshakeAt   *time.Time `json:"last_handshake_at,omitempty"`
	LastHandshakeUnix int64      `json:"last_handshake_unix"`
	Online            bool       `json:"online"`
}

// ROSResource is live hardware metrics from RouterOS API.
type ROSResource struct {
	CPULoadPct    float64 `json:"cpu_load_pct"`
	MemoryUsedPct float64 `json:"memory_used_pct"`
	UptimeSec     int64   `json:"uptime_sec"`
	FreeMemory    int64   `json:"free_memory"`
	TotalMemory   int64   `json:"total_memory"`
	DiskUsedPct   float64 `json:"disk_used_pct"`
	Version       string  `json:"version,omitempty"`
	BoardName     string  `json:"board_name,omitempty"`
}

// FetchResource POST /internal/v1/ros/resource — pull metrics via WireGuard + RouterOS API.
func (c *HubClient) FetchResource(ctx context.Context, peerIP, user, password string) (ROSResource, error) {
	if !c.Enabled() {
		return ROSResource{}, fmt.Errorf("hub-agent not configured")
	}
	body, _ := json.Marshal(map[string]string{
		"peer_ip": peerIP, "user": user, "password": password,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/v1/ros/resource", bytes.NewReader(body))
	if err != nil {
		return ROSResource{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Token", c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return ROSResource{}, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return ROSResource{}, fmt.Errorf("hub ros resource: status %d: %s", res.StatusCode, string(b))
	}
	var out struct {
		Resource ROSResource `json:"resource"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return ROSResource{}, err
	}
	return out.Resource, nil
}

// ListLivePeers GET /internal/v1/wg/peers
func (c *HubClient) ListLivePeers(ctx context.Context) ([]LivePeer, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("hub-agent not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/internal/v1/wg/peers", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Hub-Token", c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("hub wg peers: status %d: %s", res.StatusCode, string(body))
	}
	var out struct {
		Items []LivePeer `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// HubPublicKey reads the hub interface public key from GET /internal/v1/wg/status.
func (c *HubClient) HubPublicKey(ctx context.Context) (string, error) {
	if !c.Enabled() {
		return "", fmt.Errorf("hub-agent not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/internal/v1/wg/status", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Hub-Token", c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("hub wg status: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return "", fmt.Errorf("hub wg status: status %d: %s", res.StatusCode, stringsTrimSpace(string(body)))
	}
	var st struct {
		PublicKey string `json:"public_key"`
	}
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil {
		return "", err
	}
	return stringsTrimSpace(st.PublicKey), nil
}

// ListInterfaces GET /internal/v1/ros/interfaces?peer_ip=
func (c *HubClient) ListInterfaces(ctx context.Context, peerIP, user, pass string) ([]RouterInterface, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("hub-agent not configured")
	}
	q := url.Values{}
	q.Set("peer_ip", peerIP)
	if user != "" {
		q.Set("user", user)
	}
	if pass != "" {
		q.Set("password", pass)
	}
	u := c.base + "/internal/v1/ros/interfaces?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Hub-Token", c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("hub interfaces: status %d: %s", res.StatusCode, string(body))
	}
	var out struct {
		Source string            `json:"source"`
		Items  []RouterInterface `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	for i := range out.Items {
		if out.Items[i].Source == "" {
			out.Items[i].Source = out.Source
		}
	}
	return out.Items, nil
}

// HubOpResult mirrors hub-agent ros.OpResult.
type HubOpResult struct {
	Index  int    `json:"index"`
	Menu   string `json:"menu,omitempty"`
	Action string `json:"action,omitempty"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Note   string `json:"note,omitempty"`
}

// ApplyOps POST /internal/v1/ros/exec — typed structured ops over WG →
// RouterOS API. Sequential execution, stop on first failure; per-op results
// are returned so partial applies are reported honestly.
func (c *HubClient) ApplyOps(ctx context.Context, peerIP, user, pass string, ops []ConfigOp) ([]HubOpResult, error) {
	if !c.Enabled() {
		return nil, fmt.Errorf("hub-agent not configured")
	}
	body, _ := json.Marshal(map[string]any{
		"peer_ip": peerIP, "user": user, "password": pass, "ops": ops,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/v1/ros/exec", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Token", c.token)
	res, err := c.execClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("hub ros exec: status %d: %s", res.StatusCode, stringsTrimSpace(string(b)))
	}
	var out struct {
		Results []HubOpResult `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Results, nil
}

func stringsTrimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}

func stringsTrimSpace(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\n' || s[0] == '\r' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 {
		c := s[len(s)-1]
		if c != ' ' && c != '\n' && c != '\r' && c != '\t' {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}
