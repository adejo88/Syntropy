package paystack

import "testing"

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
}
