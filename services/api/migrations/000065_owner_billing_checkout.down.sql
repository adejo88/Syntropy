DROP FUNCTION IF EXISTS syntropy_platform_apply_webhook_v2(text, text, uuid, bigint, text, text, text, text, text, timestamptz, timestamptz, bytea, integer, text);
DROP FUNCTION IF EXISTS syntropy_platform_mark_replaced(uuid, text);
DROP FUNCTION IF EXISTS syntropy_platform_bind_plan_code(uuid, text);
DROP FUNCTION IF EXISTS syntropy_subscription_gate(uuid, text);

DROP TABLE IF EXISTS platform_checkouts;

ALTER TABLE org_subscriptions DROP COLUMN IF EXISTS paystack_email_token;
