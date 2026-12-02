// Package nomba implements the gateway.Gateway adapter for Nomba.
//
// Docs:
//   - Checkout: https://developer.nomba.com/docs/products/accept-payment/create-checkout-order
//   - Webhooks: https://developer.nomba.com/docs/api-basics/webhook
//   - Auth:     https://developer.nomba.com/docs/getting-started/authentication
package nomba

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/gateway"
)

// Client implements gateway.Gateway for Nomba.
type Client struct {
	http         *http.Client
	mock         bool
	tokens       *tokenCache
	baseOverride func(env string) string
}

// NewClient constructs a Nomba client.
func NewClient(mock bool) *Client {
	return &Client{
		http:   &http.Client{Timeout: 20 * time.Second},
		mock:   mock,
		tokens: newTokenCache(),
	}
}

func (c *Client) Provider() string { return gateway.Nomba }

func (c *Client) baseURL(env string) string {
	if c.baseOverride != nil {
		return c.baseOverride(env)
	}
	if env == "live" {
		return "https://api.nomba.com"
	}
	return "https://sandbox.nomba.com"
}

// tokenCache holds short-lived Nomba access tokens per account/environment.
type tokenCache struct {
	mu     sync.RWMutex
	tokens map[tokenKey]tokenEntry
}

type tokenKey struct {
	accountID uuid.UUID
	env       string
}

type tokenEntry struct {
	token     string
	expiresAt time.Time
}

func newTokenCache() *tokenCache {
	return &tokenCache{tokens: map[tokenKey]tokenEntry{}}
}

func (c *tokenCache) get(accountID uuid.UUID, env string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	ent, ok := c.tokens[tokenKey{accountID: accountID, env: env}]
	if !ok {
		return "", false
	}
	// Refresh with a 5-minute buffer.
	if time.Now().UTC().Add(5 * time.Minute).After(ent.expiresAt) {
		return "", false
	}
	return ent.token, true
}

func (c *tokenCache) set(accountID uuid.UUID, env, token string, expiresAt time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tokens[tokenKey{accountID: accountID, env: env}] = tokenEntry{token: token, expiresAt: expiresAt}
}

