package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/database"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// TestPostgresFinance runs invoicing, payments and the ledger against a real
// database: generation from published fee structures (section precedence,
// periods, installments, optional fees, idempotency, snapshots), partial and
// multi-invoice payments, cheques, verification, discounts, refunds,
// reversals, cancellations, expenses, accounts, the cashbook, reports,
// concurrency and the schema's history guards.
func TestPostgresFinance(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := database.MigrateUp(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	tag := strings.ToUpper(uuid.NewString()[:6])
	ref := "IT-" + tag
	t.Cleanup(func() { cleanupFinance(t, pool, ref, tag) })

	admin, err := repository.NewPostgresUserRepository(pool).Create(ctx, &models.User{Username: "finadmin" + strings.ToLower(tag), Email: "finadmin" + strings.ToLower(tag) + "@itest.classora",
		FirstName: "Fin", LastName: "Tester", PasswordHash: "$2a$04$abcdefghijklmnopqrstuuJ0M2u0lSSGWl9w3Gz7dyRkXb5mJ6p1G", Role: models.RoleAdmin, Status: models.StatusActive})
	if err != nil {
		t.Fatal(err)
	}
	day := func(s string) time.Time { d, _ := time.Parse(models.DateLayout, s); return d }
	base := 7800 + rand.Intn(150)*10
	ds := func(m, d int) string { return fmt.Sprintf("%d-%02d-%02d", base, m, d) }
	year, err := repository.NewPostgresAcademicYearRepository(pool).Create(ctx, &models.AcademicYear{Name: fmt.Sprintf("%s %d", ref, base), Status: models.YearUpcoming,
		StartDate: day(ds(1, 1)), EndDate: day(ds(12, 31))}, admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	classRepo := repository.NewPostgresClassRepository(pool)
	mkClass := func(n string, order int) *models.Class {
		c, err := classRepo.Create(ctx, &models.Class{Name: ref + " " + n, DisplayOrder: order, Status: models.StatusActive}, admin.ID)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c8, c9 := mkClass("Class 8", 9980), mkClass("Class 9", 9981)
	okSec := func(*models.ClassSection, models.ClassRef, models.YearRef) error { return nil }
	sectionRepo := repository.NewPostgresSectionRepository(pool)
	mkSection := func(c *models.Class, n string) *models.ClassSection {
		s, err := sectionRepo.Create(ctx, &models.ClassSection{ClassID: c.ID, AcademicYearID: year.ID, Name: n, Status: models.StatusActive}, admin.ID, okSec)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s8A, s8B, s9A := mkSection(c8, "A"), mkSection(c8, "B"), mkSection(c9, "A")
	studentRepo := repository.NewPostgresStudentRepository(pool)
	enroll := NewEnrollmentService(repository.NewPostgresEnrollmentRepository(pool), studentRepo, nil)
	type pupil struct {
		st *models.Student
		en *models.Enrollment
	}
	mkPupil := func(i int, c *models.Class, sec *models.ClassSection) pupil {
		s, err := studentRepo.Create(ctx, &models.Student{AdmissionNumber: fmt.Sprintf("%s-%d", ref, i), FullName: fmt.Sprintf("Pupil %d", i),
			DateOfBirth: day("2012-01-01"), Gender: models.GenderMale, Address: "Sylhet", GuardianName: "G", GuardianPhone: "01700000000",
			EmergencyContactName: "C", EmergencyContactPhone: "01700000001", AdmissionDate: day("2020-01-01"), Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		e, err := enroll.Create(ctx, admin, EnrollmentInput{StudentID: s.ID.String(), AcademicYearID: year.ID.String(), ClassID: c.ID.String(), SectionID: sec.ID.String(), EnrollmentDate: ds(1, 5)})
		if err != nil {
			t.Fatal(err)
		}
		return pupil{s, e}
	}
	p1, p2, p3, p9 := mkPupil(1, c8, s8A), mkPupil(2, c8, s8A), mkPupil(3, c8, s8B), mkPupil(9, c9, s9A)

	// Fee structures (Feature 14): class 8 for everyone, an override for 8B, a draft for class 9.
	fees := NewFeeService(repository.NewPostgresFeeRepository(pool), nil)
	n := func(s string) json.Number { return json.Number(s) }
	yes := true
	cat := func(name, code, typ string) *models.FeeCategory {
		k, err := fees.CreateCategory(ctx, admin, FeeCategoryInput{Name: ref + " " + name, Code: "N" + tag + code, CategoryType: typ})
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	tuition, admission, session, library, exam := cat("Tuition", "T", "recurring"), cat("Admission", "A", "one_time"), cat("Session", "S", "recurring"),
		cat("Library", "L", "recurring"), cat("Exam", "E", "recurring")
	item := func(k *models.FeeCategory, amount, freq string, c bool) FeeItemInput {
		cc := c
		return FeeItemInput{CategoryID: k.ID.String(), Amount: n(amount), BillingFrequency: freq, IsCompulsory: &cc}
	}
	structure := func(code string, c *models.Class, sec *models.ClassSection, items ...FeeItemInput) *FeeStructureDetail {
		in := FeeStructureInput{Name: ref + " " + code, Code: "N" + tag + "-" + code, AcademicYearID: year.ID.String(), ClassID: c.ID.String(), Items: items}
		if sec != nil {
			in.SectionID = sec.ID.String()
		}
		d, err := fees.CreateStructure(ctx, admin, in)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	c8fs := structure("C8", c8, nil, item(tuition, "1000", "monthly", true), item(admission, "2000", "one_time", true), item(session, "12000", "annual", true),
		item(library, "300", "annual", false), item(exam, "800", "half_yearly", true))
	var sessItem models.FeeItem
	for _, it := range c8fs.Items {
		if it.Category.ID == session.ID {
			sessItem = it
		}
	}
	q := func(name, amount, due string) FeeInstallmentInput {
		return FeeInstallmentInput{Name: name, Amount: n(amount), DueDate: due}
	}
	if _, err := fees.SetInstallments(ctx, admin, sessItem.ID, FeePlanInput{Mode: "amount", Installments: []FeeInstallmentInput{
		q("Q1", "3000", ds(1, 10)), q("Q2", "3000", ds(4, 10)), q("Q3", "3000", ds(7, 10)), q("Q4", "3000", ds(10, 10))}}); err != nil {
		t.Fatal(err)
	}
	if _, err := fees.Publish(ctx, admin, c8fs.ID); err != nil {
		t.Fatal(err)
	}
	ovr := structure("C8B", c8, s8B, item(tuition, "1200", "monthly", true), item(admission, "2000", "one_time", true))
	if _, err := fees.Publish(ctx, admin, ovr.ID); err != nil {
		t.Fatal(err)
	}
	structure("C9", c9, nil, item(tuition, "900", "monthly", true)) // stays a draft

	svc := NewFinanceService(repository.NewPostgresFinanceRepository(pool), repository.NewPostgresActivityRepository(pool), time.UTC)
	expect := func(name string, err error, code string) {
		t.Helper()
		if got := errCode(err); got != code {
			t.Errorf("%s: code = %q, want %q (%v)", name, got, code, err)
		}
	}
	m := func(s string) models.Money { v, _ := models.ParseMoney(s); return v }
	gen := func(periodType, period string, extra func(*GenerateInvoicesInput)) GenerateInvoicesInput {
		in := GenerateInvoicesInput{AcademicYearID: year.ID.String(), ClassID: c8.ID.String(), PeriodType: periodType, Period: period, DueDate: ds(2, 10)}
		if extra != nil {
			extra(&in)
		}
		return in
	}
	row := func(r *GenerationResult, p pupil) GenerationRow {
		for _, x := range r.Rows {
			if x.EnrollmentID == p.en.ID {
				return x
			}
		}
		t.Fatalf("no row for %s", p.st.FullName)
		return GenerationRow{}
	}

	// --- Invoice generation ---
	in := gen("month", fmt.Sprintf("%d-01", base), func(g *GenerateInvoicesInput) { g.DryRun = true })
	prev, err := svc.GenerateInvoices(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if prev.Created || prev.Invoices != 3 || prev.Expected != m("3200") || row(prev, p3).Scope != "section" || row(prev, p3).Subtotal != m("1200") || row(prev, p1).Scope != "class" {
		t.Fatalf("preview = %+v", prev)
	}
	if l, _ := svc.Invoices(ctx, ListInvoicesInput{AcademicYearID: year.ID.String()}); l.Total != 0 {
		t.Fatal("a preview created invoices")
	}
	in.DryRun = false
	jan, err := svc.GenerateInvoices(ctx, admin, in)
	if err != nil || !jan.Created || jan.Invoices != 3 {
		t.Fatalf("generate January: %+v, %v", jan, err)
	}
	again, err := svc.GenerateInvoices(ctx, admin, in)
	if err != nil || again.Created || again.Invoices != 0 || row(again, p1).Status != "already_billed" || row(again, p1).Items[0].InvoiceNumber != row(jan, p1).InvoiceNumber {
		t.Fatalf("repeating the run must not bill twice: %+v, %v", again, err)
	}
	ann, _ := svc.GenerateInvoices(ctx, admin, gen("annual", "", func(g *GenerateInvoicesInput) { g.DryRun = true }))
	if row(ann, p1).Status != "nothing_to_bill" {
		t.Errorf("annual without optional fees: session is billed by installment, library is optional: %+v", row(ann, p1))
	}
	lib, err := svc.GenerateInvoices(ctx, admin, gen("annual", "", func(g *GenerateInvoicesInput) { g.CategoryIDs = []string{library.ID.String()} }))
	if err != nil || lib.Invoices != 2 || row(lib, p3).Status != "nothing_to_bill" || row(lib, p1).Subtotal != m("300") {
		t.Fatalf("optional library fee: %+v, %v", lib, err)
	}
	inst, err := svc.GenerateInvoices(ctx, admin, gen("installment", "2", func(g *GenerateInvoicesInput) { g.DueDate = "" }))
	if err != nil || inst.Invoices != 2 || row(inst, p1).Subtotal != m("3000") || row(inst, p1).DueDate != ds(4, 10) {
		t.Fatalf("installment 2: %+v, %v", inst, err)
	}
	once, err := svc.GenerateInvoices(ctx, admin, gen("one_time", "", nil))
	if err != nil || once.Invoices != 3 || once.Expected != m("6000") {
		t.Fatalf("one-time fees: %+v, %v", once, err)
	}
	half, err := svc.GenerateInvoice(ctx, admin, GenerateInvoicesInput{EnrollmentID: p1.en.ID.String(), PeriodType: "half_year", Period: fmt.Sprintf("%d-H1", base), DueDate: ds(3, 1)})
	if err != nil || half.Invoices != 1 || half.Rows[0].Subtotal != m("800") {
		t.Fatalf("individual half-yearly invoice: %+v, %v", half, err)
	}
	c9run, err := svc.GenerateInvoices(ctx, admin, GenerateInvoicesInput{AcademicYearID: year.ID.String(), ClassID: c9.ID.String(), PeriodType: "month", Period: fmt.Sprintf("%d-01", base), DueDate: ds(2, 10), DryRun: true})
	if err != nil || row(c9run, p9).Status != "no_structure" {
		t.Fatalf("draft structures are never billed: %+v, %v", c9run, err)
	}
	wrong, err := svc.GenerateInvoices(ctx, admin, gen("month", fmt.Sprintf("%d-02", base), func(g *GenerateInvoicesInput) {
		g.EnrollmentIDs = []string{p9.en.ID.String(), p1.en.ID.String()}
		g.DryRun = true
	}))
	if err != nil || row(wrong, p9).Status != "not_eligible" || row(wrong, p1).Status != "ready" {
		t.Fatalf("enrollment of another class: %+v, %v", wrong, err)
	}
	_, err = svc.GenerateInvoices(ctx, admin, gen("month", fmt.Sprintf("%d-03", base+1), nil))
	expect("period outside the academic year", err, "VALIDATION_FAILED")
	_, err = svc.GenerateInvoices(ctx, admin, gen("month", fmt.Sprintf("%d-03", base), func(g *GenerateInvoicesInput) { g.DueDate = "" }))
	expect("monthly invoices need a due date", err, "VALIDATION_FAILED")

	// Revising the fee structure never changes issued invoices.
	rev, err := fees.Revise(ctx, admin, c8fs.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range rev.Items {
		if it.Category.ID == tuition.ID {
			if _, err := fees.UpdateItem(ctx, admin, it.ID, FeeItemInput{CategoryID: tuition.ID.String(), Amount: n("1100"), BillingFrequency: "monthly", IsCompulsory: &yes, Version: it.Version}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := fees.Publish(ctx, admin, rev.ID); err != nil {
		t.Fatal(err)
	}
	janP1, _ := svc.Invoice(ctx, *row(jan, p1).InvoiceID)
	if janP1.Subtotal != m("1000") || janP1.Items[0].CategoryName != tuition.Name || janP1.FeeStructure.ID != c8fs.ID {
		t.Fatalf("invoice snapshot changed: %+v", janP1.Invoice)
	}
	feb, _ := svc.GenerateInvoices(ctx, admin, gen("month", fmt.Sprintf("%d-02", base), func(g *GenerateInvoicesInput) { g.DryRun = true }))
	if row(feb, p1).Subtotal != m("1100") {
		t.Errorf("new invoices follow the published revision: %+v", row(feb, p1))
	}

	// --- Accounts ---
	acct := func(name, typ, opening string) *models.FinancialAccount {
		a, err := svc.CreateAccount(ctx, admin, AccountInput{Name: ref + " " + name, AccountType: typ, OpeningBalance: n(opening)})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	cash, bank, bkash := acct("Cash", "cash", "1000"), acct("Bank", "bank", "0"), acct("bKash", "mfs", "0")
	_, err = svc.CreateAccount(ctx, admin, AccountInput{Name: ref + " cash", AccountType: "cash"})
	expect("duplicate account name", err, "ACCOUNT_NAME_TAKEN")
	_, err = svc.CreateAccount(ctx, admin, AccountInput{Name: ref + " Bad", AccountType: "cash", OpeningBalance: n("-5")})
	expect("negative opening balance", err, "VALIDATION_FAILED")
	_, err = svc.UpdateAccount(ctx, admin, cash.ID, AccountInput{Name: cash.Name, AccountType: "cash", OpeningBalance: n("5000")})
	expect("opening balance can't be edited", err, "VALIDATION_FAILED")

	// --- Payments ---
	pay := func(p pupil, method, account, amount, reference string, allocs map[uuid.UUID]string) (*PaymentResult, error) {
		in := PaymentInput{StudentID: p.st.ID.String(), Method: method, AccountID: account, Amount: n(amount), Reference: reference, IdempotencyKey: uuid.NewString()}
		for id, a := range allocs {
			in.Allocations = append(in.Allocations, AllocationInput{InvoiceID: id.String(), Amount: n(a)})
		}
		return svc.RecordPayment(ctx, admin, in)
	}
	janID1, janID2, janID3 := *row(jan, p1).InvoiceID, *row(jan, p2).InvoiceID, *row(jan, p3).InvoiceID
	admID1, admID3 := *row(once, p1).InvoiceID, *row(once, p3).InvoiceID
	cashIn := PaymentInput{StudentID: p1.st.ID.String(), Method: "cash", AccountID: cash.ID.String(), Amount: n("400"), IdempotencyKey: uuid.NewString(),
		Allocations: []AllocationInput{{InvoiceID: janID1.String(), Amount: n("400")}}}
	cp, err := svc.RecordPayment(ctx, admin, cashIn)
	if err != nil || cp.Duplicate || cp.Status != models.PaymentCompleted || cp.ReceiptNumber == "" || cp.VerifiedAt == nil {
		t.Fatalf("cash payment: %+v, %v", cp, err)
	}
	if inv, _ := svc.Invoice(ctx, janID1); inv.Status != models.InvoicePartiallyPaid || inv.Outstanding != m("600") {
		t.Fatalf("partial payment: %+v", inv.Invoice)
	}
	dup, err := svc.RecordPayment(ctx, admin, cashIn)
	if err != nil || !dup.Duplicate || dup.ID != cp.ID {
		t.Fatalf("resubmitting the same form must not record twice: %+v, %v", dup, err)
	}
	_, err = pay(p1, "cash", cash.ID.String(), "700", "", map[uuid.UUID]string{janID1: "700"})
	expect("more than the invoice owes", err, "ALLOCATION_INVALID")
	_, err = svc.RecordPayment(ctx, admin, PaymentInput{StudentID: p1.st.ID.String(), Method: "cash", AccountID: cash.ID.String(), Amount: n("500"), IdempotencyKey: uuid.NewString(),
		Allocations: []AllocationInput{{InvoiceID: janID1.String(), Amount: n("400")}}})
	expect("allocations not matching the amount", err, "VALIDATION_FAILED")
	_, err = pay(p1, "cash", cash.ID.String(), "100", "", map[uuid.UUID]string{janID2: "100"})
	expect("another student's invoice", err, "ALLOCATION_INVALID")
	_, err = pay(p1, "bank_transfer", bank.ID.String(), "100", "", map[uuid.UUID]string{janID1: "100"})
	expect("bank transfer without a reference", err, "VALIDATION_FAILED")
	_, err = pay(p1, "cash", cash.ID.String(), "-1", "", map[uuid.UUID]string{janID1: "-1"})
	expect("negative payment", err, "VALIDATION_FAILED")

	mp, err := pay(p1, "bkash_manual", bkash.ID.String(), "1600", "BK"+tag, map[uuid.UUID]string{janID1: "600", admID1: "1000"})
	if err != nil || mp.VerifiedAt != nil || len(mp.Allocations) != 2 {
		t.Fatalf("one payment, two invoices: %+v, %v", mp, err)
	}
	if inv, _ := svc.Invoice(ctx, janID1); inv.Status != models.InvoicePaid || inv.Outstanding != 0 {
		t.Errorf("January settled: %+v", inv.Invoice)
	}
	if inv, _ := svc.Invoice(ctx, admID1); inv.Status != models.InvoicePartiallyPaid || inv.Outstanding != m("1000") {
		t.Errorf("admission half paid: %+v", inv.Invoice)
	}
	if v, err := svc.VerifyPayment(ctx, admin, mp.ID); err != nil || v.VerifiedAt == nil || v.VerifiedBy == nil {
		t.Fatalf("verify bKash: %v", err)
	}
	_, err = svc.VerifyPayment(ctx, admin, mp.ID)
	expect("verifying twice", err, "ALREADY_VERIFIED")
	_, err = pay(p1, "bkash_manual", bkash.ID.String(), "100", "bk"+strings.ToLower(tag), map[uuid.UUID]string{admID1: "100"})
	expect("the same bKash transaction twice", err, "DUPLICATE_REFERENCE")

	// Cheques: pending is not money received; cleared is; bounced never was.
	chq, err := pay(p3, "cheque", bank.ID.String(), "1200", "CHQ-"+tag, map[uuid.UUID]string{janID3: "1200"})
	if err != nil || chq.Status != models.PaymentPendingClearance {
		t.Fatalf("cheque: %+v, %v", chq, err)
	}
	if inv, _ := svc.Invoice(ctx, janID3); inv.Status != models.InvoiceUnpaid || inv.PendingTotal != m("1200") || inv.Available() != 0 {
		t.Fatalf("a pending cheque is not a payment: %+v", inv.Invoice)
	}
	if a, _ := svc.repo.Account(ctx, bank.ID); a.Balance != 0 {
		t.Fatalf("pending cheque counted in the bank: %s", a.Balance)
	}
	_, err = pay(p3, "cash", cash.ID.String(), "100", "", map[uuid.UUID]string{janID3: "100"})
	expect("paying what a pending cheque covers", err, "ALLOCATION_INVALID")
	if _, err := svc.ClearCheque(ctx, admin, chq.ID); err != nil {
		t.Fatal(err)
	}
	if inv, _ := svc.Invoice(ctx, janID3); inv.Status != models.InvoicePaid || inv.PendingTotal != 0 {
		t.Fatalf("cleared cheque: %+v", inv.Invoice)
	}
	bad, err := pay(p3, "cheque", bank.ID.String(), "2000", "CHQ2-"+tag, map[uuid.UUID]string{admID3: "2000"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.BounceCheque(ctx, admin, bad.ID, ReasonInput{})
	expect("bounce without a reason", err, "VALIDATION_FAILED")
	if b, err := svc.BounceCheque(ctx, admin, bad.ID, ReasonInput{Reason: "Insufficient funds"}); err != nil || b.Status != models.PaymentBounced || b.NetAmount != 0 {
		t.Fatalf("bounce: %+v, %v", b, err)
	}
	if inv, _ := svc.Invoice(ctx, admID3); inv.Status != models.InvoiceUnpaid || inv.Available() != m("2000") {
		t.Fatalf("bounced cheque released: %+v", inv.Invoice)
	}
	_, err = svc.ClearCheque(ctx, admin, bad.ID)
	expect("clearing a bounced cheque", err, "CHEQUE_NOT_PENDING")

	// --- Discounts ---
	disc := func(id uuid.UUID, typ, amount, pct, reason string) (*InvoiceDetail, error) {
		return svc.ApplyDiscount(ctx, admin, id, DiscountInput{DiscountType: typ, Amount: n(amount), Percentage: n(pct), Reason: reason})
	}
	_, err = disc(janID2, "fixed", "50", "", "")
	expect("discount without a reason", err, "VALIDATION_FAILED")
	_, err = disc(janID2, "percentage", "", "120", "x")
	expect("percentage over 100", err, "VALIDATION_FAILED")
	if d, err := disc(janID2, "percentage", "", "10", "Sibling discount"); err != nil || d.DiscountTotal != m("100") {
		t.Fatalf("10%% discount: %+v, %v", d, err)
	}
	if d, err := disc(janID2, "fixed", "50", "", "Early payment"); err != nil || d.Outstanding != m("850") {
		t.Fatalf("fixed discount: %v", err)
	}
	_, err = disc(janID2, "scholarship", "900", "", "Merit")
	expect("discount beyond the balance", err, "DISCOUNT_TOO_LARGE")
	w, err := disc(janID2, "waiver", "", "", "Hardship waiver")
	if err != nil || w.Status != models.InvoicePaid || w.Outstanding != 0 || w.NetPayable != 0 || w.Subtotal != m("1000") {
		t.Fatalf("waiver keeps the original charge and settles the rest: %+v, %v", w, err)
	}
	if r, err := svc.ReverseDiscount(ctx, admin, w.Discounts[2].ID, ReasonInput{Reason: "Waiver withdrawn"}); err != nil || r.Status != models.InvoiceUnpaid || r.Outstanding != m("850") {
		t.Fatalf("reverse waiver: %+v, %v", r, err)
	}
	_, err = svc.ReverseDiscount(ctx, admin, w.Discounts[2].ID, ReasonInput{Reason: "again"})
	expect("reversing twice", err, "DISCOUNT_REVERSED")
	_, err = disc(janID1, "fixed", "10", "", "Paid in full already")
	expect("discount on a paid invoice", err, "DISCOUNT_TOO_LARGE")

	// --- Refunds and reversals ---
	_, err = svc.RefundPayment(ctx, admin, mp.ID, RefundInput{Amount: n("2000"), Reason: "x", Method: "bkash_manual"})
	expect("refund over the payment", err, "REFUND_TOO_LARGE")
	_, err = svc.RefundPayment(ctx, admin, mp.ID, RefundInput{Amount: n("300"), Reason: "x", Method: "bkash_manual"})
	expect("refund of a multi-invoice payment without allocations", err, "VALIDATION_FAILED")
	_, err = svc.RefundPayment(ctx, admin, mp.ID, RefundInput{Amount: n("700"), Reason: "x", Method: "bkash_manual", Allocations: []AllocationInput{{InvoiceID: janID1.String(), Amount: n("700")}}})
	expect("refund over what an invoice received", err, "VALIDATION_FAILED")
	rf, err := svc.RefundPayment(ctx, admin, mp.ID, RefundInput{Amount: n("300"), Reason: "Admission fee reduced", Method: "bkash_manual",
		Allocations: []AllocationInput{{InvoiceID: admID1.String(), Amount: n("300")}}})
	if err != nil || rf.Kind != "refund" || rf.Amount != m("300") {
		t.Fatalf("partial refund: %+v, %v", rf, err)
	}
	if p, _ := svc.Payment(ctx, mp.ID); p.Status != models.PaymentPartiallyRefunded || p.NetAmount != m("1300") {
		t.Fatalf("payment after refund: %+v", p)
	}
	if inv, _ := svc.Invoice(ctx, admID1); inv.PaidTotal != m("700") || inv.Outstanding != m("1300") {
		t.Fatalf("invoice after refund: %+v", inv.Invoice)
	}
	_, err = svc.RefundPayment(ctx, admin, bad.ID, RefundInput{Amount: n("10"), Reason: "x", Method: "cash"})
	expect("refund of a bounced cheque", err, "PAYMENT_NOT_REFUNDABLE")
	rv, err := svc.ReversePayment(ctx, admin, cp.ID, ReasonInput{Reason: "Recorded against the wrong student"})
	if err != nil || rv.Status != models.PaymentReversed || rv.ReceiptNumber != cp.ReceiptNumber || rv.Amount != m("400") {
		t.Fatalf("reversal keeps the original record: %+v, %v", rv, err)
	}
	if inv, _ := svc.Invoice(ctx, janID1); inv.Status != models.InvoicePartiallyPaid || inv.Outstanding != m("400") {
		t.Fatalf("invoice after reversal: %+v", inv.Invoice)
	}
	_, err = svc.ReversePayment(ctx, admin, cp.ID, ReasonInput{Reason: "again"})
	expect("reversing twice", err, "PAYMENT_NOT_REVERSIBLE")
	if list, _ := svc.Refunds(ctx, ListRefundsInput{Search: p1.st.AdmissionNumber}); list.Total != 2 {
		t.Errorf("refunds and reversals listed: %d", list.Total)
	}

	// --- Cancelling invoices ---
	_, err = svc.CancelInvoice(ctx, admin, janID1, ReasonInput{Reason: "x"})
	expect("cancelling an invoice with payments", err, "INVOICE_HAS_PAYMENTS")
	libID2 := *row(lib, p2).InvoiceID
	if c, err := svc.CancelInvoice(ctx, admin, libID2, ReasonInput{Reason: "Library fee not applicable"}); err != nil || c.Status != models.InvoiceCancelled || c.Outstanding != 0 {
		t.Fatalf("cancel: %+v, %v", c, err)
	}
	relib, err := svc.GenerateInvoices(ctx, admin, gen("annual", "", func(g *GenerateInvoicesInput) { g.CategoryIDs = []string{library.ID.String()}; g.DryRun = true }))
	if err != nil || row(relib, p2).Status != "ready" || row(relib, p1).Status != "already_billed" {
		t.Fatalf("a cancelled charge can be billed again: %+v, %v", relib, err)
	}

	// --- Expenses ---
	cats, err := svc.SaveExpenseCategory(ctx, admin, nil, ExpenseCategoryInput{Name: ref + " Electricity"})
	if err != nil {
		t.Fatal(err)
	}
	var elec models.ExpenseCategory
	for _, k := range cats {
		if k.Name == ref+" Electricity" {
			elec = k
		}
	}
	expIn := ExpenseInput{CategoryID: elec.ID.String(), Description: "Electricity bill", Amount: n("5000"), ExpenseDate: s0(svc), AccountID: cash.ID.String(), Method: "cash", IdempotencyKey: uuid.NewString(), Record: true}
	_, err = svc.CreateExpense(ctx, admin, expIn)
	expect("expense over the cash balance", err, "INSUFFICIENT_BALANCE")
	expIn.Amount, expIn.Record = n("500"), false
	draft, err := svc.CreateExpense(ctx, admin, expIn)
	if err != nil || draft.Status != models.ExpenseDraft {
		t.Fatalf("draft expense: %+v, %v", draft, err)
	}
	expIn.Amount, expIn.Version = n("450"), draft.Version
	if e, err := svc.UpdateExpense(ctx, admin, draft.ID, expIn); err != nil || e.Amount != m("450") {
		t.Fatalf("edit draft: %v", err)
	}
	if again, err := svc.CreateExpense(ctx, admin, ExpenseInput{CategoryID: elec.ID.String(), Description: "x", Amount: n("1"), ExpenseDate: s0(svc), AccountID: cash.ID.String(), Method: "cash", IdempotencyKey: expIn.IdempotencyKey}); err != nil || again.ID != draft.ID {
		t.Fatalf("expense resubmission: %v", err)
	}
	rec, err := svc.RecordExpense(ctx, admin, draft.ID)
	if err != nil || rec.Status != models.ExpenseRecorded {
		t.Fatalf("record: %v", err)
	}
	_, err = svc.UpdateExpense(ctx, admin, draft.ID, expIn)
	expect("editing a recorded expense", err, "EXPENSE_RECORDED")
	expect("deleting a recorded expense", svc.DeleteExpense(ctx, admin, draft.ID), "EXPENSE_RECORDED")
	if a, _ := svc.repo.Account(ctx, cash.ID); a.Balance != m("550") {
		t.Fatalf("cash = opening 1000 + 400 − 400 reversal − 450 = 550, got %s", a.Balance)
	}
	if r, err := svc.ReverseExpense(ctx, admin, draft.ID, ReasonInput{Reason: "Billed twice"}); err != nil || r.Status != models.ExpenseReversed {
		t.Fatalf("reverse expense: %v", err)
	}
	if a, _ := svc.repo.Account(ctx, cash.ID); a.Balance != m("1000") {
		t.Fatalf("cash after reversal = %s", a.Balance)
	}
	if _, err := svc.SetAccountStatus(ctx, admin, bank.ID, StatusInput{Status: "inactive"}); err != nil {
		t.Fatal(err)
	}
	_, err = pay(p2, "bank_transfer", bank.ID.String(), "100", "BT-"+tag, map[uuid.UUID]string{janID2: "100"})
	expect("inactive account receiving money", err, "VALIDATION_FAILED")
	if _, err := svc.SetAccountStatus(ctx, admin, bank.ID, StatusInput{Status: "active"}); err != nil {
		t.Fatal(err)
	}

	// --- Concurrency: two payments for the same balance at once ---
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = pay(p2, "cash", cash.ID.String(), "850", "", map[uuid.UUID]string{janID2: "850"})
		}(i)
	}
	wg.Wait()
	okCount := 0
	for _, e := range errs {
		if e == nil {
			okCount++
		} else if errCode(e) != "ALLOCATION_INVALID" {
			t.Errorf("concurrent payment failed with %v", e)
		}
	}
	if okCount != 1 {
		t.Fatalf("concurrent payments for one balance: %d succeeded", okCount)
	}

	// --- Ledger, dues, cashbook and reports reconcile ---
	ledger, err := svc.StudentLedger(ctx, p1.st.ID, year.ID.String(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	last := ledger.Entries[len(ledger.Entries)-1].Balance
	if last != ledger.Outstanding || ledger.Charges-ledger.Discounts-ledger.Payments != last {
		t.Fatalf("ledger balance %s vs outstanding %s (charges %s, discounts %s, payments %s)", last, ledger.Outstanding, ledger.Charges, ledger.Discounts, ledger.Payments)
	}
	invList, _ := svc.Invoices(ctx, ListInvoicesInput{AcademicYearID: year.ID.String(), PageSize: 100})
	var outstanding models.Money
	for _, i := range invList.Invoices {
		outstanding += i.Outstanding
	}
	dues, err := svc.Dues(ctx, ListDuesInput{AcademicYearID: year.ID.String()})
	if err != nil || dues.Summary.Outstanding != outstanding || invList.Stats.Outstanding != outstanding {
		t.Fatalf("dues %s, stats %s, invoices %s (%v)", dues.Summary.Outstanding, invList.Stats.Outstanding, outstanding, err)
	}
	overdue, _ := svc.Invoices(ctx, ListInvoicesInput{AcademicYearID: year.ID.String(), Status: "overdue"})
	if overdue.Total != 0 {
		t.Errorf("invoices due in %d aren't overdue yet: %d", base, overdue.Total)
	}
	cbAll := FinanceReportInput{From: s0(svc), To: s0(svc)}
	cb, err := svc.Cashbook(ctx, cbAll)
	if err != nil {
		t.Fatal(err)
	}
	if cb.Opening+cb.Receipts+cb.Other-cb.Refunds-cb.Expenses != cb.Closing {
		t.Fatalf("cashbook doesn't add up: %+v", cb)
	}
	for _, id := range []uuid.UUID{cash.ID, bank.ID, bkash.ID} {
		acb, err := svc.Cashbook(ctx, FinanceReportInput{From: s0(svc), To: s0(svc), AccountID: id.String()})
		a, _ := svc.repo.Account(ctx, id)
		if err != nil || acb.Closing != a.Balance {
			t.Errorf("account %s: cashbook closing %s vs balance %s (%v)", a.Name, acb.Closing, a.Balance, err)
		}
	}
	ie, _ := svc.IncomeExpense(ctx, FinanceReportInput{From: s0(svc), To: s0(svc)})
	if ie.NetCashFlow != cb.Closing-cb.Opening {
		t.Errorf("income-expense net %s vs cashbook movement %s", ie.NetCashFlow, cb.Closing-cb.Opening)
	}
	cw, err := svc.CategoryWise(ctx, FinanceReportInput{AcademicYearID: year.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	var catCollected, catOut models.Money
	for _, c := range cw {
		catCollected += c.Collected
		catOut += c.Outstanding
	}
	if catCollected != invList.Stats.Collected || catOut != outstanding {
		t.Errorf("category totals %s/%s vs invoices %s/%s", catCollected, catOut, invList.Stats.Collected, outstanding)
	}
	if cls, err := svc.ClassWise(ctx, FinanceReportInput{AcademicYearID: year.ID.String()}); err != nil || len(cls) != 2 {
		t.Errorf("class-wise rows = %d (%v)", len(cls), err)
	}
	daily, _ := svc.DailyCollection(ctx, cbAll)
	var dailySum models.Money
	for _, d := range daily {
		dailySum += d.Collected
	}
	if dailySum != cb.Receipts {
		t.Errorf("daily collection %s vs cashbook receipts %s", dailySum, cb.Receipts)
	}
	if d, err := svc.DailyCollection(ctx, FinanceReportInput{From: s0(svc), To: s0(svc), AccountID: bkash.ID.String()}); err != nil || len(d) != 1 || d[0].Collected != m("1600") || len(d[0].ByAccount) != 1 {
		t.Errorf("daily collection of one account: %+v, %v", d, err)
	}
	if exp, err := svc.Export(ctx, ExportInput{Report: "invoices", Invoices: ListInvoicesInput{AcademicYearID: year.ID.String()}}); err != nil || len(exp.Rows) != invList.Total {
		t.Errorf("invoice CSV rows = %d of %d (%v)", len(exp.Rows), invList.Total, err)
	}
	if rc, err := svc.ReceiptByNumber(ctx, mp.ReceiptNumber); err != nil || rc.ID != mp.ID || rc.Class == nil || len(rc.Refunds) != 1 {
		t.Errorf("reprinting a receipt: %+v, %v", rc, err)
	}

	// --- The schema's guards ---
	pgCode := func(err error) string {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			return pgErr.Code + "/" + pgErr.ConstraintName
		}
		return fmt.Sprint(err)
	}
	for name, sql := range map[string]string{
		"delete a payment":           `DELETE FROM payments WHERE id = '` + cp.ID.String() + `'`,
		"edit a payment amount":      `UPDATE payments SET amount = 1 WHERE id = '` + cp.ID.String() + `'`,
		"delete a ledger entry":      `DELETE FROM finance_transactions WHERE reference_id = '` + mp.ID.String() + `'`,
		"edit a ledger entry":        `UPDATE finance_transactions SET amount = 1 WHERE reference_id = '` + mp.ID.String() + `'`,
		"delete an invoice":          `DELETE FROM invoices WHERE id = '` + janID1.String() + `'`,
		"change an invoice snapshot": `UPDATE invoice_items SET amount = 1 WHERE invoice_id = '` + janID1.String() + `'`,
		"reopen a cancelled invoice": `UPDATE invoices SET notes = 'x' WHERE id = '` + libID2.String() + `'`,
	} {
		if _, err := pool.Exec(ctx, sql); !strings.HasSuffix(pgCode(err), "/finance_history_kept") {
			t.Errorf("%s: %s", name, pgCode(err))
		}
	}
	if _, err := pool.Exec(ctx, `UPDATE invoices SET paid_total = subtotal + 1 WHERE id = $1`, janID1); !strings.HasPrefix(pgCode(err), "23514/invoices_amounts_valid") {
		t.Errorf("overpaid invoice: %s", pgCode(err))
	}
	if _, err := pool.Exec(ctx, `UPDATE invoices SET status = 'paid' WHERE id = $1`, admID3); !strings.HasPrefix(pgCode(err), "23514/invoices_status_matches") {
		t.Errorf("status not matching the amounts: %s", pgCode(err))
	}
}

// s0 is the service's today as YYYY-MM-DD.
func s0(s *FinanceService) string { return s.today().Format(models.DateLayout) }

func cleanupFinance(t *testing.T, pool interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}, ref, tag string) {
	bg := context.Background()
	years := `SELECT id FROM academic_years WHERE name LIKE '` + ref + `%'`
	students := `SELECT id FROM students WHERE admission_number LIKE '` + ref + `%'`
	accounts := `SELECT id FROM financial_accounts WHERE name LIKE '` + ref + `%'`
	guards := [][2]string{{"finance_transactions", "finance_transactions_append_only"}, {"invoice_items", "invoice_items_append_only"},
		{"payment_allocations", "payment_allocations_append_only"}, {"payment_refunds", "payment_refunds_append_only"},
		{"refund_allocations", "refund_allocations_append_only"}, {"invoices", "invoices_guard"}, {"payments", "payments_guard"},
		{"invoice_discounts", "invoice_discounts_guard"}, {"expenses", "expenses_guard"},
		{"fee_structures", "fee_structures_guard"}, {"fee_structure_items", "fee_structure_items_guard"}, {"fee_installments", "fee_installments_guard"}}
	stmts := []string{}
	for _, g := range guards {
		stmts = append(stmts, "ALTER TABLE "+g[0]+" DISABLE TRIGGER "+g[1])
	}
	stmts = append(stmts,
		`DELETE FROM finance_transactions WHERE account_id IN (`+accounts+`)`,
		`DELETE FROM refund_allocations WHERE invoice_id IN (SELECT id FROM invoices WHERE academic_year_id IN (`+years+`))`,
		`DELETE FROM payment_refunds WHERE payment_id IN (SELECT id FROM payments WHERE student_id IN (`+students+`))`,
		`DELETE FROM payment_allocations WHERE payment_id IN (SELECT id FROM payments WHERE student_id IN (`+students+`))`,
		`DELETE FROM payments WHERE student_id IN (`+students+`)`,
		`DELETE FROM invoice_discounts WHERE student_id IN (`+students+`)`,
		`DELETE FROM invoice_items WHERE invoice_id IN (SELECT id FROM invoices WHERE academic_year_id IN (`+years+`))`,
		`DELETE FROM invoices WHERE academic_year_id IN (`+years+`)`,
		`DELETE FROM expenses WHERE account_id IN (`+accounts+`)`,
		`DELETE FROM expense_categories WHERE name LIKE '`+ref+`%'`,
		`DELETE FROM financial_accounts WHERE name LIKE '`+ref+`%'`,
		`DELETE FROM fee_structures WHERE academic_year_id IN (`+years+`) AND previous_structure_id IS NOT NULL`,
		`DELETE FROM fee_structures WHERE academic_year_id IN (`+years+`)`,
		`DELETE FROM fee_categories WHERE code LIKE 'N`+tag+`%'`,
	)
	for _, g := range guards {
		stmts = append(stmts, "ALTER TABLE "+g[0]+" ENABLE TRIGGER "+g[1])
	}
	stmts = append(stmts,
		`DELETE FROM activity_logs WHERE summary LIKE '%`+ref+`%' OR summary LIKE '%`+tag+`%'`,
		`DELETE FROM student_enrollments WHERE academic_year_id IN (`+years+`)`,
		`DELETE FROM students WHERE admission_number LIKE '`+ref+`%'`,
		`DELETE FROM sections WHERE academic_year_id IN (`+years+`)`,
		`DELETE FROM classes WHERE name LIKE '`+ref+`%'`,
		`DELETE FROM academic_years WHERE name LIKE '`+ref+`%'`,
		`DELETE FROM users WHERE email LIKE '%`+strings.ToLower(tag)+`@itest.classora'`,
	)
	for _, q := range stmts {
		if _, err := pool.Exec(bg, q); err != nil {
			t.Logf("cleanup: %v (%s)", err, q[:min(len(q), 80)])
		}
	}
}
