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

-- No priced plans are seeded here: prices are a business decision made in the
-- console (000078 seeds only the unbilled operator plan).
