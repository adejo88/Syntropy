// Package auditlog is the shared write path for the audit_logs table.
//
// Two write modes, chosen by what the event describes:
//
//   - Record inserts inside the caller's transaction. Use it for committed
//     state changes so the audit row is atomic with the change it describes.
//   - RecordStandalone inserts on its own connection with a detached context.
//     Use it for failures and denials (unknown voucher code, wrong PIN,
//     throttle hit): these are exactly the events a business-transaction
//     rollback must never erase, which is what an in-transaction insert would
//     do (PCI DSS v4 10.2.1.4, OWASP ASVS 7.1.3/7.2.2).
package auditlog

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/netip"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/metrics"
)

// Outcomes. Denied is a policy refusal (wrong hotspot, locked PIN, throttle);
// Failure is an attempt that simply did not succeed (unknown code, expired
// session). Keeping them distinct makes the audit feed answer "was the
// customer wrong or were we?".
const (
	OutcomeSuccess = "success"
	OutcomeFailure = "failure"
	OutcomeDenied  = "denied"
)

// Actor types — must stay within the audit_logs CHECK constraint.
const (
	ActorUser   = "user"
	ActorAgent  = "agent"
	ActorSystem = "system"
	ActorDevice = "device"
)

// Source carries the request context that makes an event attributable: where
// it came from (client IP, user agent) and which access-log line it shares a
// request ID with.
type Source struct {
	IP        string
	UserAgent string
	RequestID string
}

type sourceKeyType struct{}

var sourceKey sourceKeyType

// WithSource attaches the request source to ctx. middleware.Source sets it so
// service-layer events inherit attribution without a *http.Request.
func WithSource(ctx context.Context, s Source) context.Context {
	return context.WithValue(ctx, sourceKey, s)
}

// SourceFrom returns the request source; zero value when absent.
func SourceFrom(ctx context.Context) Source {
	if s, ok := ctx.Value(sourceKey).(Source); ok {
		return s
	}
	return Source{}
}

// Event is one auditable action by an actor against a resource.
type Event struct {
	// OrgID scopes the event. nil records a platform-scope event — no org is
	// attributable, e.g. an attempt against an unknown router slug.
	OrgID *uuid.UUID
	// Actor fields identify who acted. Anonymous attempts leave them zero and
	// carry whatever identifier was presented (masked) in Metadata.
	ActorUserID   *uuid.UUID
	ActorAgentID  *uuid.UUID
	ActorDeviceID *uuid.UUID // router acting as its own principal (enrollment)
	ActorType     string     // ActorUser | ActorAgent | ActorSystem | ActorDevice
	Action        string     // domain.verb, e.g. voucher.redeem
	EntityType    string
	EntityID      *uuid.UUID
	// Outcome: OutcomeSuccess (default), OutcomeFailure, OutcomeDenied.
	Outcome string
	// Reason is the machine-readable cause of a non-success outcome
	// (VOUCHER_NOT_FOUND, AUTH_INVALID_CREDENTIALS, ...).
	Reason string
	// Metadata carries event detail. Never credentials: voucher codes and
	// identifiers go in masked form (CodeHint / maskMAC), tokens never.
	Metadata map[string]any
	// Source: where the request came from. Zero value is filled from ctx.
	Source Source
}

type execer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// Record inserts e inside tx; the row commits or vanishes with the caller's
// transaction.
func Record(ctx context.Context, tx pgx.Tx, e Event) error {
	return insert(ctx, tx, e)
}

// RecordBestEffort writes e inside tx on its own savepoint: an audit failure
// rolls back only the savepoint, never the caller's transaction. For flows
// that must not fail because of auditing (guest redemption, enrollment).
func RecordBestEffort(ctx context.Context, tx pgx.Tx, e Event) {
	sp, err := tx.Begin(ctx) // SAVEPOINT
	if err != nil {
		return
	}
	if err := Record(ctx, sp, e); err != nil {
		_ = sp.Rollback(ctx) // ROLLBACK TO SAVEPOINT
		return
	}
	_ = sp.Commit(ctx) // RELEASE SAVEPOINT
}

// RecordStandalone inserts e on its own connection, detached from any
// business transaction and from request cancellation, so failure evidence
// survives both a rollback and a client disconnect. The error is logged, not
// returned: an audit write failure must not take the caller with it, but it
// must be visible (a silent audit gap is itself a PCI 10.7.2 finding).
func RecordStandalone(ctx context.Context, pool *pgxpool.Pool, e Event) {
	if pool == nil {
		return
	}
	if err := insert(context.WithoutCancel(ctx), pool, e); err != nil {
		slog.Error("audit write failed",
			"action", e.Action,
			"outcome", e.Outcome,
			"reason", e.Reason,
			"request_id", e.Source.RequestID,
			"component", "auditlog",
			"error", err,
		)
	}
}

func insert(ctx context.Context, db execer, e Event) error {
	if e.Source == (Source{}) {
		e.Source = SourceFrom(ctx)
	}
	if e.Outcome == "" {
		e.Outcome = OutcomeSuccess
	}
	if e.ActorType == "" {
		e.ActorType = ActorUser
	}
	meta, err := json.Marshal(e.Metadata)
	if err != nil || meta == nil {
		meta = []byte("{}")
	}
	// The ip column is INET: only ever store a parsed address so a hostile
	// X-Forwarded-For cannot fail (or pollute) the audit insert.
	var ip any
	if addr, err := netip.ParseAddr(e.Source.IP); err == nil {
		ip = addr.String()
	}
	_, err = db.Exec(ctx, `
		INSERT INTO audit_logs (
			org_id, actor_user_id, actor_agent_id, actor_device_id, actor_type, action,
			entity_type, entity_id, metadata, ip,
			outcome, reason, request_id, user_agent
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
	`,
		e.OrgID, e.ActorUserID, e.ActorAgentID, e.ActorDeviceID, e.ActorType, e.Action,
		nullText(e.EntityType), e.EntityID, string(meta), ip,
		e.Outcome, nullText(e.Reason), nullText(e.Source.RequestID), nullText(truncate(e.Source.UserAgent, 512)),
	)
	if err != nil {
		// A silent audit gap is itself a compliance finding (PCI 10.7.2):
		// count it so it can be alerted on.
		metrics.IncAuditWriteFail()
	}
	return err
}

func nullText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
