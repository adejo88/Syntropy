-- Deliberately a no-op. The values removed in .up.sql are credentials we should
-- never have stored; restoring them is not a thing we want to be able to do, and
-- there is nothing left to restore from.
SELECT 1;
