package paystack

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"github.com/google/uuid"
	"github.com/salanium/syntropy/services/api/internal/gateway"
	"net/http"
	"testing"
)

func TestRefundEvidenceKeepsStateAndNativeID(t *testing.T) {
	a := NewAdapter(NewClient(false))
	creds := gateway.Credentials{AccountID: uuid.New(), Environment: "live", SecretKey: "fixture-key"}
	for _, status := range []string{"pending", "processing", "processed", "failed", "needs-attention"} {
		body := []byte(`{"event":"refund.` + status + `","data":{"id":9007199254740993,"transaction":{"reference":"original-payment"},"amount":12550,"currency":"NGN","status":"` + status + `"}}`)
		mac := hmac.New(sha512.New, []byte(creds.SecretKey))
		mac.Write(body)
		headers := http.Header{}
		headers.Set("X-Paystack-Signature", hex.EncodeToString(mac.Sum(nil)))
		e, err := a.ParseWebhook(context.Background(), creds, headers, body)
		if err != nil {
			t.Fatal(err)
		}
		if e.Kind != "refund" || e.Status != status || e.EventID != "9007199254740993" || e.ProviderReference != "original-payment" || e.AmountKobo != 12550 || e.Currency != "NGN" || e.AccountID != creds.AccountID {
			t.Fatalf("lost evidence %+v", e)
		}
		headers.Set("X-Paystack-Signature", "invalid")
		if _, err = a.ParseWebhook(context.Background(), creds, headers, body); err == nil {
			t.Fatal("unsigned adjustment accepted")
		}
	}
}
