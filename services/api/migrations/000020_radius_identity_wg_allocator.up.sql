-- Global WG peer IP allocator + unique AllowedIP.
-- One platform RADIUS catch-all is written by Core at bootstrap (not here).

CREATE TABLE IF NOT EXISTS hub_ip_allocator (
    id         INT PRIMARY KEY CHECK (id = 1),
    next_octet INT NOT NULL DEFAULT 2
);

INSERT INTO hub_ip_allocator (id, next_octet)
VALUES (1, 2)
ON CONFLICT (id) DO NOTHING;

-- Seed allocator past any already-assigned hosts so we do not reuse them.
UPDATE hub_ip_allocator a
SET next_octet = GREATEST(
    a.next_octet,
    COALESCE((
        SELECT MAX((string_to_array(host(allowed_ip), '.'))[4]::int) + 1
        FROM wg_peers
        WHERE family(allowed_ip) = 4
    ), 2)
)
WHERE a.id = 1;

UPDATE hub_ip_allocator SET next_octet = 2 WHERE next_octet > 254 OR next_octet < 2;

-- Drop colliding peers (keep newest) then enforce uniqueness.
DELETE FROM wg_peers a
USING wg_peers b
WHERE host(a.allowed_ip) = host(b.allowed_ip)
  AND a.updated_at < b.updated_at;

CREATE UNIQUE INDEX IF NOT EXISTS idx_wg_peers_allowed_ip ON wg_peers (allowed_ip);

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON hub_ip_allocator TO syntropy_app;
  END IF;
END $$;
