// Package voucherhash stores voucher codes as verifier secrets, not as bare digests.
//
// A batch code is a 50-bit look-up secret. NIST SP 800-63B §5.1.2.2 requires
// look-up secrets with fewer than 112 bits of entropy to be salted and hashed,
// so sha256(code) alone is non-conformant: the digests are cheap to brute-force
// offline, and one shared function lets an attacker attack every org at once.
// The keyed construction here adds a per-org secret that never appears in the
// vouchers table, so a database leak is no longer a self-contained guessing
// contest.
//
// Two deviations from the letter of §5.1.2.2, both forced by the fact that
// redeem finds a voucher by hashing the code the customer typed:
//
//   - the salt is the org id (public) and the real secret is the derived pepper,
//     not a per-row random salt — a per-row salt leaves no equality lookup at
//     all, since the row could only be found by trying every stored salt;
//   - the function is HMAC-SHA256, not a deliberately slow KDF.
//
// The consequence worth stating plainly: anyone holding both the KMS master key
// and the table can still crack codes at hash speed. What the pepper buys is
// isolation — a table leak alone yields nothing, and one org's pepper does not
// open another org's rows. Closing the rest means an HMAC that never leaves a
// KMS, which is a larger change than D4 authorised.
package voucherhash

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"

	"github.com/google/uuid"
	"golang.org/x/crypto/hkdf"
	"io"
)

// info separates the pepper from every other key derived from the same master
// key, so rotating or reusing the KMS master cannot alias these digests.
const info = "syntropy:voucher-code-pepper:v1"

// Hasher derives per-org peppers from a master secret and hashes codes with
// them. It is safe for concurrent use: all state is read after construction.
type Hasher struct {
	master []byte
}

// New returns a Hasher for a 32-byte master secret.
func New(master []byte) (*Hasher, error) {
	if len(master) != 32 {
		return nil, fmt.Errorf("voucherhash: master key must be 32 bytes, got %d", len(master))
	}
	// Copy so a caller mutating its config slice cannot change hashes later.
	k := make([]byte, 32)
	copy(k, master)
	return &Hasher{master: k}, nil
}

// Pepper derives the secret hashing key for one org. The org id is the HKDF
// salt, so each org gets a distinct 32-byte pepper from the same master.
func (h *Hasher) Pepper(orgID uuid.UUID) ([]byte, error) {
	src := hkdf.New(sha256.New, h.master, orgID[:], []byte(info))
	key := make([]byte, 32)
	if _, err := io.ReadFull(src, key); err != nil {
		return nil, fmt.Errorf("voucherhash: derive pepper: %w", err)
	}
	return key, nil
}

// CodeHash is HMAC-SHA256(pepper(org), normalizedCode).
//
// normCode must already be through radiuswriter.NormalizeVoucherCode: the alias
// table is what makes a mistyped code still find its row, and hashing anything
// else silently changes the key space.
func (h *Hasher) CodeHash(orgID uuid.UUID, normCode string) ([]byte, error) {
	if normCode == "" {
		return nil, fmt.Errorf("voucherhash: empty code")
	}
	pepper, err := h.Pepper(orgID)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, pepper)
	mac.Write([]byte(normCode))
	return mac.Sum(nil), nil
}

// LegacyHash is the bare sha256 that pre-keyed rows still carry. It exists so
// readers can fall back to them, and so the fallback can be detected and
// upgraded — not as a format anything new should be written in.
func LegacyHash(normCode string) []byte {
	sum := sha256.Sum256([]byte(normCode))
	return sum[:]
}
