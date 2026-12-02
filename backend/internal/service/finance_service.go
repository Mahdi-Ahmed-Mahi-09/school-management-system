package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

const (
	financeNameMax    = 80
	financeRefMax     = 80
	financeTextMax    = 500
	financeDescMax    = 300
	financePaidToMax  = 120
	maxAllocations    = 50
	maxBulkStudents   = 500
	financeReportDays = 366
)

var (
	errInvoiceNotFound  = apperror.NotFound("Invoice not found.")
	errPaymentNotFound  = apperror.NotFound("Payment not found.")
	errAccountNotFound  = apperror.NotFound("Financial account not found.")
	errExpenseNotFound  = apperror.NotFound("Expense not found.")
	errDiscountNotFound = apperror.NotFound("Discount not found.")
)

// FinanceService manages invoices, payments, adjustments, accounts,
// expenses and financial reports (Feature 15). Payments are recorded
// manually; there is no payment gateway.
type FinanceService struct {
	repo     repository.FinanceRepository
	activity repository.ActivityRepository
	loc      *time.Location
	now      func() time.Time
	notifierHolder
}

// NewFinanceService creates a FinanceService; activity may be nil.
func NewFinanceService(repo repository.FinanceRepository, activity repository.ActivityRepository, loc *time.Location) *FinanceService {
	if loc == nil {
		loc = time.UTC
	}
	return &FinanceService{repo: repo, activity: activity, loc: loc, now: time.Now}
}

