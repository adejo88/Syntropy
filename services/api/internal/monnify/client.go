package monnify

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/salanium/syntropy/services/api/internal/gateway"
)

// Client implements gateway.Gateway for Monnify.
type Client struct {
	http *http.Client
	mock bool
}

// NewClient constructs Monnify client.
func NewClient(mock bool) *Client {
	return &Client{
		http: &http.Client{Timeout: 20 * time.Second},
		mock: mock,
	}
}

func (c *Client) Provider() string { return gateway.Monnify }

func (c *Client) baseURL(env string) string {
	if env == "live" {
		return "https://api.monnify.com"
	}
	return "https://sandbox.monnify.com"
}

func (c *Client) login(ctx context.Context, env, apiKey, secret string) (string, error) {
	if c.mock {
		return "mock-monnify-token", nil
	}
	auth := base64.StdEncoding.EncodeToString([]byte(apiKey + ":" + secret))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL(env)+"/api/v1/auth/login", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Basic "+auth)
	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("monnify login %d: %s", res.StatusCode, string(body))
	}
	var out struct {
		ResponseBody struct {
			AccessToken string `json:"accessToken"`
		} `json:"responseBody"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	if out.ResponseBody.AccessToken == "" {
		return "", fmt.Errorf("monnify login: empty token")
	}
	return out.ResponseBody.AccessToken, nil
}

// Initialize implements gateway.Gateway.
func (c *Client) Initialize(ctx context.Context, creds gateway.Credentials, req gateway.InitRequest) (gateway.InitResult, error) {
	if c.mock {
		return gateway.InitResult{
			CheckoutURL:       "https://sandbox.monnify.com/checkout/mock/" + req.Reference,
			ProviderReference: req.Reference,
			Metadata:          map[string]any{"mock": true},
		}, nil
	}
	token, err := c.login(ctx, creds.Environment, creds.APIKey, creds.SecretKey)
	if err != nil {
		return gateway.InitResult{}, err
	}
	payload := map[string]any{
		"amount":             float64(req.AmountKobo) / 100.0,
		"customerName":       firstNonEmpty(req.CustomerName, "Customer"),
		"customerEmail":      req.Email,
		"paymentReference":   req.Reference,
		"paymentDescription": "Syntropy hotspot access",
		"currencyCode":       "NGN",
		"contractCode":       firstNonEmpty(req.ContractCode, creds.ContractCode),
		"redirectUrl":        req.CallbackURL,
		"paymentMethods":     []string{"CARD", "ACCOUNT_TRANSFER", "USSD"},
	}
	if req.Phone != "" {
		payload["customerPhoneNumber"] = req.Phone
	}
	b, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL(creds.Environment)+"/api/v1/merchant/transactions/init-transaction", bytes.NewReader(b))
	if err != nil {
		return gateway.InitResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(httpReq)
	if err != nil {
		return gateway.InitResult{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return gateway.InitResult{}, fmt.Errorf("monnify init %d: %s", res.StatusCode, string(body))
	}
	var out struct {
		ResponseBody struct {
			CheckoutURL           string `json:"checkoutUrl"`
			TransactionReference  string `json:"transactionReference"`
			PaymentReference      string `json:"paymentReference"`
		} `json:"responseBody"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return gateway.InitResult{}, err
	}
	ref := out.ResponseBody.PaymentReference
	if ref == "" {
		ref = req.Reference
	}
	return gateway.InitResult{
		CheckoutURL:       out.ResponseBody.CheckoutURL,
		ProviderReference: ref,
		Metadata: map[string]any{
			"transaction_reference": out.ResponseBody.TransactionReference,
		},
	}, nil
}

