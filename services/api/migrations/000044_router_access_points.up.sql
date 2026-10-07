-- Bridged access points (Huawei and others) whose own MAC must skip the
-- hotspot so the AP can reach the internet. Phones on that SSID stay captive.
CREATE TABLE router_access_points (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id       UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id    UUID NOT NULL REFERENCES routers(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    mac_address  TEXT NOT NULL,
    applied_at   TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (router_id, mac_address)
);
CREATE INDEX idx_router_access_points_router ON router_access_points(router_id, created_at DESC);

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON router_access_points TO syntropy_app;
  END IF;
END $$;
