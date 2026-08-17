package kms

import (
	"bytes"
	"crypto/rand"
	"testing"

	"github.com/google/uuid"
)

func TestLocalProviderRoundTrip(t *testing.T) {
	master := make([]byte, 32)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	p, err := NewLocalProvider(master, "local/test", 1)
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("sk_test_secret_never_logged")
	env, err := p.Encrypt(plain, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(env.Ciphertext, plain) {
		t.Fatal("ciphertext must not equal plaintext")
	}
	if len(env.DEKWrapped) == 0 {
		t.Fatal("expected wrapped DEK")
	}
	got, err := p.Decrypt(env, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("got %q want %q", got, plain)
	}
}

func TestLocalProviderWrongKeyFails(t *testing.T) {
	master1 := make([]byte, 32)
	master2 := make([]byte, 32)
	_, _ = rand.Read(master1)
	_, _ = rand.Read(master2)
	p1, _ := NewLocalProvider(master1, "local/a", 1)
	p2, _ := NewLocalProvider(master2, "local/b", 1)
	env, err := p1.Encrypt([]byte("secret"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p2.Decrypt(env, nil); err == nil {
		t.Fatal("expected decrypt failure with wrong master key")
	}
}

func TestLocalProviderAADRoundTrip(t *testing.T) {
	master := make([]byte, 32)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	p, err := NewLocalProvider(master, "local/test", 1)
	if err != nil {
		t.Fatal(err)
	}
	org := mustParseUUID(t, "22222222-2222-2222-2222-222222222222")
	aad := AAD(org, PurposePaystack)
	plain := []byte("sk_live_bound_to_org")
	env, err := p.Encrypt(plain, aad)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Decrypt(env, aad)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("got %q want %q", got, plain)
	}
}

func TestLocalProviderWrongAADFails(t *testing.T) {
	master := make([]byte, 32)
	_, _ = rand.Read(master)
	p, err := NewLocalProvider(master, "local/test", 1)
	if err != nil {
		t.Fatal(err)
	}
	org := mustParseUUID(t, "33333333-3333-3333-3333-333333333333")
	env, err := p.Encrypt([]byte("secret"), AAD(org, PurposePaystack))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Decrypt(env, AAD(org, PurposeVoucher)); err == nil {
		t.Fatal("expected decrypt failure with wrong purpose")
	}
	other := mustParseUUID(t, "44444444-4444-4444-4444-444444444444")
	if _, err := p.Decrypt(env, AAD(other, PurposePaystack)); err == nil {
		t.Fatal("expected decrypt failure with wrong org")
	}
}

func TestLocalProviderLegacyNilAADStillDecrypts(t *testing.T) {
	master := make([]byte, 32)
	_, _ = rand.Read(master)
	p, err := NewLocalProvider(master, "local/test", 1)
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("legacy-nil-aad-secret")
	env, err := p.Encrypt(plain, nil)
	if err != nil {
		t.Fatal(err)
	}
	org := mustParseUUID(t, "55555555-5555-5555-5555-555555555555")
	got, err := p.Decrypt(env, AAD(org, PurposeRadiusSecret))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("got %q want %q", got, plain)
	}
}

func TestLocalProviderRejectsBadKeyLength(t *testing.T) {
	if _, err := NewLocalProvider([]byte("short"), "id", 1); err == nil {
		t.Fatal("expected error")
	}
}

func mustParseUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
