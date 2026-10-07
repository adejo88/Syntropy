-- EN-12: enrollment-based router onboarding.
-- enrollment_tokens: single-use, short-TTL bootstrap tokens. Only the sha256
-- hash is stored — the raw token exists in the seed script and the issuing
-- API response, never at rest.
CREATE TABLE IF NOT EXISTS enrollment_tokens (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    router_id         UUID NOT NULL REFERENCES routers(id) ON DELETE CASCADE,
    token_hash        TEXT NOT NULL UNIQUE,
    expires_at        TIMESTAMPTZ NOT NULL,
    consumed_at       TIMESTAMPTZ,
    revoked_at        TIMESTAMPTZ,
    created_by_user_id UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_enrollment_tokens_router
    ON enrollment_tokens (router_id);

-- EN-17: onboarding progress is separate from liveness (routers.status).
-- '' = not started (pre-seed), 'seeding' = seed script issued, 'enrolled' =
-- device enrolled with its own WireGuard key, 'hardened' = auto-hardening
-- push converged, 'managed' = network config applied, 'failed' = stuck
-- (stage_detail carries the machine-readable reason).
ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS provision_stage TEXT NOT NULL DEFAULT ''
        CHECK (provision_stage IN ('', 'seeding', 'enrolled', 'hardened', 'managed', 'failed')),
    ADD COLUMN IF NOT EXISTS stage_detail TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS stage_updated_at TIMESTAMPTZ;

-- Seed artifacts: no embedded secrets, no server-side key material.
ALTER TABLE router_bootstrap_artifacts
    ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'bootstrap'
        CHECK (kind IN ('bootstrap', 'seed')),
    ADD COLUMN IF NOT EXISTS generation INT NOT NULL DEFAULT 0;

ALTER TABLE router_bootstrap_artifacts DROP CONSTRAINT router_bootstrap_artifacts_mode_check;
ALTER TABLE router_bootstrap_artifacts
    ADD CONSTRAINT router_bootstrap_artifacts_mode_check
    CHECK (mode IN ('full', 'vpn_only', 'seed'));

-- Advance-only stage ranking for the EN-16 beacon: a stale or replayed
-- beacon can never regress the stored stage. 'failed' ranks 0 — any live
-- beacon is evidence of progress over a stuck stage.
CREATE OR REPLACE FUNCTION stage_rank(stage TEXT) RETURNS INT AS $$
    SELECT CASE stage
        WHEN 'seeding' THEN 1
        WHEN 'enrolled' THEN 2
        WHEN 'hardened' THEN 3
        WHEN 'managed' THEN 4
        ELSE 0
    END;
$$ LANGUAGE SQL IMMUTABLE;
