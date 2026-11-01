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
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Client talks to Paystack Initialize / Verify APIs (or mock).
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

// Mock reports whether network calls are skipped.
func (c *Client) Mock() bool { return c.mock }

// InitRequest is initialize transaction body.
type InitRequest struct {
	Email       string
	Amount      int64 // kobo
	Reference   string
	Callback    string
	Description string
	Metadata    map[string]any
	// Plan is a Paystack plan code. Empty is omitted. A price change is a new plan row.
	Plan string
}

// InitResponse is subset of Paystack initialize response.
type InitResponse struct {
	AuthorizationURL string
	AccessCode       string
	Reference        string
}

// VerifyResponse is a successful GET /transaction/verify/:reference.
type VerifyResponse struct {
	Currency    string
	Environment string
	PaidAt      time.Time
	Paid        bool
	Amount      int64
	Channel     string
	ID          int64
	Reference   string
	Status      string
	Raw         []byte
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
	if secretKey == "" {
		return InitResponse{}, fmt.Errorf("paystack secret key is required")
	}
	body := map[string]any{
		"email":     req.Email,
		"amount":    req.Amount,
		"reference": req.Reference,
		"currency":  "NGN",
		// Hosted checkout shows only these methods. Test and live use the
		// same picker; test cards/USSD are Paystack sandbox, not a different UI.
		"channels": []string{"card", "bank", "ussd", "bank_transfer", "qr"},
	}
	if req.Description != "" {
		body["description"] = req.Description
	}
	if req.Callback != "" {
		body["callback_url"] = req.Callback
	}
	if req.Metadata != nil {
		body["metadata"] = req.Metadata
	}
	if req.Plan != "" {
		body["plan"] = req.Plan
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
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return InitResponse{}, fmt.Errorf("paystack initialize %d: %s", res.StatusCode, truncate(raw, 400))
	}
	var parsed struct {
		Status  bool   `json:"status"`
		Message string `json:"message"`
		Data    struct {
			AuthorizationURL string `json:"authorization_url"`
			AccessCode       string `json:"access_code"`
			Reference        string `json:"reference"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return InitResponse{}, err
	}
	if !parsed.Status || parsed.Data.AuthorizationURL == "" {
		return InitResponse{}, fmt.Errorf("paystack initialize: %s", firstNonEmpty(parsed.Message, "authorization_url missing"))
	}
	return InitResponse{
		AuthorizationURL: parsed.Data.AuthorizationURL,
		AccessCode:       parsed.Data.AccessCode,
		Reference:        firstNonEmpty(parsed.Data.Reference, req.Reference),
	}, nil
}

// CreatePlan posts POST /plan and returns data.plan_code. The body is name,
// interval, amount, and currency only.
func (c *Client) CreatePlan(ctx context.Context, secretKey, name, interval string, amountKobo int64) (string, error) {
	if c.mock {
		return "PLN_mock", nil
	}
	if secretKey == "" {
		return "", fmt.Errorf("paystack secret key is required")
	}
	body := map[string]any{
		"name":     name,
		"interval": interval,
		"amount":   amountKobo,
		"currency": "NGN",
	}
	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/plan", bytes.NewReader(b))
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
		return "", fmt.Errorf("paystack plan %d: %s", res.StatusCode, truncate(raw, 400))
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
	if !parsed.Status || parsed.Data.PlanCode == "" {
		return "", fmt.Errorf("paystack plan: %s", firstNonEmpty(parsed.Message, "plan_code missing"))
	}
	return parsed.Data.PlanCode, nil
}

// Verify confirms a transaction server-side. Never trust the browser redirect.
func (c *Client) Verify(ctx context.Context, secretKey, reference string) (VerifyResponse, error) {
	if c.mock {
		return VerifyResponse{
			Paid: true, Reference: reference, ID: 1, Status: "success",
		}, nil
	}
	if secretKey == "" || reference == "" {
		return VerifyResponse{}, fmt.Errorf("paystack verify: secret and reference required")
	}
	u := c.base + "/transaction/verify/" + url.PathEscape(reference)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return VerifyResponse{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+secretKey)
	res, err := c.http.Do(httpReq)
	if err != nil {
		return VerifyResponse{}, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return VerifyResponse{}, fmt.Errorf("paystack verify %d: %s", res.StatusCode, truncate(raw, 400))
	}
	var parsed struct {
		Status bool `json:"status"`
		Data   struct {
			Status    string    `json:"status"`
			Currency  string    `json:"currency"`
			Domain    string    `json:"domain"`
			PaidAt    time.Time `json:"paid_at"`
			Amount    int64     `json:"amount"`
			Channel   string    `json:"channel"`
			ID        int64     `json:"id"`
			Reference string    `json:"reference"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return VerifyResponse{}, err
	}
	if !parsed.Status {
		return VerifyResponse{Raw: raw, Reference: reference}, nil
	}
	return VerifyResponse{
		Paid:     strings.EqualFold(parsed.Data.Status, "success"),
		Currency: parsed.Data.Currency, Environment: parsed.Data.Domain, PaidAt: parsed.Data.PaidAt,
		Amount:    parsed.Data.Amount,
		Channel:   parsed.Data.Channel,
		ID:        parsed.Data.ID,
		Reference: firstNonEmpty(parsed.Data.Reference, reference),
		Status:    parsed.Data.Status,
		Raw:       raw,
	}, nil
}

// NewReference builds a unique Paystack reference (alphanumeric + underscore).
func NewReference() string {
	return "syn_" + strings.ReplaceAll(uuid.NewString(), "-", "")
}

// VerifyHMAC checks x-paystack-signature (HMAC-SHA512 of the raw body).
func VerifyHMAC(secret string, body []byte, signature string) bool {
	if secret == "" || signature == "" {
		return false
	}
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(expected)), []byte(strings.ToLower(signature)))
}

// SignHMAC creates signature for tests.
func SignHMAC(secret string, body []byte) string {
	mac := hmac.New(sha512.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func truncate(b []byte, n int) string {
	s := string(b)
	if len(s) > n {
		return s[:n]
	}
	return s
}
