package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// GenerateInvoicesInput is the body of POST /invoices (one enrollment) and
// POST /invoices/bulk (a class or section).
type GenerateInvoicesInput struct {
	EnrollmentID   string   `json:"enrollment_id"` // POST /invoices
	AcademicYearID string   `json:"academic_year_id"`
	ClassID        string   `json:"class_id"`
	SectionID      string   `json:"section_id"`
	EnrollmentIDs  []string `json:"enrollment_ids"` // optional subset
	// CategoryIDs picks the fees to bill (compulsory and optional). Empty:
	// every compulsory fee the period bills.
	CategoryIDs []string `json:"category_ids"`
	PeriodType  string   `json:"period_type"`
	Period      string   `json:"period"`
	IssueDate   string   `json:"issue_date"`
	DueDate     string   `json:"due_date"` // not used for installments (their own due dates apply)
	Notes       string   `json:"notes"`
	DryRun      bool     `json:"dry_run"`
}

// GenerationItem is one charge in a generation preview.
type GenerationItem struct {
	Category      string                  `json:"category"`
	Code          string                  `json:"code"`
	Description   string                  `json:"description"`
	Frequency     models.BillingFrequency `json:"billing_frequency"`
	Compulsory    bool                    `json:"is_compulsory"`
	Amount        models.Money            `json:"amount"`
	Status        string                  `json:"status"` // new or already_billed
	InvoiceNumber string                  `json:"invoice_number,omitempty"`
}

// GenerationRow is one student in a generation preview or result.
type GenerationRow struct {
	EnrollmentID uuid.UUID                   `json:"enrollment_id"`
	Student      *models.FinanceStudent      `json:"student"`
	RollNumber   int                         `json:"roll_number"`
	Section      *models.NamedRef            `json:"section"`
	Structure    *models.InvoiceStructureRef `json:"fee_structure"`
	Scope        string                      `json:"structure_scope"` // section or class
	// Status: ready (preview), created, already_billed, nothing_to_bill, no_structure, not_eligible.
	Status        string           `json:"status"`
	Message       string           `json:"message,omitempty"`
	Items         []GenerationItem `json:"items"`
	Subtotal      models.Money     `json:"subtotal"`
	DueDate       string           `json:"due_date,omitempty"`
	InvoiceID     *uuid.UUID       `json:"invoice_id,omitempty"`
	InvoiceNumber string           `json:"invoice_number,omitempty"`
}

// GenerationResult is a preview (dry run) or the outcome of generating invoices.
type GenerationResult struct {
	PeriodKey    string          `json:"billing_period_key"`
	PeriodLabel  string          `json:"billing_period_label"`
	AcademicYear models.NamedRef `json:"academic_year"`
	Class        models.NamedRef `json:"class"`
	Rows         []GenerationRow `json:"rows"`
	Students     int             `json:"students"`
	Invoices     int             `json:"invoices"` // to create (preview) or created
	Expected     models.Money    `json:"expected_amount"`
	Skipped      int             `json:"skipped"`
	Created      bool            `json:"created"`
	GenerationID *uuid.UUID      `json:"generation_id,omitempty"`
}

type generationPlan struct {
	yearID, classID uuid.UUID
	sectionID       *uuid.UUID
	enrollments     []uuid.UUID
	categories      map[uuid.UUID]bool
	period          models.BillingPeriod
	issue           time.Time
	due             *time.Time
	notes           *string
}

