package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/kms"
)

// RFC 6238 TOTP: SHA-1, 6 digits, 30 s steps, ±1 step of clock skew.

var (
	// ErrMFARequired means the account has TOTP on and no code was sent.
	ErrMFARequired = errors.New("mfa code required")
	// ErrMFAInvalid means the code was wrong, reused, or could not be checked.
	ErrMFAInvalid = errors.New("mfa code invalid")
)

const totpStep = 30

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret returns 20 random bytes.
func NewTOTPSecret() ([]byte, error) {
	b := make([]byte, 20)
	_, err := rand.Read(b)
	return b, err
}

// TOTPSecretString is the base32 form an authenticator app takes.
func TOTPSecretString(secret []byte) string { return b32.EncodeToString(secret) }

// TOTPURI is the otpauth:// enrollment URI.
func TOTPURI(issuer, account string, secret []byte) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{"secret": {TOTPSecretString(secret)}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// TOTPCode is the code for a step.
func TOTPCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

// VerifyTOTP returns the matched step, or -1.
func VerifyTOTP(secret []byte, code string, now time.Time) int64 {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return -1
	}
	cur := now.Unix() / totpStep
	for _, s := range []int64{cur, cur - 1, cur + 1} {
		if hmac.Equal([]byte(TOTPCode(secret, s)), []byte(code)) {
			return s
		}
	}
	return -1
}

func totpAAD(userID uuid.UUID) []byte { return []byte("totp:" + userID.String()) }

// SealTOTP encrypts a secret for a user.
func SealTOTP(p kms.Provider, userID uuid.UUID, secret []byte) (kms.Envelope, error) {
	return p.Encrypt(secret, totpAAD(userID))
}

// OpenTOTP decrypts a user's secret.
func OpenTOTP(p kms.Provider, userID uuid.UUID, env kms.Envelope) ([]byte, error) {
	return p.Decrypt(env, totpAAD(userID))
}

// TOTPState is the stored state for a user.
type TOTPState struct {
	Env       kms.Envelope
	HasSecret bool
	Enabled   bool
	LastStep  *int64
}

// LoadTOTP reads a user's TOTP state.
func LoadTOTP(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID) (TOTPState, error) {
	var st TOTPState
	var enabled *time.Time
	var keyID *string
	var keyVer *int
	err := pool.QueryRow(ctx, `SELECT totp_ciphertext, totp_dek, totp_key_id, totp_key_version, totp_enabled_at, totp_last_step
		FROM users WHERE id = $1`, userID).Scan(&st.Env.Ciphertext, &st.Env.DEKWrapped, &keyID, &keyVer, &enabled, &st.LastStep)
	if err != nil {
		return st, err
	}
	if keyID != nil {
		st.Env.KeyID = *keyID
	}
	if keyVer != nil {
		st.Env.KeyVersion = *keyVer
	}
	st.HasSecret = len(st.Env.Ciphertext) > 0
	st.Enabled = enabled != nil && st.HasSecret
	return st, nil
}

// CheckTOTP verifies a code against the stored secret and consumes its step,
// so the same code cannot be used twice.
func CheckTOTP(ctx context.Context, pool *pgxpool.Pool, p kms.Provider, userID uuid.UUID, st TOTPState, code string, now time.Time) error {
	if p == nil || !st.HasSecret {
		return ErrMFAInvalid
	}
	secret, err := OpenTOTP(p, userID, st.Env)
	if err != nil {
		return ErrMFAInvalid
	}
	step := VerifyTOTP(secret, code, now)
	if step < 0 {
		return ErrMFAInvalid
	}
	tag, err := pool.Exec(ctx, `UPDATE users SET totp_last_step = $2
		WHERE id = $1 AND (totp_last_step IS NULL OR totp_last_step < $2)`, userID, step)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrMFAInvalid
	}
	return nil
}
