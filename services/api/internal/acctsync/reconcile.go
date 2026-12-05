package acctsync

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/salanium/syntropy/services/api/internal/auditlog"
)

type UsageReconciliation struct {
	EntitlementID        uuid.UUID  `json:"entitlement_id"`
	OrgID                uuid.UUID  `json:"org_id"`
	BytesLimit           *int64     `json:"bytes_limit,omitempty"`
	BytesClosedBefore    int64      `json:"bytes_closed_before"`
	BytesUsedBefore      int64      `json:"bytes_used_before"`
	RetainedStoppedBytes int64      `json:"retained_stopped_bytes"`
	CheckpointBytes      int64      `json:"checkpoint_bytes"`
	ResidualHistoryBytes int64      `json:"residual_history_bytes"`
	OpenBytes            int64      `json:"open_bytes"`
	BytesClosedAfter     int64      `json:"bytes_closed_after"`
	BytesUsedAfter       int64      `json:"bytes_used_after"`
	RetainedSessions     int64      `json:"retained_sessions"`
	CheckpointSessions   int64      `json:"checkpoint_sessions"`
	CounterRegressions   int64      `json:"counter_regressions"`
	UsageAsOf            *time.Time `json:"usage_as_of,omitempty"`
	ExhaustedAfter       bool       `json:"exhausted_after"`
	Mismatch             bool       `json:"mismatch"`
}

type ReconciliationReport struct {
	GeneratedAt time.Time             `json:"generated_at"`
	DryRun      bool                  `json:"dry_run"`
	RunID       *uuid.UUID            `json:"run_id,omitempty"`
	Items       []UsageReconciliation `json:"items"`
}

type reportQuerier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func ReconcileUsage(ctx context.Context, pool *pgxpool.Pool, entitlementID *uuid.UUID) (ReconciliationReport, error) {
	report, err := readReconciliationReport(ctx, pool, entitlementID)
	if err != nil {
		return ReconciliationReport{}, err
	}
	report.DryRun = true
	return report, nil
}

