-- High-water data usage, live Session-Timeout / FUP replies, one auto-renew child.

ALTER TABLE entitlements
    ADD COLUMN IF NOT EXISTS bytes_closed BIGINT NOT NULL DEFAULT 0;

ALTER TABLE radacct
    ADD COLUMN IF NOT EXISTS usage_folded_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_radacct_unfolded
    ON radacct (username)
    WHERE acctstoptime IS NOT NULL AND usage_folded_at IS NULL;

-- Rebuild the closed total from accounting that is still stored.
-- Rows already deleted from radacct cannot be recovered.
UPDATE entitlements e
SET bytes_closed = COALESCE(s.octets, 0)
FROM (
    SELECT username,
           SUM(COALESCE(acctinputoctets, 0) + COALESCE(acctoutputoctets, 0)) AS octets
    FROM radacct
    WHERE acctstoptime IS NOT NULL
    GROUP BY username
) s
WHERE e.radius_username = s.username;

UPDATE radacct
SET usage_folded_at = NOW()
WHERE acctstoptime IS NOT NULL
  AND usage_folded_at IS NULL;

UPDATE entitlements e
SET bytes_used = e.bytes_closed + COALESCE((
        SELECT SUM(COALESCE(ra.acctinputoctets, 0) + COALESCE(ra.acctoutputoctets, 0))
        FROM radacct ra
        WHERE ra.username = e.radius_username
          AND ra.acctstoptime IS NULL
    ), 0)
WHERE e.radius_username IS NOT NULL
  AND e.radius_username <> '';

-- FreeRADIUS authorize_reply_query reads this view (authreply_table / patched query).
-- Inserts stay on radreply. Session-Timeout is the seconds left at login.
-- Mikrotik-Rate-Limit drops to the fair-use rate once the threshold is reached.
CREATE OR REPLACE VIEW radreply_auth AS
SELECT r.id,
       r.username,
       r.attribute,
       CASE
           WHEN r.attribute = 'Session-Timeout'
            AND e.expires_at IS NOT NULL
            AND e.expires_at > NOW()
            AND e.status IN ('active', 'grace')
           THEN GREATEST(1, FLOOR(EXTRACT(EPOCH FROM (e.expires_at - NOW()))))::text
           WHEN r.attribute = 'Mikrotik-Rate-Limit'
            AND COALESCE(e.package_snapshot->>'fup_rate_limit', '') <> ''
            AND CASE
                  WHEN COALESCE(e.package_snapshot->>'fup_threshold_bytes', '') ~ '^[0-9]+$'
                  THEN (e.package_snapshot->>'fup_threshold_bytes')::bigint > 0
                   AND e.bytes_used >= (e.package_snapshot->>'fup_threshold_bytes')::bigint
                  ELSE false
                END
           THEN e.package_snapshot->>'fup_rate_limit'
           ELSE r.value
       END AS value,
       r.op
FROM radreply r
LEFT JOIN entitlements e ON e.radius_username = r.username;

-- SweepRenewals used to release FOR UPDATE before the debit, so two workers
-- could subtract the price twice and insert one ledger row. One child per source.
CREATE UNIQUE INDEX IF NOT EXISTS idx_entitlements_one_auto_renew
    ON entitlements (source_id)
    WHERE source = 'auto_renew' AND source_id IS NOT NULL;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT ON radreply_auth TO syntropy_app;
  END IF;
END $$;
