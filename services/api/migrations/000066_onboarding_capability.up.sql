-- Migration 000066: Allow unauthenticated onboarding job lookup via capability token.
-- The complete_token_hash is a cryptographically random capability secret.
-- This SECURITY DEFINER function verifies the token hash and returns the org_id,
-- allowing the API to resolve the tenant context for RLS during onboarding.

CREATE OR REPLACE FUNCTION syntropy_resolve_job_org(p_job_id uuid, p_token_hash bytea)
RETURNS uuid
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, public
AS $$
  SELECT org_id FROM org_provision_jobs
  WHERE id = p_job_id AND complete_token_hash = p_token_hash;
$$;

REVOKE ALL ON FUNCTION syntropy_resolve_job_org(uuid, bytea) FROM PUBLIC;

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'syntropy_app') THEN
    GRANT EXECUTE ON FUNCTION syntropy_resolve_job_org(uuid, bytea) TO syntropy_app;
  END IF;
END $$;
