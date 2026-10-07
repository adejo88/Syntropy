-- Single-use tenant activation codes. The platform admin mints them from the
-- web UI and hands them to new customers, who redeem them at /get-started to
-- run the same onboarding pipeline the closed signup form used.
--
-- Codes are stored only as HMAC-SHA256 digests (see internal/activation/hash.go):
-- a table leak yields no usable codes. status moves pending -> claimed ->
-- redeemed; a row stuck in 'claimed' (crash between claim and org creation) is
-- deliberately unrecoverable from the API — fail-closed, mint a new code.

CREATE TABLE activation_codes (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code_hash         BYTEA NOT NULL,
    code_hint         TEXT NOT NULL DEFAULT '',
    note              TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'pending'
                      CHECK (status IN ('pending', 'claimed', 'redeemed', 'voided')),
    expires_at        TIMESTAMPTZ NOT NULL,
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    claimed_at        TIMESTAMPTZ,
    redeemed_at       TIMESTAMPTZ,
    redeemed_org_id   UUID REFERENCES organizations(id) ON DELETE SET NULL,
    redeemed_user_id  UUID REFERENCES users(id) ON DELETE SET NULL,
    voided_at         TIMESTAMPTZ,
    voided_by         UUID REFERENCES users(id) ON DELETE SET NULL
);

CREATE UNIQUE INDEX idx_activation_codes_hash ON activation_codes(code_hash);
CREATE INDEX idx_activation_codes_created ON activation_codes(created_at DESC);
