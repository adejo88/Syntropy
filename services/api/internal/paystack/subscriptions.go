package paystack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// PlanRequest creates a recurring plan on Syntropy's Paystack account.
type PlanRequest struct {
	Name     string
	Interval string
	Amount   int64
}

// CreatePlan returns the Paystack plan code.
func (c *Client) CreatePlan(ctx context.Context, secretKey string, req PlanRequest) (string, error) {
	if c.mock {
		name := strings.ToLower(strings.TrimSpace(req.Name))
		name = strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				return r
			}
			return -1
		}, name)
		if name == "" {
			name = "plan"
		}
		return "PLN_mock_" + name, nil
	}
	if secretKey == "" {
		return "", fmt.Errorf("paystack secret key is required")
	}
	if req.Amount <= 0 || req.Name == "" {
		return "", fmt.Errorf("paystack plan: name and amount required")
	}
	interval := req.Interval
	if interval == "" {
		interval = "monthly"
	}
	body, _ := json.Marshal(map[string]any{
		"name":     req.Name,
		"interval": interval,
		"amount":   req.Amount,
		"currency": "NGN",
	})
	code, err := c.postData(ctx, secretKey, "/plan", body)
	if err != nil {
		return "", err
	}
	if code == "" {
		return "", fmt.Errorf("paystack plan: plan_code missing")
	}
	return code, nil
}

// DisableSubscription stops the next renewal. Paystack sends not_renew now
// and subscription.disable when the current period ends.
func (c *Client) DisableSubscription(ctx context.Context, secretKey, code, emailToken string) error {
	if c.mock {
		if code == "" || emailToken == "" {
			return fmt.Errorf("paystack disable: code and token required")
		}
		return nil
	}
	if secretKey == "" || code == "" || emailToken == "" {
		return fmt.Errorf("paystack disable: secret, code, and token required")
	}
	body, _ := json.Marshal(map[string]string{"code": code, "token": emailToken})
	_, err := c.postData(ctx, secretKey, "/subscription/disable", body)
	return err
}

func (c *Client) postData(ctx context.Context, secretKey, path string, body []byte) (string, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+secretKey)
	httpReq.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("paystack %s %d: %s", path, res.StatusCode, truncate(raw, 400))
	}
	var parsed struct {
		Status  bool   `json:"status"`
		Message string `json:"message"`
		Data    struct {
			PlanCode string `json:"plan_code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if !parsed.Status {
		return "", fmt.Errorf("paystack %s: %s", path, firstNonEmpty(parsed.Message, "rejected"))
	}
	return parsed.Data.PlanCode, nil
}