// token obtains (and caches) an OAuth2 access token for the given credentials.
func (c *Client) token(ctx context.Context, creds gateway.Credentials) (string, error) {
	if c.mock {
		return "mock-nomba-token", nil
	}
	if creds.ClientID == "" || creds.SecretKey == "" || creds.NombaAccountID == "" {
		return "", fmt.Errorf("nomba client_id, client_secret and account_id are required")
	}
	if tok, ok := c.tokens.get(creds.AccountID, creds.Environment); ok {
		return tok, nil
	}
	body := map[string]string{
		"grant_type":    "client_credentials",
		"client_id":     creds.ClientID,
		"client_secret": creds.SecretKey,
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL(creds.Environment)+"/v1/auth/token/issue", bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("accountId", creds.NombaAccountID)

	res, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("nomba auth %d: %s", res.StatusCode, truncate(raw, 400))
	}
	var out struct {
		Code        string `json:"code"`
		Description string `json:"description"`
		Data        struct {
			AccessToken string    `json:"access_token"`
			ExpiresAt   time.Time `json:"expiresAt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if out.Data.AccessToken == "" {
		return "", fmt.Errorf("nomba auth: empty access_token")
	}
	c.tokens.set(creds.AccountID, creds.Environment, out.Data.AccessToken, out.Data.ExpiresAt)
	return out.Data.AccessToken, nil
}

// Initialize creates a Nomba checkout order.
func (c *Client) Initialize(ctx context.Context, creds gateway.Credentials, req gateway.InitRequest) (gateway.InitResult, error) {
	if c.mock {
		return gateway.InitResult{
			CheckoutURL:       "https://checkout.nomba.com/mock/" + req.Reference,
			ProviderReference: req.Reference,
			Metadata:          map[string]any{"mock": true},
		}, nil
	}
	if req.AmountKobo <= 0 {
		return gateway.InitResult{}, fmt.Errorf("nomba: amount must be positive")
	}
	token, err := c.token(ctx, creds)
	if err != nil {
		return gateway.InitResult{}, err
	}
	payload := map[string]any{
		"order": map[string]any{
			"orderReference": req.Reference,
			"amount":         nairaString(req.AmountKobo),
			"currency":       "NGN",
			"callbackUrl":    req.CallbackURL,
		},
	}
	if req.Email != "" {
		payload["order"].(map[string]any)["customerEmail"] = req.Email
	}
	if req.CustomerName != "" {
		payload["order"].(map[string]any)["customerId"] = req.CustomerName
	}

	b, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL(creds.Environment)+"/v1/checkout/order", bytes.NewReader(b))
	if err != nil {
		return gateway.InitResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("accountId", creds.NombaAccountID)

	res, err := c.http.Do(httpReq)
	if err != nil {
		return gateway.InitResult{}, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return gateway.InitResult{}, fmt.Errorf("nomba checkout %d: %s", res.StatusCode, truncate(raw, 400))
	}
	var out struct {
		Code        string `json:"code"`
		Description string `json:"description"`
		Data        struct {
			CheckoutURL    string `json:"checkoutLink"`
			OrderReference string `json:"orderReference"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return gateway.InitResult{}, err
	}
	if out.Data.CheckoutURL == "" {
		return gateway.InitResult{}, fmt.Errorf("nomba checkout: empty checkoutLink")
	}
	return gateway.InitResult{
		CheckoutURL:       out.Data.CheckoutURL,
		ProviderReference: firstNonEmpty(out.Data.OrderReference, req.Reference),
		Metadata:          map[string]any{},
	}, nil
}

// Verify fetches the checkout transaction and confirms payment.
func (c *Client) Verify(ctx context.Context, creds gateway.Credentials, providerRef string) (gateway.VerifyResult, error) {
	if c.mock {
		return gateway.VerifyResult{
			Paid:              true,
			ProviderReference: providerRef,
			AmountKobo:        10000,
			Currency:          "NGN",
			Environment:       creds.Environment,
			Status:            "success",
		}, nil
	}
	if providerRef == "" {
		return gateway.VerifyResult{}, fmt.Errorf("nomba verify: reference required")
	}
	token, err := c.token(ctx, creds)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	u := c.baseURL(creds.Environment) + "/v1/checkout/transaction"
	q := url.Values{}
	q.Set("idType", "orderReference")
	q.Set("id", providerRef)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"?"+q.Encode(), nil)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("accountId", creds.NombaAccountID)

	res, err := c.http.Do(httpReq)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return gateway.VerifyResult{}, fmt.Errorf("nomba verify %d: %s", res.StatusCode, truncate(raw, 400))
	}
	var out struct {
		Code        string `json:"code"`
		Description string `json:"description"`
		Data        struct {
			Success any    `json:"success"`
			Message string `json:"message"`
			Order   struct {
				OrderReference string `json:"orderReference"`
				Amount         any    `json:"amount"`
				Currency       string `json:"currency"`
			} `json:"order"`
			TransactionDetails struct {
				PaymentReference string `json:"paymentReference"`
				Status           string `json:"status"`
			} `json:"transactionDetails"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return gateway.VerifyResult{}, err
	}
	amountKobo, _ := parseAmountKobo(out.Data.Order.Amount)
	paid := false
	switch v := out.Data.Success.(type) {
	case bool:
		paid = v
	case string:
		paid = strings.EqualFold(v, "true")
	}
	return gateway.VerifyResult{
		Paid:              paid,
		Currency:          out.Data.Order.Currency,
		Environment:       creds.Environment,
		Status:            firstNonEmpty(out.Data.TransactionDetails.Status, out.Data.Message),
		AmountKobo:        amountKobo,
		ProviderReference: firstNonEmpty(out.Data.Order.OrderReference, providerRef),
		ProviderTxID:      out.Data.TransactionDetails.PaymentReference,
		Raw:               raw,
	}, nil
}

// ParseWebhook verifies the HMAC signature and normalizes the event.
func (c *Client) ParseWebhook(ctx context.Context, creds gateway.Credentials, headers http.Header, body []byte) (gateway.WebhookEvent, error) {
	_ = ctx
	sig := firstNonEmpty(headers.Get("nomba-signature"), headers.Get("nomba-sig-value"))
	if sig == "" {
		return gateway.WebhookEvent{}, fmt.Errorf("nomba webhook: missing signature")
	}
	if !c.mock {
		if creds.SignatureKey == "" {
			return gateway.WebhookEvent{}, fmt.Errorf("nomba webhook: signature key not configured")
		}
		timestamp := headers.Get("nomba-timestamp")
		if !verifySignature(creds.SignatureKey, body, timestamp, sig) {
			return gateway.WebhookEvent{}, fmt.Errorf("nomba webhook: invalid signature")
		}
	}
	var payload struct {
		EventType string `json:"event_type"`
		RequestID string `json:"requestId"`
		Data      struct {
			Merchant    merchantPayload    `json:"merchant"`
			Transaction transactionPayload `json:"transaction"`
			Order       orderPayload       `json:"order"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return gateway.WebhookEvent{}, err
	}
	kind := "ignore"
	switch payload.EventType {
	case "payment_success", "order_success":
		kind = "paid"
	case "payment_reversal":
		kind = "dispute"
	}
	amountKobo, _ := parseAmountKobo(payload.Data.Transaction.TransactionAmount)
	return gateway.WebhookEvent{
		AccountID:         creds.AccountID,
		Environment:       creds.Environment,
		EventID:           payload.RequestID,
		Status:            payload.EventType,
		Currency:          payload.Data.Order.Currency,
		OccurredAt:        time.Now().UTC(),
		Kind:              kind,
		ProviderReference: firstNonEmpty(payload.Data.Order.OrderReference, payload.Data.Transaction.MerchantTxRef),
		ProviderTxID:      stringify(payload.Data.Transaction.TransactionID),
		AmountKobo:        amountKobo,
		Channel:           payload.Data.Order.PaymentMethod,
		Raw:               body,
	}, nil
}

