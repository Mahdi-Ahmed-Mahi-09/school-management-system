package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// cents reads a NUMERIC as hundredths.
func cents(col string) string { return "(" + col + " * 100)::bigint" }

const accountSelect = `
	SELECT a.id, a.name, a.account_type, a.reference, (a.opening_balance * 100)::bigint,
	       (COALESCE((SELECT sum(t.amount) FROM finance_transactions t WHERE t.account_id = a.id AND t.direction = 'in'), 0) * 100)::bigint,
	       (COALESCE((SELECT sum(t.amount) FROM finance_transactions t WHERE t.account_id = a.id AND t.direction = 'out'), 0) * 100)::bigint,
	       (SELECT count(*) FROM finance_transactions t WHERE t.account_id = a.id),
	       a.status, a.created_at, a.updated_at
	FROM financial_accounts a`

const invoiceSelect = `
	SELECT i.id, i.invoice_number, s.id, s.admission_number, s.full_name, s.status, i.enrollment_id,
	       y.id, y.name, c.id, c.name, sec.id, sec.name, i.roll_number,
	       f.id, f.name, f.code, f.revision, i.billing_period_key, i.billing_period_label, i.issue_date, i.due_date,
	       (i.subtotal * 100)::bigint, (i.discount_total * 100)::bigint, (i.paid_total * 100)::bigint, (i.pending_total * 100)::bigint,
	       i.status, i.notes, i.cancel_reason, i.cancelled_at, i.version, i.created_by, cu.first_name || ' ' || cu.last_name, i.created_at
	FROM invoices i
	JOIN students s ON s.id = i.student_id
	JOIN academic_years y ON y.id = i.academic_year_id
	JOIN classes c ON c.id = i.class_id
	JOIN sections sec ON sec.id = i.section_id
	JOIN fee_structures f ON f.id = i.fee_structure_id
	LEFT JOIN users cu ON cu.id = i.created_by`

const paymentSelect = `
	SELECT p.id, p.payment_number, p.receipt_number, s.id, s.admission_number, s.full_name, s.status, p.payment_date, p.method,
	       a.id, a.name, a.account_type, (p.amount * 100)::bigint, (p.refunded_total * 100)::bigint, p.reference, p.status, p.remarks,
	       p.verified_at, p.verified_by, vu.first_name || ' ' || vu.last_name, p.cleared_at, p.bounced_at, p.reversed_at, p.status_reason,
	       p.recorded_by, ru.first_name || ' ' || ru.last_name, p.created_at
	FROM payments p
	JOIN students s ON s.id = p.student_id
	JOIN financial_accounts a ON a.id = p.account_id
	LEFT JOIN users vu ON vu.id = p.verified_by
	LEFT JOIN users ru ON ru.id = p.recorded_by`

const refundSelect = `
	SELECT r.id, r.refund_number, p.id, p.payment_number, p.receipt_number, s.id, s.admission_number, s.full_name, s.status,
	       r.kind, (r.amount * 100)::bigint, r.reason, r.method, a.id, a.name, a.account_type, r.refund_date,
	       r.processed_by, pu.first_name || ' ' || pu.last_name, r.created_at
	FROM payment_refunds r
	JOIN payments p ON p.id = r.payment_id
	JOIN students s ON s.id = p.student_id
	JOIN financial_accounts a ON a.id = r.account_id
	LEFT JOIN users pu ON pu.id = r.processed_by`

const expenseSelect = `
	SELECT e.id, e.expense_number, k.id, k.name, e.description, (e.amount * 100)::bigint, e.expense_date, a.id, a.name, a.account_type,
	       e.paid_to, e.method, e.reference, e.remarks, e.status, e.recorded_at, e.recorded_by, ru.first_name || ' ' || ru.last_name,
	       e.reversed_at, e.reversed_by, vu.first_name || ' ' || vu.last_name, e.reversal_reason, e.version,
	       e.created_by, cu.first_name || ' ' || cu.last_name, e.created_at, e.updated_at
	FROM expenses e
	JOIN expense_categories k ON k.id = e.category_id
	JOIN financial_accounts a ON a.id = e.account_id
	LEFT JOIN users ru ON ru.id = e.recorded_by
	LEFT JOIN users vu ON vu.id = e.reversed_by
	LEFT JOIN users cu ON cu.id = e.created_by`

const transactionSelect = `
	SELECT t.id, t.transaction_number, t.transaction_date, t.transaction_type, t.direction, a.id, a.name, a.account_type,
	       (t.amount * 100)::bigint, t.reference_type, t.reference_id, t.description, t.created_by, cu.first_name || ' ' || cu.last_name, t.created_at
	FROM finance_transactions t
	JOIN financial_accounts a ON a.id = t.account_id
	LEFT JOIN users cu ON cu.id = t.created_by`

// PostgresFinanceRepository implements FinanceRepository using pgx.
type PostgresFinanceRepository struct {
	db *pgxpool.Pool
}

// NewPostgresFinanceRepository creates a finance repository.
func NewPostgresFinanceRepository(db *pgxpool.Pool) *PostgresFinanceRepository {
	return &PostgresFinanceRepository{db: db}
}

func mapFinanceError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "financial_accounts_name_key":
			return ErrAccountNameTaken
		case pgErr.Code == "23505" && pgErr.ConstraintName == "expense_categories_name_key":
			return ErrExpenseCategoryNameTaken
		case pgErr.Code == "23505" && pgErr.ConstraintName == "invoice_items_one_charge":
			return ErrDuplicateCharge
		case pgErr.Code == "23505" && pgErr.ConstraintName == "payments_reference_key":
			return ErrDuplicateReference
		case pgErr.Code == "23514" && pgErr.ConstraintName == "finance_history_kept":
			return ErrFinanceHistory
		case pgErr.Code == "23514" && pgErr.ConstraintName == "payment_allocations_total":
			return ErrAllocationTotal
		case pgErr.Code == "23505", pgErr.Code == "23503", pgErr.Code == "23514":
			return ErrFinanceConflict
		}
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ---- scanners ----

