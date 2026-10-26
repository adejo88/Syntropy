package fleet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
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

// CoAHTTPTimeout is how long the worker waits for hub-agent POST /internal/v1/coa.
// hub-agent spends DialTimeout (3s) opening the UDP socket and ReadWait (4s)
// waiting for a RADIUS reply. A shorter HTTP budget cancels first and the
// worker only sees "context deadline exceeded", which is not a CoA code.
const CoAHTTPTimeout = 8 * time.Second

// SendCoA posts CoA/DM request to hub-agent.
func (c *HubClient) SendCoA(ctx context.Context, req CoARequest) (CoAResponse, error) {
	if !c.Enabled() {
		return CoAResponse{Accepted: false, Code: "HUB_DISABLED", Message: "hub-agent not configured"}, nil
	}
	coaCtx, cancel := context.WithTimeout(ctx, CoAHTTPTimeout)
	defer cancel()

	b, _ := json.Marshal(req)
	httpReq, err := http.NewRequestWithContext(coaCtx, http.MethodPost, c.base+"/internal/v1/coa", bytes.NewReader(b))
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
	if !out.Accepted && ShouldRetryCoA(out.Code) {
		return out, fmt.Errorf("coa %s: %s", out.Code, out.Message)
	}
	return out, nil
}

// ShouldRetryCoA is true for NAS NAK / transport failures. ACK and
// unrecoverable local errors (missing hub/secret) must not loop.
func ShouldRetryCoA(code string) bool {
	switch code {
	case "Disconnect-NAK", "CoA-NAK", "COA_TIMEOUT", "COA_DIAL", "COA_WRITE", "COA_SHORT":
		return true
	default:
		return false
	}
}
