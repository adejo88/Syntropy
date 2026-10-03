package payments

import (
	"fmt"
	"strings"
	"time"
)

// MinChargeKobo matches the package price floor (50 NGN).
const MinChargeKobo int64 = 5000

// DiscountedKobo applies a 1–100 percent discount in integer kobo, half-up.
// A result under MinChargeKobo is rejected.
func DiscountedKobo(price int64, percent int) (int64, error) {
	if price <= 0 || percent < 1 || percent > 100 {
		return 0, fmt.Errorf("%w: promo percent", ErrInvalidInput)
	}
	charged := (price*int64(100-percent) + 50) / 100
	if charged < MinChargeKobo {
		return 0, fmt.Errorf("%w: discounted price is below the minimum", ErrInvalidInput)
	}
	return charged, nil
}

// PromoOffer is the package's configured code.
type PromoOffer struct {
	Code            string
	Percent         int
	ExpiresAt       *time.Time
	MaxRedemptions  *int
	PaidRedemptions int
}

// ApplyPromo charges listPrice unless entered matches a live offer.
// An empty code leaves the list price unchanged.
// A wrong, expired, or exhausted code returns ErrInvalidInput and no charge.
func ApplyPromo(listPrice int64, offer PromoOffer, entered string, now time.Time) (charged int64, applied bool, err error) {
	entered = strings.TrimSpace(entered)
	if entered == "" {
		return listPrice, false, nil
	}
	if offer.Code == "" || !strings.EqualFold(entered, strings.TrimSpace(offer.Code)) {
		return 0, false, ErrPromo
	}
	if offer.ExpiresAt != nil && !offer.ExpiresAt.After(now) {
		return 0, false, ErrPromo
	}
	if offer.MaxRedemptions != nil && offer.PaidRedemptions >= *offer.MaxRedemptions {
		return 0, false, ErrPromo
	}
	if offer.Percent < 1 || offer.Percent > 100 {
		return 0, false, ErrPromo
	}
	charged, err = DiscountedKobo(listPrice, offer.Percent)
	if err != nil {
		return 0, false, err
	}
	return charged, true, nil
}