func (s *FinanceService) parseGeneration(in GenerateInvoicesInput, single bool) (*generationPlan, error) {
	errs := validation.Errors{}
	p := &generationPlan{categories: map[uuid.UUID]bool{}}
	if single {
		id := parseRequiredID(errs, "enrollment_id", in.EnrollmentID, "Choose the student's enrollment.")
		p.enrollments = []uuid.UUID{id}
	} else {
		p.yearID = parseRequiredID(errs, "academic_year_id", in.AcademicYearID, "Choose an academic year.")
		p.classID = parseRequiredID(errs, "class_id", in.ClassID, "Choose a class.")
		p.sectionID = optionalID(errs, "section_id", in.SectionID)
		if len(in.EnrollmentIDs) > maxBulkStudents {
			errs.Add("enrollment_ids", fmt.Sprintf("Choose at most %d students at a time.", maxBulkStudents))
		}
		for _, raw := range in.EnrollmentIDs {
			id, err := uuid.Parse(strings.TrimSpace(raw))
			if err != nil {
				errs.Add("enrollment_ids", "Invalid enrollment.")
				break
			}
			p.enrollments = append(p.enrollments, id)
		}
	}
	for _, raw := range in.CategoryIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			errs.Add("category_ids", "Invalid fee category.")
			break
		}
		p.categories[id] = true
	}
	period, err := models.ParseBillingPeriod(in.PeriodType, in.Period)
	if err != nil {
		errs.Add("period", strings.ToUpper(err.Error()[:1])+err.Error()[1:]+".")
	}
	p.period = period
	p.issue = s.today()
	if d := parseOptionalDate(errs, "issue_date", in.IssueDate); d != nil {
		p.issue = *d
	}
	p.due = parseOptionalDate(errs, "due_date", in.DueDate)
	if p.period.Type != models.PeriodInstallment {
		switch {
		case p.due == nil && strings.TrimSpace(in.DueDate) == "":
			errs.Add("due_date", "Choose a due date.")
		case p.due != nil && p.due.Before(p.issue):
			errs.Add("due_date", "The due date can't be before the issue date.")
		}
	}
	p.notes = optionalText(errs, "notes", "Notes", in.Notes, financeTextMax)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	return p, nil
}

