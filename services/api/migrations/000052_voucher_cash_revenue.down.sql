-- Reverse to the 000049 policy: unfunded vouchers activate without a finance
-- contract. The chart of accounts is append-only once evidence references a
-- code, so voucher_cash is removed only when no journal line ever used it.
CREATE OR REPLACE FUNCTION finance_activate_contract() RETURNS trigger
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
DROP TRIGGER finance_accounts_immutable ON finance_accounts;
DELETE FROM finance_accounts WHERE code='voucher_cash'
 AND NOT EXISTS (SELECT 1 FROM finance_lines WHERE account_code='voucher_cash');
CREATE TRIGGER finance_accounts_immutable BEFORE UPDATE OR DELETE ON finance_accounts
 FOR EACH ROW EXECUTE FUNCTION finance_immutable();
