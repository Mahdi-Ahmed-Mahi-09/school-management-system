-- Feature 19: Notice & Notification Management (in-app only)
--
-- notice_categories  configurable categories (seeded with common ones)
-- notices            the school's official notices and their lifecycle
--                    draft → scheduled → published → archived; scheduled → cancelled
-- notice_targets     the audience rules of a notice (combined, de-duplicated)
-- notifications      each user's personal in-app inbox. A notice's delivery
--                    is one notification per recipient account (unique), so
--                    it is also the notice's recipient and read record.
--                    System events (results published, invoice issued, …)
--                    use the same table with an idempotency key.

CREATE TABLE IF NOT EXISTS notice_categories (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(80)  NOT NULL,
    code        VARCHAR(30)  NOT NULL,
    description VARCHAR(300),
    status      VARCHAR(16)  NOT NULL DEFAULT 'active',
    created_by  UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by  UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT notice_categories_name_present CHECK (btrim(name) <> ''),
    CONSTRAINT notice_categories_code_format CHECK (code ~ '^[A-Z0-9][A-Z0-9_-]{1,29}$'),
    CONSTRAINT notice_categories_status_check CHECK (status IN ('active', 'inactive'))
);
CREATE UNIQUE INDEX IF NOT EXISTS notice_categories_code_key ON notice_categories (upper(code));
CREATE UNIQUE INDEX IF NOT EXISTS notice_categories_name_key ON notice_categories (lower(name));

INSERT INTO notice_categories (name, code, description) VALUES
    ('General Announcement', 'GENERAL', 'School-wide announcements.'),
    ('Academic Notice', 'ACADEMIC', 'Classes, syllabus and academic matters.'),
    ('Examination Notice', 'EXAM', 'Examination schedules and instructions.'),
    ('Holiday Notice', 'HOLIDAY', 'Holidays and closures.'),
    ('Admission Notice', 'ADMISSION', 'Admissions and enrollment.'),
    ('Fee Notice', 'FEE', 'Fees, invoices and payments.'),
    ('Attendance Notice', 'ATTENDANCE', 'Attendance rules and reminders.'),
    ('Class Routine Notice', 'ROUTINE', 'Class routine changes.'),
    ('Result Notice', 'RESULT', 'Results and report cards.'),
    ('Emergency Notice', 'EMERGENCY', 'Urgent safety or closure information.'),
    ('Event Notice', 'EVENT', 'School events and programmes.'),
    ('Other', 'OTHER', NULL)
ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS notices (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title           VARCHAR(200)  NOT NULL,
    body            TEXT          NOT NULL,
    category_id     UUID          NOT NULL REFERENCES notice_categories (id) ON DELETE RESTRICT,
    priority        VARCHAR(8)    NOT NULL DEFAULT 'normal',
    status          VARCHAR(10)   NOT NULL DEFAULT 'draft',
    -- When it should appear; a future value makes publishing schedule it.
    publish_at      TIMESTAMPTZ,
    expires_at      TIMESTAMPTZ,
    published_at    TIMESTAMPTZ,
    published_by    UUID REFERENCES users (id) ON DELETE SET NULL,
    scheduled_by    UUID REFERENCES users (id) ON DELETE SET NULL,
    archived_at     TIMESTAMPTZ,
    archived_by     UUID REFERENCES users (id) ON DELETE SET NULL,
    cancelled_at    TIMESTAMPTZ,
    cancelled_by    UUID REFERENCES users (id) ON DELETE SET NULL,
    cancel_reason   VARCHAR(300),
    -- Eligible recipients resolved at publication (deliveries are notifications).
    recipient_count INTEGER       NOT NULL DEFAULT 0,
    version         INTEGER       NOT NULL DEFAULT 1,
    created_by      UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by      UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT notices_title_present CHECK (btrim(title) <> ''),
    CONSTRAINT notices_body_present CHECK (btrim(body) <> '' AND length(body) <= 20000),
    CONSTRAINT notices_priority_check CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
    CONSTRAINT notices_status_check CHECK (status IN ('draft', 'scheduled', 'published', 'archived', 'cancelled')),
    CONSTRAINT notices_expiry_after_publish CHECK (expires_at IS NULL OR publish_at IS NULL OR expires_at > publish_at),
    CONSTRAINT notices_scheduled_has_time CHECK (status <> 'scheduled' OR publish_at IS NOT NULL),
    CONSTRAINT notices_published_has_time CHECK (status NOT IN ('published', 'archived') OR published_at IS NOT NULL),
    CONSTRAINT notices_cancelled_consistent CHECK ((status = 'cancelled') = (cancelled_at IS NOT NULL)),
    CONSTRAINT notices_recipients_non_negative CHECK (recipient_count >= 0)
);
CREATE INDEX IF NOT EXISTS notices_status_publish_idx ON notices (status, publish_at);
CREATE INDEX IF NOT EXISTS notices_published_idx ON notices (published_at DESC) WHERE status IN ('published', 'archived');
CREATE INDEX IF NOT EXISTS notices_category_idx ON notices (category_id);
CREATE INDEX IF NOT EXISTS notices_title_idx ON notices (lower(title));

