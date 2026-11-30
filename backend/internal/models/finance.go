package models

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// PaymentMethod is how money was paid. Every method is recorded manually:
// there is no payment gateway and no credentials are ever stored.
type PaymentMethod string

const (
	PayCash         PaymentMethod = "cash"
	PayBankTransfer PaymentMethod = "bank_transfer"
	PayCheque       PaymentMethod = "cheque"
	PayBkash        PaymentMethod = "bkash_manual"
	PayNagad        PaymentMethod = "nagad_manual"
	PayRocket       PaymentMethod = "rocket_manual"
	PayOther        PaymentMethod = "other"
)

// PaymentMethods lists every method in display order.
var PaymentMethods = []PaymentMethod{PayCash, PayBankTransfer, PayCheque, PayBkash, PayNagad, PayRocket, PayOther}

// ParsePaymentMethod parses a method case-insensitively.
func ParsePaymentMethod(s string) (PaymentMethod, bool) {
	m := PaymentMethod(strings.ToLower(strings.TrimSpace(s)))
	for _, v := range PaymentMethods {
		if m == v {
			return m, true
		}
	}
	return m, false
}

// NeedsReference reports whether the method has a transaction reference
// (cheque number, bank or mobile wallet transaction ID).
func (m PaymentMethod) NeedsReference() bool {
	return m == PayBankTransfer || m == PayCheque || m == PayBkash || m == PayNagad || m == PayRocket
}

// NeedsVerification reports whether an administrator confirms the money
// arrived (bank and mobile wallet payments). Cash is verified on receipt;
// cheques are cleared or bounced instead.
func (m PaymentMethod) NeedsVerification() bool {
	return m == PayBankTransfer || m == PayBkash || m == PayNagad || m == PayRocket || m == PayOther
}

// Label names the method for messages.
func (m PaymentMethod) Label() string {
	switch m {
	case PayBankTransfer:
		return "bank transfer"
	case PayBkash:
		return "bKash"
	case PayNagad:
		return "Nagad"
	case PayRocket:
		return "Rocket"
	}
	return string(m)
}

// InvoiceStatus is an invoice's payment state. Overdue is not stored: it is
// derived from the due date and the balance.
type InvoiceStatus string

const (
	InvoiceUnpaid        InvoiceStatus = "unpaid"
	InvoicePartiallyPaid InvoiceStatus = "partially_paid"
	InvoicePaid          InvoiceStatus = "paid"
	InvoiceCancelled     InvoiceStatus = "cancelled"
	InvoiceOverdue       InvoiceStatus = "overdue" // filter and display only
)

// InvoiceStatusFor is the status matching an invoice's amounts.
func InvoiceStatusFor(subtotal, discount, paid Money) InvoiceStatus {
	switch {
	case paid == subtotal-discount:
		return InvoicePaid
	case paid > 0:
		return InvoicePartiallyPaid
	}
	return InvoiceUnpaid
}

// PaymentStatus is a payment's state.
type PaymentStatus string

const (
	PaymentCompleted         PaymentStatus = "completed"
	PaymentPendingClearance  PaymentStatus = "pending_clearance"
	PaymentBounced           PaymentStatus = "bounced"
	PaymentPartiallyRefunded PaymentStatus = "partially_refunded"
	PaymentRefunded          PaymentStatus = "refunded"
	PaymentReversed          PaymentStatus = "reversed"
)

// Collected reports whether the payment's money was received (and not all returned).
func (s PaymentStatus) Collected() bool {
	return s == PaymentCompleted || s == PaymentPartiallyRefunded
}

// AccountType is the kind of financial account.
type AccountType string

const (
	AccountCash  AccountType = "cash"
	AccountBank  AccountType = "bank"
	AccountMFS   AccountType = "mfs"
	AccountOther AccountType = "other"
)

// ParseAccountType parses an account type.
func ParseAccountType(s string) (AccountType, bool) {
	t := AccountType(strings.ToLower(strings.TrimSpace(s)))
	return t, t == AccountCash || t == AccountBank || t == AccountMFS || t == AccountOther
}

// DiscountType is the kind of reduction on an invoice.
type DiscountType string

