package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

const (
	feeCategoryNameMax  = 80
	feeDescriptionMax   = 500
	feeStructureNameMax = 120
	feeStructureDescMax = 1000
	feeItemDescMax      = 300
	feeInstallmentName  = 60
	feeReasonMax        = 500
	maxFeeItems         = 40
	minInstallments     = 2
	maxInstallments     = 24
)

var (
	feeCategoryCodeRe  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{0,19}$`)
	feeStructureCodeRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{0,29}$`)

	errFeeCategoryNotFound  = apperror.NotFound("Fee category not found.")
	errFeeStructureNotFound = apperror.NotFound("Fee structure not found.")
	errFeeItemNotFound      = apperror.NotFound("Fee item not found.")
)

// FeeCategoryInput is the body of POST/PUT /fee-categories.
type FeeCategoryInput struct {
	Name         string `json:"name"`
	Code         string `json:"code"`
	Description  string `json:"description"`
	CategoryType string `json:"category_type"`
}

// FeeCategoryStatusInput is the body of PATCH /fee-categories/:id/status.
type FeeCategoryStatusInput struct {
	Status string `json:"status"`
}

// FeeItemInput is one fee item.
type FeeItemInput struct {
	CategoryID       string      `json:"category_id"`
	Amount           json.Number `json:"amount"`
	BillingFrequency string      `json:"billing_frequency"`
	IsCompulsory     *bool       `json:"is_compulsory"` // default true
	Description      string      `json:"description"`
	Version          int         `json:"version"` // update only
}

// FeeStructureInput is the body of POST /fee-structures and PUT /fee-structures/:id.
type FeeStructureInput struct {
	Name           string         `json:"name"`
	Code           string         `json:"code"`
	AcademicYearID string         `json:"academic_year_id"` // create only
	ClassID        string         `json:"class_id"`         // create only
	SectionID      string         `json:"section_id"`       // empty: the whole class
	Description    string         `json:"description"`
	Items          []FeeItemInput `json:"items"`   // create only
	Version        int            `json:"version"` // update only
}

// FeeItemsInput is the body of POST /fee-structures/:id/items.
type FeeItemsInput struct {
	Items []FeeItemInput `json:"items"`
}

// FeeOrderInput is the body of PUT /fee-structures/:id/items/order.
type FeeOrderInput struct {
	ItemIDs []string `json:"item_ids"`
}

// FeeInstallmentInput is one installment of a plan.
type FeeInstallmentInput struct {
	Number     *int        `json:"installment_number"`
	Name       string      `json:"name"`
	Amount     json.Number `json:"amount"`     // fixed-amount plans
	Percentage json.Number `json:"percentage"` // percentage plans
	DueDate    string      `json:"due_date"`
}

// FeePlanInput is the body of PUT /fee-structure-items/:id/installments.
type FeePlanInput struct {
	Mode         string                `json:"mode"` // amount or percent
	Installments []FeeInstallmentInput `json:"installments"`
}

// FeeStatusInput is the body of the archive endpoint.
type FeeStatusInput struct {
	Reason string `json:"reason"`
}

// ListFeeCategoriesInput holds raw listing parameters.
type ListFeeCategoriesInput struct {
	Search, Status, Type string
	Page, PageSize       int
}

// ListFeeStructuresInput holds raw listing parameters.
type ListFeeStructuresInput struct {
	AcademicYearID, ClassID, SectionID, Scope, Status, CategoryID, Frequency, Search string
	Page, PageSize                                                                   int
}

// FeeIssue is one finding of a fee structure check.
type FeeIssue struct {
	Code    string     `json:"code"`
	Message string     `json:"message"`
	ItemID  *uuid.UUID `json:"item_id,omitempty"`
}

// FeeCheck says whether a structure can be published.
type FeeCheck struct {
	Ready    bool       `json:"ready"`
	Issues   []FeeIssue `json:"issues"`
	Warnings []FeeIssue `json:"warnings"`
	// Supersedes is the published structure this revision replaces on publication.
	Supersedes *models.FeeStructure `json:"supersedes"`
}

// FeeStructureDetail is a structure with its items, check and related structures.
type FeeStructureDetail struct {
	*models.FeeStructure
	Scope string           `json:"scope"`
	Items []models.FeeItem `json:"items"`
	Check *FeeCheck        `json:"check"`
	// Related: other published structures of the same year and class.
	Related []models.FeeStructure `json:"related"`
}

// FeeHistory is a structure's revisions and audit trail.
type FeeHistory struct {
	Revisions []models.FeeStructure `json:"revisions"`
	Activity  []models.ActivityItem `json:"activity"`
}

// ApplicableFee is the published structure that applies to a section.
type ApplicableFee struct {
	Structure *FeeStructureDetail `json:"structure"`
	// Scope: "section" (a section override), "class" or "" (none).
	Scope string `json:"scope"`
	Note  string `json:"note,omitempty"`
}

// FeeService manages fee categories and fee structures (Feature 14). It
// defines fee policies only: no invoices, charges or payments.
type FeeService struct {
	repo     repository.FeeRepository
	activity repository.ActivityRepository
}

// NewFeeService creates a FeeService; activity may be nil.
func NewFeeService(repo repository.FeeRepository, activity repository.ActivityRepository) *FeeService {
	return &FeeService{repo: repo, activity: activity}
}

func mapFeeRepoError(err error) error {
	var appErr *apperror.Error
	switch {
	case errors.As(err, &appErr):
		return appErr
	case errors.Is(err, repository.ErrNotFound):
		return errFeeStructureNotFound
	case errors.Is(err, repository.ErrYearNotFound):
		return apperror.Validation(map[string]string{"academic_year_id": "That academic year doesn't exist."})
	case errors.Is(err, repository.ErrFeeCategoryCodeTaken):
		msg := "A fee category with this code already exists."
		return apperror.Conflict("FEE_CATEGORY_CODE_TAKEN", msg, map[string]string{"code": msg})
	case errors.Is(err, repository.ErrFeeCategoryNameTaken):
		msg := "A fee category with this name already exists."
		return apperror.Conflict("FEE_CATEGORY_NAME_TAKEN", msg, map[string]string{"name": msg})
	case errors.Is(err, repository.ErrFeeCategoryInUse):
		return apperror.Conflict("FEE_CATEGORY_IN_USE", "Fee structures use this category, so it can't be deleted. Deactivate it instead.", nil)
	case errors.Is(err, repository.ErrFeeCodeTaken):
		msg := "Another fee structure already uses this code."
		return apperror.Conflict("FEE_STRUCTURE_CODE_TAKEN", msg, map[string]string{"code": msg})
	case errors.Is(err, repository.ErrFeeScopePublished):
		return apperror.Conflict("FEE_STRUCTURE_CONFLICT", "Another fee structure was published for the same academic year, class and scope. Nothing was changed.", nil)
	case errors.Is(err, repository.ErrFeeDuplicateCategory):
		msg := "Each fee category can appear only once in a structure."
		return apperror.Conflict("DUPLICATE_FEE_ITEM", msg, map[string]string{"category_id": msg})
	case errors.Is(err, repository.ErrFeeLocked):
		return apperror.Conflict("FEE_STRUCTURE_LOCKED", "Published and archived fee structures are kept as they are. Create a revision to change the fees.", nil)
	case errors.Is(err, repository.ErrFeeInstallmentTotal):
		return apperror.Conflict("INSTALLMENT_TOTAL_MISMATCH", "The installments must add up exactly to the fee amount. Nothing was saved.", nil)
	case errors.Is(err, repository.ErrFeeDueOutsideYear):
		return apperror.Validation(map[string]string{"installments": "Installments must be due within the academic year."})
	case errors.Is(err, repository.ErrFeeRevisionExists):
		return apperror.Conflict("REVISION_EXISTS", "This fee structure already has a newer revision.", nil)
	case errors.Is(err, repository.ErrFeeConflict):
		return apperror.Conflict("FEE_STRUCTURE_CHANGED",
			"This fee structure was changed by someone else at the same time. Nothing was saved; reload and try again.", nil)
	default:
		return apperror.Internal(err)
	}
}

