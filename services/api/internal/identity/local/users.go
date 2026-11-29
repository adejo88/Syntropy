package local

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

// Users reads a Syntropy user id by email. It does not check a password.
type Users struct {
	pool *pgxpool.Pool
}

// NewUsers binds the directory to the application pool. A nil pool fails closed.
func NewUsers(pool *pgxpool.Pool) *Users {
	return &Users{pool: pool}
}

var _ identity.UserDirectory = (*Users)(nil)

// Find returns the user id. An unknown email is ErrNotLinked.
func (u *Users) Find(ctx context.Context, email string) (identity.DirectoryUser, error) {
	if u == nil || u.pool == nil {
		return identity.DirectoryUser{}, identity.ErrProviderUnavailable
	}
	email = strings.TrimSpace(email)
	if email == "" {
		return identity.DirectoryUser{}, identity.ErrNotLinked
	}
	var out identity.DirectoryUser
	err := u.pool.QueryRow(ctx, `
		SELECT id
		FROM users
		WHERE email = $1`, email).Scan(&out.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return identity.DirectoryUser{}, identity.ErrNotLinked
	}
	if err != nil {
		return identity.DirectoryUser{}, err
	}
	return out, nil
}
