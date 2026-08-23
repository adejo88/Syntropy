package acctsync

import "testing"

func TestQuotaExhausted(t *testing.T) {
	lim := int64(100)
	if QuotaExhausted(99, &lim) {
		t.Fatal("under")
	}
	if !QuotaExhausted(100, &lim) || !QuotaExhausted(101, &lim) {
		t.Fatal("at/over")
	}
	if QuotaExhausted(999, nil) {
		t.Fatal("unlimited")
	}
}
