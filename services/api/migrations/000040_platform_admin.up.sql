-- Platform-level admin: an operator of the Syntropy deployment itself, distinct
-- from the org-scoped roles (owner/admin/cashier/viewer). Platform admins mint
-- activation codes so new tenants can self-provision without shell access.

ALTER TABLE users ADD COLUMN is_platform_admin BOOLEAN NOT NULL DEFAULT FALSE;

-- One-time setup credential for the seeded platform admin. The seeder creates
-- the account with a discard bcrypt hash (login impossible) and stores only the
-- SHA-256 of the setup token; completing setup swaps in the real bcrypt hash and
-- clears both columns.
ALTER TABLE users ADD COLUMN setup_token_hash BYTEA;
ALTER TABLE users ADD COLUMN setup_token_expires_at TIMESTAMPTZ;

CREATE INDEX idx_users_setup_token ON users(setup_token_hash)
    WHERE setup_token_hash IS NOT NULL;
