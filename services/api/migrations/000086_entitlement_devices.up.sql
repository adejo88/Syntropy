-- The device that currently holds each voucher grant, and the history of
-- takeovers. One current row (released_at IS NULL) per grant.
CREATE TABLE IF NOT EXISTS entitlement_devices (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    entitlement_id  uuid NOT NULL REFERENCES entitlements(id) ON DELETE CASCADE,
    mac             macaddr NOT NULL,
    router_id       uuid REFERENCES routers(id) ON DELETE SET NULL,
    bound_at        timestamptz NOT NULL DEFAULT NOW(),
    last_seen_at    timestamptz NOT NULL DEFAULT NOW(),
    released_at     timestamptz,
    released_reason text CHECK (released_reason IN ('takeover', 'expired', 'admin', 'restore')),
    replaced_by     uuid REFERENCES entitlement_devices(id) ON DELETE SET NULL,
    CHECK ((released_at IS NULL) = (released_reason IS NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS entitlement_devices_current_uidx
    ON entitlement_devices (entitlement_id) WHERE released_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_entitlement_devices_mac
    ON entitlement_devices (mac) WHERE released_at IS NULL;

-- Scoped through entitlements, as session_bindings is (000058).
ALTER TABLE entitlement_devices ENABLE ROW LEVEL SECURITY;
DO $$ BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    CREATE POLICY syntropy_org ON entitlement_devices
      TO syntropy_app
      USING (EXISTS (
        SELECT 1 FROM entitlements e
        WHERE e.id = entitlement_devices.entitlement_id
          AND e.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
      ))
      WITH CHECK (EXISTS (
        SELECT 1 FROM entitlements e
        WHERE e.id = entitlement_devices.entitlement_id
          AND e.org_id = NULLIF(current_setting('syntropy.org_id', true), '')::uuid
      ));
    GRANT SELECT, INSERT, UPDATE, DELETE ON entitlement_devices TO syntropy_app;
  END IF;
END $$;