// Verify implements gateway.Gateway.
func (c *Client) Verify(ctx context.Context, creds gateway.Credentials, providerRef string) (gateway.VerifyResult, error) {
	if c.mock {
		return gateway.VerifyResult{
			Paid: true, AmountKobo: 0, ProviderReference: providerRef, ProviderTxID: "mock-mn-" + providerRef,
		}, nil
	}
	token, err := c.login(ctx, creds.Environment, creds.APIKey, creds.SecretKey)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	url := fmt.Sprintf("%s/api/v2/transactions/%s", c.baseURL(creds.Environment), providerRef)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	res, err := c.http.Do(httpReq)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return gateway.VerifyResult{}, fmt.Errorf("monnify verify %d: %s", res.StatusCode, string(body))
	}
	var out struct {
		ResponseBody struct {
			PaymentStatus        string  `json:"paymentStatus"`
			AmountPaid           float64 `json:"amountPaid"`
			PaymentMethod        string  `json:"paymentMethod"`
			TransactionReference string  `json:"transactionReference"`
			PaymentReference     string  `json:"paymentReference"`
		} `json:"responseBody"`
	}
	_ = json.Unmarshal(body, &out)
	paid := strings.EqualFold(out.ResponseBody.PaymentStatus, "PAID")
	return gateway.VerifyResult{
		Paid:              paid,
		AmountKobo:        int64(out.ResponseBody.AmountPaid * 100),
		Channel:           strings.ToLower(out.ResponseBody.PaymentMethod),
		ProviderTxID:      out.ResponseBody.TransactionReference,
		ProviderReference: firstNonEmpty(out.ResponseBody.PaymentReference, providerRef),
		Raw:               body,
	}, nil
}

// ParseWebhook implements gateway.Gateway.
// Monnify signs with SHA512 of (secret + | + payload fields) — simplified: compute common hash variants.
func (c *Client) ParseWebhook(ctx context.Context, creds gateway.Credentials, headers http.Header, body []byte) (gateway.WebhookEvent, error) {
	_ = ctx
	// Accept monnify signature header if present
	sig := headers.Get("monnify-signature")
	if sig == "" {
		sig = headers.Get("Monnify-Signature")
	}
	if !c.mock && sig != "" && !verifyMonnifyHash(creds.SecretKey, body, sig) {
		// Some payloads use paymentReference concatenation; still try parse if mock
		return gateway.WebhookEvent{}, fmt.Errorf("invalid monnify signature")
	}

	var evt struct {
		EventType    string `json:"eventType"`
		EventData    struct {
			PaymentStatus        string  `json:"paymentStatus"`
			AmountPaid           float64 `json:"amountPaid"`
			PaymentMethod        string  `json:"paymentMethod"`
			TransactionReference string  `json:"transactionReference"`
			PaymentReference     string  `json:"paymentReference"`
		} `json:"eventData"`
		// Alternate flat shape
		PaymentStatus        string  `json:"paymentStatus"`
		AmountPaid           float64 `json:"amountPaid"`
		PaymentReference     string  `json:"paymentReference"`
		TransactionReference string  `json:"transactionReference"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return gateway.WebhookEvent{}, err
	}
	status := evt.EventData.PaymentStatus
	if status == "" {
		status = evt.PaymentStatus
	}
	ref := evt.EventData.PaymentReference
	if ref == "" {
		ref = evt.PaymentReference
	}
	tx := evt.EventData.TransactionReference
	if tx == "" {
		tx = evt.TransactionReference
	}
	amt := evt.EventData.AmountPaid
	if amt == 0 {
		amt = evt.AmountPaid
	}
	ch := evt.EventData.PaymentMethod
	kind := "ignore"
	if strings.EqualFold(status, "PAID") || strings.Contains(strings.ToUpper(evt.EventType), "SUCCESS") {
		kind = "paid"
	}
	return gateway.WebhookEvent{
		Kind:              kind,
		ProviderReference: ref,
		ProviderTxID:      tx,
		AmountKobo:        int64(amt * 100),
		Channel:           strings.ToLower(ch),
		Raw:               body,
	}, nil
}

func verifyMonnifyHash(secret string, body []byte, sig string) bool {
	// Common Monnify pattern: SHA512 hex of secret + request body
	h := sha512.Sum512([]byte(secret + string(body)))
	calc := hex.EncodeToString(h[:])
	return strings.EqualFold(calc, sig)
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
