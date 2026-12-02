package agents

import (
	"context"
	"errors"
	"testing"
)

// A spent single-use code roams with its phone across the routers of one
// site (resumeRedeemed), and a new phone can take it over from a sibling
// router; another site of the same org stays VOUCHER_WRONG_SITE.
func TestRedeemedVoucherRoamsWithinItsSite(t *testing.T) {
	ctx := context.Background()
	kick := &fakeKicker{}
	f, first := takeoverSetup(t, 1, kick, true)

	got, err := f.svc.RedeemVoucher(ctx, f.code, f.otherSlug, tkOld)
	if err != nil || got.EntitlementID != first.EntitlementID || !got.Ready {
		t.Fatalf("sibling router resume: %+v err=%v", got, err)
	}
	if _, err := f.svc.RedeemVoucher(ctx, f.code, f.farSlug, tkOld); !errors.Is(err, ErrWrongSite) {
		t.Fatalf("other site: %v, want ErrWrongSite", err)
	}
	if _, err := f.svc.RedeemVoucher(ctx, f.code, f.farSlug, tkNew); !errors.Is(err, ErrWrongSite) {
		t.Fatalf("a takeover from another site: %v, want ErrWrongSite", err)
	}
	if len(kick.payloads) != 0 {
		t.Fatal("nothing may be kicked from another site")
	}
	got, err = f.svc.RedeemVoucher(ctx, f.code, f.otherSlug, tkNew)
	if err != nil || got.EntitlementID != first.EntitlementID {
		t.Fatalf("takeover at a sibling router: %+v err=%v", got, err)
	}
	if len(kick.payloads) != 1 {
		t.Fatalf("old phone kicked %d times", len(kick.payloads))
	}
}
