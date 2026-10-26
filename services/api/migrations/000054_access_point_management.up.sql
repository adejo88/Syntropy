-- Access-point management addresses. VLAN 88 is a code constant, not a column.
-- applied_at stays the legacy hotspot-bypass timestamp.
ALTER TABLE router_access_points
    ADD COLUMN uplink_port TEXT NOT NULL DEFAULT '',
    ADD COLUMN address INET,
    ADD COLUMN lease_applied_at TIMESTAMPTZ,
    ADD COLUMN bypass_cleared_at TIMESTAMPTZ;

CREATE UNIQUE INDEX router_access_points_address_uidx
    ON router_access_points (router_id, address)
    WHERE address IS NOT NULL;

ALTER TABLE router_access_points
    ADD CONSTRAINT router_access_points_address_range
    CHECK (
        address IS NULL
        OR (address >= '10.88.0.10'::inet AND address <= '10.88.0.250'::inet)
    );
