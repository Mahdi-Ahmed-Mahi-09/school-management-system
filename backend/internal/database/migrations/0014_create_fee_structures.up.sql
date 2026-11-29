-- Feature 14: Fee Structure Management
-- Fee categories (fee heads) and the fee structures that set, per academic
-- year (Feature 05) and class — optionally overridden for one section
-- (Feature 06) — which fees are charged, how often and in which installments.
-- Structures go draft → published → archived. Published and archived
-- structures, with their items and installments, can't be changed or deleted,
-- so the fee configuration a future charge (Feature 15) was based on is always
-- preserved; changes are made in a new draft revision that replaces the
-- published structure when it is published. Amounts are NUMERIC, never floats.
-- No invoices, payments or student charges are created here.

CREATE TABLE IF NOT EXISTS fee_categories (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name           VARCHAR(80)   NOT NULL,
    code           VARCHAR(20)   NOT NULL,
    description    VARCHAR(500),
    category_type  VARCHAR(16)   NOT NULL,
    status         VARCHAR(16)   NOT NULL DEFAULT 'active',
    created_by     UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by     UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT fee_categories_name_present CHECK (btrim(name) <> ''),
    CONSTRAINT fee_categories_code_format CHECK (code ~ '^[A-Z0-9][A-Z0-9-]{0,19}$'),
    CONSTRAINT fee_categories_type_check CHECK (category_type IN ('recurring', 'one_time')),
    CONSTRAINT fee_categories_status_check CHECK (status IN ('active', 'inactive'))
);
CREATE UNIQUE INDEX IF NOT EXISTS fee_categories_code_key ON fee_categories (code);
CREATE UNIQUE INDEX IF NOT EXISTS fee_categories_name_key ON fee_categories (lower(name));
CREATE INDEX IF NOT EXISTS fee_categories_status_idx ON fee_categories (status);

CREATE TABLE IF NOT EXISTS fee_structures (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                   VARCHAR(120)  NOT NULL,
    code                   VARCHAR(30)   NOT NULL,
    academic_year_id       UUID          NOT NULL REFERENCES academic_years (id) ON DELETE RESTRICT,
    class_id               UUID          NOT NULL REFERENCES classes (id) ON DELETE RESTRICT,
    -- NULL: the whole class. Set: an override for one section of the class.
    section_id             UUID,
    description            VARCHAR(1000),
    currency               CHAR(3)       NOT NULL DEFAULT 'BDT',
    status                 VARCHAR(16)   NOT NULL DEFAULT 'draft',
    -- Revisions share the code; each replaces the one it was made from.
    revision               INTEGER       NOT NULL DEFAULT 1,
    previous_structure_id  UUID REFERENCES fee_structures (id) ON DELETE RESTRICT,
    -- Optimistic concurrency for drafts.
    version                INTEGER       NOT NULL DEFAULT 1,
    published_at           TIMESTAMPTZ,
    published_by           UUID REFERENCES users (id) ON DELETE SET NULL,
    archived_at            TIMESTAMPTZ,
    archived_by            UUID REFERENCES users (id) ON DELETE SET NULL,
    archive_reason         VARCHAR(500),
    created_by             UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by             UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at             TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ   NOT NULL DEFAULT now(),

    -- A section override must be a section of the structure's class and year.
    CONSTRAINT fee_structures_section_fkey FOREIGN KEY (section_id, class_id, academic_year_id)
        REFERENCES sections (id, class_id, academic_year_id) ON DELETE RESTRICT,
    CONSTRAINT fee_structures_name_present CHECK (btrim(name) <> ''),
    CONSTRAINT fee_structures_code_format CHECK (code ~ '^[A-Z0-9][A-Z0-9-]{0,29}$'),
    CONSTRAINT fee_structures_currency_format CHECK (currency ~ '^[A-Z]{3}$'),
    CONSTRAINT fee_structures_status_check CHECK (status IN ('draft', 'published', 'archived')),
    CONSTRAINT fee_structures_revision_positive CHECK (revision >= 1),
    CONSTRAINT fee_structures_version_positive CHECK (version >= 1),
    CONSTRAINT fee_structures_revision_link CHECK ((revision = 1) = (previous_structure_id IS NULL)),
    CONSTRAINT fee_structures_published_stamp CHECK (status = 'draft' OR published_at IS NOT NULL),
    CONSTRAINT fee_structures_archived_stamp CHECK ((status = 'archived') = (archived_at IS NOT NULL)),
    CONSTRAINT fee_structures_code_revision_key UNIQUE (code, revision)
);
-- One published structure per year, class and scope (whole class, or one section).
CREATE UNIQUE INDEX IF NOT EXISTS fee_structures_one_published
    ON fee_structures (academic_year_id, class_id, COALESCE(section_id, '00000000-0000-0000-0000-000000000000'::uuid))
    WHERE status = 'published';
