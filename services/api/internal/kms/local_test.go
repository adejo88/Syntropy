package kms

import (
	"bytes"
	"crypto/rand"
	"testing"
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
	env, err := p.Encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(env.Ciphertext, plain) {
		t.Fatal("ciphertext must not equal plaintext")
	}
	if len(env.DEKWrapped) == 0 {
		t.Fatal("expected wrapped DEK")
	}
	got, err := p.Decrypt(env)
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
	env, err := p1.Encrypt([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p2.Decrypt(env); err == nil {
		t.Fatal("expected decrypt failure with wrong master key")
	}
}

func TestLocalProviderRejectsBadKeyLength(t *testing.T) {
	if _, err := NewLocalProvider([]byte("short"), "id", 1); err == nil {
		t.Fatal("expected error")
	}
}
