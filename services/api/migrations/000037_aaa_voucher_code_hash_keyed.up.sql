-- AAA-04 (D4): vouchers.code_hash was a bare sha256 of the normalised code. The
-- codes are 50-bit look-up secrets, so a database leak was a self-contained
-- offline guessing contest. NIST SP 800-63B §5.1.2.2 requires look-up secrets
-- under 112 bits of entropy to be salted and hashed, with the salt stored
-- alongside the digest -- internal/voucherhash now hashes under a per-org pepper
-- derived from the KMS master instead, because redeem looks a code up by
-- equality and cannot scan a per-row salt.
--
-- The column itself keeps holding a 32-byte digest, so no index, constraint or
-- reader has to change shape; this flag only records *which* construction
-- produced it, which is what the lazy reader and the worker backfill need to
-- tell a migrated row from a pre-keyed one.
ALTER TABLE vouchers ADD COLUMN IF NOT EXISTS code_hash_keyed BOOLEAN NOT NULL DEFAULT false;

-- Drives the backfill scan. Rows already migrated drop out of the index, so it
-- stays small and the sweep terminates instead of re-reading the whole table.
CREATE INDEX IF NOT EXISTS idx_vouchers_code_hash_needs_keyed
    ON vouchers (id) WHERE NOT code_hash_keyed;
