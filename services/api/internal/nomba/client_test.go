package nomba

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/gateway"
)

func computeTestSignature(body []byte, timestamp, secret string) string {
	var payload struct {
		EventType string `json:"event_type"`
		RequestID string `json:"requestId"`
		Data      struct {
			Merchant    merchantPayload    `json:"merchant"`
			Transaction transactionPayload `json:"transaction"`
		} `json:"data"`
	}
	_ = json.Unmarshal(body, &payload)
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
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestNairaString(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0.00"},
		{100, "1.00"},
		{12345, "123.45"},
		{-50, "0.00"},
	}
	for _, c := range cases {
		if got := nairaString(c.in); got != c.want {
			t.Errorf("nairaString(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestParseAmountKobo(t *testing.T) {
	cases := []struct {
		in   any
		want int64
	}{
		{"100.50", 10050},
		{100.50, 10050},
		{100, 10000},
		{int64(100), 10000},
	}
	for _, c := range cases {
		got, err := parseAmountKobo(c.in)
		if err != nil {
			t.Fatalf("parseAmountKobo(%v) error: %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("parseAmountKobo(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestClientInitialize(t *testing.T) {
	var authCalls, orderCalls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/auth/token/issue":
			authCalls++
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":        "00",
				"description": "Success",
				"data": map[string]any{
					"access_token": "test-token",
					"expiresAt":    time.Now().UTC().Add(time.Hour).Format(time.RFC3339),
				},
			})
		case "/v1/checkout/order":
			orderCalls++
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":        "00",
				"description": "Success",
				"data": map[string]any{
					"checkoutLink":   "https://checkout.nomba.com/test",
					"orderReference": "syn_order_123",
				},
			})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer ts.Close()

	c := NewClient(false)
	c.baseOverride = func(env string) string { return ts.URL } // override for test

	creds := gateway.Credentials{
		AccountID:      uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Provider:       gateway.Nomba,
		Environment:    "test",
		ClientID:       "client-id",
		SecretKey:      "client-secret",
		NombaAccountID: "nomba-account-id",
	}
	res, err := c.Initialize(context.Background(), creds, gateway.InitRequest{
		Email:       "test@example.com",
		AmountKobo:  10000,
		Reference:   "syn_order_123",
		CallbackURL: "https://portal.example.com/cb",
	})
	if err != nil {
		t.Fatalf("Initialize error: %v", err)
	}
	if res.CheckoutURL != "https://checkout.nomba.com/test" {
		t.Errorf("CheckoutURL = %q, want test link", res.CheckoutURL)
	}
	if res.ProviderReference != "syn_order_123" {
		t.Errorf("ProviderReference = %q", res.ProviderReference)
	}
	if authCalls != 1 || orderCalls != 1 {
		t.Errorf("authCalls=%d, orderCalls=%d", authCalls, orderCalls)
	}

	// Second call should reuse cached token.
	_, _ = c.Initialize(context.Background(), creds, gateway.InitRequest{AmountKobo: 20000, Reference: "syn_order_2"})
	if authCalls != 1 {
		t.Errorf("expected token cache reuse, authCalls=%d", authCalls)
	}
}

func TestClientVerify(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/auth/token/issue":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": "00",
				"data": map[string]any{
					"access_token": "test-token",
					"expiresAt":    time.Now().UTC().Add(time.Hour).Format(time.RFC3339),
				},
			})
		case "/v1/checkout/transaction":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":        "00",
				"description": "Success",
				"data": map[string]any{
					"success": true,
					"message": "PAYMENT SUCCESSFUL",
					"order": map[string]any{
						"orderReference": "syn_order_123",
						"amount":         "100.00",
						"currency":       "NGN",
					},
					"transactionDetails": map[string]any{
						"paymentReference": "WEB-ONLINE_C-xxx",
						"status":           "PAYMENT SUCCESSFUL",
					},
				},
			})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer ts.Close()

	c := NewClient(false)
	c.baseOverride = func(env string) string { return ts.URL }

	creds := gateway.Credentials{
		AccountID:      uuid.New(),
		Environment:    "test",
		ClientID:       "c",
		SecretKey:      "s",
		NombaAccountID: "a",
	}
	res, err := c.Verify(context.Background(), creds, "syn_order_123")
	if err != nil {
		t.Fatalf("Verify error: %v", err)
	}
	if !res.Paid {
		t.Errorf("expected Paid=true")
	}
	if res.AmountKobo != 10000 {
		t.Errorf("AmountKobo = %d, want 10000", res.AmountKobo)
	}
	if res.ProviderTxID != "WEB-ONLINE_C-xxx" {
		t.Errorf("ProviderTxID = %q", res.ProviderTxID)
	}
}

