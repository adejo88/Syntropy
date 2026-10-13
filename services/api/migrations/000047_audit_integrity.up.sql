-- 000047: tamper-evident audit chain, append-only enforcement, cold archive,
-- device actor FK, and MAC-HMAC evidence that survives the privacy scrub.
--
-- The chain is tamper-EVIDENCE, not prevention (PCI DSS 10.3 / NIST AU-9):
-- any edit, deletion, or insertion into audit history breaks the hash linkage
-- and audit_chain_verify() reports it; the worker runs that verify on a
-- schedule and records the result as an audit.chain_verify row.

-- 1. Device actor FK (finishes what 000043 started) + chain columns. seq is
-- the chain order: monotonic, never tied (unlike created_at, which is shared
-- by every row of a multi-row INSERT), and preserved through archival.
ALTER TABLE audit_logs
    ADD COLUMN actor_device_id UUID REFERENCES routers(id) ON DELETE SET NULL,
    ADD COLUMN prev_hash TEXT,
    ADD COLUMN row_hash TEXT,
    ADD COLUMN seq BIGSERIAL;

CREATE INDEX idx_audit_logs_seq ON audit_logs(seq DESC);

-- 2. Evidence must outlive the org it describes: deleting an organization
-- now detaches its audit history (org_id SET NULL) instead of destroying it.
ALTER TABLE audit_logs DROP CONSTRAINT audit_logs_org_id_fkey;
ALTER TABLE audit_logs
    ADD CONSTRAINT audit_logs_org_id_fkey FOREIGN KEY (org_id)
    REFERENCES organizations(id) ON DELETE SET NULL;

