-- Stage 2 wizard: persist the last successfully applied desired-state
-- so day-2 edits can diff against reality. stage2_spec already exists
-- from 000083.

ALTER TABLE routers
    ADD COLUMN IF NOT EXISTS stage2_spec_applied jsonb;

COMMENT ON COLUMN routers.stage2_spec_applied IS
    'Last successfully applied stage2_spec (desired-state snapshot for day-2 diffs).';
