ALTER TABLE entitlements DROP CONSTRAINT entitlements_source_check;
ALTER TABLE entitlements ADD CONSTRAINT entitlements_source_check CHECK(source IN ('payment','voucher','grace','admin','recharge','auto_renew'));
CREATE TABLE finance_contracts (
 entitlement_id uuid PRIMARY KEY REFERENCES entitlements(id) ON DELETE RESTRICT,
 org_id uuid NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
 environment text NOT NULL CHECK(environment IN ('live','test','legacy')),
 payment_id uuid REFERENCES payments(id) ON DELETE RESTRICT,
 voucher_id uuid REFERENCES vouchers(id) ON DELETE RESTRICT,
 amount_kobo bigint NOT NULL CHECK(amount_kobo>=0),
 recognized_kobo bigint NOT NULL DEFAULT 0,
 base_kobo bigint NOT NULL DEFAULT 0,
 service_from timestamptz NOT NULL,
 service_to timestamptz NOT NULL,
 stopped_at timestamptz,
 last_recognized_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK(service_to>service_from),
 CHECK(base_kobo>=0 AND recognized_kobo>=base_kobo AND recognized_kobo<=amount_kobo)
);
CREATE INDEX finance_contract_due ON finance_contracts(service_to,entitlement_id) WHERE recognized_kobo<amount_kobo AND stopped_at IS NULL;
CREATE INDEX finance_contract_org ON finance_contracts(org_id,service_from);
CREATE INDEX finance_contract_payment ON finance_contracts(payment_id) WHERE payment_id IS NOT NULL;
CREATE INDEX finance_contract_voucher ON finance_contracts(voucher_id) WHERE voucher_id IS NOT NULL;

CREATE FUNCTION finance_record_source(p_table text,r jsonb) RETURNS void
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
DECLARE org uuid:=(r->>'org_id')::uuid; id uuid:=(r->>'id')::uuid;
 amount bigint; allocated bigint; debit text; credit text; subject uuid; env text:='live';
 at_time timestamptz; lines jsonb; meta jsonb; kind text; actor uuid;