-- A structure is revised by at most one newer structure.
CREATE UNIQUE INDEX IF NOT EXISTS fee_structures_one_revision ON fee_structures (previous_structure_id) WHERE previous_structure_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS fee_structures_scope_idx ON fee_structures (academic_year_id, class_id, section_id);
CREATE INDEX IF NOT EXISTS fee_structures_status_idx ON fee_structures (status, academic_year_id);

CREATE TABLE IF NOT EXISTS fee_structure_items (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    structure_id      UUID          NOT NULL REFERENCES fee_structures (id) ON DELETE CASCADE,
    category_id       UUID          NOT NULL REFERENCES fee_categories (id) ON DELETE RESTRICT,
    amount            NUMERIC(12,2) NOT NULL,
    billing_frequency VARCHAR(16)   NOT NULL,
    is_compulsory     BOOLEAN       NOT NULL DEFAULT true,
    description       VARCHAR(300),
    display_order     INTEGER       NOT NULL,
    -- How the installment plan was entered: fixed amounts or percentages (NULL: no plan).
    installment_mode  VARCHAR(8),
    version           INTEGER       NOT NULL DEFAULT 1,
    created_by        UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by        UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT fee_structure_items_amount_range CHECK (amount >= 0 AND amount < 10000000000),
    CONSTRAINT fee_structure_items_frequency_check CHECK (billing_frequency IN ('one_time', 'monthly', 'quarterly', 'half_yearly', 'annual')),
    CONSTRAINT fee_structure_items_order_positive CHECK (display_order >= 1),
    CONSTRAINT fee_structure_items_version_positive CHECK (version >= 1),
    -- Installments split a fee charged once (one-time or annual).
    CONSTRAINT fee_structure_items_installment_mode CHECK (
        installment_mode IS NULL OR (installment_mode IN ('amount', 'percent') AND billing_frequency IN ('one_time', 'annual'))),
    -- A category appears at most once per structure.
    CONSTRAINT fee_structure_items_category_key UNIQUE (structure_id, category_id)
);
CREATE INDEX IF NOT EXISTS fee_structure_items_structure_idx ON fee_structure_items (structure_id, display_order);
CREATE INDEX IF NOT EXISTS fee_structure_items_category_idx ON fee_structure_items (category_id);
CREATE INDEX IF NOT EXISTS fee_structure_items_frequency_idx ON fee_structure_items (billing_frequency);

CREATE TABLE IF NOT EXISTS fee_installments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_id             UUID          NOT NULL REFERENCES fee_structure_items (id) ON DELETE CASCADE,
    installment_number  SMALLINT      NOT NULL,
    name                VARCHAR(60)   NOT NULL,
    -- Set for percentage plans; amount is always stored, exact to the paisa.
    percentage          NUMERIC(5,2),
    amount              NUMERIC(12,2) NOT NULL,
    due_date            DATE          NOT NULL,
    created_at          TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT fee_installments_number_range CHECK (installment_number BETWEEN 1 AND 24),
    CONSTRAINT fee_installments_name_present CHECK (btrim(name) <> ''),
    CONSTRAINT fee_installments_percentage_range CHECK (percentage IS NULL OR (percentage > 0 AND percentage <= 100)),
    CONSTRAINT fee_installments_amount_positive CHECK (amount > 0),
    CONSTRAINT fee_installments_number_key UNIQUE (item_id, installment_number)
);
CREATE INDEX IF NOT EXISTS fee_installments_due_idx ON fee_installments (due_date);

-- Published and archived structures are history: their own fields can't
-- change (only publishing, then archiving, moves them on) and they can't be
-- deleted. Archiving is final.
CREATE OR REPLACE FUNCTION fee_structures_guard() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'fee structure % is % and kept as history', OLD.id, OLD.status
                USING ERRCODE = 'check_violation', CONSTRAINT = 'fee_structures_history_kept';
        END IF;
        RETURN OLD;
    END IF;
    IF OLD.status = 'archived' OR (OLD.status = 'published' AND NEW.status = 'draft') THEN
        RAISE EXCEPTION 'fee structure % can no longer change', OLD.id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'fee_structures_history_kept';
    END IF;
    IF OLD.status = 'published' AND (
        NEW.name IS DISTINCT FROM OLD.name OR NEW.code IS DISTINCT FROM OLD.code
        OR NEW.academic_year_id IS DISTINCT FROM OLD.academic_year_id OR NEW.class_id IS DISTINCT FROM OLD.class_id
        OR NEW.section_id IS DISTINCT FROM OLD.section_id OR NEW.description IS DISTINCT FROM OLD.description
        OR NEW.currency IS DISTINCT FROM OLD.currency OR NEW.revision IS DISTINCT FROM OLD.revision
        OR NEW.previous_structure_id IS DISTINCT FROM OLD.previous_structure_id
        OR NEW.published_at IS DISTINCT FROM OLD.published_at OR NEW.published_by IS DISTINCT FROM OLD.published_by) THEN
        RAISE EXCEPTION 'published fee structure % can only be archived', OLD.id
            USING ERRCODE = 'check_violation', CONSTRAINT = 'fee_structures_history_kept';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER fee_structures_guard
    BEFORE UPDATE OR DELETE ON fee_structures
    FOR EACH ROW EXECUTE FUNCTION fee_structures_guard();

