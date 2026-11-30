-- Feature 15: Payment & Financial Management
-- Student invoices generated from published fee structures (Feature 14) for
-- enrolled students (Feature 08), manual payments allocated to invoices,
-- discounts, refunds and reversals, financial accounts, expenses and an
-- immutable transaction ledger (the cashbook). Money is NUMERIC, never
-- floating point. Nothing financial is ever deleted: corrections are recorded
-- as cancellations, reversals and refunds. No payment gateway is involved.

-- Document numbers (INV-2026-000001 …) come from these sequences.
CREATE SEQUENCE IF NOT EXISTS finance_invoice_number_seq;
CREATE SEQUENCE IF NOT EXISTS finance_payment_number_seq;
CREATE SEQUENCE IF NOT EXISTS finance_receipt_number_seq;
CREATE SEQUENCE IF NOT EXISTS finance_refund_number_seq;
CREATE SEQUENCE IF NOT EXISTS finance_expense_number_seq;
CREATE SEQUENCE IF NOT EXISTS finance_transaction_number_seq;

-- The status an invoice must have for its amounts (cancellation aside).
CREATE OR REPLACE FUNCTION finance_invoice_status(subtotal NUMERIC, discount NUMERIC, paid NUMERIC) RETURNS VARCHAR
    LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN paid = subtotal - discount THEN 'paid' WHEN paid > 0 THEN 'partially_paid' ELSE 'unpaid' END
$$;

-- ---- accounts & ledger ----

CREATE TABLE IF NOT EXISTS financial_accounts (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name             VARCHAR(80)   NOT NULL,
    account_type     VARCHAR(16)   NOT NULL,
    reference        VARCHAR(80),
    -- Set once when the account is opened; the balance then only moves through transactions.
    opening_balance  NUMERIC(14,2) NOT NULL DEFAULT 0,
    status           VARCHAR(16)   NOT NULL DEFAULT 'active',
    created_by       UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by       UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT financial_accounts_name_present CHECK (btrim(name) <> ''),
    CONSTRAINT financial_accounts_type_check CHECK (account_type IN ('cash', 'bank', 'mfs', 'other')),
    CONSTRAINT financial_accounts_opening_balance CHECK (opening_balance >= 0),
    CONSTRAINT financial_accounts_status_check CHECK (status IN ('active', 'inactive'))
);
CREATE UNIQUE INDEX IF NOT EXISTS financial_accounts_name_key ON financial_accounts (lower(name));

-- Every movement of money in or out of an account. Append-only.
CREATE TABLE IF NOT EXISTS finance_transactions (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_number VARCHAR(24)  NOT NULL,
    transaction_date  DATE          NOT NULL,
    transaction_type  VARCHAR(24)   NOT NULL,
    direction         VARCHAR(3)    NOT NULL,
    account_id        UUID          NOT NULL REFERENCES financial_accounts (id) ON DELETE RESTRICT,
    amount            NUMERIC(14,2) NOT NULL,
    reference_type    VARCHAR(24)   NOT NULL,
    reference_id      UUID          NOT NULL,
    description       VARCHAR(255)  NOT NULL,
    created_by        UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT finance_transactions_number_key UNIQUE (transaction_number),
    CONSTRAINT finance_transactions_type_check CHECK (transaction_type IN ('payment', 'refund', 'payment_reversal', 'expense', 'expense_reversal')),
    CONSTRAINT finance_transactions_direction_check CHECK (
        (direction = 'in' AND transaction_type IN ('payment', 'expense_reversal'))
        OR (direction = 'out' AND transaction_type IN ('refund', 'payment_reversal', 'expense'))),
    CONSTRAINT finance_transactions_amount_positive CHECK (amount > 0),
    CONSTRAINT finance_transactions_reference_type CHECK (reference_type IN ('payment', 'refund', 'expense')),
    -- Each source document moves money once per kind.
    CONSTRAINT finance_transactions_once UNIQUE (reference_type, reference_id, transaction_type)
);
CREATE INDEX IF NOT EXISTS finance_transactions_account_idx ON finance_transactions (account_id, transaction_date);
CREATE INDEX IF NOT EXISTS finance_transactions_date_idx ON finance_transactions (transaction_date, transaction_type);

-- ---- invoices ----

