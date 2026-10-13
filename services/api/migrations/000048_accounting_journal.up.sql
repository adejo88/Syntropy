-- Money is posted through finance_post, never through editable report totals.
CREATE TABLE finance_accounts (
    code text PRIMARY KEY,
    name text NOT NULL,
    kind text NOT NULL CHECK (kind IN ('asset','liability','equity','revenue','expense'))
);
INSERT INTO finance_accounts VALUES
 ('provider_clearing','Provider clearing','asset'),
 ('settlement_transit','Settlement awaiting bank match','asset'),
 ('bank','Bank receipts','asset'),
 ('cash','Cash on hand','asset'),
 ('unverified_funding','Funding awaiting evidence','asset'),
 ('agent_credit','Agent prepaid balances','liability'),
 ('customer_credit','Customer prepaid balances','liability'),
 ('deferred_revenue','Undelivered prepaid service','liability'),
 ('unallocated_receipts','Unallocated customer receipts','liability'),
 ('service_revenue','Internet service revenue','revenue'),
 ('sales_returns','Refunds of earned service','revenue'),
 ('operating_expense','Operating expenses','expense'),
 ('gateway_fees','Provider fees','expense'),
 ('expense_payable','Recorded expenses payable','liability'),
 ('opening_equity','Unverified opening position','equity');

CREATE TABLE finance_journals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
    source_key text NOT NULL CHECK (length(source_key) BETWEEN 1 AND 250),
    event_type text NOT NULL,
    environment text NOT NULL CHECK (environment IN ('live','test','legacy')),
    currency text NOT NULL DEFAULT 'NGN' CHECK (currency='NGN'),
    effective_at timestamptz NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    description text NOT NULL,
    actor_id uuid,
    metadata jsonb NOT NULL DEFAULT '{}',
    fingerprint text NOT NULL,
    UNIQUE (org_id, source_key),
    UNIQUE (org_id, id)
);
CREATE INDEX finance_journals_period ON finance_journals(org_id, effective_at, id);
CREATE INDEX finance_journals_recorded ON finance_journals(org_id, recorded_at, id);
CREATE TABLE finance_lines (
    journal_id uuid NOT NULL,
    org_id uuid NOT NULL,
    line_no integer NOT NULL,
    account_code text NOT NULL REFERENCES finance_accounts(code),
    subject_id uuid,
    debit_kobo bigint NOT NULL DEFAULT 0,
    credit_kobo bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (journal_id,line_no),
    FOREIGN KEY (org_id,journal_id) REFERENCES finance_journals(org_id,id) ON DELETE RESTRICT,
    CHECK ((debit_kobo > 0 AND credit_kobo = 0) OR (credit_kobo > 0 AND debit_kobo = 0))
);
CREATE INDEX finance_lines_account ON finance_lines(org_id,account_code,subject_id,journal_id);

CREATE FUNCTION finance_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'posted financial evidence is immutable; append a correction' USING ERRCODE='23514'; END $$;
CREATE TRIGGER finance_journal_immutable BEFORE UPDATE OR DELETE ON finance_journals
 FOR EACH ROW EXECUTE FUNCTION finance_immutable();
CREATE TRIGGER finance_line_immutable BEFORE UPDATE OR DELETE ON finance_lines
 FOR EACH ROW EXECUTE FUNCTION finance_immutable();
CREATE TRIGGER finance_accounts_immutable BEFORE UPDATE OR DELETE ON finance_accounts
 FOR EACH ROW EXECUTE FUNCTION finance_immutable();

-- Deferred validation also protects inserts made by a privileged migration.
CREATE FUNCTION finance_check_balance() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE jid uuid; n bigint; d numeric; c numeric;
BEGIN
 IF TG_TABLE_NAME='finance_journals' THEN jid:=NEW.id; ELSE jid:=NEW.journal_id; END IF;
 SELECT count(*),sum(debit_kobo),sum(credit_kobo) INTO n,d,c FROM finance_lines WHERE journal_id=jid;
 IF n < 2 OR d IS DISTINCT FROM c THEN
   RAISE EXCEPTION 'unbalanced journal %',jid USING ERRCODE='23514';
 END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER finance_balanced_header AFTER INSERT ON finance_journals
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION finance_check_balance();
CREATE CONSTRAINT TRIGGER finance_balanced_lines AFTER INSERT ON finance_lines
 DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION finance_check_balance();