// today is the school's calendar date (UTC midnight).
func (s *FinanceService) today() time.Time {
	y, m, d := s.now().In(s.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (s *FinanceService) record(ctx context.Context, actor *models.User, action, entity string, id uuid.UUID, summary string, meta map[string]any) {
	if s.activity == nil {
		return
	}
	if len(summary) > 255 {
		summary = summary[:252] + "..."
	}
	if err := s.activity.Record(ctx, models.ActivityEntry{ActorID: &actor.ID, Action: action, EntityType: entity, EntityID: &id, Summary: summary, Metadata: meta}); err != nil {
		slog.Warn("could not record activity", "action", action, "error", err)
	}
}

func mapFinanceRepoError(err error) error {
	var appErr *apperror.Error
	switch {
	case errors.As(err, &appErr):
		return appErr
	case errors.Is(err, repository.ErrNotFound):
		return apperror.NotFound("Record not found.")
	case errors.Is(err, repository.ErrAccountNameTaken):
		msg := "A financial account with this name already exists."
		return apperror.Conflict("ACCOUNT_NAME_TAKEN", msg, map[string]string{"name": msg})
	case errors.Is(err, repository.ErrExpenseCategoryNameTaken):
		msg := "An expense category with this name already exists."
		return apperror.Conflict("EXPENSE_CATEGORY_NAME_TAKEN", msg, map[string]string{"name": msg})
	case errors.Is(err, repository.ErrDuplicateCharge):
		return apperror.Conflict("DUPLICATE_INVOICE", "One of these charges was billed at the same time by another request. Nothing was created; preview again.", nil)
	case errors.Is(err, repository.ErrDuplicateReference):
		msg := "This transaction reference is already recorded for another payment."
		return apperror.Conflict("DUPLICATE_REFERENCE", msg, map[string]string{"reference": msg})
	case errors.Is(err, repository.ErrAllocationTotal):
		return apperror.Conflict("ALLOCATION_MISMATCH", "The allocations must add up exactly to the payment amount. Nothing was recorded.", nil)
	case errors.Is(err, repository.ErrFinanceHistory):
		return apperror.Conflict("FINANCE_HISTORY_LOCKED", "Recorded financial history can't be changed or deleted. Use a cancellation, reversal or refund instead.", nil)
	case errors.Is(err, repository.ErrFinanceConflict):
		return apperror.Conflict("FINANCE_CHANGED", "This record was changed by someone else at the same time. Nothing was saved; reload and try again.", nil)
	default:
		return apperror.Internal(err)
	}
}

func financeError(status int, code, msg string, details map[string]string) error {
	return &apperror.Error{Status: status, Code: code, Message: msg, Details: details}
}

// parseAmount parses a required positive amount.
func parseAmount(errs validation.Errors, field string, raw json.Number) models.Money {
	m := parseMoneyField(errs, field, raw, true)
	if _, set := errs[field]; !set && m <= 0 {
		errs.Add(field, "Enter an amount greater than zero.")
	}
	return m
}

func parseOptionalDate(errs validation.Errors, field, raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	d, ok := validation.Date(errs, field, "Date", raw)
	if !ok {
		return nil
	}
	return &d
}

func parseKey(errs validation.Errors, raw string) uuid.UUID {
	k, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		errs.Add("idempotency_key", "Reload the form and try again (missing submission key).")
	}
	return k
}

func requiredReason(errs validation.Errors, raw string) string {
	r := validation.NormalizeText(raw)
	validation.Text(errs, "reason", "Reason", r, financeTextMax, true, true)
	return r
}

func optionalText(errs validation.Errors, field, label, raw string, max int) *string {
	v := optional(validation.NormalizeText(raw))
	if v != nil {
		validation.Text(errs, field, label, *v, max, false, true)
	}
	return v
}

// ---- financial accounts ----

// AccountInput is the body of POST/PUT /financial-accounts.
type AccountInput struct {
	Name           string      `json:"name"`
	AccountType    string      `json:"account_type"`
	Reference      string      `json:"reference"`
	OpeningBalance json.Number `json:"opening_balance"` // create only
}

// StatusInput is a body with a status.
type StatusInput struct {
	Status string `json:"status"`
}

// Accounts lists financial accounts with ledger balances.
func (s *FinanceService) Accounts(ctx context.Context) ([]models.FinancialAccount, error) {
	list, err := s.repo.Accounts(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return list, nil
}

func parseAccount(errs validation.Errors, in AccountInput) repository.AccountFields {
	f := repository.AccountFields{Name: validation.NormalizeName(in.Name)}
	validation.Text(errs, "name", "Account name", f.Name, financeNameMax, true, false)
	t, ok := models.ParseAccountType(in.AccountType)
	if !ok {
		errs.Add("account_type", "Choose cash, bank, mfs (mobile financial service) or other.")
	}
	f.Type = t
	f.Reference = optional(validation.NormalizeName(in.Reference))
	if f.Reference != nil {
		validation.Text(errs, "reference", "Account reference", *f.Reference, financeRefMax, false, false)
	}
	return f
}

// CreateAccount opens a financial account with an opening balance.
func (s *FinanceService) CreateAccount(ctx context.Context, actor *models.User, in AccountInput) (*models.FinancialAccount, error) {
	errs := validation.Errors{}
	f := parseAccount(errs, in)
	opening := parseMoneyField(errs, "opening_balance", in.OpeningBalance, false)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var id uuid.UUID
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		var err error
		id, err = tx.CreateAccount(ctx, f, opening, actor.ID)
		return err
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	s.record(ctx, actor, models.ActivityAccountCreated, "financial_account", id, fmt.Sprintf("Opened account %s with %s BDT", f.Name, opening), map[string]any{"opening_balance": opening.String()})
	return s.repo.Account(ctx, id)
}

// UpdateAccount renames an account; its opening balance never changes.
func (s *FinanceService) UpdateAccount(ctx context.Context, actor *models.User, id uuid.UUID, in AccountInput) (*models.FinancialAccount, error) {
	errs := validation.Errors{}
	f := parseAccount(errs, in)
	if strings.TrimSpace(string(in.OpeningBalance)) != "" {
		errs.Add("opening_balance", "The opening balance can't change; balances only move through recorded transactions.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error { return tx.UpdateAccount(ctx, id, f, actor.ID) })
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errAccountNotFound
	}
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	s.record(ctx, actor, models.ActivityAccountUpdated, "financial_account", id, "Updated account "+f.Name, nil)
	return s.repo.Account(ctx, id)
}

// SetAccountStatus activates or deactivates an account (accounts are never deleted).
func (s *FinanceService) SetAccountStatus(ctx context.Context, actor *models.User, id uuid.UUID, in StatusInput) (*models.FinancialAccount, error) {
	st, ok := models.ParseStatus(in.Status)
	if !ok {
		return nil, apperror.Validation(map[string]string{"status": "Choose active or inactive."})
	}
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error { return tx.SetAccountStatus(ctx, id, st, actor.ID) })
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errAccountNotFound
	}
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	a, err := s.repo.Account(ctx, id)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	s.record(ctx, actor, models.ActivityAccountUpdated, "financial_account", id, fmt.Sprintf("Marked account %s %s", a.Name, st), nil)
	return a, nil
}

// usableAccount locks an account that can take new transactions.
func usableAccount(ctx context.Context, tx repository.FinanceTx, id uuid.UUID, field string) (*models.FinancialAccount, error) {
	a, err := tx.LockAccount(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperror.Validation(map[string]string{field: "That financial account doesn't exist."})
	}
	if err != nil {
		return nil, err
	}
	if a.Status != models.StatusActive {
		return nil, apperror.Validation(map[string]string{field: a.Name + " is inactive and can't take new transactions."})
	}
	return a, nil
}

// spendable checks an account has the money for an outgoing transaction.
func spendable(a *models.FinancialAccount, amount models.Money, field string) error {
	if a.Balance < amount {
		msg := fmt.Sprintf("%s holds %s BDT, less than %s BDT.", a.Name, a.Balance, amount)
		return financeError(http.StatusConflict, "INSUFFICIENT_BALANCE", msg, map[string]string{field: msg})
	}
	return nil
}

// ---- expense categories ----

// ExpenseCategoryInput is the body of POST/PUT /expense-categories.
type ExpenseCategoryInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

// ExpenseCategories lists expense categories.
func (s *FinanceService) ExpenseCategories(ctx context.Context) ([]models.ExpenseCategory, error) {
	list, err := s.repo.ExpenseCategories(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return list, nil
}

// SaveExpenseCategory creates (id nil) or updates an expense category.
func (s *FinanceService) SaveExpenseCategory(ctx context.Context, actor *models.User, id *uuid.UUID, in ExpenseCategoryInput) ([]models.ExpenseCategory, error) {
	errs := validation.Errors{}
	name := validation.NormalizeName(in.Name)
	validation.Text(errs, "name", "Category name", name, financeNameMax, true, false)
	desc := optionalText(errs, "description", "Description", in.Description, financeDescMax)
	st := models.StatusActive
	if strings.TrimSpace(in.Status) != "" {
		var ok bool
		if st, ok = models.ParseStatus(in.Status); !ok {
			errs.Add("status", "Choose active or inactive.")
		}
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var saved uuid.UUID
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		var err error
		saved, err = tx.SaveExpenseCategory(ctx, id, name, desc, st, actor.ID)
		return err
	})
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperror.NotFound("Expense category not found.")
	}
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	s.record(ctx, actor, models.ActivityExpenseCategory, "expense_category", saved, "Saved expense category "+name, nil)
	return s.ExpenseCategories(ctx)
}