CREATE TABLE IF NOT EXISTS invoices (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_number        VARCHAR(24)   NOT NULL,
    enrollment_id         UUID          NOT NULL REFERENCES student_enrollments (id) ON DELETE RESTRICT,
    student_id            UUID          NOT NULL REFERENCES students (id) ON DELETE RESTRICT,
    academic_year_id      UUID          NOT NULL REFERENCES academic_years (id) ON DELETE RESTRICT,
    -- The student's placement when the invoice was issued (history doesn't move with promotions).
    class_id              UUID          NOT NULL REFERENCES classes (id) ON DELETE RESTRICT,
    section_id            UUID          NOT NULL REFERENCES sections (id) ON DELETE RESTRICT,
    roll_number           INTEGER       NOT NULL,
    fee_structure_id      UUID          NOT NULL REFERENCES fee_structures (id) ON DELETE RESTRICT,
    billing_period_key    VARCHAR(24)   NOT NULL,
    billing_period_label  VARCHAR(80)   NOT NULL,
    issue_date            DATE          NOT NULL,
    due_date              DATE          NOT NULL,
    subtotal              NUMERIC(14,2) NOT NULL,
    discount_total        NUMERIC(14,2) NOT NULL DEFAULT 0,
    -- Cleared payments net of refunds, and uncleared cheques.
    paid_total            NUMERIC(14,2) NOT NULL DEFAULT 0,
    pending_total         NUMERIC(14,2) NOT NULL DEFAULT 0,
    status                VARCHAR(16)   NOT NULL DEFAULT 'unpaid',
    notes                 VARCHAR(500),
    generation_id         UUID          NOT NULL,
    cancel_reason         VARCHAR(500),
    cancelled_at          TIMESTAMPTZ,
    cancelled_by          UUID REFERENCES users (id) ON DELETE SET NULL,
    version               INTEGER       NOT NULL DEFAULT 1,
    created_by            UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by            UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at            TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT invoices_number_key UNIQUE (invoice_number),
    CONSTRAINT invoices_dates_order CHECK (due_date >= issue_date),
    CONSTRAINT invoices_subtotal_positive CHECK (subtotal > 0),
    CONSTRAINT invoices_amounts_valid CHECK (discount_total >= 0 AND paid_total >= 0 AND pending_total >= 0
        AND discount_total <= subtotal AND paid_total + pending_total <= subtotal - discount_total),
    CONSTRAINT invoices_status_check CHECK (status IN ('unpaid', 'partially_paid', 'paid', 'cancelled')),
    -- The status always matches the amounts; a cancelled invoice has no money on it.
    CONSTRAINT invoices_status_matches CHECK (
        (status = 'cancelled' AND cancelled_at IS NOT NULL AND cancel_reason IS NOT NULL AND paid_total = 0 AND pending_total = 0)
        OR (status <> 'cancelled' AND cancelled_at IS NULL AND status = finance_invoice_status(subtotal, discount_total, paid_total)))
);
CREATE INDEX IF NOT EXISTS invoices_student_idx ON invoices (student_id, issue_date);
CREATE INDEX IF NOT EXISTS invoices_enrollment_idx ON invoices (enrollment_id);
CREATE INDEX IF NOT EXISTS invoices_scope_idx ON invoices (academic_year_id, class_id, section_id);
CREATE INDEX IF NOT EXISTS invoices_status_due_idx ON invoices (status, due_date);
CREATE INDEX IF NOT EXISTS invoices_period_idx ON invoices (billing_period_key);

CREATE TABLE IF NOT EXISTS invoice_items (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id             UUID          NOT NULL REFERENCES invoices (id) ON DELETE RESTRICT,
    enrollment_id          UUID          NOT NULL REFERENCES student_enrollments (id) ON DELETE RESTRICT,
    fee_structure_item_id  UUID          NOT NULL REFERENCES fee_structure_items (id) ON DELETE RESTRICT,
    fee_category_id        UUID          NOT NULL REFERENCES fee_categories (id) ON DELETE RESTRICT,
    installment_id         UUID REFERENCES fee_installments (id) ON DELETE RESTRICT,
    -- Snapshot of the fee as charged.
    category_name          VARCHAR(80)   NOT NULL,
    category_code          VARCHAR(20)   NOT NULL,
    billing_frequency      VARCHAR(16)   NOT NULL,
    description            VARCHAR(200)  NOT NULL,
    -- What was billed: M2027-01, Q2027-1, H2027-1, ANNUAL, ONCE or I2 (installment 2).
    billing_ref            VARCHAR(24)   NOT NULL,
    amount                 NUMERIC(14,2) NOT NULL,
    display_order          INTEGER       NOT NULL,
    -- False once the invoice is cancelled, so the charge can be billed again.
    active                 BOOLEAN       NOT NULL DEFAULT true,
    created_at             TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT invoice_items_amount_positive CHECK (amount > 0)
);
-- A student is never billed twice for the same fee and period.
CREATE UNIQUE INDEX IF NOT EXISTS invoice_items_one_charge ON invoice_items (enrollment_id, fee_category_id, billing_ref) WHERE active;
CREATE INDEX IF NOT EXISTS invoice_items_invoice_idx ON invoice_items (invoice_id, display_order);
CREATE INDEX IF NOT EXISTS invoice_items_category_idx ON invoice_items (fee_category_id);