CREATE TABLE finance_period_closes (
 org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
 through_date date NOT NULL,
 actor_id uuid NOT NULL,
 reason text NOT NULL CHECK(length(trim(reason))>=5),
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(org_id,through_date)
);
CREATE TRIGGER finance_close_immutable BEFORE UPDATE OR DELETE ON finance_period_closes
 FOR EACH ROW EXECUTE FUNCTION finance_immutable();

-- Lines are [{account,subject_id,debit_kobo,credit_kobo}]. The unique source key
-- and canonical payload make changed-payload retries a conflict, not a no-op.
CREATE FUNCTION finance_post(
 p_org uuid,p_key text,p_event text,p_environment text,p_at timestamptz,
 p_description text,p_actor uuid,p_metadata jsonb,p_lines jsonb
) RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
DECLARE jid uuid; fp text; oldfp text; d numeric; c numeric; n bigint;
BEGIN
 IF p_at IS NULL OR jsonb_typeof(p_lines) IS DISTINCT FROM 'array' THEN
  RAISE EXCEPTION 'invalid posting' USING ERRCODE='22023';
 END IF;
 SELECT count(*),sum(COALESCE((x->>'debit_kobo')::bigint,0)),sum(COALESCE((x->>'credit_kobo')::bigint,0))
 INTO n,d,c FROM jsonb_array_elements(p_lines) x;
 IF n<2 OR d IS DISTINCT FROM c OR d<=0 THEN
  RAISE EXCEPTION 'posting must balance' USING ERRCODE='23514';
 END IF;
 fp := encode(sha256(convert_to(jsonb_build_object('org',p_org,'event',p_event,'environment',p_environment,
  'at',to_char(p_at AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI:SS.US'),
  'description',p_description,'actor',p_actor,'metadata',p_metadata,'lines',p_lines)::text,'UTF8')),'hex');
 -- Serializes close/post and duplicate keys within an organization. Money
 -- sources acquire their business-row locks before this final posting lock.
 PERFORM pg_advisory_xact_lock(hashtextextended('finance:'||p_org::text,0));
 SELECT id,fingerprint INTO jid,oldfp FROM finance_journals WHERE org_id=p_org AND source_key=p_key;
 IF FOUND THEN
  IF fp<>oldfp THEN RAISE EXCEPTION 'idempotency payload conflict' USING ERRCODE='23505'; END IF;
  RETURN jid;
 END IF;
 IF EXISTS(SELECT 1 FROM finance_period_closes WHERE org_id=p_org AND through_date >= (p_at AT TIME ZONE 'Africa/Lagos')::date) THEN
  RAISE EXCEPTION 'accounting period is closed' USING ERRCODE='23514';
 END IF;
 INSERT INTO finance_journals(org_id,source_key,event_type,environment,effective_at,description,actor_id,metadata,fingerprint)
 VALUES(p_org,p_key,p_event,p_environment,p_at,p_description,p_actor,COALESCE(p_metadata,'{}'),fp) RETURNING id INTO jid;
 INSERT INTO finance_lines(org_id,journal_id,line_no,account_code,subject_id,debit_kobo,credit_kobo)
 SELECT p_org,jid,i::integer,x->>'account',NULLIF(x->>'subject_id','')::uuid,
 COALESCE((x->>'debit_kobo')::bigint,0),COALESCE((x->>'credit_kobo')::bigint,0)
 FROM jsonb_array_elements(p_lines) WITH ORDINALITY AS a(x,i);
 INSERT INTO audit_logs(org_id,actor_type,action,entity_type,entity_id,metadata)
 VALUES(p_org,'system','finance.post','finance_journal',jid,
 jsonb_build_object('source_key',p_key,'event_type',p_event,'amount_kobo',d,'actor_id',p_actor));
 RETURN jid;
END $$;
REVOKE ALL ON FUNCTION finance_post(uuid,text,text,text,timestamptz,text,uuid,jsonb,jsonb) FROM PUBLIC;

CREATE FUNCTION finance_pair(p_debit text,p_credit text,p_amount bigint,p_subject uuid DEFAULT NULL)
 RETURNS jsonb LANGUAGE sql IMMUTABLE AS $$
 SELECT jsonb_build_array(jsonb_build_object('account',p_debit,'debit_kobo',p_amount,'subject_id',p_subject),
 jsonb_build_object('account',p_credit,'credit_kobo',p_amount,'subject_id',p_subject))
$$;

-- Native provider IDs are scoped to the merchant configuration and environment.
ALTER TABLE payment_provider_credentials ADD COLUMN account_id uuid NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE payment_intents ADD COLUMN provider_account_id uuid,
 ADD COLUMN provider_environment text NOT NULL DEFAULT 'legacy' CHECK(provider_environment IN ('live','test','legacy')),
 ADD COLUMN last_verified_at timestamptz,
 ADD COLUMN verification_error text;
ALTER TABLE payments ADD COLUMN provider_account_id uuid,
 ADD COLUMN environment text NOT NULL DEFAULT 'legacy' CHECK(environment IN ('live','test','legacy')),
 ADD COLUMN currency text NOT NULL DEFAULT 'NGN' CHECK(currency='NGN');
UPDATE payment_intents pi SET provider_account_id=c.account_id
 FROM payment_provider_credentials c WHERE c.org_id=pi.org_id AND c.provider=pi.provider;
UPDATE payments p SET provider_account_id=pi.provider_account_id FROM payment_intents pi WHERE pi.id=p.intent_id;
-- Null historical merchant IDs remain explicitly legacy, scoped to organization.
ALTER TABLE payments DROP CONSTRAINT payments_paystack_transaction_id_unique;
DROP INDEX IF EXISTS idx_payments_provider_tx;
CREATE UNIQUE INDEX payments_native_identity ON payments(org_id,provider,COALESCE(provider_account_id,'00000000-0000-0000-0000-000000000000'::uuid),environment,provider_transaction_id);
CREATE UNIQUE INDEX payments_one_receipt_per_intent ON payments(intent_id);
CREATE INDEX finance_pending_verification ON payment_intents(last_verified_at NULLS FIRST,created_at)
 WHERE status IN ('created','checkout_opened','awaiting_customer_payment','initialization_unknown','grace_active','grace_expired','expired','payment_rejected');
ALTER TABLE payment_intents DROP CONSTRAINT payment_intents_status_check;
ALTER TABLE payment_intents ADD CONSTRAINT payment_intents_status_check CHECK(status IN (
 'created','checkout_opened','awaiting_customer_payment','initialization_unknown','grace_active','paid','fulfillment_pending','fulfilled',
 'grace_expired','payment_rejected','expired','refunded','disputed'));

ALTER TABLE expense_ledger ADD COLUMN idempotency_key text,
 ADD COLUMN evidence_reference text NOT NULL DEFAULT '',
 ADD COLUMN void_reason text,
 ADD COLUMN voided_by uuid;
CREATE UNIQUE INDEX expense_idempotency ON expense_ledger(org_id,idempotency_key) WHERE idempotency_key IS NOT NULL;
ALTER TABLE wallet_ledger ADD COLUMN funding_method text NOT NULL DEFAULT 'unverified',
 ADD COLUMN evidence_reference text NOT NULL DEFAULT '';
ALTER TABLE customer_wallet_txns DROP CONSTRAINT customer_wallet_txns_idempotency_key_key;
CREATE UNIQUE INDEX customer_wallet_idempotency ON customer_wallet_txns(org_id,idempotency_key) WHERE idempotency_key IS NOT NULL;

CREATE TABLE finance_refunds (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
 payment_id uuid NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
 provider_refund_id text NOT NULL,
 kind text NOT NULL CHECK(kind IN ('refund','chargeback')),
 amount_kobo bigint NOT NULL CHECK(amount_kobo>0),
 occurred_at timestamptz NOT NULL,
 evidence jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(payment_id,provider_refund_id,kind)
);
CREATE INDEX finance_refunds_org ON finance_refunds(org_id,occurred_at);
CREATE TRIGGER finance_refund_immutable BEFORE UPDATE OR DELETE ON finance_refunds FOR EACH ROW EXECUTE FUNCTION finance_immutable();

CREATE TABLE finance_provider_events (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
 provider text NOT NULL,
 evidence_hash text NOT NULL,
 event_type text NOT NULL,
 reference text NOT NULL,
 payload jsonb NOT NULL,
 received_at timestamptz NOT NULL DEFAULT now(),
 processed_at timestamptz,
 last_error text,
 UNIQUE(org_id,provider,evidence_hash)
);
CREATE INDEX finance_events_pending ON finance_provider_events(received_at) WHERE processed_at IS NULL;

CREATE TABLE finance_settlements (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
 provider text NOT NULL CHECK(provider IN ('paystack','monnify','opay')),
 provider_account_id uuid NOT NULL,
 reference text NOT NULL,
 gross_kobo bigint NOT NULL CHECK(gross_kobo>0),
 fee_kobo bigint NOT NULL CHECK(fee_kobo>=0),
 net_kobo bigint NOT NULL CHECK(net_kobo>0),
 settlement_date date NOT NULL,
 evidence_reference text NOT NULL CHECK(length(trim(evidence_reference))>=3),
 actor_id uuid NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now(),
 CHECK(gross_kobo=fee_kobo+net_kobo),
 UNIQUE(org_id,provider,provider_account_id,reference),
 UNIQUE(org_id,id)
);
CREATE TABLE finance_settlement_payments (
 org_id uuid NOT NULL,
 settlement_id uuid NOT NULL,
 payment_id uuid PRIMARY KEY REFERENCES payments(id) ON DELETE RESTRICT,
 FOREIGN KEY(org_id,settlement_id) REFERENCES finance_settlements(org_id,id)
);
CREATE INDEX finance_settlement_items ON finance_settlement_payments(settlement_id);
CREATE TABLE finance_bank_matches (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 org_id uuid NOT NULL,
 settlement_id uuid NOT NULL UNIQUE,
 bank_reference text NOT NULL,
 evidence_reference text NOT NULL CHECK(length(trim(evidence_reference))>=3),
 amount_kobo bigint NOT NULL CHECK(amount_kobo>0),
 received_date date NOT NULL,
 actor_id uuid NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(org_id,settlement_id) REFERENCES finance_settlements(org_id,id),
 UNIQUE(org_id,bank_reference)
);
CREATE TRIGGER finance_settlement_immutable BEFORE UPDATE OR DELETE ON finance_settlements FOR EACH ROW EXECUTE FUNCTION finance_immutable();
CREATE TRIGGER finance_settlement_items_immutable BEFORE UPDATE OR DELETE ON finance_settlement_payments FOR EACH ROW EXECUTE FUNCTION finance_immutable();
CREATE TRIGGER finance_bank_immutable BEFORE UPDATE OR DELETE ON finance_bank_matches FOR EACH ROW EXECUTE FUNCTION finance_immutable();

DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='syntropy_app') THEN
  REVOKE ALL ON finance_accounts,finance_journals,finance_lines FROM syntropy_app;
  GRANT SELECT ON finance_accounts,finance_journals,finance_lines TO syntropy_app;
  GRANT EXECUTE ON FUNCTION finance_post(uuid,text,text,text,timestamptz,text,uuid,jsonb,jsonb) TO syntropy_app;
  GRANT SELECT,INSERT ON finance_period_closes,finance_refunds,finance_settlements,finance_settlement_payments,finance_bank_matches TO syntropy_app;
  REVOKE UPDATE,DELETE,TRUNCATE ON finance_period_closes,finance_refunds,finance_settlements,finance_settlement_payments,finance_bank_matches FROM syntropy_app;
  GRANT SELECT,INSERT,UPDATE ON finance_provider_events TO syntropy_app;
 END IF;
