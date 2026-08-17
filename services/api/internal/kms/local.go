package kms

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"
)

// LocalProvider implements envelope encryption with a local AES-256 master key.
// DEK is random per encrypt; master key wraps DEK with AES-GCM.
type LocalProvider struct {
	masterKey  []byte
	keyID      string
	keyVersion int
}

// NewLocalProvider constructs a local KMS. masterKey must be 32 bytes.
func NewLocalProvider(masterKey []byte, keyID string, keyVersion int) (*LocalProvider, error) {
	if len(masterKey) != 32 {
		return nil, fmt.Errorf("master key must be 32 bytes")
	}
	if keyID == "" {
		return nil, fmt.Errorf("key id required")
	}
	if keyVersion < 1 {
		return nil, fmt.Errorf("key version must be >= 1")
	}
	// Copy so callers can zeroize their buffer without affecting us unexpectedly.
	mk := make([]byte, 32)
	copy(mk, masterKey)
	return &LocalProvider{masterKey: mk, keyID: keyID, keyVersion: keyVersion}, nil
}

func (p *LocalProvider) KeyID() string   { return p.keyID }
func (p *LocalProvider) KeyVersion() int { return p.keyVersion }

// Encrypt generates a DEK, encrypts plaintext, wraps DEK with master key.
// aad is authenticated with both the data blob and the wrapped DEK.
func (p *LocalProvider) Encrypt(plaintext, aad []byte) (Envelope, error) {
	dek := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return Envelope{}, fmt.Errorf("generate dek: %w", err)
	}
	defer zero(dek)

	ct, err := aesGCMSeal(dek, plaintext, aad)
	if err != nil {
		return Envelope{}, err
	}
	wrapped, err := aesGCMSeal(p.masterKey, dek, aad)
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{
		Ciphertext: ct,
		DEKWrapped: wrapped,
		KeyID:      p.keyID,
		KeyVersion: p.keyVersion,
	}, nil
}

// Decrypt unwraps DEK and opens ciphertext.
// Tries aad first, then nil AAD so envelopes written before AAD still open.
func (p *LocalProvider) Decrypt(env Envelope, aad []byte) ([]byte, error) {
	pt, err := p.decryptWith(env, aad)
	if err == nil {
		return pt, nil
	}
	if len(aad) == 0 {
		return nil, err
	}
	return p.decryptWith(env, nil)
}

func (p *LocalProvider) decryptWith(env Envelope, aad []byte) ([]byte, error) {
	dek, err := aesGCMOpen(p.masterKey, env.DEKWrapped, aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	defer zero(dek)
	pt, err := aesGCMOpen(dek, env.Ciphertext, aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

func aesGCMSeal(key, plaintext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, aad), nil
}

func aesGCMOpen(key, blob, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(blob) < gcm.NonceSize() {
		return nil, ErrDecrypt
	}
	nonce, ct := blob[:gcm.NonceSize()], blob[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