func scanAccount(row pgx.Row) (*models.FinancialAccount, error) {
	var (
		a                models.FinancialAccount
		typ, status      string
		opening, in, out int64
	)
	if err := row.Scan(&a.ID, &a.Name, &typ, &a.Reference, &opening, &in, &out, &a.Transactions, &status, &a.CreatedAt, &a.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	a.Type, a.Status = models.AccountType(typ), models.Status(status)
	a.OpeningBalance, a.TotalIn, a.TotalOut = models.Money(opening), models.Money(in), models.Money(out)
	a.Balance = a.OpeningBalance + a.TotalIn - a.TotalOut
	return &a, nil
}

func scanInvoice(row pgx.Row) (*models.Invoice, error) {
	var (
		i                        models.Invoice
		sStatus, status          string
		issue, due               time.Time
		sub, disc, paid, pending int64
		crBy                     *uuid.UUID
		crName                   *string
	)
	err := row.Scan(&i.ID, &i.Number, &i.Student.ID, &i.Student.AdmissionNumber, &i.Student.FullName, &sStatus, &i.EnrollmentID,
		&i.AcademicYear.ID, &i.AcademicYear.Name, &i.Class.ID, &i.Class.Name, &i.Section.ID, &i.Section.Name, &i.RollNumber,
		&i.FeeStructure.ID, &i.FeeStructure.Name, &i.FeeStructure.Code, &i.FeeStructure.Revision, &i.PeriodKey, &i.PeriodLabel, &issue, &due,
		&sub, &disc, &paid, &pending, &status, &i.Notes, &i.CancelReason, &i.CancelledAt, &i.Version, &crBy, &crName, &i.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	i.Student.Status, i.Status = models.Status(sStatus), models.InvoiceStatus(status)
	i.IssueDate, i.DueDate = issue.Format(models.DateLayout), due.Format(models.DateLayout)
	i.Subtotal, i.DiscountTotal, i.PaidTotal, i.PendingTotal = models.Money(sub), models.Money(disc), models.Money(paid), models.Money(pending)
	i.NetPayable = i.Subtotal - i.DiscountTotal
	if i.Status != models.InvoiceCancelled {
		i.Outstanding = i.NetPayable - i.PaidTotal
	}
	i.CreatedBy = actorRef(crBy, crName)
	return &i, nil
}

func scanPayment(row pgx.Row) (*models.Payment, error) {
	var (
		p                              models.Payment
		sStatus, method, aType, status string
		date                           time.Time
		amount, refunded               int64
		vBy, rBy                       *uuid.UUID
		vName, rName                   *string
	)
	err := row.Scan(&p.ID, &p.Number, &p.ReceiptNumber, &p.Student.ID, &p.Student.AdmissionNumber, &p.Student.FullName, &sStatus, &date, &method,
		&p.Account.ID, &p.Account.Name, &aType, &amount, &refunded, &p.Reference, &status, &p.Remarks,
		&p.VerifiedAt, &vBy, &vName, &p.ClearedAt, &p.BouncedAt, &p.ReversedAt, &p.StatusReason, &rBy, &rName, &p.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	p.Student.Status, p.Method, p.Account.Type, p.Status = models.Status(sStatus), models.PaymentMethod(method), models.AccountType(aType), models.PaymentStatus(status)
	p.PaymentDate = date.Format(models.DateLayout)
	p.Amount, p.RefundedTotal = models.Money(amount), models.Money(refunded)
	switch p.Status {
	case models.PaymentBounced, models.PaymentPendingClearance:
		p.NetAmount = 0
	default:
		p.NetAmount = p.Amount - p.RefundedTotal
	}
	p.VerifiedBy, p.RecordedBy = actorRef(vBy, vName), actorRef(rBy, rName)
	p.Allocations = []models.PaymentAllocation{}
	return &p, nil
}

func scanRefund(row pgx.Row) (*models.Refund, error) {
	var (
		r                      models.Refund
		sStatus, method, aType string
		amount                 int64
		date                   time.Time
		pBy                    *uuid.UUID
		pName                  *string
	)
	err := row.Scan(&r.ID, &r.Number, &r.PaymentID, &r.PaymentNumber, &r.ReceiptNumber, &r.Student.ID, &r.Student.AdmissionNumber, &r.Student.FullName, &sStatus,
		&r.Kind, &amount, &r.Reason, &method, &r.Account.ID, &r.Account.Name, &aType, &date, &pBy, &pName, &r.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	r.Student.Status, r.Method, r.Account.Type = models.Status(sStatus), models.PaymentMethod(method), models.AccountType(aType)
	r.Amount, r.RefundDate, r.ProcessedBy = models.Money(amount), date.Format(models.DateLayout), actorRef(pBy, pName)
	r.Allocations = []models.RefundAllocation{}
	return &r, nil
}

func scanExpense(row pgx.Row) (*models.Expense, error) {
	var (
		e                     models.Expense
		aType, method, status string
		amount                int64
		date                  time.Time
		rBy, vBy, cBy         *uuid.UUID
		rName, vName, cName   *string
	)
	err := row.Scan(&e.ID, &e.Number, &e.Category.ID, &e.Category.Name, &e.Description, &amount, &date, &e.Account.ID, &e.Account.Name, &aType,
		&e.PaidTo, &method, &e.Reference, &e.Remarks, &status, &e.RecordedAt, &rBy, &rName, &e.ReversedAt, &vBy, &vName, &e.ReversalReason, &e.Version,
		&cBy, &cName, &e.CreatedAt, &e.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	e.Account.Type, e.Method, e.Status = models.AccountType(aType), models.PaymentMethod(method), models.ExpenseStatus(status)
	e.Amount, e.ExpenseDate = models.Money(amount), date.Format(models.DateLayout)
	e.RecordedBy, e.ReversedBy, e.CreatedBy = actorRef(rBy, rName), actorRef(vBy, vName), actorRef(cBy, cName)
	return &e, nil
}

func scanTransaction(row pgx.Row) (*models.FinanceTransaction, error) {
	var (
		t      models.FinanceTransaction
		aType  string
		date   time.Time
		amount int64
		cBy    *uuid.UUID
		cName  *string
	)
	if err := row.Scan(&t.ID, &t.Number, &date, &t.Type, &t.Direction, &t.Account.ID, &t.Account.Name, &aType, &amount,
		&t.ReferenceType, &t.ReferenceID, &t.Description, &cBy, &cName, &t.CreatedAt); err != nil {
		return nil, err
	}
	t.Account.Type, t.Date, t.Amount, t.CreatedBy = models.AccountType(aType), date.Format(models.DateLayout), models.Money(amount), actorRef(cBy, cName)
	return &t, nil
}

func collect[T any](rows pgx.Rows, scan func(pgx.Row) (*T, error)) ([]T, error) {
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func readAllocations(ctx context.Context, q attendanceQuerier, paymentIDs []uuid.UUID) (map[uuid.UUID][]models.PaymentAllocation, error) {
	out := map[uuid.UUID][]models.PaymentAllocation{}
	if len(paymentIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
		SELECT pa.id, pa.payment_id, pa.invoice_id, i.invoice_number, i.billing_period_label, (pa.amount * 100)::bigint, (pa.refunded * 100)::bigint,
		       CASE WHEN i.status = 'cancelled' THEN 0 ELSE ((i.subtotal - i.discount_total - i.paid_total) * 100)::bigint END, i.status
		FROM payment_allocations pa JOIN invoices i ON i.id = pa.invoice_id
		WHERE pa.payment_id = ANY($1) ORDER BY i.due_date, i.invoice_number`, paymentIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			a                 models.PaymentAllocation
			amount, ref, out2 int64
			status            string
		)
		if err := rows.Scan(&a.ID, &a.PaymentID, &a.InvoiceID, &a.InvoiceNumber, &a.PeriodLabel, &amount, &ref, &out2, &status); err != nil {
			return nil, err
		}
		a.Amount, a.Refunded, a.InvoiceOutstanding, a.InvoiceStatus = models.Money(amount), models.Money(ref), models.Money(out2), models.InvoiceStatus(status)
		out[a.PaymentID] = append(out[a.PaymentID], a)
	}
	return out, rows.Err()
}

func readRefundAllocations(ctx context.Context, q attendanceQuerier, refunds []models.Refund) error {
	if len(refunds) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(refunds))
	idx := map[uuid.UUID]int{}
	for i := range refunds {
		ids[i] = refunds[i].ID
		idx[refunds[i].ID] = i
	}
	rows, err := q.Query(ctx, `
		SELECT ra.refund_id, ra.invoice_id, i.invoice_number, (ra.amount * 100)::bigint
		FROM refund_allocations ra JOIN invoices i ON i.id = ra.invoice_id WHERE ra.refund_id = ANY($1) ORDER BY i.invoice_number`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			rid    uuid.UUID
			a      models.RefundAllocation
			amount int64
		)
		if err := rows.Scan(&rid, &a.InvoiceID, &a.InvoiceNumber, &amount); err != nil {
			return err
		}
		a.Amount = models.Money(amount)
		refunds[idx[rid]].Allocations = append(refunds[idx[rid]].Allocations, a)
	}
	return rows.Err()
}

func withAllocations(ctx context.Context, q attendanceQuerier, list []models.Payment) error {
	ids := make([]uuid.UUID, len(list))
	for i := range list {
		ids[i] = list[i].ID
	}
	al, err := readAllocations(ctx, q, ids)
	if err != nil {
		return err
	}
	for i := range list {
		if a := al[list[i].ID]; a != nil {
			list[i].Allocations = a
		}
	}
	return nil
}

// whereBuilder assembles numbered SQL conditions.
type whereBuilder struct {
	conds []string
	args  []any
}

func (w *whereBuilder) add(cond string, v any) {
	w.args = append(w.args, v)
	w.conds = append(w.conds, fmt.Sprintf(cond, len(w.args)))
}

func (w *whereBuilder) raw(cond string) { w.conds = append(w.conds, cond) }

func (w *whereBuilder) sql() string {
	if len(w.conds) == 0 {
		return " WHERE TRUE"
	}
	return " WHERE " + strings.Join(w.conds, " AND ")
}

func (w *whereBuilder) page(size, page int) string {
	w.args = append(w.args, size, (page-1)*size)
	return fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(w.args)-1, len(w.args))
}

// ---- transactions ----

type pgFinanceTx struct {
	tx pgx.Tx
}

// InTx runs fn in one database transaction.
func (r *PostgresFinanceRepository) InTx(ctx context.Context, fn func(tx FinanceTx) error) error {
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := fn(&pgFinanceTx{tx: tx}); err != nil {
			return err
		}
		// Check deferred constraints (allocation totals) before commit.
		_, err := tx.Exec(ctx, `SET CONSTRAINTS ALL IMMEDIATE`)
		return err
	})
	if err != nil {
		return mapFinanceError(err)
	}
	return nil
}

var numberSequences = map[string]string{
	NumberInvoice: "finance_invoice_number_seq", NumberPayment: "finance_payment_number_seq", NumberReceipt: "finance_receipt_number_seq",
	NumberRefund: "finance_refund_number_seq", NumberExpense: "finance_expense_number_seq", NumberTransaction: "finance_transaction_number_seq",
}

func (t *pgFinanceTx) NextNumber(ctx context.Context, kind string, date time.Time) (string, error) {
	seq, ok := numberSequences[kind]
	if !ok {
		return "", fmt.Errorf("unknown number kind %q", kind)
	}
	var n int64
	if err := t.tx.QueryRow(ctx, `SELECT nextval('`+seq+`')`).Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-%d-%06d", kind, date.Year(), n), nil
}

func (t *pgFinanceTx) LockAccount(ctx context.Context, id uuid.UUID) (*models.FinancialAccount, error) {
	if _, err := t.tx.Exec(ctx, `SELECT 1 FROM financial_accounts WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}
	return scanAccount(t.tx.QueryRow(ctx, accountSelect+` WHERE a.id = $1`, id))
}

func (t *pgFinanceTx) InsertTransaction(ctx context.Context, n NewTransaction) error {
	number, err := t.NextNumber(ctx, NumberTransaction, n.Date)
	if err != nil {
		return err
	}
	direction := "in"
	if n.Type == models.TxnRefund || n.Type == models.TxnPaymentReversal || n.Type == models.TxnExpense {
		direction = "out"
	}
	desc := n.Description
	if len(desc) > 255 {
		desc = desc[:252] + "..."
	}
	_, err = t.tx.Exec(ctx, `
		INSERT INTO finance_transactions (transaction_number, transaction_date, transaction_type, direction, account_id, amount, reference_type, reference_id, description, created_by)
		VALUES ($1, $2, $3, $4, $5, $6`+money+`, $7, $8, $9, $10)`,
		number, n.Date, n.Type, direction, n.AccountID, int64(n.Amount), n.ReferenceType, n.ReferenceID, desc, n.ActorID)
	return err
}

func (t *pgFinanceTx) CreateAccount(ctx context.Context, f AccountFields, opening models.Money, actorID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := t.tx.QueryRow(ctx, `INSERT INTO financial_accounts (name, account_type, reference, opening_balance, created_by, updated_by)
		VALUES ($1, $2, $3, $4`+money+`, $5, $5) RETURNING id`, f.Name, string(f.Type), f.Reference, int64(opening), actorID).Scan(&id)
	return id, err
}

func (t *pgFinanceTx) UpdateAccount(ctx context.Context, id uuid.UUID, f AccountFields, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `UPDATE financial_accounts SET name = $2, account_type = $3, reference = $4, updated_by = $5, updated_at = now() WHERE id = $1`,
		id, f.Name, string(f.Type), f.Reference, actorID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (t *pgFinanceTx) SetAccountStatus(ctx context.Context, id uuid.UUID, st models.Status, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `UPDATE financial_accounts SET status = $2, updated_by = $3, updated_at = now() WHERE id = $1`, id, string(st), actorID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func (t *pgFinanceTx) SaveExpenseCategory(ctx context.Context, id *uuid.UUID, name string, description *string, status models.Status, actorID uuid.UUID) (uuid.UUID, error) {
	if id == nil {
		var nid uuid.UUID
		err := t.tx.QueryRow(ctx, `INSERT INTO expense_categories (name, description, status, created_by) VALUES ($1, $2, $3, $4) RETURNING id`,
			name, description, string(status), actorID).Scan(&nid)
		return nid, err
	}
	tag, err := t.tx.Exec(ctx, `UPDATE expense_categories SET name = $2, description = $3, status = $4, updated_at = now() WHERE id = $1`, *id, name, description, string(status))
	if err == nil && tag.RowsAffected() == 0 {
		return uuid.Nil, ErrNotFound
	}
	return *id, err
}

func (t *pgFinanceTx) LockExpense(ctx context.Context, id uuid.UUID) (*models.Expense, error) {
	if _, err := t.tx.Exec(ctx, `SELECT 1 FROM expenses WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}
	return scanExpense(t.tx.QueryRow(ctx, expenseSelect+` WHERE e.id = $1`, id))
}

func (t *pgFinanceTx) ExpenseByKey(ctx context.Context, key uuid.UUID) (*models.Expense, error) {
	e, err := scanExpense(t.tx.QueryRow(ctx, expenseSelect+` WHERE e.idempotency_key = $1`, key))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return e, err
}

func (t *pgFinanceTx) InsertExpense(ctx context.Context, number string, f ExpenseFields, key uuid.UUID, actorID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := t.tx.QueryRow(ctx, `
		INSERT INTO expenses (expense_number, category_id, description, amount, expense_date, account_id, paid_to, method, reference, remarks, idempotency_key, created_by, updated_by)
		VALUES ($1, $2, $3, $4`+money+`, $5, $6, $7, $8, $9, $10, $11, $12, $12) RETURNING id`,
		number, f.CategoryID, f.Description, int64(f.Amount), f.ExpenseDate, f.AccountID, f.PaidTo, string(f.Method), f.Reference, f.Remarks, key, actorID).Scan(&id)
	return id, err
}

func (t *pgFinanceTx) UpdateExpense(ctx context.Context, id uuid.UUID, version int, f ExpenseFields, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE expenses SET category_id = $3, description = $4, amount = $5`+money+`, expense_date = $6, account_id = $7, paid_to = $8, method = $9,
		       reference = $10, remarks = $11, version = version + 1, updated_by = $12, updated_at = now()
		WHERE id = $1 AND version = $2 AND status = 'draft'`,
		id, version, f.CategoryID, f.Description, int64(f.Amount), f.ExpenseDate, f.AccountID, f.PaidTo, string(f.Method), f.Reference, f.Remarks, actorID)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrFinanceConflict
	}
	return err
}

func (t *pgFinanceTx) RecordExpense(ctx context.Context, id uuid.UUID, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `UPDATE expenses SET status = 'recorded', recorded_at = now(), recorded_by = $2, version = version + 1, updated_by = $2, updated_at = now()
		WHERE id = $1 AND status = 'draft'`, id, actorID)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrFinanceConflict
	}
	return err
}

func (t *pgFinanceTx) ReverseExpense(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `UPDATE expenses SET status = 'reversed', reversed_at = now(), reversed_by = $2, reversal_reason = $3, version = version + 1, updated_by = $2, updated_at = now()
		WHERE id = $1 AND status = 'recorded'`, id, actorID, reason)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrFinanceConflict
	}
	return err
}

func (t *pgFinanceTx) DeleteExpense(ctx context.Context, id uuid.UUID) error {
	_, err := t.tx.Exec(ctx, `DELETE FROM expenses WHERE id = $1 AND status = 'draft'`, id)
	return err
}

func (t *pgFinanceTx) LockScope(ctx context.Context, yearID, classID uuid.UUID) error {
	_, err := t.tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('classora:invoices:' || $1 || ':' || $2, 0))`, yearID.String(), classID.String())
	return err
}

func (t *pgFinanceTx) BillingContext(ctx context.Context, yearID, classID uuid.UUID, sectionID *uuid.UUID, enrollmentIDs []uuid.UUID) (*BillingContext, error) {
	bc := &BillingContext{Others: map[uuid.UUID]string{}, Billed: map[string]string{}, Structures: []PublishedStructure{}, Eligible: []BillingEnrollment{}}
	y, err := financeYear(ctx, t.tx, yearID)
	if err != nil {
		return nil, err
	}
	bc.Year = y
	var c models.NamedRef
	if err := t.tx.QueryRow(ctx, `SELECT id, name FROM classes WHERE id = $1`, classID).Scan(&c.ID, &c.Name); err == nil {
		bc.Class = &c
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if sectionID != nil {
		var s models.NamedRef
		err := t.tx.QueryRow(ctx, `SELECT id, name FROM sections WHERE id = $1 AND class_id = $2 AND academic_year_id = $3`, *sectionID, classID, yearID).Scan(&s.ID, &s.Name)
		if err == nil {
			bc.Section = &s
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	if bc.Year == nil || bc.Class == nil {
		return bc, nil
	}
	rows, err := t.tx.Query(ctx, `
		SELECT e.id, s.id, s.admission_number, s.full_name, s.status, e.roll_number, sec.id, sec.name, e.status
		FROM student_enrollments e
		JOIN sections sec ON sec.id = e.section_id
		JOIN students s ON s.id = e.student_id
		WHERE e.academic_year_id = $1 AND sec.class_id = $2 AND ($3::uuid IS NULL OR e.section_id = $3)
		ORDER BY lower(sec.name), e.roll_number`, yearID, classID, sectionID)
	if err != nil {
		return nil, err
	}
	wanted := map[uuid.UUID]bool{}
	for _, id := range enrollmentIDs {
		wanted[id] = true
	}
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var (
			b       BillingEnrollment
			sStatus string
		)
		if err := rows.Scan(&b.EnrollmentID, &b.Student.ID, &b.Student.AdmissionNumber, &b.Student.FullName, &sStatus, &b.RollNumber, &b.SectionID, &b.SectionName, &b.Status); err != nil {
			rows.Close()
			return nil, err
		}
		b.Student.Status = models.Status(sStatus)
		if len(wanted) > 0 && !wanted[b.EnrollmentID] {
			continue
		}
		seen[b.EnrollmentID] = true
		switch {
		case b.Status != "enrolled":
			bc.Others[b.EnrollmentID] = fmt.Sprintf("%s's enrollment is %s.", b.Student.FullName, b.Status)
		case b.Student.Status != models.StatusActive:
			bc.Others[b.EnrollmentID] = b.Student.FullName + "'s student record is inactive."
		default:
			bc.Eligible = append(bc.Eligible, b)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for id := range wanted {
		if !seen[id] {
			bc.Others[id] = "That enrollment isn't in this class and academic year (or section)."
		}
	}
	srows, err := t.tx.Query(ctx, feeStructureSelect+` WHERE f.academic_year_id = $1 AND f.class_id = $2 AND f.status = 'published'`+feeStructureOrder, yearID, classID)
	if err != nil {
		return nil, err
	}
	structures, err := collect(srows, scanFeeStructure)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(structures))
	for i := range structures {
		ids[i] = structures[i].ID
	}
	items, err := readFeeItems(ctx, t.tx, ids)
	if err != nil {
		return nil, err
	}
	for _, s := range structures {
		bc.Structures = append(bc.Structures, PublishedStructure{Structure: s, Items: items[s.ID]})
	}
	eids := make([]uuid.UUID, len(bc.Eligible))
	for i := range bc.Eligible {
		eids[i] = bc.Eligible[i].EnrollmentID
	}
	brows, err := t.tx.Query(ctx, `
		SELECT ii.enrollment_id, ii.fee_category_id, ii.billing_ref, i.invoice_number
		FROM invoice_items ii JOIN invoices i ON i.id = ii.invoice_id
		WHERE ii.active AND ii.enrollment_id = ANY($1)`, eids)
	if err != nil {
		return nil, err
	}
	defer brows.Close()
	for brows.Next() {
		var (
			eid, cid    uuid.UUID
			ref, number string
		)
		if err := brows.Scan(&eid, &cid, &ref, &number); err != nil {
			return nil, err
		}
		bc.Billed[ChargeKey(eid, cid, ref)] = number
	}
	return bc, brows.Err()
}

func (t *pgFinanceTx) EnrollmentScope(ctx context.Context, enrollmentID uuid.UUID) (uuid.UUID, uuid.UUID, error) {
	var yearID, classID uuid.UUID
	err := t.tx.QueryRow(ctx, `SELECT e.academic_year_id, sec.class_id FROM student_enrollments e JOIN sections sec ON sec.id = e.section_id WHERE e.id = $1`, enrollmentID).
		Scan(&yearID, &classID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, uuid.Nil, ErrNotFound
	}
	return yearID, classID, err
}

// ChargeKey identifies a charge for duplicate checks.
func ChargeKey(enrollmentID, categoryID uuid.UUID, ref string) string {
	return enrollmentID.String() + "|" + categoryID.String() + "|" + ref
}

func (t *pgFinanceTx) InsertInvoice(ctx context.Context, n NewInvoice) (uuid.UUID, error) {
	var sub models.Money
	for _, it := range n.Items {
		sub += it.Amount
	}
	var id uuid.UUID
	err := t.tx.QueryRow(ctx, `
		INSERT INTO invoices (invoice_number, enrollment_id, student_id, academic_year_id, class_id, section_id, roll_number, fee_structure_id,
		                      billing_period_key, billing_period_label, issue_date, due_date, subtotal, notes, generation_id, created_by, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13`+money+`, $14, $15, $16, $16) RETURNING id`,
		n.Number, n.EnrollmentID, n.StudentID, n.AcademicYearID, n.ClassID, n.SectionID, n.RollNumber, n.StructureID,
		n.PeriodKey, n.PeriodLabel, n.IssueDate, n.DueDate, int64(sub), n.Notes, n.GenerationID, n.ActorID).Scan(&id)
	if err != nil {
		return uuid.Nil, err
	}
	for i, it := range n.Items {
		if _, err := t.tx.Exec(ctx, `
			INSERT INTO invoice_items (invoice_id, enrollment_id, fee_structure_item_id, fee_category_id, installment_id, category_name, category_code,
			                           billing_frequency, description, billing_ref, amount, display_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11`+money+`, $12)`,
			id, n.EnrollmentID, it.FeeStructureItemID, it.CategoryID, it.InstallmentID, it.CategoryName, it.CategoryCode,
			string(it.Frequency), it.Description, it.BillingRef, int64(it.Amount), i+1); err != nil {
			return uuid.Nil, err
		}
	}
	return id, nil
}

func (t *pgFinanceTx) LockInvoices(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.Invoice, error) {
	sorted := append([]uuid.UUID{}, ids...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].String() < sorted[j].String() })
	if _, err := t.tx.Exec(ctx, `SELECT 1 FROM (SELECT id FROM invoices WHERE id = ANY($1) ORDER BY id FOR UPDATE) x`, sorted); err != nil {
		return nil, err
	}
	rows, err := t.tx.Query(ctx, invoiceSelect+` WHERE i.id = ANY($1)`, sorted)
	if err != nil {
		return nil, err
	}
	list, err := collect(rows, scanInvoice)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]*models.Invoice{}
	for i := range list {
		out[list[i].ID] = &list[i]
	}
	return out, nil
}

func (t *pgFinanceTx) AdjustInvoice(ctx context.Context, id uuid.UUID, paid, pending, discount models.Money, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE invoices SET paid_total = paid_total + $2`+money+`, pending_total = pending_total + $3`+money+`, discount_total = discount_total + $4`+money+`,
		       status = finance_invoice_status(subtotal, discount_total + $4`+money+`, paid_total + $2`+money+`),
		       version = version + 1, updated_by = $5, updated_at = now()
		WHERE id = $1 AND status <> 'cancelled'`, id, int64(paid), int64(pending), int64(discount), actorID)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrFinanceConflict
	}
	return err
}

