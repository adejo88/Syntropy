-- Customer identity is separate from phone-keyed CRM records. No historical
-- purchase, credit, or entitlement is claimed by matching a phone number.
CREATE TABLE customer_accounts (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 org_id UUID NOT NULL REFERENCES organizations(id),
 phone TEXT CHECK (phone ~ '^0[0-9]{10}$'),
 password_hash TEXT NOT NULL,
 status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','blocked','closed')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 CHECK ((status='closed') = (phone IS NULL)),
 UNIQUE(org_id,phone), UNIQUE(org_id,id)
);
CREATE TABLE customer_account_settings (
 org_id UUID PRIMARY KEY REFERENCES organizations(id),
 registration_enabled BOOLEAN NOT NULL DEFAULT false,
 purchases_enabled BOOLEAN NOT NULL DEFAULT false,
 rate_limit_key BYTEA NOT NULL DEFAULT gen_random_bytes(32) CHECK(octet_length(rate_limit_key)=32)
);
CREATE TABLE customer_account_sessions (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 org_id UUID NOT NULL,
 account_id UUID NOT NULL,
 token_hash BYTEA NOT NULL UNIQUE CHECK(octet_length(token_hash)=32),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 expires_at TIMESTAMPTZ NOT NULL DEFAULT now()+interval '30 days',
 authenticated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 revoked_at TIMESTAMPTZ,
 device_label TEXT NOT NULL DEFAULT '',
 FOREIGN KEY(org_id,account_id) REFERENCES customer_accounts(org_id,id)
);
CREATE INDEX customer_sessions_account ON customer_account_sessions(org_id,account_id,created_at DESC) WHERE revoked_at IS NULL;
ALTER TABLE payment_intents ADD COLUMN customer_account_id UUID,
 ADD CONSTRAINT payment_intents_customer_account_fk FOREIGN KEY(org_id,customer_account_id) REFERENCES customer_accounts(org_id,id);
ALTER TABLE entitlements ADD COLUMN customer_account_id UUID,
 ADD CONSTRAINT entitlements_customer_account_fk FOREIGN KEY(org_id,customer_account_id) REFERENCES customer_accounts(org_id,id);
CREATE INDEX customer_entitlements_history ON entitlements(org_id,customer_account_id,created_at DESC,id DESC) WHERE customer_account_id IS NOT NULL;
CREATE INDEX customer_intents_history ON payment_intents(org_id,customer_account_id,created_at DESC,id DESC) WHERE customer_account_id IS NOT NULL;

-- Fulfillment workers and grace provisioning inherit ownership in the same
-- transaction. Gift voucher ownership is set by its authenticated redeemer.
CREATE FUNCTION customer_entitlement_owner() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_id uuid;
BEGIN
 IF TG_OP='UPDATE' AND OLD.customer_account_id IS NOT NULL AND NEW.customer_account_id IS DISTINCT FROM OLD.customer_account_id THEN
  RAISE EXCEPTION 'customer entitlement ownership cannot be transferred';
 END IF;
 IF NEW.payment_intent_id IS NOT NULL THEN
  SELECT customer_account_id INTO owner_id FROM payment_intents WHERE id=NEW.payment_intent_id AND org_id=NEW.org_id FOR SHARE;
  IF NEW.customer_account_id IS NOT NULL AND NEW.customer_account_id IS DISTINCT FROM owner_id THEN
   RAISE EXCEPTION 'customer entitlement ownership must match order';
  END IF;
  NEW.customer_account_id := owner_id;
 ELSIF TG_OP='INSERT' AND NEW.customer_account_id IS NOT NULL THEN
  PERFORM 1 FROM customer_accounts WHERE org_id=NEW.org_id AND id=NEW.customer_account_id AND status='active' FOR KEY SHARE;
  IF NOT FOUND THEN RAISE EXCEPTION 'account cannot acquire new entitlements'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER customer_entitlement_owner BEFORE INSERT OR UPDATE OF customer_account_id,payment_intent_id ON entitlements FOR EACH ROW EXECUTE FUNCTION customer_entitlement_owner();
CREATE FUNCTION customer_intent_owner() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='UPDATE' AND OLD.customer_account_id IS NOT NULL AND NEW.customer_account_id IS DISTINCT FROM OLD.customer_account_id THEN
  RAISE EXCEPTION 'customer order ownership cannot be transferred';
 END IF;
 IF NEW.customer_account_id IS NOT NULL THEN
  PERFORM 1 FROM customer_accounts WHERE org_id=NEW.org_id AND id=NEW.customer_account_id AND status='active' FOR KEY SHARE;
  IF NOT FOUND THEN RAISE EXCEPTION 'account cannot acquire new orders'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER customer_intent_owner BEFORE INSERT OR UPDATE OF customer_account_id ON payment_intents FOR EACH ROW EXECUTE FUNCTION customer_intent_owner();

CREATE TABLE customer_claims (
 intent_id UUID PRIMARY KEY REFERENCES payment_intents(id),
 org_id UUID NOT NULL REFERENCES organizations(id),
 token_hash BYTEA NOT NULL UNIQUE CHECK(octet_length(token_hash)=32),
 expires_at TIMESTAMPTZ NOT NULL,
 consumed_by UUID,
 consumed_at TIMESTAMPTZ,
 FOREIGN KEY(org_id,consumed_by) REFERENCES customer_accounts(org_id,id),
 CHECK ((consumed_by IS NULL) = (consumed_at IS NULL))
);
CREATE TABLE customer_account_recoveries (
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(), org_id UUID NOT NULL,
 account_id UUID NOT NULL, token_hash BYTEA NOT NULL UNIQUE,
 approved_by UUID NOT NULL REFERENCES users(id), evidence_reference TEXT NOT NULL,
 expires_at TIMESTAMPTZ NOT NULL, consumed_at TIMESTAMPTZ,
 FOREIGN KEY(org_id,account_id) REFERENCES customer_accounts(org_id,id)
);
ALTER TABLE audit_logs DROP CONSTRAINT audit_logs_actor_type_check;
ALTER TABLE audit_logs ADD CONSTRAINT audit_logs_actor_type_check CHECK(actor_type IN ('user','agent','system','device','customer'));
-- The account identifier lives in the already chained metadata, never in the
-- operator-user FK. Preserve the historical chain's canonical payload format.
ALTER TABLE audit_logs ADD CONSTRAINT audit_customer_actor CHECK(actor_type <> 'customer' OR
 (actor_user_id IS NULL AND actor_agent_id IS NULL AND actor_device_id IS NULL AND metadata->>'customer_account_id' IS NOT NULL));

CREATE INDEX customer_sessions_expiry ON customer_account_sessions(expires_at);
CREATE INDEX customer_claims_expiry ON customer_claims(expires_at);
CREATE INDEX customer_recoveries_expiry ON customer_account_recoveries(expires_at);
CREATE INDEX customer_recoveries_account ON customer_account_recoveries(org_id,account_id);
CREATE INDEX portal_rate_counter_expiry ON portal_rate_counters(window_start);