CREATE TABLE IF NOT EXISTS invoice_discounts (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id       UUID          NOT NULL REFERENCES invoices (id) ON DELETE RESTRICT,
    student_id       UUID          NOT NULL REFERENCES students (id) ON DELETE RESTRICT,
    discount_type    VARCHAR(16)   NOT NULL,
    percentage       NUMERIC(5,2),
    amount           NUMERIC(14,2) NOT NULL,
    reason           VARCHAR(500)  NOT NULL,
    approved_by      UUID REFERENCES users (id) ON DELETE SET NULL,
    applied_at       TIMESTAMPTZ   NOT NULL DEFAULT now(),
    reversed_at      TIMESTAMPTZ,
    reversed_by      UUID REFERENCES users (id) ON DELETE SET NULL,
    reversal_reason  VARCHAR(500),

    CONSTRAINT invoice_discounts_type_check CHECK (discount_type IN ('fixed', 'percentage', 'scholarship', 'waiver', 'concession')),
    CONSTRAINT invoice_discounts_percentage CHECK ((discount_type = 'percentage') = (percentage IS NOT NULL) AND (percentage IS NULL OR (percentage > 0 AND percentage <= 100))),
    CONSTRAINT invoice_discounts_amount_positive CHECK (amount > 0),
    CONSTRAINT invoice_discounts_reason_present CHECK (btrim(reason) <> ''),
    CONSTRAINT invoice_discounts_reversal CHECK ((reversed_at IS NULL) = (reversal_reason IS NULL))
);
CREATE INDEX IF NOT EXISTS invoice_discounts_invoice_idx ON invoice_discounts (invoice_id);
CREATE INDEX IF NOT EXISTS invoice_discounts_student_idx ON invoice_discounts (student_id, applied_at);

-- ---- payments ----

CREATE TABLE IF NOT EXISTS payments (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_number    VARCHAR(24)   NOT NULL,
    receipt_number    VARCHAR(24)   NOT NULL,
    student_id        UUID          NOT NULL REFERENCES students (id) ON DELETE RESTRICT,
    payment_date      DATE          NOT NULL,
    method            VARCHAR(16)   NOT NULL,
    account_id        UUID          NOT NULL REFERENCES financial_accounts (id) ON DELETE RESTRICT,
    amount            NUMERIC(14,2) NOT NULL,
    reference         VARCHAR(80),
    status            VARCHAR(20)   NOT NULL,
    refunded_total    NUMERIC(14,2) NOT NULL DEFAULT 0,
    -- Client-generated per submission: a repeated submission never records twice.
    idempotency_key   UUID          NOT NULL,
    remarks           VARCHAR(500),
    verified_at       TIMESTAMPTZ,
    verified_by       UUID REFERENCES users (id) ON DELETE SET NULL,
    cleared_at        TIMESTAMPTZ,
    bounced_at        TIMESTAMPTZ,
    reversed_at       TIMESTAMPTZ,
    status_reason     VARCHAR(500),
    recorded_by       UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT payments_number_key UNIQUE (payment_number),
    CONSTRAINT payments_receipt_key UNIQUE (receipt_number),
    CONSTRAINT payments_idempotency_key UNIQUE (idempotency_key),
    CONSTRAINT payments_method_check CHECK (method IN ('cash', 'bank_transfer', 'cheque', 'bkash_manual', 'nagad_manual', 'rocket_manual', 'other')),
    CONSTRAINT payments_status_check CHECK (status IN ('completed', 'pending_clearance', 'bounced', 'partially_refunded', 'refunded', 'reversed')),
    CONSTRAINT payments_amount_positive CHECK (amount > 0),
    CONSTRAINT payments_refunded_range CHECK (refunded_total >= 0 AND refunded_total <= amount),
    -- Only cheques wait for clearance or bounce.
    CONSTRAINT payments_cheque_states CHECK (status NOT IN ('pending_clearance', 'bounced') OR method = 'cheque'),
    CONSTRAINT payments_reference_present CHECK (reference IS NULL OR btrim(reference) <> '')
);
-- A transaction reference is recorded once per method (bounced and reversed ones excepted).
CREATE UNIQUE INDEX IF NOT EXISTS payments_reference_key ON payments (method, lower(reference))
    WHERE reference IS NOT NULL AND status NOT IN ('bounced', 'reversed');