type merchantPayload struct {
	UserID   string `json:"userId"`
	WalletID string `json:"walletId"`
}

type transactionPayload struct {
	TransactionID     any    `json:"transactionId"`
	Type              string `json:"type"`
	Time              string `json:"time"`
	ResponseCode      string `json:"responseCode"`
	MerchantTxRef     string `json:"merchantTxRef"`
	TransactionAmount any    `json:"transactionAmount"`
}

type orderPayload struct {
	OrderReference string `json:"orderReference"`
	Currency       string `json:"currency"`
	PaymentMethod  string `json:"paymentMethod"`
}

// verifySignature recomputes the Nomba HMAC signature.
func verifySignature(secret string, body []byte, timestamp, expected string) bool {
	var payload struct {
		EventType string `json:"event_type"`
		RequestID string `json:"requestId"`
		Data      struct {
			Merchant    merchantPayload    `json:"merchant"`
			Transaction transactionPayload `json:"transaction"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return false
	}
	respCode := payload.Data.Transaction.ResponseCode
	if respCode == "null" {
		respCode = ""
	}
	hashingPayload := fmt.Sprintf("%s:%s:%s:%s:%s:%s:%s:%s:%s",
		payload.EventType,
		payload.RequestID,
		payload.Data.Merchant.UserID,
		payload.Data.Merchant.WalletID,
		stringify(payload.Data.Transaction.TransactionID),
		payload.Data.Transaction.Type,
		payload.Data.Transaction.Time,
		respCode,
		timestamp,
	)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(hashingPayload))
	computed := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(computed), []byte(expected))
}

func nairaString(kobo int64) string {
	if kobo < 0 {
		return "0.00"
	}
	return fmt.Sprintf("%d.%02d", kobo/100, kobo%100)
}

func parseAmountKobo(v any) (int64, error) {
	switch n := v.(type) {
	case int64:
		return n * 100, nil
	case int:
		return int64(n) * 100, nil
	case float64:
		return int64(n * 100), nil
	case string:
		f, err := strconv.ParseFloat(n, 64)
		if err != nil {
			return 0, err
		}
		return int64(f * 100), nil
	}
	return 0, fmt.Errorf("unsupported amount type")
}

func stringify(v any) string {
	switch n := v.(type) {
	case string:
		return n
	case int64:
		return strconv.FormatInt(n, 10)
	case int:
		return strconv.Itoa(n)
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return ""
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
