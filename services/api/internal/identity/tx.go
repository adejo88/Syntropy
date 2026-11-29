package identity

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// DB is the connection a staff password write must use.
// A setup transaction locks the user row. Link and session writes join that
// transaction. A second pool connection waits on the row lock.
type DB interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type dbKey struct{}

// WithDB binds queries in this context to one transaction.
func WithDB(ctx context.Context, db DB) context.Context {
	if db == nil {
		return ctx
	}
	return context.WithValue(ctx, dbKey{}, db)
}

// DBFrom returns the transaction bound by WithDB.
func DBFrom(ctx context.Context) (DB, bool) {
	if ctx == nil {
		return nil, false
	}
	db, ok := ctx.Value(dbKey{}).(DB)
	return db, ok && db != nil
}
