package platformadmin

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// Regression: with RLS on audit_logs (000058) an app-role insert must still
// chain to the global tail, or audit_chain_verify reports the chain broken.
func TestAuditChainIntactAcrossRLS(t *testing.T) {
	adminPool, app := platformDB(t)
	ctx := context.Background()
	a, b := uuid.New(), uuid.New()
	if _, err := adminPool.Exec(ctx, `INSERT INTO organizations(id, name) VALUES ($1,'Chain A'),($2,'Chain B')`, a, b); err != nil {
		t.Fatal(err)
	}
	if _, err := adminPool.Exec(ctx, `INSERT INTO audit_logs(org_id, actor_type, action) VALUES ($1,'system','test.b')`, b); err != nil {
		t.Fatal(err)
	}
	insert := func(org *uuid.UUID) {
		t.Helper()
		tx, err := app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if org != nil {
			if _, err := tx.Exec(ctx, `SELECT set_config('syntropy.org_id', $1, true)`, org.String()); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(org_id, actor_type, action) VALUES ($1,'system','test.app')`, org); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	insert(&a)
	insert(nil) // platform-scope row from an org-less app connection
	var total, broken int64
	if err := adminPool.QueryRow(ctx, `SELECT total, broken FROM audit_chain_verify()`).Scan(&total, &broken); err != nil {
		t.Fatal(err)
	}
	if total < 3 || broken != 0 {
		t.Fatalf("chain total=%d broken=%d", total, broken)
	}
}
