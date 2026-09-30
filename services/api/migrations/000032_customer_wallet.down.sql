DROP TABLE IF EXISTS customer_wallet_txns;
ALTER TABLE customers
    DROP COLUMN IF EXISTS balance_kobo,
    DROP COLUMN IF EXISTS auto_renew;
