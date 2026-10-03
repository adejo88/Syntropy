ALTER TABLE outbox DROP CONSTRAINT IF EXISTS outbox_event_type_check;
ALTER TABLE outbox ADD CONSTRAINT outbox_event_type_check CHECK (event_type IN (
    'provision',
    'upgrade',
    'revoke',
    'coa_disconnect',
    'send_sms',
    'send_whatsapp',
    'send_telegram',
    'verify_and_fulfill'
));

DROP TABLE IF EXISTS router_presence;
DROP TABLE IF EXISTS member_push_devices;