BEGIN
 meta := jsonb_build_object('source_table',p_table,'source_id',id);
 at_time := (r->>'created_at')::timestamptz;
 IF p_table='payments' THEN
  amount:=(r->>'amount_kobo')::bigint; env:=r->>'environment';
  SELECT CASE WHEN amount<amount_kobo THEN 0 ELSE amount_kobo END INTO allocated FROM payment_intents pi WHERE pi.id=(r->>'intent_id')::uuid AND pi.org_id=org;
  IF allocated IS NULL THEN RAISE EXCEPTION 'payment tenant mismatch'; END IF;
  at_time:=COALESCE((r->>'paid_at')::timestamptz,at_time);
  lines:='[]'::jsonb;
  IF allocated>0 THEN lines:=finance_pair('provider_clearing','deferred_revenue',allocated,id); END IF;
  IF amount>allocated THEN
   lines:=lines||finance_pair('provider_clearing','unallocated_receipts',amount-allocated,id);
  END IF;
  meta:=meta||jsonb_build_object('payment_intent_id',r->>'intent_id','provider',r->>'provider','reference',r->>'paystack_reference','provider_account_id',r->>'provider_account_id');
  kind:='payment.received';
 ELSIF p_table='wallet_ledger' THEN
  amount:=(r->>'amount_kobo')::bigint; subject:=(r->>'agent_id')::uuid;
  kind:='agent.'||(r->>'entry_type'); actor:=(r->>'created_by_user_id')::uuid;
  IF amount>0 THEN
   debit:=CASE WHEN r->>'entry_type'='topup' THEN
    CASE WHEN r->>'funding_method' IN ('cash','bank') AND length(trim(r->>'evidence_reference'))>=3 THEN r->>'funding_method' ELSE 'unverified_funding' END
    ELSE 'opening_equity' END;
   credit:='agent_credit';
  ELSE
   debit:='agent_credit';credit:=CASE WHEN r->>'entry_type'='voucher_issue' THEN 'deferred_revenue' ELSE 'opening_equity' END;
  END IF;
  lines:=finance_pair(debit,credit,abs(amount),subject);
  meta:=meta||jsonb_build_object('agent_id',subject,'evidence_reference',r->>'evidence_reference','funding_method',r->>'funding_method');
 ELSIF p_table='customer_wallet_txns' THEN
  amount:=(r->>'delta_kobo')::bigint;subject:=(r->>'customer_id')::uuid;kind:='customer.'||(r->>'kind');
  IF amount>0 THEN debit:='unverified_funding';credit:='customer_credit';
  ELSE debit:='customer_credit';credit:=CASE WHEN r->>'kind'='renewal' THEN 'deferred_revenue' ELSE 'opening_equity' END; END IF;
  lines:=finance_pair(debit,credit,abs(amount),subject);
  meta:=meta||jsonb_build_object('customer_id',subject,'entitlement_id',r->>'entitlement_id');
 ELSIF p_table='expense_ledger' THEN
  amount:=(r->>'amount_kobo')::bigint;actor:=(r->>'created_by_user_id')::uuid;kind:='expense.recorded';
  at_time:=(r->>'expense_date')::date::timestamp AT TIME ZONE 'Africa/Lagos';
  lines:=finance_pair('operating_expense','expense_payable',amount,id);
  meta:=meta||jsonb_build_object('category',r->>'category','evidence_reference',r->>'evidence_reference');
 ELSE RAISE EXCEPTION 'unsupported financial source'; END IF;
 IF amount=0 THEN RETURN; END IF;
 PERFORM finance_post(org,p_table||':'||id,kind,env,at_time,kind,actor,meta,lines);
 IF p_table='expense_ledger' AND r->>'voided_at' IS NOT NULL THEN
  PERFORM finance_post(org,'expense-void:'||id,'expense.voided',env,(r->>'voided_at')::timestamptz,
   COALESCE(NULLIF(r->>'void_reason',''),'Legacy expense void'),(r->>'voided_by')::uuid,meta,
   finance_pair('expense_payable','operating_expense',amount,id));
 END IF;
END $$;
REVOKE ALL ON FUNCTION finance_record_source(text,jsonb) FROM PUBLIC;
CREATE FUNCTION finance_source_insert() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
BEGIN PERFORM finance_record_source(TG_TABLE_NAME,to_jsonb(NEW)); RETURN NEW; END $$;
CREATE TRIGGER finance_payment AFTER INSERT ON payments FOR EACH ROW EXECUTE FUNCTION finance_source_insert();
CREATE TRIGGER finance_agent_wallet AFTER INSERT ON wallet_ledger FOR EACH ROW EXECUTE FUNCTION finance_source_insert();
CREATE TRIGGER finance_customer_wallet AFTER INSERT ON customer_wallet_txns FOR EACH ROW EXECUTE FUNCTION finance_source_insert();
CREATE TRIGGER finance_expense AFTER INSERT ON expense_ledger FOR EACH ROW EXECUTE FUNCTION finance_source_insert();
CREATE TRIGGER finance_payment_immutable BEFORE UPDATE OR DELETE ON payments FOR EACH ROW EXECUTE FUNCTION finance_immutable();
CREATE TRIGGER finance_customer_wallet_immutable BEFORE UPDATE OR DELETE ON customer_wallet_txns FOR EACH ROW EXECUTE FUNCTION finance_immutable();

