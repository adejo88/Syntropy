-- RouterOS API credentials for hub-agent metrics pull (never returned to browser)
ALTER TABLE routers ADD COLUMN IF NOT EXISTS ros_api_user TEXT;
ALTER TABLE routers ADD COLUMN IF NOT EXISTS ros_api_password TEXT;