func (s *FeeService) record(ctx context.Context, actor *models.User, entity string, action string, id uuid.UUID, summary string, meta map[string]any) {
	if s.activity == nil {
		return
	}
	if len(summary) > 255 {
		summary = summary[:252] + "..."
	}
	if err := s.activity.Record(ctx, models.ActivityEntry{
		ActorID: &actor.ID, Action: action, EntityType: entity, EntityID: &id, Summary: summary, Metadata: meta,
	}); err != nil {
		slog.Warn("could not record activity", "action", action, "error", err)
	}
}

func feeLabel(st *models.FeeStructure) string {
	return fmt.Sprintf("%s (%s, %s, %s)", st.Name, st.Code, st.Scope(), st.AcademicYear.Name)
}

func feeError(status int, code, msg string, details map[string]string) error {
	return &apperror.Error{Status: status, Code: code, Message: msg, Details: details}
}

func parseMoneyField(errs validation.Errors, field string, raw json.Number, required bool) models.Money {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		if required {
			errs.Add(field, "Enter an amount.")
		}
		return 0
	}
	m, err := models.ParseMoney(s)
	switch {
	case errors.Is(err, models.ErrMoneyNegative):
		errs.Add(field, "The amount can't be negative.")
	case errors.Is(err, models.ErrMoneyTooLarge):
		errs.Add(field, "The amount is too large.")
	case err != nil:
		errs.Add(field, "Enter an amount with at most two decimals (e.g. 1500 or 1500.50).")
	}
	return m
}

// ---- categories ----

// Categories lists fee categories.
func (s *FeeService) Categories(ctx context.Context, in ListFeeCategoriesInput) ([]models.FeeCategory, int, int, int, error) {
	errs := validation.Errors{}
	f := repository.FeeCategoryFilter{Search: strings.TrimSpace(in.Search)}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st, ok := models.ParseStatus(raw)
		if !ok {
			errs.Add("status", "Choose active or inactive.")
		}
		f.Status = &st
	}
	if raw := strings.TrimSpace(in.Type); raw != "" {
		t, ok := models.ParseFeeCategoryType(raw)
		if !ok {
			errs.Add("category_type", "Choose recurring or one_time.")
		}
		f.Type = &t
	}
	if len(f.Search) > 100 {
		errs.Add("search", "Search is too long.")
	}
	if errs.Any() {
		return nil, 0, 0, 0, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	items, total, err := s.repo.Categories(ctx, f)
	if err != nil {
		return nil, 0, 0, 0, apperror.Internal(err)
	}
	return items, total, f.Page, f.PageSize, nil
}

// Category returns one fee category.
func (s *FeeService) Category(ctx context.Context, id uuid.UUID) (*models.FeeCategory, error) {
	k, err := s.repo.Category(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errFeeCategoryNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return k, nil
}

func parseCategory(in FeeCategoryInput) (*repository.FeeCategoryFields, error) {
	errs := validation.Errors{}
	f := &repository.FeeCategoryFields{Name: validation.NormalizeName(in.Name), Code: strings.ToUpper(strings.TrimSpace(in.Code))}
	validation.Text(errs, "name", "Category name", f.Name, feeCategoryNameMax, true, false)
	switch {
	case f.Code == "":
		errs.Add("code", "Category code is required.")
	case !feeCategoryCodeRe.MatchString(f.Code):
		errs.Add("code", "Use up to 20 letters, digits or hyphens (e.g. TUITION).")
	}
	f.Description = optional(validation.NormalizeText(in.Description))
	if f.Description != nil {
		validation.Text(errs, "description", "Description", *f.Description, feeDescriptionMax, false, true)
	}
	t, ok := models.ParseFeeCategoryType(in.CategoryType)
	if !ok {
		errs.Add("category_type", "Choose recurring or one-time.")
	}
	f.Type = t
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	return f, nil
}

// CreateCategory adds a fee category.
func (s *FeeService) CreateCategory(ctx context.Context, actor *models.User, in FeeCategoryInput) (*models.FeeCategory, error) {
	f, err := parseCategory(in)
	if err != nil {
		return nil, err
	}
	k, err := s.repo.CreateCategory(ctx, *f, actor.ID)
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_category", models.ActivityFeeCategoryCreated, k.ID, fmt.Sprintf("Created fee category %s (%s)", k.Name, k.Code), map[string]any{"category_type": k.Type})
	return k, nil
}

// UpdateCategory edits a category. Once a published or archived structure
// uses it, only its description can change, so fee history reads the same.
func (s *FeeService) UpdateCategory(ctx context.Context, actor *models.User, id uuid.UUID, in FeeCategoryInput) (*models.FeeCategory, error) {
	f, err := parseCategory(in)
	if err != nil {
		return nil, err
	}
	var before models.FeeCategory
	k, err := s.repo.UpdateCategory(ctx, id, actor.ID, func(cur *models.FeeCategory) (*repository.FeeCategoryFields, *models.Status, error) {
		before = *cur
		if cur.Published > 0 && (f.Name != cur.Name || f.Code != cur.Code || f.Type != cur.Type) {
			return nil, nil, feeError(http.StatusConflict, "FEE_CATEGORY_IN_USE",
				"Published fee structures use this category, so its name, code and type are kept as they are. You can still edit the description or deactivate it.", nil)
		}
		if cur.Structures > 0 && f.Type != cur.Type {
			return nil, nil, feeError(http.StatusConflict, "FEE_CATEGORY_IN_USE", "Fee structures use this category, so its type can't change.", nil)
		}
		return f, nil, nil
	})
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errFeeCategoryNotFound
	}
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_category", models.ActivityFeeCategoryUpdated, id, fmt.Sprintf("Updated fee category %s (%s)", k.Name, k.Code),
		map[string]any{"before": map[string]any{"name": before.Name, "code": before.Code, "category_type": before.Type}})
	return k, nil
}