END $$;

-- Retain every verified paid observation, including mismatched/underpaid receipts.
CREATE TABLE finance_payment_observations (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
 provider text NOT NULL, reference text NOT NULL, evidence_hash text NOT NULL,
 payload jsonb NOT NULL, received_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(org_id,provider,reference,evidence_hash)
);
CREATE INDEX finance_observations_reference ON finance_payment_observations(org_id,reference);
CREATE TRIGGER finance_observation_immutable BEFORE UPDATE OR DELETE ON finance_payment_observations FOR EACH ROW EXECUTE FUNCTION finance_immutable();
CREATE FUNCTION finance_guard_event() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' OR (to_jsonb(OLD)-ARRAY['processed_at','last_error','last_attempt_at']) IS DISTINCT FROM
 (to_jsonb(NEW)-ARRAY['processed_at','last_error','last_attempt_at']) THEN
  RAISE EXCEPTION 'provider evidence is immutable' USING ERRCODE='23514';
 END IF; RETURN NEW;
END $$;
ALTER TABLE finance_provider_events ADD COLUMN last_attempt_at timestamptz;
CREATE TRIGGER finance_provider_evidence BEFORE UPDATE OR DELETE ON finance_provider_events FOR EACH ROW EXECUTE FUNCTION finance_guard_event();
ALTER TABLE webhook_events DROP CONSTRAINT webhook_events_provider_tx_unique;
CREATE UNIQUE INDEX webhook_evidence_identity ON webhook_events(org_id,provider,(md5(raw_event::text)));
ALTER TABLE webhook_events DROP CONSTRAINT IF EXISTS webhook_events_provider_transaction_id_key;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='syntropy_app') THEN
  REVOKE ALL ON finance_payment_observations FROM syntropy_app;
  GRANT SELECT,INSERT ON finance_payment_observations TO syntropy_app;
  REVOKE DELETE,TRUNCATE ON finance_provider_events FROM syntropy_app;
 END IF;
