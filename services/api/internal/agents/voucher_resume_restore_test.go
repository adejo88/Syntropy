package agents

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

type fakeRestore struct{ issued []uuid.UUID }

func (f *fakeRestore) IssueToken(_ context.Context, id uuid.UUID) (string, error) {
	f.issued = append(f.issued, id)
	return "restore-" + id.String()[:8], nil
}

// A phone that comes back by re-entering its code must leave with a fresh
// restore token too, or the next drop strands it without one (the captive
// mini-browser keeps no storage between visits).
func TestVoucherResumeIssuesRestoreToken(t *testing.T) {
	pool := isolationDB(t)
	ctx := context.Background()
	const mac = "AA:AA:AA:AA:AB:01"
	for _, c := range []struct {
		name string
		max  int // 1 -> resumeRedeemed, 2 -> resumeMatchingGrant
	}{{"spent code", 1}, {"shared code with a free slot", 2}} {
		f := newMultiGrantFixture(t, pool, c.max)
		rs := &fakeRestore{}
		f.svc = f.svc.WithRestore(rs)
		first, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, mac)
		if err != nil {
			t.Fatal(err)
		}
		f.activate(t, first.EntitlementID, mac)
		got, err := f.svc.RedeemVoucher(ctx, f.code, f.slug, mac)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got.EntitlementID != first.EntitlementID || !got.Restored {
			t.Fatalf("%s: resumed %s restored=%v", c.name, got.EntitlementID, got.Restored)
		}
		if want := "restore-" + first.EntitlementID.String()[:8]; got.RestoreToken != want {
			t.Fatalf("%s: restore token %q, want %q", c.name, got.RestoreToken, want)
		}
	}
}