// SetCategoryStatus activates or deactivates a category.
func (s *FeeService) SetCategoryStatus(ctx context.Context, actor *models.User, id uuid.UUID, in FeeCategoryStatusInput) (*models.FeeCategory, error) {
	st, ok := models.ParseStatus(in.Status)
	if !ok {
		return nil, apperror.Validation(map[string]string{"status": "Choose active or inactive."})
	}
	k, err := s.repo.UpdateCategory(ctx, id, actor.ID, func(*models.FeeCategory) (*repository.FeeCategoryFields, *models.Status, error) {
		return nil, &st, nil
	})
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errFeeCategoryNotFound
	}
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_category", models.ActivityFeeCategoryStatus, id, fmt.Sprintf("Marked fee category %s %s", k.Name, st), map[string]any{"status": st})
	return k, nil
}

// DeleteCategory removes a category no fee structure uses.
func (s *FeeService) DeleteCategory(ctx context.Context, actor *models.User, id uuid.UUID) (*models.FeeCategory, error) {
	k, err := s.repo.DeleteCategory(ctx, id, func(cur *models.FeeCategory) error {
		if cur.Structures > 0 {
			return repository.ErrFeeCategoryInUse
		}
		return nil
	})
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errFeeCategoryNotFound
	}
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_category", models.ActivityFeeCategoryDeleted, id, fmt.Sprintf("Deleted fee category %s (%s)", k.Name, k.Code), nil)
	return k, nil
}

// ---- structures: reading ----

// Structures lists fee structures.
func (s *FeeService) Structures(ctx context.Context, in ListFeeStructuresInput) ([]models.FeeStructure, int, int, int, error) {
	errs := validation.Errors{}
	f := repository.FeeStructureFilter{
		AcademicYearID: optionalID(errs, "academic_year_id", in.AcademicYearID),
		ClassID:        optionalID(errs, "class_id", in.ClassID),
		SectionID:      optionalID(errs, "section_id", in.SectionID),
		CategoryID:     optionalID(errs, "category_id", in.CategoryID),
		Search:         strings.TrimSpace(in.Search),
	}
	switch strings.TrimSpace(in.Scope) {
	case "", "all":
	case "class":
		f.ClassWideOnly = true
	default:
		errs.Add("scope", "Choose class or all.")
	}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st, ok := models.ParseFeeStructureStatus(raw)
		if !ok {
			errs.Add("status", "Choose draft, published or archived.")
		}
		f.Status = &st
	}
	if raw := strings.TrimSpace(in.Frequency); raw != "" {
		fr, ok := models.ParseBillingFrequency(raw)
		if !ok {
			errs.Add("billing_frequency", "Choose one_time, monthly, quarterly, half_yearly or annual.")
		}
		f.Frequency = &fr
	}
	if len(f.Search) > 100 {
		errs.Add("search", "Search is too long.")
	}
	if errs.Any() {
		return nil, 0, 0, 0, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	items, total, err := s.repo.Structures(ctx, f)
	if err != nil {
		return nil, 0, 0, 0, apperror.Internal(err)
	}
	return items, total, f.Page, f.PageSize, nil
}

// Stats counts fee structures of an academic year (default: current) and categories.
func (s *FeeService) Stats(ctx context.Context, rawYear string) (*models.FeeStats, error) {
	errs := validation.Errors{}
	id := optionalID(errs, "academic_year_id", rawYear)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	yearID := uuid.Nil
	if id != nil {
		yearID = *id
	}
	st, err := s.repo.Stats(ctx, yearID)
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	return st, nil
}

func (s *FeeService) detail(fc *repository.FeeContext) *FeeStructureDetail {
	st := fc.Structure
	return &FeeStructureDetail{FeeStructure: &st, Scope: st.Scope(), Items: fc.Items, Check: feeCheck(fc), Related: fc.Published}
}

// Structure returns a structure with its items and check.
func (s *FeeService) Structure(ctx context.Context, id uuid.UUID) (*FeeStructureDetail, error) {
	fc, err := s.repo.Context(ctx, id)
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	return s.detail(fc), nil
}

// PublishCheck reports whether a structure can be published.
func (s *FeeService) PublishCheck(ctx context.Context, id uuid.UUID) (*FeeCheck, error) {
	d, err := s.Structure(ctx, id)
	if err != nil {
		return nil, err
	}
	return d.Check, nil
}

