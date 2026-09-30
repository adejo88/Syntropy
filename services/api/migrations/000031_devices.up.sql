-- HP-17: registered devices (POS / smart TV / CCTV) as paying entitlements.
CREATE TABLE devices (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id           UUID NOT NULL REFERENCES routers(id) ON DELETE CASCADE,
    mac_address         MACADDR NOT NULL,
    class               TEXT NOT NULL DEFAULT 'pos'
                        CHECK (class IN ('pos','tv','cctv','printer','other')),
    name                TEXT,
    package_id          UUID REFERENCES packages(id) ON DELETE SET NULL,
    entitlement_id      UUID UNIQUE REFERENCES entitlements(id) ON DELETE SET NULL,
    status              TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','revoked')),
    created_by_user_id  UUID,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (org_id, router_id, mac_address)
);
CREATE INDEX idx_devices_org ON devices(org_id, updated_at DESC);
CREATE INDEX idx_devices_router ON devices(router_id) WHERE status = 'active';