// ---- expenses ----

// ExpenseInput is the body of POST/PUT /expenses.
type ExpenseInput struct {
	CategoryID     string      `json:"category_id"`
	Description    string      `json:"description"`
	Amount         json.Number `json:"amount"`
	ExpenseDate    string      `json:"expense_date"`
	AccountID      string      `json:"account_id"`
	PaidTo         string      `json:"paid_to"`
	Method         string      `json:"method"`
	Reference      string      `json:"reference"`
	Remarks        string      `json:"remarks"`
	Record         bool        `json:"record"`          // record now (otherwise a draft)
	IdempotencyKey string      `json:"idempotency_key"` // create only
	Version        int         `json:"version"`         // update only
}

// ReasonInput is a body with a reason.
type ReasonInput struct {
	Reason string `json:"reason"`
}

// ListExpensesInput holds raw listing parameters.
type ListExpensesInput struct {
	CategoryID, AccountID, Status, From, To, Search string
	Page, PageSize                                  int
}

// ExpenseList is a page of expenses with the recorded total.
type ExpenseList struct {
	Expenses []models.Expense
	Total    int
	Page     int
	PageSize int
	Amount   models.Money
}

func (s *FinanceService) parseExpense(errs validation.Errors, in ExpenseInput) repository.ExpenseFields {
	f := repository.ExpenseFields{
		CategoryID:  parseRequiredID(errs, "category_id", in.CategoryID, "Choose an expense category."),
		AccountID:   parseRequiredID(errs, "account_id", in.AccountID, "Choose the account the money was paid from."),
		Description: validation.NormalizeText(in.Description),
	}
	validation.Text(errs, "description", "Description", f.Description, financeDescMax, true, true)
	f.Amount = parseAmount(errs, "amount", in.Amount)
	if d, ok := validation.Date(errs, "expense_date", "Expense date", strings.TrimSpace(in.ExpenseDate)); ok {
		if d.After(s.today()) {
			errs.Add("expense_date", "Expenses can't be dated in the future.")
		}
		f.ExpenseDate = d
	}
	m, ok := models.ParsePaymentMethod(in.Method)
	if !ok {
		errs.Add("method", "Choose how it was paid.")
	}
	f.Method = m
	f.PaidTo = optional(validation.NormalizeName(in.PaidTo))
	if f.PaidTo != nil {
		validation.Text(errs, "paid_to", "Paid to", *f.PaidTo, financePaidToMax, false, false)
	}
	f.Reference = optional(validation.NormalizeName(in.Reference))
	if f.Reference != nil {
		validation.Text(errs, "reference", "Reference", *f.Reference, financeRefMax, false, false)
	}
	f.Remarks = optionalText(errs, "remarks", "Remarks", in.Remarks, financeTextMax)
	return f
}

