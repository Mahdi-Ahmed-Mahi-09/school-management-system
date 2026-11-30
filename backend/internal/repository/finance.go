package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

var (
	ErrAccountNameTaken         = errors.New("financial account name already exists")
	ErrExpenseCategoryNameTaken = errors.New("expense category name already exists")
	// ErrDuplicateCharge: a student is already billed for that fee and period.
	ErrDuplicateCharge = errors.New("charge already billed")
	// ErrDuplicateReference: the transaction reference is already recorded.
	ErrDuplicateReference = errors.New("transaction reference already recorded")
	// ErrFinanceHistory: a database guard refused to change financial history.
	ErrFinanceHistory = errors.New("financial history can't be changed")
	// ErrFinanceConflict: a concurrent change or an inconsistent amount; nothing was saved.
	ErrFinanceConflict = errors.New("financial record changed concurrently")
	// ErrAllocationTotal: allocations don't add up to the payment.
	ErrAllocationTotal = errors.New("allocations don't add up to the payment")
	// ErrAccountInUse: transactions or documents reference the account.
	ErrAccountInUse = errors.New("financial account in use")
)

// Number kinds for NextNumber.
const (
	NumberInvoice     = "INV"
	NumberPayment     = "PAY"
	NumberReceipt     = "RCPT"
	NumberRefund      = "RFD"
	NumberExpense     = "EXP"
	NumberTransaction = "TXN"
)

// InvoiceFilter controls invoice listings.
type InvoiceFilter struct {
	AcademicYearID, ClassID, SectionID, StudentID, CategoryID *uuid.UUID
	Status                                                    *models.InvoiceStatus // overdue is derived with Today
	PeriodKey                                                 string
	IssueFrom, IssueTo, DueFrom, DueTo                        *time.Time
	Search                                                    string
	Today                                                     time.Time
	OpenOnly                                                  bool // unpaid or partially paid
	Page, PageSize                                            int
}

// PaymentFilter controls payment listings.
type PaymentFilter struct {
	StudentID, AccountID *uuid.UUID
	Method               *models.PaymentMethod
	Status               *models.PaymentStatus
	From, To             *time.Time
	Unverified           bool
	Search               string
	Page, PageSize       int
}

// RefundFilter controls refund listings.
type RefundFilter struct {
	Kind           string
	From, To       *time.Time
	Search         string
	Page, PageSize int
}

// ExpenseFilter controls expense listings.
type ExpenseFilter struct {
	CategoryID, AccountID *uuid.UUID
	Status                *models.ExpenseStatus
	From, To              *time.Time
	Search                string
	Page, PageSize        int
}

// TransactionFilter controls ledger listings.
type TransactionFilter struct {
	AccountID      *uuid.UUID
	From, To       *time.Time
	Page, PageSize int
}

// DueFilter controls the dues list.
type DueFilter struct {
	AcademicYearID, ClassID, SectionID *uuid.UUID
	DueBefore                          *time.Time
	OverdueOnly                        bool
	Search                             string
	Today                              time.Time
	Page, PageSize                     int
}

// AccountFields are the editable fields of an account.
type AccountFields struct {
	Name      string
	Type      models.AccountType
	Reference *string
}

// ExpenseFields are the editable fields of an expense.
type ExpenseFields struct {
	CategoryID  uuid.UUID
	Description string
	Amount      models.Money
	ExpenseDate time.Time
	AccountID   uuid.UUID
	PaidTo      *string
	Method      models.PaymentMethod
	Reference   *string
	Remarks     *string
}

// NewTransaction is a ledger entry to insert.
type NewTransaction struct {
	Date          time.Time
	Type          string
	AccountID     uuid.UUID
	Amount        models.Money
	ReferenceType string
	ReferenceID   uuid.UUID
	Description   string
	ActorID       uuid.UUID
}

// BillingEnrollment is an enrollment considered for invoicing.
type BillingEnrollment struct {
	EnrollmentID uuid.UUID
	Student      models.FinanceStudent
	RollNumber   int
	SectionID    uuid.UUID
	SectionName  string
	Status       string
}

// BillingContext is what invoice generation needs, read under the scope lock.
type BillingContext struct {
	Year     *models.YearRef
	Class    *models.NamedRef
	Section  *models.NamedRef // the requested section (nil: whole class)
	Eligible []BillingEnrollment
	// Others: requested enrollments that are not eligible (id → reason).
	Others map[uuid.UUID]string
	// Structures: published structures of the year and class, with items.
	Structures []PublishedStructure
	// Billed: active charges, key "enrollment|category|ref" → invoice number.
	Billed map[string]string
}

