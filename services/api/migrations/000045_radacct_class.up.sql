-- RFC 2866 §5.5 Class persistence: FreeRADIUS 3.2 stores the NAS-echoed
-- Class attribute here once the sql module `class` opt-in is enabled
-- (patch-sql-queries.sh) and Access-Accept carries Class = entitlement_id
-- (radiuswriter BuildAccessReplyAttrs). Nullable: sessions created before
-- the opt-in, and NASes that drop Class, store NULL.
ALTER TABLE radacct ADD COLUMN IF NOT EXISTS class TEXT;
