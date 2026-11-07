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
