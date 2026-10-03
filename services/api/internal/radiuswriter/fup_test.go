package radiuswriter

import "testing"

func TestFUPRate(t *testing.T) {
	thresh := int64(1000)
	if got := FUPRate("5M/2M", "512k/512k", 999, &thresh); got != "5M/2M" {
		t.Fatalf("under: %s", got)
	}
	if got := FUPRate("5/2", "512k/512k", 1000, &thresh); got != "512k/512k" {
		t.Fatalf("at threshold: %s", got)
	}
	if got := FUPRate("5M/2M", "", 5000, &thresh); got != "5M/2M" {
		t.Fatalf("no fup rate: %s", got)
	}
	if got := FUPRate("5M/2M", "256k/256k", 5000, nil); got != "5M/2M" {
		t.Fatalf("no threshold: %s", got)
	}
	zero := int64(0)
	if got := FUPRate("1M/1M", "256k/256k", 10, &zero); got != "1M/1M" {
		t.Fatalf("zero threshold: %s", got)
	}
}
