-- Composite (org_id, id) targets so a child row cannot point at another
-- organization's parent. Existing cross-org rows abort this migration.
-- session_bindings has no org_id; nas_id is asserted, not constrained.
-- Customer-account keys from 000050 are left as they are.

ALTER TABLE sites ADD CONSTRAINT sites_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE routers ADD CONSTRAINT routers_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE packages ADD CONSTRAINT packages_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE payment_intents ADD CONSTRAINT payment_intents_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE entitlements ADD CONSTRAINT entitlements_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE vouchers ADD CONSTRAINT vouchers_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE voucher_batches ADD CONSTRAINT voucher_batches_org_id_id_key UNIQUE (org_id, id);

-- A missing child relation is the only skip. A relation that exists is checked.
DO $check$
DECLARE
    spec record;
    hit boolean;
BEGIN
    FOR spec IN
        SELECT * FROM (VALUES
            ('public.payment_intents', 'payment_intents.package', $q$
                SELECT 1 FROM payment_intents pi
                JOIN packages p ON p.id = pi.package_id
                WHERE pi.org_id <> p.org_id
            $q$),
            ('public.payment_intents', 'payment_intents.router', $q$
                SELECT 1 FROM payment_intents pi
                JOIN routers r ON r.id = pi.router_id
                WHERE pi.org_id <> r.org_id
            $q$),
            ('public.entitlements', 'entitlements.router', $q$
                SELECT 1 FROM entitlements e
                JOIN routers r ON r.id = e.router_id
                WHERE e.router_id IS NOT NULL AND e.org_id <> r.org_id
            $q$),
            ('public.entitlements', 'entitlements.site', $q$
                SELECT 1 FROM entitlements e
                JOIN sites s ON s.id = e.site_id
                WHERE e.site_id IS NOT NULL AND e.org_id <> s.org_id
            $q$),
            ('public.entitlements', 'entitlements.intent', $q$
                SELECT 1 FROM entitlements e
                JOIN payment_intents pi ON pi.id = e.payment_intent_id
                WHERE e.payment_intent_id IS NOT NULL AND e.org_id <> pi.org_id
            $q$),
            ('public.payments', 'payments.intent', $q$
                SELECT 1 FROM payments py
                JOIN payment_intents pi ON pi.id = py.intent_id
                WHERE py.org_id <> pi.org_id
            $q$),
            ('public.voucher_batches', 'voucher_batches.package', $q$
                SELECT 1 FROM voucher_batches b
                JOIN packages p ON p.id = b.package_id
                WHERE b.org_id <> p.org_id
            $q$),
            ('public.vouchers', 'vouchers.batch', $q$
                SELECT 1 FROM vouchers v
                JOIN voucher_batches b ON b.id = v.batch_id
                WHERE v.batch_id IS NOT NULL AND v.org_id <> b.org_id
            $q$),
            ('public.payment_intents', 'payment_intents.voucher', $q$
                SELECT 1 FROM payment_intents pi
                JOIN vouchers v ON v.id = pi.voucher_id
                WHERE pi.voucher_id IS NOT NULL AND pi.org_id <> v.org_id
            $q$),
            ('public.devices', 'devices.router', $q$
                SELECT 1 FROM devices d
                JOIN routers r ON r.id = d.router_id
                WHERE d.org_id <> r.org_id
            $q$),
            ('public.devices', 'devices.package', $q$
                SELECT 1 FROM devices d
                JOIN packages p ON p.id = d.package_id
                WHERE d.package_id IS NOT NULL AND d.org_id <> p.org_id
            $q$),
            ('public.devices', 'devices.entitlement', $q$
                SELECT 1 FROM devices d
                JOIN entitlements e ON e.id = d.entitlement_id
                WHERE d.entitlement_id IS NOT NULL AND d.org_id <> e.org_id
            $q$),
            ('public.routers', 'routers.site', $q$
                SELECT 1 FROM routers r
                JOIN sites s ON s.id = r.site_id
                WHERE r.org_id <> s.org_id
            $q$),
            ('public.wg_peers', 'wg_peers.router', $q$
                SELECT 1 FROM wg_peers w
                JOIN routers r ON r.id = w.router_id
                WHERE w.org_id <> r.org_id
            $q$),
            ('public.session_bindings', 'session_bindings.nas', $q$
                SELECT 1 FROM session_bindings sb
                JOIN entitlements e ON e.id = sb.entitlement_id
                JOIN routers r ON r.id = sb.nas_id
                WHERE sb.nas_id IS NOT NULL AND e.org_id <> r.org_id
            $q$)
        ) AS v(child, label, query)
    LOOP
        IF to_regclass(spec.child) IS NULL THEN
            CONTINUE;
        END IF;
        EXECUTE 'SELECT EXISTS (' || spec.query || ')' INTO hit;
        IF hit THEN
            RAISE EXCEPTION 'cross-org row: %', spec.label;
        END IF;
    END LOOP;