END $$;

-- A new public merchant identity/environment starts a new receipt namespace.
CREATE FUNCTION finance_merchant_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.public_config IS DISTINCT FROM OLD.public_config OR NEW.environment<>OLD.environment THEN NEW.account_id:=gen_random_uuid(); END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER finance_merchant_changed BEFORE UPDATE ON payment_provider_credentials FOR EACH ROW EXECUTE FUNCTION finance_merchant_revision();

CREATE TABLE finance_expense_payments (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
 expense_id uuid NOT NULL REFERENCES expense_ledger(id) ON DELETE RESTRICT,
 amount_kobo bigint NOT NULL CHECK(amount_kobo>0),
 funding_method text NOT NULL CHECK(funding_method IN ('cash','bank')),
 payment_date date NOT NULL,
 evidence_reference text NOT NULL CHECK(length(trim(evidence_reference))>=3),
 idempotency_key text NOT NULL,
 actor_id uuid NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(org_id,idempotency_key)
);
CREATE INDEX finance_expense_payment_source ON finance_expense_payments(expense_id);
CREATE TRIGGER finance_expense_payment_immutable BEFORE UPDATE OR DELETE ON finance_expense_payments FOR EACH ROW EXECUTE FUNCTION finance_immutable();
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='syntropy_app') THEN
  REVOKE ALL ON finance_expense_payments FROM syntropy_app;
  GRANT SELECT,INSERT ON finance_expense_payments TO syntropy_app;
 END IF;
END $$;

CREATE TRIGGER finance_webhook_immutable BEFORE UPDATE OR DELETE ON webhook_events FOR EACH ROW EXECUTE FUNCTION finance_immutable();
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='syntropy_app') THEN
  REVOKE UPDATE,DELETE,TRUNCATE ON webhook_events FROM syntropy_app;
 END IF;
END $$;
