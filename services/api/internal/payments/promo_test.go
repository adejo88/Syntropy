package payments

import (
	"errors"
	"testing"
	"time"
)

func TestDiscountedKobo(t *testing.T) {
	got, err := DiscountedKobo(10_000, 10)
	if err != nil || got != 9_000 {
		t.Fatalf("10%% of 10000: %d %v", got, err)
	}
	// Half-up: 101 * 50% = 50.5 → 51, but that is under the floor.
	if _, err := DiscountedKobo(101, 50); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("under floor: %v", err)
	}
	got, err = DiscountedKobo(20_001, 50)
	if err != nil || got != 10_001 {
		t.Fatalf("half-up: %d %v", got, err)
	}
	if _, err := DiscountedKobo(10_000, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("zero percent: %v", err)
	}
	if _, err := DiscountedKobo(10_000, 101); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("over percent: %v", err)
	}
	// 50% of 9998 kobo rounds to 4999 and must be rejected.
	if _, err := DiscountedKobo(9_998, 50); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("4999 floor: %v", err)
	}
}

func TestApplyPromo(t *testing.T) {
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	max := 2
	offer := PromoOffer{Code: "Launch", Percent: 20, ExpiresAt: &later, MaxRedemptions: &max, PaidRedemptions: 1}

	charged, applied, err := ApplyPromo(10_000, offer, "", now)
	if err != nil || applied || charged != 10_000 {
		t.Fatalf("empty code: %d applied=%v %v", charged, applied, err)
	}
	charged, applied, err = ApplyPromo(10_000, offer, " launch ", now)
	if err != nil || !applied || charged != 8_000 {
		t.Fatalf("match: %d applied=%v %v", charged, applied, err)
	}
	if _, _, err := ApplyPromo(10_000, offer, "nope", now); !errors.Is(err, ErrPromo) {
		t.Fatalf("wrong code: %v", err)
	}
	past := now.Add(-time.Second)
	expired := offer
	expired.ExpiresAt = &past
	if _, _, err := ApplyPromo(10_000, expired, "launch", now); !errors.Is(err, ErrPromo) {
		t.Fatalf("expired: %v", err)
	}
	full := offer
	full.PaidRedemptions = 2
	if _, _, err := ApplyPromo(10_000, full, "launch", now); !errors.Is(err, ErrPromo) {
		t.Fatalf("cap: %v", err)
	}
	open := offer
	open.MaxRedemptions = nil
	open.ExpiresAt = nil
	open.PaidRedemptions = 100
	charged, applied, err = ApplyPromo(10_000, open, "LAUNCH", now)
	if err != nil || !applied || charged != 8_000 {
		t.Fatalf("unlimited: %d %v", charged, err)
	}
}
