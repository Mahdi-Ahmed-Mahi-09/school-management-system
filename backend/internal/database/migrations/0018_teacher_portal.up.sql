-- Feature 18: Teacher Portal
-- Teachers were already linked to their login accounts (Feature 04:
-- teachers.user_id, one account per record, set by administrators). The
-- portal resolves "my teacher record" from that link, so the database now
-- also guarantees only accounts with the teacher role are linked (as the
-- student portal does for students). Existing links are not touched.

CREATE OR REPLACE FUNCTION teachers_account_role_guard() RETURNS trigger AS $$
BEGIN
    IF NEW.user_id IS NOT NULL AND (TG_OP = 'INSERT' OR NEW.user_id IS DISTINCT FROM OLD.user_id)
       AND NOT EXISTS (SELECT 1 FROM users WHERE id = NEW.user_id AND role = 'teacher') THEN
        RAISE EXCEPTION 'only teacher accounts can be linked to a teacher record'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'teachers_account_teacher_role';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER teachers_account_role_guard BEFORE INSERT OR UPDATE OF user_id ON teachers
    FOR EACH ROW EXECUTE FUNCTION teachers_account_role_guard();

-- The portal reads a teacher's active assignments and the students of
-- their sections on every request.
CREATE INDEX IF NOT EXISTS teacher_assignments_teacher_status_idx ON teacher_assignments (teacher_id, status);
CREATE INDEX IF NOT EXISTS student_enrollments_section_status_idx ON student_enrollments (section_id, status, roll_number);