CREATE INDEX IF NOT EXISTS payments_student_idx ON payments (student_id, payment_date);
CREATE INDEX IF NOT EXISTS payments_date_idx ON payments (payment_date, status);

CREATE TABLE IF NOT EXISTS payment_allocations (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_id  UUID          NOT NULL REFERENCES payments (id) ON DELETE RESTRICT,
    invoice_id  UUID          NOT NULL REFERENCES invoices (id) ON DELETE RESTRICT,
    amount      NUMERIC(14,2) NOT NULL,
    refunded    NUMERIC(14,2) NOT NULL DEFAULT 0,

    CONSTRAINT payment_allocations_once UNIQUE (payment_id, invoice_id),
    CONSTRAINT payment_allocations_amount_positive CHECK (amount > 0),
    CONSTRAINT payment_allocations_refunded_range CHECK (refunded >= 0 AND refunded <= amount)
);
CREATE INDEX IF NOT EXISTS payment_allocations_invoice_idx ON payment_allocations (invoice_id);

-- Allocations always add up exactly to the payment (checked at commit).
CREATE OR REPLACE FUNCTION payment_allocations_total_check() RETURNS trigger AS $$
DECLARE
    pid   UUID;
    total NUMERIC(14,2);
    amt   NUMERIC(14,2);
BEGIN
    pid := NEW.payment_id;
    SELECT amount INTO amt FROM payments WHERE id = pid;
    SELECT COALESCE(sum(amount), 0) INTO total FROM payment_allocations WHERE payment_id = pid;
    IF total <> amt THEN
        RAISE EXCEPTION 'allocations of payment % add up to %, not %', pid, total, amt
            USING ERRCODE = 'check_violation', CONSTRAINT = 'payment_allocations_total';
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE CONSTRAINT TRIGGER payment_allocations_total_check
    AFTER INSERT ON payment_allocations DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION payment_allocations_total_check();

CREATE TABLE IF NOT EXISTS payment_refunds (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    refund_number  VARCHAR(24)   NOT NULL,
    payment_id     UUID          NOT NULL REFERENCES payments (id) ON DELETE RESTRICT,
    -- refund: money returned; reversal: an incorrectly recorded payment undone.
    kind           VARCHAR(16)   NOT NULL,
    amount         NUMERIC(14,2) NOT NULL,
    reason         VARCHAR(500)  NOT NULL,
    method         VARCHAR(16)   NOT NULL,
    account_id     UUID          NOT NULL REFERENCES financial_accounts (id) ON DELETE RESTRICT,
    refund_date    DATE          NOT NULL,
    processed_by   UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT payment_refunds_number_key UNIQUE (refund_number),
    CONSTRAINT payment_refunds_kind_check CHECK (kind IN ('refund', 'reversal')),
    CONSTRAINT payment_refunds_amount_positive CHECK (amount > 0),
    CONSTRAINT payment_refunds_reason_present CHECK (btrim(reason) <> ''),
    CONSTRAINT payment_refunds_method_check CHECK (method IN ('cash', 'bank_transfer', 'cheque', 'bkash_manual', 'nagad_manual', 'rocket_manual', 'other'))
);
CREATE INDEX IF NOT EXISTS payment_refunds_payment_idx ON payment_refunds (payment_id);
CREATE INDEX IF NOT EXISTS payment_refunds_date_idx ON payment_refunds (refund_date);

CREATE TABLE IF NOT EXISTS refund_allocations (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    refund_id      UUID          NOT NULL REFERENCES payment_refunds (id) ON DELETE RESTRICT,
    allocation_id  UUID          NOT NULL REFERENCES payment_allocations (id) ON DELETE RESTRICT,
    invoice_id     UUID          NOT NULL REFERENCES invoices (id) ON DELETE RESTRICT,
    amount         NUMERIC(14,2) NOT NULL,

    CONSTRAINT refund_allocations_once UNIQUE (refund_id, allocation_id),
    CONSTRAINT refund_allocations_amount_positive CHECK (amount > 0)
);