// planGeneration decides, for every student, the structure that applies
// (a section's own published structure before the class's), the charges
// the period bills and which of them are already billed.
func planGeneration(bc *repository.BillingContext, p *generationPlan) (*GenerationResult, error) {
	if bc.Year == nil {
		return nil, apperror.Validation(map[string]string{"academic_year_id": "That academic year doesn't exist."})
	}
	if bc.Class == nil {
		return nil, apperror.Validation(map[string]string{"class_id": "That class doesn't exist."})
	}
	if p.sectionID != nil && bc.Section == nil {
		return nil, apperror.Validation(map[string]string{"section_id": "That section doesn't belong to the selected class and academic year."})
	}
	if bc.Year.Status == models.YearCompleted {
		return nil, apperror.Validation(map[string]string{"academic_year_id": fmt.Sprintf("The %s academic year is completed; no new invoices can be issued for it.", bc.Year.Name)})
	}
	if !p.period.Start.IsZero() {
		ys, _ := time.Parse(models.DateLayout, bc.Year.StartDate)
		ye, _ := time.Parse(models.DateLayout, bc.Year.EndDate)
		if p.period.End.Before(ys) || p.period.Start.After(ye) {
			return nil, apperror.Validation(map[string]string{"period": fmt.Sprintf("%s is outside the %s academic year (%s to %s).", p.period.Label, bc.Year.Name, bc.Year.StartDate, bc.Year.EndDate)})
		}
	}
	res := &GenerationResult{PeriodKey: p.period.Key, PeriodLabel: p.period.Label, AcademicYear: models.NamedRef{ID: bc.Year.ID, Name: bc.Year.Name},
		Class: *bc.Class, Rows: []GenerationRow{}}
	var classWide *repository.PublishedStructure
	bySection := map[uuid.UUID]*repository.PublishedStructure{}
	for i := range bc.Structures {
		st := &bc.Structures[i]
		if st.Structure.Section == nil {
			if classWide != nil {
				return nil, financeError(http.StatusConflict, "AMBIGUOUS_FEE_STRUCTURE", "More than one fee structure is published for the whole class; resolve it in Fee structures first.", nil)
			}
			classWide = st
		} else {
			if bySection[st.Structure.Section.ID] != nil {
				return nil, financeError(http.StatusConflict, "AMBIGUOUS_FEE_STRUCTURE", fmt.Sprintf("More than one fee structure is published for Section %s.", st.Structure.Section.Name), nil)
			}
			bySection[st.Structure.Section.ID] = st
		}
	}
	for _, e := range bc.Eligible {
		e := e
		row := GenerationRow{EnrollmentID: e.EnrollmentID, Student: &e.Student, RollNumber: e.RollNumber, Section: &models.NamedRef{ID: e.SectionID, Name: e.SectionName}, Items: []GenerationItem{}}
		st, scope := bySection[e.SectionID], "section"
		if st == nil {
			st, scope = classWide, "class"
		}
		res.Students++
		if st == nil {
			row.Status, row.Message = "no_structure", "No fee structure is published for this student's class or section."
			res.Skipped++
			res.Rows = append(res.Rows, row)
			continue
		}
		row.Structure = &models.InvoiceStructureRef{ID: st.Structure.ID, Name: st.Structure.Name, Code: st.Structure.Code, Revision: st.Structure.Revision}
		row.Scope = scope
		var due *time.Time
		for _, it := range st.Items {
			hasPlan := len(it.Installments) > 0
			if !p.period.Matches(it.Frequency, hasPlan) {
				continue
			}
			if len(p.categories) > 0 && !p.categories[it.Category.ID] || len(p.categories) == 0 && !it.IsCompulsory {
				continue
			}
			amount, desc := it.Amount, it.Category.Name+" — "+p.period.Label
			if p.period.Type == models.PeriodInstallment {
				var inst *models.FeeInstallment
				for i := range it.Installments {
					if it.Installments[i].Number == p.period.Number {
						inst = &it.Installments[i]
					}
				}
				if inst == nil {
					continue
				}
				amount, desc = inst.Amount, fmt.Sprintf("%s — %s", it.Category.Name, inst.Name)
				d, _ := time.Parse(models.DateLayout, inst.DueDate)
				if due == nil || d.Before(*due) {
					due = &d
				}
			}
			gi := GenerationItem{Category: it.Category.Name, Code: it.Category.Code, Description: desc, Frequency: it.Frequency, Compulsory: it.IsCompulsory, Amount: amount, Status: "new"}
			if n, billed := bc.Billed[repository.ChargeKey(e.EnrollmentID, it.Category.ID, p.period.Ref)]; billed {
				gi.Status, gi.InvoiceNumber = "already_billed", n
			} else {
				row.Subtotal += amount
			}
			row.Items = append(row.Items, gi)
		}
		if due == nil {
			due = p.due
		}
		switch {
		case len(row.Items) == 0:
			row.Status, row.Message = "nothing_to_bill", "The structure has no selected fee billed for "+p.period.Label+"."
			res.Skipped++
		case row.Subtotal == 0:
			row.Status, row.Message = "already_billed", "Every selected fee is already billed for "+p.period.Label+"."
			res.Skipped++
		default:
			row.Status = "ready"
			if due != nil {
				row.DueDate = due.Format(models.DateLayout)
				if due.Before(p.issue) {
					row.DueDate = p.issue.Format(models.DateLayout)
				}
			}
			res.Invoices++
			res.Expected += row.Subtotal
		}
		res.Rows = append(res.Rows, row)
	}
	others := make([]uuid.UUID, 0, len(bc.Others))
	for id := range bc.Others {
		others = append(others, id)
	}
	sort.Slice(others, func(i, j int) bool { return others[i].String() < others[j].String() })
	for _, id := range others {
		res.Rows = append(res.Rows, GenerationRow{EnrollmentID: id, Status: "not_eligible", Message: bc.Others[id], Items: []GenerationItem{}})
		res.Skipped++
	}
	return res, nil
}

