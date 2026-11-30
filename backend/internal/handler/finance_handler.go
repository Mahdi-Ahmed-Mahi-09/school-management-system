package handler

import (
	"encoding/csv"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/middleware"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/response"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/service"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// FinanceHandler serves invoices, payments, accounts, expenses and reports.
type FinanceHandler struct {
	fin *service.FinanceService
}

// NewFinanceHandler creates a FinanceHandler.
func NewFinanceHandler(fin *service.FinanceService) *FinanceHandler {
	return &FinanceHandler{fin: fin}
}

func (h *FinanceHandler) id(c *gin.Context, notFound string) (uuid.UUID, bool) {
	id, err := idParam(c, notFound)
	if err != nil {
		response.Error(c, err)
		return uuid.Nil, false
	}
	return id, true
}

func paging(c *gin.Context, errs validation.Errors) (int, int) {
	return queryInt(c, errs, "page"), queryInt(c, errs, "page_size")
}

func reportInput(c *gin.Context) service.FinanceReportInput {
	return service.FinanceReportInput{From: c.Query("from"), To: c.Query("to"), AcademicYearID: c.Query("academic_year_id"), ClassID: c.Query("class_id"),
		SectionID: c.Query("section_id"), AccountID: c.Query("account_id"), StudentID: c.Query("student_id")}
}

func invoiceListInput(c *gin.Context, errs validation.Errors) service.ListInvoicesInput {
	page, size := paging(c, errs)
	return service.ListInvoicesInput{AcademicYearID: c.Query("academic_year_id"), ClassID: c.Query("class_id"), SectionID: c.Query("section_id"),
		StudentID: c.Query("student_id"), CategoryID: c.Query("category_id"), Status: c.Query("status"), Period: c.Query("period"),
		IssueFrom: c.Query("issue_from"), IssueTo: c.Query("issue_to"), DueFrom: c.Query("due_from"), DueTo: c.Query("due_to"), Search: c.Query("search"),
		Page: page, PageSize: size}
}

func paymentListInput(c *gin.Context, errs validation.Errors) service.ListPaymentsInput {
	page, size := paging(c, errs)
	return service.ListPaymentsInput{StudentID: c.Query("student_id"), AccountID: c.Query("account_id"), Method: c.Query("method"), Status: c.Query("status"),
		From: c.Query("from"), To: c.Query("to"), Search: c.Query("search"), Verification: c.Query("verification"), Page: page, PageSize: size}
}

func dueListInput(c *gin.Context, errs validation.Errors) service.ListDuesInput {
	page, size := paging(c, errs)
	return service.ListDuesInput{AcademicYearID: c.Query("academic_year_id"), ClassID: c.Query("class_id"), SectionID: c.Query("section_id"),
		DueBefore: c.Query("due_before"), Search: c.Query("search"), OverdueOnly: c.Query("overdue") == "true", Page: page, PageSize: size}
}

// ---- dashboard & reports ----

// Dashboard handles GET /finance/dashboard.
func (h *FinanceHandler) Dashboard(c *gin.Context) {
	v, err := h.fin.Dashboard(c.Request.Context())
	reply(c, v, err, false)
}

// Report returns a handler for a report endpoint.
func (h *FinanceHandler) Report(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, in := c.Request.Context(), reportInput(c)
		var (
			v   any
			err error
		)
		switch kind {
		case "daily":
			v, err = h.fin.DailyCollection(ctx, in)
		case "monthly":
			v, err = h.fin.MonthlyCollection(ctx, in)
		case "class":
			v, err = h.fin.ClassWise(ctx, in)
		case "student":
			v, err = h.fin.StudentWise(ctx, in)
		case "category":
			v, err = h.fin.CategoryWise(ctx, in)
		case "expenses":
			v, err = h.fin.ExpenseReport(ctx, in)
		case "income":
			v, err = h.fin.IncomeExpense(ctx, in)
		case "cashbook":
			v, err = h.fin.Cashbook(ctx, in)
		}
		reply(c, v, err, false)
	}
}

// Transactions handles GET /finance/transactions.
func (h *FinanceHandler) Transactions(c *gin.Context) {
	errs := validation.Errors{}
	page, size := paging(c, errs)
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	list, total, p, s, err := h.fin.Transactions(c.Request.Context(), reportInput(c), page, size)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, list, response.NewPagination(p, s, total))
}

