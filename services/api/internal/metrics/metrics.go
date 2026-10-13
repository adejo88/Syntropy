package metrics

import "sync/atomic"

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
