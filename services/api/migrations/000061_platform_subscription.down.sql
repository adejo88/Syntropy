DROP FUNCTION IF EXISTS syntropy_platform_put_invoice(uuid, text, text, bigint, text, timestamptz, bytea);
DROP FUNCTION IF EXISTS syntropy_platform_apply_webhook(text, text, uuid, bigint, text, text, text, text, timestamptz, timestamptz, bytea, integer, text);
DROP FUNCTION IF EXISTS syntropy_platform_sweep_subscriptions(integer);
DROP FUNCTION IF EXISTS syntropy_platform_backfill_subscriptions();
DROP FUNCTION IF EXISTS syntropy_platform_store_plan(bigint, text);

DROP TABLE IF EXISTS platform_webhook_events;
DROP TABLE IF EXISTS platform_invoices;
DROP TABLE IF EXISTS org_subscriptions;
DROP TABLE IF EXISTS platform_plans;
