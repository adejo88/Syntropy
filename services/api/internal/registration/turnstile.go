package registration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HumanCheck verifies a challenge token (Cloudflare Turnstile). nil means the
// deployment does not use one.
type HumanCheck interface {
	Verify(ctx context.Context, token, remoteIP string) bool
}

// Turnstile calls Cloudflare's siteverify. It fails closed: any network,
// parse or field mismatch is a failed check.
type Turnstile struct {
	Secret    string
	Hostnames []string // accepted widget hostnames; empty skips the check
	Action    string   // expected widget action
	Endpoint  string
	Client    *http.Client
}

// Verify implements HumanCheck.
func (t *Turnstile) Verify(ctx context.Context, token, remoteIP string) bool {
	token = strings.TrimSpace(token)
	if token == "" || len(token) > 2048 || t.Secret == "" {
		return false
	}
	endpoint := t.Endpoint
	if endpoint == "" {
		endpoint = "https://challenges.cloudflare.com/turnstile/v0/siteverify"
	}
	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	form := url.Values{"secret": {t.Secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	var out struct {
		Success  bool   `json:"success"`
		Action   string `json:"action"`
		Hostname string `json:"hostname"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 8192)).Decode(&out); err != nil {
		return false
	}
	if !out.Success {
		return false
	}
	if t.Action != "" && out.Action != t.Action {
		return false
	}
	if len(t.Hostnames) > 0 {
		ok := false
		for _, h := range t.Hostnames {
			if strings.EqualFold(h, out.Hostname) {
				ok = true
			}
		}
		if !ok {
			return false
		}
	}
	return true
}
