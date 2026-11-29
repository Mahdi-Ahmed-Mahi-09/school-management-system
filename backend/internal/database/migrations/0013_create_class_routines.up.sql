-- Feature 13: Class Routine Management
-- A class routine is the weekly timetable of one section (Feature 06) in one
-- academic year (Feature 05). Its entries are class periods — a subject the
-- class takes that year (Feature 07) taught by the teacher assigned to that
-- subject in the section (Feature 09) — or breaks. Routines go draft →
-- published → archived; archived routines are kept as history and can't be
-- edited. Days are numbered like JavaScript's getDay(): 0 = Sunday … 6 = Saturday.
-- Weekly routines are separate from examination timetables (Feature 11).

-- btree_gist (installed by Feature 11) backs the overlap exclusion constraints.
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE IF NOT EXISTS class_routines (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    academic_year_id  UUID          NOT NULL REFERENCES academic_years (id) ON DELETE RESTRICT,
    class_id          UUID          NOT NULL REFERENCES classes (id) ON DELETE RESTRICT,
    section_id        UUID          NOT NULL,
    name              VARCHAR(120),
    status            VARCHAR(16)   NOT NULL DEFAULT 'draft',
    -- The school's working days for this routine (0 = Sunday … 6 = Saturday).
    working_days      SMALLINT[]    NOT NULL,
    -- Optimistic concurrency: bumped on every change to the routine or its entries.
    version           INTEGER       NOT NULL DEFAULT 1,
    published_at      TIMESTAMPTZ,
    published_by      UUID REFERENCES users (id) ON DELETE SET NULL,
    archived_at       TIMESTAMPTZ,
    archived_by       UUID REFERENCES users (id) ON DELETE SET NULL,
    archive_reason    VARCHAR(500),
    created_by        UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by        UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),

    -- The section must belong to the routine's class and academic year.
    CONSTRAINT class_routines_section_fkey FOREIGN KEY (section_id, class_id, academic_year_id)
        REFERENCES sections (id, class_id, academic_year_id) ON DELETE RESTRICT,
    CONSTRAINT class_routines_name_present CHECK (name IS NULL OR btrim(name) <> ''),
    CONSTRAINT class_routines_status_check CHECK (status IN ('draft', 'published', 'archived')),
    CONSTRAINT class_routines_working_days_check CHECK (
        cardinality(working_days) BETWEEN 1 AND 7 AND working_days <@ ARRAY[0, 1, 2, 3, 4, 5, 6]::smallint[]),
    CONSTRAINT class_routines_version_positive CHECK (version >= 1),
    -- Published and archived routines were published once; archived ones say when and why.
    CONSTRAINT class_routines_published_stamp CHECK (status = 'draft' OR published_at IS NOT NULL),
    CONSTRAINT class_routines_archived_stamp CHECK ((status = 'archived') = (archived_at IS NOT NULL)),
    -- Lets entries reference (routine, section, class, academic year) together.
    CONSTRAINT class_routines_id_section_key UNIQUE (id, section_id, class_id, academic_year_id)
);

-- One current (draft or published) routine per section; archived ones are history.
CREATE UNIQUE INDEX IF NOT EXISTS class_routines_one_current_key ON class_routines (section_id) WHERE status <> 'archived';
CREATE INDEX IF NOT EXISTS class_routines_year_class_idx ON class_routines (academic_year_id, class_id, section_id);
CREATE INDEX IF NOT EXISTS class_routines_status_idx ON class_routines (academic_year_id, status);