-- ---- expenses ----

CREATE TABLE IF NOT EXISTS expense_categories (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name         VARCHAR(80)  NOT NULL,
    description  VARCHAR(300),
    status       VARCHAR(16)  NOT NULL DEFAULT 'active',
    created_by   UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT expense_categories_name_present CHECK (btrim(name) <> ''),
    CONSTRAINT expense_categories_status_check CHECK (status IN ('active', 'inactive'))
);
CREATE UNIQUE INDEX IF NOT EXISTS expense_categories_name_key ON expense_categories (lower(name));

CREATE TABLE IF NOT EXISTS expenses (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    expense_number   VARCHAR(24)   NOT NULL,
    category_id      UUID          NOT NULL REFERENCES expense_categories (id) ON DELETE RESTRICT,
    description      VARCHAR(300)  NOT NULL,
    amount           NUMERIC(14,2) NOT NULL,
    expense_date     DATE          NOT NULL,
    account_id       UUID          NOT NULL REFERENCES financial_accounts (id) ON DELETE RESTRICT,
    paid_to          VARCHAR(120),
    method           VARCHAR(16)   NOT NULL,
    reference        VARCHAR(80),
    remarks          VARCHAR(500),
    status           VARCHAR(16)   NOT NULL DEFAULT 'draft',
    idempotency_key  UUID          NOT NULL,
    recorded_at      TIMESTAMPTZ,
    recorded_by      UUID REFERENCES users (id) ON DELETE SET NULL,
    reversed_at      TIMESTAMPTZ,
    reversed_by      UUID REFERENCES users (id) ON DELETE SET NULL,
    reversal_reason  VARCHAR(500),
    version          INTEGER       NOT NULL DEFAULT 1,
    created_by       UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_by       UUID REFERENCES users (id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ   NOT NULL DEFAULT now(),

    CONSTRAINT expenses_number_key UNIQUE (expense_number),
    CONSTRAINT expenses_idempotency_key UNIQUE (idempotency_key),
    CONSTRAINT expenses_description_present CHECK (btrim(description) <> ''),
    CONSTRAINT expenses_amount_positive CHECK (amount > 0),
    CONSTRAINT expenses_method_check CHECK (method IN ('cash', 'bank_transfer', 'cheque', 'bkash_manual', 'nagad_manual', 'rocket_manual', 'other')),
    CONSTRAINT expenses_status_check CHECK (status IN ('draft', 'recorded', 'reversed')),
    CONSTRAINT expenses_recorded_stamp CHECK ((status = 'draft') = (recorded_at IS NULL)),
    CONSTRAINT expenses_reversed_stamp CHECK ((status = 'reversed') = (reversed_at IS NOT NULL AND reversal_reason IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS expenses_date_idx ON expenses (expense_date, status);
CREATE INDEX IF NOT EXISTS expenses_category_idx ON expenses (category_id);
CREATE INDEX IF NOT EXISTS expenses_account_idx ON expenses (account_id);

-- ---- history guards ----

-- Ledger entries, invoice items and allocations are permanent.
CREATE OR REPLACE FUNCTION finance_append_only() RETURNS trigger AS $$
DECLARE
    changed boolean := false;
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION '% rows are permanent', TG_TABLE_NAME USING ERRCODE = 'check_violation', CONSTRAINT = 'finance_history_kept';
    END IF;
    -- One branch per table: plpgsql resolves every NEW/OLD field in an expression.
    IF TG_TABLE_NAME = 'invoice_items' THEN
        changed := (NEW.amount, NEW.invoice_id, NEW.fee_category_id, NEW.billing_ref, NEW.category_name, NEW.description)
                   IS DISTINCT FROM (OLD.amount, OLD.invoice_id, OLD.fee_category_id, OLD.billing_ref, OLD.category_name, OLD.description);
    ELSIF TG_TABLE_NAME = 'payment_allocations' THEN
        changed := (NEW.amount, NEW.payment_id, NEW.invoice_id) IS DISTINCT FROM (OLD.amount, OLD.payment_id, OLD.invoice_id);
    ELSE
        changed := true; -- finance_transactions, payment_refunds, refund_allocations
    END IF;
    IF changed THEN
        RAISE EXCEPTION '% rows can''t be changed', TG_TABLE_NAME USING ERRCODE = 'check_violation', CONSTRAINT = 'finance_history_kept';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER finance_transactions_append_only BEFORE UPDATE OR DELETE ON finance_transactions FOR EACH ROW EXECUTE FUNCTION finance_append_only();
CREATE TRIGGER invoice_items_append_only BEFORE UPDATE OR DELETE ON invoice_items FOR EACH ROW EXECUTE FUNCTION finance_append_only();
CREATE TRIGGER payment_allocations_append_only BEFORE UPDATE OR DELETE ON payment_allocations FOR EACH ROW EXECUTE FUNCTION finance_append_only();
CREATE TRIGGER payment_refunds_append_only BEFORE UPDATE OR DELETE ON payment_refunds FOR EACH ROW EXECUTE FUNCTION finance_append_only();
CREATE TRIGGER refund_allocations_append_only BEFORE UPDATE OR DELETE ON refund_allocations FOR EACH ROW EXECUTE FUNCTION finance_append_only();

-- Invoices, payments and discounts are never deleted; their identity and
-- amounts never change (only balances, statuses and stamps move).
CREATE OR REPLACE FUNCTION finance_documents_guard() RETURNS trigger AS $$
DECLARE
    changed boolean := false;
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION '% rows are permanent', TG_TABLE_NAME USING ERRCODE = 'check_violation', CONSTRAINT = 'finance_history_kept';
    END IF;
    -- Each table's fields are read in its own branch: plpgsql resolves every
    -- NEW/OLD field in an expression, so one combined condition fails.
    IF TG_TABLE_NAME = 'invoices' THEN
        changed := (NEW.invoice_number, NEW.student_id, NEW.enrollment_id, NEW.subtotal, NEW.issue_date, NEW.fee_structure_id, NEW.billing_period_key)
                   IS DISTINCT FROM (OLD.invoice_number, OLD.student_id, OLD.enrollment_id, OLD.subtotal, OLD.issue_date, OLD.fee_structure_id, OLD.billing_period_key)
                   OR OLD.status = 'cancelled';
    ELSIF TG_TABLE_NAME = 'payments' THEN
        changed := (NEW.payment_number, NEW.receipt_number, NEW.student_id, NEW.amount, NEW.method, NEW.account_id, NEW.payment_date)
                   IS DISTINCT FROM (OLD.payment_number, OLD.receipt_number, OLD.student_id, OLD.amount, OLD.method, OLD.account_id, OLD.payment_date);
    ELSIF TG_TABLE_NAME = 'invoice_discounts' THEN
        changed := (NEW.amount, NEW.invoice_id, NEW.discount_type, NEW.reason) IS DISTINCT FROM (OLD.amount, OLD.invoice_id, OLD.discount_type, OLD.reason)
                   OR OLD.reversed_at IS NOT NULL;
    END IF;
    IF changed THEN
        RAISE EXCEPTION '% history can''t be changed', TG_TABLE_NAME USING ERRCODE = 'check_violation', CONSTRAINT = 'finance_history_kept';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER invoices_guard BEFORE UPDATE OR DELETE ON invoices FOR EACH ROW EXECUTE FUNCTION finance_documents_guard();
CREATE TRIGGER payments_guard BEFORE UPDATE OR DELETE ON payments FOR EACH ROW EXECUTE FUNCTION finance_documents_guard();
CREATE TRIGGER invoice_discounts_guard BEFORE UPDATE OR DELETE ON invoice_discounts FOR EACH ROW EXECUTE FUNCTION finance_documents_guard();

-- Recorded expenses can only be reversed; drafts can still be edited or deleted.
CREATE OR REPLACE FUNCTION expenses_guard() RETURNS trigger AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'recorded expenses are permanent' USING ERRCODE = 'check_violation', CONSTRAINT = 'finance_history_kept';
        END IF;
        RETURN OLD;
    END IF;
    IF OLD.status = 'reversed'
       OR (OLD.status = 'recorded' AND (NEW.status <> 'reversed'
           OR (NEW.amount, NEW.account_id, NEW.category_id, NEW.expense_date, NEW.description, NEW.method)
              IS DISTINCT FROM (OLD.amount, OLD.account_id, OLD.category_id, OLD.expense_date, OLD.description, OLD.method))) THEN
        RAISE EXCEPTION 'recorded expenses can only be reversed' USING ERRCODE = 'check_violation', CONSTRAINT = 'finance_history_kept';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER expenses_guard BEFORE UPDATE OR DELETE ON expenses FOR EACH ROW EXECUTE FUNCTION expenses_guard();
