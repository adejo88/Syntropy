DROP INDEX IF EXISTS idx_audit_logs_org_outcome;

-- Refusing NOT NULL is intentional when platform-scope rows exist: they are
-- evidence and must be deleted deliberately, not silently by a down-migrate.
ALTER TABLE audit_logs
    DROP COLUMN IF EXISTS user_agent,
    DROP COLUMN IF EXISTS request_id,
    DROP COLUMN IF EXISTS reason,
    DROP COLUMN IF EXISTS outcome;