CREATE TABLE IF NOT EXISTS class_routine_entries (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    routine_id        UUID          NOT NULL,
    -- Copied from the routine so constraints can compare across routines.
    academic_year_id  UUID          NOT NULL,
    class_id          UUID          NOT NULL,
    section_id        UUID          NOT NULL,
    day_of_week       SMALLINT      NOT NULL,
    start_time        TIME          NOT NULL,
    end_time          TIME          NOT NULL,
    period_number     SMALLINT,
    label             VARCHAR(60),
    entry_type        VARCHAR(8)    NOT NULL,
    subject_id        UUID REFERENCES subjects (id) ON DELETE RESTRICT,
    teacher_id        UUID REFERENCES teachers (id) ON DELETE RESTRICT,
    room_number       VARCHAR(40),
    -- Rooms are compared case- and space-insensitively.
    room_key          VARCHAR(40)   GENERATED ALWAYS AS (lower(btrim(room_number))) STORED,
    -- False once the routine is archived, so history doesn't block new routines.
    is_active         BOOLEAN       NOT NULL DEFAULT true,
    version           INTEGER       NOT NULL DEFAULT 1,
    created_by        UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by        UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT class_routine_entries_routine_fkey FOREIGN KEY (routine_id, section_id, class_id, academic_year_id)
        REFERENCES class_routines (id, section_id, class_id, academic_year_id) ON DELETE CASCADE,
    -- A class period's subject must be one the class takes that academic year.
    CONSTRAINT class_routine_entries_class_subject_fkey FOREIGN KEY (class_id, academic_year_id, subject_id)
        REFERENCES class_subjects (class_id, academic_year_id, subject_id) ON DELETE RESTRICT,
    CONSTRAINT class_routine_entries_day_check CHECK (day_of_week BETWEEN 0 AND 6),
    CONSTRAINT class_routine_entries_times_order CHECK (start_time < end_time),
    CONSTRAINT class_routine_entries_period_range CHECK (period_number IS NULL OR period_number BETWEEN 1 AND 30),
    CONSTRAINT class_routine_entries_label_present CHECK (label IS NULL OR btrim(label) <> ''),
    CONSTRAINT class_routine_entries_room_present CHECK (room_number IS NULL OR btrim(room_number) <> ''),
    CONSTRAINT class_routine_entries_type_check CHECK (entry_type IN ('class', 'break')),
    -- Class periods have a subject and a teacher; breaks have neither and no room.
    CONSTRAINT class_routine_entries_type_fields CHECK (
        (entry_type = 'class' AND subject_id IS NOT NULL AND teacher_id IS NOT NULL)
        OR (entry_type = 'break' AND subject_id IS NULL AND teacher_id IS NULL AND room_number IS NULL)),
    CONSTRAINT class_routine_entries_version_positive CHECK (version >= 1),
    -- A section can't have two overlapping periods (class or break) on a day.
    -- Ranges are half-open, so 10:00–11:00 and 11:00–12:00 don't overlap.
    CONSTRAINT class_routine_entries_section_overlap EXCLUDE USING gist (
        routine_id WITH =,
        day_of_week WITH =,
        tsrange(DATE '2000-01-01' + start_time, DATE '2000-01-01' + end_time) WITH &&
    ) DEFERRABLE INITIALLY IMMEDIATE,
    -- A teacher can't teach two overlapping periods in current routines of a year.
    CONSTRAINT class_routine_entries_teacher_overlap EXCLUDE USING gist (
        academic_year_id WITH =,
        teacher_id WITH =,
        day_of_week WITH =,
        tsrange(DATE '2000-01-01' + start_time, DATE '2000-01-01' + end_time) WITH &&
    ) WHERE (is_active AND teacher_id IS NOT NULL) DEFERRABLE INITIALLY IMMEDIATE,
    -- A room can't host two overlapping periods in current routines of a year.
    CONSTRAINT class_routine_entries_room_overlap EXCLUDE USING gist (
        academic_year_id WITH =,
        room_key WITH =,
        day_of_week WITH =,
        tsrange(DATE '2000-01-01' + start_time, DATE '2000-01-01' + end_time) WITH &&
    ) WHERE (is_active AND room_key IS NOT NULL) DEFERRABLE INITIALLY IMMEDIATE
);

-- Period numbers, when given, are unique within a day of a routine.
CREATE UNIQUE INDEX IF NOT EXISTS class_routine_entries_period_key
    ON class_routine_entries (routine_id, day_of_week, period_number) WHERE period_number IS NOT NULL;