CREATE TRIGGER finance_wallet_immutable BEFORE UPDATE OR DELETE ON wallet_ledger FOR EACH ROW EXECUTE FUNCTION finance_immutable();
CREATE FUNCTION finance_expense_update() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
BEGIN
 IF TG_OP='DELETE' OR
 (to_jsonb(OLD)-ARRAY['voided_at','voided_by','void_reason','updated_at']) IS DISTINCT FROM
 (to_jsonb(NEW)-ARRAY['voided_at','voided_by','void_reason','updated_at']) OR OLD.voided_at IS NOT NULL OR NEW.voided_at IS NULL THEN
  RAISE EXCEPTION 'expenses can only be reversed once' USING ERRCODE='23514';
 END IF;
 IF length(trim(COALESCE(NEW.void_reason,'')))<5 OR NEW.voided_by IS NULL THEN
  RAISE EXCEPTION 'expense reversal requires an actor and reason' USING ERRCODE='23514';
 END IF;
 PERFORM finance_post(NEW.org_id,'expense-void:'||NEW.id,'expense.voided','live',NEW.voided_at,NEW.void_reason,NEW.voided_by,
  jsonb_build_object('source_table','expense_ledger','source_id',NEW.id),
  finance_pair('expense_payable','operating_expense',NEW.amount_kobo,NEW.id));
 RETURN NEW;
END $$;
CREATE TRIGGER finance_expense_reverse BEFORE UPDATE OR DELETE ON expense_ledger FOR EACH ROW EXECUTE FUNCTION finance_expense_update();

-- Historic source evidence is retained. Manual funding goes to an explicitly
-- unverified asset; there is no invented bank receipt or opening earned revenue.
DO $$ DECLARE r record; BEGIN
 FOR r IN SELECT to_jsonb(p) data FROM payments p ORDER BY created_at,id LOOP PERFORM finance_record_source('payments',r.data); END LOOP;
 FOR r IN SELECT to_jsonb(w) data FROM wallet_ledger w ORDER BY created_at,id LOOP PERFORM finance_record_source('wallet_ledger',r.data); END LOOP;
 FOR r IN SELECT to_jsonb(c) data FROM customer_wallet_txns c ORDER BY created_at,id LOOP PERFORM finance_record_source('customer_wallet_txns',r.data); END LOOP;
 FOR r IN SELECT to_jsonb(e) data FROM expense_ledger e ORDER BY created_at,id LOOP PERFORM finance_record_source('expense_ledger',r.data); END LOOP;
END $$;

-- Existing grants remain an opening-position review item. Only activation after
-- this migration creates a recognition schedule; old delivery evidence is not
-- retroactively declared complete.
CREATE FUNCTION finance_activate_contract() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
DECLARE amount bigint; pid uuid; vid uuid; env text:='live'; starts timestamptz; v record;
BEGIN
 IF NEW.status<>'active' OR (TG_OP='UPDATE' AND OLD.status='active') OR
 EXISTS(SELECT 1 FROM finance_contracts WHERE entitlement_id=NEW.id) THEN RETURN NEW; END IF;
 IF NEW.source='payment' THEN
  SELECT p.id,LEAST(p.amount_kobo,pi.amount_kobo),p.environment INTO pid,amount,env
  FROM payments p JOIN payment_intents pi ON pi.id=p.intent_id
  WHERE pi.id=NEW.payment_intent_id AND p.org_id=NEW.org_id;
 ELSIF NEW.source='voucher' THEN
  vid:=NEW.source_id;
  SELECT * INTO v FROM vouchers WHERE id=vid AND org_id=NEW.org_id;
  SELECT p.id,p.environment INTO pid,env FROM payments p JOIN payment_intents pi ON pi.id=p.intent_id WHERE pi.voucher_id=vid AND p.org_id=NEW.org_id;
  IF pid IS NOT NULL OR v.reseller_id IS NOT NULL THEN
   -- Agent and gateway vouchers consume already recorded deferred funding.
   -- Multi-use special vouchers without funding stay non-financial access.
   amount:=v.price_kobo; env:=COALESCE(env,'live');
   IF COALESCE(v.max_redemptions,1)>1 THEN amount:=NULL; END IF;
  END IF;
 ELSIF NEW.source='auto_renew' THEN
  SELECT -delta_kobo INTO amount FROM customer_wallet_txns
  WHERE org_id=NEW.org_id AND customer_id=NEW.customer_id AND kind='renewal' AND idempotency_key='renewal:'||NEW.source_id;
 END IF;
 IF pid IS NOT NULL THEN
  SELECT GREATEST(0,amount-GREATEST(0,COALESCE(sum(r.amount_kobo),0)-(SELECT GREATEST(0,p.amount_kobo-amount) FROM payments p WHERE p.id=pid))) INTO amount FROM finance_refunds r WHERE r.payment_id=pid;
 END IF;
 starts:=GREATEST(NEW.starts_at,now());
 IF COALESCE(amount,0)>0 AND NEW.expires_at>starts THEN
  INSERT INTO finance_contracts(entitlement_id,org_id,environment,payment_id,voucher_id,amount_kobo,service_from,service_to)
  VALUES(NEW.id,NEW.org_id,env,pid,vid,amount,starts,NEW.expires_at) ON CONFLICT DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER finance_contract_activate AFTER INSERT OR UPDATE OF status ON entitlements FOR EACH ROW EXECUTE FUNCTION finance_activate_contract();

