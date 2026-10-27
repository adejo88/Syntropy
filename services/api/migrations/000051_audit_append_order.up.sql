-- Serialize sequence allocation with chain append. Historical evidence is
-- intentionally left intact; existing gaps must be investigated, never rehashed.
CREATE OR REPLACE FUNCTION audit_chain_append() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    prev TEXT;
BEGIN
    PERFORM pg_advisory_xact_lock(4211);
    -- A column default runs before this trigger, hence before the advisory
    -- lock. Allocate the authoritative order only after acquiring the lock.
    -- Sequence gaps are harmless; order inversions break the hash chain.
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
