package activation

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestHashDeterministicAndKeyed(t *testing.T) {
	h1, err := New(make([]byte, 32))
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	code := Normalize("SYA-ABCDE-FGHIJ-KLMNP-QRSTU")

	a, err := h1.Hash(code)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	b, err := h1.Hash(code)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("same input must hash identically (lookup is by equality)")
	}
	if bytes.Equal(a, sha256With(code)) {
		t.Fatal("must not be a bare sha256 of the code")
	}

	// A different master must yield different digests: one leaked database
	// without the KMS key must not enable offline verification of guesses.
	h2, _ := New([]byte("different-master-key-32-bytes!!!"))
	c, _ := h2.Hash(code)
	if bytes.Equal(a, c) {
		t.Fatal("different masters must not alias")
	}
}

func TestHashRejectsBadInput(t *testing.T) {
	if _, err := New(make([]byte, 16)); err == nil {
		t.Fatal("short master must be rejected")
	}
	h, _ := New(make([]byte, 32))
	if _, err := h.Hash(""); err == nil {
		t.Fatal("empty code must be rejected")
	}
}

func sha256With(b string) []byte {
	sum := sha256.Sum256([]byte(b))
	return sum[:]
}