CREATE INDEX IF NOT EXISTS class_routine_entries_routine_idx ON class_routine_entries (routine_id, day_of_week, start_time);
CREATE INDEX IF NOT EXISTS class_routine_entries_teacher_idx ON class_routine_entries (teacher_id, academic_year_id, day_of_week) WHERE teacher_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS class_routine_entries_day_idx ON class_routine_entries (academic_year_id, day_of_week, start_time);
CREATE INDEX IF NOT EXISTS class_routine_entries_subject_idx ON class_routine_entries (subject_id) WHERE subject_id IS NOT NULL;

-- Entries can only be added to or changed in a current routine, on one of its
-- working days, and a class period's teacher must be the teacher actively
-- assigned to that subject in the section (Feature 09).
CREATE OR REPLACE FUNCTION class_routine_entries_check() RETURNS trigger AS $$
DECLARE
    r_status VARCHAR(16);
    r_days   SMALLINT[];
BEGIN
    SELECT status, working_days INTO r_status, r_days FROM class_routines WHERE id = NEW.routine_id;
    IF r_status = 'archived' THEN
        RAISE EXCEPTION 'routine % is archived', NEW.routine_id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'class_routine_entries_routine_current';
    END IF;
    NEW.is_active := true;
    IF NOT (NEW.day_of_week = ANY (r_days)) THEN
        RAISE EXCEPTION 'day % is not a working day of the routine', NEW.day_of_week
            USING ERRCODE = 'check_violation', CONSTRAINT = 'class_routine_entries_working_day';
    END IF;
    -- Missing subjects or teachers are reported by class_routine_entries_type_fields.
    IF NEW.entry_type = 'class' AND NEW.subject_id IS NOT NULL AND NEW.teacher_id IS NOT NULL AND NOT EXISTS (
        SELECT 1 FROM teacher_assignments a
        WHERE a.section_id = NEW.section_id AND a.subject_id = NEW.subject_id AND a.teacher_id = NEW.teacher_id
          AND a.assignment_type = 'subject_teacher' AND a.status = 'active'
    ) THEN
        RAISE EXCEPTION 'teacher % is not assigned to subject % in section %', NEW.teacher_id, NEW.subject_id, NEW.section_id
            USING ERRCODE = 'foreign_key_violation', CONSTRAINT = 'class_routine_entries_teacher_assigned';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER class_routine_entries_check
    BEFORE INSERT OR UPDATE OF routine_id, day_of_week, start_time, end_time, entry_type, subject_id, teacher_id, room_number
    ON class_routine_entries
    FOR EACH ROW EXECUTE FUNCTION class_routine_entries_check();

-- Keeps routines consistent with their entries: working days can't drop a day
-- that still has periods, and archiving releases the entries' teachers and rooms.
CREATE OR REPLACE FUNCTION class_routines_check() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.status = 'archived' AND NEW.status <> 'archived' THEN
        RAISE EXCEPTION 'archived routine % cannot be restored', NEW.id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'class_routines_archive_final';
    END IF;
    IF EXISTS (SELECT 1 FROM class_routine_entries e WHERE e.routine_id = NEW.id AND NOT (e.day_of_week = ANY (NEW.working_days))) THEN
        RAISE EXCEPTION 'routine % has periods on a day that is no longer a working day', NEW.id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'class_routines_days_have_periods';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER class_routines_check
    BEFORE UPDATE OF working_days, status ON class_routines
    FOR EACH ROW EXECUTE FUNCTION class_routines_check();

CREATE OR REPLACE FUNCTION class_routines_archive_entries() RETURNS trigger AS $$
BEGIN
    UPDATE class_routine_entries SET is_active = false WHERE routine_id = NEW.id AND is_active;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER class_routines_archive_entries
    AFTER UPDATE OF status ON class_routines
    FOR EACH ROW WHEN (NEW.status = 'archived' AND OLD.status <> 'archived')
    EXECUTE FUNCTION class_routines_archive_entries();
