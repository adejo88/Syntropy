package opay

import "testing"

func TestParseAmountKobo(t *testing.T) {
	if n, err := parseAmountKobo("150000"); err != nil || n != 150000 {
		t.Fatalf("got %d %v", n, err)
	}
	for _, s := range []string{"-100", "100.50", "0", "", "abc", "1,000", "99999999999999999999"} {
		if _, err := parseAmountKobo(s); err == nil {
			t.Errorf("parseAmountKobo(%q) accepted bad input", s)
		}
	}
}
