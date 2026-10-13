-- Ownership is a security property. Deploy forward fixes; rolling back to a
-- binary that treats owned grants as anonymous would expose credentials.
DO $$ BEGIN RAISE EXCEPTION 'customer account migration requires a forward migration; ownership must be preserved'; END $$;
