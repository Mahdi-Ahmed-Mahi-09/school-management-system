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

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// Cash figures come from the transaction ledger only: a payment counts when
// its money arrived (a cheque when it cleared), refunds and reversals when
// money went back. Invoices are charges, never cash.

func financeYear(ctx context.Context, q attendanceQuerier, id uuid.UUID) (*models.YearRef, error) {
	var (
		yID            uuid.UUID
		yName, yStatus string
		yCurrent       bool
		yStart, yEnd   time.Time
	)
	err := q.QueryRow(ctx, `SELECT id, name, status, is_current, start_date, end_date FROM academic_years WHERE id = $1`, id).
		Scan(&yID, &yName, &yStatus, &yCurrent, &yStart, &yEnd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	y := yearRef(yID, yName, yStatus, yCurrent, yStart, yEnd)
	return &y, nil
}

func money64(v int64) models.Money { return models.Money(v) }

// Ledger lists a student's charges, discounts, payments and refunds in date order with a running balance.
func (r *PostgresFinanceRepository) Ledger(ctx context.Context, studentID uuid.UUID, yearID *uuid.UUID, from, to *time.Time) ([]LedgerEntry, error) {
	rows, err := r.db.Query(ctx, `
		WITH inv AS (SELECT * FROM invoices WHERE student_id = $1 AND ($2::uuid IS NULL OR academic_year_id = $2))
		SELECT issue_date, created_at, 'invoice', invoice_number, NULL::text, NULL::text,
		       'Invoice: ' || billing_period_label, (subtotal * 100)::bigint, 0::bigint, 0::bigint
		FROM inv
		UNION ALL
		SELECT cancelled_at::date, cancelled_at, 'cancellation', invoice_number, NULL, NULL,
		       'Cancelled: ' || cancel_reason, (-(subtotal - discount_total) * 100)::bigint, 0, 0
		FROM inv WHERE status = 'cancelled'
		UNION ALL
		SELECT d.applied_at::date, d.applied_at, 'discount', inv.invoice_number, NULL, NULL,
		       initcap(d.discount_type) || ': ' || d.reason, 0, 0, (d.amount * 100)::bigint
		FROM invoice_discounts d JOIN inv ON inv.id = d.invoice_id
		UNION ALL
		SELECT d.reversed_at::date, d.reversed_at, 'discount_reversal', inv.invoice_number, NULL, NULL,
		       'Discount reversed: ' || d.reversal_reason, 0, 0, (-d.amount * 100)::bigint
		FROM invoice_discounts d JOIN inv ON inv.id = d.invoice_id WHERE d.reversed_at IS NOT NULL
		UNION ALL
		SELECT p.payment_date, p.created_at,
		       CASE WHEN p.status = 'pending_clearance' THEN 'cheque_pending' WHEN p.status = 'bounced' THEN 'cheque_bounced' ELSE 'payment' END,
		       inv.invoice_number, p.receipt_number, p.payment_number,
		       CASE WHEN p.status = 'pending_clearance' THEN 'Cheque awaiting clearance' WHEN p.status = 'bounced' THEN 'Cheque bounced'
		            ELSE 'Payment (' || replace(p.method, '_', ' ') || ')' END,
		       0, CASE WHEN p.status IN ('pending_clearance', 'bounced') THEN 0 ELSE (pa.amount * 100)::bigint END, 0
		FROM payment_allocations pa JOIN payments p ON p.id = pa.payment_id JOIN inv ON inv.id = pa.invoice_id
		UNION ALL
		SELECT f.refund_date, f.created_at, f.kind, inv.invoice_number, p.receipt_number, f.refund_number,
		       initcap(f.kind) || ': ' || f.reason, 0, (-ra.amount * 100)::bigint, 0
		FROM refund_allocations ra JOIN payment_refunds f ON f.id = ra.refund_id JOIN payments p ON p.id = f.payment_id JOIN inv ON inv.id = ra.invoice_id`,
		studentID, yearID)
	if err != nil {
		return nil, err
	}
	all, err := collect(rows, func(row pgx.Row) (*LedgerEntry, error) {
		var (
			e                     LedgerEntry
			d                     time.Time
			charge, pay, discount int64
		)
		if err := row.Scan(&d, &e.At, &e.Type, &e.InvoiceNumber, &e.ReceiptNumber, &e.Reference, &e.Description, &charge, &pay, &discount); err != nil {
			return nil, err
		}
		e.Date, e.Charge, e.Payment, e.Discount = d.Format(models.DateLayout), money64(charge), money64(pay), money64(discount)
		return &e, nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Date != all[j].Date {
			return all[i].Date < all[j].Date
		}
		return all[i].At.Before(all[j].At)
	})
	var balance models.Money
	out := []LedgerEntry{}
	var opening *LedgerEntry
	for _, e := range all {
		balance += e.Charge - e.Discount - e.Payment
		e.Balance = balance
		if from != nil && e.Date < from.Format(models.DateLayout) {
			opening = &LedgerEntry{Date: from.Format(models.DateLayout), Type: "opening", Description: "Balance brought forward", Balance: balance}
			continue
		}
		if to != nil && e.Date > to.Format(models.DateLayout) {
			continue
		}
		out = append(out, e)
	}
	if opening != nil {
		out = append([]LedgerEntry{*opening}, out...)
	}
	return out, nil
}

func dueWhere(f DueFilter) *whereBuilder {
	w := &whereBuilder{}
	w.raw("i.status IN ('unpaid', 'partially_paid')")
	if f.AcademicYearID != nil {
		w.add("i.academic_year_id = $%d", *f.AcademicYearID)
	}
	if f.ClassID != nil {
		w.add("i.class_id = $%d", *f.ClassID)
	}
	if f.SectionID != nil {
		w.add("i.section_id = $%d", *f.SectionID)
	}
	if f.DueBefore != nil {
		w.add("i.due_date <= $%d", *f.DueBefore)
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		w.add("(s.full_name ILIKE $%[1]d OR s.admission_number ILIKE $%[1]d)", "%"+escapeLike(s)+"%")
	}
	return w
}

// Dues lists students with outstanding balances, largest first.
func (r *PostgresFinanceRepository) Dues(ctx context.Context, f DueFilter) ([]StudentDue, int, error) {
	w := dueWhere(f)
	w.args = append(w.args, f.Today, f.OverdueOnly)
	today, overdueOnly := fmt.Sprintf("$%d", len(w.args)-1), fmt.Sprintf("$%d", len(w.args))
	base := `
		SELECT s.id, s.admission_number, s.full_name, s.status,
		       (array_agg(y.id ORDER BY i.issue_date DESC))[1], (array_agg(y.name ORDER BY i.issue_date DESC))[1],
		       (array_agg(c.id ORDER BY i.issue_date DESC))[1], (array_agg(c.name ORDER BY i.issue_date DESC))[1],
		       (array_agg(sec.id ORDER BY i.issue_date DESC))[1], (array_agg(sec.name ORDER BY i.issue_date DESC))[1],
		       (array_agg(i.roll_number ORDER BY i.issue_date DESC))[1],
		       count(*), (sum(i.subtotal - i.discount_total - i.paid_total) * 100)::bigint,
		       (COALESCE(sum(i.subtotal - i.discount_total - i.paid_total) FILTER (WHERE i.due_date < ` + today + `), 0) * 100)::bigint,
		       min(i.due_date)
		FROM invoices i
		JOIN students s ON s.id = i.student_id
		JOIN academic_years y ON y.id = i.academic_year_id
		JOIN classes c ON c.id = i.class_id
		JOIN sections sec ON sec.id = i.section_id` + w.sql() + `
		GROUP BY s.id
		HAVING sum(i.subtotal - i.discount_total - i.paid_total) > 0
		   AND (NOT ` + overdueOnly + ` OR sum(i.subtotal - i.discount_total - i.paid_total) FILTER (WHERE i.due_date < ` + today + `) > 0)`
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM (`+base+`) x`, w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx, base+` ORDER BY 13 DESC, lower(s.full_name)`+w.page(f.PageSize, f.Page), w.args...)
	if err != nil {
		return nil, 0, err
	}
	list, err := collect(rows, func(row pgx.Row) (*StudentDue, error) {
		var (
			d            StudentDue
			status       string
			out, overdue int64
			oldest       time.Time
		)
		if err := row.Scan(&d.Student.ID, &d.Student.AdmissionNumber, &d.Student.FullName, &status, &d.AcademicYear.ID, &d.AcademicYear.Name,
			&d.Class.ID, &d.Class.Name, &d.Section.ID, &d.Section.Name, &d.RollNumber, &d.Invoices, &out, &overdue, &oldest); err != nil {
			return nil, err
		}
		d.Student.Status, d.Outstanding, d.OverdueAmount, d.OldestDue = models.Status(status), money64(out), money64(overdue), oldest.Format(models.DateLayout)
		return &d, nil
	})
	return list, total, err
}

// DueSummary totals outstanding balances matching a filter.
func (r *PostgresFinanceRepository) DueSummary(ctx context.Context, f DueFilter) (*DueSummary, error) {
	w := dueWhere(f)
	w.args = append(w.args, f.Today)
	today := fmt.Sprintf("$%d", len(w.args))
	s := &DueSummary{}
	var out, overdue int64
	err := r.db.QueryRow(ctx, `
		SELECT (COALESCE(sum(i.subtotal - i.discount_total - i.paid_total), 0) * 100)::bigint,
		       (COALESCE(sum(i.subtotal - i.discount_total - i.paid_total) FILTER (WHERE i.due_date < `+today+`), 0) * 100)::bigint,
		       count(DISTINCT i.student_id), count(*) FILTER (WHERE i.status = 'unpaid'), count(*) FILTER (WHERE i.status = 'partially_paid'),
		       count(*) FILTER (WHERE i.due_date < `+today+`)
		FROM invoices i JOIN students s ON s.id = i.student_id`+w.sql(), w.args...).
		Scan(&out, &overdue, &s.Students, &s.Unpaid, &s.PartiallyPaid, &s.OverdueInvoice)
	if err != nil {
		return nil, err
	}
	s.Outstanding, s.OverdueAmount = money64(out), money64(overdue)
	return s, nil
}

// txnSums sums ledger amounts by type within dates.
func (r *PostgresFinanceRepository) txnSums(ctx context.Context, from, to time.Time, accountID *uuid.UUID) (map[string]models.Money, int, error) {
	rows, err := r.db.Query(ctx, `
		SELECT transaction_type, (sum(amount) * 100)::bigint, count(*) FROM finance_transactions
		WHERE transaction_date BETWEEN $1 AND $2 AND ($3::uuid IS NULL OR account_id = $3) GROUP BY transaction_type`, from, to, accountID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := map[string]models.Money{}
	count := 0
	for rows.Next() {
		var (
			typ string
			sum int64
			n   int
		)
		if err := rows.Scan(&typ, &sum, &n); err != nil {
			return nil, 0, err
		}
		out[typ] = money64(sum)
		count += n
	}
	return out, count, rows.Err()
}

func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// monthlyTxn returns one amount per month for some transaction types (in minus out).
func (r *PostgresFinanceRepository) monthlyTxn(ctx context.Context, from, to time.Time, plus, minus []string) ([]MonthMoney, error) {
	rows, err := r.db.Query(ctx, `
		SELECT to_char(m, 'YYYY-MM'),
		       ((COALESCE((SELECT sum(amount) FROM finance_transactions t WHERE date_trunc('month', t.transaction_date) = m AND t.transaction_type = ANY($3)), 0)
		       - COALESCE((SELECT sum(amount) FROM finance_transactions t WHERE date_trunc('month', t.transaction_date) = m AND t.transaction_type = ANY($4)), 0)) * 100)::bigint
		FROM generate_series($1::date, $2::date, interval '1 month') m ORDER BY m`, monthStart(from), monthStart(to), plus, minus)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row pgx.Row) (*MonthMoney, error) {
		var (
			m MonthMoney
			v int64
		)
		if err := row.Scan(&m.Month, &v); err != nil {
			return nil, err
		}
		m.Amount = money64(v)
		return &m, nil
	})
}

// Dashboard assembles the finance overview for today.
func (r *PostgresFinanceRepository) Dashboard(ctx context.Context, today time.Time) (*FinanceDashboard, error) {
	d := &FinanceDashboard{Today: today.Format(models.DateLayout)}
	var inv, out, overdue, pending int64
	if err := r.db.QueryRow(ctx, `
		SELECT (COALESCE(sum(subtotal - discount_total) FILTER (WHERE status <> 'cancelled'), 0) * 100)::bigint,
		       (COALESCE(sum(subtotal - discount_total - paid_total) FILTER (WHERE status IN ('unpaid', 'partially_paid')), 0) * 100)::bigint,
		       (COALESCE(sum(subtotal - discount_total - paid_total) FILTER (WHERE status IN ('unpaid', 'partially_paid') AND due_date < $1), 0) * 100)::bigint,
		       (COALESCE(sum(pending_total), 0) * 100)::bigint
		FROM invoices`, today).Scan(&inv, &out, &overdue, &pending); err != nil {
		return nil, err
	}
	d.Invoiced, d.Outstanding, d.Overdue, d.PendingCheques = money64(inv), money64(out), money64(overdue), money64(pending)
	day, _, err := r.txnSums(ctx, today, today, nil)
	if err != nil {
		return nil, err
	}
	d.CollectedToday = day[models.TxnPayment]
	month, _, err := r.txnSums(ctx, monthStart(today), today, nil)
	if err != nil {
		return nil, err
	}
	d.CollectedThisMonth = month[models.TxnPayment]
	d.RefundsThisMonth = month[models.TxnRefund] + month[models.TxnPaymentReversal]
	d.ExpensesThisMonth = month[models.TxnExpense] - month[models.TxnExpenseReversal]
	d.NetCashFlowMonth = d.CollectedThisMonth - d.RefundsThisMonth - d.ExpensesThisMonth
	start := monthStart(today).AddDate(0, -11, 0)
	if d.Collection, err = r.monthlyTxn(ctx, start, today, []string{models.TxnPayment}, []string{models.TxnRefund, models.TxnPaymentReversal}); err != nil {
		return nil, err
	}
	if d.Expenses, err = r.monthlyTxn(ctx, start, today, []string{models.TxnExpense}, []string{models.TxnExpenseReversal}); err != nil {
		return nil, err
	}
	cats, err := r.CategoryWise(ctx, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	d.ByCategory = []NamedMoney{}
	for _, c := range cats {
		if c.Collected > 0 {
			d.ByCategory = append(d.ByCategory, NamedMoney{Name: c.Category, Amount: c.Collected})
		}
	}
	if d.RecentPayments, _, err = r.Payments(ctx, PaymentFilter{Page: 1, PageSize: 6}); err != nil {
		return nil, err
	}
	if d.RecentExpenses, _, _, err = r.Expenses(ctx, ExpenseFilter{Page: 1, PageSize: 6}); err != nil {
		return nil, err
	}
	if d.RecentRefunds, _, err = r.Refunds(ctx, RefundFilter{Page: 1, PageSize: 6}); err != nil {
		return nil, err
	}
	if d.RecentInvoices, _, err = r.Invoices(ctx, InvoiceFilter{Page: 1, PageSize: 6}); err != nil {
		return nil, err
	}
	if d.Accounts, err = r.Accounts(ctx); err != nil {
		return nil, err
	}
	return d, nil
}

// FeeSummary is the admin dashboard's fee panel: net collections and dues.
func (r *PostgresFinanceRepository) FeeSummary(ctx context.Context, today time.Time, months int) (*models.FeeSummary, error) {
	s := &models.FeeSummary{Currency: "BDT", Monthly: []models.MonthAmount{}}
	var out int64
	if err := r.db.QueryRow(ctx, `SELECT (COALESCE(sum(subtotal - discount_total - paid_total) FILTER (WHERE status IN ('unpaid', 'partially_paid')), 0) * 100)::bigint FROM invoices`).Scan(&out); err != nil {
		return nil, err
	}
	s.Outstanding = models.Money(out).String()
	list, err := r.monthlyTxn(ctx, monthStart(today).AddDate(0, -(months-1), 0), today, []string{models.TxnPayment}, []string{models.TxnRefund, models.TxnPaymentReversal})
	if err != nil {
		return nil, err
	}
	for _, m := range list {
		s.Monthly = append(s.Monthly, models.MonthAmount{Month: m.Month, Amount: m.Amount.String()})
	}
	s.CollectedThisMonth = "0.00"
	if n := len(list); n > 0 {
		s.CollectedThisMonth = list[n-1].Amount.String()
	}
	return s, nil
}

// DailyCollection lists each day's collections between two dates.
func (r *PostgresFinanceRepository) DailyCollection(ctx context.Context, from, to time.Time, accountID *uuid.UUID) ([]DailyCollection, error) {
	rows, err := r.db.Query(ctx, `
		SELECT t.transaction_date, t.transaction_type, COALESCE(p.method, f.method, ''), a.name, count(*), (sum(t.amount) * 100)::bigint
		FROM finance_transactions t
		JOIN financial_accounts a ON a.id = t.account_id
		LEFT JOIN payments p ON t.reference_type = 'payment' AND p.id = t.reference_id
		LEFT JOIN payment_refunds f ON t.reference_type = 'refund' AND f.id = t.reference_id
		WHERE t.transaction_date BETWEEN $1 AND $2 AND t.transaction_type IN ('payment', 'refund', 'payment_reversal')
		  AND ($3::uuid IS NULL OR t.account_id = $3)
		GROUP BY 1, 2, 3, 4 ORDER BY 1`, from, to, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byDay := map[string]*DailyCollection{}
	order := []string{}
	method := map[string]map[string]models.Money{}
	account := map[string]map[string]models.Money{}
	for rows.Next() {
		var (
			d           time.Time
			typ, m, acc string
			n           int
			sum         int64
		)
		if err := rows.Scan(&d, &typ, &m, &acc, &n, &sum); err != nil {
			return nil, err
		}
		key := d.Format(models.DateLayout)
		dc := byDay[key]
		if dc == nil {
			dc = &DailyCollection{Date: key, ByMethod: []NamedMoney{}, ByAccount: []NamedMoney{}}
			byDay[key], method[key], account[key] = dc, map[string]models.Money{}, map[string]models.Money{}
			order = append(order, key)
		}
		if typ == models.TxnPayment {
			dc.Payments += n
			dc.Collected += money64(sum)
			method[key][m] += money64(sum)
			account[key][acc] += money64(sum)
		} else {
			dc.Refunded += money64(sum)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []DailyCollection{}
	for _, k := range order {
		dc := byDay[k]
		dc.ByMethod, dc.ByAccount = sortedNamed(method[k]), sortedNamed(account[k])
		out = append(out, *dc)
	}
	return out, nil
}

func sortedNamed(m map[string]models.Money) []NamedMoney {
	out := []NamedMoney{}
	for k, v := range m {
		out = append(out, NamedMoney{Name: k, Amount: v})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Amount > out[j].Amount || (out[i].Amount == out[j].Amount && out[i].Name < out[j].Name)
	})
	return out
}

// MonthlyCollection compares invoicing with collection per month.
func (r *PostgresFinanceRepository) MonthlyCollection(ctx context.Context, from, to time.Time) ([]MonthlyCollection, error) {
	rows, err := r.db.Query(ctx, `
		SELECT to_char(m, 'YYYY-MM'),
		       (COALESCE((SELECT sum(subtotal - discount_total) FROM invoices i WHERE date_trunc('month', i.issue_date) = m AND i.status <> 'cancelled'), 0) * 100)::bigint,
		       (COALESCE((SELECT sum(amount) FROM finance_transactions t WHERE date_trunc('month', t.transaction_date) = m AND t.transaction_type = 'payment'), 0) * 100)::bigint,
		       (COALESCE((SELECT sum(amount) FROM finance_transactions t WHERE date_trunc('month', t.transaction_date) = m AND t.transaction_type IN ('refund', 'payment_reversal')), 0) * 100)::bigint,
		       (COALESCE((SELECT sum(subtotal - discount_total - paid_total) FROM invoices i WHERE date_trunc('month', i.issue_date) = m AND i.status IN ('unpaid', 'partially_paid')), 0) * 100)::bigint,
		       (SELECT count(*) FROM finance_transactions t WHERE date_trunc('month', t.transaction_date) = m AND t.transaction_type IN ('payment', 'refund', 'payment_reversal'))
		FROM generate_series($1::date, $2::date, interval '1 month') m ORDER BY m`, monthStart(from), monthStart(to))
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row pgx.Row) (*MonthlyCollection, error) {
		var (
			m                  MonthlyCollection
			inv, col, ref, out int64
		)
		if err := row.Scan(&m.Month, &inv, &col, &ref, &out, &m.Transactions); err != nil {
			return nil, err
		}
		m.Invoiced, m.Collected, m.Refunded, m.Outstanding = money64(inv), money64(col), money64(ref), money64(out)
		return &m, nil
	})
}

// ClassWise totals invoices of a year by class and section (as invoiced).
func (r *PostgresFinanceRepository) ClassWise(ctx context.Context, yearID uuid.UUID, today time.Time) ([]ClassCollection, error) {
	rows, err := r.db.Query(ctx, `
		SELECT y.id, y.name, c.id, c.name, sec.id, sec.name, count(DISTINCT i.student_id),
		       (sum(i.subtotal - i.discount_total) * 100)::bigint, (sum(i.paid_total) * 100)::bigint,
		       (sum(i.subtotal - i.discount_total - i.paid_total) * 100)::bigint,
		       (COALESCE(sum(i.subtotal - i.discount_total - i.paid_total) FILTER (WHERE i.due_date < $2), 0) * 100)::bigint
		FROM invoices i
		JOIN academic_years y ON y.id = i.academic_year_id JOIN classes c ON c.id = i.class_id JOIN sections sec ON sec.id = i.section_id
		WHERE i.academic_year_id = $1 AND i.status <> 'cancelled'
		GROUP BY y.id, c.id, sec.id ORDER BY c.display_order, lower(c.name), lower(sec.name)`, yearID, today)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row pgx.Row) (*ClassCollection, error) {
		var (
			c                      ClassCollection
			inv, col, out, overdue int64
		)
		if err := row.Scan(&c.AcademicYear.ID, &c.AcademicYear.Name, &c.Class.ID, &c.Class.Name, &c.Section.ID, &c.Section.Name, &c.Students, &inv, &col, &out, &overdue); err != nil {
			return nil, err
		}
		c.Invoiced, c.Collected, c.Outstanding, c.Overdue = money64(inv), money64(col), money64(out), money64(overdue)
		return &c, nil
	})
}

// StudentWise totals each student's invoices in a year.
func (r *PostgresFinanceRepository) StudentWise(ctx context.Context, yearID uuid.UUID, classID, sectionID *uuid.UUID) ([]StudentFinance, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.id, s.admission_number, s.full_name, s.status,
		       (array_agg(c.id ORDER BY i.issue_date DESC))[1], (array_agg(c.name ORDER BY i.issue_date DESC))[1],
		       (array_agg(sec.id ORDER BY i.issue_date DESC))[1], (array_agg(sec.name ORDER BY i.issue_date DESC))[1],
		       (array_agg(i.roll_number ORDER BY i.issue_date DESC))[1],
		       count(*) FILTER (WHERE i.status <> 'cancelled'),
		       (COALESCE(sum(i.subtotal) FILTER (WHERE i.status <> 'cancelled'), 0) * 100)::bigint,
		       (COALESCE(sum(i.discount_total) FILTER (WHERE i.status <> 'cancelled'), 0) * 100)::bigint,
		       (sum(i.paid_total) * 100)::bigint,
		       (COALESCE((SELECT sum(ra.amount) FROM refund_allocations ra JOIN invoices x ON x.id = ra.invoice_id WHERE x.student_id = s.id AND x.academic_year_id = $1), 0) * 100)::bigint,
		       (COALESCE(sum(i.subtotal - i.discount_total - i.paid_total) FILTER (WHERE i.status IN ('unpaid', 'partially_paid')), 0) * 100)::bigint
		FROM invoices i
		JOIN students s ON s.id = i.student_id JOIN classes c ON c.id = i.class_id JOIN sections sec ON sec.id = i.section_id
		WHERE i.academic_year_id = $1 AND ($2::uuid IS NULL OR i.class_id = $2) AND ($3::uuid IS NULL OR i.section_id = $3)
		GROUP BY s.id ORDER BY 6, 8, 9`, yearID, classID, sectionID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row pgx.Row) (*StudentFinance, error) {
		var (
			f                             StudentFinance
			status                        string
			charged, disc, paid, ref, out int64
		)
		if err := row.Scan(&f.Student.ID, &f.Student.AdmissionNumber, &f.Student.FullName, &status, &f.Class.ID, &f.Class.Name, &f.Section.ID, &f.Section.Name,
			&f.RollNumber, &f.Invoices, &charged, &disc, &paid, &ref, &out); err != nil {
			return nil, err
		}
		f.Student.Status = models.Status(status)
		f.Charged, f.Discounts, f.Paid, f.Refunded, f.Outstanding = money64(charged), money64(disc), money64(paid), money64(ref), money64(out)
		return &f, nil
	})
}

