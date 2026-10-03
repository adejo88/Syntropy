package agents

import "testing"

func TestDebitTotal(t *testing.T) {
	got, err := DebitTotal(150000, 0, 2)
	if err != nil || got != 300000 {
		t.Fatalf("zero unit uses package: %d %v", got, err)
	}
	got, err = DebitTotal(150000, 150000, 2)
	if err != nil || got != 300000 {
		t.Fatalf("exact package: %d %v", got, err)
	}
	if _, err := DebitTotal(150000, 1, 1); err == nil {
		t.Fatal("under-price must fail")
	}
	if _, err := DebitTotal(150000, 150000, 0); err == nil {
		t.Fatal("qty 0")
	}
	if _, err := DebitTotal(1<<60, 1<<60, 8); err == nil {
		t.Fatal("overflow must fail")
	}
}

func TestLegacyHashCodeStable(t *testing.T) {
	a := LegacyHashCode("ABC123")
	b := LegacyHashCode("abc123")
	if a != b {
		t.Fatal("hash should be case-insensitive")
	}
	if LegacyHashCode("Z629N-5KQUM") != LegacyHashCode("z629n5kqum") {
		t.Fatal("hash should ignore dashes")
	}
}
