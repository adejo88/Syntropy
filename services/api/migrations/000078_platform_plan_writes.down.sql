DROP FUNCTION IF EXISTS syntropy_platform_delete_plan(uuid, uuid);
DROP FUNCTION IF EXISTS syntropy_platform_update_plan(uuid, uuid, bigint, int, int, boolean);
DROP FUNCTION IF EXISTS syntropy_platform_create_plan(uuid, text, bigint, int, int, boolean);
DROP FUNCTION IF EXISTS syntropy_platform_plan_in_use(uuid);
DELETE FROM platform_plans p WHERE p.code = 'operator'
    AND NOT EXISTS (SELECT 1 FROM org_subscriptions s WHERE s.plan_id = p.id);
