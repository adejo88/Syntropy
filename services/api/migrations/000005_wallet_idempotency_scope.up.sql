-- Scope wallet ledger idempotency per agent (not org-wide)
ALTER TABLE wallet_ledger DROP CONSTRAINT IF EXISTS wallet_ledger_org_id_idempotency_key_key;
ALTER TABLE wallet_ledger ADD CONSTRAINT wallet_ledger_org_agent_idempotency_key
  UNIQUE (org_id, agent_id, idempotency_key);