CREATE TABLE IF NOT EXISTS notice_targets (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    notice_id        UUID         NOT NULL REFERENCES notices (id) ON DELETE CASCADE,
    target_type      VARCHAR(16)  NOT NULL,
    role             VARCHAR(16),
    academic_year_id UUID REFERENCES academic_years (id) ON DELETE RESTRICT,
    class_id         UUID REFERENCES classes (id) ON DELETE RESTRICT,
    section_id       UUID REFERENCES sections (id) ON DELETE RESTRICT,
    user_id          UUID REFERENCES users (id) ON DELETE CASCADE,
    -- For academic year / class / section targets: who in that group.
    include_students  BOOLEAN NOT NULL DEFAULT FALSE,
    include_guardians BOOLEAN NOT NULL DEFAULT FALSE,
    include_teachers  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT notice_targets_type_check CHECK (target_type IN ('all_users', 'role', 'academic_year', 'class', 'section', 'user')),
    CONSTRAINT notice_targets_role_check CHECK (role IS NULL OR role IN ('admin', 'teacher', 'student', 'guardian')),
    CONSTRAINT notice_targets_shape CHECK (
        (target_type = 'all_users' AND role IS NULL AND academic_year_id IS NULL AND class_id IS NULL AND section_id IS NULL AND user_id IS NULL)
     OR (target_type = 'role' AND role IS NOT NULL AND academic_year_id IS NULL AND class_id IS NULL AND section_id IS NULL AND user_id IS NULL)
     OR (target_type = 'academic_year' AND role IS NULL AND academic_year_id IS NOT NULL AND class_id IS NULL AND section_id IS NULL AND user_id IS NULL)
     OR (target_type = 'class' AND role IS NULL AND academic_year_id IS NOT NULL AND class_id IS NOT NULL AND section_id IS NULL AND user_id IS NULL)
     OR (target_type = 'section' AND role IS NULL AND academic_year_id IS NOT NULL AND class_id IS NOT NULL AND section_id IS NOT NULL AND user_id IS NULL)
     OR (target_type = 'user' AND role IS NULL AND academic_year_id IS NULL AND class_id IS NULL AND section_id IS NULL AND user_id IS NOT NULL)
    ),
    CONSTRAINT notice_targets_group_members CHECK (
        target_type NOT IN ('academic_year', 'class', 'section') OR include_students OR include_guardians OR include_teachers
    )
);
-- The same rule can't be added twice to a notice.
CREATE UNIQUE INDEX IF NOT EXISTS notice_targets_unique ON notice_targets (notice_id, target_type,
    COALESCE(role, ''), COALESCE(academic_year_id, '00000000-0000-0000-0000-000000000000'::uuid),
    COALESCE(class_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(section_id, '00000000-0000-0000-0000-000000000000'::uuid),
    COALESCE(user_id, '00000000-0000-0000-0000-000000000000'::uuid));
CREATE INDEX IF NOT EXISTS notice_targets_notice_idx ON notice_targets (notice_id);

CREATE TABLE IF NOT EXISTS notifications (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID          NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    notice_id    UUID REFERENCES notices (id) ON DELETE RESTRICT,
    type         VARCHAR(24)   NOT NULL,
    title        VARCHAR(200)  NOT NULL,
    message      VARCHAR(500)  NOT NULL,
    priority     VARCHAR(8)    NOT NULL DEFAULT 'normal',
    entity_type  VARCHAR(40),
    entity_id    UUID,
    link         VARCHAR(300),
    -- Idempotency key for system events (one notification per user and event).
    event_key    VARCHAR(160),
    is_read      BOOLEAN       NOT NULL DEFAULT FALSE,
    read_at      TIMESTAMPTZ,
    created_at   TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT notifications_type_check CHECK (type IN ('notice', 'examination', 'examination_result', 'class_routine', 'attendance', 'fee_invoice', 'payment', 'general')),
    CONSTRAINT notifications_priority_check CHECK (priority IN ('low', 'normal', 'high', 'urgent')),
    CONSTRAINT notifications_read_consistent CHECK (is_read = (read_at IS NOT NULL)),
    CONSTRAINT notifications_source CHECK ((type = 'notice') = (notice_id IS NOT NULL) AND (notice_id IS NOT NULL OR event_key IS NOT NULL))
);
-- A notice reaches an account once; a system event notifies an account once.
CREATE UNIQUE INDEX IF NOT EXISTS notifications_notice_user_key ON notifications (notice_id, user_id) WHERE notice_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS notifications_event_user_key ON notifications (user_id, event_key) WHERE event_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS notifications_inbox_idx ON notifications (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS notifications_unread_idx ON notifications (user_id) WHERE NOT is_read;
CREATE INDEX IF NOT EXISTS notifications_notice_idx ON notifications (notice_id, is_read) WHERE notice_id IS NOT NULL;
