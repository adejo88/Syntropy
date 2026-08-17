package paystack

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/salanium/syntropy/services/api/internal/gateway"
)

func TestVerifyHMAC(t *testing.T) {
	secret := "sk_test_secret"
	body := []byte(`{"event":"charge.success"}`)
	sig := SignHMAC(secret, body)
	if !VerifyHMAC(secret, body, sig) {
		t.Fatal("expected valid")
	}
	if VerifyHMAC(secret, body, "deadbeef") {
		t.Fatal("expected invalid")
	}
	if VerifyHMAC(secret, body, "") {
		t.Fatal("empty signature must fail")
	}
	if VerifyHMAC(secret, append(body, ' '), sig) {
		t.Fatal("tampered body must fail")
	}
}

func TestParseWebhookRequiresSignature(t *testing.T) {
	ad := NewAdapter(NewClient(false))
	body := []byte(`{"event":"charge.success","data":{"id":1,"reference":"syn_x","amount":10000,"status":"success"}}`)
	_, err := ad.ParseWebhook(context.Background(), gateway.Credentials{SecretKey: "sk"}, http.Header{}, body)
	if err == nil {
		t.Fatal("missing signature must fail in live mode")
	}
	h := http.Header{}
	h.Set("x-paystack-signature", SignHMAC("sk", body))
	evt, err := ad.ParseWebhook(context.Background(), gateway.Credentials{SecretKey: "sk"}, h, body)
	if err != nil {
		t.Fatal(err)
	}
	if evt.Kind != "paid" || evt.ProviderReference != "syn_x" {
		t.Fatalf("got %+v", evt)
	}
}

func TestMockInitialize(t *testing.T) {
	c := NewClient(true)
	out, err := c.Initialize(context.Background(), "sk", InitRequest{Email: "a@b.c", Amount: 100, Reference: "syn_1"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.AuthorizationURL, "/mock/") {
		t.Fatalf("mock url: %s", out.AuthorizationURL)
	}
}
