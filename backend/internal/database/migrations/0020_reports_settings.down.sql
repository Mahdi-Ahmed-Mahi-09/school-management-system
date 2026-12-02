DROP INDEX IF EXISTS notices_published_at_idx;
DROP INDEX IF EXISTS student_enrollments_year_date_idx;
DROP INDEX IF EXISTS students_admission_date_idx;
DROP INDEX IF EXISTS activity_logs_action_created_idx;
DROP INDEX IF EXISTS activity_logs_entity_type_created_idx;

DROP TRIGGER IF EXISTS activity_logs_guard ON activity_logs;
DROP FUNCTION IF EXISTS activity_logs_no_update();

DROP TRIGGER IF EXISTS setting_changes_guard ON setting_changes;
DROP FUNCTION IF EXISTS setting_changes_append_only();
DROP TABLE IF EXISTS setting_changes;
DROP TABLE IF EXISTS system_settings;
DROP TABLE IF EXISTS school_profile;
