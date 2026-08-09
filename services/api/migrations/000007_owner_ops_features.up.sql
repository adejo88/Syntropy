-- Owner ops features: portal branding, router hardware telemetry, package FUP/promo

ALTER TABLE sites
    ADD COLUMN IF NOT EXISTS branding JSONB NOT NULL DEFAULT '{
        "logo_url": null,
        "primary_color": "#22D3EE",
        "welcome_message": "Welcome",
        "support_phone": null,
        "support_whatsapp": null,
        "terms_url": null,
        "background_url": null
    }'::jsonb;

ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS cpu_load_pct DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS memory_used_pct DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS uptime_sec BIGINT,
    ADD COLUMN IF NOT EXISTS temperature_c DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS tx_bps BIGINT,
    ADD COLUMN IF NOT EXISTS rx_bps BIGINT,
    ADD COLUMN IF NOT EXISTS telemetry_at TIMESTAMPTZ;

ALTER TABLE packages
    ADD COLUMN IF NOT EXISTS fup_rate_limit TEXT,
    ADD COLUMN IF NOT EXISTS fup_threshold_bytes BIGINT
        CHECK (fup_threshold_bytes IS NULL OR fup_threshold_bytes > 0),
    ADD COLUMN IF NOT EXISTS promo_code TEXT,
    ADD COLUMN IF NOT EXISTS promo_percent INT
        CHECK (promo_percent IS NULL OR (promo_percent >= 1 AND promo_percent <= 100)),
    ADD COLUMN IF NOT EXISTS promo_max_redemptions INT
        CHECK (promo_max_redemptions IS NULL OR promo_max_redemptions > 0),
    ADD COLUMN IF NOT EXISTS promo_expires_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS idx_packages_org_promo_code
    ON packages(org_id, lower(promo_code))
    WHERE promo_code IS NOT NULL AND promo_code <> '';

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
    GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
