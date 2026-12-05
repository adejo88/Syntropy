package acctsync

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/metrics"
)

// Alert is one named accounting condition from the recovery-plan failure matrix.
// Counts are evidence, not customer connection states.
type Alert struct {
	ID       string `json:"id"`
	Owner    string `json:"owner"`
	Severity string `json:"severity"`
	Count    int    `json:"count"`
	Message  string `json:"message"`
}

// NASStaleRatio is open versus stale accounting rows on one NAS.
type NASStaleRatio struct {
	NAS   string `json:"nas"`
	Stale int    `json:"stale"`
	Open  int    `json:"open"`
}

// Snapshot is the evidence Evaluate turns into named alerts.
type Snapshot struct {
	Health
	SyncLagSeconds        int
	DeadAccountingJobs    int
	StaleByNAS            []NASStaleRatio
	ConsecutiveMismatches int
}

const (
	AlertAcceptWithoutStart = "accounting.accept_without_start"
	AlertStaleOpen          = "accounting.stale_open"
	AlertUsageMismatch      = "accounting.usage_mismatch"
	AlertCounterRegression  = "accounting.counter_regression"
	AlertFreshRowClosed     = "accounting.fresh_row_closed"
	AlertSyncLag            = "accounting.sync_lag"
	AlertDeadJobs           = "accounting.dead_jobs"
	AlertStaleRatioNAS      = "accounting.stale_ratio_nas"
)

const syncLagAlertAfter = 45 * time.Second

// Evaluate maps a health snapshot onto the Section 5 failure alerts.
// Duplicate packets and >4 GiB wraps are prevented by unique session keys and
// the RADIUS Gigawords fold; they do not page.
func Evaluate(s Snapshot) []Alert {
	out := make([]Alert, 0, 8)
	if s.MissingStarts > 0 {
		out = append(out, Alert{
			ID: AlertAcceptWithoutStart, Owner: "RADIUS/backend", Severity: "warning",
			Count: s.MissingStarts, Message: "Access-Accept older than 90s with no matching Start",
		})
	}
	if s.StaleOpenSessions > 0 {
		out = append(out, Alert{
			ID: AlertStaleOpen, Owner: "backend", Severity: "warning",
			Count: s.StaleOpenSessions, Message: "Open accounting rows older than the live window",
		})
	}
	if s.UsageMismatches > 0 {
		severity := "warning"
		if s.ConsecutiveMismatches >= 2 {
			severity = "critical"
		}
		out = append(out, Alert{
			ID: AlertUsageMismatch, Owner: "backend", Severity: severity,
			Count: s.UsageMismatches, Message: "Entitlement projection disagrees with live plus closed counters",
		})
	}
	if s.CounterRegressions > 0 {
		out = append(out, Alert{
			ID: AlertCounterRegression, Owner: "backend", Severity: "critical",
			Count: s.CounterRegressions, Message: "Accounting counters regressed; usage was not subtracted",
		})
	}
	if s.FreshClosedSessions > 0 {
		out = append(out, Alert{
			ID: AlertFreshRowClosed, Owner: "RADIUS/backend", Severity: "critical",
			Count: s.FreshClosedSessions, Message: "A fresh session was closed on the server before later Interims",
		})
	}
	if s.SyncLagSeconds > int(syncLagAlertAfter.Seconds()) {
		out = append(out, Alert{
			ID: AlertSyncLag, Owner: "platform/on-call", Severity: "critical",
			Count: s.SyncLagSeconds, Message: "Accounting sync success is older than 45 seconds",
		})
	}
	if s.DeadAccountingJobs > 0 {
		out = append(out, Alert{
			ID: AlertDeadJobs, Owner: "platform/on-call", Severity: "critical",
			Count: s.DeadAccountingJobs, Message: "CoA, provision, or delivery jobs are dead",
		})
	}
	for _, nas := range s.StaleByNAS {
		if nas.Open >= 3 && nas.Stale*2 >= nas.Open {
			out = append(out, Alert{
				ID: AlertStaleRatioNAS, Owner: "network", Severity: "warning",
				Count: nas.Stale, Message: "Stale open sessions dominate NAS " + nas.NAS,
			})
		}
	}
	return out
}

// ReadSnapshot loads health counts, dead recovery jobs, and per-NAS stale ratios.
func ReadSnapshot(ctx context.Context, pool *pgxpool.Pool, freshAfter time.Duration) (Snapshot, error) {
	h, err := ReadHealth(ctx, pool, freshAfter)
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Health: h, ConsecutiveMismatches: int(metrics.AccountingMismatchStreak.Load())}
	if n := metrics.AccountingSyncSuccessNanos.Load(); n > 0 {
		s.SyncLagSeconds = int(time.Since(time.Unix(0, n)).Seconds())
	}
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM outbox
		WHERE status = 'dead' AND event_type IN ('coa_disconnect', 'provision', 'send_sms')
	`).Scan(&s.DeadAccountingJobs); err != nil {
		return s, err
	}
	if freshAfter <= 0 {
		freshAfter = 150 * time.Second
	}
	rows, err := pool.Query(ctx, `
		SELECT host(nasipaddress)::text,
		       COUNT(*) FILTER (
		           WHERE acctstoptime IS NULL
		             AND COALESCE(acctupdatetime, acctstarttime) <= NOW() - make_interval(secs => $1)
		       )::int,
		       COUNT(*) FILTER (WHERE acctstoptime IS NULL)::int
		FROM radacct
		GROUP BY 1
		HAVING COUNT(*) FILTER (WHERE acctstoptime IS NULL) > 0
	`, int(freshAfter.Seconds()))
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var row NASStaleRatio
		if err := rows.Scan(&row.NAS, &row.Stale, &row.Open); err != nil {
			return s, err
		}
		s.StaleByNAS = append(s.StaleByNAS, row)
	}
	return s, rows.Err()
}
