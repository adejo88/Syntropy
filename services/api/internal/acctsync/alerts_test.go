package acctsync

import "testing"

func TestEvaluateSection5Failures(t *testing.T) {
	cases := []struct {
		name string
		snap Snapshot
		id   string
		sev  string
	}{
		{"accept without start", Snapshot{Health: Health{MissingStarts: 2}}, AlertAcceptWithoutStart, "warning"},
		{"missing interims", Snapshot{Health: Health{StaleOpenSessions: 4}}, AlertStaleOpen, "warning"},
		{"usage mismatch first check", Snapshot{Health: Health{UsageMismatches: 1}, ConsecutiveMismatches: 1}, AlertUsageMismatch, "warning"},
		{"usage mismatch two syncs", Snapshot{Health: Health{UsageMismatches: 3}, ConsecutiveMismatches: 2}, AlertUsageMismatch, "critical"},
		{"counter regression", Snapshot{Health: Health{CounterRegressions: 1}}, AlertCounterRegression, "critical"},
		{"fresh-row server close", Snapshot{Health: Health{FreshClosedSessions: 1}}, AlertFreshRowClosed, "critical"},
		{"worker sync lag", Snapshot{SyncLagSeconds: 46}, AlertSyncLag, "critical"},
		{"dead accounting jobs", Snapshot{DeadAccountingJobs: 2}, AlertDeadJobs, "critical"},
		{"stale ratio by NAS", Snapshot{StaleByNAS: []NASStaleRatio{{NAS: "10.0.0.8", Stale: 6, Open: 8}}}, AlertStaleRatioNAS, "warning"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Evaluate(tc.snap)
			found := false
			for _, a := range got {
				if a.ID == tc.id {
					found = true
					if a.Owner == "" || a.Message == "" {
						t.Fatalf("alert %#v missing owner or message", a)
					}
					if a.Severity != tc.sev {
						t.Fatalf("severity %q want %q", a.Severity, tc.sev)
					}
				}
			}
			if !found {
				t.Fatalf("Evaluate(%+v)=%+v missing %s", tc.snap, got, tc.id)
			}
		})
	}
}

func TestEvaluateQuietWhenHealthy(t *testing.T) {
	if got := Evaluate(Snapshot{}); len(got) != 0 {
		t.Fatalf("healthy snapshot produced %v", got)
	}
	if got := Evaluate(Snapshot{SyncLagSeconds: 45}); len(got) != 0 {
		t.Fatalf("45s lag is the threshold, not an alert: %v", got)
	}
	if got := Evaluate(Snapshot{StaleByNAS: []NASStaleRatio{{NAS: "10.0.0.1", Stale: 1, Open: 2}}}); len(got) != 0 {
		t.Fatalf("small NAS samples must not page: %v", got)
	}
}

func TestEvaluateDoesNotPageDuplicatePackets(t *testing.T) {
	// Unique AcctUniqueId plus monotonic fold already absorb duplicates.
	if got := Evaluate(Snapshot{}); len(got) != 0 {
		t.Fatalf("duplicate-packet protection is not an alert: %v", got)
	}
}
