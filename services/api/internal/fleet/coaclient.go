package fleet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

// CoARequest is sent to hub-agent POST /internal/v1/coa.
type CoARequest struct {
	TargetIP      string            `json:"target_ip"`
	NasIdentifier string            `json:"nas_identifier"`
	AcctSessionID string            `json:"acct_session_id"`
	Username      string            `json:"username"`
	Action        string            `json:"action"`           // disconnect | upgrade
	Secret        string            `json:"secret,omitempty"` // org RADIUS shared secret
	Port          int               `json:"port,omitempty"`   // default 3799
	Attributes    map[string]string `json:"attributes,omitempty"`
}

// CoAResponse is hub-agent CoA result.
type CoAResponse struct {
	Accepted  bool   `json:"accepted"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	LatencyMS int64  `json:"latency_ms"`
}

// SendCoA posts CoA/DM request to hub-agent.
func (c *HubClient) SendCoA(ctx context.Context, req CoARequest) (CoAResponse, error) {
	if !c.Enabled() {
		return CoAResponse{Accepted: false, Code: "HUB_DISABLED", Message: "hub-agent not configured"}, nil
	}
	b, _ := json.Marshal(req)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/v1/coa", bytes.NewReader(b))
	if err != nil {
		return CoAResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Hub-Token", c.token)
	res, err := c.client.Do(httpReq)
	if err != nil {
		return CoAResponse{}, err
	}
	defer res.Body.Close()
	var out CoAResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return CoAResponse{}, fmt.Errorf("decode coa response: %w", err)
	}
	return out, nil
}
