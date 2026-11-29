package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

var (
	ErrFeeCategoryCodeTaken = errors.New("fee category code already exists")
	ErrFeeCategoryNameTaken = errors.New("fee category name already exists")
	// ErrFeeCategoryInUse: fee structures reference the category.
	ErrFeeCategoryInUse = errors.New("fee category is used by fee structures")
	// ErrFeeCodeTaken: another structure (chain) already uses the code.
	ErrFeeCodeTaken = errors.New("fee structure code already exists")
	// ErrFeeScopePublished: another structure is published for the same year, class and scope.
	ErrFeeScopePublished = errors.New("a fee structure is already published for this scope")
	// ErrFeeDuplicateCategory: a category appears twice in one structure.
	ErrFeeDuplicateCategory = errors.New("fee category already in the structure")
	// ErrFeeLocked: published and archived structures are history.
	ErrFeeLocked = errors.New("fee structure can no longer change")
	// ErrFeeInstallmentTotal: an item's installments don't add up to its amount.
	ErrFeeInstallmentTotal = errors.New("installments don't add up to the fee amount")
	// ErrFeeDueOutsideYear: an installment is due outside the academic year.
	ErrFeeDueOutsideYear = errors.New("installment due outside the academic year")
	// ErrFeeRevisionExists: the structure already has a newer revision.
	ErrFeeRevisionExists = errors.New("fee structure already has a revision")
	// ErrFeeConflict: a concurrent change (stale version or vanished reference); nothing was saved.
	ErrFeeConflict = errors.New("fee structure changed concurrently")
)

// FeeCategoryFilter controls category listings.
type FeeCategoryFilter struct {
	Search         string
	Status         *models.Status
	Type           *models.FeeCategoryType
	Page, PageSize int
}

// FeeCategoryFields are the editable fields of a category.
type FeeCategoryFields struct {
	Name        string
	Code        string
	Description *string
	Type        models.FeeCategoryType
}

// FeeStructureFilter controls structure listings.
type FeeStructureFilter struct {
	AcademicYearID *uuid.UUID
	ClassID        *uuid.UUID
	SectionID      *uuid.UUID
	ClassWideOnly  bool // only structures for the whole class
	Status         *models.FeeStructureStatus
	CategoryID     *uuid.UUID
	Frequency      *models.BillingFrequency
	Search         string
	Page, PageSize int
}

// FeeStructureFields are a structure's own fields.
type FeeStructureFields struct {
	Name           string
	Code           string
	AcademicYearID uuid.UUID
	ClassID        uuid.UUID
	SectionID      *uuid.UUID
	Description    *string
}

// FeeTarget is the academic year, class and section a structure is for, as
// found in the database.
type FeeTarget struct {
	Year         *models.YearRef
	Class        *models.ClassRef
	Section      *models.FeeSectionRef
	SectionFound bool // section given and found in that class and year
	// Categories: every category, for item checks.
	Categories map[uuid.UUID]models.FeeCategory
	// CodeTaken: the code is used by another structure chain.
	CodeTaken bool
}

// FeeItemFields are the fields of a fee item.
type FeeItemFields struct {
	CategoryID   uuid.UUID
	Amount       models.Money
	Frequency    models.BillingFrequency
	IsCompulsory bool
	Description  *string
}

// FeeItemUpdate changes an item; Version is the version the caller read.
type FeeItemUpdate struct {
	ID      uuid.UUID
	Version int
	FeeItemFields
}

// FeeInstallmentFields is one installment of a plan, amounts already exact.
type FeeInstallmentFields struct {
	Number     int
	Name       string
	Percentage *models.Percent
	Amount     models.Money
	DueDate    time.Time
}

// FeePlanWrite replaces an item's installment plan (Mode nil clears it).
type FeePlanWrite struct {
	Mode         *models.InstallmentMode
	Installments []FeeInstallmentFields
}

