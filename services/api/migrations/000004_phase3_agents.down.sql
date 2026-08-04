DROP TABLE IF EXISTS expense_ledger;
DROP TABLE IF EXISTS vouchers;
DROP TABLE IF EXISTS voucher_batches;
DROP TABLE IF EXISTS wallet_ledger;
ALTER TABLE audit_logs DROP CONSTRAINT IF EXISTS audit_logs_actor_agent_fk;
DROP TABLE IF EXISTS agents;
