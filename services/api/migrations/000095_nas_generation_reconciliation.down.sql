ALTER TABLE entitlement_usage_sessions
    DROP COLUMN stop_time_estimated;

DROP INDEX IF EXISTS idx_nas_accounting_events_pending;

ALTER TABLE nas_accounting_events
    DROP COLUMN sessions_closed,
    DROP COLUMN reconciled_at;
