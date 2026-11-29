package local

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/salanium/syntropy/services/api/internal/identity"
)

type captureDB struct {
	sqls []string
	row  pgx.Row
}

func (c *captureDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	c.sqls = append(c.sqls, sql)
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (c *captureDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	c.sqls = append(c.sqls, sql)
	if c.row != nil {
		return c.row
	}
	return scanRow{err: errors.New("no row")}
}

type scanRow struct {
	err error
}

func (r scanRow) Scan(...any) error { return r.err }

func TestBindUsesContextTransaction(t *testing.T) {
	db := &captureDB{}
	ctx := identity.WithDB(context.Background(), db)
	userID := uuid.New()
	if err := (&Links{}).Bind(ctx, userID, "subject-1"); err != nil {
		t.Fatal(err)
	}
	if len(db.sqls) != 1 || !strings.Contains(db.sqls[0], "INSERT INTO identity_links") {
		t.Fatalf("sqls=%v", db.sqls)
	}
	if err := (&Links{}).Bind(context.Background(), userID, "subject-1"); !errors.Is(err, identity.ErrProviderUnavailable) {
		t.Fatalf("pool fallback: %v", err)
	}
}

func TestDeleteUserUsesContextTransaction(t *testing.T) {
	db := &captureDB{}
	ctx := identity.WithDB(context.Background(), db)
	userID := uuid.New()
	if err := (&Sessions{}).DeleteUser(ctx, userID); err != nil {
		t.Fatal(err)
	}
	if len(db.sqls) != 1 || !strings.Contains(db.sqls[0], "DELETE FROM identity_sessions") {
		t.Fatalf("sqls=%v", db.sqls)
	}
	if err := (&Sessions{}).DeleteUser(context.Background(), userID); !errors.Is(err, identity.ErrProviderUnavailable) {
		t.Fatalf("pool fallback: %v", err)
	}
}
