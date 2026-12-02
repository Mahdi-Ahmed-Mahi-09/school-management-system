DROP INDEX IF EXISTS student_enrollments_section_status_idx;
DROP INDEX IF EXISTS teacher_assignments_teacher_status_idx;
DROP TRIGGER IF EXISTS teachers_account_role_guard ON teachers;
DROP FUNCTION IF EXISTS teachers_account_role_guard();
