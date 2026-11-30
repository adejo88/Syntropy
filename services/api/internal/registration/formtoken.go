package registration

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
	"time"
)

// Form tokens are the time trap: GET /config issues one, POST must come back
// with it no sooner than MinFillTime and no later than MaxFormAge. The token is
// an HMAC over the issue time, so a bot cannot mint an old-looking one.
const (
	MinFillTime = 3 * time.Second
	MaxFormAge  = 24 * time.Hour
)

var (
	ErrFormToken   = errors.New("registration: invalid form token")
	ErrFormTooFast = errors.New("registration: form submitted too fast")
)

// FormSigner issues and checks form tokens.
type FormSigner struct {
	key []byte
	now func() time.Time
}

// NewFormSigner derives its key from a server secret; it never uses the
// secret directly.
func NewFormSigner(secret []byte) *FormSigner {
	return &FormSigner{key: derive("syntropy-registration-form-v1", secret), now: time.Now}
}

func derive(label string, secret []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(label))
	return m.Sum(nil)
}

// Issue returns a new token stamped now.
func (f *FormSigner) Issue() string {
	var buf [16]byte
	binary.BigEndian.PutUint64(buf[:8], uint64(f.now().Unix()))
	_, _ = rand.Read(buf[8:])
	m := hmac.New(sha256.New, f.key)
	m.Write(buf[:])
	return base64.RawURLEncoding.EncodeToString(buf[:]) + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:16])
}

// Check validates the signature and the fill-time window.
func (f *FormSigner) Check(token string) error {
	body, sig, ok := strings.Cut(token, ".")
	if !ok || len(token) > 128 {
		return ErrFormToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || len(raw) != 16 {
		return ErrFormToken
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return ErrFormToken
	}
	m := hmac.New(sha256.New, f.key)
	m.Write(raw)
	if !hmac.Equal(got, m.Sum(nil)[:16]) {
		return ErrFormToken
	}
	issued := time.Unix(int64(binary.BigEndian.Uint64(raw[:8])), 0)
	age := f.now().Sub(issued)
	if age > MaxFormAge || age < -time.Minute {
		return ErrFormToken
	}
	if age < MinFillTime {
		return ErrFormTooFast
	}
	return nil
}
