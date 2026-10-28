ALTER TABLE packages DROP CONSTRAINT packages_org_site_fkey;

DROP INDEX packages_org_site_name_service_uidx;
DROP INDEX packages_org_name_service_null_site_uidx;

ALTER TABLE packages
    ADD CONSTRAINT packages_org_id_name_service_type_key
    UNIQUE (org_id, name, service_type);

ALTER TABLE packages DROP COLUMN site_id;