func (t *pgFinanceTx) CancelInvoice(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE invoices SET status = 'cancelled', cancel_reason = $2, cancelled_at = now(), cancelled_by = $3, version = version + 1, updated_by = $3, updated_at = now()
		WHERE id = $1 AND status <> 'cancelled' AND paid_total = 0 AND pending_total = 0`, id, reason, actorID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrFinanceConflict
	}
	_, err = t.tx.Exec(ctx, `UPDATE invoice_items SET active = false WHERE invoice_id = $1`, id)
	return err
}

func (t *pgFinanceTx) InsertDiscount(ctx context.Context, d models.InvoiceDiscount, studentID uuid.UUID, actorID uuid.UUID) (uuid.UUID, error) {
	var pct *int64
	if d.Percentage != nil {
		v := int64(*d.Percentage)
		pct = &v
	}
	var id uuid.UUID
	err := t.tx.QueryRow(ctx, `INSERT INTO invoice_discounts (invoice_id, student_id, discount_type, percentage, amount, reason, approved_by)
		VALUES ($1, $2, $3, $4`+money+`, $5`+money+`, $6, $7) RETURNING id`,
		d.InvoiceID, studentID, string(d.Type), pct, int64(d.Amount), d.Reason, actorID).Scan(&id)
	return id, err
}

const discountSelect = `
	SELECT d.id, d.invoice_id, i.invoice_number, d.discount_type, (d.percentage * 100)::bigint, (d.amount * 100)::bigint, d.reason,
	       d.approved_by, au.first_name || ' ' || au.last_name, d.applied_at, d.reversed_at, d.reversed_by, ru.first_name || ' ' || ru.last_name, d.reversal_reason
	FROM invoice_discounts d
	JOIN invoices i ON i.id = d.invoice_id
	LEFT JOIN users au ON au.id = d.approved_by
	LEFT JOIN users ru ON ru.id = d.reversed_by`

func scanDiscount(row pgx.Row) (*models.InvoiceDiscount, error) {
	var (
		d            models.InvoiceDiscount
		typ          string
		pct          *int64
		amount       int64
		aBy, rBy     *uuid.UUID
		aName, rName *string
	)
	if err := row.Scan(&d.ID, &d.InvoiceID, &d.InvoiceNumber, &typ, &pct, &amount, &d.Reason, &aBy, &aName, &d.AppliedAt, &d.ReversedAt, &rBy, &rName, &d.ReversalReason); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	d.Type, d.Amount = models.DiscountType(typ), models.Money(amount)
	if pct != nil {
		p := models.Percent(*pct)
		d.Percentage = &p
	}
	d.ApprovedBy, d.ReversedBy = actorRef(aBy, aName), actorRef(rBy, rName)
	return &d, nil
}

func (t *pgFinanceTx) LockDiscount(ctx context.Context, id uuid.UUID) (*models.InvoiceDiscount, error) {
	if _, err := t.tx.Exec(ctx, `SELECT 1 FROM invoice_discounts WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}
	return scanDiscount(t.tx.QueryRow(ctx, discountSelect+` WHERE d.id = $1`, id))
}