// Installments lists an item's installment plan.
func (s *FeeService) Installments(ctx context.Context, itemID uuid.UUID) (*models.FeeItem, error) {
	sid, err := s.repo.ItemStructure(ctx, itemID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errFeeItemNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	d, err := s.Structure(ctx, sid)
	if err != nil {
		return nil, err
	}
	for i := range d.Items {
		if d.Items[i].ID == itemID {
			return &d.Items[i], nil
		}
	}
	return nil, errFeeItemNotFound
}

// History returns every revision of a structure and their audit trail.
func (s *FeeService) History(ctx context.Context, id uuid.UUID) (*FeeHistory, error) {
	d, err := s.Structure(ctx, id)
	if err != nil {
		return nil, err
	}
	revs, err := s.repo.Revisions(ctx, d.Code)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	ids := make([]uuid.UUID, len(revs))
	for i := range revs {
		ids[i] = revs[i].ID
	}
	activity, err := s.repo.History(ctx, ids)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &FeeHistory{Revisions: revs, Activity: activity}, nil
}

// Applicable returns the published structure that applies to a section (or
// an enrollment's section): the section's override if one is published,
// otherwise the class's. A student is never matched to both.
func (s *FeeService) Applicable(ctx context.Context, rawSection, rawEnrollment string) (*ApplicableFee, error) {
	errs := validation.Errors{}
	sectionID := optionalID(errs, "section_id", rawSection)
	enrollmentID := optionalID(errs, "enrollment_id", rawEnrollment)
	if sectionID == nil && enrollmentID == nil && !errs.Any() {
		errs.Add("section_id", "Give a section or an enrollment.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	if enrollmentID != nil {
		sec, err := s.repo.EnrollmentSection(ctx, *enrollmentID)
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperror.NotFound("Enrollment not found.")
		}
		if err != nil {
			return nil, apperror.Internal(err)
		}
		sectionID = &sec
	}
	st, err := s.repo.Applicable(ctx, *sectionID)
	if errors.Is(err, repository.ErrNotFound) {
		return &ApplicableFee{Note: "No fee structure is published for this class and academic year yet."}, nil
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	d, err := s.Structure(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	out := &ApplicableFee{Structure: d, Scope: "class"}
	if st.Section != nil {
		out.Scope = "section"
	}
	return out, nil
}

// ---- structures: checks ----

func sameScope(a, b *models.FeeSectionRef) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.ID == b.ID
}

// feeCheck reviews a structure: issues block publishing, warnings don't.
func feeCheck(fc *repository.FeeContext) *FeeCheck {
	st := &fc.Structure
	t := &fc.Target
	c := &FeeCheck{Issues: []FeeIssue{}, Warnings: []FeeIssue{}}
	issue := func(code, msg string, item *uuid.UUID) {
		c.Issues = append(c.Issues, FeeIssue{Code: code, Message: msg, ItemID: item})
	}
	warn := func(code, msg string) { c.Warnings = append(c.Warnings, FeeIssue{Code: code, Message: msg}) }

	if st.AcademicYear.Status == models.YearCompleted {
		issue("YEAR_COMPLETED", fmt.Sprintf("The %s academic year is completed.", st.AcademicYear.Name), nil)
	}
	if st.Class.Status != models.StatusActive {
		issue("CLASS_INACTIVE", st.Class.Name+" is inactive.", nil)
	}
	if st.Section != nil && !t.SectionFound {
		issue("SECTION_INVALID", fmt.Sprintf("Section %s no longer belongs to %s in %s.", st.Section.Name, st.Class.Name, st.AcademicYear.Name), nil)
	}
	if st.Section != nil && st.Section.Status != models.StatusActive {
		issue("SECTION_INACTIVE", fmt.Sprintf("Section %s is inactive.", st.Section.Name), nil)
	}
	if len(fc.Items) == 0 {
		issue("NO_ITEMS", "Add at least one fee item.", nil)
	}
	compulsory := 0
	for i := range fc.Items {
		it := &fc.Items[i]
		id := it.ID
		name := it.Category.Name
		if it.IsCompulsory {
			compulsory++
		}
		if it.Category.Status != models.StatusActive {
			issue("CATEGORY_INACTIVE", fmt.Sprintf("%s: the fee category is inactive.", name), &id)
		}
		if it.Amount <= 0 {
			issue("AMOUNT_INVALID", fmt.Sprintf("%s: the amount must be greater than zero.", name), &id)
		}
		if !it.Frequency.FitsCategory(it.Category.Type) {
			issue("FREQUENCY_INVALID", fmt.Sprintf("%s: a %s category can't be billed %s.", name, strings.ReplaceAll(string(it.Category.Type), "_", "-"), it.Frequency.Label()), &id)
		}
		if len(it.Installments) > 0 {
			var sum models.Money
			for _, n := range it.Installments {
				sum += n.Amount
			}
			switch {
			case !it.Frequency.AllowsInstallments():
				issue("INSTALLMENTS_INVALID", fmt.Sprintf("%s: only one-time and annual fees can be paid in installments.", name), &id)
			case sum != it.Amount:
				issue("INSTALLMENTS_INVALID", fmt.Sprintf("%s: the installments add up to %s, not %s.", name, sum, it.Amount), &id)
			}
			for _, n := range it.Installments {
				if n.DueDate < st.AcademicYear.StartDate || n.DueDate > st.AcademicYear.EndDate {
					issue("INSTALLMENT_DATE_INVALID", fmt.Sprintf("%s: %s is due outside the academic year.", name, n.Name), &id)
				}
			}
		}
	}
	if len(fc.Items) > 0 && compulsory == 0 {
		warn("NO_COMPULSORY", "Every fee is optional.")
	}
	for i := range fc.Published {
		p := &fc.Published[i]
		switch {
		case st.PreviousID != nil && p.ID == *st.PreviousID:
			c.Supersedes = p
		case sameScope(p.Section, st.Section):
			issue("SCOPE_PUBLISHED", fmt.Sprintf("%s is already published for %s in %s. Create a revision of it, or archive it, instead of publishing a second structure.",
				p.Name, p.Scope(), p.AcademicYear.Name), nil)
		case st.Section == nil && p.Section != nil:
			warn("SECTION_OVERRIDE", fmt.Sprintf("Section %s has its own published structure (%s), which takes precedence for its students.", p.Section.Name, p.Name))
		case st.Section != nil && p.Section == nil:
			warn("OVERRIDES_CLASS", fmt.Sprintf("Students of Section %s will follow this structure instead of the class's %s.", st.Section.Name, p.Name))
		}
	}
	if st.PreviousID != nil && c.Supersedes == nil && st.Status == models.FeeDraft {
		warn("PREVIOUS_NOT_PUBLISHED", "The structure this revision was made from is no longer published.")
	}
	if c.Supersedes != nil {
		warn("SUPERSEDES", fmt.Sprintf("Publishing archives revision %d (%s), which stays readable as history.", c.Supersedes.Revision, c.Supersedes.Name))
	}
	c.Ready = len(c.Issues) == 0
	return c
}

// ---- structures: writing ----

func draftOnlyFee(st *models.FeeStructure) error {
	switch st.Status {
	case models.FeePublished:
		return feeError(http.StatusConflict, "FEE_STRUCTURE_PUBLISHED",
			"This fee structure is published, so it is kept as it is. Create a revision to change the fees.", nil)
	case models.FeeArchived:
		return feeError(http.StatusConflict, "FEE_STRUCTURE_ARCHIVED", "This fee structure is archived and kept as history.", nil)
	}
	if st.AcademicYear.Status == models.YearCompleted {
		return feeError(http.StatusConflict, "ACADEMIC_YEAR_COMPLETED",
			fmt.Sprintf("The %s academic year is completed, so its fee structures can't change.", st.AcademicYear.Name), nil)
	}
	return nil
}

func parseStructureBasics(errs validation.Errors, in FeeStructureInput) repository.FeeStructureFields {
	f := repository.FeeStructureFields{Name: validation.NormalizeName(in.Name), Code: strings.ToUpper(strings.TrimSpace(in.Code))}
	validation.Text(errs, "name", "Structure name", f.Name, feeStructureNameMax, true, false)
	switch {
	case f.Code == "":
		errs.Add("code", "Structure code is required.")
	case !feeStructureCodeRe.MatchString(f.Code):
		errs.Add("code", "Use up to 30 letters, digits or hyphens (e.g. FS-2026-C8).")
	}
	f.Description = optional(validation.NormalizeText(in.Description))
	if f.Description != nil {
		validation.Text(errs, "description", "Description", *f.Description, feeStructureDescMax, false, true)
	}
	f.SectionID = optionalID(errs, "section_id", in.SectionID)
	return f
}

// parseItem validates an item's own fields; prefix keys the errors.
func parseItem(errs validation.Errors, prefix string, in FeeItemInput) repository.FeeItemFields {
	f := repository.FeeItemFields{IsCompulsory: true}
	f.CategoryID = parseRequiredID(errs, prefix+"category_id", in.CategoryID, "Choose a fee category.")
	f.Amount = parseMoneyField(errs, prefix+"amount", in.Amount, true)
	if _, set := errs[prefix+"amount"]; !set && f.Amount <= 0 {
		errs.Add(prefix+"amount", "Enter an amount greater than zero.")
	}
	fr, ok := models.ParseBillingFrequency(in.BillingFrequency)
	if !ok {
		errs.Add(prefix+"billing_frequency", "Choose one-time, monthly, quarterly, half-yearly or annual.")
	}
	f.Frequency = fr
	if in.IsCompulsory != nil {
		f.IsCompulsory = *in.IsCompulsory
	}
	f.Description = optional(validation.NormalizeText(in.Description))
	if f.Description != nil {
		validation.Text(errs, prefix+"description", "Description", *f.Description, feeItemDescMax, false, false)
	}
	return f
}

// checkItem checks an item against the categories: it must exist, suit the
// frequency and — when the category is newly used — be active.
func checkItem(details map[string]string, prefix string, f repository.FeeItemFields, cats map[uuid.UUID]models.FeeCategory, newCategory bool) {
	k, ok := cats[f.CategoryID]
	switch {
	case !ok:
		details[prefix+"category_id"] = "That fee category doesn't exist."
	case newCategory && k.Status != models.StatusActive:
		details[prefix+"category_id"] = k.Name + " is inactive."
	case !f.Frequency.FitsCategory(k.Type):
		if k.Type == models.FeeOneTime {
			details[prefix+"billing_frequency"] = k.Name + " is a one-time fee, so it is billed once."
		} else {
			details[prefix+"billing_frequency"] = k.Name + " is a recurring fee: choose monthly, quarterly, half-yearly or annual."
		}
	}
}

// CreateStructure creates a draft structure, optionally with its items.
func (s *FeeService) CreateStructure(ctx context.Context, actor *models.User, in FeeStructureInput) (*FeeStructureDetail, error) {
	errs := validation.Errors{}
	f := parseStructureBasics(errs, in)
	f.AcademicYearID = parseRequiredID(errs, "academic_year_id", in.AcademicYearID, "Choose an academic year.")
	f.ClassID = parseRequiredID(errs, "class_id", in.ClassID, "Choose a class.")
	if len(in.Items) > maxFeeItems {
		errs.Add("items", fmt.Sprintf("A structure can have at most %d fee items.", maxFeeItems))
	}
	items := make([]repository.FeeItemFields, 0, len(in.Items))
	for i, it := range in.Items {
		items = append(items, parseItem(errs, fmt.Sprintf("items[%d].", i), it))
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	created, err := s.repo.CreateStructure(ctx, f, items, actor.ID, func(t *repository.FeeTarget) error {
		d := map[string]string{}
		switch {
		case t.Year == nil:
			d["academic_year_id"] = "That academic year doesn't exist."
		case t.Year.Status == models.YearCompleted:
			d["academic_year_id"] = fmt.Sprintf("The %s academic year is completed; fee structures can only be set for active or upcoming years.", t.Year.Name)
		}
		switch {
		case t.Class == nil:
			d["class_id"] = "That class doesn't exist."
		case t.Class.Status != models.StatusActive:
			d["class_id"] = t.Class.Name + " is inactive."
		}
		if f.SectionID != nil && t.Year != nil && t.Class != nil {
			switch {
			case !t.SectionFound:
				d["section_id"] = "That section doesn't belong to the selected class and academic year."
			case t.Section.Status != models.StatusActive:
				d["section_id"] = fmt.Sprintf("Section %s is inactive.", t.Section.Name)
			}
		}
		seen := map[uuid.UUID]int{}
		for i, it := range items {
			prefix := fmt.Sprintf("items[%d].", i)
			checkItem(d, prefix, it, t.Categories, true)
			if j, dup := seen[it.CategoryID]; dup {
				d[prefix+"category_id"] = fmt.Sprintf("This category is already item %d.", j+1)
			}
			seen[it.CategoryID] = i
		}
		if len(d) > 0 {
			return apperror.Validation(d)
		}
		if t.CodeTaken {
			return repository.ErrFeeCodeTaken
		}
		return nil
	})
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_structure", models.ActivityFeeStructureCreated, created.ID, "Created fee structure "+feeLabel(created),
		map[string]any{"items": len(items)})
	return s.Structure(ctx, created.ID)
}

// UpdateStructure changes a draft's name, code, description or section scope.
func (s *FeeService) UpdateStructure(ctx context.Context, actor *models.User, id uuid.UUID, in FeeStructureInput) (*FeeStructureDetail, error) {
	errs := validation.Errors{}
	f := parseStructureBasics(errs, in)
	if in.Version < 1 {
		errs.Add("version", "Reload the fee structure and try again.")
	}
	if strings.TrimSpace(in.AcademicYearID) != "" || strings.TrimSpace(in.ClassID) != "" {
		errs.Add("class_id", "The academic year and class of a structure can't change. Create a new structure instead.")
	}
	if len(in.Items) > 0 {
		errs.Add("items", "Change fee items through their own endpoints.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	fc, err := s.repo.Mutate(ctx, id, actor.ID, func(fc *repository.FeeContext) (*repository.FeeWrite, error) {
		st := &fc.Structure
		if err := draftOnlyFee(st); err != nil {
			return nil, err
		}
		if st.Version != in.Version {
			return nil, repository.ErrFeeConflict
		}
		if st.Revision > 1 && f.Code != st.Code {
			return nil, apperror.Validation(map[string]string{"code": "Revisions keep the code of the structure they revise."})
		}
		if f.Code != st.Code {
			t, err := s.repo.Target(ctx, repository.FeeStructureFields{Code: f.Code, AcademicYearID: st.AcademicYear.ID, ClassID: st.Class.ID})
			if err != nil {
				return nil, err
			}
			if t.CodeTaken {
				return nil, repository.ErrFeeCodeTaken
			}
		}
		if f.SectionID != nil {
			t, err := s.repo.Target(ctx, repository.FeeStructureFields{AcademicYearID: st.AcademicYear.ID, ClassID: st.Class.ID, SectionID: f.SectionID})
			if err != nil {
				return nil, err
			}
			if !t.SectionFound {
				return nil, apperror.Validation(map[string]string{"section_id": "That section doesn't belong to the structure's class and academic year."})
			}
			if t.Section.Status != models.StatusActive {
				return nil, apperror.Validation(map[string]string{"section_id": fmt.Sprintf("Section %s is inactive.", t.Section.Name)})
			}
		}
		f.AcademicYearID, f.ClassID = st.AcademicYear.ID, st.Class.ID
		return &repository.FeeWrite{Fields: &f}, nil
	})
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_structure", models.ActivityFeeStructureUpdated, id, "Updated fee structure "+feeLabel(&fc.Structure), nil)
	return s.detail(fc), nil
}

// DeleteStructure removes a draft structure.
func (s *FeeService) DeleteStructure(ctx context.Context, actor *models.User, id uuid.UUID) (*models.FeeStructure, error) {
	st, err := s.repo.DeleteStructure(ctx, id, func(fc *repository.FeeContext) error {
		switch fc.Structure.Status {
		case models.FeePublished:
			return feeError(http.StatusConflict, "FEE_STRUCTURE_PUBLISHED", "Published fee structures can't be deleted. Archive it instead to keep it as history.", nil)
		case models.FeeArchived:
			return feeError(http.StatusConflict, "FEE_STRUCTURE_ARCHIVED", "Archived fee structures are kept as history and can't be deleted.", nil)
		}
		return nil
	})
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_structure", models.ActivityFeeStructureDeleted, id, "Deleted draft fee structure "+feeLabel(st), nil)
	return st, nil
}

// itemChange is a request's change to a draft's items.
type itemChange struct {
	creates []repository.FeeItemFields
	update  *repository.FeeItemUpdate
	delete  *uuid.UUID
	order   []uuid.UUID
}

// planItems applies a change to a draft's items and checks the result.
// Changing the amount of an item with a percentage plan recomputes its
// installments; a fixed-amount plan must be updated first.
func planItems(fc *repository.FeeContext, ch itemChange) (*repository.FeeWrite, error) {
	if err := draftOnlyFee(&fc.Structure); err != nil {
		return nil, err
	}
	w := &repository.FeeWrite{Plans: map[uuid.UUID]*repository.FeePlanWrite{}}
	byID := map[uuid.UUID]*models.FeeItem{}
	used := map[uuid.UUID]uuid.UUID{} // category → item
	for i := range fc.Items {
		it := &fc.Items[i]
		byID[it.ID] = it
		used[it.Category.ID] = it.ID
	}
	d := map[string]string{}
	if ch.delete != nil {
		it, ok := byID[*ch.delete]
		if !ok {
			return nil, errFeeItemNotFound
		}
		delete(used, it.Category.ID)
		w.DeleteItems = []uuid.UUID{*ch.delete}
	}
	if u := ch.update; u != nil {
		it, ok := byID[u.ID]
		if !ok {
			return nil, errFeeItemNotFound
		}
		if it.Version != u.Version {
			return nil, repository.ErrFeeConflict
		}
		checkItem(d, "", u.FeeItemFields, fc.Target.Categories, u.CategoryID != it.Category.ID)
		if other, taken := used[u.CategoryID]; taken && other != u.ID {
			d["category_id"] = "This category is already in the structure."
		}
		if len(it.Installments) > 0 {
			switch {
			case !u.Frequency.AllowsInstallments():
				d["billing_frequency"] = "This fee has an installment plan; remove the plan before billing it " + u.Frequency.Label() + "."
			case u.Amount != it.Amount && *it.InstallmentMode == models.InstallmentByAmount:
				d["amount"] = fmt.Sprintf("The installments add up to %s. Update the installment plan to match a new amount.", it.Amount)
			case u.Amount != it.Amount:
				// Recompute the percentage plan for the new amount.
				pcts := make([]models.Percent, len(it.Installments))
				for i, n := range it.Installments {
					pcts[i] = *n.Percentage
				}
				amounts := models.SplitByPercent(u.Amount, pcts)
				plan := &repository.FeePlanWrite{Mode: it.InstallmentMode}
				for i, n := range it.Installments {
					if amounts[i] <= 0 {
						d["amount"] = "The amount is too small to split into these installments."
						break
					}
					due, _ := time.Parse(models.DateLayout, n.DueDate)
					p := *n.Percentage
					plan.Installments = append(plan.Installments, repository.FeeInstallmentFields{Number: n.Number, Name: n.Name, Percentage: &p, Amount: amounts[i], DueDate: due})
				}
				w.Plans[u.ID] = plan
			}
		}
		delete(used, it.Category.ID)
		used[u.CategoryID] = u.ID
		w.UpdateItems = []repository.FeeItemUpdate{*u}
	}
	for i, c := range ch.creates {
		prefix := fmt.Sprintf("items[%d].", i)
		checkItem(d, prefix, c, fc.Target.Categories, true)
		if _, taken := used[c.CategoryID]; taken {
			d[prefix+"category_id"] = fc.Target.Categories[c.CategoryID].Name + " is already in the structure."
		}
		used[c.CategoryID] = uuid.Nil
	}
	if len(fc.Items)+len(ch.creates)-len(w.DeleteItems) > maxFeeItems {
		d["items"] = fmt.Sprintf("A structure can have at most %d fee items.", maxFeeItems)
	}
	if ch.order != nil {
		if len(ch.order) != len(fc.Items) {
			d["item_ids"] = "List every fee item of the structure exactly once."
		} else {
			seen := map[uuid.UUID]bool{}
			for _, id := range ch.order {
				if _, ok := byID[id]; !ok || seen[id] {
					d["item_ids"] = "List every fee item of the structure exactly once."
					break
				}
				seen[id] = true
			}
		}
		w.Order = ch.order
	}
	if len(d) > 0 {
		return nil, apperror.Validation(d)
	}
	w.CreateItems = ch.creates
	return w, nil
}

func (s *FeeService) mutateItems(ctx context.Context, actor *models.User, structureID uuid.UUID, ch itemChange, summary func(st *models.FeeStructure) string, meta map[string]any) (*FeeStructureDetail, error) {
	fc, err := s.repo.Mutate(ctx, structureID, actor.ID, func(fc *repository.FeeContext) (*repository.FeeWrite, error) {
		return planItems(fc, ch)
	})
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_structure", models.ActivityFeeItemsChanged, structureID, summary(&fc.Structure), meta)
	return s.detail(fc), nil
}

// AddItems adds fee items to a draft.
func (s *FeeService) AddItems(ctx context.Context, actor *models.User, id uuid.UUID, in FeeItemsInput) (*FeeStructureDetail, error) {
	errs := validation.Errors{}
	if len(in.Items) == 0 {
		errs.Add("items", "Add at least one fee item.")
	}
	creates := make([]repository.FeeItemFields, 0, len(in.Items))
	for i, it := range in.Items {
		creates = append(creates, parseItem(errs, fmt.Sprintf("items[%d].", i), it))
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	return s.mutateItems(ctx, actor, id, itemChange{creates: creates},
		func(st *models.FeeStructure) string {
			return fmt.Sprintf("Added %d fee item(s) to %s", len(creates), feeLabel(st))
		},
		map[string]any{"added": len(creates)})
}

func (s *FeeService) itemStructure(ctx context.Context, itemID uuid.UUID) (uuid.UUID, error) {
	sid, err := s.repo.ItemStructure(ctx, itemID)
	if errors.Is(err, repository.ErrNotFound) {
		return uuid.Nil, errFeeItemNotFound
	}
	if err != nil {
		return uuid.Nil, apperror.Internal(err)
	}
	return sid, nil
}

// UpdateItem changes a draft's fee item.
func (s *FeeService) UpdateItem(ctx context.Context, actor *models.User, itemID uuid.UUID, in FeeItemInput) (*FeeStructureDetail, error) {
	errs := validation.Errors{}
	f := parseItem(errs, "", in)
	if in.Version < 1 {
		errs.Add("version", "Reload the fee structure and try again.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	sid, err := s.itemStructure(ctx, itemID)
	if err != nil {
		return nil, err
	}
	return s.mutateItems(ctx, actor, sid, itemChange{update: &repository.FeeItemUpdate{ID: itemID, Version: in.Version, FeeItemFields: f}},
		func(st *models.FeeStructure) string { return "Changed a fee item of " + feeLabel(st) },
		map[string]any{"item_id": itemID, "amount": f.Amount.String(), "billing_frequency": f.Frequency, "is_compulsory": f.IsCompulsory})
}

// DeleteItem removes a draft's fee item (and its installment plan).
func (s *FeeService) DeleteItem(ctx context.Context, actor *models.User, itemID uuid.UUID) (*FeeStructureDetail, error) {
	sid, err := s.itemStructure(ctx, itemID)
	if err != nil {
		return nil, err
	}
	return s.mutateItems(ctx, actor, sid, itemChange{delete: &itemID},
		func(st *models.FeeStructure) string { return "Removed a fee item from " + feeLabel(st) }, map[string]any{"item_id": itemID})
}

// ReorderItems sets the display order of a draft's items.
func (s *FeeService) ReorderItems(ctx context.Context, actor *models.User, id uuid.UUID, in FeeOrderInput) (*FeeStructureDetail, error) {
	errs := validation.Errors{}
	order := make([]uuid.UUID, 0, len(in.ItemIDs))
	for _, raw := range in.ItemIDs {
		u, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			errs.Add("item_ids", "Invalid fee item.")
			break
		}
		order = append(order, u)
	}
	if len(order) == 0 && !errs.Any() {
		errs.Add("item_ids", "List the fee items in their new order.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	return s.mutateItems(ctx, actor, id, itemChange{order: order},
		func(st *models.FeeStructure) string { return "Reordered the fee items of " + feeLabel(st) }, nil)
}

// planInstallments validates a plan for an item and computes exact amounts.
func planInstallments(item *models.FeeItem, year models.YearRef, in FeePlanInput) (*repository.FeePlanWrite, error) {
	errs := validation.Errors{}
	mode := models.InstallmentMode(strings.ToLower(strings.TrimSpace(in.Mode)))
	if mode != models.InstallmentByAmount && mode != models.InstallmentByPercent {
		errs.Add("mode", "Choose fixed amounts or percentages.")
	}
	if !item.Frequency.AllowsInstallments() {
		return nil, apperror.Validation(map[string]string{"installments": fmt.Sprintf(
			"%s is billed %s; only one-time and annual fees are split into installments.", item.Category.Name, item.Frequency.Label())})
	}
	n := len(in.Installments)
	if n < minInstallments || n > maxInstallments {
		errs.Add("installments", fmt.Sprintf("Use between %d and %d installments.", minInstallments, maxInstallments))
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	type row struct {
		f   repository.FeeInstallmentFields
		key string
	}
	rows := make([]row, 0, n)
	seen := map[int]string{}
	var sumAmount models.Money
	var sumPct models.Percent
	pcts := []models.Percent{}
	for i, raw := range in.Installments {
		key := fmt.Sprintf("installments[%d].", i)
		r := row{key: key}
		r.f.Number = i + 1
		if raw.Number != nil {
			r.f.Number = *raw.Number
			if r.f.Number < 1 || r.f.Number > maxInstallments {
				errs.Add(key+"installment_number", fmt.Sprintf("Installment numbers run from 1 to %d.", maxInstallments))
			}
		}
		if prev, dup := seen[r.f.Number]; dup {
			errs.Add(key+"installment_number", fmt.Sprintf("Installment %d is used twice (also %s).", r.f.Number, strings.TrimSuffix(prev, ".")))
		}
		seen[r.f.Number] = key
		r.f.Name = validation.NormalizeName(raw.Name)
		if r.f.Name == "" {
			r.f.Name = fmt.Sprintf("Installment %d", r.f.Number)
		}
		validation.Text(errs, key+"name", "Name", r.f.Name, feeInstallmentName, true, false)
		due, ok := validation.Date(errs, key+"due_date", "Due date", strings.TrimSpace(raw.DueDate))
		if ok {
			ds := due.Format(models.DateLayout)
			if ds < year.StartDate || ds > year.EndDate {
				errs.Add(key+"due_date", fmt.Sprintf("Choose a date within the academic year (%s to %s).", year.StartDate, year.EndDate))
			}
			r.f.DueDate = due
		}
		if mode == models.InstallmentByAmount {
			if strings.TrimSpace(string(raw.Percentage)) != "" {
				errs.Add(key+"percentage", "A fixed-amount plan takes amounts, not percentages.")
			}
			r.f.Amount = parseMoneyField(errs, key+"amount", raw.Amount, true)
			if _, set := errs[key+"amount"]; !set && r.f.Amount <= 0 {
				errs.Add(key+"amount", "Enter an amount greater than zero.")
			}
			sumAmount += r.f.Amount
		} else {
			if strings.TrimSpace(string(raw.Amount)) != "" {
				errs.Add(key+"amount", "A percentage plan takes percentages; the amounts are calculated.")
			}
			s := strings.TrimSpace(string(raw.Percentage))
			p, err := models.ParsePercent(s)
			switch {
			case s == "":
				errs.Add(key+"percentage", "Enter a percentage.")
			case err != nil:
				errs.Add(key+"percentage", "Enter a percentage between 0 and 100 with at most two decimals.")
			case p <= 0:
				errs.Add(key+"percentage", "Enter a percentage greater than zero.")
			}
			pp := p
			r.f.Percentage = &pp
			sumPct += p
		}
		rows = append(rows, r)
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].f.Number < rows[j].f.Number })
	for i := 1; i < len(rows); i++ {
		if !rows[i].f.DueDate.After(rows[i-1].f.DueDate) {
			errs.Add(rows[i].key+"due_date", fmt.Sprintf("Installment %d must be due after installment %d.", rows[i].f.Number, rows[i-1].f.Number))
		}
	}
	switch mode {
	case models.InstallmentByAmount:
		if sumAmount != item.Amount {
			diff := item.Amount - sumAmount
			what := "short of"
			if diff < 0 {
				what, diff = "more than", -diff
			}
			errs.Add("installments", fmt.Sprintf("The installments add up to %s BDT — %s BDT %s the fee amount of %s BDT. They must add up exactly.", sumAmount, diff, what, item.Amount))
		}
	case models.InstallmentByPercent:
		if sumPct != models.FullPercent {
			errs.Add("installments", fmt.Sprintf("The percentages add up to %s%%; they must add up to exactly 100%%.", sumPct))
		}
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	if mode == models.InstallmentByPercent {
		for _, r := range rows {
			pcts = append(pcts, *r.f.Percentage)
		}
		amounts := models.SplitByPercent(item.Amount, pcts)
		for i := range rows {
			if amounts[i] <= 0 {
				return nil, apperror.Validation(map[string]string{rows[i].key + "percentage": "This share of the fee comes to less than 0.01 BDT."})
			}
			rows[i].f.Amount = amounts[i]
		}
	}
	plan := &repository.FeePlanWrite{Mode: &mode}
	for _, r := range rows {
		plan.Installments = append(plan.Installments, r.f)
	}
	return plan, nil
}

// SetInstallments replaces a draft item's installment plan.
func (s *FeeService) SetInstallments(ctx context.Context, actor *models.User, itemID uuid.UUID, in FeePlanInput) (*FeeStructureDetail, error) {
	sid, err := s.itemStructure(ctx, itemID)
	if err != nil {
		return nil, err
	}
	var count int
	fc, err := s.repo.Mutate(ctx, sid, actor.ID, func(fc *repository.FeeContext) (*repository.FeeWrite, error) {
		if err := draftOnlyFee(&fc.Structure); err != nil {
			return nil, err
		}
		for i := range fc.Items {
			if fc.Items[i].ID == itemID {
				plan, err := planInstallments(&fc.Items[i], fc.Structure.AcademicYear, in)
				if err != nil {
					return nil, err
				}
				count = len(plan.Installments)
				return &repository.FeeWrite{Plans: map[uuid.UUID]*repository.FeePlanWrite{itemID: plan}}, nil
			}
		}
		return nil, errFeeItemNotFound
	})
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_structure", models.ActivityFeeInstallments, sid, fmt.Sprintf("Set a %d-installment plan in %s", count, feeLabel(&fc.Structure)),
		map[string]any{"item_id": itemID, "mode": strings.ToLower(in.Mode), "installments": count})
	return s.detail(fc), nil
}

// ClearInstallments removes a draft item's installment plan.
func (s *FeeService) ClearInstallments(ctx context.Context, actor *models.User, itemID uuid.UUID) (*FeeStructureDetail, error) {
	sid, err := s.itemStructure(ctx, itemID)
	if err != nil {
		return nil, err
	}
	fc, err := s.repo.Mutate(ctx, sid, actor.ID, func(fc *repository.FeeContext) (*repository.FeeWrite, error) {
		if err := draftOnlyFee(&fc.Structure); err != nil {
			return nil, err
		}
		return &repository.FeeWrite{Plans: map[uuid.UUID]*repository.FeePlanWrite{itemID: {}}}, nil
	})
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_structure", models.ActivityFeeInstallments, sid, "Removed an installment plan from "+feeLabel(&fc.Structure), map[string]any{"item_id": itemID})
	return s.detail(fc), nil
}

// ---- publication, archiving and revisions ----

// Publish publishes a draft that passes every check. A revision replaces
// (archives) the structure it was made from in the same transaction.
func (s *FeeService) Publish(ctx context.Context, actor *models.User, id uuid.UUID) (*FeeStructureDetail, error) {
	var superseded *models.FeeStructure
	st, err := s.repo.SetStatus(ctx, id, actor.ID, func(fc *repository.FeeContext) (*repository.FeeStatusChange, error) {
		switch fc.Structure.Status {
		case models.FeePublished:
			return nil, feeError(http.StatusConflict, "FEE_STRUCTURE_PUBLISHED", "This fee structure is already published.", nil)
		case models.FeeArchived:
			return nil, feeError(http.StatusConflict, "FEE_STRUCTURE_ARCHIVED", "Archived fee structures can't be published again. Create a revision instead.", nil)
		}
		c := feeCheck(fc)
		if !c.Ready {
			details := map[string]string{}
			for i, it := range c.Issues {
				details[fmt.Sprintf("issues[%d]", i)] = it.Message
			}
			msg := "This fee structure can't be published yet: " + c.Issues[0].Message
			if len(c.Issues) > 1 {
				msg += fmt.Sprintf(" (%d issues in total.)", len(c.Issues))
			}
			return nil, apperror.Conflict("FEE_STRUCTURE_NOT_READY", msg, details)
		}
		ch := &repository.FeeStatusChange{Status: models.FeePublished}
		if c.Supersedes != nil {
			superseded = c.Supersedes
			sid := c.Supersedes.ID
			ch.Supersede = &sid
		}
		return ch, nil
	})
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	meta := map[string]any{"revision": st.Revision, "items": st.Summary.Items}
	if superseded != nil {
		meta["superseded_structure_id"] = superseded.ID
		s.record(ctx, actor, "fee_structure", models.ActivityFeeStructureArchive, superseded.ID,
			fmt.Sprintf("Archived %s, replaced by revision %d", feeLabel(superseded), st.Revision), map[string]any{"replaced_by": st.ID})
	}
	s.record(ctx, actor, "fee_structure", models.ActivityFeeStructurePublish, id, "Published fee structure "+feeLabel(st), meta)
	return s.Structure(ctx, id)
}

// Archive archives a published structure; it stays readable as history.
func (s *FeeService) Archive(ctx context.Context, actor *models.User, id uuid.UUID, in FeeStatusInput) (*FeeStructureDetail, error) {
	errs := validation.Errors{}
	reason := optional(validation.NormalizeText(in.Reason))
	if reason != nil {
		validation.Text(errs, "reason", "Reason", *reason, feeReasonMax, false, true)
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	st, err := s.repo.SetStatus(ctx, id, actor.ID, func(fc *repository.FeeContext) (*repository.FeeStatusChange, error) {
		switch fc.Structure.Status {
		case models.FeeArchived:
			return nil, feeError(http.StatusConflict, "FEE_STRUCTURE_ARCHIVED", "This fee structure is already archived.", nil)
		case models.FeeDraft:
			return nil, feeError(http.StatusConflict, "FEE_STRUCTURE_DRAFT", "Only published fee structures are archived. Delete the draft instead.", nil)
		}
		return &repository.FeeStatusChange{Status: models.FeeArchived, Reason: reason}, nil
	})
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	meta := map[string]any{}
	if reason != nil {
		meta["reason"] = *reason
	}
	s.record(ctx, actor, "fee_structure", models.ActivityFeeStructureArchive, id, "Archived fee structure "+feeLabel(st), meta)
	return s.Structure(ctx, id)
}

// Revise starts a draft revision of a published structure. The published
// structure stays in force until the revision is published.
func (s *FeeService) Revise(ctx context.Context, actor *models.User, id uuid.UUID) (*FeeStructureDetail, error) {
	st, err := s.repo.Revise(ctx, id, actor.ID, func(fc *repository.FeeContext) error {
		cur := &fc.Structure
		switch {
		case cur.Status == models.FeeDraft:
			return feeError(http.StatusConflict, "FEE_STRUCTURE_DRAFT", "This structure is still a draft: edit it directly.", nil)
		case cur.Status == models.FeeArchived:
			return feeError(http.StatusConflict, "FEE_STRUCTURE_ARCHIVED", "Archived fee structures can't be revised. Revise the published one instead.", nil)
		case cur.RevisedByID != nil:
			return feeError(http.StatusConflict, "REVISION_EXISTS", "This fee structure already has a draft revision.", map[string]string{"revision_id": cur.RevisedByID.String()})
		case cur.AcademicYear.Status == models.YearCompleted:
			return feeError(http.StatusConflict, "ACADEMIC_YEAR_COMPLETED", fmt.Sprintf("The %s academic year is completed.", cur.AcademicYear.Name), nil)
		}
		return nil
	})
	if err != nil {
		return nil, mapFeeRepoError(err)
	}
	s.record(ctx, actor, "fee_structure", models.ActivityFeeStructureRevised, st.ID, fmt.Sprintf("Started revision %d of %s", st.Revision, feeLabel(st)),
		map[string]any{"previous_structure_id": id})
	return s.Structure(ctx, st.ID)
}
