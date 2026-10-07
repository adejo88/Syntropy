-- Enrollment records the router as actor_type 'device' in the same
-- transaction that consumes the token (fleet.EnrollEdge). The phase-0 check
-- only allowed user, agent, and system, so the insert aborted the enroll and
-- the router reported a generic ENROLL_REJECTED.
ALTER TABLE audit_logs DROP CONSTRAINT IF EXISTS audit_logs_actor_type_check;
ALTER TABLE audit_logs
    ADD CONSTRAINT audit_logs_actor_type_check
    CHECK (actor_type IN ('user', 'agent', 'system', 'device'));
