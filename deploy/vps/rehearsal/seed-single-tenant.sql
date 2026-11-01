-- Synthetic single-tenant data shaped like pre-multitenant production:
-- one org (the live org id), one site, the live router on 10.0.0.2 with its
-- WireGuard peer, the platform catch-all nas row, packages, a voucher batch
-- with vouchers, paid and pending payment intents, payments and entitlements.
-- Every secret and hash here is a fake fixture value.
BEGIN;
INSERT INTO organizations (id, name) VALUES ('506a3ec4-2337-492c-9897-8a0d213bace8', 'Rehearsal Org');
INSERT INTO users (id, email, password_hash) VALUES ('22222222-2222-2222-2222-222222222222', 'owner@rehearsal.invalid', 'fixture-not-a-hash');
INSERT INTO org_members (org_id, user_id, role) VALUES ('506a3ec4-2337-492c-9897-8a0d213bace8', '22222222-2222-2222-2222-222222222222', 'owner');
INSERT INTO sites (id, org_id, name) VALUES ('33333333-3333-3333-3333-333333333333', '506a3ec4-2337-492c-9897-8a0d213bace8', 'Main site');
INSERT INTO routers (id, org_id, site_id, name, portal_slug, nas_identifier, wg_allowed_ip, status)
VALUES ('bbccb1b3-ad51-463b-a6bc-3fec691eb21b', '506a3ec4-2337-492c-9897-8a0d213bace8', '33333333-3333-3333-3333-333333333333',
        'Live gate', 'rehearsal-gate', 'syn-bbccb1b3ad5', '10.0.0.2', 'online');
INSERT INTO wg_peers (router_id, org_id, public_key, allowed_ip, endpoint, persistent_keepalive)
VALUES ('bbccb1b3-ad51-463b-a6bc-3fec691eb21b', '506a3ec4-2337-492c-9897-8a0d213bace8', 'fixture-wg-public-key=', '10.0.0.2/32', '', 25);
INSERT INTO nas (nasname, shortname, type, secret, description)
VALUES ('0.0.0.0/0', 'syntropy-cgnat', 'other', 'fixture-platform-radius-secret', 'platform CGNAT catch-all (NAS-Identifier isolates tenants)');

INSERT INTO packages (id, org_id, name, duration_sec, price_kobo, rate_limit) VALUES
  ('44444444-0000-0000-0000-000000000001', '506a3ec4-2337-492c-9897-8a0d213bace8', '1 hour', 3600, 10000, '2M/2M'),
  ('44444444-0000-0000-0000-000000000002', '506a3ec4-2337-492c-9897-8a0d213bace8', '1 day', 86400, 50000, '5M/5M');

INSERT INTO voucher_batches (id, org_id, package_id, package_snapshot, quantity, unit_price_kobo, total_debit_kobo)
VALUES ('55555555-0000-0000-0000-000000000001', '506a3ec4-2337-492c-9897-8a0d213bace8', '44444444-0000-0000-0000-000000000001',
        '{"name":"1 hour"}', 20, 10000, 200000);
INSERT INTO vouchers (org_id, batch_id, package_snapshot, price_kobo, code_hash)
SELECT '506a3ec4-2337-492c-9897-8a0d213bace8', '55555555-0000-0000-0000-000000000001', '{"name":"1 hour"}', 10000,
       digest('fixture-voucher-' || g, 'sha256')
  FROM generate_series(1, 20) g;

INSERT INTO payment_intents (id, org_id, package_id, router_id, package_snapshot, amount_kobo, paystack_reference, status, payment_intent_expires_at)
SELECT ('66666666-0000-0000-0000-' || lpad(g::text, 12, '0'))::uuid, '506a3ec4-2337-492c-9897-8a0d213bace8',
       '44444444-0000-0000-0000-000000000002', 'bbccb1b3-ad51-463b-a6bc-3fec691eb21b', '{"name":"1 day"}', 50000,
       'fixture-ref-' || g, CASE WHEN g <= 8 THEN 'fulfilled' ELSE 'awaiting_customer_payment' END, now() + interval '1 hour'
  FROM generate_series(1, 10) g;
INSERT INTO payments (org_id, intent_id, amount_kobo, paystack_reference, paystack_transaction_id)
SELECT '506a3ec4-2337-492c-9897-8a0d213bace8', ('66666666-0000-0000-0000-' || lpad(g::text, 12, '0'))::uuid, 50000,
       'fixture-ref-' || g, 900000 + g
  FROM generate_series(1, 8) g;
INSERT INTO entitlements (org_id, router_id, site_id, payment_intent_id, source, package_snapshot, starts_at, expires_at)
SELECT '506a3ec4-2337-492c-9897-8a0d213bace8', 'bbccb1b3-ad51-463b-a6bc-3fec691eb21b', '33333333-3333-3333-3333-333333333333',
       ('66666666-0000-0000-0000-' || lpad(g::text, 12, '0'))::uuid, 'payment', '{"name":"1 day"}', now(), now() + interval '1 day'
  FROM generate_series(1, 8) g;
COMMIT;
