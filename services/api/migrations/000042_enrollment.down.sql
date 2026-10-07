DROP FUNCTION IF EXISTS stage_rank(TEXT);

DROP TABLE IF EXISTS enrollment_tokens;

ALTER TABLE routers
    DROP COLUMN IF EXISTS provision_stage,
    DROP COLUMN IF EXISTS stage_detail,
    DROP COLUMN IF EXISTS stage_updated_at;

ALTER TABLE router_bootstrap_artifacts
    DROP COLUMN IF EXISTS kind,
    DROP COLUMN IF EXISTS generation;

ALTER TABLE router_bootstrap_artifacts DROP CONSTRAINT router_bootstrap_artifacts_mode_check;
ALTER TABLE router_bootstrap_artifacts
    ADD CONSTRAINT router_bootstrap_artifacts_mode_check
    CHECK (mode IN ('full', 'vpn_only'));
