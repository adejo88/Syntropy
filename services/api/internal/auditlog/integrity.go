package auditlog

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Chain maintenance: periodic verification and cold archival. The SQL side
// (hash trigger, append-only gate, audit_chain_verify, archive table) lives
// in migration 000047.

// ChainReport is the outcome of one full-chain verification over
// audit_logs ∪ audit_logs_archive.
type ChainReport struct {
	Total         int64
	Broken        int64
	FirstBrokenID string
}

// VerifyChain walks the whole chain and reports how many rows no longer
// hash-link to their predecessor. Broken > 0 means audit history was edited,
// deleted, or corrupted after the fact.
func VerifyChain(ctx context.Context, pool *pgxpool.Pool) (ChainReport, error) {
	var rep ChainReport
	var first *string
	err := pool.QueryRow(ctx, `SELECT total, broken, first_broken FROM audit_chain_verify()`).
		Scan(&rep.Total, &rep.Broken, &first)
	if first != nil {
		rep.FirstBrokenID = *first
	}
	return rep, err
}

// ArchiveCold moves rows older than hotDays out of audit_logs into
// audit_logs_archive (hashes travel with them; the chain stays intact across
// the union). PCI DSS 10.5.1 keeps 3 months immediately available; the cold
// table keeps the rest of history queryable without padding the hot table.
// The DELETE is only permitted inside the maintenance transaction that sets
// audit.allow_mutation=on (the append-only trigger enforces it).
func ArchiveCold(ctx context.Context, pool *pgxpool.Pool, hotDays int) (int64, error) {
	if hotDays < 30 {
		hotDays = 90
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('audit.allow_mutation', 'on', true)`); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		WITH cold AS (
			DELETE FROM audit_logs
			WHERE created_at < NOW() - ($1::int * interval '1 day')
			RETURNING *
		)
		INSERT INTO audit_logs_archive SELECT * FROM cold
	`, hotDays)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), tx.Commit(ctx)
}