-- Cumulative exact arithmetic prevents drift. Catch-up emits a separate journal
-- for each Lagos day; report dates do not depend on when a worker recovered.
CREATE FUNCTION finance_recognize_contract(p_id uuid,p_until timestamptz) RETURNS integer
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
DECLARE r finance_contracts%ROWTYPE; boundary timestamptz; cursor_at timestamptz;
 target bigint; delta bigint; count_posted integer:=0;
BEGIN
 SELECT * INTO r FROM finance_contracts WHERE entitlement_id=p_id FOR UPDATE;
 IF NOT FOUND THEN RETURN 0; END IF;
 p_until:=LEAST(p_until,r.service_to,COALESCE(r.stopped_at,p_until));
 cursor_at:=COALESCE(r.last_recognized_at,r.service_from);
 WHILE cursor_at<p_until LOOP
  boundary:=LEAST(p_until,(((cursor_at AT TIME ZONE 'Africa/Lagos')::date+1)::timestamp AT TIME ZONE 'Africa/Lagos'));
  target:=r.base_kobo+FLOOR((r.amount_kobo-r.base_kobo)::numeric *
    EXTRACT(EPOCH FROM (boundary-r.service_from))/EXTRACT(EPOCH FROM (r.service_to-r.service_from)))::bigint;
  target:=LEAST(r.amount_kobo,GREATEST(r.recognized_kobo,target));delta:=target-r.recognized_kobo;
  IF delta>0 THEN
   PERFORM finance_post(r.org_id,'recognize:'||p_id||':'||target,'service.earned',r.environment,
    boundary-interval '1 microsecond','Internet service delivered over validity',NULL,
    jsonb_build_object('entitlement_id',p_id,'payment_id',r.payment_id,'voucher_id',r.voucher_id,'service_from',cursor_at,'service_to',boundary),
    finance_pair('deferred_revenue','service_revenue',delta,p_id));
   r.recognized_kobo:=target;count_posted:=count_posted+1;
  END IF;
  cursor_at:=boundary;
 END LOOP;
 UPDATE finance_contracts SET recognized_kobo=r.recognized_kobo,last_recognized_at=GREATEST(COALESCE(last_recognized_at,service_from),p_until) WHERE entitlement_id=p_id;
 RETURN count_posted;
END $$;
REVOKE ALL ON FUNCTION finance_recognize_contract(uuid,timestamptz) FROM PUBLIC;
CREATE FUNCTION finance_recognize(p_until timestamptz,p_limit integer DEFAULT 200) RETURNS integer
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
DECLARE r record; n integer:=0; BEGIN
 p_until:=LEAST(p_until,now());
 FOR r IN SELECT entitlement_id FROM finance_contracts
  WHERE recognized_kobo<amount_kobo AND COALESCE(last_recognized_at,service_from)<LEAST(p_until,service_to,COALESCE(stopped_at,p_until))
  ORDER BY COALESCE(last_recognized_at,service_from),entitlement_id LIMIT LEAST(GREATEST(p_limit,1),1000) FOR UPDATE SKIP LOCKED
 LOOP n:=n+finance_recognize_contract(r.entitlement_id,p_until); END LOOP;
 RETURN n;
