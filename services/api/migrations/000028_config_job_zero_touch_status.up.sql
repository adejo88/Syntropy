-- pending_zero_touch jobs are legitimate: the operator must still paste the
-- zero-touch command, so the row must survive restarts and be listed in the UI.
ALTER TABLE router_config_jobs DROP CONSTRAINT router_config_jobs_status_check;
ALTER TABLE router_config_jobs ADD CONSTRAINT router_config_jobs_status_check
    CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'pending_zero_touch'));
