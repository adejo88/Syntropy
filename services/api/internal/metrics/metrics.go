package metrics

import (
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// WebhookAcks is the number of webhook requests that persisted and returned 200.
var WebhookAcks atomic.Int64

// IncWebhookAck increments the ACK counter.
func IncWebhookAck() { WebhookAcks.Add(1) }

// AuditWriteFails counts audit-log INSERT failures (any write path). A silent
// audit gap is itself a PCI DSS 10.7.2 finding, so this counter is meant to
// be alerted on.
var AuditWriteFails atomic.Int64

// IncAuditWriteFail increments the audit-write-failure counter.
func IncAuditWriteFail() { AuditWriteFails.Add(1) }

// RadacctRowsDeleted is stopped radacct rows removed by the retention job.
// The worker logs it. There is no exporter yet.
var RadacctRowsDeleted atomic.Int64

// AddRadacctRowsDeleted adds a retention batch to the counter.
func AddRadacctRowsDeleted(n int64) {
	if n > 0 {
		RadacctRowsDeleted.Add(n)
	}
}

var AccountingSyncSuccessNanos atomic.Int64
var AccountingSyncDurationNanos atomic.Int64
var AccountingSyncFailures atomic.Int64
var AccountingMissingStarts atomic.Int64
var AccountingStaleOpen atomic.Int64
var AccountingUsageMismatches atomic.Int64
var AccountingCounterRegressions atomic.Int64
var AccountingFreshClosedSessions atomic.Int64
var AccountingStaleClosed atomic.Int64
var AccountingCoAACKs atomic.Int64
var AccountingCoANAKs atomic.Int64
var AccountingCoAFailures atomic.Int64
var AccountingCoARouterFallbacks atomic.Int64
var AccountingMismatchStreak atomic.Int64

func NoteAccountingSyncDuration(d time.Duration) {
	if d >= 0 {
		AccountingSyncDurationNanos.Store(int64(d))
	}
}

func NoteCoAResponse(respCode string, accepted bool, err error) {
	if err != nil {
		AccountingCoAFailures.Add(1)
	}
	if accepted {
		AccountingCoAACKs.Add(1)
	} else if respCode != "" {
		AccountingCoANAKs.Add(1)
	}
}

func NoteCoARouterFallback() {
	AccountingCoARouterFallbacks.Add(1)
}

func NoteAccountingSync(err error) {
	if err != nil {
		AccountingSyncFailures.Add(1)
		return
	}
	AccountingSyncSuccessNanos.Store(time.Now().UnixNano())
}

func SetAccountingHealth(missingStarts, staleOpen, usageMismatches, counterRegressions, freshClosedSessions int) {
	AccountingMissingStarts.Store(int64(missingStarts))
	AccountingStaleOpen.Store(int64(staleOpen))
	AccountingUsageMismatches.Store(int64(usageMismatches))
	AccountingCounterRegressions.Store(int64(counterRegressions))
	AccountingFreshClosedSessions.Store(int64(freshClosedSessions))
}

func AddAccountingStaleClosed(n int) {
	if n > 0 {
		AccountingStaleClosed.Add(int64(n))
	}
}

// rate-limit denials are process-local, same as the limiter. A line is
// written at most once a minute per route and scope while denies continue.
var rateDenies sync.Map

type rateDeny struct {
	n       atomic.Int64
	lastLog atomic.Int64
}

// NoteRateLimitDenied counts a public-write denial. route is the path group
// (portal/intents, portal/redeem, edge/enroll). scope is ip or org.
func NoteRateLimitDenied(route, scope string) {
	key := route + " " + scope
	v, _ := rateDenies.LoadOrStore(key, &rateDeny{})
	b := v.(*rateDeny)
	n := b.n.Add(1)
	now := time.Now().UnixNano()
	last := b.lastLog.Load()
	if last != 0 && time.Duration(now-last) < time.Minute {
		return
	}
	if !b.lastLog.CompareAndSwap(last, now) {
		return
	}
	slog.Info("rate_limit_denied", "route", route, "scope", scope, "count", n)
}