// Export handles GET /finance/reports/export?report=… (CSV with the current filters).
func (h *FinanceHandler) Export(c *gin.Context) {
	errs := validation.Errors{}
	in := service.ExportInput{Report: c.Query("report"), FinanceReportInput: reportInput(c),
		Invoices: invoiceListInput(c, errs), Payments: paymentListInput(c, errs), Dues: dueListInput(c, errs)}
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	exp, err := h.fin.Export(c.Request.Context(), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, exp.Filename))
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	_, _ = c.Writer.WriteString(utf8BOM)
	w := csv.NewWriter(c.Writer)
	_ = w.Write(exp.Header)
	for _, row := range exp.Rows {
		cells := make([]string, len(row))
		for i, v := range row {
			cells[i] = csvCell(v)
		}
		_ = w.Write(cells)
	}
	w.Flush()
}

// ---- invoices ----

// Invoices handles GET /invoices.
func (h *FinanceHandler) Invoices(c *gin.Context) {
	errs := validation.Errors{}
	in := invoiceListInput(c, errs)
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	res, err := h.fin.Invoices(c.Request.Context(), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": res.Invoices, "meta": response.NewPagination(res.Page, res.PageSize, res.Total), "stats": res.Stats})
}

// Invoice handles GET /invoices/:id.
func (h *FinanceHandler) Invoice(c *gin.Context) {
	if id, ok := h.id(c, "Invoice not found."); ok {
		v, err := h.fin.Invoice(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// InvoiceItems handles GET /invoices/:id/items.
func (h *FinanceHandler) InvoiceItems(c *gin.Context) {
	if id, ok := h.id(c, "Invoice not found."); ok {
		v, err := h.fin.Invoice(c.Request.Context(), id)
		if err != nil {
			response.Error(c, err)
			return
		}
		response.OK(c, v.Items)
	}
}

// GenerateInvoice handles POST /invoices (one enrollment).
func (h *FinanceHandler) GenerateInvoice(c *gin.Context) {
	withBody(c, func(in service.GenerateInvoicesInput) {
		v, err := h.fin.GenerateInvoice(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, err == nil && v.Created)
	})
}

// GenerateInvoices handles POST /invoices/bulk.
func (h *FinanceHandler) GenerateInvoices(c *gin.Context) {
	withBody(c, func(in service.GenerateInvoicesInput) {
		v, err := h.fin.GenerateInvoices(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, err == nil && v.Created)
	})
}

// CancelInvoice handles PATCH /invoices/:id/cancel.
func (h *FinanceHandler) CancelInvoice(c *gin.Context) {
	if id, ok := h.id(c, "Invoice not found."); ok {
		withBody(c, func(in service.ReasonInput) {
			v, err := h.fin.CancelInvoice(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// Discounts handles GET /invoices/:id/discounts.
func (h *FinanceHandler) Discounts(c *gin.Context) {
	if id, ok := h.id(c, "Invoice not found."); ok {
		v, err := h.fin.Discounts(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// ApplyDiscount handles POST /invoices/:id/discounts.
func (h *FinanceHandler) ApplyDiscount(c *gin.Context) {
	if id, ok := h.id(c, "Invoice not found."); ok {
		withBody(c, func(in service.DiscountInput) {
			v, err := h.fin.ApplyDiscount(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, true)
		})
	}
}

// ReverseDiscount handles POST /discounts/:id/reverse.
func (h *FinanceHandler) ReverseDiscount(c *gin.Context) {
	if id, ok := h.id(c, "Discount not found."); ok {
		withBody(c, func(in service.ReasonInput) {
			v, err := h.fin.ReverseDiscount(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// ---- payments ----

// Payments handles GET /payments.
func (h *FinanceHandler) Payments(c *gin.Context) {
	errs := validation.Errors{}
	in := paymentListInput(c, errs)
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	res, err := h.fin.Payments(c.Request.Context(), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Payments, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// Payment handles GET /payments/:id.
func (h *FinanceHandler) Payment(c *gin.Context) {
	if id, ok := h.id(c, "Payment not found."); ok {
		v, err := h.fin.PaymentReceipt(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// RecordPayment handles POST /payments.
func (h *FinanceHandler) RecordPayment(c *gin.Context) {
	withBody(c, func(in service.PaymentInput) {
		v, err := h.fin.RecordPayment(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, err == nil && !v.Duplicate)
	})
}

// VerifyPayment handles POST /payments/:id/verify.
func (h *FinanceHandler) VerifyPayment(c *gin.Context) {
	if id, ok := h.id(c, "Payment not found."); ok {
		v, err := h.fin.VerifyPayment(c.Request.Context(), middleware.CurrentUser(c), id)
		reply(c, v, err, false)
	}
}

// ClearCheque handles POST /payments/:id/clear.
func (h *FinanceHandler) ClearCheque(c *gin.Context) {
	if id, ok := h.id(c, "Payment not found."); ok {
		v, err := h.fin.ClearCheque(c.Request.Context(), middleware.CurrentUser(c), id)
		reply(c, v, err, false)
	}
}

// BounceCheque handles POST /payments/:id/bounce.
func (h *FinanceHandler) BounceCheque(c *gin.Context) {
	if id, ok := h.id(c, "Payment not found."); ok {
		withBody(c, func(in service.ReasonInput) {
			v, err := h.fin.BounceCheque(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// ReversePayment handles POST /payments/:id/reverse.
func (h *FinanceHandler) ReversePayment(c *gin.Context) {
	if id, ok := h.id(c, "Payment not found."); ok {
		withBody(c, func(in service.ReasonInput) {
			v, err := h.fin.ReversePayment(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// RefundPayment handles POST /payments/:id/refunds.
func (h *FinanceHandler) RefundPayment(c *gin.Context) {
	if id, ok := h.id(c, "Payment not found."); ok {
		withBody(c, func(in service.RefundInput) {
			v, err := h.fin.RefundPayment(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, true)
		})
	}
}

// Receipt handles GET /payments/:id/receipt and GET /receipts/:id (payment id or receipt number).
func (h *FinanceHandler) Receipt(c *gin.Context) {
	v, err := h.fin.ReceiptByNumber(c.Request.Context(), c.Param("id"))
	reply(c, v, err, false)
}

// Refunds handles GET /refunds.
func (h *FinanceHandler) Refunds(c *gin.Context) {
	errs := validation.Errors{}
	page, size := paging(c, errs)
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	res, err := h.fin.Refunds(c.Request.Context(), service.ListRefundsInput{Kind: c.Query("kind"), From: c.Query("from"), To: c.Query("to"), Search: c.Query("search"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Paginated(c, res.Refunds, response.NewPagination(res.Page, res.PageSize, res.Total))
}

// ---- students & dues ----

// StudentFeeSummary handles GET /students/:id/fee-summary.
func (h *FinanceHandler) StudentFeeSummary(c *gin.Context) {
	if id, ok := h.id(c, "Student not found."); ok {
		v, err := h.fin.StudentFeeSummary(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// StudentLedger handles GET /students/:id/fee-ledger.
func (h *FinanceHandler) StudentLedger(c *gin.Context) {
	if id, ok := h.id(c, "Student not found."); ok {
		v, err := h.fin.StudentLedger(c.Request.Context(), id, c.Query("academic_year_id"), c.Query("from"), c.Query("to"))
		reply(c, v, err, false)
	}
}

// Dues handles GET /dues.
func (h *FinanceHandler) Dues(c *gin.Context) {
	errs := validation.Errors{}
	in := dueListInput(c, errs)
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	res, err := h.fin.Dues(c.Request.Context(), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": res.Dues, "meta": response.NewPagination(res.Page, res.PageSize, res.Total), "summary": res.Summary})
}

// DueSummary handles GET /dues/summary.
func (h *FinanceHandler) DueSummary(c *gin.Context) {
	errs := validation.Errors{}
	in := dueListInput(c, errs)
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	v, err := h.fin.DueSummary(c.Request.Context(), in)
	reply(c, v, err, false)
}

// ---- accounts ----

// Accounts handles GET /financial-accounts.
func (h *FinanceHandler) Accounts(c *gin.Context) {
	v, err := h.fin.Accounts(c.Request.Context())
	reply(c, v, err, false)
}

// CreateAccount handles POST /financial-accounts.
func (h *FinanceHandler) CreateAccount(c *gin.Context) {
	withBody(c, func(in service.AccountInput) {
		v, err := h.fin.CreateAccount(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, true)
	})
}

// UpdateAccount handles PUT /financial-accounts/:id.
func (h *FinanceHandler) UpdateAccount(c *gin.Context) {
	if id, ok := h.id(c, "Financial account not found."); ok {
		withBody(c, func(in service.AccountInput) {
			v, err := h.fin.UpdateAccount(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// SetAccountStatus handles PATCH /financial-accounts/:id/status.
func (h *FinanceHandler) SetAccountStatus(c *gin.Context) {
	if id, ok := h.id(c, "Financial account not found."); ok {
		withBody(c, func(in service.StatusInput) {
			v, err := h.fin.SetAccountStatus(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// ---- expenses ----

// ExpenseCategories handles GET /expense-categories.
func (h *FinanceHandler) ExpenseCategories(c *gin.Context) {
	v, err := h.fin.ExpenseCategories(c.Request.Context())
	reply(c, v, err, false)
}

// CreateExpenseCategory handles POST /expense-categories.
func (h *FinanceHandler) CreateExpenseCategory(c *gin.Context) {
	withBody(c, func(in service.ExpenseCategoryInput) {
		v, err := h.fin.SaveExpenseCategory(c.Request.Context(), middleware.CurrentUser(c), nil, in)
		reply(c, v, err, true)
	})
}

// UpdateExpenseCategory handles PUT /expense-categories/:id.
func (h *FinanceHandler) UpdateExpenseCategory(c *gin.Context) {
	if id, ok := h.id(c, "Expense category not found."); ok {
		withBody(c, func(in service.ExpenseCategoryInput) {
			v, err := h.fin.SaveExpenseCategory(c.Request.Context(), middleware.CurrentUser(c), &id, in)
			reply(c, v, err, false)
		})
	}
}

// Expenses handles GET /expenses.
func (h *FinanceHandler) Expenses(c *gin.Context) {
	errs := validation.Errors{}
	page, size := paging(c, errs)
	if errs.Any() {
		response.Error(c, apperror.Validation(errs))
		return
	}
	res, err := h.fin.Expenses(c.Request.Context(), service.ListExpensesInput{CategoryID: c.Query("category_id"), AccountID: c.Query("account_id"), Status: c.Query("status"),
		From: c.Query("from"), To: c.Query("to"), Search: c.Query("search"), Page: page, PageSize: size})
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": res.Expenses, "meta": response.NewPagination(res.Page, res.PageSize, res.Total), "total_amount": res.Amount})
}

// Expense handles GET /expenses/:id.
func (h *FinanceHandler) Expense(c *gin.Context) {
	if id, ok := h.id(c, "Expense not found."); ok {
		v, err := h.fin.Expense(c.Request.Context(), id)
		reply(c, v, err, false)
	}
}

// CreateExpense handles POST /expenses.
func (h *FinanceHandler) CreateExpense(c *gin.Context) {
	withBody(c, func(in service.ExpenseInput) {
		v, err := h.fin.CreateExpense(c.Request.Context(), middleware.CurrentUser(c), in)
		reply(c, v, err, true)
	})
}

// UpdateExpense handles PUT /expenses/:id.
func (h *FinanceHandler) UpdateExpense(c *gin.Context) {
	if id, ok := h.id(c, "Expense not found."); ok {
		withBody(c, func(in service.ExpenseInput) {
			v, err := h.fin.UpdateExpense(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// RecordExpense handles POST /expenses/:id/record.
func (h *FinanceHandler) RecordExpense(c *gin.Context) {
	if id, ok := h.id(c, "Expense not found."); ok {
		v, err := h.fin.RecordExpense(c.Request.Context(), middleware.CurrentUser(c), id)
		reply(c, v, err, false)
	}
}

// ReverseExpense handles POST /expenses/:id/reverse.
func (h *FinanceHandler) ReverseExpense(c *gin.Context) {
	if id, ok := h.id(c, "Expense not found."); ok {
		withBody(c, func(in service.ReasonInput) {
			v, err := h.fin.ReverseExpense(c.Request.Context(), middleware.CurrentUser(c), id, in)
			reply(c, v, err, false)
		})
	}
}

// DeleteExpense handles DELETE /expenses/:id (drafts only).
func (h *FinanceHandler) DeleteExpense(c *gin.Context) {
	if id, ok := h.id(c, "Expense not found."); ok {
		if err := h.fin.DeleteExpense(c.Request.Context(), middleware.CurrentUser(c), id); err != nil {
			response.Error(c, err)
			return
		}
		response.OK(c, gin.H{"id": id, "message": "Draft expense deleted."})
	}
}