END
$check$;

ALTER TABLE routers
    ADD CONSTRAINT routers_org_site_fkey
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id)
    MATCH SIMPLE ON DELETE CASCADE NOT VALID;
ALTER TABLE payment_intents
    ADD CONSTRAINT payment_intents_org_package_fkey
    FOREIGN KEY (org_id, package_id) REFERENCES packages (org_id, id)
    MATCH SIMPLE NOT VALID;
ALTER TABLE payment_intents
    ADD CONSTRAINT payment_intents_org_router_fkey
    FOREIGN KEY (org_id, router_id) REFERENCES routers (org_id, id)
    MATCH SIMPLE NOT VALID;
ALTER TABLE payments
    ADD CONSTRAINT payments_org_intent_fkey
    FOREIGN KEY (org_id, intent_id) REFERENCES payment_intents (org_id, id)
    MATCH SIMPLE NOT VALID;
ALTER TABLE entitlements
    ADD CONSTRAINT entitlements_org_router_fkey
    FOREIGN KEY (org_id, router_id) REFERENCES routers (org_id, id)
    MATCH SIMPLE NOT VALID;
ALTER TABLE entitlements
    ADD CONSTRAINT entitlements_org_site_fkey
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id)
    MATCH SIMPLE NOT VALID;
ALTER TABLE entitlements
    ADD CONSTRAINT entitlements_org_payment_intent_fkey
    FOREIGN KEY (org_id, payment_intent_id) REFERENCES payment_intents (org_id, id)
    MATCH SIMPLE NOT VALID;
ALTER TABLE voucher_batches
    ADD CONSTRAINT voucher_batches_org_package_fkey
    FOREIGN KEY (org_id, package_id) REFERENCES packages (org_id, id)
    MATCH SIMPLE NOT VALID;
ALTER TABLE vouchers
    ADD CONSTRAINT vouchers_org_batch_fkey
    FOREIGN KEY (org_id, batch_id) REFERENCES voucher_batches (org_id, id)
    MATCH SIMPLE NOT VALID;
ALTER TABLE payment_intents
    ADD CONSTRAINT payment_intents_org_voucher_fkey
    FOREIGN KEY (org_id, voucher_id) REFERENCES vouchers (org_id, id)
    MATCH SIMPLE NOT VALID;
ALTER TABLE devices
    ADD CONSTRAINT devices_org_router_fkey
    FOREIGN KEY (org_id, router_id) REFERENCES routers (org_id, id)
    MATCH SIMPLE ON DELETE CASCADE NOT VALID;
ALTER TABLE devices
    ADD CONSTRAINT devices_org_package_fkey
    FOREIGN KEY (org_id, package_id) REFERENCES packages (org_id, id)
    MATCH SIMPLE ON DELETE SET NULL (package_id) NOT VALID;
ALTER TABLE devices
    ADD CONSTRAINT devices_org_entitlement_fkey
    FOREIGN KEY (org_id, entitlement_id) REFERENCES entitlements (org_id, id)
    MATCH SIMPLE ON DELETE SET NULL (entitlement_id) NOT VALID;
ALTER TABLE wg_peers
    ADD CONSTRAINT wg_peers_org_router_fkey
    FOREIGN KEY (org_id, router_id) REFERENCES routers (org_id, id)
    MATCH SIMPLE ON DELETE CASCADE NOT VALID;

-- Release the access-exclusive lock from the catalog changes before validation.
COMMIT;

ALTER TABLE routers VALIDATE CONSTRAINT routers_org_site_fkey;
ALTER TABLE payment_intents VALIDATE CONSTRAINT payment_intents_org_package_fkey;
ALTER TABLE payment_intents VALIDATE CONSTRAINT payment_intents_org_router_fkey;
ALTER TABLE payments VALIDATE CONSTRAINT payments_org_intent_fkey;
ALTER TABLE entitlements VALIDATE CONSTRAINT entitlements_org_router_fkey;
ALTER TABLE entitlements VALIDATE CONSTRAINT entitlements_org_site_fkey;
ALTER TABLE entitlements VALIDATE CONSTRAINT entitlements_org_payment_intent_fkey;
ALTER TABLE voucher_batches VALIDATE CONSTRAINT voucher_batches_org_package_fkey;
ALTER TABLE vouchers VALIDATE CONSTRAINT vouchers_org_batch_fkey;
ALTER TABLE payment_intents VALIDATE CONSTRAINT payment_intents_org_voucher_fkey;
ALTER TABLE devices VALIDATE CONSTRAINT devices_org_router_fkey;
ALTER TABLE devices VALIDATE CONSTRAINT devices_org_package_fkey;
ALTER TABLE devices VALIDATE CONSTRAINT devices_org_entitlement_fkey;
ALTER TABLE wg_peers VALIDATE CONSTRAINT wg_peers_org_router_fkey;

