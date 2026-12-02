package outbox

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

func TestSiteNASRefreshWidensVoucherGrants(t *testing.T) {
	f := newTakeoverFixture(t)
	ctx := context.Background()
	var site uuid.UUID
	if err := f.pool.QueryRow(ctx, `SELECT site_id FROM routers WHERE id=$1`, f.router).Scan(&site); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO radcheck(username,attribute,op,value) VALUES($1,'NAS-Identifier','==',$2)`, f.username, f.nas); err != nil {
		t.Fatal(err)
	}
	second := uuid.New()
	nas2 := "syn-s" + second.String()[:10]
	if _, err := f.pool.Exec(ctx, `INSERT INTO routers(id,org_id,site_id,name,portal_slug,nas_identifier) VALUES($1,$2,$3,'R2',$4,$5)`, second, f.org, site, second.String(), nas2); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(f.pool, nil, nil, nil, nil)
	payload, _ := json.Marshal(map[string]string{"site_id": site.String()})
	if err := r.handleSiteNASRefresh(ctx, f.org, payload); err != nil {
		t.Fatal(err)
	}
	var op, v string
	if err := f.pool.QueryRow(ctx, `SELECT op, value FROM radcheck WHERE username=$1 AND attribute='NAS-Identifier'`, f.username).Scan(&op, &v); err != nil {
		t.Fatal(err)
	}
	if op != "=~" || v != "^("+minStr(f.nas, nas2)+"|"+maxStr(f.nas, nas2)+")$" {
		t.Fatalf("NAS check %s %s", op, v)
	}
	var pw string
	if err := f.pool.QueryRow(ctx, `SELECT value FROM radcheck WHERE username=$1 AND attribute='Cleartext-Password'`, f.username).Scan(&pw); err != nil || pw != "keep-me" {
		t.Fatalf("credentials must be untouched: %q %v", pw, err)
	}

	// Another org's site id refreshes nothing for this org.
	other, _ := json.Marshal(map[string]string{"site_id": uuid.NewString()})
	if err := r.handleSiteNASRefresh(ctx, f.org, other); err != nil {
		t.Fatal(err)
	}
	if err := r.handleSiteNASRefresh(ctx, f.org, json.RawMessage(`{"site_id":"nope"}`)); err == nil || !isBadPayload(err) {
		t.Fatalf("bad payload must be terminal, got %v", err)
	}
}

func minStr(a, b string) string {
	if a < b {
		return a
	}
	return b
}

func maxStr(a, b string) string {
	if a > b {
		return a
	}
	return b
}
