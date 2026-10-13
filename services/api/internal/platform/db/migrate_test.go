package db

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestStartupPreservesFinancialPrivileges(t *testing.T) {
	dsn := os.Getenv("FINANCE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated disposable finance test database")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test database")
	}
	if e = syncAppPermissions(dsn); e != nil {
		t.Fatal(e)
	}
	conn, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	for _, check := range [][2]string{{"finance_journals", "INSERT"}, {"finance_lines", "UPDATE"}, {"finance_contracts", "UPDATE"}, {"payments", "DELETE"}, {"wallet_ledger", "UPDATE"}, {"customer_wallet_txns", "DELETE"}, {"audit_logs", "UPDATE"}} {
		var allowed bool
		if e = conn.QueryRowContext(context.Background(), `SELECT has_table_privilege('syntropy_app',$1,$2)`, check[0], check[1]).Scan(&allowed); e != nil {
			t.Fatal(e)
		}
		if allowed {
			t.Fatalf("startup restored forbidden %s on %s", check[1], check[0])
		}
	}
}
