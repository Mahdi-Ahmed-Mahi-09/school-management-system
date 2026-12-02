DROP TRIGGER IF EXISTS students_account_role_guard ON students;
DROP FUNCTION IF EXISTS students_account_role_guard();
DROP INDEX IF EXISTS students_user_id_key;
ALTER TABLE students DROP CONSTRAINT IF EXISTS students_account_link_verified;
ALTER TABLE students
    DROP COLUMN IF EXISTS account_verification_note,
    DROP COLUMN IF EXISTS account_linked_by,
    DROP COLUMN IF EXISTS account_linked_at,
    DROP COLUMN IF EXISTS user_id;
