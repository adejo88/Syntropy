-- Optional package venue. NULL site_id stays org-wide; existing rows are not rewritten.
-- routers.portal_slug is not renamed. sites has no slug.

ALTER TABLE packages
    ADD COLUMN site_id UUID;

ALTER TABLE packages
    ADD CONSTRAINT packages_org_site_fkey
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id)
    MATCH SIMPLE
    NOT VALID;

ALTER TABLE packages VALIDATE CONSTRAINT packages_org_site_fkey;

ALTER TABLE packages DROP CONSTRAINT packages_org_id_name_service_type_key;

CREATE UNIQUE INDEX packages_org_site_name_service_uidx
    ON packages (org_id, site_id, name, service_type)
    WHERE site_id IS NOT NULL;

CREATE UNIQUE INDEX packages_org_name_service_null_site_uidx
    ON packages (org_id, name, service_type)
    WHERE site_id IS NULL;
