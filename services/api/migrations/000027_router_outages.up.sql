-- Service interruption integrity: router outage tracking for allowance
-- re-injection. When a router heartbeat (WireGuard handshake or edge telemetry)
-- is lost for more than 30 minutes, an outage row is opened and active vouchers
-- on that router are compensated by the outage duration plus a 15-minute buffer.
CREATE TABLE router_outages (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id              UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    router_id           UUID NOT NULL REFERENCES routers(id) ON DELETE CASCADE,
    started_at          TIMESTAMPTZ NOT NULL,
    detected_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_compensated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    compensated_sec     BIGINT NOT NULL DEFAULT 0 CHECK (compensated_sec >= 0),
    resolved_at         TIMESTAMPTZ,
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- At most one open outage per router.
CREATE UNIQUE INDEX idx_router_outages_open ON router_outages(router_id) WHERE resolved_at IS NULL;
CREATE INDEX idx_router_outages_org ON router_outages(org_id, detected_at DESC);
