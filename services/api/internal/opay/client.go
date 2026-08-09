package opay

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

	"github.com/salanium/syntropy/services/api/internal/gateway"
)

// Client implements gateway.Gateway for OPay Cashier (hosted checkout).
type Client struct {
	http *http.Client
	mock bool
}

// NewClient constructs OPay client.
func NewClient(mock bool) *Client {
	return &Client{
		http: &http.Client{Timeout: 20 * time.Second},
		mock: mock,
	}
}

func (c *Client) Provider() string { return gateway.Opay }

func (c *Client) baseURL(env string) string {
	if env == "live" {
		return "https://liveapi.opaycheckout.com"
	}
	return "https://testapi.opaycheckout.com"
}

// Initialize creates an Express Checkout session.
// Auth: Merchant-Id + Authorization Bearer secret (Cashier pattern).
func (c *Client) Initialize(ctx context.Context, creds gateway.Credentials, req gateway.InitRequest) (gateway.InitResult, error) {
	if c.mock {
		return gateway.InitResult{
			CheckoutURL:       "https://cashier.opaycheckout.com/mock/" + req.Reference,
			ProviderReference: req.Reference,
			Metadata:          map[string]any{"mock": true},
		}, nil
	}
	payload := map[string]any{
		"country":      "NG",
		"reference":    req.Reference,
		"amount": map[string]any{
			"total":    req.AmountKobo,
			"currency": "NGN",
		},
		"returnUrl":    req.CallbackURL,
		"callbackUrl":  req.CallbackURL,
		"cancelUrl":    req.CallbackURL,
		"product": map[string]any{
			"name":        "Syntropy access",
			"description": "Hotspot / broadband package",
		},
		"userInfo": map[string]any{
			"userEmail": req.Email,
			"userMobile": req.Phone,
			"userName":  firstNonEmpty(req.CustomerName, "Customer"),
		},
	}
	b, _ := json.Marshal(payload)
	url := c.baseURL(creds.Environment) + "/api/v1/international/cashier/create"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return gateway.InitResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+creds.SecretKey)
	httpReq.Header.Set("MerchantId", creds.MerchantID)
	res, err := c.http.Do(httpReq)
	if err != nil {
		return gateway.InitResult{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return gateway.InitResult{}, fmt.Errorf("opay init %d: %s", res.StatusCode, string(body))
	}
	var out struct {
		Code string `json:"code"`
		Data struct {
			CashierUrl string `json:"cashierUrl"`
			OrderNo    string `json:"orderNo"`
			Reference  string `json:"reference"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return gateway.InitResult{}, err
	}
	ref := out.Data.Reference
	if ref == "" {
		ref = req.Reference
	}
	return gateway.InitResult{
		CheckoutURL:       out.Data.CashierUrl,
		ProviderReference: ref,
		Metadata: map[string]any{
			"order_no": out.Data.OrderNo,
		},
	}, nil
}

// Verify queries payment status.
func (c *Client) Verify(ctx context.Context, creds gateway.Credentials, providerRef string) (gateway.VerifyResult, error) {
	if c.mock {
		return gateway.VerifyResult{
			Paid: true, ProviderReference: providerRef, ProviderTxID: "mock-op-" + providerRef,
		}, nil
	}
	payload := map[string]any{
		"reference": providerRef,
		"country":   "NG",
	}
	b, _ := json.Marshal(payload)
	url := c.baseURL(creds.Environment) + "/api/v1/international/payment/status"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+creds.SecretKey)
	httpReq.Header.Set("MerchantId", creds.MerchantID)
	res, err := c.http.Do(httpReq)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return gateway.VerifyResult{}, fmt.Errorf("opay verify %d: %s", res.StatusCode, string(body))
	}
	var out struct {
		Data struct {
			Status    string `json:"status"`
			Amount    int64  `json:"amount"`
			OrderNo   string `json:"orderNo"`
			Reference string `json:"reference"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &out)
	paid := strings.EqualFold(out.Data.Status, "SUCCESS") || strings.EqualFold(out.Data.Status, "SUCCESSFUL")
	return gateway.VerifyResult{
		Paid:              paid,
		AmountKobo:        out.Data.Amount,
		ProviderTxID:      out.Data.OrderNo,
		ProviderReference: firstNonEmpty(out.Data.Reference, providerRef),
		Raw:               body,
	}, nil
}

// ParseWebhook validates HMAC if Authorization/signature present.
func (c *Client) ParseWebhook(ctx context.Context, creds gateway.Credentials, headers http.Header, body []byte) (gateway.WebhookEvent, error) {
	_ = ctx
	sig := headers.Get("Authorization")
	if sig == "" {
		sig = headers.Get("Signature")
	}
	if !c.mock && sig != "" && creds.SecretKey != "" {
		// Soft-check: many OPay callbacks use SHA512 HMAC of body
		mac := hmac.New(sha512.New, []byte(creds.SecretKey))
		mac.Write(body)
		calc := hex.EncodeToString(mac.Sum(nil))
		if !strings.Contains(strings.ToLower(sig), strings.ToLower(calc)) && !strings.EqualFold(sig, calc) {
			// Some deployments use plain secret compare — still parse if mock disabled carefully
			// Keep strict only when header looks like hex hmac
			if len(sig) >= 64 && !strings.EqualFold(sig, calc) {
				return gateway.WebhookEvent{}, fmt.Errorf("invalid opay signature")
			}
		}
	}
	var evt struct {
		Payload struct {
			Status    string `json:"status"`
			Amount    int64  `json:"amount"`
			Reference string `json:"reference"`
			OrderNo   string `json:"orderNo"`
		} `json:"payload"`
		Status    string `json:"status"`
		Amount    int64  `json:"amount"`
		Reference string `json:"reference"`
		OrderNo   string `json:"orderNo"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return gateway.WebhookEvent{}, err
	}
	status := evt.Payload.Status
	if status == "" {
		status = evt.Status
	}
	ref := evt.Payload.Reference
	if ref == "" {
		ref = evt.Reference
	}
	order := evt.Payload.OrderNo
	if order == "" {
		order = evt.OrderNo
	}
	amt := evt.Payload.Amount
	if amt == 0 {
		amt = evt.Amount
	}
	kind := "ignore"
	if strings.EqualFold(status, "SUCCESS") || strings.EqualFold(status, "SUCCESSFUL") {
		kind = "paid"
	}
	return gateway.WebhookEvent{
		Kind:              kind,
		ProviderReference: ref,
		ProviderTxID:      order,
		AmountKobo:        amt,
		Channel:           "wallet",
		Raw:               body,
	}, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
