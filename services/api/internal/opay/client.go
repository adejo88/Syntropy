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
	"strconv"
	"strings"
	"time"

	"github.com/salanium/syntropy/services/api/internal/gateway"
	"golang.org/x/crypto/sha3"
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

func publicKey(creds gateway.Credentials) string {
	if creds.PublicKeyO != "" {
		return creds.PublicKeyO
	}
	return creds.PublicKey
}

// Initialize creates a Cashier session.
// Official create auth: Authorization Bearer {PublicKey} + MerchantId.
func (c *Client) Initialize(ctx context.Context, creds gateway.Credentials, req gateway.InitRequest) (gateway.InitResult, error) {
	if c.mock {
		return gateway.InitResult{
			CheckoutURL:       "https://cashier.opaycheckout.com/mock/" + req.Reference,
			ProviderReference: req.Reference,
			Metadata:          map[string]any{"mock": true},
		}, nil
	}
	pk := publicKey(creds)
	if pk == "" || creds.MerchantID == "" {
		return gateway.InitResult{}, fmt.Errorf("opay public key and merchant id are required")
	}
	callback := req.WebhookURL
	if callback == "" {
		callback = req.CallbackURL
	}
	payload := map[string]any{
		"country":   "NG",
		"reference": req.Reference,
		"amount": map[string]any{
			"total":    req.AmountKobo,
			"currency": "NGN",
		},
		"returnUrl":   req.CallbackURL,
		"callbackUrl": callback,
		"cancelUrl":   req.CallbackURL,
		"expireAt":    3600,
		"product": map[string]any{
			"name":        firstNonEmpty(req.Description, "WiFi access"),
			"description": firstNonEmpty(req.Description, "WiFi access"),
		},
		"userInfo": map[string]any{
			"userEmail":  req.Email,
			"userMobile": req.Phone,
			"userName":   firstNonEmpty(req.CustomerName, "Customer"),
		},
	}
	b, _ := json.Marshal(payload)
	url := c.baseURL(creds.Environment) + "/api/v1/international/cashier/create"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return gateway.InitResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+pk)
	httpReq.Header.Set("MerchantId", creds.MerchantID)
	res, err := c.http.Do(httpReq)
	if err != nil {
		return gateway.InitResult{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return gateway.InitResult{}, fmt.Errorf("opay init %d: %s", res.StatusCode, truncate(body, 400))
	}
	var out struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Data    struct {
			CashierUrl string `json:"cashierUrl"`
			OrderNo    string `json:"orderNo"`
			Reference  string `json:"reference"`
			Status     string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return gateway.InitResult{}, err
	}
	if out.Code != "00000" && out.Code != "00" {
		return gateway.InitResult{}, fmt.Errorf("opay init %s: %s", out.Code, out.Message)
	}
	if out.Data.CashierUrl == "" {
		return gateway.InitResult{}, fmt.Errorf("opay init: empty cashierUrl")
	}
	ref := firstNonEmpty(out.Data.Reference, req.Reference)
	return gateway.InitResult{
		CheckoutURL:       out.Data.CashierUrl,
		ProviderReference: ref,
		Metadata: map[string]any{
			"order_no": out.Data.OrderNo,
		},
	}, nil
}