func (t *pgFinanceTx) ReverseDiscount(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `UPDATE invoice_discounts SET reversed_at = now(), reversed_by = $2, reversal_reason = $3 WHERE id = $1 AND reversed_at IS NULL`, id, actorID, reason)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrFinanceConflict
	}
	return err
}

func (t *pgFinanceTx) PaymentByKey(ctx context.Context, key uuid.UUID) (*models.Payment, error) {
	p, err := scanPayment(t.tx.QueryRow(ctx, paymentSelect+` WHERE p.idempotency_key = $1`, key))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return p, err
}

func (t *pgFinanceTx) InsertPayment(ctx context.Context, p NewPayment) (uuid.UUID, error) {
	var id uuid.UUID
	err := t.tx.QueryRow(ctx, `
		INSERT INTO payments (payment_number, receipt_number, student_id, payment_date, method, account_id, amount, reference, status,
		                      idempotency_key, remarks, verified_at, verified_by, recorded_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7`+money+`, $8, $9, $10, $11, CASE WHEN $12 THEN now() END, CASE WHEN $12 THEN $13::uuid END, $13) RETURNING id`,
		p.Number, p.Receipt, p.StudentID, p.PaymentDate, string(p.Method), p.AccountID, int64(p.Amount), p.Reference, string(p.Status),
		p.IdempotencyKey, p.Remarks, p.Verified, p.ActorID).Scan(&id)
	if err != nil {
		return uuid.Nil, err
	}
	keys := make([]uuid.UUID, 0, len(p.Allocations))
	for k := range p.Allocations {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
	for _, inv := range keys {
		if _, err := t.tx.Exec(ctx, `INSERT INTO payment_allocations (payment_id, invoice_id, amount) VALUES ($1, $2, $3`+money+`)`, id, inv, int64(p.Allocations[inv])); err != nil {
			return uuid.Nil, err
		}
	}
	return id, nil
}

func (t *pgFinanceTx) LockPayment(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	if _, err := t.tx.Exec(ctx, `SELECT 1 FROM payments WHERE id = $1 FOR UPDATE`, id); err != nil {
		return nil, err
	}
	p, err := scanPayment(t.tx.QueryRow(ctx, paymentSelect+` WHERE p.id = $1`, id))
	if err != nil {
		return nil, err
	}
	list := []models.Payment{*p}
	if err := withAllocations(ctx, t.tx, list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (t *pgFinanceTx) SetPaymentStatus(ctx context.Context, id uuid.UUID, st models.PaymentStatus, reason *string, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `
		UPDATE payments SET
		       cleared_at  = CASE WHEN status = 'pending_clearance' AND $2 = 'completed' THEN now() ELSE cleared_at END,
		       verified_at = CASE WHEN status = 'pending_clearance' AND $2 = 'completed' THEN now() ELSE verified_at END,
		       verified_by = CASE WHEN status = 'pending_clearance' AND $2 = 'completed' THEN $4 ELSE verified_by END,
		       bounced_at  = CASE WHEN $2 = 'bounced' THEN now() ELSE bounced_at END,
		       reversed_at = CASE WHEN $2 = 'reversed' THEN now() ELSE reversed_at END,
		       status = $2, status_reason = COALESCE($3, status_reason), updated_at = now()
		WHERE id = $1`, id, string(st), reason, actorID)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrFinanceConflict
	}
	return err
}

func (t *pgFinanceTx) VerifyPayment(ctx context.Context, id uuid.UUID, actorID uuid.UUID) error {
	tag, err := t.tx.Exec(ctx, `UPDATE payments SET verified_at = now(), verified_by = $2, updated_at = now() WHERE id = $1 AND verified_at IS NULL`, id, actorID)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrFinanceConflict
	}
	return err
}