const (
	DiscountFixed       DiscountType = "fixed"
	DiscountPercentage  DiscountType = "percentage"
	DiscountScholarship DiscountType = "scholarship"
	DiscountWaiver      DiscountType = "waiver"
	DiscountConcession  DiscountType = "concession"
)

// ParseDiscountType parses a discount type.
func ParseDiscountType(s string) (DiscountType, bool) {
	t := DiscountType(strings.ToLower(strings.TrimSpace(s)))
	switch t {
	case DiscountFixed, DiscountPercentage, DiscountScholarship, DiscountWaiver, DiscountConcession:
		return t, true
	}
	return t, false
}

// ExpenseStatus is an expense's state.
type ExpenseStatus string

const (
	ExpenseDraft    ExpenseStatus = "draft"
	ExpenseRecorded ExpenseStatus = "recorded"
	ExpenseReversed ExpenseStatus = "reversed"
)

// Transaction types of the ledger.
const (
	TxnPayment         = "payment"
	TxnRefund          = "refund"
	TxnPaymentReversal = "payment_reversal"
	TxnExpense         = "expense"
	TxnExpenseReversal = "expense_reversal"
)

// PeriodType is what an invoice run bills.
type PeriodType string

const (
	PeriodMonth       PeriodType = "month"       // monthly fees, period "2027-01"
	PeriodQuarter     PeriodType = "quarter"     // quarterly fees, period "2027-Q1"
	PeriodHalfYear    PeriodType = "half_year"   // half-yearly fees, period "2027-H1"
	PeriodAnnual      PeriodType = "annual"      // annual fees without an installment plan
	PeriodOneTime     PeriodType = "one_time"    // one-time fees without an installment plan
	PeriodInstallment PeriodType = "installment" // installment n of one-time or annual fees, period "2"
)

// BillingPeriod is a resolved billing period.
type BillingPeriod struct {
	Type   PeriodType
	Key    string // invoice period key, e.g. 2027-01, 2027-Q1, ANNUAL, INST-2
	Ref    string // item billing reference, e.g. M2027-01, Q2027-1, ANNUAL, ONCE, I2
	Label  string // e.g. "January 2027"
	Number int    // installment number
	// Start and End bound month/quarter/half periods (zero otherwise).
	Start, End time.Time
}

// Frequency is the billing frequency a period type bills.
func (p BillingPeriod) Frequency() BillingFrequency {
	switch p.Type {
	case PeriodMonth:
		return BillMonthly
	case PeriodQuarter:
		return BillQuarterly
	case PeriodHalfYear:
		return BillHalfYearly
	case PeriodAnnual:
		return BillAnnual
	case PeriodOneTime:
		return BillOneTime
	}
	return ""
}

