package kms

import "fmt"

// Envelope is ciphertext plus wrapped data-encryption key metadata.
type Envelope struct {
	Ciphertext []byte
	DEKWrapped []byte
	KeyID      string
	KeyVersion int
}

// Provider encrypts and decrypts secrets with envelope encryption.
type Provider interface {
	Encrypt(plaintext []byte) (Envelope, error)
	Decrypt(env Envelope) ([]byte, error)
	KeyID() string
	KeyVersion() int
}

// ErrDecrypt is returned when ciphertext cannot be opened.
var ErrDecrypt = fmt.Errorf("kms: decrypt failed")
