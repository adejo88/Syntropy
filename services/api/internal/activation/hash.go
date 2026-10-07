// Activation codes are stored as keyed digests, never as plaintext or bare
// SHA-256. The reasoning is the same as voucherhash (NIST SP 800-63B §5.1.2.2):
// a 100-bit code is above the minimum entropy bar but still cheap to test at
// hash speed if the table leaks, so the digest is HMAC-SHA256 under a pepper
// derived from the KMS master key. A database dump alone yields nothing; only
// holding both the master key and the table enables offline guessing.
//
// Unlike vouchers there is no per-org salt here: activation codes are
// platform-scoped, so the pepper is one HKDF derivation from the same master
// with a distinct info string — rotating or reusing the KMS master cannot alias
// these digests with voucher digests.
package activation

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"golang.org/x/crypto/hkdf"
	"io"
)

const pepperInfo = "syntropy:activation-code-pepper:v1"

// Hasher HMACs activation codes under a master-derived pepper.
// Safe for concurrent use: all state is read after construction.
type Hasher struct {
	pepper []byte
}

// New derives the pepper from a 32-byte KMS master secret.
func New(master []byte) (*Hasher, error) {
	if len(master) != 32 {
		return nil, fmt.Errorf("activation: master key must be 32 bytes, got %d", len(master))
	}
	k := make([]byte, 32) // copy so caller mutation cannot change hashes later
	src := hkdf.New(sha256.New, master, []byte("activation-codes"), []byte(pepperInfo))
	if _, err := io.ReadFull(src, k); err != nil {
		return nil, fmt.Errorf("activation: derive pepper: %w", err)
	}
	return &Hasher{pepper: k}, nil
}

// Hash returns HMAC-SHA256(pepper, normCode). normCode must be through
// Normalize — hashing a non-normalized string silently changes the key space.
func (h *Hasher) Hash(normCode string) ([]byte, error) {
	if normCode == "" {
		return nil, fmt.Errorf("activation: empty code")
	}
	mac := hmac.New(sha256.New, h.pepper)
	mac.Write([]byte(normCode))
	return mac.Sum(nil), nil
}