END $$;
REVOKE ALL ON FUNCTION finance_recognize(timestamptz,integer) FROM PUBLIC;

CREATE FUNCTION finance_adjust_contract() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
DECLARE r finance_contracts%ROWTYPE; BEGIN
 IF OLD.status=NEW.status AND OLD.expires_at=NEW.expires_at THEN RETURN NEW; END IF;
 SELECT * INTO r FROM finance_contracts WHERE entitlement_id=NEW.id FOR UPDATE;
 IF NOT FOUND THEN RETURN NEW; END IF;
 PERFORM finance_recognize_contract(NEW.id,now());
 IF NEW.status='revoked' THEN
  UPDATE finance_contracts SET stopped_at=COALESCE(stopped_at,now()) WHERE entitlement_id=NEW.id;
 ELSIF NEW.expires_at<>OLD.expires_at AND NEW.expires_at>now() THEN
  -- Earned amounts stay earned; remaining consideration is spread prospectively
  -- over the revised remaining validity, including outage compensation.
  UPDATE finance_contracts SET base_kobo=recognized_kobo,service_from=now(),service_to=NEW.expires_at,last_recognized_at=now() WHERE entitlement_id=NEW.id;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER finance_contract_adjust AFTER UPDATE OF status,expires_at ON entitlements FOR EACH ROW EXECUTE FUNCTION finance_adjust_contract();