// itemsFor rebuilds the new charges of a ready row from the structure.
func itemsFor(bc *repository.BillingContext, row GenerationRow, p *generationPlan, enrollmentID uuid.UUID) []repository.NewInvoiceItem {
	var st *repository.PublishedStructure
	for i := range bc.Structures {
		if bc.Structures[i].Structure.ID == row.Structure.ID {
			st = &bc.Structures[i]
		}
	}
	out := []repository.NewInvoiceItem{}
	for _, it := range st.Items {
		hasPlan := len(it.Installments) > 0
		if !p.period.Matches(it.Frequency, hasPlan) || (len(p.categories) > 0 && !p.categories[it.Category.ID]) || (len(p.categories) == 0 && !it.IsCompulsory) {
			continue
		}
		if _, billed := bc.Billed[repository.ChargeKey(enrollmentID, it.Category.ID, p.period.Ref)]; billed {
			continue
		}
		ni := repository.NewInvoiceItem{FeeStructureItemID: it.ID, CategoryID: it.Category.ID, CategoryName: it.Category.Name, CategoryCode: it.Category.Code,
			Frequency: it.Frequency, Description: it.Category.Name + " — " + p.period.Label, BillingRef: p.period.Ref, Amount: it.Amount}
		if p.period.Type == models.PeriodInstallment {
			found := false
			for i := range it.Installments {
				if n := it.Installments[i]; n.Number == p.period.Number {
					id := n.ID
					ni.InstallmentID, ni.Amount, ni.Description, found = &id, n.Amount, it.Category.Name+" — "+n.Name, true
				}
			}
			if !found {
				continue
			}
		}
		out = append(out, ni)
	}
	return out
}

func (s *FinanceService) generate(ctx context.Context, actor *models.User, p *generationPlan, dryRun bool, single bool) (*GenerationResult, error) {
	var res *GenerationResult
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		if single {
			y, c, err := tx.EnrollmentScope(ctx, p.enrollments[0])
			if errors.Is(err, repository.ErrNotFound) {
				return apperror.Validation(map[string]string{"enrollment_id": "That enrollment doesn't exist."})
			}
			if err != nil {
				return err
			}
			p.yearID, p.classID = y, c
		}
		if err := tx.LockScope(ctx, p.yearID, p.classID); err != nil {
			return err
		}
		bc, err := tx.BillingContext(ctx, p.yearID, p.classID, p.sectionID, p.enrollments)
		if err != nil {
			return err
		}
		if res, err = planGeneration(bc, p); err != nil {
			return err
		}
		if dryRun || res.Invoices == 0 {
			return nil
		}
		gen := uuid.New()
		res.GenerationID, res.Created = &gen, true
		for i := range res.Rows {
			row := &res.Rows[i]
			if row.Status != "ready" {
				continue
			}
			number, err := tx.NextNumber(ctx, repository.NumberInvoice, p.issue)
			if err != nil {
				return err
			}
			var b *repository.BillingEnrollment
			for j := range bc.Eligible {
				if bc.Eligible[j].EnrollmentID == row.EnrollmentID {
					b = &bc.Eligible[j]
				}
			}
			due, _ := time.Parse(models.DateLayout, row.DueDate)
			id, err := tx.InsertInvoice(ctx, repository.NewInvoice{
				Number: number, EnrollmentID: b.EnrollmentID, StudentID: b.Student.ID, AcademicYearID: bc.Year.ID, ClassID: bc.Class.ID, SectionID: b.SectionID,
				RollNumber: b.RollNumber, StructureID: row.Structure.ID, PeriodKey: p.period.Key, PeriodLabel: p.period.Label,
				IssueDate: p.issue, DueDate: due, Notes: p.notes, GenerationID: gen, Items: itemsFor(bc, *row, p, b.EnrollmentID), ActorID: actor.ID,
			})
			if err != nil {
				return err
			}
			row.Status, row.InvoiceID, row.InvoiceNumber = "created", &id, number
		}
		return nil
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	if res.Created {
		s.record(ctx, actor, models.ActivityInvoicesGenerated, "invoice_batch", *res.GenerationID,
			fmt.Sprintf("Generated %d invoices for %s, %s (%s BDT)", res.Invoices, res.Class.Name, res.PeriodLabel, res.Expected),
			map[string]any{"invoices": res.Invoices, "skipped": res.Skipped, "period": res.PeriodKey, "expected": res.Expected.String()})
	}
	return res, nil
}

