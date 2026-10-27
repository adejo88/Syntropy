package monnify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
	if apiKey == "" || secret == "" {
		return "", fmt.Errorf("monnify api key and secret are required")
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
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("monnify login %d: %s", res.StatusCode, truncate(body, 300))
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

// NairaString formats kobo as a 2-decimal naira amount (Monnify wire unit).
func NairaString(kobo int64) string {
	if kobo < 0 {
		kobo = 0
	}
	return fmt.Sprintf("%d.%02d", kobo/100, kobo%100)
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
	contract := firstNonEmpty(req.ContractCode, creds.ContractCode)
	if contract == "" {
		return gateway.InitResult{}, fmt.Errorf("monnify contract code is required")
	}
	payload := map[string]any{
		"amount":             NairaString(req.AmountKobo),
		"customerName":       firstNonEmpty(req.CustomerName, "Customer"),
		"customerEmail":      req.Email,
		"paymentReference":   req.Reference,
		"paymentDescription": firstNonEmpty(req.Description, "WiFi access"),
		"currencyCode":       "NGN",
		"contractCode":       contract,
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
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return gateway.InitResult{}, fmt.Errorf("monnify init %d: %s", res.StatusCode, truncate(body, 400))
	}
	var out struct {
		RequestSuccessful bool `json:"requestSuccessful"`
		ResponseBody      struct {
			CheckoutURL          string `json:"checkoutUrl"`
			TransactionReference string `json:"transactionReference"`
			PaymentReference     string `json:"paymentReference"`
		} `json:"responseBody"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return gateway.InitResult{}, err
	}
	if out.ResponseBody.CheckoutURL == "" {
		return gateway.InitResult{}, fmt.Errorf("monnify init: empty checkoutUrl")
	}
	ref := firstNonEmpty(out.ResponseBody.PaymentReference, req.Reference)
	return gateway.InitResult{
		CheckoutURL:       out.ResponseBody.CheckoutURL,
		ProviderReference: ref,
		Metadata: map[string]any{
			"transaction_reference": out.ResponseBody.TransactionReference,
			"payment_reference":     ref,
		},
	}, nil
}

// Verify implements gateway.Gateway. Uses paymentReference (our merchant ref).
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
	q := url.Values{}
	q.Set("paymentReference", providerRef)
	u := c.baseURL(creds.Environment) + "/api/v2/merchant/transactions/query?" + q.Encode()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	res, err := c.http.Do(httpReq)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return gateway.VerifyResult{}, fmt.Errorf("monnify verify %d: %s", res.StatusCode, truncate(body, 400))
	}
	var out struct {
		ResponseBody struct {
			PaymentStatus        string          `json:"paymentStatus"`
			CurrencyCode         string          `json:"currencyCode"`
			Currency             string          `json:"currency"`
			PaidOn               string          `json:"paidOn"`
			AmountPaid           json.RawMessage `json:"amountPaid"`
			PaymentMethod        string          `json:"paymentMethod"`
			TransactionReference string          `json:"transactionReference"`
			PaymentReference     string          `json:"paymentReference"`
		} `json:"responseBody"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return gateway.VerifyResult{}, err
	}
	paid := IsPaidStatus(out.ResponseBody.PaymentStatus)
	amt, err := ParseNairaToKobo(out.ResponseBody.AmountPaid)
	if err != nil && (paid || strings.EqualFold(out.ResponseBody.PaymentStatus, "PARTIALLY_PAID")) {
		return gateway.VerifyResult{}, err
	}
	paidAt, _ := time.Parse(time.RFC3339Nano, out.ResponseBody.PaidOn)
	if paidAt.IsZero() {
		paidAt, _ = time.Parse("2006-01-02T15:04:05.999-0700", out.ResponseBody.PaidOn)
	}
	return gateway.VerifyResult{
		Paid:     paid,
		PaidAt:   paidAt,
		Currency: firstNonEmpty(out.ResponseBody.CurrencyCode, out.ResponseBody.Currency), Environment: creds.Environment, Status: out.ResponseBody.PaymentStatus,
		AmountKobo:        amt,
		Channel:           strings.ToLower(out.ResponseBody.PaymentMethod),
		ProviderTxID:      out.ResponseBody.TransactionReference,
		ProviderReference: firstNonEmpty(out.ResponseBody.PaymentReference, providerRef),
		Raw:               body,
	}, nil
}

// ParseWebhook implements gateway.Gateway.
// Official hash: SHA-512(clientSecret + raw JSON body), header monnify-signature.
func (c *Client) ParseWebhook(ctx context.Context, creds gateway.Credentials, headers http.Header, body []byte) (gateway.WebhookEvent, error) {
	_ = ctx
	sig := headers.Get("monnify-signature")
	if sig == "" {
		sig = headers.Get("Monnify-Signature")
	}
	if !c.mock {
		if sig == "" || !VerifyHash(creds.SecretKey, body, sig) {
			return gateway.WebhookEvent{}, fmt.Errorf("invalid monnify signature")
		}
	}

	var evt struct {
		EventType string `json:"eventType"`
		EventData struct {
			PaymentStatus        string          `json:"paymentStatus"`
			CurrencyCode         string          `json:"currencyCode"`
			Currency             string          `json:"currency"`
			PaidOn               string          `json:"paidOn"`
			AmountPaid           json.RawMessage `json:"amountPaid"`
			PaymentMethod        string          `json:"paymentMethod"`
			TransactionReference string          `json:"transactionReference"`
			PaymentReference     string          `json:"paymentReference"`
		} `json:"eventData"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return gateway.WebhookEvent{}, err
	}
	status := evt.EventData.PaymentStatus
	kind := "ignore"
	et := strings.ToUpper(evt.EventType)
	if IsPaidStatus(status) || strings.Contains(et, "SUCCESSFUL_TRANSACTION") {
		kind = "paid"
	}
	if strings.Contains(et, "REFUND") || strings.Contains(et, "REVERSED") || strings.EqualFold(status, "REVERSED") {
		kind = "refund"
	}
	amt, _ := ParseNairaToKobo(evt.EventData.AmountPaid)
	currency := firstNonEmpty(evt.EventData.CurrencyCode, evt.EventData.Currency)
	refundStatus := ""
	eventID := ""
	if kind == "refund" {
		eventID = evt.EventData.TransactionReference
		if currency == "" {
			currency = "NGN"
		}
		switch {
		case strings.Contains(et, "FAIL"):
			refundStatus = "failed"
		case strings.Contains(et, "SUCCESSFUL_REFUND"):
			refundStatus = "processed"
		}
	}
	return gateway.WebhookEvent{
		Kind:              kind,
		Status:            refundStatus,
		Currency:          currency,
		EventID:           eventID,
		ProviderReference: evt.EventData.PaymentReference,
		ProviderTxID:      evt.EventData.TransactionReference,
		AmountKobo:        amt,
		Channel:           strings.ToLower(evt.EventData.PaymentMethod),
		Raw:               body,
	}, nil
}

// HashHex is SHA-512 hex of (secret + raw body).
func HashHex(secret string, body []byte) string {
	sum := sha512.Sum512(append([]byte(secret), body...))
	return hex.EncodeToString(sum[:])
}

// VerifyHash is SHA-512 hex of (secret + raw body), compared constant-time.
func VerifyHash(secret string, body []byte, sig string) bool {
	if secret == "" || sig == "" {
		return false
	}
	calc := HashHex(secret, body)
	return hmac.Equal([]byte(strings.ToLower(calc)), []byte(strings.ToLower(sig)))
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

// IsPaidStatus is the single rule for Monnify payment statuses that mean the
// customer paid at least something. OVERPAID counts as paid (Monnify reports
// overpayments under SUCCESSFUL_TRANSACTION webhooks too); callers must still
// compare the amount against the expected price to reject underpayment.
func IsPaidStatus(status string) bool {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "PAID", "OVERPAID":
		return true
	}
	return false
}