func (t *pgFinanceTx) InsertRefund(ctx context.Context, r NewRefund) (uuid.UUID, error) {
	var id uuid.UUID
	err := t.tx.QueryRow(ctx, `
		INSERT INTO payment_refunds (refund_number, payment_id, kind, amount, reason, method, account_id, refund_date, processed_by)
		VALUES ($1, $2, $3, $4`+money+`, $5, $6, $7, $8, $9) RETURNING id`,
		r.Number, r.PaymentID, r.Kind, int64(r.Amount), r.Reason, string(r.Method), r.AccountID, r.RefundDate, r.ActorID).Scan(&id)
	if err != nil {
		return uuid.Nil, err
	}
	var total models.Money
	for allocID, amt := range r.Allocations {
		total += amt
		if _, err := t.tx.Exec(ctx, `
			INSERT INTO refund_allocations (refund_id, allocation_id, invoice_id, amount)
			SELECT $1, pa.id, pa.invoice_id, $3`+money+` FROM payment_allocations pa WHERE pa.id = $2 AND pa.payment_id = $4`,
			id, allocID, int64(amt), r.PaymentID); err != nil {
			return uuid.Nil, err
		}
		tag, err := t.tx.Exec(ctx, `UPDATE payment_allocations SET refunded = refunded + $2`+money+` WHERE id = $1 AND payment_id = $3`, allocID, int64(amt), r.PaymentID)
		if err != nil {
			return uuid.Nil, err
		}
		if tag.RowsAffected() != 1 {
			return uuid.Nil, ErrFinanceConflict
		}
	}
	if total != r.Amount {
		return uuid.Nil, ErrFinanceConflict
	}
	_, err = t.tx.Exec(ctx, `UPDATE payments SET refunded_total = refunded_total + $2`+money+`, updated_at = now() WHERE id = $1`, r.PaymentID, int64(r.Amount))
	return id, err
}