// CategoryWise totals fee categories. Inside each invoice, discounts reduce
// the last items first and payments settle items in order, so amounts are
// exact and add up to the invoice totals.
func (r *PostgresFinanceRepository) CategoryWise(ctx context.Context, yearID *uuid.UUID, from, to *time.Time) ([]CategoryCollection, error) {
	rows, err := r.db.Query(ctx, `
		WITH it AS (
		  SELECT ii.invoice_id, ii.category_name, ii.category_code, ii.amount, ii.display_order, i.discount_total, i.paid_total,
		         COALESCE(sum(ii.amount) OVER (PARTITION BY ii.invoice_id ORDER BY ii.display_order DESC ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0) AS after
		  FROM invoice_items ii JOIN invoices i ON i.id = ii.invoice_id
		  WHERE i.status <> 'cancelled' AND ($1::uuid IS NULL OR i.academic_year_id = $1)
		    AND ($2::date IS NULL OR i.issue_date >= $2) AND ($3::date IS NULL OR i.issue_date <= $3)
		), d AS (
		  SELECT *, amount - LEAST(amount, GREATEST(0, discount_total - after)) AS net FROM it
		), p AS (
		  SELECT *, COALESCE(sum(net) OVER (PARTITION BY invoice_id ORDER BY display_order ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING), 0) AS net_before FROM d
		)
		SELECT category_name, category_code, (sum(amount) * 100)::bigint, (sum(amount - net) * 100)::bigint,
		       (sum(LEAST(net, GREATEST(0, paid_total - net_before))) * 100)::bigint,
		       (sum(net - LEAST(net, GREATEST(0, paid_total - net_before))) * 100)::bigint
		FROM p GROUP BY category_name, category_code ORDER BY 3 DESC, category_name`, yearID, from, to)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row pgx.Row) (*CategoryCollection, error) {
		var (
			c                   CategoryCollection
			inv, disc, col, out int64
		)
		if err := row.Scan(&c.Category, &c.Code, &inv, &disc, &col, &out); err != nil {
			return nil, err
		}
		c.Invoiced, c.Discounts, c.Collected, c.Outstanding = money64(inv), money64(disc), money64(col), money64(out)
		return &c, nil
	})
}

