package retention

import "math"

// RenewalPriceKobo reads a positive whole-kobo price from a package snapshot.
// list_price_kobo wins so a one-time promo charge does not become the renewal price.
// A missing, zero, fractional, or non-numeric price is not renewable.
func RenewalPriceKobo(snap map[string]any) (int64, bool) {
	if p, ok := wholeKobo(snap["list_price_kobo"]); ok {
		return p, true
	}
	return wholeKobo(snap["price_kobo"])
}

func wholeKobo(v any) (int64, bool) {
	n, ok := v.(float64)
	if !ok || n <= 0 || n != math.Trunc(n) || n > float64(math.MaxInt64) {
		return 0, false
	}
	return int64(n), true
}
