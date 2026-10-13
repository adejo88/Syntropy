DO $$ BEGIN RAISE EXCEPTION 'do not restore the audit append race; deploy a forward fix'; END $$;
