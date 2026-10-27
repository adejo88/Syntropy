-- Posted financial history must never disappear through an application rollback.
DO $$ BEGIN
 RAISE EXCEPTION 'Accounting migrations require a reviewed forward migration; posted records cannot be dropped';
END $$;
