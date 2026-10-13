package customeraccounts

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Cleanup removes expired capabilities in bounded batches. Financial orders,
// ownership and audit evidence are retained under their existing policies.
func Cleanup(ctx context.Context, pool *pgxpool.Pool) error {
	for _, query := range []string{
		`DELETE FROM customer_account_sessions WHERE id IN (SELECT id FROM customer_account_sessions WHERE expires_at<now()-interval '30 days' LIMIT 1000)`,
		`DELETE FROM customer_account_recoveries WHERE id IN (SELECT id FROM customer_account_recoveries WHERE expires_at<now()-interval '30 days' LIMIT 1000)`,
		`DELETE FROM customer_claims WHERE intent_id IN (SELECT intent_id FROM customer_claims WHERE expires_at<now()-interval '30 days' LIMIT 1000)`,
		`DELETE FROM portal_rate_counters WHERE ctid IN (SELECT ctid FROM portal_rate_counters WHERE counter_key LIKE 'customer-%' AND window_start<now()-interval '1 day' LIMIT 1000)`,
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			return err
		}
	}
	return nil
}
