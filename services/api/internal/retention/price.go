package retention

import (
	"encoding/json"
	"math"
)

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
	if n, ok := v.(json.Number); ok {
		p, e := n.Int64()
		return p, e == nil && p > 0 && p <= 9_000_000_000_000
	}
	n, ok := v.(float64)
	if !ok || n <= 0 || n != math.Trunc(n) || n > 9_000_000_000_000 {
		return 0, false
	}
	return int64(n), true
}