// ---- reads ----

// Accounts lists financial accounts with balances.
func (r *PostgresFinanceRepository) Accounts(ctx context.Context) ([]models.FinancialAccount, error) {
	rows, err := r.db.Query(ctx, accountSelect+` ORDER BY a.status, lower(a.name)`)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanAccount)
}

// Account reads one account.
func (r *PostgresFinanceRepository) Account(ctx context.Context, id uuid.UUID) (*models.FinancialAccount, error) {
	return scanAccount(r.db.QueryRow(ctx, accountSelect+` WHERE a.id = $1`, id))
}

// ExpenseCategories lists expense categories with usage.
func (r *PostgresFinanceRepository) ExpenseCategories(ctx context.Context) ([]models.ExpenseCategory, error) {
	rows, err := r.db.Query(ctx, `SELECT k.id, k.name, k.description, k.status, (SELECT count(*) FROM expenses e WHERE e.category_id = k.id), k.created_at
		FROM expense_categories k ORDER BY k.status, lower(k.name)`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row pgx.Row) (*models.ExpenseCategory, error) {
		var (
			k      models.ExpenseCategory
			status string
		)
		if err := row.Scan(&k.ID, &k.Name, &k.Description, &status, &k.Expenses, &k.CreatedAt); err != nil {
			return nil, err
		}
		k.Status = models.Status(status)
		return &k, nil
	})
}

// Expenses lists expenses with the total of the filtered (non-draft, non-reversed) amounts.
func (r *PostgresFinanceRepository) Expenses(ctx context.Context, f ExpenseFilter) ([]models.Expense, int, models.Money, error) {
	w := &whereBuilder{}
	if f.CategoryID != nil {
		w.add("e.category_id = $%d", *f.CategoryID)
	}
	if f.AccountID != nil {
		w.add("e.account_id = $%d", *f.AccountID)
	}
	if f.Status != nil {
		w.add("e.status = $%d", string(*f.Status))
	}
	if f.From != nil {
		w.add("e.expense_date >= $%d", *f.From)
	}
	if f.To != nil {
		w.add("e.expense_date <= $%d", *f.To)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		w.add("(e.expense_number ILIKE $%[1]d OR e.description ILIKE $%[1]d OR e.paid_to ILIKE $%[1]d OR e.reference ILIKE $%[1]d)", "%"+escapeLike(s)+"%")
	}
	cond := w.sql()
	var (
		total int
		sum   int64
	)
	if err := r.db.QueryRow(ctx, `SELECT count(*), (COALESCE(sum(e.amount) FILTER (WHERE e.status = 'recorded'), 0) * 100)::bigint FROM expenses e`+cond, w.args...).Scan(&total, &sum); err != nil {
		return nil, 0, 0, err
	}
	rows, err := r.db.Query(ctx, expenseSelect+cond+` ORDER BY e.expense_date DESC, e.created_at DESC`+w.page(f.PageSize, f.Page), w.args...)
	if err != nil {
		return nil, 0, 0, err
	}
	list, err := collect(rows, scanExpense)
	return list, total, models.Money(sum), err
}

