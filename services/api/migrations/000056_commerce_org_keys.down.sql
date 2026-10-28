ALTER TABLE routers DROP CONSTRAINT routers_org_site_fkey;
ALTER TABLE payment_intents DROP CONSTRAINT payment_intents_org_package_fkey;
ALTER TABLE payment_intents DROP CONSTRAINT payment_intents_org_router_fkey;
ALTER TABLE payment_intents DROP CONSTRAINT payment_intents_org_voucher_fkey;
ALTER TABLE payments DROP CONSTRAINT payments_org_intent_fkey;
ALTER TABLE entitlements DROP CONSTRAINT entitlements_org_router_fkey;
ALTER TABLE entitlements DROP CONSTRAINT entitlements_org_site_fkey;
ALTER TABLE entitlements DROP CONSTRAINT entitlements_org_payment_intent_fkey;
ALTER TABLE voucher_batches DROP CONSTRAINT voucher_batches_org_package_fkey;
ALTER TABLE vouchers DROP CONSTRAINT vouchers_org_batch_fkey;
ALTER TABLE devices DROP CONSTRAINT devices_org_router_fkey;
ALTER TABLE devices DROP CONSTRAINT devices_org_package_fkey;
ALTER TABLE devices DROP CONSTRAINT devices_org_entitlement_fkey;
ALTER TABLE wg_peers DROP CONSTRAINT wg_peers_org_router_fkey;

ALTER TABLE routers
    ADD CONSTRAINT routers_site_id_fkey
    FOREIGN KEY (site_id) REFERENCES sites (id) ON DELETE CASCADE;
ALTER TABLE payment_intents
    ADD CONSTRAINT payment_intents_package_id_fkey
    FOREIGN KEY (package_id) REFERENCES packages (id);
ALTER TABLE payment_intents
    ADD CONSTRAINT payment_intents_router_id_fkey
    FOREIGN KEY (router_id) REFERENCES routers (id);
ALTER TABLE payments
    ADD CONSTRAINT payments_intent_id_fkey
    FOREIGN KEY (intent_id) REFERENCES payment_intents (id);
ALTER TABLE entitlements
    ADD CONSTRAINT entitlements_router_id_fkey
    FOREIGN KEY (router_id) REFERENCES routers (id);
ALTER TABLE entitlements
    ADD CONSTRAINT entitlements_site_id_fkey
    FOREIGN KEY (site_id) REFERENCES sites (id);
ALTER TABLE entitlements
    ADD CONSTRAINT entitlements_payment_intent_id_fkey
    FOREIGN KEY (payment_intent_id) REFERENCES payment_intents (id);
ALTER TABLE voucher_batches
    ADD CONSTRAINT voucher_batches_package_id_fkey
    FOREIGN KEY (package_id) REFERENCES packages (id);
ALTER TABLE vouchers
    ADD CONSTRAINT vouchers_batch_id_fkey
    FOREIGN KEY (batch_id) REFERENCES voucher_batches (id);
ALTER TABLE payment_intents
    ADD CONSTRAINT payment_intents_voucher_id_fkey
    FOREIGN KEY (voucher_id) REFERENCES vouchers (id);
ALTER TABLE devices
    ADD CONSTRAINT devices_router_id_fkey
    FOREIGN KEY (router_id) REFERENCES routers (id) ON DELETE CASCADE;
ALTER TABLE devices
    ADD CONSTRAINT devices_package_id_fkey
    FOREIGN KEY (package_id) REFERENCES packages (id) ON DELETE SET NULL;
ALTER TABLE devices
    ADD CONSTRAINT devices_entitlement_id_fkey
    FOREIGN KEY (entitlement_id) REFERENCES entitlements (id) ON DELETE SET NULL;
ALTER TABLE wg_peers
    ADD CONSTRAINT wg_peers_router_id_fkey
    FOREIGN KEY (router_id) REFERENCES routers (id) ON DELETE CASCADE;

ALTER TABLE sites DROP CONSTRAINT sites_org_id_id_key;
ALTER TABLE routers DROP CONSTRAINT routers_org_id_id_key;
ALTER TABLE packages DROP CONSTRAINT packages_org_id_id_key;
ALTER TABLE payment_intents DROP CONSTRAINT payment_intents_org_id_id_key;
ALTER TABLE entitlements DROP CONSTRAINT entitlements_org_id_id_key;
ALTER TABLE vouchers DROP CONSTRAINT vouchers_org_id_id_key;
ALTER TABLE voucher_batches DROP CONSTRAINT voucher_batches_org_id_id_key;
