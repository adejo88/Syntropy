-- Org-issued voucher stock is sold for cash outside the platform, so the sale
-- leaves no system evidence until a customer redeems. Activating a single-use,
-- priced, unfunded voucher now posts that cash sale (voucher_cash ->
-- deferred_revenue) and creates the same recognition contract that agent and
-- gateway vouchers receive. Funded vouchers are unchanged -- their deferred
-- funding was already posted at issuance (agent wallet) or capture (gateway)
-- -- and multi-use specials plus zero-price codes stay non-financial access.
--
-- Posting synchronously inside activation matches issuance-side precedent
-- (the wallet_ledger trigger): an accounting period closed through today
-- fails the activation transaction rather than silently dropping money.
--
-- No backfill: redemptions that activated before this migration remain
-- non-financial by the policy under which they were issued.
INSERT INTO finance_accounts VALUES ('voucher_cash','Voucher card cash sales','asset') ON CONFLICT DO NOTHING;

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
  ELSIF COALESCE(v.max_redemptions,1)=1 AND COALESCE(v.price_kobo,0)>0 THEN
   -- Operator stock sold for cash outside the platform: redemption is the only
   -- sale evidence, so the funding journal posts here, at activation. The
   -- journal key makes re-activation idempotent. The payment lookup above
   -- nulled env when it matched no rows, so restore it like the funded path.
   amount:=v.price_kobo; env:='live';
   PERFORM finance_post(NEW.org_id,'voucher-cash:'||NEW.id,'voucher.cash_sale','live',GREATEST(NEW.starts_at,now()),
    'Voucher card cash sale at redemption',NULL,
    jsonb_build_object('entitlement_id',NEW.id,'voucher_id',vid),
    finance_pair('voucher_cash','deferred_revenue',amount,vid));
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
