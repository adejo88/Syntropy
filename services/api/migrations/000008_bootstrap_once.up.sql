-- One-time bootstrap secret delivery tracking (security design)
ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS bootstrap_secrets_delivered_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS bootstrap_mode TEXT
        CHECK (bootstrap_mode IS NULL OR bootstrap_mode IN ('full', 'vpn_only'));

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO syntropy_app;
  END IF;
END $$;
