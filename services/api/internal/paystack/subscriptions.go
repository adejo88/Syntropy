package paystack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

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
