package paystack

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Client talks to Paystack Initialize API (or mock).
type Client struct {
	base string
	http *http.Client
	mock bool
}

// NewClient constructs Paystack client. mock=true skips network.
func NewClient(mock bool) *Client {
	return &Client{
		base: "https://api.paystack.co",
		http: &http.Client{Timeout: 15 * time.Second},
		mock: mock,
	}
}

// InitRequest is initialize transaction body.
type InitRequest struct {
	Email     string
	Amount    int64 // kobo
	Reference string
	Callback  string
	Metadata  map[string]any
}

// InitResponse is subset of Paystack initialize response.
type InitResponse struct {
	AuthorizationURL string
	AccessCode       string
	Reference        string
}

// Initialize creates a checkout session using tenant secret key.
func (c *Client) Initialize(ctx context.Context, secretKey string, req InitRequest) (InitResponse, error) {
	if c.mock {
		return InitResponse{
			AuthorizationURL: "https://checkout.paystack.com/mock/" + req.Reference,
			AccessCode:       "mock_access_" + req.Reference,
			Reference:        req.Reference,
		}, nil
	}
	body := map[string]any{
		"email":     req.Email,
		"amount":    req.Amount,
		"reference": req.Reference,
		"currency":  "NGN",
	}
	if req.Callback != "" {
		body["callback_url"] = req.Callback
	}
	if req.Metadata != nil {
		body["metadata"] = req.Metadata
	}
	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/transaction/initialize", bytes.NewReader(b))
	if err != nil {
		return InitResponse{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+secretKey)
	httpReq.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(httpReq)
	if err != nil {
		return InitResponse{}, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return InitResponse{}, fmt.Errorf("paystack initialize: %s", string(raw))
	}
	var parsed struct {
		Status bool `json:"status"`
		Data   struct {
			AuthorizationURL string `json:"authorization_url"`
			AccessCode       string `json:"access_code"`
			Reference        string `json:"reference"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return InitResponse{}, err
	}
	return InitResponse{
		AuthorizationURL: parsed.Data.AuthorizationURL,
		AccessCode:       parsed.Data.AccessCode,
		Reference:        parsed.Data.Reference,
	}, nil
}

// NewReference builds a unique Paystack reference.
func NewReference() string {
	return "syn_" + strings.ReplaceAll(uuid.NewString(), "-", "")
}

// VerifyHMAC checks x-paystack-signature header (HMAC-SHA512 of body).
func VerifyHMAC(secret string, body []byte, signature string) bool {
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

// SignHMAC creates signature for tests.
func SignHMAC(secret string, body []byte) string {
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
