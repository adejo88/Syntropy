-- Allow syntropy_app to read platform_plans and org_subscriptions when platform admin is on
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_policies 
        WHERE tablename = 'org_subscriptions' AND policyname = 'syntropy_platform_admin'
    ) THEN
        CREATE POLICY syntropy_platform_admin ON org_subscriptions
            TO syntropy_app
            USING (current_setting('syntropy.platform_admin', true) = 'on')
            WITH CHECK (current_setting('syntropy.platform_admin', true) = 'on');
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_policies 
        WHERE tablename = 'platform_plans' AND policyname = 'syntropy_platform_admin'
    ) THEN
        CREATE POLICY syntropy_platform_admin ON platform_plans
            TO syntropy_app
            USING (current_setting('syntropy.platform_admin', true) = 'on')
            WITH CHECK (current_setting('syntropy.platform_admin', true) = 'on');
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_policies 
        WHERE tablename = 'platform_invoices' AND policyname = 'syntropy_platform_admin'
    ) THEN
        CREATE POLICY syntropy_platform_admin ON platform_invoices
            TO syntropy_app
            USING (current_setting('syntropy.platform_admin', true) = 'on')
            WITH CHECK (current_setting('syntropy.platform_admin', true) = 'on');
    END IF;
END $$;

-- Seed default catalog tiers if none present
INSERT INTO platform_plans (code, interval, amount_kobo, currency, max_sites, max_routers, active)
VALUES 
  ('starter-monthly', 'monthly', 2500000, 'NGN', 1, 2, true),
  ('growth-monthly', 'monthly', 7500000, 'NGN', 5, 10, true),
  ('scale-monthly', 'monthly', 18000000, 'NGN', 20, 50, true),
  ('enterprise-monthly', 'monthly', 50000000, 'NGN', 100, 250, true)
ON CONFLICT (code) DO NOTHING;
