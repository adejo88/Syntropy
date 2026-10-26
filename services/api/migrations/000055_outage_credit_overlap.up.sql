-- Per-entitlement outage credit. The paid expiry is snapshotted before any
-- credit for this outage so later sweeps cannot treat restored time as newly
-- lost time. credit_model flat marks outages already paid as one shared
-- duration; those rows are not credited again.
ALTER TABLE router_outages
    ADD COLUMN credit_model TEXT NOT NULL DEFAULT 'overlap'
        CHECK (credit_model IN ('flat', 'overlap'));

UPDATE router_outages
SET credit_model = 'flat'
WHERE compensated_sec > 0;

CREATE TABLE entitlement_outage_credits (
    outage_id        UUID NOT NULL REFERENCES router_outages(id) ON DELETE CASCADE,
    entitlement_id   UUID NOT NULL REFERENCES entitlements(id) ON DELETE CASCADE,
    paid_expires_at  TIMESTAMPTZ NOT NULL,
    credited_sec     BIGINT NOT NULL DEFAULT 0 CHECK (credited_sec >= 0),
    notified_at      TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (outage_id, entitlement_id)
);

CREATE INDEX entitlement_outage_credits_entitlement
    ON entitlement_outage_credits (entitlement_id);

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON entitlement_outage_credits TO syntropy_app;
  END IF;
END $$;
