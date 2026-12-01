-- Feature 16: Guardian Portal
-- Links guardian user accounts (Feature 01, role 'guardian') to existing
-- student records (Feature 03). Only administrators create, change and
-- deactivate links, after verifying the relationship; a guardian sees a
-- student only through an active link. Deactivated links are kept as
-- history and a new link is created if access is granted again.

CREATE TABLE IF NOT EXISTS guardian_student_links (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    guardian_user_id     UUID         NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    student_id           UUID         NOT NULL REFERENCES students (id) ON DELETE CASCADE,
    relationship         VARCHAR(16)  NOT NULL,
    relationship_note    VARCHAR(60),
    is_primary           BOOLEAN      NOT NULL DEFAULT false,
    status               VARCHAR(16)  NOT NULL DEFAULT 'active',
    -- How the administrator verified the relationship (documents seen, etc.).
    verification_note    VARCHAR(300) NOT NULL,
    linked_by            UUID REFERENCES users (id) ON DELETE SET NULL,
    linked_at            TIMESTAMPTZ  NOT NULL DEFAULT now(),
    deactivated_by       UUID REFERENCES users (id) ON DELETE SET NULL,
    deactivated_at       TIMESTAMPTZ,
    deactivation_reason  VARCHAR(300),
    version              INTEGER      NOT NULL DEFAULT 1,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT guardian_links_relationship_check CHECK (relationship IN ('father', 'mother', 'legal_guardian', 'other')),
    CONSTRAINT guardian_links_status_check CHECK (status IN ('active', 'inactive')),
    CONSTRAINT guardian_links_verified CHECK (btrim(verification_note) <> ''),
    CONSTRAINT guardian_links_deactivation CHECK ((status = 'inactive') = (deactivated_at IS NOT NULL AND deactivation_reason IS NOT NULL)),
    -- An inactive link grants nothing, so it can't be the primary one.
    CONSTRAINT guardian_links_primary_active CHECK (NOT is_primary OR status = 'active')
);

-- One active link per guardian and student; one active primary guardian per student.
CREATE UNIQUE INDEX IF NOT EXISTS guardian_links_one_active ON guardian_student_links (guardian_user_id, student_id) WHERE status = 'active';
CREATE UNIQUE INDEX IF NOT EXISTS guardian_links_one_primary ON guardian_student_links (student_id) WHERE is_primary AND status = 'active';
CREATE INDEX IF NOT EXISTS guardian_links_student_idx ON guardian_student_links (student_id, status);
CREATE INDEX IF NOT EXISTS guardian_links_guardian_idx ON guardian_student_links (guardian_user_id, status);

-- Only accounts with the guardian role can be linked (checked again here so
-- no code path can grant a teacher or student account access by mistake).
CREATE OR REPLACE FUNCTION guardian_links_role_guard() RETURNS trigger AS $$
BEGIN
    IF NEW.status = 'active' AND NOT EXISTS (SELECT 1 FROM users WHERE id = NEW.guardian_user_id AND role = 'guardian') THEN
        RAISE EXCEPTION 'only guardian accounts can be linked to students' USING ERRCODE = 'check_violation', CONSTRAINT = 'guardian_links_guardian_role';
    END IF;
    IF TG_OP = 'UPDATE' AND (NEW.guardian_user_id, NEW.student_id, NEW.linked_at) IS DISTINCT FROM (OLD.guardian_user_id, OLD.student_id, OLD.linked_at) THEN
        RAISE EXCEPTION 'a link''s guardian and student never change' USING ERRCODE = 'check_violation', CONSTRAINT = 'guardian_links_identity';
    END IF;
    IF TG_OP = 'UPDATE' AND OLD.status = 'inactive' THEN
        RAISE EXCEPTION 'deactivated links are history' USING ERRCODE = 'check_violation', CONSTRAINT = 'guardian_links_history';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER guardian_links_role_guard BEFORE INSERT OR UPDATE ON guardian_student_links FOR EACH ROW EXECUTE FUNCTION guardian_links_role_guard();
