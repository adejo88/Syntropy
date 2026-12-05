DROP TABLE IF EXISTS support_refund_requests;
DROP TABLE IF EXISTS support_approvals;
DROP TABLE IF EXISTS support_policy;
DROP INDEX IF EXISTS idx_vouchers_replaced_by;
DROP INDEX IF EXISTS idx_vouchers_replaces;
ALTER TABLE vouchers
    DROP COLUMN IF EXISTS replaced_by_voucher_id,
    DROP COLUMN IF EXISTS replaces_voucher_id;
