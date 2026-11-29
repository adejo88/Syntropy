package authula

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
	ok   bool
}

func (c *captureDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	c.sqls = append(c.sqls, sql)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (c *captureDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	c.sqls = append(c.sqls, sql)
	return boolRow{v: c.ok}
}

type boolRow struct {
	v   bool
	err error
}

func (r boolRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != 1 {
		return errors.New("scan dest")
	}
	switch d := dest[0].(type) {
	case *bool:
		*d = r.v
	default:
		return errors.New("scan type")
	}
	return nil
}

func TestLinkedUsesContextTransaction(t *testing.T) {
	db := &captureDB{ok: true}
	ctx := identity.WithDB(context.Background(), db)
	linked, err := (&PGLinks{}).Linked(ctx, uuid.New())
	if err != nil || !linked {
		t.Fatalf("linked=%v err=%v", linked, err)
	}
	if len(db.sqls) != 1 || !strings.Contains(db.sqls[0], "identity_links") {
		t.Fatalf("sqls=%v", db.sqls)
	}
	if _, err = (&PGLinks{}).Linked(context.Background(), uuid.New()); !errors.Is(err, identity.ErrProviderUnavailable) {
		t.Fatalf("pool fallback: %v", err)
	}
}
