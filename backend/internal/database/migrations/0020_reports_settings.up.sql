-- Feature 20: Reports, Settings & System Overview
--
-- Reports read the existing tables; this migration only adds:
--   * school_profile   — the school's own details (one row, created when an
--                        administrator first saves them; nothing is invented);
--   * system_settings  — values that differ from the built-in defaults;
--   * setting_changes  — append-only history of every settings change;
--   * an update guard on activity_logs so the audit trail can't be edited;
--   * indexes for the audit log filters and the reports' date ranges.

CREATE TABLE IF NOT EXISTS school_profile (
    id                SMALLINT     PRIMARY KEY DEFAULT 1,
    school_name       VARCHAR(150) NOT NULL,
    school_code       VARCHAR(30),
    address           VARCHAR(300),
    phone             VARCHAR(20),
    email             VARCHAR(254),
    website           VARCHAR(200),
    established_year  SMALLINT,
    principal_name    VARCHAR(120),
    logo_data         BYTEA,
    logo_content_type VARCHAR(40),
    logo_updated_at   TIMESTAMPTZ,
    version           INTEGER      NOT NULL DEFAULT 1,
    updated_by        UUID         REFERENCES users (id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT school_profile_single_row CHECK (id = 1),
    CONSTRAINT school_profile_name_present CHECK (btrim(school_name) <> ''),
    CONSTRAINT school_profile_year_range CHECK (established_year IS NULL OR established_year BETWEEN 1800 AND 2100),
    CONSTRAINT school_profile_logo_type CHECK (logo_content_type IS NULL OR logo_content_type IN ('image/jpeg', 'image/png', 'image/webp')),
    CONSTRAINT school_profile_logo_size CHECK (logo_data IS NULL OR octet_length(logo_data) <= 1048576),
    CONSTRAINT school_profile_logo_pair CHECK ((logo_data IS NULL) = (logo_content_type IS NULL))
);

CREATE TABLE IF NOT EXISTS system_settings (
    key        VARCHAR(64) PRIMARY KEY,
    value      JSONB       NOT NULL,
    version    INTEGER     NOT NULL DEFAULT 1,
    updated_by UUID        REFERENCES users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT system_settings_key_format CHECK (key ~ '^[a-z][a-z_]*\.[a-z][a-z_]*$')
);

CREATE TABLE IF NOT EXISTS setting_changes (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    setting_key    VARCHAR(64)  NOT NULL,
    -- NULL means the built-in default was in effect.
    previous_value JSONB,
    new_value      JSONB        NOT NULL,
    reason         VARCHAR(300),
    changed_by     UUID         REFERENCES users (id) ON DELETE SET NULL,
    changed_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT setting_changes_key_format CHECK (setting_key ~ '^[a-z][a-z_]*\.[a-z][a-z_]*$')
);

CREATE INDEX IF NOT EXISTS setting_changes_key_idx ON setting_changes (setting_key, changed_at DESC);
CREATE INDEX IF NOT EXISTS setting_changes_changed_at_idx ON setting_changes (changed_at DESC, id DESC);

-- History is append-only. The only permitted update is the foreign key
-- clearing the actor when an account is removed.
CREATE OR REPLACE FUNCTION setting_changes_append_only() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'settings history is append-only' USING ERRCODE = 'P0001';
    END IF;
    IF NEW.changed_by IS NULL AND OLD.changed_by IS NOT NULL
       AND (NEW.id, NEW.setting_key, NEW.previous_value, NEW.new_value, NEW.reason, NEW.changed_at)
           IS NOT DISTINCT FROM (OLD.id, OLD.setting_key, OLD.previous_value, OLD.new_value, OLD.reason, OLD.changed_at) THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'settings history is append-only' USING ERRCODE = 'P0001';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS setting_changes_guard ON setting_changes;
CREATE TRIGGER setting_changes_guard BEFORE UPDATE OR DELETE ON setting_changes
    FOR EACH ROW EXECUTE FUNCTION setting_changes_append_only();

-- The activity log is the audit trail: no application path edits it, and
-- now the database refuses edits too (again except the actor being cleared
-- when an account is removed).
CREATE OR REPLACE FUNCTION activity_logs_no_update() RETURNS trigger AS $$
BEGIN
    IF NEW.actor_id IS NULL AND OLD.actor_id IS NOT NULL
       AND (NEW.id, NEW.action, NEW.entity_type, NEW.entity_id, NEW.summary, NEW.metadata, NEW.created_at)
           IS NOT DISTINCT FROM (OLD.id, OLD.action, OLD.entity_type, OLD.entity_id, OLD.summary, OLD.metadata, OLD.created_at) THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'activity log entries can''t be changed' USING ERRCODE = 'P0001';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS activity_logs_guard ON activity_logs;
CREATE TRIGGER activity_logs_guard BEFORE UPDATE ON activity_logs
    FOR EACH ROW EXECUTE FUNCTION activity_logs_no_update();

-- Audit log filters (module, action, date range) and report date ranges.
CREATE INDEX IF NOT EXISTS activity_logs_entity_type_created_idx ON activity_logs (entity_type, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS activity_logs_action_created_idx ON activity_logs (action, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS students_admission_date_idx ON students (admission_date);
CREATE INDEX IF NOT EXISTS student_enrollments_year_date_idx ON student_enrollments (academic_year_id, enrollment_date);
CREATE INDEX IF NOT EXISTS notices_published_at_idx ON notices (published_at) WHERE published_at IS NOT NULL;