// Verify queries cashier status. Official auth: Bearer HMAC-SHA512(json, secret) + MerchantId.
func (c *Client) Verify(ctx context.Context, creds gateway.Credentials, providerRef string) (gateway.VerifyResult, error) {
	if c.mock {
		return gateway.VerifyResult{
			Paid: true, ProviderReference: providerRef, ProviderTxID: "mock-op-" + providerRef,
		}, nil
	}
	if creds.SecretKey == "" || creds.MerchantID == "" {
		return gateway.VerifyResult{}, fmt.Errorf("opay secret and merchant id are required")
	}
	payload := map[string]any{
		"reference": providerRef,
		"country":   "NG",
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	sig := hmacSHA512Hex(creds.SecretKey, b)
	url := c.baseURL(creds.Environment) + "/api/v1/international/cashier/status"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+sig)
	httpReq.Header.Set("MerchantId", creds.MerchantID)
	res, err := c.http.Do(httpReq)
	if err != nil {
		return gateway.VerifyResult{}, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return gateway.VerifyResult{}, fmt.Errorf("opay verify %d: %s", res.StatusCode, truncate(body, 400))
	}
	var out struct {
		Code string `json:"code"`
		Data struct {
			Status    string `json:"status"`
			OrderNo   string `json:"orderNo"`
			Reference string `json:"reference"`
			Amount    struct {
				Total    int64  `json:"total"`
				Currency string `json:"currency"`
			} `json:"amount"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return gateway.VerifyResult{}, err
	}
	st := strings.ToUpper(out.Data.Status)
	paid := st == "SUCCESS" || st == "SUCCESSFUL"
	return gateway.VerifyResult{
		Paid:     paid,
		Currency: out.Data.Amount.Currency, Environment: creds.Environment, Status: out.Data.Status,
		AmountKobo:        out.Data.Amount.Total,
		ProviderTxID:      out.Data.OrderNo,
		ProviderReference: firstNonEmpty(out.Data.Reference, providerRef),
		Raw:               body,
	}, nil
}

// ParseWebhook validates official HMAC-SHA3-512 of the formatted payload fields.
func (c *Client) ParseWebhook(ctx context.Context, creds gateway.Credentials, headers http.Header, body []byte) (gateway.WebhookEvent, error) {
	_ = ctx
	_ = headers
	var evt struct {
		SHA512  string `json:"sha512"`
		Type    string `json:"type"`
		Payload struct {
			Amount        string `json:"amount"`
			Currency      string `json:"currency"`
			Reference     string `json:"reference"`
			Refunded      bool   `json:"refunded"`
			Status        string `json:"status"`
			Timestamp     string `json:"timestamp"`
			Token         string `json:"token"`
			TransactionID string `json:"transactionId"`
			Channel       string `json:"channel"`
			Instrument    string `json:"instrumentType"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(body, &evt); err != nil {
		return gateway.WebhookEvent{}, err
	}
	if !c.mock {
		if creds.SecretKey == "" || evt.SHA512 == "" {
			return gateway.WebhookEvent{}, fmt.Errorf("invalid opay signature")
		}
		canon := CallbackCanonical(
			evt.Payload.Amount,
			evt.Payload.Currency,
			evt.Payload.Reference,
			evt.Payload.Refunded,
			evt.Payload.Status,
			evt.Payload.Timestamp,
			evt.Payload.Token,
			evt.Payload.TransactionID,
		)
		calc := hmacSHA3_512Hex(creds.SecretKey, []byte(canon))
		if !hmac.Equal([]byte(strings.ToLower(calc)), []byte(strings.ToLower(evt.SHA512))) {
			return gateway.WebhookEvent{}, fmt.Errorf("invalid opay signature")
		}
	}
	kind := "ignore"
	status := evt.Payload.Status
	if strings.EqualFold(status, "SUCCESS") || strings.EqualFold(status, "SUCCESSFUL") {
		kind = "paid"
	}
	if evt.Payload.Refunded {
		kind = "refund"
		status = "processed"
	}
	amt, err := parseAmountKobo(evt.Payload.Amount)
	if err != nil {
		return gateway.WebhookEvent{}, err
	}
	ch := strings.ToLower(firstNonEmpty(evt.Payload.Instrument, evt.Payload.Channel))
	return gateway.WebhookEvent{
		Kind:              kind,
		Status:            status,
		Currency:          evt.Payload.Currency,
		EventID:           evt.Payload.TransactionID,
		ProviderReference: evt.Payload.Reference,
		ProviderTxID:      evt.Payload.TransactionID,
		AmountKobo:        amt,
		Channel:           ch,
		Raw:               body,
	}, nil
}

// CallbackCanonical is the official OPay callback sign string.
func CallbackCanonical(amount, currency, reference string, refunded bool, status, timestamp, token, transactionID string) string {
	rf := "f"
	if refunded {
		rf = "t"
	}
	return fmt.Sprintf(
		`{Amount:"%s",Currency:"%s",Reference:"%s",Refunded:%s,Status:"%s",Timestamp:"%s",Token:"%s",TransactionID:"%s"}`,
		amount, currency, reference, rf, status, timestamp, token, transactionID,
	)
}

func hmacSHA512Hex(secret string, body []byte) string {
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func hmacSHA3_512Hex(secret string, msg []byte) string {
	mac := hmac.New(sha3.New512, []byte(secret))
	mac.Write(msg)
	return hex.EncodeToString(mac.Sum(nil))
}

// parseAmountKobo strictly parses an OPay amount (integer minor units).
// Signs, decimals or any other non-digit input are rejected, as is <= 0.
func parseAmountKobo(s string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("opay: invalid amount %q: %w", s, err)
	}
	if n <= 0 {
		return 0, fmt.Errorf("opay: non-positive amount %q", s)
	}
	return n, nil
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
