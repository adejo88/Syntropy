DROP FUNCTION IF EXISTS syntropy_note_client_seen(text, inet);
DROP FUNCTION IF EXISTS syntropy_coa_secret(text);
DROP FUNCTION IF EXISTS syntropy_radius_client(inet);
DROP FUNCTION IF EXISTS syntropy_accounting_on_legacy(text);
DROP FUNCTION IF EXISTS syntropy_accounting_on_specific(inet);
DROP FUNCTION IF EXISTS syntropy_site_authorize(text, text, inet);
DROP TABLE IF EXISTS radius_client_seen;
