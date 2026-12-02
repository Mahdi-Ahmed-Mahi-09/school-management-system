-- Feature 17: Student Portal
-- A student record (Feature 03) can be linked to ONE login account with the
-- student role (Feature 01), so the student portal can resolve "my record"
-- from the signed-in account. Links are made only by administrators after
-- they verify the account belongs to the student; nothing is linked by
-- matching names, emails or phone numbers. Link and unlink history is kept
-- in the activity log.

ALTER TABLE students
    ADD COLUMN IF NOT EXISTS user_id                   UUID REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS account_linked_at         TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS account_linked_by         UUID REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS account_verification_note VARCHAR(300);

-- A linked account always records when and how the link was verified.
ALTER TABLE students ADD CONSTRAINT students_account_link_verified CHECK (
    user_id IS NULL OR (account_linked_at IS NOT NULL AND account_verification_note IS NOT NULL AND btrim(account_verification_note) <> '')
);

-- One account per student record and one student record per account.
CREATE UNIQUE INDEX IF NOT EXISTS students_user_id_key ON students (user_id) WHERE user_id IS NOT NULL;

-- Only active accounts with the student role can be linked (checked here
-- as well, so no code path can link an administrator, teacher or guardian).
CREATE OR REPLACE FUNCTION students_account_role_guard() RETURNS trigger AS $$
BEGIN
    IF NEW.user_id IS NOT NULL AND (TG_OP = 'INSERT' OR NEW.user_id IS DISTINCT FROM OLD.user_id)
       AND NOT EXISTS (SELECT 1 FROM users WHERE id = NEW.user_id AND role = 'student' AND status = 'active') THEN
        RAISE EXCEPTION 'only active student accounts can be linked to a student record'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'students_account_student_role';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER students_account_role_guard BEFORE INSERT OR UPDATE OF user_id ON students
    FOR EACH ROW EXECUTE FUNCTION students_account_role_guard();
