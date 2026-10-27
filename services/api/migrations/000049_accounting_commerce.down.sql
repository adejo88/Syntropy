DO $$ BEGIN RAISE EXCEPTION 'Use a reviewed forward migration to preserve financial history'; END $$;