-- Drop the single-column foreign key only when it is the one this constraint replaces.
DO $drop$
DECLARE
    spec record;
    n integer;
    found_name text;
    found_parent text;
    found_del text;
    found_upd text;
    found_match text;
BEGIN
    FOR spec IN
        SELECT * FROM (VALUES
            ('routers', 'site_id', 'sites', 'routers_site_id_fkey', 'c'),
            ('payment_intents', 'package_id', 'packages', 'payment_intents_package_id_fkey', 'a'),
            ('payment_intents', 'router_id', 'routers', 'payment_intents_router_id_fkey', 'a'),
            ('payments', 'intent_id', 'payment_intents', 'payments_intent_id_fkey', 'a'),
            ('entitlements', 'router_id', 'routers', 'entitlements_router_id_fkey', 'a'),
            ('entitlements', 'site_id', 'sites', 'entitlements_site_id_fkey', 'a'),
            ('entitlements', 'payment_intent_id', 'payment_intents', 'entitlements_payment_intent_id_fkey', 'a'),
            ('voucher_batches', 'package_id', 'packages', 'voucher_batches_package_id_fkey', 'a'),
            ('vouchers', 'batch_id', 'voucher_batches', 'vouchers_batch_id_fkey', 'a'),
            ('payment_intents', 'voucher_id', 'vouchers', 'payment_intents_voucher_id_fkey', 'a'),
            ('devices', 'router_id', 'routers', 'devices_router_id_fkey', 'c'),
            ('devices', 'package_id', 'packages', 'devices_package_id_fkey', 'n'),
            ('devices', 'entitlement_id', 'entitlements', 'devices_entitlement_id_fkey', 'n'),
            ('wg_peers', 'router_id', 'routers', 'wg_peers_router_id_fkey', 'c')
        ) AS v(child, col, parent, cname, deltype)
    LOOP
        SELECT count(*) INTO n
        FROM pg_constraint c
        JOIN pg_class child ON child.oid = c.conrelid
        JOIN pg_namespace ns ON ns.oid = child.relnamespace
        JOIN pg_class ref ON ref.oid = c.confrelid
        WHERE ns.nspname = 'public'
          AND child.relname = spec.child
          AND c.contype = 'f'
          AND array_length(c.conkey, 1) = 1
          AND array_length(c.confkey, 1) = 1
          AND EXISTS (
              SELECT 1 FROM pg_attribute a
              WHERE a.attrelid = child.oid
                AND a.attnum = c.conkey[1]
                AND a.attname = spec.col
                AND NOT a.attisdropped
          )
          AND EXISTS (
              SELECT 1 FROM pg_attribute a
              WHERE a.attrelid = ref.oid
                AND a.attnum = c.confkey[1]
                AND a.attname = 'id'
                AND NOT a.attisdropped
          );
        IF n <> 1 THEN
            RAISE EXCEPTION 'expected one single-column foreign key on %.%, found %', spec.child, spec.col, n;
        END IF;

        SELECT c.conname, ref.relname, c.confdeltype::text, c.confupdtype::text, c.confmatchtype::text
          INTO found_name, found_parent, found_del, found_upd, found_match
        FROM pg_constraint c
        JOIN pg_class child ON child.oid = c.conrelid
        JOIN pg_namespace ns ON ns.oid = child.relnamespace
        JOIN pg_class ref ON ref.oid = c.confrelid
        WHERE ns.nspname = 'public'
          AND child.relname = spec.child
          AND c.contype = 'f'
          AND array_length(c.conkey, 1) = 1
          AND array_length(c.confkey, 1) = 1
          AND EXISTS (
              SELECT 1 FROM pg_attribute a
              WHERE a.attrelid = child.oid
                AND a.attnum = c.conkey[1]
                AND a.attname = spec.col
                AND NOT a.attisdropped
          )
          AND EXISTS (
              SELECT 1 FROM pg_attribute a
              WHERE a.attrelid = ref.oid
                AND a.attnum = c.confkey[1]
                AND a.attname = 'id'
                AND NOT a.attisdropped
          );

        IF found_name IS DISTINCT FROM spec.cname
           OR found_parent IS DISTINCT FROM spec.parent
           OR found_del IS DISTINCT FROM spec.deltype
           OR found_upd IS DISTINCT FROM 'a'
           OR found_match IS DISTINCT FROM 's' THEN
            RAISE EXCEPTION 'refusing to drop %.% foreign key % (parent %, on delete %, on update %, match %)',
                spec.child, spec.col, found_name, found_parent, found_del, found_upd, found_match;
        END IF;
        EXECUTE format('ALTER TABLE %I DROP CONSTRAINT %I', spec.child, found_name);
    END LOOP;
END
$drop$;
