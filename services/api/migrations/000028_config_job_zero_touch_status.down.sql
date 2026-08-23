ALTER TABLE router_config_jobs DROP CONSTRAINT router_config_jobs_status_check;
ALTER TABLE router_config_jobs ADD CONSTRAINT router_config_jobs_status_check
    CHECK (status IN ('queued', 'running', 'succeeded', 'failed'));
DELETE FROM router_config_jobs WHERE status = 'pending_zero_touch';