// GenerateInvoices previews (dry run) or generates invoices for a class or section.
func (s *FinanceService) GenerateInvoices(ctx context.Context, actor *models.User, in GenerateInvoicesInput) (*GenerationResult, error) {
	p, err := s.parseGeneration(in, false)
	if err != nil {
		return nil, err
	}
	res, err := s.generate(ctx, actor, p, in.DryRun, false)
	if err == nil {
		s.notifyInvoices(ctx, res)
	}
	return res, err
}

// GenerateInvoice previews or generates one student's invoice.
func (s *FinanceService) GenerateInvoice(ctx context.Context, actor *models.User, in GenerateInvoicesInput) (*GenerationResult, error) {
	p, err := s.parseGeneration(in, true)
	if err != nil {
		return nil, err
	}
	res, err := s.generate(ctx, actor, p, in.DryRun, true)
	if err == nil {
		s.notifyInvoices(ctx, res)
	}
	return res, err
}

// ---- listing & details ----

// ListInvoicesInput holds raw listing parameters.
type ListInvoicesInput struct {
	AcademicYearID, ClassID, SectionID, StudentID, CategoryID, Status, Period string
	IssueFrom, IssueTo, DueFrom, DueTo, Search                                string
	Page, PageSize                                                            int
}

// InvoiceList is a page of invoices with statistics.
type InvoiceList struct {
	Invoices []models.Invoice
	Stats    *repository.InvoiceStats
	Total    int
	Page     int
	PageSize int
}

func (s *FinanceService) invoiceFilter(in ListInvoicesInput) (repository.InvoiceFilter, error) {
	errs := validation.Errors{}
	f := repository.InvoiceFilter{
		AcademicYearID: optionalID(errs, "academic_year_id", in.AcademicYearID), ClassID: optionalID(errs, "class_id", in.ClassID),
		SectionID: optionalID(errs, "section_id", in.SectionID), StudentID: optionalID(errs, "student_id", in.StudentID),
		CategoryID: optionalID(errs, "category_id", in.CategoryID), PeriodKey: strings.ToUpper(strings.TrimSpace(in.Period)),
		IssueFrom: parseOptionalDate(errs, "issue_from", in.IssueFrom), IssueTo: parseOptionalDate(errs, "issue_to", in.IssueTo),
		DueFrom: parseOptionalDate(errs, "due_from", in.DueFrom), DueTo: parseOptionalDate(errs, "due_to", in.DueTo),
		Search: strings.TrimSpace(in.Search), Today: s.today(),
	}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st := models.InvoiceStatus(strings.ToLower(raw))
		switch st {
		case models.InvoiceUnpaid, models.InvoicePartiallyPaid, models.InvoicePaid, models.InvoiceCancelled, models.InvoiceOverdue:
			f.Status = &st
		case "open":
			f.OpenOnly = true
		default:
			errs.Add("status", "Choose unpaid, partially_paid, paid, overdue, open or cancelled.")
		}
	}
	if len(f.Search) > 100 {
		errs.Add("search", "Search is too long.")
	}
	if errs.Any() {
		return f, apperror.Validation(errs)
	}
	return f, nil
}

func (s *FinanceService) markOverdue(list []models.Invoice) {
	today := s.today().Format(models.DateLayout)
	for i := range list {
		list[i].MarkOverdue(today)
	}
}

