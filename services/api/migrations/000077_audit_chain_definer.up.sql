-- Since 000058 audit_logs has RLS. The chain trigger ran as the caller, so a
-- syntropy_app insert only saw its own org's rows (or none) when it read the
-- chain tail, wrote the wrong prev_hash, and audit_chain_verify reported the
-- chain broken. The trigger now runs as its owner (the table owner, which
-- bypasses RLS) so the tail is always the global last row. Body unchanged
-- from 000051.
CREATE OR REPLACE FUNCTION audit_chain_append() RETURNS trigger
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
DECLARE
    prev TEXT;
BEGIN
    PERFORM pg_advisory_xact_lock(4211);
    NEW.seq := nextval(pg_get_serial_sequence('audit_logs','seq'));
    prev := COALESCE((
        SELECT row_hash FROM (
            SELECT seq, row_hash FROM audit_logs
            UNION ALL
            SELECT seq, row_hash FROM audit_logs_archive
        ) tail ORDER BY seq DESC LIMIT 1
    ), '');
    NEW.prev_hash := prev;
    NEW.row_hash := encode(sha256(convert_to(prev || audit_chain_payload(
        NEW.id, NEW.org_id, NEW.actor_user_id, NEW.actor_agent_id, NEW.actor_device_id,
        NEW.actor_type, NEW.action, NEW.entity_type, NEW.entity_id,
        NEW.metadata, NEW.ip, NEW.created_at,
        NEW.outcome, NEW.reason, NEW.request_id, NEW.user_agent
    ), 'UTF8')), 'hex');
    RETURN NEW;
END $$;