// ExpenseReport totals recorded expenses by category and account.
func (r *PostgresFinanceRepository) ExpenseReport(ctx context.Context, from, to time.Time, accountID *uuid.UUID) ([]ExpenseGroup, error) {
	rows, err := r.db.Query(ctx, `
		SELECT k.name, a.name, count(*), (sum(e.amount) * 100)::bigint, min(e.expense_date), max(e.expense_date)
		FROM expenses e JOIN expense_categories k ON k.id = e.category_id JOIN financial_accounts a ON a.id = e.account_id
		WHERE e.status = 'recorded' AND e.expense_date BETWEEN $1 AND $2 AND ($3::uuid IS NULL OR e.account_id = $3)
		GROUP BY k.name, a.name ORDER BY 4 DESC, k.name`, from, to, accountID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row pgx.Row) (*ExpenseGroup, error) {
		var (
			g           ExpenseGroup
			sum         int64
			first, last time.Time
		)
		if err := row.Scan(&g.Category, &g.Account, &g.Count, &sum, &first, &last); err != nil {
			return nil, err
		}
		g.Amount, g.First, g.Last = money64(sum), first.Format(models.DateLayout), last.Format(models.DateLayout)
		return &g, nil
	})
}

// IncomeExpense summarises cash flow between two dates.
func (r *PostgresFinanceRepository) IncomeExpense(ctx context.Context, from, to time.Time) (*IncomeExpense, error) {
	sums, _, err := r.txnSums(ctx, from, to, nil)
	if err != nil {
		return nil, err
	}
	ie := &IncomeExpense{From: from.Format(models.DateLayout), To: to.Format(models.DateLayout),
		Collections: sums[models.TxnPayment], Refunds: sums[models.TxnRefund], Reversals: sums[models.TxnPaymentReversal],
		Expenses: sums[models.TxnExpense], ExpenseReversals: sums[models.TxnExpenseReversal]}
	ie.NetCashFlow = ie.Collections - ie.Refunds - ie.Reversals - ie.Expenses + ie.ExpenseReversals
	var inv int64
	if err := r.db.QueryRow(ctx, `SELECT (COALESCE(sum(subtotal - discount_total), 0) * 100)::bigint FROM invoices WHERE status <> 'cancelled' AND issue_date BETWEEN $1 AND $2`, from, to).Scan(&inv); err != nil {
		return nil, err
	}
	ie.Invoiced = money64(inv)
	return ie, nil
}

