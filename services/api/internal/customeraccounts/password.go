package customeraccounts

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"fmt"
	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
	"strings"
	"unicode/utf8"
)

//go:embed common-passwords.txt
var commonPasswords string
var blockedPasswords = func() map[string]struct{} {
	out := make(map[string]struct{})
	for _, p := range strings.Fields(commonPasswords) {
		out[p] = struct{}{}
	}
	for _, p := range []string{"correct horse battery staple", "syntropypassword", "syntropy123456789"} {
		out[p] = struct{}{}
	}
	return out
}()

// Passwords are NFC-normalized consistently before validation and hashing.
// Parameters are encoded and bounded on verification to avoid corrupt hashes
// causing attacker-controlled memory allocations.
func password(raw string) (string, error) {
	if !utf8.ValidString(raw) || len(raw) > 1024 {
		return "", errPassword
	}
	p := norm.NFC.String(raw)
	n := utf8.RuneCountInString(p)
	if n < 15 || n > 128 {
		return "", errPassword
	}
	weak := strings.ToLower(strings.TrimSpace(p))
	if _, blocked := blockedPasswords[weak]; blocked {
		return "", errPassword
	}
	for _, v := range []string{"passwordpassword", "password123456789", "123456789012345", "1234567890123456", "qwertyuiopasdfgh", "letmeinletmeinletmein", "iloveyouiloveyou"} {
		if weak == v {
			return "", errPassword
		}
	}
	for size := 1; size <= len(weak)/2; size++ {
		if len(weak)%size == 0 && strings.Repeat(weak[:size], len(weak)/size) == weak {
			if _, blocked := blockedPasswords[weak[:size]]; blocked {
				return "", errPassword
			}
		}
	}
	if weak == "" {
		return "", errPassword
	}
	if len(strings.Trim(weak, string([]rune(weak)[0]))) == 0 {
		return "", errPassword
	}
	return p, nil
}
func hashPassword(raw string) (string, error) {
	p, err := password(raw)
	if err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	if _, err = rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(p), salt, 2, 19*1024, 1, 32)
	return fmt.Sprintf("$argon2id$v=19$m=19456,t=2,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash)), nil
}
func verifyPassword(raw, encoded string) bool {
	if len(raw) > 1024 || !utf8.ValidString(raw) {
		return false
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=19456,t=2,p=1" {
		return false
	}
	salt, e1 := base64.RawStdEncoding.DecodeString(parts[4])
	want, e2 := base64.RawStdEncoding.DecodeString(parts[5])
	if e1 != nil || e2 != nil || len(salt) != 16 || len(want) != 32 {
		return false
	}
	got := argon2.IDKey([]byte(norm.NFC.String(raw)), salt, 2, 19*1024, 1, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}
func token() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func digest(raw string) []byte { b := sha256.Sum256([]byte(raw)); return b[:] }
func csrf(raw string) string {
	return base64.RawURLEncoding.EncodeToString(digest("syntropy-customer-csrf:" + raw))
}
func normalizePhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if !strings.ContainsRune(" +()-", r) {
			return ""
		}
	}
	s := b.String()
	if strings.HasPrefix(s, "234") && len(s) == 13 {
		s = "0" + s[3:]
	} else if len(s) == 10 && s[0] != '0' {
		s = "0" + s
	}
	if len(s) != 11 || s[0] != '0' {
		return ""
	}
	return s
}