func ApplyUsageReconciliation(ctx context.Context, pool *pgxpool.Pool, entitlementID *uuid.UUID, reason, idempotencyKey string) (ReconciliationReport, error) {
	reason = strings.TrimSpace(reason)
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if reason == "" || len(reason) > 500 {
		return ReconciliationReport{}, errors.New("reconciliation reason is required and must not exceed 500 characters")
	}
	if idempotencyKey == "" || len(idempotencyKey) > 200 {
		return ReconciliationReport{}, errors.New("idempotency key is required and must not exceed 200 characters")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return ReconciliationReport{}, err
	}
	defer tx.Rollback(ctx)

	var runID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO accounting_reconciliation_runs (entitlement_id, reason, idempotency_key, report)
		VALUES ($1, $2, $3, '{"items":[]}'::jsonb)
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id
	`, entitlementID, reason, idempotencyKey).Scan(&runID)
	if errors.Is(err, pgx.ErrNoRows) {
		var raw json.RawMessage
		var previousEntitlement *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT entitlement_id, report FROM accounting_reconciliation_runs WHERE idempotency_key=$1`, idempotencyKey).
			Scan(&previousEntitlement, &raw); err != nil {
			return ReconciliationReport{}, err
		}
		if previousEntitlement != entitlementID && (previousEntitlement == nil || entitlementID == nil || *previousEntitlement != *entitlementID) {
			return ReconciliationReport{}, errors.New("idempotency key was already used for another entitlement")
		}
		var previous ReconciliationReport
		if err := json.Unmarshal(raw, &previous); err != nil {
			return ReconciliationReport{}, err
		}
		return previous, nil
	}
	if err != nil {
		return ReconciliationReport{}, err
	}

	var id any
	if entitlementID != nil {
		id = *entitlementID
	}
	if _, err := tx.Exec(ctx, `
		SELECT ra.radacctid
		FROM radacct ra
		JOIN entitlements e ON e.radius_username = ra.username
		WHERE ra.acctstoptime IS NOT NULL AND ($1::uuid IS NULL OR e.id = $1)
		ORDER BY ra.radacctid
		FOR UPDATE OF ra
	`, id); err != nil {
		return ReconciliationReport{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO entitlement_usage_sessions (
			org_id, entitlement_id, acct_unique_id, acct_session_id, radius_username,
			nas_ip_address, nas_identifier, folded_input_octets, folded_output_octets,
			first_observed_at, last_observed_at, last_folded_at, first_folded_at, close_reason, stop_time_estimated
		)
		SELECT e.org_id, e.id, ra.acctuniqueid, ra.acctsessionid, ra.username,
		       ra.nasipaddress, COALESCE((SELECT r.nas_identifier FROM routers r WHERE host(r.wg_allowed_ip) = host(ra.nasipaddress) LIMIT 1), ''),
		       GREATEST(COALESCE(ra.acctinputoctets, 0), 0),
		       GREATEST(COALESCE(ra.acctoutputoctets, 0), 0),
		       ra.acctstarttime, COALESCE(ra.acctupdatetime, ra.acctstoptime, ra.acctstarttime),
		       clock_timestamp(), clock_timestamp(), ra.acctterminatecause,
		       ra.acctterminatecause IN ('Stale-Session', 'NAS-Reboot-Reconciled', 'NAS-Shutdown-Reconciled')
		FROM radacct ra
		JOIN entitlements e ON e.radius_username = ra.username
		WHERE ra.acctstoptime IS NOT NULL AND ($1::uuid IS NULL OR e.id = $1)
		ORDER BY ra.radacctid
		ON CONFLICT (acct_unique_id) DO UPDATE SET
			acct_session_id = EXCLUDED.acct_session_id,
			nas_ip_address = EXCLUDED.nas_ip_address,
			nas_identifier = EXCLUDED.nas_identifier,
			folded_input_octets = GREATEST(entitlement_usage_sessions.folded_input_octets, EXCLUDED.folded_input_octets),
			folded_output_octets = GREATEST(entitlement_usage_sessions.folded_output_octets, EXCLUDED.folded_output_octets),
			last_observed_at = GREATEST(entitlement_usage_sessions.last_observed_at, EXCLUDED.last_observed_at),
			last_folded_at = EXCLUDED.last_folded_at,
			first_folded_at = COALESCE(entitlement_usage_sessions.first_folded_at, EXCLUDED.first_folded_at),
			close_reason = EXCLUDED.close_reason,
			counter_regression = entitlement_usage_sessions.counter_regression
				OR entitlement_usage_sessions.folded_input_octets > EXCLUDED.folded_input_octets
				OR entitlement_usage_sessions.folded_output_octets > EXCLUDED.folded_output_octets,
			stop_time_estimated = EXCLUDED.stop_time_estimated
	`, id); err != nil {
		return ReconciliationReport{}, err
	}
	if _, err := tx.Exec(ctx, `
		SELECT id FROM entitlements WHERE ($1::uuid IS NULL OR id = $1)
		ORDER BY id FOR UPDATE
	`, id); err != nil {
		return ReconciliationReport{}, err
	}

	report, err := readReconciliationReport(ctx, tx, entitlementID)
	if err != nil {
		return ReconciliationReport{}, err
	}
	report.RunID = &runID
	for i := range report.Items {
		item := &report.Items[i]
		if !item.Mismatch {
			continue
		}
		if _, err := tx.Exec(ctx, `
			UPDATE entitlements
			SET bytes_closed=$2, bytes_used=$3, updated_at=NOW()
			WHERE id=$1
		`, item.EntitlementID, item.BytesClosedAfter, item.BytesUsedAfter); err != nil {
			return ReconciliationReport{}, err
		}
		if err := auditlog.Record(ctx, tx, auditlog.Event{
			OrgID:      &item.OrgID,
			ActorType:  auditlog.ActorSystem,
			Action:     "accounting.reconcile",
			EntityType: "entitlement",
			EntityID:   &item.EntitlementID,
			Metadata: map[string]any{
				"run_id":              runID,
				"idempotency_key":     idempotencyKey,
				"reason":              reason,
				"bytes_closed_before": item.BytesClosedBefore,
				"bytes_closed_after":  item.BytesClosedAfter,
				"bytes_used_before":   item.BytesUsedBefore,
				"bytes_used_after":    item.BytesUsedAfter,
				"retained_stopped":    item.RetainedStoppedBytes,
				"checkpoint_bytes":    item.CheckpointBytes,
				"residual_history":    item.ResidualHistoryBytes,
				"open_bytes":          item.OpenBytes,
				"counter_regressions": item.CounterRegressions,
			},
		}); err != nil {
			return ReconciliationReport{}, err
		}
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return ReconciliationReport{}, err
	}
	var runOrg any
	if entitlementID != nil && len(report.Items) > 0 {
		runOrg = report.Items[0].OrgID
	}
	if _, err := tx.Exec(ctx, `UPDATE accounting_reconciliation_runs SET org_id=$2, report=$3::jsonb WHERE id=$1`, runID, runOrg, raw); err != nil {
		return ReconciliationReport{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ReconciliationReport{}, err
	}
	return report, nil
}

func readReconciliationReport(ctx context.Context, q reportQuerier, entitlementID *uuid.UUID) (ReconciliationReport, error) {
	var id any
	if entitlementID != nil {
		id = *entitlementID
	}
	rows, err := q.Query(ctx, `
		SELECT e.id, e.org_id, e.bytes_limit, e.bytes_closed, e.bytes_used,
		       COALESCE(raw.stopped_bytes, 0), COALESCE(cp.checkpoint_bytes, 0),
		       GREATEST(e.bytes_closed - COALESCE(raw.stopped_bytes, 0), 0),
		       COALESCE(live.open_bytes, 0),
		       COALESCE(raw.stopped_sessions, 0), COALESCE(cp.checkpoint_sessions, 0),
		       COALESCE(cp.counter_regressions, 0),
		       GREATEST(raw.last_observed_at, cp.last_observed_at)
		FROM entitlements e
		LEFT JOIN LATERAL (
			SELECT SUM(COALESCE(acctinputoctets, 0) + COALESCE(acctoutputoctets, 0))::bigint AS stopped_bytes,
			       COUNT(*) AS stopped_sessions,
			       MAX(COALESCE(acctupdatetime, acctstoptime, acctstarttime)) AS last_observed_at
			FROM radacct WHERE username=e.radius_username AND acctstoptime IS NOT NULL
		) raw ON true
		LEFT JOIN LATERAL (
			SELECT SUM(folded_input_octets + folded_output_octets)::bigint AS checkpoint_bytes,
			       COUNT(*) AS checkpoint_sessions,
			       COUNT(*) FILTER (WHERE counter_regression) AS counter_regressions,
			       MAX(last_observed_at) AS last_observed_at
			FROM entitlement_usage_sessions WHERE entitlement_id=e.id
		) cp ON true
		LEFT JOIN LATERAL (
			SELECT SUM(COALESCE(acctinputoctets, 0) + COALESCE(acctoutputoctets, 0))::bigint AS open_bytes
			FROM radacct WHERE username=e.radius_username AND acctstoptime IS NULL
		) live ON true
		WHERE ($1::uuid IS NULL OR e.id = $1)
		ORDER BY e.id
	`, id)
	if err != nil {
		return ReconciliationReport{}, err
	}
	defer rows.Close()
	report := ReconciliationReport{GeneratedAt: time.Now().UTC(), Items: make([]UsageReconciliation, 0)}
	for rows.Next() {
		var item UsageReconciliation
		if err := rows.Scan(
			&item.EntitlementID, &item.OrgID, &item.BytesLimit,
			&item.BytesClosedBefore, &item.BytesUsedBefore,
			&item.RetainedStoppedBytes, &item.CheckpointBytes, &item.ResidualHistoryBytes,
			&item.OpenBytes, &item.RetainedSessions, &item.CheckpointSessions,
			&item.CounterRegressions, &item.UsageAsOf,
		); err != nil {
			return ReconciliationReport{}, err
		}
		item.BytesClosedAfter = max64(item.BytesClosedBefore, item.RetainedStoppedBytes, item.CheckpointBytes)
		item.BytesUsedAfter = item.BytesClosedAfter + item.OpenBytes
		item.ExhaustedAfter = QuotaExhausted(item.BytesUsedAfter, item.BytesLimit)
		item.Mismatch = item.BytesClosedBefore != item.BytesClosedAfter || item.BytesUsedBefore != item.BytesUsedAfter
		report.Items = append(report.Items, item)
	}
	return report, rows.Err()
}

func max64(values ...int64) int64 {
	var result int64
	for _, value := range values {
		if value > result {
			result = value
		}
	}
	return result
}
