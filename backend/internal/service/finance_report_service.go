package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// FinanceReportInput holds raw report parameters.
type FinanceReportInput struct {
	From, To, AcademicYearID, ClassID, SectionID, AccountID, StudentID string
}

// dateRange parses from/to (default: this month to today), at most a year apart.
func (s *FinanceService) dateRange(errs validation.Errors, rawFrom, rawTo string) (time.Time, time.Time) {
	today := s.today()
	from, to := monthStartUTC(today), today
	if d := parseOptionalDate(errs, "from", rawFrom); d != nil {
		from = *d
	}
	if d := parseOptionalDate(errs, "to", rawTo); d != nil {
		to = *d
	}
	if to.Before(from) {
		errs.Add("to", "The end date can't be before the start date.")
	} else if to.Sub(from) > financeReportDays*24*time.Hour {
		errs.Add("to", "Choose a range of at most one year.")
	}
	return from, to
}

func monthStartUTC(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// Dashboard returns the finance overview.
func (s *FinanceService) Dashboard(ctx context.Context) (*repository.FinanceDashboard, error) {
	d, err := s.repo.Dashboard(ctx, s.today())
	if err != nil {
		return nil, apperror.Internal(err)
	}
	s.markOverdue(d.RecentInvoices)
	return d, nil
}

// Transactions lists ledger entries.
func (s *FinanceService) Transactions(ctx context.Context, in FinanceReportInput, page, size int) ([]models.FinanceTransaction, int, int, int, error) {
	errs := validation.Errors{}
	f := repository.TransactionFilter{AccountID: optionalID(errs, "account_id", in.AccountID), From: parseOptionalDate(errs, "from", in.From), To: parseOptionalDate(errs, "to", in.To)}
	if errs.Any() {
		return nil, 0, 0, 0, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(page, size)
	list, total, err := s.repo.Transactions(ctx, f)
	if err != nil {
		return nil, 0, 0, 0, apperror.Internal(err)
	}
	return list, total, f.Page, f.PageSize, nil
}

// DailyCollection reports collections day by day.
func (s *FinanceService) DailyCollection(ctx context.Context, in FinanceReportInput) ([]repository.DailyCollection, error) {
	errs := validation.Errors{}
	from, to := s.dateRange(errs, in.From, in.To)
	account := optionalID(errs, "account_id", in.AccountID)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out, err := s.repo.DailyCollection(ctx, from, to, account)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

// MonthlyCollection reports invoicing and collection month by month (default: the last 12 months).
func (s *FinanceService) MonthlyCollection(ctx context.Context, in FinanceReportInput) ([]repository.MonthlyCollection, error) {
	errs := validation.Errors{}
	today := s.today()
	from, to := monthStartUTC(today).AddDate(0, -11, 0), today
	if d := parseOptionalDate(errs, "from", in.From); d != nil {
		from = *d
	}
	if d := parseOptionalDate(errs, "to", in.To); d != nil {
		to = *d
	}
	if to.Before(from) {
		errs.Add("to", "The end date can't be before the start date.")
	} else if to.Sub(from) > 3*366*24*time.Hour {
		errs.Add("to", "Choose at most three years.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out, err := s.repo.MonthlyCollection(ctx, from, to)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

func requiredYear(errs validation.Errors, raw string) uuid.UUID {
	return parseRequiredID(errs, "academic_year_id", raw, "Choose an academic year.")
}

// ClassWise reports an academic year by class and section.
func (s *FinanceService) ClassWise(ctx context.Context, in FinanceReportInput) ([]repository.ClassCollection, error) {
	errs := validation.Errors{}
	year := requiredYear(errs, in.AcademicYearID)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out, err := s.repo.ClassWise(ctx, year, s.today())
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

// StudentWise reports each student's totals in an academic year.
func (s *FinanceService) StudentWise(ctx context.Context, in FinanceReportInput) ([]repository.StudentFinance, error) {
	errs := validation.Errors{}
	year := requiredYear(errs, in.AcademicYearID)
	classID, sectionID := optionalID(errs, "class_id", in.ClassID), optionalID(errs, "section_id", in.SectionID)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out, err := s.repo.StudentWise(ctx, year, classID, sectionID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

// CategoryWise reports fee categories (optionally one year and an issue-date range).
func (s *FinanceService) CategoryWise(ctx context.Context, in FinanceReportInput) ([]repository.CategoryCollection, error) {
	errs := validation.Errors{}
	year := optionalID(errs, "academic_year_id", in.AcademicYearID)
	from, to := parseOptionalDate(errs, "from", in.From), parseOptionalDate(errs, "to", in.To)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out, err := s.repo.CategoryWise(ctx, year, from, to)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

// ExpenseReport groups recorded expenses by category and account.
func (s *FinanceService) ExpenseReport(ctx context.Context, in FinanceReportInput) ([]repository.ExpenseGroup, error) {
	errs := validation.Errors{}
	from, to := s.dateRange(errs, in.From, in.To)
	account := optionalID(errs, "account_id", in.AccountID)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out, err := s.repo.ExpenseReport(ctx, from, to, account)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

// IncomeExpense summarises cash flow; unpaid invoices are never income.
func (s *FinanceService) IncomeExpense(ctx context.Context, in FinanceReportInput) (*repository.IncomeExpense, error) {
	errs := validation.Errors{}
	from, to := s.dateRange(errs, in.From, in.To)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out, err := s.repo.IncomeExpense(ctx, from, to)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

// Cashbook returns the ledger with opening and closing balances.
func (s *FinanceService) Cashbook(ctx context.Context, in FinanceReportInput) (*repository.Cashbook, error) {
	errs := validation.Errors{}
	from, to := s.dateRange(errs, in.From, in.To)
	account := optionalID(errs, "account_id", in.AccountID)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	cb, err := s.repo.Cashbook(ctx, from, to, account)
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	return cb, nil
}

// ---- CSV export ----

// ExportInput is GET /finance/reports/export.
type ExportInput struct {
	Report string
	FinanceReportInput
	Invoices ListInvoicesInput
	Payments ListPaymentsInput
	Dues     ListDuesInput
}

func ms(m models.Money) string { return m.String() }

// Export builds a CSV file for a report with its current filters.
func (s *FinanceService) Export(ctx context.Context, in ExportInput) (*CSVExport, error) {
	day := s.today().Format(models.DateLayout)
	switch strings.ToLower(strings.TrimSpace(in.Report)) {
	case "invoices":
		in.Invoices.Page, in.Invoices.PageSize = 1, MaxPageSize
		exp := &CSVExport{Filename: slug("invoices", day), Header: []string{"Invoice", "Student ID", "Student", "Roll", "Academic year", "Class", "Section", "Period",
			"Issue date", "Due date", "Subtotal (BDT)", "Discount (BDT)", "Net payable (BDT)", "Paid (BDT)", "Outstanding (BDT)", "Status", "Overdue"}}
		for page := 1; page <= 100; page++ {
			in.Invoices.Page = page
			l, err := s.Invoices(ctx, in.Invoices)
			if err != nil {
				return nil, err
			}
			for _, i := range l.Invoices {
				exp.Rows = append(exp.Rows, []string{i.Number, i.Student.AdmissionNumber, i.Student.FullName, strconv.Itoa(i.RollNumber), i.AcademicYear.Name, i.Class.Name,
					i.Section.Name, i.PeriodLabel, i.IssueDate, i.DueDate, ms(i.Subtotal), ms(i.DiscountTotal), ms(i.NetPayable), ms(i.PaidTotal), ms(i.Outstanding),
					string(i.Status), map[bool]string{true: "yes", false: "no"}[i.Overdue]})
			}
			if page*l.PageSize >= l.Total {
				break
			}
		}
		return exp, nil
	case "payments":
		exp := &CSVExport{Filename: slug("payments", day), Header: []string{"Payment", "Receipt", "Date", "Student ID", "Student", "Method", "Reference", "Account",
			"Amount (BDT)", "Refunded (BDT)", "Net (BDT)", "Status", "Verified", "Invoices"}}
		for page := 1; page <= 100; page++ {
			in.Payments.Page, in.Payments.PageSize = page, MaxPageSize
			l, err := s.Payments(ctx, in.Payments)
			if err != nil {
				return nil, err
			}
			for _, p := range l.Payments {
				inv := []string{}
				for _, a := range p.Allocations {
					inv = append(inv, a.InvoiceNumber+" "+ms(a.Amount))
				}
				exp.Rows = append(exp.Rows, []string{p.Number, p.ReceiptNumber, p.PaymentDate, p.Student.AdmissionNumber, p.Student.FullName, string(p.Method), refText(p.Reference),
					p.Account.Name, ms(p.Amount), ms(p.RefundedTotal), ms(p.NetAmount), string(p.Status), map[bool]string{true: "yes", false: "no"}[p.VerifiedAt != nil], strings.Join(inv, "; ")})
			}
			if page*l.PageSize >= l.Total {
				break
			}
		}
		return exp, nil
	case "ledger":
		id, err := uuid.Parse(strings.TrimSpace(in.StudentID))
		if err != nil {
			return nil, apperror.Validation(map[string]string{"student_id": "Choose a student."})
		}
		l, err := s.StudentLedger(ctx, id, in.AcademicYearID, in.From, in.To)
		if err != nil {
			return nil, err
		}
		exp := &CSVExport{Filename: slug("fee-ledger", l.Student.AdmissionNumber, day), Header: []string{"Date", "Type", "Invoice", "Receipt", "Reference", "Description",
			"Charge (BDT)", "Discount (BDT)", "Payment (BDT)", "Balance (BDT)"}}
		for _, e := range l.Entries {
			exp.Rows = append(exp.Rows, []string{e.Date, e.Type, refText(e.InvoiceNumber), refText(e.ReceiptNumber), refText(e.Reference), e.Description, ms(e.Charge), ms(e.Discount), ms(e.Payment), ms(e.Balance)})
		}
		return exp, nil
	case "dues":
		exp := &CSVExport{Filename: slug("dues", day), Header: []string{"Student ID", "Student", "Academic year", "Class", "Section", "Roll", "Open invoices",
			"Outstanding (BDT)", "Overdue (BDT)", "Oldest due date"}}
		for page := 1; page <= 100; page++ {
			in.Dues.Page, in.Dues.PageSize = page, MaxPageSize
			l, err := s.Dues(ctx, in.Dues)
			if err != nil {
				return nil, err
			}
			for _, d := range l.Dues {
				exp.Rows = append(exp.Rows, []string{d.Student.AdmissionNumber, d.Student.FullName, d.AcademicYear.Name, d.Class.Name, d.Section.Name, strconv.Itoa(d.RollNumber),
					strconv.Itoa(d.Invoices), ms(d.Outstanding), ms(d.OverdueAmount), d.OldestDue})
			}
			if page*l.PageSize >= l.Total {
				break
			}
		}
		return exp, nil
	case "daily-collection":
		list, err := s.DailyCollection(ctx, in.FinanceReportInput)
		if err != nil {
			return nil, err
		}
		exp := &CSVExport{Filename: slug("daily-collection", in.From, in.To), Header: []string{"Date", "Payments", "Collected (BDT)", "Refunded (BDT)", "By method", "By account"}}
		for _, d := range list {
			exp.Rows = append(exp.Rows, []string{d.Date, strconv.Itoa(d.Payments), ms(d.Collected), ms(d.Refunded), namedList(d.ByMethod), namedList(d.ByAccount)})
		}
		return exp, nil
	case "monthly-collection":
		list, err := s.MonthlyCollection(ctx, in.FinanceReportInput)
		if err != nil {
			return nil, err
		}
		exp := &CSVExport{Filename: slug("monthly-collection", day), Header: []string{"Month", "Invoiced (BDT)", "Collected (BDT)", "Refunded (BDT)", "Outstanding now (BDT)", "Transactions"}}
		for _, m := range list {
			exp.Rows = append(exp.Rows, []string{m.Month, ms(m.Invoiced), ms(m.Collected), ms(m.Refunded), ms(m.Outstanding), strconv.Itoa(m.Transactions)})
		}
		return exp, nil
	case "class-wise":
		list, err := s.ClassWise(ctx, in.FinanceReportInput)
		if err != nil {
			return nil, err
		}
		exp := &CSVExport{Filename: slug("class-wise-collection", day), Header: []string{"Academic year", "Class", "Section", "Students", "Invoiced (BDT)", "Collected (BDT)", "Outstanding (BDT)", "Overdue (BDT)"}}
		for _, c := range list {
			exp.Rows = append(exp.Rows, []string{c.AcademicYear.Name, c.Class.Name, c.Section.Name, strconv.Itoa(c.Students), ms(c.Invoiced), ms(c.Collected), ms(c.Outstanding), ms(c.Overdue)})
		}
		return exp, nil
	case "student-wise":
		list, err := s.StudentWise(ctx, in.FinanceReportInput)
		if err != nil {
			return nil, err
		}
		exp := &CSVExport{Filename: slug("student-wise", day), Header: []string{"Student ID", "Student", "Class", "Section", "Roll", "Invoices", "Charged (BDT)", "Discounts (BDT)",
			"Paid (BDT)", "Refunded (BDT)", "Outstanding (BDT)"}}
		for _, f := range list {
			exp.Rows = append(exp.Rows, []string{f.Student.AdmissionNumber, f.Student.FullName, f.Class.Name, f.Section.Name, strconv.Itoa(f.RollNumber), strconv.Itoa(f.Invoices),
				ms(f.Charged), ms(f.Discounts), ms(f.Paid), ms(f.Refunded), ms(f.Outstanding)})
		}
		return exp, nil
	case "category-wise":
		list, err := s.CategoryWise(ctx, in.FinanceReportInput)
		if err != nil {
			return nil, err
		}
		exp := &CSVExport{Filename: slug("category-wise", day), Header: []string{"Fee category", "Code", "Invoiced (BDT)", "Discounts (BDT)", "Collected (BDT)", "Outstanding (BDT)"}}
		for _, c := range list {
			exp.Rows = append(exp.Rows, []string{c.Category, c.Code, ms(c.Invoiced), ms(c.Discounts), ms(c.Collected), ms(c.Outstanding)})
		}
		return exp, nil
	case "expenses":
		list, err := s.ExpenseReport(ctx, in.FinanceReportInput)
		if err != nil {
			return nil, err
		}
		exp := &CSVExport{Filename: slug("expenses", in.From, in.To), Header: []string{"Expense category", "Account", "Expenses", "Amount (BDT)", "First date", "Last date"}}
		for _, g := range list {
			exp.Rows = append(exp.Rows, []string{g.Category, g.Account, strconv.Itoa(g.Count), ms(g.Amount), g.First, g.Last})
		}
		return exp, nil
	case "cashbook":
		cb, err := s.Cashbook(ctx, in.FinanceReportInput)
		if err != nil {
			return nil, err
		}
		exp := &CSVExport{Filename: slug("cashbook", cb.From, cb.To), Header: []string{"Date", "Transaction", "Type", "Account", "In (BDT)", "Out (BDT)", "Description"}}
		exp.Rows = append(exp.Rows, []string{cb.From, "", "opening balance", accountName(cb.Account), ms(cb.Opening), "", "Opening balance"})
		for _, t := range cb.Transactions {
			in, out := ms(t.Amount), ""
			if t.Direction == "out" {
				in, out = "", ms(t.Amount)
			}
			exp.Rows = append(exp.Rows, []string{t.Date, t.Number, t.Type, t.Account.Name, in, out, t.Description})
		}
		exp.Rows = append(exp.Rows, []string{cb.To, "", "closing balance", accountName(cb.Account), ms(cb.Closing), "", "Closing balance"})
		return exp, nil
	}
	return nil, apperror.Validation(map[string]string{"report": "Choose invoices, payments, ledger, dues, daily-collection, monthly-collection, class-wise, student-wise, category-wise, expenses or cashbook."})
}

func accountName(a *models.AccountRef) string {
	if a == nil {
		return "All accounts"
	}
	return a.Name
}

func namedList(list []repository.NamedMoney) string {
	parts := make([]string, len(list))
	for i, n := range list {
		parts[i] = fmt.Sprintf("%s %s", strings.ReplaceAll(n.Name, "_", " "), n.Amount)
	}
	return strings.Join(parts, "; ")
}
