-- audit_logs is append-only and hash-chained, so ON DELETE SET NULL on
-- actor_device_id turned every router delete into a blocked audit UPDATE
-- ("audit_logs is append-only: UPDATE blocked"). The column keeps the
-- historical router id; it no longer references the live routers row.
ALTER TABLE audit_logs DROP CONSTRAINT IF EXISTS audit_logs_actor_device_id_fkey;
