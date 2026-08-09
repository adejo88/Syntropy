ALTER TABLE routers
    DROP COLUMN IF EXISTS bootstrap_secrets_delivered_at,
    DROP COLUMN IF EXISTS bootstrap_mode;
