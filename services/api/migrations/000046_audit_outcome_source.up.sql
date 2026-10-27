-- Audit trail completeness P0: outcome, machine-readable failure reason, and
-- the request source (request ID, user agent) that makes an event
-- attributable and correlatable with access logs. Existing rows are all
-- success-path writes, so 'success' is the correct backfill default.

ALTER TABLE audit_logs
    ADD COLUMN outcome TEXT NOT NULL DEFAULT 'success'
        CHECK (outcome IN ('success', 'failure', 'denied')),
    ADD COLUMN reason TEXT,
    ADD COLUMN request_id TEXT,
    ADD COLUMN user_agent TEXT;

-- Platform-scope events (a throttled anonymous redeem, a failed login with an
-- unknown email, an attempt against an unknown router) have no attributable
-- org. NULL keeps them out of every org feed; the org_id = $1 readers already
-- exclude them, and a later platform-admin surface can list them explicitly.
ALTER TABLE audit_logs ALTER COLUMN org_id DROP NOT NULL;

CREATE INDEX idx_audit_logs_org_outcome ON audit_logs(org_id, outcome, created_at DESC);
