package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// AllocationInput assigns part of a payment (or refund) to an invoice.
type AllocationInput struct {
	InvoiceID string      `json:"invoice_id"`
	Amount    json.Number `json:"amount"`
}

// PaymentInput is the body of POST /payments.
type PaymentInput struct {
	StudentID      string            `json:"student_id"`
	PaymentDate    string            `json:"payment_date"`
	Method         string            `json:"method"`
	AccountID      string            `json:"account_id"`
	Amount         json.Number       `json:"amount"`
	Reference      string            `json:"reference"`
	Remarks        string            `json:"remarks"`
	Allocations    []AllocationInput `json:"allocations"`
	IdempotencyKey string            `json:"idempotency_key"`
}

// RefundInput is the body of POST /payments/:id/refunds.
type RefundInput struct {
	Amount      json.Number       `json:"amount"`
	Reason      string            `json:"reason"`
	Method      string            `json:"method"`
	AccountID   string            `json:"account_id"` // default: the payment's account
	RefundDate  string            `json:"refund_date"`
	Allocations []AllocationInput `json:"allocations"` // required when the payment covers several invoices
}

// PaymentResult is a recorded payment; Duplicate marks a repeated submission.
type PaymentResult struct {
	*models.Payment
	Duplicate bool `json:"duplicate"`
}

// ListPaymentsInput holds raw listing parameters.
type ListPaymentsInput struct {
	StudentID, AccountID, Method, Status, From, To, Search, Verification string
	Page, PageSize                                                       int
}

// PaymentList is a page of payments.
type PaymentList struct {
	Payments []models.Payment
	Total    int
	Page     int
	PageSize int
}

func parseAllocations(errs validation.Errors, field string, list []AllocationInput) map[uuid.UUID]models.Money {
	out := map[uuid.UUID]models.Money{}
	if len(list) > maxAllocations {
		errs.Add(field, fmt.Sprintf("Allocate to at most %d invoices.", maxAllocations))
		return out
	}
	for i, a := range list {
		key := fmt.Sprintf("%s[%d].", field, i)
		id := parseRequiredID(errs, key+"invoice_id", a.InvoiceID, "Choose an invoice.")
		amt := parseAmount(errs, key+"amount", a.Amount)
		if _, dup := out[id]; dup && id != uuid.Nil {
			errs.Add(key+"invoice_id", "This invoice is listed twice.")
		}
		out[id] = amt
	}
	return out
}

func allocationIndex(list []AllocationInput) map[uuid.UUID]int {
	out := map[uuid.UUID]int{}
	for i, a := range list {
		if id, err := uuid.Parse(strings.TrimSpace(a.InvoiceID)); err == nil {
			out[id] = i
		}
	}
	return out
}

