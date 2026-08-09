DROP INDEX IF EXISTS idx_packages_org_promo_code;

ALTER TABLE packages
    DROP COLUMN IF EXISTS fup_rate_limit,
    DROP COLUMN IF EXISTS fup_threshold_bytes,
    DROP COLUMN IF EXISTS promo_code,
    DROP COLUMN IF EXISTS promo_percent,
    DROP COLUMN IF EXISTS promo_max_redemptions,
    DROP COLUMN IF EXISTS promo_expires_at;

ALTER TABLE routers
    DROP COLUMN IF EXISTS cpu_load_pct,
    DROP COLUMN IF EXISTS memory_used_pct,
    DROP COLUMN IF EXISTS uptime_sec,
    DROP COLUMN IF EXISTS temperature_c,
    DROP COLUMN IF EXISTS tx_bps,
    DROP COLUMN IF EXISTS rx_bps,
    DROP COLUMN IF EXISTS telemetry_at;

ALTER TABLE sites
    DROP COLUMN IF EXISTS branding;