-- Items and installments can only change while their structure is a draft.
-- (When a draft structure is deleted, its rows cascade with the parent gone.)
CREATE OR REPLACE FUNCTION fee_structure_items_guard() RETURNS trigger AS $$
DECLARE
    st VARCHAR(16);
BEGIN
    SELECT status INTO st FROM fee_structures
    WHERE id = CASE WHEN TG_OP = 'DELETE' THEN OLD.structure_id ELSE NEW.structure_id END;
    IF st IS NOT NULL AND st <> 'draft' THEN
        RAISE EXCEPTION 'fee structure is %; its items can no longer change', st
            USING ERRCODE = 'check_violation', CONSTRAINT = 'fee_structures_history_kept';
    END IF;
    IF TG_OP = 'UPDATE' AND NEW.structure_id <> OLD.structure_id THEN
        RAISE EXCEPTION 'fee items can''t move between structures'
            USING ERRCODE = 'check_violation', CONSTRAINT = 'fee_structures_history_kept';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER fee_structure_items_guard
    BEFORE INSERT OR UPDATE OR DELETE ON fee_structure_items
    FOR EACH ROW EXECUTE FUNCTION fee_structure_items_guard();

-- Installments: only on draft structures, and due within the academic year.
CREATE OR REPLACE FUNCTION fee_installments_guard() RETURNS trigger AS $$
DECLARE
    st      VARCHAR(16);
    y_start DATE;
    y_end   DATE;
BEGIN
    SELECT s.status, y.start_date, y.end_date INTO st, y_start, y_end
    FROM fee_structure_items i
    JOIN fee_structures s ON s.id = i.structure_id
    JOIN academic_years y ON y.id = s.academic_year_id
    WHERE i.id = CASE WHEN TG_OP = 'DELETE' THEN OLD.item_id ELSE NEW.item_id END;
    IF st IS NOT NULL AND st <> 'draft' THEN
        RAISE EXCEPTION 'fee structure is %; its installments can no longer change', st
            USING ERRCODE = 'check_violation', CONSTRAINT = 'fee_structures_history_kept';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    IF NEW.due_date < y_start OR NEW.due_date > y_end THEN
        RAISE EXCEPTION 'installment due date % is outside the academic year', NEW.due_date
            USING ERRCODE = 'check_violation', CONSTRAINT = 'fee_installments_due_in_year';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER fee_installments_guard
    BEFORE INSERT OR UPDATE OR DELETE ON fee_installments
    FOR EACH ROW EXECUTE FUNCTION fee_installments_guard();

-- An item's installments must add up exactly to its amount (checked at commit,
-- so a plan can be replaced in several statements).
CREATE OR REPLACE FUNCTION fee_installments_total_check() RETURNS trigger AS $$
DECLARE
    item_ref UUID;
    item_amt NUMERIC(12,2);
    n        INTEGER;
    total    NUMERIC(14,2);
BEGIN
    -- Separate branches: a record only has the fields of its own table.
    IF TG_TABLE_NAME = 'fee_structure_items' THEN
        item_ref := NEW.id;
    ELSIF TG_OP = 'DELETE' THEN
        item_ref := OLD.item_id;
    ELSE
        item_ref := NEW.item_id;
    END IF;
    SELECT amount INTO item_amt FROM fee_structure_items WHERE id = item_ref;
    IF item_amt IS NULL THEN
        RETURN NULL; -- the item itself was deleted
    END IF;
    SELECT count(*), COALESCE(sum(amount), 0) INTO n, total FROM fee_installments WHERE item_id = item_ref;
    IF n > 0 AND total <> item_amt THEN
        RAISE EXCEPTION 'installments of fee item % add up to %, not %', item_ref, total, item_amt
            USING ERRCODE = 'check_violation', CONSTRAINT = 'fee_installments_total';
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE CONSTRAINT TRIGGER fee_installments_total_check
    AFTER INSERT OR UPDATE OR DELETE ON fee_installments
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION fee_installments_total_check();

CREATE CONSTRAINT TRIGGER fee_structure_items_total_check
    AFTER UPDATE OF amount ON fee_structure_items
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION fee_installments_total_check();