// FeeWrite is what a planner decided for a draft structure.
type FeeWrite struct {
	Fields      *FeeStructureFields // basic information (nil: unchanged)
	CreateItems []FeeItemFields
	UpdateItems []FeeItemUpdate
	DeleteItems []uuid.UUID
	Order       []uuid.UUID // item ids in display order (nil: unchanged)
	Plans       map[uuid.UUID]*FeePlanWrite
}

// FeeContext is a structure with its items and what checks need, read under locks for writes.
type FeeContext struct {
	Structure models.FeeStructure
	Items     []models.FeeItem
	Target    FeeTarget
	// Published: other published structures of the same year and class
	// (any scope), for conflict checks.
	Published []models.FeeStructure
}

// FeeStatusChange is a status transition decided by a planner.
type FeeStatusChange struct {
	Status models.FeeStructureStatus
	Reason *string
	// Supersede: a published structure archived in the same transaction
	// (the one this revision replaces).
	Supersede *uuid.UUID
}

// FeeRepository persists fee categories and fee structures.
type FeeRepository interface {
	Categories(ctx context.Context, f FeeCategoryFilter) ([]models.FeeCategory, int, error)
	Category(ctx context.Context, id uuid.UUID) (*models.FeeCategory, error)
	CreateCategory(ctx context.Context, f FeeCategoryFields, actorID uuid.UUID) (*models.FeeCategory, error)
	// UpdateCategory saves plan's fields and status (nil: unchanged).
	UpdateCategory(ctx context.Context, id, actorID uuid.UUID, plan func(cur *models.FeeCategory) (*FeeCategoryFields, *models.Status, error)) (*models.FeeCategory, error)
	DeleteCategory(ctx context.Context, id uuid.UUID, check func(cur *models.FeeCategory) error) (*models.FeeCategory, error)

	Structures(ctx context.Context, f FeeStructureFilter) ([]models.FeeStructure, int, error)
	Stats(ctx context.Context, yearID uuid.UUID) (*models.FeeStats, error)
	// Context reads a structure with its items and checks (read-only).
	Context(ctx context.Context, id uuid.UUID) (*FeeContext, error)
	// ItemStructure returns the structure an item belongs to.
	ItemStructure(ctx context.Context, itemID uuid.UUID) (uuid.UUID, error)
	// Revisions lists every revision sharing a code, oldest first.
	Revisions(ctx context.Context, code string) ([]models.FeeStructure, error)
	History(ctx context.Context, ids []uuid.UUID) ([]models.ActivityItem, error)
	// Target reads the year, class, section and categories for a new structure.
	Target(ctx context.Context, f FeeStructureFields) (*FeeTarget, error)
	// Applicable returns the published structure that applies to a section:
	// its section override if there is one, else its class's structure.
	Applicable(ctx context.Context, sectionID uuid.UUID) (*models.FeeStructure, error)
	// EnrollmentSection returns the section of an enrollment.
	EnrollmentSection(ctx context.Context, enrollmentID uuid.UUID) (uuid.UUID, error)
	Year(ctx context.Context, id uuid.UUID) (*models.YearRef, error)

	CreateStructure(ctx context.Context, f FeeStructureFields, items []FeeItemFields, actorID uuid.UUID, check func(t *FeeTarget) error) (*models.FeeStructure, error)
	// Mutate locks a draft's scope and saves plan's changes in one transaction.
	Mutate(ctx context.Context, id, actorID uuid.UUID, plan func(fc *FeeContext) (*FeeWrite, error)) (*FeeContext, error)
	DeleteStructure(ctx context.Context, id uuid.UUID, check func(fc *FeeContext) error) (*models.FeeStructure, error)
	SetStatus(ctx context.Context, id, actorID uuid.UUID, plan func(fc *FeeContext) (*FeeStatusChange, error)) (*models.FeeStructure, error)
	// Revise copies a published structure (items and installments) into a new draft revision.
	Revise(ctx context.Context, id, actorID uuid.UUID, check func(fc *FeeContext) error) (*models.FeeStructure, error)
}