// Expenses lists expenses.
func (s *FinanceService) Expenses(ctx context.Context, in ListExpensesInput) (*ExpenseList, error) {
	errs := validation.Errors{}
	f := repository.ExpenseFilter{
		CategoryID: optionalID(errs, "category_id", in.CategoryID), AccountID: optionalID(errs, "account_id", in.AccountID),
		From: parseOptionalDate(errs, "from", in.From), To: parseOptionalDate(errs, "to", in.To), Search: strings.TrimSpace(in.Search),
	}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st := models.ExpenseStatus(strings.ToLower(raw))
		if st != models.ExpenseDraft && st != models.ExpenseRecorded && st != models.ExpenseReversed {
			errs.Add("status", "Choose draft, recorded or reversed.")
		}
		f.Status = &st
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, sum, err := s.repo.Expenses(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &ExpenseList{Expenses: list, Total: total, Page: f.Page, PageSize: f.PageSize, Amount: sum}, nil
}

// Expense returns one expense.
func (s *FinanceService) Expense(ctx context.Context, id uuid.UUID) (*models.Expense, error) {
	e, err := s.repo.Expense(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errExpenseNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return e, nil
}

// recordExpense moves a draft to recorded and takes the money out of its account.
func recordExpense(ctx context.Context, tx repository.FinanceTx, e *models.Expense, actorID uuid.UUID) error {
	a, err := usableAccount(ctx, tx, e.Account.ID, "account_id")
	if err != nil {
		return err
	}
	if err := spendable(a, e.Amount, "amount"); err != nil {
		return err
	}
	if err := tx.RecordExpense(ctx, e.ID, actorID); err != nil {
		return err
	}
	date, _ := time.Parse(models.DateLayout, e.ExpenseDate)
	return tx.InsertTransaction(ctx, repository.NewTransaction{Date: date, Type: models.TxnExpense, AccountID: a.ID, Amount: e.Amount,
		ReferenceType: "expense", ReferenceID: e.ID, Description: fmt.Sprintf("Expense %s: %s", e.Number, e.Description), ActorID: actorID})
}

// CreateExpense saves a draft expense, or records it straight away.
// Resubmitting the same idempotency key returns the first expense.
func (s *FinanceService) CreateExpense(ctx context.Context, actor *models.User, in ExpenseInput) (*models.Expense, error) {
	errs := validation.Errors{}
	f := s.parseExpense(errs, in)
	key := parseKey(errs, in.IdempotencyKey)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var id uuid.UUID
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		if prev, err := tx.ExpenseByKey(ctx, key); err != nil || prev != nil {
			if prev != nil {
				id = prev.ID
			}
			return err
		}
		if _, err := usableAccount(ctx, tx, f.AccountID, "account_id"); err != nil {
			return err
		}
		number, err := tx.NextNumber(ctx, repository.NumberExpense, f.ExpenseDate)
		if err != nil {
			return err
		}
		if id, err = tx.InsertExpense(ctx, number, f, key, actor.ID); err != nil {
			return err
		}
		if in.Record {
			e, err := tx.LockExpense(ctx, id)
			if err != nil {
				return err
			}
			return recordExpense(ctx, tx, e, actor.ID)
		}
		return nil
	})
	if err != nil {
		return nil, mapExpenseError(err)
	}
	e, err := s.Expense(ctx, id)
	if err != nil {
		return nil, err
	}
	s.record(ctx, actor, models.ActivityExpenseCreated, "expense", id, fmt.Sprintf("%s expense %s: %s BDT for %s", map[bool]string{true: "Recorded", false: "Drafted"}[e.Status == models.ExpenseRecorded], e.Number, e.Amount, e.Description), nil)
	return e, nil
}

