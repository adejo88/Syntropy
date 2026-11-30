package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const MinPasswordLength = 10

var (
	// ErrWrongPassword is a failed current-password check.
	ErrWrongPassword = errors.New("current password is wrong")
	// ErrWeakPassword is a new password that is too short.
	ErrWeakPassword = errors.New("password is too short")
	// ErrEmailTaken is a profile email that already belongs to another user.
	ErrEmailTaken = errors.New("email already registered")
)

// Profile is the signed-in user's account.
type Profile struct {
	ID          uuid.UUID  `json:"id"`
	Email       string     `json:"email"`
	DisplayName *string    `json:"display_name,omitempty"`
	MFAEnabled  bool       `json:"mfa_enabled"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
}

// Session is one refresh-token row the user can revoke.
type Session struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Current   bool      `json:"current"`
}

// GetProfile loads the user's account.
func (s *Service) GetProfile(ctx context.Context, userID uuid.UUID) (Profile, error) {
	var p Profile
	err := s.pool.QueryRow(ctx, `
		SELECT id, email, display_name, totp_enabled_at IS NOT NULL, created_at, last_login_at
		FROM users WHERE id = $1
	`, userID).Scan(&p.ID, &p.Email, &p.DisplayName, &p.MFAEnabled, &p.CreatedAt, &p.LastLoginAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrInvalidCredentials
	}
	return p, err
}

// UpdateProfile changes display name and/or email. Email changes require the
// current password.
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, displayName *string, email, currentPassword string) (Profile, error) {
	if displayName == nil && strings.TrimSpace(email) == "" {
		return Profile{}, ErrInvalidInput()
	}
	var (
		curEmail string
		curName  *string
		hash     string
	)
	err := s.pool.QueryRow(ctx, `
		SELECT email, display_name, password_hash FROM users WHERE id = $1 AND status = 'active'
	`, userID).Scan(&curEmail, &curName, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrUserDisabled
	}
	if err != nil {
		return Profile{}, err
	}
	name := curName
	if displayName != nil {
		v := strings.TrimSpace(*displayName)
		if len(v) > 120 {
			return Profile{}, fmt.Errorf("%w: display name is too long", ErrInvalidInput())
		}
		if v == "" {
			name = nil
		} else {
			name = &v
		}
	}
	newEmail := curEmail
	if e := strings.ToLower(strings.TrimSpace(email)); e != "" && e != strings.ToLower(curEmail) {
		if !validProfileEmail(e) {
			return Profile{}, fmt.Errorf("%w: enter a valid email address", ErrInvalidInput())
		}
		if strings.TrimSpace(currentPassword) == "" {
			return Profile{}, fmt.Errorf("%w: current password is required to change email", ErrInvalidInput())
		}
		if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(currentPassword)); err != nil {
			return Profile{}, ErrWrongPassword
		}
		var taken uuid.UUID
		err = s.pool.QueryRow(ctx, `SELECT id FROM users WHERE email = $1 AND id <> $2`, e, userID).Scan(&taken)
		if err == nil {
			return Profile{}, ErrEmailTaken
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return Profile{}, err
		}
		newEmail = e
	}
	if _, err := s.pool.Exec(ctx, `
		UPDATE users SET email = $2, display_name = $3, updated_at = NOW() WHERE id = $1
	`, userID, newEmail, name); err != nil {
		if isUnique(err) {
			return Profile{}, ErrEmailTaken
		}
		return Profile{}, err
	}
	return s.GetProfile(ctx, userID)
}

// ChangePassword sets a new password after checking the current one, and
// revokes every refresh token except currentHash (may be nil).
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, current, next string, currentHash []byte) error {
	if len(next) < MinPasswordLength {
		return ErrWeakPassword
	}
	var hash string
	err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1 AND status = 'active'`, userID).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUserDisabled
	}
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)); err != nil {
		return ErrWrongPassword
	}
	newHash, err := HashPassword(next)
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = NOW() WHERE id = $1`, userID, newHash); err != nil {
		return err
	}
	if currentHash == nil {
		_, err = s.pool.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	} else {
		_, err = s.pool.Exec(ctx, `
			UPDATE refresh_tokens SET revoked_at = NOW()
			WHERE user_id = $1 AND revoked_at IS NULL AND token_hash <> $2
		`, userID, currentHash)
	}
	return err
}

// ListSessions lists unrevoked, unexpired refresh tokens for the user.
func (s *Service) ListSessions(ctx context.Context, userID uuid.UUID, currentHash []byte) ([]Session, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, created_at, expires_at, ($2::bytea IS NOT NULL AND token_hash = $2)
		FROM refresh_tokens
		WHERE user_id = $1 AND revoked_at IS NULL AND expires_at > NOW()
		ORDER BY created_at DESC
	`, userID, currentHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var item Session
		if err := rows.Scan(&item.ID, &item.CreatedAt, &item.ExpiresAt, &item.Current); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// RevokeSession revokes one of the user's refresh tokens.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE refresh_tokens SET revoked_at = NOW()
		WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL
	`, sessionID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound()
	}
	return nil
}

// RevokeOtherSessions revokes every refresh token except currentHash.
func (s *Service) RevokeOtherSessions(ctx context.Context, userID uuid.UUID, currentHash []byte) (int, error) {
	var n int
	if currentHash == nil {
		err := s.pool.QueryRow(ctx, `
			WITH u AS (
				UPDATE refresh_tokens SET revoked_at = NOW()
				WHERE user_id = $1 AND revoked_at IS NULL
				RETURNING 1
			) SELECT count(*) FROM u
		`, userID).Scan(&n)
		return n, err
	}
	err := s.pool.QueryRow(ctx, `
		WITH u AS (
			UPDATE refresh_tokens SET revoked_at = NOW()
			WHERE user_id = $1 AND revoked_at IS NULL AND token_hash <> $2
			RETURNING 1
		) SELECT count(*) FROM u
	`, userID, currentHash).Scan(&n)
	return n, err
}

func validProfileEmail(email string) bool {
	if len(email) < 5 || len(email) > 254 || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	at := strings.LastIndex(email, "@")
	if at < 1 || at == len(email)-1 {
		return false
	}
	return strings.Contains(email[at+1:], ".")
}

func isUnique(err error) bool {
	return err != nil && (strings.Contains(err.Error(), "23505") || strings.Contains(strings.ToLower(err.Error()), "unique"))
}

// ErrInvalidInput is a validation failure. A fresh error so the message can vary.
func ErrInvalidInput() error { return errInvalidInput }

var errInvalidInput = errors.New("invalid input")

// ErrNotFound is a missing session. Fresh function keeps a stable sentinel.
func ErrNotFound() error { return errNotFound }

var errNotFound = errors.New("not found")