// Invoices lists invoices with statistics for the same filters.
func (s *FinanceService) Invoices(ctx context.Context, in ListInvoicesInput) (*InvoiceList, error) {
	f, err := s.invoiceFilter(in)
	if err != nil {
		return nil, err
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, err := s.repo.Invoices(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	s.markOverdue(list)
	stats, err := s.repo.InvoiceStats(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &InvoiceList{Invoices: list, Stats: stats, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// InvoiceDetail is an invoice with its charges, discounts and payments.
type InvoiceDetail struct {
	*models.Invoice
	Items     []models.InvoiceItem        `json:"items"`
	Discounts []models.InvoiceDiscount    `json:"discounts"`
	Payments  []repository.InvoicePayment `json:"payments"`
}

// Invoice returns an invoice with its charges, discounts and payments.
func (s *FinanceService) Invoice(ctx context.Context, id uuid.UUID) (*InvoiceDetail, error) {
	inv, err := s.repo.Invoice(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errInvoiceNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	inv.MarkOverdue(s.today().Format(models.DateLayout))
	d := &InvoiceDetail{Invoice: inv}
	if d.Items, err = s.repo.InvoiceItems(ctx, id); err != nil {
		return nil, apperror.Internal(err)
	}
	if d.Discounts, err = s.repo.Discounts(ctx, &id, nil); err != nil {
		return nil, apperror.Internal(err)
	}
	if d.Payments, err = s.repo.InvoicePayments(ctx, id); err != nil {
		return nil, apperror.Internal(err)
	}
	return d, nil
}

// CancelInvoice cancels an invoice nothing was paid on; its charges can then be billed again.
func (s *FinanceService) CancelInvoice(ctx context.Context, actor *models.User, id uuid.UUID, in ReasonInput) (*InvoiceDetail, error) {
	errs := validation.Errors{}
	reason := requiredReason(errs, in.Reason)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var number string
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		invs, err := tx.LockInvoices(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		inv := invs[id]
		switch {
		case inv == nil:
			return errInvoiceNotFound
		case inv.Status == models.InvoiceCancelled:
			return financeError(http.StatusConflict, "INVOICE_CANCELLED", "This invoice is already cancelled.", nil)
		case inv.PaidTotal > 0 || inv.PendingTotal > 0:
			return financeError(http.StatusConflict, "INVOICE_HAS_PAYMENTS",
				"Payments are recorded on this invoice, so it can't be cancelled. Refund or reverse the payments first.", nil)
		}
		number = inv.Number
		return tx.CancelInvoice(ctx, id, reason, actor.ID)
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	s.record(ctx, actor, models.ActivityInvoiceCancelled, "invoice", id, "Cancelled invoice "+number, map[string]any{"reason": reason})
	return s.Invoice(ctx, id)
}

// ---- discounts ----

// DiscountInput is the body of POST /invoices/:id/discounts.
type DiscountInput struct {
	DiscountType string      `json:"discount_type"`
	Amount       json.Number `json:"amount"`
	Percentage   json.Number `json:"percentage"`
	Reason       string      `json:"reason"`
}

// ApplyDiscount reduces what is still owed on an invoice. The original
// charges and payments are kept; a discount can't exceed the remaining
// balance (a paid amount is returned through a refund instead).
func (s *FinanceService) ApplyDiscount(ctx context.Context, actor *models.User, invoiceID uuid.UUID, in DiscountInput) (*InvoiceDetail, error) {
	errs := validation.Errors{}
	t, ok := models.ParseDiscountType(in.DiscountType)
	if !ok {
		errs.Add("discount_type", "Choose fixed, percentage, scholarship, waiver or concession.")
	}
	var pct *models.Percent
	var amount models.Money
	if t == models.DiscountPercentage {
		raw := strings.TrimSpace(string(in.Percentage))
		p, err := models.ParsePercent(raw)
		switch {
		case raw == "":
			errs.Add("percentage", "Enter a percentage.")
		case err != nil || p <= 0:
			errs.Add("percentage", "Enter a percentage greater than 0 and at most 100, with at most two decimals.")
		default:
			pct = &p
		}
		if strings.TrimSpace(string(in.Amount)) != "" {
			errs.Add("amount", "A percentage discount takes a percentage; the amount is calculated.")
		}
	} else if t != models.DiscountWaiver || strings.TrimSpace(string(in.Amount)) != "" {
		amount = parseAmount(errs, "amount", in.Amount)
	}
	reason := requiredReason(errs, in.Reason)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var applied models.Money
	var number string
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		invs, err := tx.LockInvoices(ctx, []uuid.UUID{invoiceID})
		if err != nil {
			return err
		}
		inv := invs[invoiceID]
		if inv == nil {
			return errInvoiceNotFound
		}
		if inv.Status == models.InvoiceCancelled {
			return financeError(http.StatusConflict, "INVOICE_CANCELLED", "Cancelled invoices can't be discounted.", nil)
		}
		available := inv.Available()
		switch {
		case pct != nil:
			amount = models.PercentOf(inv.Subtotal, *pct)
		case t == models.DiscountWaiver && amount == 0:
			amount = available // waive whatever is still owed
		}
		if amount <= 0 {
			return apperror.Validation(map[string]string{"amount": "Nothing is left to discount on this invoice."})
		}
		if amount > available {
			msg := fmt.Sprintf("The discount (%s BDT) is more than the %s BDT still owed. Paid amounts are returned through a refund.", amount, available)
			return financeError(http.StatusUnprocessableEntity, "DISCOUNT_TOO_LARGE", msg, map[string]string{"amount": msg})
		}
		applied, number = amount, inv.Number
		if _, err := tx.InsertDiscount(ctx, models.InvoiceDiscount{InvoiceID: invoiceID, Type: t, Percentage: pct, Amount: amount, Reason: reason}, inv.Student.ID, actor.ID); err != nil {
			return err
		}
		return tx.AdjustInvoice(ctx, invoiceID, 0, 0, amount, actor.ID)
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	s.record(ctx, actor, models.ActivityDiscountApplied, "invoice", invoiceID, fmt.Sprintf("Applied a %s of %s BDT to invoice %s", t, applied, number),
		map[string]any{"type": t, "amount": applied.String(), "reason": reason})
	return s.Invoice(ctx, invoiceID)
}

// Discounts lists an invoice's discounts.
func (s *FinanceService) Discounts(ctx context.Context, invoiceID uuid.UUID) ([]models.InvoiceDiscount, error) {
	if _, err := s.repo.Invoice(ctx, invoiceID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, errInvoiceNotFound
		}
		return nil, apperror.Internal(err)
	}
	list, err := s.repo.Discounts(ctx, &invoiceID, nil)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return list, nil
}

// ReverseDiscount withdraws a discount; the amount is owed again.
func (s *FinanceService) ReverseDiscount(ctx context.Context, actor *models.User, id uuid.UUID, in ReasonInput) (*InvoiceDetail, error) {
	errs := validation.Errors{}
	reason := requiredReason(errs, in.Reason)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var invoiceID uuid.UUID
	var amount models.Money
	err := s.repo.InTx(ctx, func(tx repository.FinanceTx) error {
		d, err := tx.LockDiscount(ctx, id)
		if errors.Is(err, repository.ErrNotFound) {
			return errDiscountNotFound
		}
		if err != nil {
			return err
		}
		if d.ReversedAt != nil {
			return financeError(http.StatusConflict, "DISCOUNT_REVERSED", "This discount is already reversed.", nil)
		}
		invs, err := tx.LockInvoices(ctx, []uuid.UUID{d.InvoiceID})
		if err != nil {
			return err
		}
		if inv := invs[d.InvoiceID]; inv == nil || inv.Status == models.InvoiceCancelled {
			return financeError(http.StatusConflict, "INVOICE_CANCELLED", "The invoice is cancelled, so its discounts are kept as they are.", nil)
		}
		invoiceID, amount = d.InvoiceID, d.Amount
		if err := tx.ReverseDiscount(ctx, id, reason, actor.ID); err != nil {
			return err
		}
		return tx.AdjustInvoice(ctx, d.InvoiceID, 0, 0, -d.Amount, actor.ID)
	})
	if err != nil {
		return nil, mapFinanceRepoError(err)
	}
	s.record(ctx, actor, models.ActivityDiscountReversed, "invoice", invoiceID, fmt.Sprintf("Reversed a discount of %s BDT", amount), map[string]any{"reason": reason})
	return s.Invoice(ctx, invoiceID)
}
