-- The flag is only bookkeeping: it says which construction produced code_hash.
-- Dropping it leaves the digests intact and returns readers to the pre-keyed
-- behaviour, which is why the column, not the data, is what reverses here.
DROP INDEX IF EXISTS idx_vouchers_code_hash_needs_keyed;
ALTER TABLE vouchers DROP COLUMN IF EXISTS code_hash_keyed;