// Expense reads one expense.
func (r *PostgresFinanceRepository) Expense(ctx context.Context, id uuid.UUID) (*models.Expense, error) {
	return scanExpense(r.db.QueryRow(ctx, expenseSelect+` WHERE e.id = $1`, id))
}

// Transactions lists ledger entries.
func (r *PostgresFinanceRepository) Transactions(ctx context.Context, f TransactionFilter) ([]models.FinanceTransaction, int, error) {
	w := &whereBuilder{}
	if f.AccountID != nil {
		w.add("t.account_id = $%d", *f.AccountID)
	}
	if f.From != nil {
		w.add("t.transaction_date >= $%d", *f.From)
	}
	if f.To != nil {
		w.add("t.transaction_date <= $%d", *f.To)
	}
	cond := w.sql()
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM finance_transactions t`+cond, w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, transactionSelect+cond+` ORDER BY t.transaction_date DESC, t.created_at DESC`+w.page(f.PageSize, f.Page), w.args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := collect(rows, scanTransaction)
	return list, total, err
}

func invoiceWhere(f InvoiceFilter) *whereBuilder {
	w := &whereBuilder{}
	if f.AcademicYearID != nil {
		w.add("i.academic_year_id = $%d", *f.AcademicYearID)
	}
	if f.ClassID != nil {
		w.add("i.class_id = $%d", *f.ClassID)
	}
	if f.SectionID != nil {
		w.add("i.section_id = $%d", *f.SectionID)
	}
	if f.StudentID != nil {
		w.add("i.student_id = $%d", *f.StudentID)
	}
	if f.CategoryID != nil {
		w.add("EXISTS (SELECT 1 FROM invoice_items ii WHERE ii.invoice_id = i.id AND ii.fee_category_id = $%d)", *f.CategoryID)
	}
	if f.PeriodKey != "" {
		w.add("i.billing_period_key = $%d", f.PeriodKey)
	}
	if f.IssueFrom != nil {
		w.add("i.issue_date >= $%d", *f.IssueFrom)
	}
	if f.IssueTo != nil {
		w.add("i.issue_date <= $%d", *f.IssueTo)
	}
	if f.DueFrom != nil {
		w.add("i.due_date >= $%d", *f.DueFrom)
	}
	if f.DueTo != nil {
		w.add("i.due_date <= $%d", *f.DueTo)
	}
	if f.OpenOnly {
		w.raw("i.status IN ('unpaid', 'partially_paid')")
	}
	if f.Status != nil {
		if *f.Status == models.InvoiceOverdue {
			w.add("i.status IN ('unpaid', 'partially_paid') AND i.due_date < $%d", f.Today)
		} else {
			w.add("i.status = $%d", string(*f.Status))
		}
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		w.add("(i.invoice_number ILIKE $%[1]d OR s.full_name ILIKE $%[1]d OR s.admission_number ILIKE $%[1]d)", "%"+escapeLike(s)+"%")
	}
	return w
}

// Invoices lists invoices.
func (r *PostgresFinanceRepository) Invoices(ctx context.Context, f InvoiceFilter) ([]models.Invoice, int, error) {
	w := invoiceWhere(f)
	cond := w.sql()
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM invoices i JOIN students s ON s.id = i.student_id`+cond, w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, invoiceSelect+cond+` ORDER BY i.issue_date DESC, i.invoice_number DESC`+w.page(f.PageSize, f.Page), w.args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := collect(rows, scanInvoice)
	return list, total, err
}

// InvoiceStats counts invoices matching a filter (status filter ignored).
func (r *PostgresFinanceRepository) InvoiceStats(ctx context.Context, f InvoiceFilter) (*InvoiceStats, error) {
	f.Status = nil
	w := invoiceWhere(f)
	w.args = append(w.args, f.Today)
	today := fmt.Sprintf("$%d", len(w.args))
	st := &InvoiceStats{}
	var net, paid, out, overdue int64
	err := r.db.QueryRow(ctx, `
		SELECT count(*), count(*) FILTER (WHERE i.status = 'unpaid'), count(*) FILTER (WHERE i.status = 'partially_paid'),
		       count(*) FILTER (WHERE i.status = 'paid'), count(*) FILTER (WHERE i.status = 'cancelled'),
		       count(*) FILTER (WHERE i.status IN ('unpaid', 'partially_paid') AND i.due_date < `+today+`),
		       (COALESCE(sum(i.subtotal - i.discount_total) FILTER (WHERE i.status <> 'cancelled'), 0) * 100)::bigint,
		       (COALESCE(sum(i.paid_total) FILTER (WHERE i.status <> 'cancelled'), 0) * 100)::bigint,
		       (COALESCE(sum(i.subtotal - i.discount_total - i.paid_total) FILTER (WHERE i.status <> 'cancelled'), 0) * 100)::bigint,
		       (COALESCE(sum(i.subtotal - i.discount_total - i.paid_total) FILTER (WHERE i.status IN ('unpaid', 'partially_paid') AND i.due_date < `+today+`), 0) * 100)::bigint
		FROM invoices i JOIN students s ON s.id = i.student_id`+w.sql(), w.args...).
		Scan(&st.Total, &st.Unpaid, &st.PartiallyPaid, &st.Paid, &st.Cancelled, &st.Overdue, &net, &paid, &out, &overdue)
	if err != nil {
		return nil, err
	}
	st.NetPayable, st.Collected, st.Outstanding, st.OverdueAmount = models.Money(net), models.Money(paid), models.Money(out), models.Money(overdue)
	return st, nil
}

// Invoice reads one invoice.
func (r *PostgresFinanceRepository) Invoice(ctx context.Context, id uuid.UUID) (*models.Invoice, error) {
	return scanInvoice(r.db.QueryRow(ctx, invoiceSelect+` WHERE i.id = $1`, id))
}

