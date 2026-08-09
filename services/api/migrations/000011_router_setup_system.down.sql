DROP TABLE IF EXISTS router_config_jobs;

ALTER TABLE routers
    DROP CONSTRAINT IF EXISTS routers_setup_state_check;

ALTER TABLE routers
    DROP COLUMN IF EXISTS location,
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS hotspot_dns_name,
    DROP COLUMN IF EXISTS wan_interface,
    DROP COLUMN IF EXISTS setup_state,
    DROP COLUMN IF EXISTS allow_offline_config,
    DROP COLUMN IF EXISTS desired_network_config,
    DROP COLUMN IF EXISTS last_apply_report,
    DROP COLUMN IF EXISTS last_interfaces,
    DROP COLUMN IF EXISTS last_interfaces_at,
    DROP COLUMN IF EXISTS setup_completed_at;