// PublishedStructure is a published fee structure with its items.
type PublishedStructure struct {
	Structure models.FeeStructure
	Items     []models.FeeItem
}

// NewInvoiceItem is a charge of a new invoice.
type NewInvoiceItem struct {
	FeeStructureItemID uuid.UUID
	CategoryID         uuid.UUID
	CategoryName       string
	CategoryCode       string
	Frequency          models.BillingFrequency
	InstallmentID      *uuid.UUID
	Description        string
	BillingRef         string
	Amount             models.Money
}

// NewInvoice is an invoice to insert.
type NewInvoice struct {
	Number         string
	EnrollmentID   uuid.UUID
	StudentID      uuid.UUID
	AcademicYearID uuid.UUID
	ClassID        uuid.UUID
	SectionID      uuid.UUID
	RollNumber     int
	StructureID    uuid.UUID
	PeriodKey      string
	PeriodLabel    string
	IssueDate      time.Time
	DueDate        time.Time
	Notes          *string
	GenerationID   uuid.UUID
	Items          []NewInvoiceItem
	ActorID        uuid.UUID
}

// NewPayment is a payment to insert with its allocations.
type NewPayment struct {
	Number, Receipt string
	StudentID       uuid.UUID
	PaymentDate     time.Time
	Method          models.PaymentMethod
	AccountID       uuid.UUID
	Amount          models.Money
	Reference       *string
	Status          models.PaymentStatus
	Verified        bool
	IdempotencyKey  uuid.UUID
	Remarks         *string
	Allocations     map[uuid.UUID]models.Money // invoice → amount
	ActorID         uuid.UUID
}

// NewRefund is a refund or reversal to insert.
type NewRefund struct {
	Number     string
	PaymentID  uuid.UUID
	Kind       string
	Amount     models.Money
	Reason     string
	Method     models.PaymentMethod
	AccountID  uuid.UUID
	RefundDate time.Time
	// Allocations: payment allocation → amount taken back.
	Allocations map[uuid.UUID]models.Money
	ActorID     uuid.UUID
}