CREATE FUNCTION finance_refund_post() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,public AS $$
DECLARE p payments%ROWTYPE; cap bigint; recognized bigint; deferred bigint; allocated bigint; excess bigint; lines jsonb; c record; remaining bigint; take bigint;
BEGIN
 SELECT * INTO p FROM payments WHERE id=NEW.payment_id AND org_id=NEW.org_id FOR UPDATE;
 IF NOT FOUND THEN RAISE EXCEPTION 'refund tenant mismatch'; END IF;
 SELECT COALESCE(sum(amount_kobo),0) INTO cap FROM finance_refunds WHERE payment_id=p.id;
 IF cap>p.amount_kobo THEN RAISE EXCEPTION 'refund exceeds captured amount' USING ERRCODE='23514'; END IF;
 FOR c IN SELECT entitlement_id FROM finance_contracts WHERE payment_id=p.id ORDER BY entitlement_id FOR UPDATE LOOP
  PERFORM finance_recognize_contract(c.entitlement_id,NEW.occurred_at);
 END LOOP;
 SELECT CASE WHEN p.amount_kobo<amount_kobo THEN 0 ELSE amount_kobo END INTO allocated FROM payment_intents WHERE id=p.intent_id;
 SELECT COALESCE(sum(recognized_kobo),0) INTO recognized FROM finance_contracts WHERE payment_id=p.id;
 -- Use ledger balances for this receipt: refunds already processed have reduced
 -- unallocated/deferred amounts. Recognition is connected through contracts.
 SELECT GREATEST(0,p.amount_kobo-allocated-COALESCE(sum(l.debit_kobo-l.credit_kobo) FILTER(WHERE l.account_code='unallocated_receipts' AND j.event_type IN ('refund.processed','chargeback.processed')),0))
 INTO excess FROM finance_lines l JOIN finance_journals j ON j.id=l.journal_id WHERE j.org_id=NEW.org_id AND j.metadata->>'payment_id'=p.id::text;
 excess:=LEAST(excess,NEW.amount_kobo);
 SELECT GREATEST(0,allocated-recognized-COALESCE(sum(l.debit_kobo-l.credit_kobo) FILTER(WHERE l.account_code='deferred_revenue'),0))
 INTO deferred FROM finance_lines l JOIN finance_journals j ON j.id=l.journal_id
 WHERE j.org_id=NEW.org_id AND j.metadata->>'payment_id'=p.id::text AND j.event_type IN ('refund.processed','chargeback.processed');
 deferred:=LEAST(deferred,NEW.amount_kobo-excess);
 lines:=jsonb_build_array(jsonb_build_object('account','provider_clearing','credit_kobo',NEW.amount_kobo,'subject_id',p.id));
 IF excess>0 THEN lines:=lines||jsonb_build_array(jsonb_build_object('account','unallocated_receipts','debit_kobo',excess,'subject_id',p.id)); END IF;
 IF deferred>0 THEN lines:=lines||jsonb_build_array(jsonb_build_object('account','deferred_revenue','debit_kobo',deferred,'subject_id',p.id)); END IF;
 IF NEW.amount_kobo>excess+deferred THEN lines:=lines||jsonb_build_array(jsonb_build_object('account','sales_returns','debit_kobo',NEW.amount_kobo-excess-deferred,'subject_id',p.id)); END IF;
 PERFORM finance_post(NEW.org_id,'refund:'||NEW.id,NEW.kind||'.processed',p.environment,NEW.occurred_at,
  'Provider confirmed '||NEW.kind,NULL,jsonb_build_object('payment_id',p.id,'refund_id',NEW.id,'provider_refund_id',NEW.provider_refund_id),lines);
 remaining:=deferred;
 FOR c IN SELECT * FROM finance_contracts WHERE payment_id=p.id ORDER BY entitlement_id FOR UPDATE LOOP
  take:=LEAST(remaining,c.amount_kobo-c.recognized_kobo);
  IF take>0 THEN
   UPDATE finance_contracts SET amount_kobo=amount_kobo-take,base_kobo=recognized_kobo,
    service_from=CASE WHEN service_to>NEW.occurred_at THEN NEW.occurred_at ELSE service_from END,
    last_recognized_at=GREATEST(COALESCE(last_recognized_at,service_from),NEW.occurred_at)
   WHERE entitlement_id=c.entitlement_id;
  END IF;
  remaining:=remaining-take;
 END LOOP;
 IF cap=p.amount_kobo THEN
  UPDATE payment_intents SET status='refunded',updated_at=now() WHERE id=p.intent_id;
  UPDATE vouchers SET status='void' WHERE id=(SELECT voucher_id FROM payment_intents WHERE id=p.intent_id) AND status='unused';
  FOR c IN SELECT id FROM entitlements WHERE org_id=p.org_id AND
   (payment_intent_id=p.intent_id OR (source='voucher' AND source_id=(SELECT voucher_id FROM payment_intents WHERE id=p.intent_id)))
   AND status IN ('active','pending_fulfillment','grace') ORDER BY id FOR UPDATE LOOP
   UPDATE entitlements SET status='revoked',updated_at=now() WHERE id=c.id;
   INSERT INTO outbox(org_id,aggregate_type,aggregate_id,event_type,payload)
   VALUES(p.org_id,'entitlement',c.id,'coa_disconnect',jsonb_build_object('entitlement_id',c.id,'reason','full_refund'));
  END LOOP;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER finance_refund_entry AFTER INSERT ON finance_refunds FOR EACH ROW EXECUTE FUNCTION finance_refund_post();

DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='syntropy_app') THEN
  REVOKE ALL ON finance_contracts FROM syntropy_app;
  GRANT SELECT ON finance_contracts TO syntropy_app;
  GRANT EXECUTE ON FUNCTION finance_recognize(timestamptz,integer) TO syntropy_app;
  REVOKE UPDATE,DELETE,TRUNCATE ON payments,customer_wallet_txns FROM syntropy_app;
  REVOKE UPDATE,DELETE,TRUNCATE ON wallet_ledger FROM syntropy_app;
  REVOKE DELETE,TRUNCATE ON expense_ledger FROM syntropy_app;
 END IF;
END $$;