// RecordPayment records a manual payment allocated to a student's invoices.
// The allocations must add up exactly to the amount and never exceed what an
// invoice still owes (re-checked under row locks). A cheque waits for
// clearance before it counts as money received. Resubmitting the same
// idempotency key returns the first payment instead of recording twice.
func (s *FinanceService) RecordPayment(ctx context.Context, actor *models.User, in PaymentInput) (*PaymentResult, error) {
	errs := validation.Errors{}
	studentID := parseRequiredID(errs, "student_id", in.StudentID, "Choose the student.")
	accountID := parseRequiredID(errs, "account_id", in.AccountID, "Choose the receiving account.")
	method, ok := models.ParsePaymentMethod(in.Method)
	if !ok {
		errs.Add("method", "Choose cash, bank_transfer, cheque, bkash_manual, nagad_manual, rocket_manual or other.")
	}
	amount := parseAmount(errs, "amount", in.Amount)
	date := s.today()
	if d := parseOptionalDate(errs, "payment_date", in.PaymentDate); d != nil {
		if d.After(s.today()) {
			errs.Add("payment_date", "Payments can't be dated in the future.")
		}
		date = *d
	}
	ref := optional(validation.NormalizeName(in.Reference))
	if ref != nil {
		validation.Text(errs, "reference", "Transaction reference", *ref, financeRefMax, false, false)
	} else if ok && method.NeedsReference() {
		errs.Add("reference", fmt.Sprintf("Enter the %s reference (transaction ID or cheque number).", method.Label()))
	}
	remarks := optionalText(errs, "remarks", "Remarks", in.Remarks, financeTextMax)
	key := parseKey(errs, in.IdempotencyKey)
	if len(in.Allocations) == 0 {
		errs.Add("allocations", "Choose at least one invoice to pay.")
	}
	allocs := parseAllocations(errs, "allocations", in.Allocations)
	if !errs.Any() {
		var sum models.Money
		for _, a := range allocs {
			sum += a
		}
		if sum != amount {
			errs.Add("allocations", fmt.Sprintf("The allocations add up to %s BDT but the payment is %s BDT. They must match exactly.", sum, amount))
		}
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	idx := allocationIndex(in.Allocations)
	var id uuid.UUID
	duplicate := false
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		prev, err := tx.PaymentByKey(ctx, key)
		if err != nil {
			return err
		}
		if prev != nil {
			id, duplicate = prev.ID, true
			return nil
		}
		if _, err := usableAccount(ctx, tx, accountID, "account_id"); err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(allocs))
		for inv := range allocs {
			ids = append(ids, inv)
		}
		invs, err := tx.LockInvoices(ctx, ids)
		if err != nil {
			return err
		}
		d := map[string]string{}
		for invID, amt := range allocs {
			field := fmt.Sprintf("allocations[%d].", idx[invID])
			inv := invs[invID]
			switch {
			case inv == nil:
				d[field+"invoice_id"] = "That invoice doesn't exist."
			case inv.Student.ID != studentID:
				d[field+"invoice_id"] = fmt.Sprintf("Invoice %s belongs to another student.", inv.Number)
			case inv.Status == models.InvoiceCancelled:
				d[field+"invoice_id"] = fmt.Sprintf("Invoice %s is cancelled.", inv.Number)
			case amt > inv.Available():
				d[field+"amount"] = fmt.Sprintf("Invoice %s has %s BDT left to pay; %s BDT is too much.", inv.Number, inv.Available(), amt)
			}
		}
		if len(d) > 0 {
			return financeError(http.StatusUnprocessableEntity, "ALLOCATION_INVALID", firstMessage(d), d)
		}
		number, err := tx.NextNumber(ctx, repository.NumberPayment, date)
		if err != nil {
			return err
		}
		receipt, err := tx.NextNumber(ctx, repository.NumberReceipt, date)
		if err != nil {
			return err
		}
		status := models.PaymentCompleted
		if method == models.PayCheque {
			status = models.PaymentPendingClearance
		}
		id, err = tx.InsertPayment(ctx, repository.NewPayment{Number: number, Receipt: receipt, StudentID: studentID, PaymentDate: date, Method: method,
			AccountID: accountID, Amount: amount, Reference: ref, Status: status, Verified: method == models.PayCash, IdempotencyKey: key,
			Remarks: remarks, Allocations: allocs, ActorID: actor.ID})
		if err != nil {
			return err
		}
		for invID, amt := range allocs {
			paid, pending := amt, models.Money(0)
			if status == models.PaymentPendingClearance {
				paid, pending = 0, amt
			}
			if err := tx.AdjustInvoice(ctx, invID, paid, pending, 0, actor.ID); err != nil {
				return err
			}
		}
		if status == models.PaymentCompleted {
			return tx.InsertTransaction(ctx, repository.NewTransaction{Date: date, Type: models.TxnPayment, AccountID: accountID, Amount: amount,
				ReferenceType: "payment", ReferenceID: id, Description: fmt.Sprintf("Payment %s (%s)", number, method.Label()), ActorID: actor.ID})
		}
		return nil
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	p, err := s.Payment(ctx, id)
	if err != nil {
		return nil, err
	}
	if !duplicate {
		s.record(ctx, actor, models.ActivityPaymentRecorded, "payment", id, fmt.Sprintf("Recorded payment %s from %s: %s BDT (%s)", p.Number, p.Student.FullName, p.Amount, p.Method.Label()),
			map[string]any{"receipt": p.ReceiptNumber, "invoices": len(allocs), "status": p.Status})
		s.notifyPayment(ctx, p)
	}
	return &PaymentResult{Payment: p, Duplicate: duplicate}, nil
}

