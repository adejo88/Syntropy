package fleet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// HubClient talks to hub-agent IF-API-WG.
type HubClient struct {
	base   string
	token  string
	client *http.Client
}

// NewHubClient constructs a hub-agent client. Empty base disables remote calls.
func NewHubClient(base, token string) *HubClient {
	return &HubClient{
		base:   stringsTrimSlash(base),
		token:  token,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

// Enabled reports whether hub-agent is configured.
func (c *HubClient) Enabled() bool { return c != nil && c.base != "" }

// UpsertPeer PUT /internal/v1/peers/{publicKey}
func (c *HubClient) UpsertPeer(ctx context.Context, publicKey, allowedIP, routerID, orgID string) error {
	if !c.Enabled() {
		return nil
	}
	body := map[string]any{
		"allowed_ip":           allowedIP,
		"persistent_keepalive": 25,
		"router_id":            routerID,
		"org_id":               orgID,
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.base+"/internal/v1/peers/"+publicKey, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Token", c.token)
	res, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("hub-agent upsert peer: status %d", res.StatusCode)
	}
	return nil
}

func stringsTrimSlash(s string) string {
	for len(s) > 0 && s[len(s)-1] == '/' {
		s = s[:len(s)-1]
	}
	return s
}