// Cashbook is the ledger between two dates with opening and closing balances.
func (r *PostgresFinanceRepository) Cashbook(ctx context.Context, from, to time.Time, accountID *uuid.UUID) (*Cashbook, error) {
	cb := &Cashbook{From: from.Format(models.DateLayout), To: to.Format(models.DateLayout), Days: []CashbookDay{}}
	if accountID != nil {
		a, err := r.Account(ctx, *accountID)
		if err != nil {
			return nil, err
		}
		cb.Account = &models.AccountRef{ID: a.ID, Name: a.Name, Type: a.Type}
	}
	var opening int64
	if err := r.db.QueryRow(ctx, `
		SELECT ((COALESCE((SELECT sum(opening_balance) FROM financial_accounts WHERE $2::uuid IS NULL OR id = $2), 0)
		       + COALESCE((SELECT sum(CASE WHEN direction = 'in' THEN amount ELSE -amount END) FROM finance_transactions
		                   WHERE transaction_date < $1 AND ($2::uuid IS NULL OR account_id = $2)), 0)) * 100)::bigint`, from, accountID).Scan(&opening); err != nil {
		return nil, err
	}
	cb.Opening = money64(opening)
	rows, err := r.db.Query(ctx, transactionSelect+` WHERE t.transaction_date BETWEEN $1 AND $2 AND ($3::uuid IS NULL OR t.account_id = $3)
		ORDER BY t.transaction_date, t.created_at, t.transaction_number`, from, to, accountID)
	if err != nil {
		return nil, err
	}
	if cb.Transactions, err = collect(rows, scanTransaction); err != nil {
		return nil, err
	}
	byDay := map[string]*CashbookDay{}
	for _, t := range cb.Transactions {
		d := byDay[t.Date]
		if d == nil {
			d = &CashbookDay{Date: t.Date}
			byDay[t.Date] = d
		}
		switch t.Type {
		case models.TxnPayment:
			d.Receipts += t.Amount
		case models.TxnRefund, models.TxnPaymentReversal:
			d.Refunds += t.Amount
		case models.TxnExpense:
			d.Expenses += t.Amount
		case models.TxnExpenseReversal:
			d.Other += t.Amount
		}
	}
	balance := cb.Opening
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		key := day.Format(models.DateLayout)
		d := byDay[key]
		if d == nil {
			continue
		}
		d.Opening = balance
		d.Closing = balance + d.Receipts + d.Other - d.Refunds - d.Expenses
		balance = d.Closing
		cb.Receipts += d.Receipts
		cb.Refunds += d.Refunds
		cb.Expenses += d.Expenses
		cb.Other += d.Other
		cb.Days = append(cb.Days, *d)
	}
	cb.Closing = balance
	return cb, nil
}
