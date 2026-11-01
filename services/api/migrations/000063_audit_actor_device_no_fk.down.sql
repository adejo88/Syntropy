ALTER TABLE audit_logs
    ADD CONSTRAINT audit_logs_actor_device_id_fkey
    FOREIGN KEY (actor_device_id) REFERENCES routers(id) ON DELETE SET NULL NOT VALID;
