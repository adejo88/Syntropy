-- Link an Authula subject to a Syntropy user. No backfill: existing users
-- stay unlinked and keep bcrypt. Authula's own tables are not created here.

CREATE TABLE identity_links (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id),
    provider    text NOT NULL CHECK (provider = 'authula'),
    subject     text NOT NULL,
    linked_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, subject),
    UNIQUE (provider, user_id)
);
