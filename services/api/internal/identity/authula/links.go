package authula

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lib/pq"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

const linkProvider = "authula"

// PGLinks reads identity_links through the Syntropy pool.
// It has no insert path. local.Links inserts the row when a staff login is linked.
type PGLinks struct {
	pool *pgxpool.Pool
}

// NewPGLinks binds the directory to a pool. A nil pool fails closed.
func NewPGLinks(pool *pgxpool.Pool) *PGLinks {
	return &PGLinks{pool: pool}
}

var _ identity.LinkDirectory = (*PGLinks)(nil)

func (s *PGLinks) db(ctx context.Context) (identity.DB, error) {
	if db, ok := identity.DBFrom(ctx); ok {
		return db, nil
	}
	if s == nil || s.pool == nil {
		return nil, identity.ErrProviderUnavailable
	}
	return s.pool, nil
}

// UserID resolves an Authula subject. An unknown subject is ErrNotLinked.
func (s *PGLinks) UserID(ctx context.Context, subject string) (uuid.UUID, error) {
	db, err := s.db(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if strings.TrimSpace(subject) == "" {
		return uuid.Nil, identity.ErrNotLinked
	}
	var id uuid.UUID
	err = db.QueryRow(ctx, `
		SELECT user_id FROM identity_links
		WHERE provider = $1 AND subject = $2`, linkProvider, subject).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, identity.ErrNotLinked
	}
	if err != nil {
		return uuid.Nil, classify(err)
	}
	return id, nil
}

// Linked reports whether this Syntropy user has an Authula subject.
func (s *PGLinks) Linked(ctx context.Context, userID uuid.UUID) (bool, error) {
	db, err := s.db(ctx)
	if err != nil {
		return false, err
	}
	var linked bool
	err = db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM identity_links
			WHERE provider = $1 AND user_id = $2
		)`, linkProvider, userID).Scan(&linked)
	if err != nil {
		return false, classify(err)
	}
	return linked, nil
}

// Subject returns the Authula user id for a Syntropy user. Unknown is ErrNotLinked.
func (s *PGLinks) Subject(ctx context.Context, userID uuid.UUID) (string, error) {
	db, err := s.db(ctx)
	if err != nil {
		return "", err
	}
	if userID == uuid.Nil {
		return "", identity.ErrNotLinked
	}
	var subject string
	err = db.QueryRow(ctx, `
		SELECT subject FROM identity_links
		WHERE provider = $1 AND user_id = $2`, linkProvider, userID).Scan(&subject)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && strings.TrimSpace(subject) == "") {
		return "", identity.ErrNotLinked
	}
	if err != nil {
		return "", classify(err)
	}
	return subject, nil
}

func classify(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, identity.ErrProviderUnavailable) || providerDown(err) {
		return identity.ErrProviderUnavailable
	}
	return err
}

func providerDown(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var op *net.OpError
	if errors.As(err, &op) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if sqlStateDown(pgErr.Code) {
			return true
		}
	}
	var libpq *pq.Error
	if errors.As(err, &libpq) {
		if sqlStateDown(string(libpq.Code)) {
			return true
		}
	}
	msg := err.Error()
	for _, needle := range []string{
		"connection refused",
		"connection reset",
		"broken pipe",
		"server closed the connection",
		"driver: bad connection",
		"sql: database is closed",
		"dial tcp",
		"no such host",
		"i/o timeout",
		"not currently accepting connections",
		"the database system is shutting down",
		"the database system is starting up",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func sqlStateDown(code string) bool {
	return strings.HasPrefix(code, "08") || code == "57P01" || code == "57P03"
}
