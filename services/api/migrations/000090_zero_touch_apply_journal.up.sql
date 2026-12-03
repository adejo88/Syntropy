-- Immutable Stage 2 desired-state snapshots and per-step apply evidence.
-- Secret-bearing specs use the existing KMS envelope columns; spec_json is the
-- redacted projection used for display/diffs and deterministic identity.

ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS stage2_spec_version bigint NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS edge_policy_checked_at timestamptz,
    ADD COLUMN IF NOT EXISTS edge_policy_repair_error text;

CREATE TABLE router_stage2_applies (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id                uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id             uuid NOT NULL REFERENCES routers(id) ON DELETE CASCADE,
    spec_version          bigint NOT NULL,
    spec_hash             text NOT NULL,
    spec_json             jsonb,
    spec_ciphertext       bytea,
    spec_dek_wrapped      bytea,
    spec_kms_key_id       text,
    spec_kms_key_version  integer,
    status                text NOT NULL DEFAULT 'queued'
                          CHECK (status IN ('queued', 'running', 'failed', 'configured_unverified', 'ready')),
    current_step          integer NOT NULL DEFAULT 0,
    attempt               integer NOT NULL DEFAULT 0,
    last_error_class      text,
    last_error            text,
    lease_token           uuid,
    lease_expires_at      timestamptz,
    guest_verified_by     uuid REFERENCES users(id) ON DELETE SET NULL,
    guest_verification_method text,
    guest_verified_at     timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    started_at            timestamptz,
    finished_at           timestamptz
);

CREATE UNIQUE INDEX router_stage2_applies_active_router
    ON router_stage2_applies (router_id)
    WHERE status IN ('queued', 'running');
CREATE INDEX router_stage2_applies_router_created
    ON router_stage2_applies (router_id, created_at DESC);
CREATE INDEX router_stage2_applies_status
    ON router_stage2_applies (status, created_at);

CREATE TABLE router_stage2_step_results (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    apply_id       uuid NOT NULL REFERENCES router_stage2_applies(id) ON DELETE CASCADE,
    step_index     integer NOT NULL,
    step_id        text NOT NULL,
    op_index       integer,
    status         text NOT NULL CHECK (status IN ('applied', 'failed', 'skipped')),
    error          text,
    note           text,
    attempted_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (apply_id, step_index, step_id, op_index)
);

CREATE INDEX router_stage2_step_results_apply
    ON router_stage2_step_results (apply_id, step_index);

CREATE TABLE router_health (
    router_id          uuid PRIMARY KEY REFERENCES routers(id) ON DELETE CASCADE,
    org_id             uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    tunnel_online      boolean NOT NULL DEFAULT false,
    api_ready          boolean NOT NULL DEFAULT false,
    radius_ready       boolean NOT NULL DEFAULT false,
    portal_ready       boolean NOT NULL DEFAULT false,
    config_ready       boolean NOT NULL DEFAULT false,
    verified_ready_at  timestamptz,
    degraded_at        timestamptz,
    updated_at         timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX router_health_org ON router_health (org_id, updated_at DESC);

ALTER TABLE router_stage2_applies ENABLE ROW LEVEL SECURITY;
ALTER TABLE router_stage2_step_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE router_health ENABLE ROW LEVEL SECURITY;

CREATE POLICY syntropy_org ON router_stage2_applies TO syntropy_app
    USING (EXISTS (
        SELECT 1 FROM routers r
        WHERE r.id = router_stage2_applies.router_id
          AND r.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM routers r
        WHERE r.id = router_stage2_applies.router_id
          AND r.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
    ));

CREATE POLICY syntropy_org ON router_stage2_step_results TO syntropy_app
    USING (EXISTS (
        SELECT 1 FROM router_stage2_applies a
        JOIN routers r ON r.id = a.router_id
        WHERE a.id = router_stage2_step_results.apply_id
          AND r.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
    ))
    WITH CHECK (EXISTS (
        SELECT 1 FROM router_stage2_applies a
        JOIN routers r ON r.id = a.router_id
        WHERE a.id = router_stage2_step_results.apply_id
          AND r.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
    ));

CREATE POLICY syntropy_org ON router_health TO syntropy_app
    USING (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid)
    WITH CHECK (org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid);

REVOKE ALL ON router_stage2_applies FROM PUBLIC;
REVOKE ALL ON router_stage2_step_results FROM PUBLIC;
REVOKE ALL ON router_health FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON router_stage2_applies TO syntropy_app, syntropy_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON router_stage2_step_results TO syntropy_app, syntropy_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON router_health TO syntropy_app, syntropy_worker;
