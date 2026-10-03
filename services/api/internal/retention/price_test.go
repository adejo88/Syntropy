package retention

import "testing"

func TestRenewalPriceKobo(t *testing.T) {
	if p, ok := RenewalPriceKobo(map[string]any{"price_kobo": float64(5000)}); !ok || p != 5000 {
		t.Fatalf("price %d ok=%v", p, ok)
	}
	if _, ok := RenewalPriceKobo(map[string]any{}); ok {
		t.Fatal("missing price must not renew")
	}
	if _, ok := RenewalPriceKobo(map[string]any{"price_kobo": float64(0)}); ok {
		t.Fatal("zero price must not renew")
	}
	if _, ok := RenewalPriceKobo(map[string]any{"price_kobo": "5000"}); ok {
		t.Fatal("string price must not renew")
	}
	if _, ok := RenewalPriceKobo(map[string]any{"price_kobo": float64(-100)}); ok {
		t.Fatal("negative price must not renew")
	}
	if p, ok := RenewalPriceKobo(map[string]any{"list_price_kobo": float64(8000), "price_kobo": float64(5000)}); !ok || p != 8000 {
		t.Fatalf("list price wins: %d %v", p, ok)
	}
}