-- 3. Canonical row payload — the ONE definition shared by the chain trigger,
-- the backfill, and the verifier, so they can never drift apart.
CREATE FUNCTION audit_chain_payload(
    v_id uuid, v_org uuid, v_actor_user uuid, v_actor_agent uuid, v_actor_device uuid,
    v_actor_type text, v_action text, v_entity_type text, v_entity_id uuid,
    v_meta jsonb, v_ip inet, v_created timestamptz,
    v_outcome text, v_reason text, v_request_id text, v_user_agent text
) RETURNS text LANGUAGE sql IMMUTABLE AS $$
    SELECT
        COALESCE(v_id::text, '') || '|' ||
        COALESCE(v_org::text, '') || '|' ||
        COALESCE(v_actor_user::text, '') || '|' ||
        COALESCE(v_actor_agent::text, '') || '|' ||
        COALESCE(v_actor_device::text, '') || '|' ||
        COALESCE(v_actor_type, '') || '|' ||
        COALESCE(v_action, '') || '|' ||
        COALESCE(v_entity_type, '') || '|' ||
        COALESCE(v_entity_id::text, '') || '|' ||
        COALESCE(v_meta::text, '') || '|' ||
        COALESCE(host(v_ip), '') || '|' ||
        to_char(v_created AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US') || '|' ||
        COALESCE(v_outcome, '') || '|' ||
        COALESCE(v_reason, '') || '|' ||
        COALESCE(v_request_id, '') || '|' ||
        COALESCE(v_user_agent, '')
$$;

-- 4. Cold archive, created before the chain trigger because the trigger
-- chains from the global tail across BOTH tables. LIKE keeps the exact
-- column order — audit_chain_verify unions the two tables positionally —
-- but no defaults/triggers/FKs: archived evidence is frozen and survives
-- everything, including org teardown. seq moves with the row, so archival of
-- any subset (not just a prefix) keeps the chain linkage intact.
CREATE TABLE audit_logs_archive (LIKE audit_logs);
ALTER TABLE audit_logs_archive ALTER COLUMN org_id DROP NOT NULL;
CREATE INDEX idx_audit_logs_archive_created ON audit_logs_archive(created_at);
CREATE INDEX idx_audit_logs_archive_org_created ON audit_logs_archive(org_id, created_at DESC);
CREATE UNIQUE INDEX idx_audit_logs_archive_seq ON audit_logs_archive(seq);

-- 5. Chain append. The advisory lock serializes inserts so "previous row" is
-- well defined; the lock is transaction-scoped, so the next writer only sees
-- a previous row that actually committed. prev uses a scalar subquery (not
-- SELECT INTO, which NULLs its target on an empty result) over live ∪
-- archive, so the tail is global and stays correct across archival.
CREATE FUNCTION audit_chain_append() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    prev TEXT;
BEGIN
    PERFORM pg_advisory_xact_lock(4211);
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

CREATE TRIGGER audit_logs_chain BEFORE INSERT ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_chain_append();

-- 6. Backfill the chain over existing rows, oldest first. seq arrives in
-- arbitrary physical order from ADD COLUMN, so reassign it in canonical
-- (created_at, id) order first; the sequence counter then continues past n.
-- Runs before the mutation-block trigger exists, so the UPDATEs are unimpeded.
DO $$
DECLARE
    r RECORD;
    prev TEXT := '';
    h TEXT;
BEGIN
    WITH ordered AS (
        SELECT id, row_number() OVER (ORDER BY created_at, id) AS rn
        FROM audit_logs
    )
    UPDATE audit_logs a SET seq = o.rn FROM ordered o WHERE a.id = o.id;
    PERFORM setval(pg_get_serial_sequence('audit_logs', 'seq'),
                   GREATEST((SELECT COALESCE(MAX(seq), 0) FROM audit_logs), 1));
    FOR r IN SELECT * FROM audit_logs ORDER BY seq FOR UPDATE LOOP
        h := encode(sha256(convert_to(prev || audit_chain_payload(
            r.id, r.org_id, r.actor_user_id, r.actor_agent_id, r.actor_device_id,
            r.actor_type, r.action, r.entity_type, r.entity_id,
            r.metadata, r.ip, r.created_at, r.outcome, r.reason, r.request_id, r.user_agent
        ), 'UTF8')), 'hex');
        UPDATE audit_logs SET prev_hash = prev, row_hash = h WHERE id = r.id;
        prev := h;
    END LOOP;
END $$;

-- 7. Append-only enforcement. DELETE stays granted to the app role because
-- the archival job (which runs as the app) moves cold rows out — but the
-- trigger below only permits it with audit.allow_mutation=on set for the
-- transaction, and the chain records the gap that leaves behind.
CREATE FUNCTION audit_block_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF COALESCE(current_setting('audit.allow_mutation', true), '') <> 'on' THEN
        RAISE EXCEPTION 'audit_logs is append-only: % blocked', TG_OP;
    END IF;
    IF TG_OP = 'UPDATE' THEN RETURN NEW; END IF;
    RETURN OLD;
END $$;

CREATE TRIGGER audit_logs_no_mutation BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_block_mutation();

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        -- UPDATE is revoked outright; DELETE is gated by the trigger above
        -- (archival needs it).
        REVOKE UPDATE ON audit_logs FROM syntropy_app;
    END IF;
END $$;

-- 8. Full-chain verification over live ∪ archive, in chain (seq) order.
CREATE FUNCTION audit_chain_verify() RETURNS TABLE(total bigint, broken bigint, first_broken uuid)
LANGUAGE sql STABLE AS $$
    WITH u AS (
        SELECT * FROM audit_logs
        UNION ALL
        SELECT * FROM audit_logs_archive
    ), chain AS (
        SELECT u.seq, u.id, u.prev_hash, u.row_hash,
               audit_chain_payload(
                   u.id, u.org_id, u.actor_user_id, u.actor_agent_id, u.actor_device_id,
                   u.actor_type, u.action, u.entity_type, u.entity_id,
                   u.metadata, u.ip, u.created_at, u.outcome, u.reason, u.request_id, u.user_agent
               ) AS payload,
               LAG(u.row_hash) OVER (ORDER BY u.seq) AS expect_prev
        FROM u
    ), checked AS (
        SELECT seq, id, prev_hash, row_hash,
               COALESCE(expect_prev, '') AS want_prev,
               encode(sha256(convert_to(COALESCE(expect_prev, '') || payload, 'UTF8')), 'hex') AS want_hash
        FROM chain
    )
    SELECT
        (SELECT count(*) FROM checked),
        (SELECT count(*) FROM checked
          WHERE row_hash IS DISTINCT FROM want_hash
             OR COALESCE(prev_hash, '') IS DISTINCT FROM want_prev),
        (SELECT id FROM checked
          WHERE row_hash IS DISTINCT FROM want_hash
             OR COALESCE(prev_hash, '') IS DISTINCT FROM want_prev
          ORDER BY seq LIMIT 1)
$$;

-- 9. MAC evidence: a keyed HMAC of the device address survives the 90-day
-- identifier scrub (000046-era privacy sweep) so a disputed session stays
-- linkable to a device without keeping the address itself. The key lives in
-- audit_evidence_keys, generated server-side on first use.
ALTER TABLE radacct ADD COLUMN callingstationid_hmac TEXT;
CREATE TABLE audit_evidence_keys (
    purpose    TEXT PRIMARY KEY,
    key_hex    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
