package local

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

// dbOrPool uses the transaction bound to the context. The pool is the fallback
// for a request that is not already inside a staff password transaction.
func dbOrPool(ctx context.Context, pool *pgxpool.Pool) (identity.DB, error) {
	if db, ok := identity.DBFrom(ctx); ok {
		return db, nil
	}
	if pool == nil {
		return nil, identity.ErrProviderUnavailable
	}
	return pool, nil
}

// Links inserts identity_links. The Authula package stays select-only.
type Links struct {
	pool *pgxpool.Pool
}

// NewLinks binds the writer to the application pool.
func NewLinks(pool *pgxpool.Pool) *Links {
	return &Links{pool: pool}
}

// Bind links one Syntropy user to one Authula subject.
// A repeat of the same pair succeeds. A conflicting pair is refused.
// A transaction on the context is the connection to use. Setup holds a lock
// on the user row, and a second connection cannot insert the link.
func (l *Links) Bind(ctx context.Context, userID uuid.UUID, subject string) error {
	var pool *pgxpool.Pool
	if l != nil {
		pool = l.pool
	}
	db, err := dbOrPool(ctx, pool)
	if err != nil {
		return err
	}
	subject = strings.TrimSpace(subject)
	if userID == uuid.Nil || subject == "" {
		return identity.ErrNotLinked
	}
	_, err = db.Exec(ctx, `
		INSERT INTO identity_links (user_id, provider, subject)
		VALUES ($1, 'authula', $2)`, userID, subject)
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		var existing string
		qerr := db.QueryRow(ctx, `
			SELECT subject FROM identity_links
			WHERE provider = 'authula' AND user_id = $1`, userID).Scan(&existing)
		if qerr == nil && existing == subject {
			return nil
		}
		if qerr != nil && unavailable(qerr) {
			return identity.ErrProviderUnavailable
		}
		return errors.New("identity link conflicts")
	}
	if unavailable(err) {
		return identity.ErrProviderUnavailable
	}
	return err
}