// FinanceTx is a database transaction for financial writes. Lock methods
// take row locks, so checks and writes see a consistent state.
type FinanceTx interface {
	NextNumber(ctx context.Context, kind string, date time.Time) (string, error)
	LockAccount(ctx context.Context, id uuid.UUID) (*models.FinancialAccount, error)
	InsertTransaction(ctx context.Context, t NewTransaction) error

	CreateAccount(ctx context.Context, f AccountFields, opening models.Money, actorID uuid.UUID) (uuid.UUID, error)
	UpdateAccount(ctx context.Context, id uuid.UUID, f AccountFields, actorID uuid.UUID) error
	SetAccountStatus(ctx context.Context, id uuid.UUID, st models.Status, actorID uuid.UUID) error

	SaveExpenseCategory(ctx context.Context, id *uuid.UUID, name string, description *string, status models.Status, actorID uuid.UUID) (uuid.UUID, error)
	LockExpense(ctx context.Context, id uuid.UUID) (*models.Expense, error)
	ExpenseByKey(ctx context.Context, key uuid.UUID) (*models.Expense, error)
	InsertExpense(ctx context.Context, number string, f ExpenseFields, key uuid.UUID, actorID uuid.UUID) (uuid.UUID, error)
	UpdateExpense(ctx context.Context, id uuid.UUID, version int, f ExpenseFields, actorID uuid.UUID) error
	RecordExpense(ctx context.Context, id uuid.UUID, actorID uuid.UUID) error
	ReverseExpense(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error
	DeleteExpense(ctx context.Context, id uuid.UUID) error

	// LockScope serialises invoice generation for a class in a year.
	LockScope(ctx context.Context, yearID, classID uuid.UUID) error
	BillingContext(ctx context.Context, yearID, classID uuid.UUID, sectionID *uuid.UUID, enrollmentIDs []uuid.UUID) (*BillingContext, error)
	// EnrollmentScope returns an enrollment's academic year and class.
	EnrollmentScope(ctx context.Context, enrollmentID uuid.UUID) (yearID, classID uuid.UUID, err error)
	InsertInvoice(ctx context.Context, inv NewInvoice) (uuid.UUID, error)
	// LockInvoices locks invoices in id order (no deadlocks between payments).
	LockInvoices(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*models.Invoice, error)
	// AdjustInvoice changes balances and recomputes the status.
	AdjustInvoice(ctx context.Context, id uuid.UUID, paid, pending, discount models.Money, actorID uuid.UUID) error
	CancelInvoice(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error
	InsertDiscount(ctx context.Context, d models.InvoiceDiscount, studentID uuid.UUID, actorID uuid.UUID) (uuid.UUID, error)
	LockDiscount(ctx context.Context, id uuid.UUID) (*models.InvoiceDiscount, error)
	ReverseDiscount(ctx context.Context, id uuid.UUID, reason string, actorID uuid.UUID) error

	PaymentByKey(ctx context.Context, key uuid.UUID) (*models.Payment, error)
	InsertPayment(ctx context.Context, p NewPayment) (uuid.UUID, error)
	LockPayment(ctx context.Context, id uuid.UUID) (*models.Payment, error)
	SetPaymentStatus(ctx context.Context, id uuid.UUID, st models.PaymentStatus, reason *string, actorID uuid.UUID) error
	VerifyPayment(ctx context.Context, id uuid.UUID, actorID uuid.UUID) error
	InsertRefund(ctx context.Context, r NewRefund) (uuid.UUID, error)
}

// FinanceRepository persists invoices, payments, accounts and expenses.
type FinanceRepository interface {
	InTx(ctx context.Context, fn func(tx FinanceTx) error) error

	Accounts(ctx context.Context) ([]models.FinancialAccount, error)
	Account(ctx context.Context, id uuid.UUID) (*models.FinancialAccount, error)
	ExpenseCategories(ctx context.Context) ([]models.ExpenseCategory, error)
	Expenses(ctx context.Context, f ExpenseFilter) ([]models.Expense, int, models.Money, error)
	Expense(ctx context.Context, id uuid.UUID) (*models.Expense, error)
	Transactions(ctx context.Context, f TransactionFilter) ([]models.FinanceTransaction, int, error)

	Invoices(ctx context.Context, f InvoiceFilter) ([]models.Invoice, int, error)
	InvoiceStats(ctx context.Context, f InvoiceFilter) (*InvoiceStats, error)
	Invoice(ctx context.Context, id uuid.UUID) (*models.Invoice, error)
	InvoiceItems(ctx context.Context, invoiceID uuid.UUID) ([]models.InvoiceItem, error)
	Discounts(ctx context.Context, invoiceID, studentID *uuid.UUID) ([]models.InvoiceDiscount, error)
	InvoicePayments(ctx context.Context, invoiceID uuid.UUID) ([]InvoicePayment, error)

	Payments(ctx context.Context, f PaymentFilter) ([]models.Payment, int, error)
	Payment(ctx context.Context, id uuid.UUID) (*models.Payment, error)
	PaymentByReceipt(ctx context.Context, receipt string) (*models.Payment, error)
	Refunds(ctx context.Context, f RefundFilter) ([]models.Refund, int, error)
	PaymentRefunds(ctx context.Context, paymentID uuid.UUID) ([]models.Refund, error)

	FinanceStudent(ctx context.Context, id uuid.UUID) (*StudentFinanceInfo, error)
	Ledger(ctx context.Context, studentID uuid.UUID, yearID *uuid.UUID, from, to *time.Time) ([]LedgerEntry, error)
	Dues(ctx context.Context, f DueFilter) ([]StudentDue, int, error)
	DueSummary(ctx context.Context, f DueFilter) (*DueSummary, error)

	Dashboard(ctx context.Context, today time.Time) (*FinanceDashboard, error)
	DailyCollection(ctx context.Context, from, to time.Time, accountID *uuid.UUID) ([]DailyCollection, error)
	MonthlyCollection(ctx context.Context, from, to time.Time) ([]MonthlyCollection, error)
	ClassWise(ctx context.Context, yearID uuid.UUID, today time.Time) ([]ClassCollection, error)
	StudentWise(ctx context.Context, yearID uuid.UUID, classID, sectionID *uuid.UUID) ([]StudentFinance, error)
	CategoryWise(ctx context.Context, yearID *uuid.UUID, from, to *time.Time) ([]CategoryCollection, error)
	ExpenseReport(ctx context.Context, from, to time.Time, accountID *uuid.UUID) ([]ExpenseGroup, error)
	IncomeExpense(ctx context.Context, from, to time.Time) (*IncomeExpense, error)
	Cashbook(ctx context.Context, from, to time.Time, accountID *uuid.UUID) (*Cashbook, error)
	// FeeSummary feeds the admin dashboard's fee panel.
	FeeSummary(ctx context.Context, today time.Time, months int) (*models.FeeSummary, error)
}

// InvoiceStats counts invoices for the list page.
type InvoiceStats struct {
	Total         int          `json:"total"`
	Unpaid        int          `json:"unpaid"`
	PartiallyPaid int          `json:"partially_paid"`
	Paid          int          `json:"paid"`
	Cancelled     int          `json:"cancelled"`
	Overdue       int          `json:"overdue"`
	NetPayable    models.Money `json:"net_payable"`
	Collected     models.Money `json:"collected"`
	Outstanding   models.Money `json:"outstanding"`
	OverdueAmount models.Money `json:"overdue_amount"`
}

// InvoicePayment is a payment applied to an invoice.
type InvoicePayment struct {
	PaymentID     uuid.UUID            `json:"payment_id"`
	PaymentNumber string               `json:"payment_number"`
	ReceiptNumber string               `json:"receipt_number"`
	PaymentDate   string               `json:"payment_date"`
	Method        models.PaymentMethod `json:"method"`
	Status        models.PaymentStatus `json:"status"`
	Amount        models.Money         `json:"amount"`
	Refunded      models.Money         `json:"refunded"`
}

// StudentFinanceInfo is a student with their current (latest) placement.
type StudentFinanceInfo struct {
	Student      models.FinanceStudent `json:"student"`
	EnrollmentID *uuid.UUID            `json:"enrollment_id"`
	AcademicYear *models.NamedRef      `json:"academic_year"`
	Class        *models.NamedRef      `json:"class"`
	Section      *models.NamedRef      `json:"section"`
	RollNumber   *int                  `json:"roll_number"`
}

// LedgerEntry is one line of a student's fee ledger.
type LedgerEntry struct {
	Date          string       `json:"date"`
	At            time.Time    `json:"-"`
	Type          string       `json:"type"` // invoice, discount, discount_reversal, payment, refund, reversal, cancellation, cheque_pending, cheque_bounced
	InvoiceNumber *string      `json:"invoice_number"`
	ReceiptNumber *string      `json:"receipt_number"`
	Reference     *string      `json:"reference"` // refund number
	Description   string       `json:"description"`
	Charge        models.Money `json:"charge"`
	Payment       models.Money `json:"payment"`
	Discount      models.Money `json:"discount"`
	Balance       models.Money `json:"balance"`
}

// StudentDue is a student with an outstanding balance.
type StudentDue struct {
	Student       models.FinanceStudent `json:"student"`
	AcademicYear  models.NamedRef       `json:"academic_year"`
	Class         models.NamedRef       `json:"class"`
	Section       models.NamedRef       `json:"section"`
	RollNumber    int                   `json:"roll_number"`
	Invoices      int                   `json:"open_invoices"`
	Outstanding   models.Money          `json:"outstanding"`
	OverdueAmount models.Money          `json:"overdue_amount"`
	OldestDue     string                `json:"oldest_due_date"`
}

// DueSummary totals outstanding balances.
type DueSummary struct {
	Outstanding    models.Money `json:"outstanding"`
	OverdueAmount  models.Money `json:"overdue_amount"`
	Students       int          `json:"students_with_dues"`
	Unpaid         int          `json:"unpaid_invoices"`
	PartiallyPaid  int          `json:"partially_paid_invoices"`
	OverdueInvoice int          `json:"overdue_invoices"`
}

// MonthMoney is an amount for a month (YYYY-MM).
type MonthMoney struct {
	Month  string       `json:"month"`
	Amount models.Money `json:"amount"`
}

// NamedMoney is an amount for a name.
type NamedMoney struct {
	Name   string       `json:"name"`
	Amount models.Money `json:"amount"`
}

// FinanceDashboard is the finance overview.
type FinanceDashboard struct {
	Today              string                    `json:"today"`
	Invoiced           models.Money              `json:"total_invoiced"`
	CollectedToday     models.Money              `json:"collected_today"`
	CollectedThisMonth models.Money              `json:"collected_this_month"`
	RefundsThisMonth   models.Money              `json:"refunds_this_month"`
	ExpensesThisMonth  models.Money              `json:"expenses_this_month"`
	NetCashFlowMonth   models.Money              `json:"net_cash_flow_this_month"`
	Outstanding        models.Money              `json:"outstanding"`
	Overdue            models.Money              `json:"overdue"`
	PendingCheques     models.Money              `json:"pending_cheques"`
	Collection         []MonthMoney              `json:"monthly_collection"`
	Expenses           []MonthMoney              `json:"monthly_expenses"`
	ByCategory         []NamedMoney              `json:"collection_by_category"`
	RecentPayments     []models.Payment          `json:"recent_payments"`
	RecentExpenses     []models.Expense          `json:"recent_expenses"`
	RecentRefunds      []models.Refund           `json:"recent_refunds"`
	RecentInvoices     []models.Invoice          `json:"recent_invoices"`
	Accounts           []models.FinancialAccount `json:"accounts"`
}

// DailyCollection is one day's collections.
type DailyCollection struct {
	Date      string       `json:"date"`
	Payments  int          `json:"payments"`
	Collected models.Money `json:"collected"`
	Refunded  models.Money `json:"refunded"`
	ByMethod  []NamedMoney `json:"by_method"`
	ByAccount []NamedMoney `json:"by_account"`
}

// MonthlyCollection is one month's invoicing and collection.
type MonthlyCollection struct {
	Month        string       `json:"month"`
	Invoiced     models.Money `json:"invoiced"`
	Collected    models.Money `json:"collected"`
	Refunded     models.Money `json:"refunded"`
	Outstanding  models.Money `json:"outstanding"` // of invoices issued that month, now
	Transactions int          `json:"transactions"`
}

// ClassCollection is invoicing and collection of a class section.
type ClassCollection struct {
	AcademicYear models.NamedRef `json:"academic_year"`
	Class        models.NamedRef `json:"class"`
	Section      models.NamedRef `json:"section"`
	Students     int             `json:"students"`
	Invoiced     models.Money    `json:"invoiced"` // net payable
	Collected    models.Money    `json:"collected"`
	Outstanding  models.Money    `json:"outstanding"`
	Overdue      models.Money    `json:"overdue"`
}

// StudentFinance is a student's totals.
type StudentFinance struct {
	Student     models.FinanceStudent `json:"student"`
	Class       models.NamedRef       `json:"class"`
	Section     models.NamedRef       `json:"section"`
	RollNumber  int                   `json:"roll_number"`
	Invoices    int                   `json:"invoices"`
	Charged     models.Money          `json:"charged"`
	Discounts   models.Money          `json:"discounts"`
	Paid        models.Money          `json:"paid"`
	Refunded    models.Money          `json:"refunded"`
	Outstanding models.Money          `json:"outstanding"`
}

// CategoryCollection is invoicing and collection of a fee category.
// Within an invoice, payments settle items in order and discounts reduce
// the last items first, so per-category amounts are exact.
type CategoryCollection struct {
	Category    string       `json:"category"`
	Code        string       `json:"code"`
	Invoiced    models.Money `json:"invoiced"`
	Discounts   models.Money `json:"discounts"`
	Collected   models.Money `json:"collected"`
	Outstanding models.Money `json:"outstanding"`
}

// ExpenseGroup totals expenses by category and account.
type ExpenseGroup struct {
	Category string       `json:"category"`
	Account  string       `json:"account"`
	Count    int          `json:"count"`
	Amount   models.Money `json:"amount"`
	First    string       `json:"first_date"`
	Last     string       `json:"last_date"`
}

// IncomeExpense summarises cash flow over a period.
type IncomeExpense struct {
	From, To         string       `json:"-"`
	Collections      models.Money `json:"student_collections"`
	Refunds          models.Money `json:"refunds"`
	Reversals        models.Money `json:"reversals"`
	Expenses         models.Money `json:"expenses"`
	ExpenseReversals models.Money `json:"expense_reversals"`
	NetCashFlow      models.Money `json:"net_cash_flow"`
	Invoiced         models.Money `json:"invoiced"` // charges issued, not cash
}

// CashbookDay is one day of the cashbook.
type CashbookDay struct {
	Date     string       `json:"date"`
	Opening  models.Money `json:"opening"`
	Receipts models.Money `json:"receipts"`
	Refunds  models.Money `json:"refunds"` // refunds and payment reversals
	Expenses models.Money `json:"expenses"`
	Other    models.Money `json:"other_in"` // expense reversals
	Closing  models.Money `json:"closing"`
}

// Cashbook is a period of the ledger for one account or all accounts.
type Cashbook struct {
	From, To     string                      `json:"-"`
	Account      *models.AccountRef          `json:"account"`
	Opening      models.Money                `json:"opening"`
	Receipts     models.Money                `json:"receipts"`
	Refunds      models.Money                `json:"refunds"`
	Expenses     models.Money                `json:"expenses"`
	Other        models.Money                `json:"other_in"`
	Closing      models.Money                `json:"closing"`
	Days         []CashbookDay               `json:"days"`
	Transactions []models.FinanceTransaction `json:"transactions"`
}
