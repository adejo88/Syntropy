package agents

import "testing"

func TestHashCodeStable(t *testing.T) {
	a := HashCode("ABC123")
	b := HashCode("abc123")
	if a != b {
		t.Fatal("hash should be case-insensitive")
	}
}
