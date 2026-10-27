package accounting

import (
	"testing"
	"time"
)

func TestDateRangeAndCSV(t *testing.T) {
	p, e := DateRange("2026-10-01", "2026-10-09", time.Now())
	if e != nil || p.Start.Format(time.RFC3339) != "2026-10-01T00:00:00+01:00" || p.End.Day() != 10 {
		t.Fatalf("Lagos inclusive range: %+v %v", p, e)
	}
	for _, pair := range [][2]string{{"2026-10-09", "2026-10-01"}, {"2026-02-30", "2026-03-01"}, {"2024-01-01", "2026-01-01"}, {"", "2026-10-01"}} {
		if _, e := DateRange(pair[0], pair[1], time.Now()); e == nil {
			t.Fatalf("accepted %v", pair)
		}
	}
	for _, s := range []string{"=SUM(A1)", " +123", "\t@cmd", "-1"} {
		if csvCell(s) != "'"+s {
			t.Fatalf("unsafe CSV %q", s)
		}
	}
	if csvCell("receipt-1") != "receipt-1" || csvCell("") != "" {
		t.Fatal("ordinary CSV altered")
	}
}