func TestParseWebhookSignature(t *testing.T) {
	c := NewClient(false)
	body := []byte(`{
  "event_type": "payment_success",
  "requestId": "9d3b6f1e-2c4a-4e8b-a7d5-1f0c3e9b8a26",
  "data": {
    "merchant": {
      "walletId": "66f2a91c4be7d3a5c1e08b47",
      "walletBalance": 6052,
      "userId": "3c8e1f72-5a9d-4b16-8e2f-7d4c0a9b6e53"
    },
    "terminal": {},
    "transaction": {
      "transactionId": "API-VACT_TRA-3C8E1-a4f7c2d9-6b1e-4f38-9c5a-2e8d7b0f1c64",
      "type": "vact_transfer",
      "time": "2025-09-29T10:51:44Z",
      "responseCode": "",
      "transactionAmount": 10
    },
    "order": {
      "orderReference": "sub-2026-10-0001",
      "currency": "NGN",
      "paymentMethod": "card_payment"
    }
  }
}`)
	timestamp := "2025-09-29T10:51:44Z"
	// Compute expected signature.
	expected := computeTestSignature(body, timestamp, "SampleSignatureKey123")
	headers := http.Header{}
	headers.Set("nomba-signature", expected)
	headers.Set("nomba-timestamp", timestamp)
	creds := gateway.Credentials{
		AccountID:    uuid.New(),
		Environment:  "test",
		SignatureKey: "SampleSignatureKey123",
	}
	evt, err := c.ParseWebhook(context.Background(), creds, headers, body)
	if err != nil {
		t.Fatalf("ParseWebhook error: %v", err)
	}
	if evt.Kind != "paid" {
		t.Errorf("Kind = %q, want paid", evt.Kind)
	}
	if evt.ProviderReference != "sub-2026-10-0001" {
		t.Errorf("ProviderReference = %q", evt.ProviderReference)
	}
	if evt.AmountKobo != 1000 {
		t.Errorf("AmountKobo = %d, want 1000", evt.AmountKobo)
	}
}

func TestParseWebhookInvalidSignature(t *testing.T) {
	c := NewClient(false)
	body := []byte(`{"event_type":"payment_success","requestId":"x","data":{"merchant":{},"transaction":{},"order":{}}}`)
	headers := http.Header{}
	headers.Set("nomba-signature", "bad-sig")
	headers.Set("nomba-timestamp", "2025-01-01T00:00:00Z")
	creds := gateway.Credentials{SignatureKey: "secret"}
	_, err := c.ParseWebhook(context.Background(), creds, headers, body)
	if err == nil {
		t.Fatal("expected invalid signature error")
	}
}

func TestMockPaths(t *testing.T) {
	c := NewClient(true)
	creds := gateway.Credentials{AccountID: uuid.New(), Environment: "test"}
	init, err := c.Initialize(context.Background(), creds, gateway.InitRequest{Reference: "r", AmountKobo: 500})
	if err != nil {
		t.Fatalf("mock Initialize error: %v", err)
	}
	if init.CheckoutURL == "" {
		t.Error("mock Initialize returned empty CheckoutURL")
	}
	vr, err := c.Verify(context.Background(), creds, "r")
	if err != nil {
		t.Fatalf("mock Verify error: %v", err)
	}
	if !vr.Paid {
		t.Error("mock Verify expected Paid=true")
	}
}