// InvoiceItems lists an invoice's charges.
func (r *PostgresFinanceRepository) InvoiceItems(ctx context.Context, invoiceID uuid.UUID) ([]models.InvoiceItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, fee_structure_item_id, fee_category_id, category_name, category_code, billing_frequency, installment_id, description, billing_ref,
		       (amount * 100)::bigint, active
		FROM invoice_items WHERE invoice_id = $1 ORDER BY display_order`, invoiceID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row pgx.Row) (*models.InvoiceItem, error) {
		var (
			it     models.InvoiceItem
			freq   string
			amount int64
		)
		if err := row.Scan(&it.ID, &it.FeeStructureItemID, &it.CategoryID, &it.CategoryName, &it.CategoryCode, &freq, &it.InstallmentID, &it.Description,
			&it.BillingRef, &amount, &it.Active); err != nil {
			return nil, err
		}
		it.Frequency, it.Amount = models.BillingFrequency(freq), models.Money(amount)
		return &it, nil
	})
}

// Discounts lists discounts of an invoice or a student.
func (r *PostgresFinanceRepository) Discounts(ctx context.Context, invoiceID, studentID *uuid.UUID) ([]models.InvoiceDiscount, error) {
	rows, err := r.db.Query(ctx, discountSelect+` WHERE ($1::uuid IS NULL OR d.invoice_id = $1) AND ($2::uuid IS NULL OR d.student_id = $2) ORDER BY d.applied_at`, invoiceID, studentID)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanDiscount)
}

// InvoicePayments lists the payments applied to an invoice.
func (r *PostgresFinanceRepository) InvoicePayments(ctx context.Context, invoiceID uuid.UUID) ([]InvoicePayment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT p.id, p.payment_number, p.receipt_number, p.payment_date, p.method, p.status, (pa.amount * 100)::bigint, (pa.refunded * 100)::bigint
		FROM payment_allocations pa JOIN payments p ON p.id = pa.payment_id WHERE pa.invoice_id = $1 ORDER BY p.payment_date, p.created_at`, invoiceID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row pgx.Row) (*InvoicePayment, error) {
		var (
			p                InvoicePayment
			date             time.Time
			method, status   string
			amount, refunded int64
		)
		if err := row.Scan(&p.PaymentID, &p.PaymentNumber, &p.ReceiptNumber, &date, &method, &status, &amount, &refunded); err != nil {
			return nil, err
		}
		p.PaymentDate, p.Method, p.Status = date.Format(models.DateLayout), models.PaymentMethod(method), models.PaymentStatus(status)
		p.Amount, p.Refunded = models.Money(amount), models.Money(refunded)
		return &p, nil
	})
}

// Payments lists payments with their allocations.
func (r *PostgresFinanceRepository) Payments(ctx context.Context, f PaymentFilter) ([]models.Payment, int, error) {
	w := &whereBuilder{}
	if f.StudentID != nil {
		w.add("p.student_id = $%d", *f.StudentID)
	}
	if f.AccountID != nil {
		w.add("p.account_id = $%d", *f.AccountID)
	}
	if f.Method != nil {
		w.add("p.method = $%d", string(*f.Method))
	}
	if f.Status != nil {
		w.add("p.status = $%d", string(*f.Status))
	}
	if f.From != nil {
		w.add("p.payment_date >= $%d", *f.From)
	}
	if f.To != nil {
		w.add("p.payment_date <= $%d", *f.To)
	}
	if f.Unverified {
		w.raw("p.verified_at IS NULL AND p.status IN ('completed', 'partially_refunded')")
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		w.add("(p.payment_number ILIKE $%[1]d OR p.receipt_number ILIKE $%[1]d OR p.reference ILIKE $%[1]d OR s.full_name ILIKE $%[1]d OR s.admission_number ILIKE $%[1]d)", "%"+escapeLike(s)+"%")
	}
	cond := w.sql()
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM payments p JOIN students s ON s.id = p.student_id`+cond, w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, paymentSelect+cond+` ORDER BY p.payment_date DESC, p.created_at DESC`+w.page(f.PageSize, f.Page), w.args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := collect(rows, scanPayment)
	if err != nil {
		return nil, 0, err
	}
	return list, total, withAllocations(ctx, r.db, list)
}

// Payment reads one payment with its allocations.
func (r *PostgresFinanceRepository) Payment(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	p, err := scanPayment(r.db.QueryRow(ctx, paymentSelect+` WHERE p.id = $1`, id))
	if err != nil {
		return nil, err
	}
	list := []models.Payment{*p}
	if err := withAllocations(ctx, r.db, list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

// PaymentByReceipt reads a payment by its receipt number.
func (r *PostgresFinanceRepository) PaymentByReceipt(ctx context.Context, receipt string) (*models.Payment, error) {
	var id uuid.UUID
	if err := r.db.QueryRow(ctx, `SELECT id FROM payments WHERE receipt_number = upper($1)`, strings.TrimSpace(receipt)).Scan(&id); err != nil {
		return nil, mapFinanceError(err)
	}
	return r.Payment(ctx, id)
}

// Refunds lists refunds and reversals.
func (r *PostgresFinanceRepository) Refunds(ctx context.Context, f RefundFilter) ([]models.Refund, int, error) {
	w := &whereBuilder{}
	if f.Kind != "" {
		w.add("r.kind = $%d", f.Kind)
	}
	if f.From != nil {
		w.add("r.refund_date >= $%d", *f.From)
	}
	if f.To != nil {
		w.add("r.refund_date <= $%d", *f.To)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		w.add("(r.refund_number ILIKE $%[1]d OR p.payment_number ILIKE $%[1]d OR p.receipt_number ILIKE $%[1]d OR s.full_name ILIKE $%[1]d OR s.admission_number ILIKE $%[1]d)", "%"+escapeLike(s)+"%")
	}
	cond := w.sql()
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM payment_refunds r JOIN payments p ON p.id = r.payment_id JOIN students s ON s.id = p.student_id`+cond, w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, refundSelect+cond+` ORDER BY r.refund_date DESC, r.created_at DESC`+w.page(f.PageSize, f.Page), w.args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := collect(rows, scanRefund)
	if err != nil {
		return nil, 0, err
	}
	return list, total, readRefundAllocations(ctx, r.db, list)
}

// PaymentRefunds lists a payment's refunds and reversals.
func (r *PostgresFinanceRepository) PaymentRefunds(ctx context.Context, paymentID uuid.UUID) ([]models.Refund, error) {
	rows, err := r.db.Query(ctx, refundSelect+` WHERE r.payment_id = $1 ORDER BY r.created_at`, paymentID)
	if err != nil {
		return nil, err
	}
	list, err := collect(rows, scanRefund)
	if err != nil {
		return nil, err
	}
	return list, readRefundAllocations(ctx, r.db, list)
}

// FinanceStudent reads a student with their latest placement.
func (r *PostgresFinanceRepository) FinanceStudent(ctx context.Context, id uuid.UUID) (*StudentFinanceInfo, error) {
	info := &StudentFinanceInfo{}
	var status string
	if err := r.db.QueryRow(ctx, `SELECT id, admission_number, full_name, status FROM students WHERE id = $1`, id).
		Scan(&info.Student.ID, &info.Student.AdmissionNumber, &info.Student.FullName, &status); err != nil {
		return nil, mapFinanceError(err)
	}
	info.Student.Status = models.Status(status)
	var (
		eid     uuid.UUID
		y, c, s models.NamedRef
		roll    int
	)
	err := r.db.QueryRow(ctx, `
		SELECT e.id, y.id, y.name, c.id, c.name, sec.id, sec.name, e.roll_number
		FROM student_enrollments e JOIN academic_years y ON y.id = e.academic_year_id JOIN sections sec ON sec.id = e.section_id JOIN classes c ON c.id = sec.class_id
		WHERE e.student_id = $1 ORDER BY y.start_date DESC LIMIT 1`, id).Scan(&eid, &y.ID, &y.Name, &c.ID, &c.Name, &s.ID, &s.Name, &roll)
	switch {
	case err == nil:
		info.EnrollmentID, info.AcademicYear, info.Class, info.Section, info.RollNumber = &eid, &y, &c, &s, &roll
	case !errors.Is(err, pgx.ErrNoRows):
		return nil, err
	}
	return info, nil
}
