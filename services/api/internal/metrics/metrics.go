package metrics

import "sync/atomic"

// WebhookAcks is the number of webhook requests that persisted and returned 200.
var WebhookAcks atomic.Int64

// IncWebhookAck increments the ACK counter.
func IncWebhookAck() { WebhookAcks.Add(1) }
