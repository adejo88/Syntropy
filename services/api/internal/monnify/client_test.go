package monnify

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/salanium/syntropy/services/api/internal/gateway"
)

func TestNairaString(t *testing.T) {
	if got := NairaString(150000); got != "1500.00" {
		t.Fatalf("got %s", got)
	}
	if got := NairaString(50); got != "0.50" {
		t.Fatalf("got %s", got)
	}
	if NairaToKobo(1500.00) != 150000 {
		t.Fatal("round-trip")
	}
	if NairaToKobo(10.105) != 1011 {
		t.Fatalf("round: %d", NairaToKobo(10.105))
	}
}

func TestParseNairaString(t *testing.T) {
	got, err := ParseNairaString("10.50")
	if err != nil || got != 1050 {
		t.Fatalf("got %d %v", got, err)
	}
	got, err = ParseNairaToKobo([]byte(`"1500.00"`))
	if err != nil || got != 150000 {
		t.Fatalf("quoted: %d %v", got, err)
	}
	got, err = ParseNairaToKobo([]byte(`10`))
	if err != nil || got != 1000 {
		t.Fatalf("int json: %d %v", got, err)
	}
	if _, err := ParseNairaString(""); err == nil {
		t.Fatal("empty")
	}
}

func TestVerifyHashSelf(t *testing.T) {
	secret := "91MUDL9N6U3BQRXBQ2PJ9M0PW4J22M1Y"
	body := []byte(`{"eventType":"SUCCESSFUL_TRANSACTION"}`)
	sum := HashHex(secret, body)
	if !VerifyHash(secret, body, sum) {
		t.Fatal("expected match")
	}
	if VerifyHash(secret, body, "00") {
		t.Fatal("bad sig")
	}
	if VerifyHash(secret, append(body, 'x'), sum) {
		t.Fatal("tamper")
	}
}

func TestParseWebhookRequiresSig(t *testing.T) {
	c := NewClient(false)
	body := []byte(`{"eventType":"SUCCESSFUL_TRANSACTION","eventData":{"paymentStatus":"PAID","amountPaid":10,"paymentReference":"syn_1","transactionReference":"MNFY|1"}}`)
	_, err := c.ParseWebhook(context.Background(), gateway.Credentials{SecretKey: "sec"}, http.Header{}, body)
	if err == nil {
		t.Fatal("missing sig")
	}
	h := http.Header{}
	h.Set("monnify-signature", HashHex("sec", body))
	evt, err := c.ParseWebhook(context.Background(), gateway.Credentials{SecretKey: "sec"}, h, body)
	if err != nil {
		t.Fatal(err)
	}
	if evt.Kind != "paid" || evt.ProviderReference != "syn_1" {
		t.Fatalf("%+v", evt)
	}
}

func TestSuccessfulRefundWebhookIsProcessed(t *testing.T) {
	c := NewClient(true)
	body := []byte(`{"eventType":"SUCCESSFUL_REFUND","eventData":{"paymentStatus":"REVERSED","currency":"NGN","amountPaid":"100.00","transactionReference":"MNFY|1","paymentReference":"syn_1"}}`)
	evt, err := c.ParseWebhook(context.Background(), gateway.Credentials{}, nil, body)
	if err != nil {
		t.Fatal(err)
	}
	if evt.Kind != "refund" || evt.Status != "processed" || evt.Currency != "NGN" || evt.EventID != "MNFY|1" || evt.ProviderReference != "syn_1" || evt.AmountKobo != 10000 {
		t.Fatalf("%+v", evt)
	}
	failed := []byte(`{"eventType":"FAILED_REFUND","eventData":{"currency":"NGN","amountPaid":"100.00","transactionReference":"MNFY|2","paymentReference":"syn_2"}}`)
	evt, err = c.ParseWebhook(context.Background(), gateway.Credentials{}, nil, failed)
	if err != nil {
		t.Fatal(err)
	}
	if evt.Kind != "refund" || evt.Status != "failed" {
		t.Fatalf("failed refund must not cut access: %+v", evt)
	}
}

type financeTransport func(*http.Request) (*http.Response, error)

func (f financeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVerifiedCurrencyAndIncompleteCollections(t *testing.T) {
	for _, tc := range []struct {
		currencyField, status string
		paid                  bool
	}{
		{"currency", "PAID", true}, {"currencyCode", "OVERPAID", true}, {"currencyCode", "PARTIALLY_PAID", false},
	} {
		t.Run(tc.currencyField+tc.status, func(t *testing.T) {
			c := NewClient(false)
			c.http.Transport = financeTransport(func(r *http.Request) (*http.Response, error) {
				body := `{"responseBody":{"accessToken":"local-test-token"}}`
				if r.Method == http.MethodGet {
					body = fmt.Sprintf(`{"responseBody":{"paymentStatus":%q,%q:"NGN","amountPaid":"1200.29","paymentReference":"syn_1","transactionReference":"MNFY|1","paidOn":"2026-10-09T10:20:30.000+0000"}}`, tc.status, tc.currencyField)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			got, err := c.Verify(context.Background(), gateway.Credentials{APIKey: "test", SecretKey: "test", Environment: "live"}, "syn_1")
			if err != nil {
				t.Fatal(err)
			}
			if got.Paid != tc.paid || got.Currency != "NGN" || got.AmountKobo != 120029 || got.Environment != "live" || !got.PaidAt.Equal(time.Date(2026, 10, 9, 10, 20, 30, 0, time.UTC)) {
				t.Fatalf("unexpected verified evidence: %+v", got)
			}
		})
	}
	if got := NairaString(9223372036854775807); got != "92233720368547758.07" {
		t.Fatalf("precision lost: %s", got)
	}
}
