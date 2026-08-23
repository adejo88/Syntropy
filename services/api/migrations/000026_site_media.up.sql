CREATE TABLE site_media (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id        UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    site_id       UUID NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
    kind          TEXT NOT NULL CHECK (kind IN ('logo', 'banner', 'background')),
    content_type  TEXT NOT NULL,
    bytes         BYTEA NOT NULL,
    byte_size     INT NOT NULL CHECK (byte_size > 0),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (site_id, kind)
);

CREATE INDEX idx_site_media_org ON site_media(org_id);
