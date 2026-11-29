DROP TABLE IF EXISTS class_routine_entries;
DROP FUNCTION IF EXISTS class_routine_entries_check();
DROP TABLE IF EXISTS class_routines;
DROP FUNCTION IF EXISTS class_routines_check();
DROP FUNCTION IF EXISTS class_routines_archive_entries();
-- btree_gist is left installed: Feature 11 uses it too.
