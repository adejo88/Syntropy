ALTER TABLE payment_intents DROP CONSTRAINT IF EXISTS payment_intents_fulfillment_check;
ALTER TABLE payment_intents DROP COLUMN IF EXISTS voucher_revealed_at;
ALTER TABLE payment_intents DROP COLUMN IF EXISTS voucher_id;
ALTER TABLE payment_intents DROP COLUMN IF EXISTS fulfillment;

ALTER TABLE vouchers DROP COLUMN IF EXISTS code_key_version;
ALTER TABLE vouchers DROP COLUMN IF EXISTS code_kms_key_id;
ALTER TABLE vouchers DROP COLUMN IF EXISTS code_dek_wrapped;
ALTER TABLE vouchers DROP COLUMN IF EXISTS code_ciphertext;
