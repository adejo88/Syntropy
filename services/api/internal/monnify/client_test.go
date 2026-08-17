package monnify

import (
	"context"
	"net/http"
	"testing"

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