// Payment returns a payment with its allocations.
func (s *FinanceService) Payment(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	p, err := s.repo.Payment(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errPaymentNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return p, nil
}

// Payments lists payments.
func (s *FinanceService) Payments(ctx context.Context, in ListPaymentsInput) (*PaymentList, error) {
	errs := validation.Errors{}
	f := repository.PaymentFilter{StudentID: optionalID(errs, "student_id", in.StudentID), AccountID: optionalID(errs, "account_id", in.AccountID),
		From: parseOptionalDate(errs, "from", in.From), To: parseOptionalDate(errs, "to", in.To), Search: strings.TrimSpace(in.Search),
		Unverified: in.Verification == "unverified"}
	if raw := strings.TrimSpace(in.Method); raw != "" {
		m, ok := models.ParsePaymentMethod(raw)
		if !ok {
			errs.Add("method", "Unknown payment method.")
		}
		f.Method = &m
	}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st := models.PaymentStatus(strings.ToLower(raw))
		switch st {
		case models.PaymentCompleted, models.PaymentPendingClearance, models.PaymentBounced, models.PaymentPartiallyRefunded, models.PaymentRefunded, models.PaymentReversed:
			f.Status = &st
		default:
			errs.Add("status", "Unknown payment status.")
		}
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, err := s.repo.Payments(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &PaymentList{Payments: list, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// lockPayment locks a payment and the invoices it is allocated to.
func lockPayment(ctx context.Context, tx repository.FinanceTx, id uuid.UUID) (*models.Payment, map[uuid.UUID]*models.Invoice, error) {
	p, err := tx.LockPayment(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, errPaymentNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	ids := make([]uuid.UUID, len(p.Allocations))
	for i, a := range p.Allocations {
		ids[i] = a.InvoiceID
	}
	invs, err := tx.LockInvoices(ctx, ids)
	return p, invs, err
}

// VerifyPayment confirms a bank or mobile wallet payment arrived.
func (s *FinanceService) VerifyPayment(ctx context.Context, actor *models.User, id uuid.UUID) (*models.Payment, error) {
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		p, err := tx.LockPayment(ctx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return errPaymentNotFound
		}
		if err != nil {
			return err
		}
		switch {
		case p.Method == models.PayCheque:
			return financeError(http.StatusConflict, "USE_CHEQUE_CLEARANCE", "Cheques are confirmed by clearing or bouncing them.", nil)
		case p.VerifiedAt != nil:
			return financeError(http.StatusConflict, "ALREADY_VERIFIED", "This payment is already verified.", nil)
		case !p.Status.Collected():
			return financeError(http.StatusConflict, "PAYMENT_NOT_ACTIVE", "Only received payments can be verified.", nil)
		}
		return tx.VerifyPayment(ctx, id, actor.ID)
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	p, err := s.Payment(ctx, id)
	if err == nil {
		s.record(ctx, actor, models.ActivityPaymentVerified, "payment", id, fmt.Sprintf("Verified payment %s (%s, ref %s)", p.Number, p.Method.Label(), refText(p.Reference)), nil)
	}
	return p, err
}

func refText(s *string) string {
	if s == nil {
		return "—"
	}
	return *s
}

// ClearCheque marks a pending cheque as cleared: the money now counts as received.
func (s *FinanceService) ClearCheque(ctx context.Context, actor *models.User, id uuid.UUID) (*models.Payment, error) {
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		p, _, err := lockPayment(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.Status != models.PaymentPendingClearance {
			return financeError(http.StatusConflict, "CHEQUE_NOT_PENDING", "Only cheques awaiting clearance can be cleared.", nil)
		}
		if _, err := usableAccount(ctx, tx, p.Account.ID, "account_id"); err != nil {
			return err
		}
		for _, a := range p.Allocations {
			if err := tx.AdjustInvoice(ctx, a.InvoiceID, a.Amount, -a.Amount, 0, actor.ID); err != nil {
				return err
			}
		}
		if err := tx.SetPaymentStatus(ctx, id, models.PaymentCompleted, nil, actor.ID); err != nil {
			return err
		}
		return tx.InsertTransaction(ctx, repository.NewTransaction{Date: s.today(), Type: models.TxnPayment, AccountID: p.Account.ID, Amount: p.Amount,
			ReferenceType: "payment", ReferenceID: id, Description: fmt.Sprintf("Cheque cleared for payment %s (%s)", p.Number, refText(p.Reference)), ActorID: actor.ID})
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	p, err := s.Payment(ctx, id)
	if err == nil {
		s.record(ctx, actor, models.ActivityChequeCleared, "payment", id, fmt.Sprintf("Cheque %s cleared: %s BDT", refText(p.Reference), p.Amount), nil)
	}
	return p, err
}

// BounceCheque marks a pending cheque as bounced: nothing was received and the invoices owe it again.
func (s *FinanceService) BounceCheque(ctx context.Context, actor *models.User, id uuid.UUID, in ReasonInput) (*models.Payment, error) {
	errs := validation.Errors{}
	reason := requiredReason(errs, in.Reason)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		p, _, err := lockPayment(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.Status != models.PaymentPendingClearance {
			return financeError(http.StatusConflict, "CHEQUE_NOT_PENDING", "Only cheques awaiting clearance can bounce. Use a reversal for a cleared cheque.", nil)
		}
		for _, a := range p.Allocations {
			if err := tx.AdjustInvoice(ctx, a.InvoiceID, 0, -a.Amount, 0, actor.ID); err != nil {
				return err
			}
		}
		return tx.SetPaymentStatus(ctx, id, models.PaymentBounced, &reason, actor.ID)
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	p, err := s.Payment(ctx, id)
	if err == nil {
		s.record(ctx, actor, models.ActivityChequeBounced, "payment", id, fmt.Sprintf("Cheque %s bounced (%s BDT)", refText(p.Reference), p.Amount), map[string]any{"reason": reason})
	}
	return p, err
}

// RefundPayment returns part or all of a received payment. Cumulative
// refunds never exceed the payment, nor what an invoice received from it.
func (s *FinanceService) RefundPayment(ctx context.Context, actor *models.User, id uuid.UUID, in RefundInput) (*models.Refund, error) {
	errs := validation.Errors{}
	amount := parseAmount(errs, "amount", in.Amount)
	reason := requiredReason(errs, in.Reason)
	method, ok := models.ParsePaymentMethod(in.Method)
	if !ok {
		errs.Add("method", "Choose how the money is returned.")
	}
	accountID := optionalID(errs, "account_id", in.AccountID)
	date := s.today()
	if d := parseOptionalDate(errs, "refund_date", in.RefundDate); d != nil {
		if d.After(s.today()) {
			errs.Add("refund_date", "Refunds can't be dated in the future.")
		}
		date = *d
	}
	allocs := parseAllocations(errs, "allocations", in.Allocations)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var refundID uuid.UUID
	var payment *models.Payment
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		p, _, err := lockPayment(ctx, tx, id)
		if err != nil {
			return err
		}
		payment = p
		if !p.Status.Collected() {
			return financeError(http.StatusConflict, "PAYMENT_NOT_REFUNDABLE", fmt.Sprintf("This payment is %s, so nothing can be refunded.", strings.ReplaceAll(string(p.Status), "_", " ")), nil)
		}
		if left := p.Amount - p.RefundedTotal; amount > left {
			msg := fmt.Sprintf("Only %s BDT of this payment is left to refund.", left)
			return financeError(http.StatusUnprocessableEntity, "REFUND_TOO_LARGE", msg, map[string]string{"amount": msg})
		}
		byInvoice := map[uuid.UUID]models.PaymentAllocation{}
		for _, a := range p.Allocations {
			byInvoice[a.InvoiceID] = a
		}
		if len(allocs) == 0 {
			if len(p.Allocations) != 1 {
				return apperror.Validation(map[string]string{"allocations": "This payment covers several invoices: say how much to take back from each."})
			}
			allocs = map[uuid.UUID]models.Money{p.Allocations[0].InvoiceID: amount}
		}
		take := map[uuid.UUID]models.Money{}
		var sum models.Money
		for invID, amt := range allocs {
			a, ok := byInvoice[invID]
			if !ok {
				return apperror.Validation(map[string]string{"allocations": "One of the invoices isn't part of this payment."})
			}
			if amt > a.Amount-a.Refunded {
				return apperror.Validation(map[string]string{"allocations": fmt.Sprintf("Invoice %s received %s BDT from this payment (%s BDT already refunded).", a.InvoiceNumber, a.Amount, a.Refunded)})
			}
			take[a.ID] = amt
			sum += amt
		}
		if sum != amount {
			return apperror.Validation(map[string]string{"allocations": fmt.Sprintf("The refund allocations add up to %s BDT, not %s BDT.", sum, amount)})
		}
		acc := p.Account.ID
		if accountID != nil {
			acc = *accountID
		}
		a, err := usableAccount(ctx, tx, acc, "account_id")
		if err != nil {
			return err
		}
		if err := spendable(a, amount, "amount"); err != nil {
			return err
		}
		number, err := tx.NextNumber(ctx, repository.NumberRefund, date)
		if err != nil {
			return err
		}
		if refundID, err = tx.InsertRefund(ctx, repository.NewRefund{Number: number, PaymentID: id, Kind: "refund", Amount: amount, Reason: reason, Method: method,
			AccountID: acc, RefundDate: date, Allocations: take, ActorID: actor.ID}); err != nil {
			return err
		}
		for invID, amt := range allocs {
			if err := tx.AdjustInvoice(ctx, invID, -amt, 0, 0, actor.ID); err != nil {
				return err
			}
		}
		st := models.PaymentPartiallyRefunded
		if p.RefundedTotal+amount == p.Amount {
			st = models.PaymentRefunded
		}
		if err := tx.SetPaymentStatus(ctx, id, st, nil, actor.ID); err != nil {
			return err
		}
		return tx.InsertTransaction(ctx, repository.NewTransaction{Date: date, Type: models.TxnRefund, AccountID: acc, Amount: amount, ReferenceType: "refund",
			ReferenceID: refundID, Description: fmt.Sprintf("Refund %s of payment %s: %s", number, p.Number, reason), ActorID: actor.ID})
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	s.record(ctx, actor, models.ActivityPaymentRefunded, "payment", id, fmt.Sprintf("Refunded %s BDT of payment %s", amount, payment.Number), map[string]any{"reason": reason})
	return s.refund(ctx, id, refundID)
}

func (s *FinanceService) refund(ctx context.Context, paymentID, refundID uuid.UUID) (*models.Refund, error) {
	list, err := s.repo.PaymentRefunds(ctx, paymentID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	for i := range list {
		if list[i].ID == refundID {
			return &list[i], nil
		}
	}
	return nil, apperror.Internal(fmt.Errorf("refund %s not found", refundID))
}

// ReversePayment undoes an incorrectly recorded payment. The original payment
// and receipt stay on record, marked reversed; a pending cheque is simply withdrawn.
func (s *FinanceService) ReversePayment(ctx context.Context, actor *models.User, id uuid.UUID, in ReasonInput) (*models.Payment, error) {
	errs := validation.Errors{}
	reason := requiredReason(errs, in.Reason)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		p, _, err := lockPayment(ctx, tx, id)
		if err != nil {
			return err
		}
		switch p.Status {
		case models.PaymentPendingClearance:
			for _, a := range p.Allocations {
				if err := tx.AdjustInvoice(ctx, a.InvoiceID, 0, -a.Amount, 0, actor.ID); err != nil {
					return err
				}
			}
			return tx.SetPaymentStatus(ctx, id, models.PaymentReversed, &reason, actor.ID)
		case models.PaymentCompleted, models.PaymentPartiallyRefunded:
		default:
			return financeError(http.StatusConflict, "PAYMENT_NOT_REVERSIBLE", fmt.Sprintf("This payment is %s, so there is nothing to reverse.", strings.ReplaceAll(string(p.Status), "_", " ")), nil)
		}
		remaining := p.Amount - p.RefundedTotal
		a, err := tx.LockAccount(ctx, p.Account.ID)
		if err != nil {
			return err
		}
		if err := spendable(a, remaining, "amount"); err != nil {
			return err
		}
		take := map[uuid.UUID]models.Money{}
		for _, al := range p.Allocations {
			if left := al.Amount - al.Refunded; left > 0 {
				take[al.ID] = left
				if err := tx.AdjustInvoice(ctx, al.InvoiceID, -left, 0, 0, actor.ID); err != nil {
					return err
				}
			}
		}
		today := s.today()
		number, err := tx.NextNumber(ctx, repository.NumberRefund, today)
		if err != nil {
			return err
		}
		rid, err := tx.InsertRefund(ctx, repository.NewRefund{Number: number, PaymentID: id, Kind: "reversal", Amount: remaining, Reason: reason, Method: p.Method,
			AccountID: p.Account.ID, RefundDate: today, Allocations: take, ActorID: actor.ID})
		if err != nil {
			return err
		}
		if err := tx.SetPaymentStatus(ctx, id, models.PaymentReversed, &reason, actor.ID); err != nil {
			return err
		}
		return tx.InsertTransaction(ctx, repository.NewTransaction{Date: today, Type: models.TxnPaymentReversal, AccountID: p.Account.ID, Amount: remaining,
			ReferenceType: "refund", ReferenceID: rid, Description: fmt.Sprintf("Reversal %s of payment %s: %s", number, p.Number, reason), ActorID: actor.ID})
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	p, err := s.Payment(ctx, id)
	if err == nil {
		s.record(ctx, actor, models.ActivityPaymentReversed, "payment", id, fmt.Sprintf("Reversed payment %s (%s BDT)", p.Number, p.Amount), map[string]any{"reason": reason})
	}
	return p, err
}

// ListRefundsInput holds raw listing parameters.
type ListRefundsInput struct {
	Kind, From, To, Search string
	Page, PageSize         int
}

// RefundList is a page of refunds and reversals.
type RefundList struct {
	Refunds  []models.Refund
	Total    int
	Page     int
	PageSize int
}

// Refunds lists refunds and reversals.
func (s *FinanceService) Refunds(ctx context.Context, in ListRefundsInput) (*RefundList, error) {
	errs := validation.Errors{}
	f := repository.RefundFilter{Kind: strings.ToLower(strings.TrimSpace(in.Kind)), From: parseOptionalDate(errs, "from", in.From), To: parseOptionalDate(errs, "to", in.To), Search: strings.TrimSpace(in.Search)}
	if f.Kind != "" && f.Kind != "refund" && f.Kind != "reversal" {
		errs.Add("kind", "Choose refund or reversal.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, err := s.repo.Refunds(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &RefundList{Refunds: list, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// ---- receipts ----

// Receipt is a payment's receipt (reprinting never records anything new).
type Receipt struct {
	*models.Payment
	AcademicYear *models.NamedRef `json:"academic_year"`
	Class        *models.NamedRef `json:"class"`
	Section      *models.NamedRef `json:"section"`
	RollNumber   *int             `json:"roll_number"`
	Refunds      []models.Refund  `json:"refunds"`
	// RemainingBalance is what the receipt's invoices still owe now.
	RemainingBalance models.Money `json:"remaining_balance"`
}

func (s *FinanceService) receipt(ctx context.Context, p *models.Payment) (*Receipt, error) {
	r := &Receipt{Payment: p}
	for _, a := range p.Allocations {
		r.RemainingBalance += a.InvoiceOutstanding
	}
	if len(p.Allocations) > 0 {
		inv, err := s.repo.Invoice(ctx, p.Allocations[0].InvoiceID)
		if err != nil {
			return nil, apperror.Internal(err)
		}
		r.AcademicYear, r.Class, r.Section, r.RollNumber = &inv.AcademicYear, &inv.Class, &inv.Section, &inv.RollNumber
	}
	refunds, err := s.repo.PaymentRefunds(ctx, p.ID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	r.Refunds = refunds
	return r, nil
}

// PaymentReceipt returns the receipt of a payment.
func (s *FinanceService) PaymentReceipt(ctx context.Context, id uuid.UUID) (*Receipt, error) {
	p, err := s.Payment(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.receipt(ctx, p)
}

// ReceiptByNumber returns a receipt by its number (or a payment id).
func (s *FinanceService) ReceiptByNumber(ctx context.Context, ref string) (*Receipt, error) {
	if id, err := uuid.Parse(ref); err == nil {
		return s.PaymentReceipt(ctx, id)
	}
	p, err := s.repo.PaymentByReceipt(ctx, ref)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperror.NotFound("Receipt not found.")
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return s.receipt(ctx, p)
}

// ---- students: summary & ledger ----

// StudentFeeSummary is what a student owes now, for payment collection.
type StudentFeeSummary struct {
	*repository.StudentFinanceInfo
	OpenInvoices   []models.Invoice `json:"open_invoices"`
	Outstanding    models.Money     `json:"outstanding"`
	Overdue        models.Money     `json:"overdue"`
	PendingCheques models.Money     `json:"pending_cheques"`
	Available      models.Money     `json:"available_to_pay"`
	RecentPayments []models.Payment `json:"recent_payments"`
}

func (s *FinanceService) student(ctx context.Context, id uuid.UUID) (*repository.StudentFinanceInfo, error) {
	info, err := s.repo.FinanceStudent(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errStudentNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return info, nil
}

// StudentFeeSummary returns a student's open invoices and balances.
func (s *FinanceService) StudentFeeSummary(ctx context.Context, id uuid.UUID) (*StudentFeeSummary, error) {
	info, err := s.student(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &StudentFeeSummary{StudentFinanceInfo: info}
	invs, _, err := s.repo.Invoices(ctx, repository.InvoiceFilter{StudentID: &id, OpenOnly: true, Page: 1, PageSize: 200, Today: s.today()})
	if err != nil {
		return nil, apperror.Internal(err)
	}
	s.markOverdue(invs)
	// Oldest due first, so the collection form allocates to them first.
	for i := 0; i < len(invs); i++ {
		for j := i + 1; j < len(invs); j++ {
			if invs[j].DueDate < invs[i].DueDate || (invs[j].DueDate == invs[i].DueDate && invs[j].Number < invs[i].Number) {
				invs[i], invs[j] = invs[j], invs[i]
			}
		}
	}
	out.OpenInvoices = invs
	for _, inv := range invs {
		out.Outstanding += inv.Outstanding
		out.PendingCheques += inv.PendingTotal
		out.Available += inv.Available()
		if inv.Overdue {
			out.Overdue += inv.Outstanding
		}
	}
	if out.RecentPayments, _, err = s.repo.Payments(ctx, repository.PaymentFilter{StudentID: &id, Page: 1, PageSize: 10}); err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

// StudentLedger is a student's fee ledger.
type StudentLedger struct {
	*repository.StudentFinanceInfo
	Entries     []repository.LedgerEntry `json:"entries"`
	Charges     models.Money             `json:"total_charges"`
	Payments    models.Money             `json:"total_payments"`
	Discounts   models.Money             `json:"total_discounts"`
	Outstanding models.Money             `json:"outstanding"`
	Overdue     models.Money             `json:"overdue"`
}

// StudentLedger returns a student's charges, discounts, payments and refunds with a running balance.
func (s *FinanceService) StudentLedger(ctx context.Context, id uuid.UUID, rawYear, rawFrom, rawTo string) (*StudentLedger, error) {
	errs := validation.Errors{}
	yearID := optionalID(errs, "academic_year_id", rawYear)
	from, to := parseOptionalDate(errs, "from", rawFrom), parseOptionalDate(errs, "to", rawTo)
	if from != nil && to != nil && to.Before(*from) {
		errs.Add("to", "The end date can't be before the start date.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	info, err := s.student(ctx, id)
	if err != nil {
		return nil, err
	}
	entries, err := s.repo.Ledger(ctx, id, yearID, from, to)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := &StudentLedger{StudentFinanceInfo: info, Entries: entries}
	for _, e := range entries {
		out.Charges += e.Charge
		out.Payments += e.Payment
		out.Discounts += e.Discount
	}
	invs, _, err := s.repo.Invoices(ctx, repository.InvoiceFilter{StudentID: &id, AcademicYearID: yearID, OpenOnly: true, Page: 1, PageSize: 500, Today: s.today()})
	if err != nil {
		return nil, apperror.Internal(err)
	}
	s.markOverdue(invs)
	for _, inv := range invs {
		out.Outstanding += inv.Outstanding
		if inv.Overdue {
			out.Overdue += inv.Outstanding
		}
	}
	return out, nil
}

// ---- dues ----

// ListDuesInput holds raw dues parameters.
type ListDuesInput struct {
	AcademicYearID, ClassID, SectionID, DueBefore, Search string
	OverdueOnly                                           bool
	Page, PageSize                                        int
}

// DueList is a page of students with dues and the summary.
type DueList struct {
	Dues     []repository.StudentDue
	Summary  *repository.DueSummary
	Total    int
	Page     int
	PageSize int
}

func (s *FinanceService) dueFilter(in ListDuesInput) (repository.DueFilter, error) {
	errs := validation.Errors{}
	f := repository.DueFilter{AcademicYearID: optionalID(errs, "academic_year_id", in.AcademicYearID), ClassID: optionalID(errs, "class_id", in.ClassID),
		SectionID: optionalID(errs, "section_id", in.SectionID), DueBefore: parseOptionalDate(errs, "due_before", in.DueBefore),
		OverdueOnly: in.OverdueOnly, Search: strings.TrimSpace(in.Search), Today: s.today()}
	if errs.Any() {
		return f, apperror.Validation(errs)
	}
	return f, nil
}

// Dues lists students with outstanding balances.
func (s *FinanceService) Dues(ctx context.Context, in ListDuesInput) (*DueList, error) {
	f, err := s.dueFilter(in)
	if err != nil {
		return nil, err
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, err := s.repo.Dues(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	sum, err := s.repo.DueSummary(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &DueList{Dues: list, Summary: sum, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// DueSummary totals outstanding balances.
func (s *FinanceService) DueSummary(ctx context.Context, in ListDuesInput) (*repository.DueSummary, error) {
	f, err := s.dueFilter(in)
	if err != nil {
		return nil, err
	}
	sum, err := s.repo.DueSummary(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return sum, nil
}

var _ = time.Now