func mapExpenseError(err error) error {
	if errors.Is(err, repository.ErrFinanceConflict) {
		return apperror.Validation(map[string]string{"category_id": "Check the expense category and account; one of them doesn't exist."})
	}
	return mapFinanceRepoError(err)
}

// UpdateExpense changes a draft expense.
func (s *FinanceService) UpdateExpense(ctx context.Context, actor *models.User, id uuid.UUID, in ExpenseInput) (*models.Expense, error) {
	errs := validation.Errors{}
	f := s.parseExpense(errs, in)
	if in.Version < 1 {
		errs.Add("version", "Reload the expense and try again.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		cur, err := tx.LockExpense(ctx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return errExpenseNotFound
		}
		if err != nil {
			return err
		}
		if cur.Status != models.ExpenseDraft {
			return financeError(http.StatusConflict, "EXPENSE_RECORDED", "Recorded expenses can't be edited. Reverse it and record a corrected expense.", nil)
		}
		if cur.Version != in.Version {
			return repository.ErrFinanceConflict
		}
		if _, err := usableAccount(ctx, tx, f.AccountID, "account_id"); err != nil {
			return err
		}
		return tx.UpdateExpense(ctx, id, in.Version, f, actor.ID)
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	return s.Expense(ctx, id)
}

// RecordExpense records a draft: the amount leaves its account.
func (s *FinanceService) RecordExpense(ctx context.Context, actor *models.User, id uuid.UUID) (*models.Expense, error) {
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		e, err := tx.LockExpense(ctx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return errExpenseNotFound
		}
		if err != nil {
			return err
		}
		if e.Status != models.ExpenseDraft {
			return financeError(http.StatusConflict, "EXPENSE_RECORDED", "This expense is already recorded.", nil)
		}
		return recordExpense(ctx, tx, e, actor.ID)
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	e, err := s.Expense(ctx, id)
	if err == nil {
		s.record(ctx, actor, models.ActivityExpenseRecorded, "expense", id, fmt.Sprintf("Recorded expense %s: %s BDT", e.Number, e.Amount), nil)
	}
	return e, err
}

// ReverseExpense reverses a recorded expense: the money returns to its account.
func (s *FinanceService) ReverseExpense(ctx context.Context, actor *models.User, id uuid.UUID, in ReasonInput) (*models.Expense, error) {
	errs := validation.Errors{}
	reason := requiredReason(errs, in.Reason)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		e, err := tx.LockExpense(ctx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return errExpenseNotFound
		}
		if err != nil {
			return err
		}
		if e.Status != models.ExpenseRecorded {
			return financeError(http.StatusConflict, "EXPENSE_NOT_RECORDED", "Only recorded expenses can be reversed; drafts can be edited or deleted.", nil)
		}
		if _, err := tx.LockAccount(ctx, e.Account.ID); err != nil {
			return err
		}
		if err := tx.ReverseExpense(ctx, id, reason, actor.ID); err != nil {
			return err
		}
		return tx.InsertTransaction(ctx, repository.NewTransaction{Date: s.today(), Type: models.TxnExpenseReversal, AccountID: e.Account.ID, Amount: e.Amount,
			ReferenceType: "expense", ReferenceID: e.ID, Description: fmt.Sprintf("Reversal of expense %s: %s", e.Number, reason), ActorID: actor.ID})
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	e, err := s.Expense(ctx, id)
	if err == nil {
		s.record(ctx, actor, models.ActivityExpenseReversed, "expense", id, fmt.Sprintf("Reversed expense %s (%s BDT)", e.Number, e.Amount), map[string]any{"reason": reason})
	}
	return e, err
}

// DeleteExpense deletes a draft (recorded expenses are permanent).
func (s *FinanceService) DeleteExpense(ctx context.Context, actor *models.User, id uuid.UUID) error {
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		e, err := tx.LockExpense(ctx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return errExpenseNotFound
		}
		if err != nil {
			return err
		}
		if e.Status != models.ExpenseDraft {
			return financeError(http.StatusConflict, "EXPENSE_RECORDED", "Recorded expenses are kept as history. Reverse it instead.", nil)
		}
		return tx.DeleteExpense(ctx, id)
	})
	if err != nil {
		return mapFinanceRepoError(err)
	}
	return nil
}
