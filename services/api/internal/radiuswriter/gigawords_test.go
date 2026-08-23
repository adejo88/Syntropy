package radiuswriter

import "testing"

func TestSplitOctetsGigawords(t *testing.T) {
	cases := []struct {
		in     int64
		lo, hi uint32
	}{
		{0, 0, 0},
		{1, 1, 0},
		{4<<30 - 1, 4<<30 - 1, 0},           // 4GiB-1 fits in 32 bits
		{4 << 30, 0, 1},                     // exactly 4 GiB → 0 + 1 gigaword
		{5 * (1 << 30), uint32(1 << 30), 1}, // 5 GiB
		{1 << 33, 0, 2},
	}
	for _, c := range cases {
		lo, hi := SplitOctetsGigawords(c.in)
		if lo != c.lo || hi != c.hi {
			t.Errorf("SplitOctetsGigawords(%d)=(%d,%d) want (%d,%d)", c.in, lo, hi, c.lo, c.hi)
		}
	}
}

func TestSplitOctetsGigawordsNegativeAndOverflow(t *testing.T) {
	lo, hi := SplitOctetsGigawords(-1)
	if lo != 0 || hi != 0 {
		t.Fatalf("negative must be 0,0 got %d,%d", lo, hi)
	}
}
