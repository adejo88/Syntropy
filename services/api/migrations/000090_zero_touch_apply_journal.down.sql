DROP TABLE IF EXISTS router_health;
DROP TABLE IF EXISTS router_stage2_step_results;
DROP TABLE IF EXISTS router_stage2_applies;
ALTER TABLE routers
    DROP COLUMN IF EXISTS stage2_spec_version,
    DROP COLUMN IF EXISTS edge_policy_checked_at,
    DROP COLUMN IF EXISTS edge_policy_repair_error;