var monthNames = [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

// ParseBillingPeriod resolves a period type and value.
func ParseBillingPeriod(typ, value string) (BillingPeriod, error) {
	value = strings.ToUpper(strings.TrimSpace(value))
	p := BillingPeriod{Type: PeriodType(strings.ToLower(strings.TrimSpace(typ)))}
	var y, n int
	switch p.Type {
	case PeriodMonth:
		t, err := time.Parse("2006-01", value)
		if err != nil {
			return p, fmt.Errorf("choose a month as YYYY-MM")
		}
		p.Key, p.Ref, p.Label = t.Format("2006-01"), "M"+t.Format("2006-01"), monthNames[t.Month()-1]+" "+t.Format("2006")
		p.Start, p.End = t, t.AddDate(0, 1, -1)
	case PeriodQuarter:
		if _, err := fmt.Sscanf(value, "%4d-Q%1d", &y, &n); err != nil || n < 1 || n > 4 || len(value) != 7 {
			return p, fmt.Errorf("choose a quarter as YYYY-Q1 … YYYY-Q4")
		}
		p.Key, p.Ref, p.Label = fmt.Sprintf("%d-Q%d", y, n), fmt.Sprintf("Q%d-%d", y, n), fmt.Sprintf("%s quarter %d", ordinals[n-1], y)
		p.Start = time.Date(y, time.Month((n-1)*3+1), 1, 0, 0, 0, 0, time.UTC)
		p.End = p.Start.AddDate(0, 3, -1)
	case PeriodHalfYear:
		if _, err := fmt.Sscanf(value, "%4d-H%1d", &y, &n); err != nil || n < 1 || n > 2 || len(value) != 7 {
			return p, fmt.Errorf("choose a half-year as YYYY-H1 or YYYY-H2")
		}
		p.Key, p.Ref, p.Label = fmt.Sprintf("%d-H%d", y, n), fmt.Sprintf("H%d-%d", y, n), fmt.Sprintf("%s half-year %d", ordinals[n-1], y)
		p.Start = time.Date(y, time.Month((n-1)*6+1), 1, 0, 0, 0, 0, time.UTC)
		p.End = p.Start.AddDate(0, 6, -1)
	case PeriodAnnual:
		p.Key, p.Ref, p.Label = "ANNUAL", "ANNUAL", "Annual"
	case PeriodOneTime:
		p.Key, p.Ref, p.Label = "ONE-TIME", "ONCE", "One-time fees"
	case PeriodInstallment:
		if _, err := fmt.Sscanf(value, "%d", &n); err != nil || n < 1 || n > 24 {
			return p, fmt.Errorf("choose an installment number from 1 to 24")
		}
		p.Number = n
		p.Key, p.Ref, p.Label = fmt.Sprintf("INST-%d", n), fmt.Sprintf("I%d", n), fmt.Sprintf("Installment %d", n)
	default:
		return p, fmt.Errorf("choose month, quarter, half_year, annual, one_time or installment")
	}
	return p, nil
}

var ordinals = [...]string{"First", "Second", "Third", "Fourth"}

// Matches reports whether a fee item is billed by this period: recurring
// fees by their own period, fees with an installment plan only by installment.
func (p BillingPeriod) Matches(f BillingFrequency, hasPlan bool) bool {
	if p.Type == PeriodInstallment {
		return hasPlan
	}
	return !hasPlan && f == p.Frequency()
}

// PercentOf is pct of amount, rounded down to the paisa.
func PercentOf(amount Money, pct Percent) Money {
	return Money(int64(amount) * int64(pct) / int64(FullPercent))
}

// ---- records ----

// AccountRef summarises a financial account.
type AccountRef struct {
	ID   uuid.UUID   `json:"id"`
	Name string      `json:"name"`
	Type AccountType `json:"account_type"`
}

// FinancialAccount is a place money is held (cash box, bank, mobile wallet).
type FinancialAccount struct {
	ID             uuid.UUID   `json:"id"`
	Name           string      `json:"name"`
	Type           AccountType `json:"account_type"`
	Reference      *string     `json:"reference"`
	OpeningBalance Money       `json:"opening_balance"`
	TotalIn        Money       `json:"total_in"`
	TotalOut       Money       `json:"total_out"`
	Balance        Money       `json:"balance"` // opening + in − out, from the ledger
	Transactions   int         `json:"transaction_count"`
	Status         Status      `json:"status"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

// FinanceStudent is a student on financial records.
type FinanceStudent struct {
	ID              uuid.UUID `json:"id"`
	AdmissionNumber string    `json:"admission_number"`
	FullName        string    `json:"full_name"`
	Status          Status    `json:"status"`
}

// NamedRef is an id and a name.
type NamedRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// InvoiceStructureRef is the fee structure an invoice was generated from.
type InvoiceStructureRef struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Code     string    `json:"code"`
	Revision int       `json:"revision"`
}

// Invoice is a bill to a student for one billing period.
type Invoice struct {
	ID            uuid.UUID           `json:"id"`
	Number        string              `json:"invoice_number"`
	Student       FinanceStudent      `json:"student"`
	EnrollmentID  uuid.UUID           `json:"enrollment_id"`
	AcademicYear  NamedRef            `json:"academic_year"`
	Class         NamedRef            `json:"class"`
	Section       NamedRef            `json:"section"`
	RollNumber    int                 `json:"roll_number"`
	FeeStructure  InvoiceStructureRef `json:"fee_structure"`
	PeriodKey     string              `json:"billing_period_key"`
	PeriodLabel   string              `json:"billing_period_label"`
	IssueDate     string              `json:"issue_date"`
	DueDate       string              `json:"due_date"`
	Subtotal      Money               `json:"subtotal"`
	DiscountTotal Money               `json:"discount_total"`
	NetPayable    Money               `json:"net_payable"`
	PaidTotal     Money               `json:"paid_total"`
	PendingTotal  Money               `json:"pending_total"` // uncleared cheques
	Outstanding   Money               `json:"outstanding"`   // net − paid
	Status        InvoiceStatus       `json:"status"`
	Overdue       bool                `json:"overdue"`
	Notes         *string             `json:"notes"`
	CancelReason  *string             `json:"cancel_reason"`
	CancelledAt   *time.Time          `json:"cancelled_at"`
	Version       int                 `json:"version"`
	CreatedBy     *ActorRef           `json:"created_by"`
	CreatedAt     time.Time           `json:"created_at"`
}

// Available is what can still be allocated to the invoice (uncleared cheques reserve their share).
func (i *Invoice) Available() Money { return i.Outstanding - i.PendingTotal }

// MarkOverdue sets Overdue for today's date (YYYY-MM-DD).
func (i *Invoice) MarkOverdue(today string) {
	i.Overdue = i.Status != InvoiceCancelled && i.Outstanding > 0 && i.DueDate < today
}

// InvoiceItem is one charge of an invoice, as a snapshot of the fee structure.
type InvoiceItem struct {
	ID                 uuid.UUID        `json:"id"`
	FeeStructureItemID uuid.UUID        `json:"fee_structure_item_id"`
	CategoryID         uuid.UUID        `json:"fee_category_id"`
	CategoryName       string           `json:"category_name"`
	CategoryCode       string           `json:"category_code"`
	Frequency          BillingFrequency `json:"billing_frequency"`
	InstallmentID      *uuid.UUID       `json:"installment_id"`
	Description        string           `json:"description"`
	BillingRef         string           `json:"billing_ref"`
	Amount             Money            `json:"amount"`
	Active             bool             `json:"active"`
}

// InvoiceDiscount is a discount, scholarship, waiver or concession on an invoice.
type InvoiceDiscount struct {
	ID             uuid.UUID    `json:"id"`
	InvoiceID      uuid.UUID    `json:"invoice_id"`
	InvoiceNumber  string       `json:"invoice_number"`
	Type           DiscountType `json:"discount_type"`
	Percentage     *Percent     `json:"percentage"`
	Amount         Money        `json:"amount"`
	Reason         string       `json:"reason"`
	ApprovedBy     *ActorRef    `json:"approved_by"`
	AppliedAt      time.Time    `json:"applied_at"`
	ReversedAt     *time.Time   `json:"reversed_at"`
	ReversedBy     *ActorRef    `json:"reversed_by"`
	ReversalReason *string      `json:"reversal_reason"`
}

// PaymentAllocation is the part of a payment applied to one invoice.
type PaymentAllocation struct {
	ID            uuid.UUID `json:"id"`
	PaymentID     uuid.UUID `json:"payment_id"`
	InvoiceID     uuid.UUID `json:"invoice_id"`
	InvoiceNumber string    `json:"invoice_number"`
	PeriodLabel   string    `json:"billing_period_label"`
	Amount        Money     `json:"amount"`
	Refunded      Money     `json:"refunded"`
	// InvoiceOutstanding is the invoice's balance now.
	InvoiceOutstanding Money         `json:"invoice_outstanding"`
	InvoiceStatus      InvoiceStatus `json:"invoice_status"`
}

// Payment is money received from (or for) a student.
type Payment struct {
	ID            uuid.UUID           `json:"id"`
	Number        string              `json:"payment_number"`
	ReceiptNumber string              `json:"receipt_number"`
	Student       FinanceStudent      `json:"student"`
	PaymentDate   string              `json:"payment_date"`
	Method        PaymentMethod       `json:"method"`
	Account       AccountRef          `json:"account"`
	Amount        Money               `json:"amount"`
	RefundedTotal Money               `json:"refunded_total"`
	NetAmount     Money               `json:"net_amount"` // amount − refunds (0 when bounced)
	Reference     *string             `json:"reference"`
	Status        PaymentStatus       `json:"status"`
	Remarks       *string             `json:"remarks"`
	VerifiedAt    *time.Time          `json:"verified_at"`
	VerifiedBy    *ActorRef           `json:"verified_by"`
	ClearedAt     *time.Time          `json:"cleared_at"`
	BouncedAt     *time.Time          `json:"bounced_at"`
	ReversedAt    *time.Time          `json:"reversed_at"`
	StatusReason  *string             `json:"status_reason"`
	RecordedBy    *ActorRef           `json:"recorded_by"`
	CreatedAt     time.Time           `json:"created_at"`
	Allocations   []PaymentAllocation `json:"allocations"`
}

// RefundAllocation is the part of a refund taken from one invoice.
type RefundAllocation struct {
	InvoiceID     uuid.UUID `json:"invoice_id"`
	InvoiceNumber string    `json:"invoice_number"`
	Amount        Money     `json:"amount"`
}

// Refund returns (refund) or undoes (reversal) part or all of a payment.
type Refund struct {
	ID            uuid.UUID          `json:"id"`
	Number        string             `json:"refund_number"`
	PaymentID     uuid.UUID          `json:"payment_id"`
	PaymentNumber string             `json:"payment_number"`
	ReceiptNumber string             `json:"receipt_number"`
	Student       FinanceStudent     `json:"student"`
	Kind          string             `json:"kind"` // refund or reversal
	Amount        Money              `json:"amount"`
	Reason        string             `json:"reason"`
	Method        PaymentMethod      `json:"method"`
	Account       AccountRef         `json:"account"`
	RefundDate    string             `json:"refund_date"`
	ProcessedBy   *ActorRef          `json:"processed_by"`
	CreatedAt     time.Time          `json:"created_at"`
	Allocations   []RefundAllocation `json:"allocations"`
}

// ExpenseCategory groups expenses.
type ExpenseCategory struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	Status      Status    `json:"status"`
	Expenses    int       `json:"expense_count"`
	CreatedAt   time.Time `json:"created_at"`
}

// Expense is money the school spent.
type Expense struct {
	ID             uuid.UUID     `json:"id"`
	Number         string        `json:"expense_number"`
	Category       NamedRef      `json:"category"`
	Description    string        `json:"description"`
	Amount         Money         `json:"amount"`
	ExpenseDate    string        `json:"expense_date"`
	Account        AccountRef    `json:"account"`
	PaidTo         *string       `json:"paid_to"`
	Method         PaymentMethod `json:"method"`
	Reference      *string       `json:"reference"`
	Remarks        *string       `json:"remarks"`
	Status         ExpenseStatus `json:"status"`
	RecordedAt     *time.Time    `json:"recorded_at"`
	RecordedBy     *ActorRef     `json:"recorded_by"`
	ReversedAt     *time.Time    `json:"reversed_at"`
	ReversedBy     *ActorRef     `json:"reversed_by"`
	ReversalReason *string       `json:"reversal_reason"`
	Version        int           `json:"version"`
	CreatedBy      *ActorRef     `json:"created_by"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
}

// FinanceTransaction is one ledger (cashbook) entry.
type FinanceTransaction struct {
	ID            uuid.UUID  `json:"id"`
	Number        string     `json:"transaction_number"`
	Date          string     `json:"transaction_date"`
	Type          string     `json:"transaction_type"`
	Direction     string     `json:"direction"` // in or out
	Account       AccountRef `json:"account"`
	Amount        Money      `json:"amount"`
	ReferenceType string     `json:"reference_type"`
	ReferenceID   uuid.UUID  `json:"reference_id"`
	Description   string     `json:"description"`
	CreatedBy     *ActorRef  `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
}

// Activity actions for finance.
const (
	ActivityInvoicesGenerated = "finance.invoices_generated"
	ActivityInvoiceCancelled  = "finance.invoice_cancelled"
	ActivityPaymentRecorded   = "finance.payment_recorded"
	ActivityPaymentVerified   = "finance.payment_verified"
	ActivityChequeCleared     = "finance.cheque_cleared"
	ActivityChequeBounced     = "finance.cheque_bounced"
	ActivityPaymentRefunded   = "finance.payment_refunded"
	ActivityPaymentReversed   = "finance.payment_reversed"
	ActivityDiscountApplied   = "finance.discount_applied"
	ActivityDiscountReversed  = "finance.discount_reversed"
	ActivityAccountCreated    = "finance.account_created"
	ActivityAccountUpdated    = "finance.account_updated"
	ActivityExpenseCreated    = "finance.expense_created"
	ActivityExpenseRecorded   = "finance.expense_recorded"
	ActivityExpenseReversed   = "finance.expense_reversed"
	ActivityExpenseCategory   = "finance.expense_category_saved"
)
