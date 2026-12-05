ALTER TABLE nas_accounting_events
    ADD COLUMN reconciled_at timestamptz,
    ADD COLUMN sessions_closed integer NOT NULL DEFAULT 0 CHECK (sessions_closed >= 0);

CREATE INDEX idx_nas_accounting_events_pending
    ON nas_accounting_events (received_at)
    WHERE reconciled_at IS NULL;

ALTER TABLE entitlement_usage_sessions
    ADD COLUMN stop_time_estimated boolean NOT NULL DEFAULT false;

UPDATE entitlement_usage_sessions
SET stop_time_estimated = true
WHERE close_reason IN ('Stale-Session', 'NAS-Reboot-Reconciled', 'NAS-Shutdown-Reconciled');
