DROP FUNCTION IF EXISTS audit_chain_verify() CASCADE;
DROP TABLE IF EXISTS audit_logs_archive;

DROP TRIGGER IF EXISTS audit_logs_no_mutation ON audit_logs;
DROP FUNCTION IF EXISTS audit_block_mutation();

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
        GRANT UPDATE ON audit_logs TO syntropy_app;
    END IF;
END $$;

DROP TRIGGER IF EXISTS audit_logs_chain ON audit_logs;
DROP FUNCTION IF EXISTS audit_chain_append();

ALTER TABLE audit_logs DROP CONSTRAINT IF EXISTS audit_logs_org_id_fkey;
ALTER TABLE audit_logs
    ADD CONSTRAINT audit_logs_org_id_fkey FOREIGN KEY (org_id)
    REFERENCES organizations(id) ON DELETE CASCADE;

ALTER TABLE audit_logs
    DROP COLUMN IF EXISTS row_hash,
    DROP COLUMN IF EXISTS prev_hash,
    DROP COLUMN IF EXISTS actor_device_id,
    DROP COLUMN IF EXISTS seq;

DROP FUNCTION IF EXISTS audit_chain_payload(
    uuid, uuid, uuid, uuid, uuid,
    text, text, text, uuid,
    jsonb, inet, timestamptz,
    text, text, text, text
) CASCADE;

ALTER TABLE radacct DROP COLUMN IF EXISTS callingstationid_hmac;
DROP TABLE IF EXISTS audit_evidence_keys;
