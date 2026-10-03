package reports

import (
	"strings"
	"time"
)

// LagosCivilDate is the calendar date of t in Africa/Lagos.
func LagosCivilDate(t time.Time) string {
	loc, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		loc = time.FixedZone("WAT", 3600)
	}
	return t.In(loc).Format("2006-01-02")
}

// ApplyLagosDates rewrites bare timestamp date casts so from/to are Lagos civil dates.
func ApplyLagosDates(query string) string {
	repl := []struct{ old, next string }{
		{"p.paid_at::date", "(p.paid_at AT TIME ZONE 'Africa/Lagos')::date"},
		{"v.redeemed_at::date", "(v.redeemed_at AT TIME ZONE 'Africa/Lagos')::date"},
		{"paid_at::date", "(paid_at AT TIME ZONE 'Africa/Lagos')::date"},
		{"created_at::date", "(created_at AT TIME ZONE 'Africa/Lagos')::date"},
		{"redeemed_at::date", "(redeemed_at AT TIME ZONE 'Africa/Lagos')::date"},
	}
	for _, item := range repl {
		query = strings.ReplaceAll(query, item.old, item.next)
	}
	return query
}
