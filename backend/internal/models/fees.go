package models

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Money is an amount in hundredths of the currency unit (paisa for BDT), so
// fee arithmetic is exact. It is stored as NUMERIC(12,2) and sent to clients
// as a decimal string ("1500.00").
type Money int64

// MaxMoney is the largest amount stored (NUMERIC(12,2)).
const MaxMoney Money = 999999999999

var (
	ErrMoneyFormat   = errors.New("amount must be a number with at most two decimals")
	ErrMoneyNegative = errors.New("amount can't be negative")
	ErrMoneyTooLarge = errors.New("amount is too large")
)

// parseHundredths parses "12", "12.5" or "12.50" (no sign, at most two
// decimals, at most maxWhole whole digits) into hundredths.
func parseHundredths(s string, maxWhole int) (int64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if strings.HasPrefix(s, "-") {
		if _, err := strconv.ParseFloat(s, 64); err == nil {
			return 0, ErrMoneyNegative
		}
		return 0, ErrMoneyFormat
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 || (hasDot && frac == "") {
		return 0, ErrMoneyFormat
	}
	for _, r := range whole + frac {
		if r < '0' || r > '9' {
			return 0, ErrMoneyFormat
		}
	}
	whole = strings.TrimLeft(whole, "0")
	if len(whole) > maxWhole {
		return 0, ErrMoneyTooLarge
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, _ := strconv.ParseInt("0"+whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	return w*100 + f, nil
}

func formatHundredths(v int64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	f := strconv.FormatInt(v%100, 10)
	if len(f) < 2 {
		f = "0" + f
	}
	return sign + strconv.FormatInt(v/100, 10) + "." + f
}

// ParseMoney parses a non-negative amount with at most two decimals.
func ParseMoney(s string) (Money, error) {
	v, err := parseHundredths(s, 10)
	if err != nil {
		return 0, err
	}
	if Money(v) > MaxMoney {
		return 0, ErrMoneyTooLarge
	}
	return Money(v), nil
}

// String formats the amount with two decimals ("1500.00").
func (m Money) String() string { return formatHundredths(int64(m)) }

// MarshalJSON sends the amount as a decimal string so no precision is lost.
func (m Money) MarshalJSON() ([]byte, error) { return []byte(`"` + m.String() + `"`), nil }

// Percent is a percentage in hundredths of a percent (10000 = 100%).
type Percent int64

// FullPercent is 100%.
const FullPercent Percent = 10000

// ParsePercent parses a percentage with at most two decimals (0–100).
func ParsePercent(s string) (Percent, error) {
	v, err := parseHundredths(s, 3)
	if err != nil {
		return 0, err
	}
	if Percent(v) > FullPercent {
		return 0, ErrMoneyTooLarge
	}
	return Percent(v), nil
}

func (p Percent) String() string { return formatHundredths(int64(p)) }

// MarshalJSON sends the percentage as a decimal string ("33.33").
func (p Percent) MarshalJSON() ([]byte, error) { return []byte(`"` + p.String() + `"`), nil }

// SplitByPercent divides total by the percentages, which must add up to
// 100%. Every share but the last is rounded down to the paisa; the last
// takes the remainder, so the shares always add up exactly to total.
func SplitByPercent(total Money, percents []Percent) []Money {
	out := make([]Money, len(percents))
	var used Money
	for i, p := range percents {
		if i == len(percents)-1 {
			out[i] = total - used
			break
		}
		out[i] = Money(int64(total) * int64(p) / int64(FullPercent))
		used += out[i]
	}
	return out
}

// FeeCategoryType says whether a fee is charged once or repeatedly.
type FeeCategoryType string

const (
	FeeRecurring FeeCategoryType = "recurring"
	FeeOneTime   FeeCategoryType = "one_time"
)

// ParseFeeCategoryType parses a category type case-insensitively.
func ParseFeeCategoryType(s string) (FeeCategoryType, bool) {
	t := FeeCategoryType(strings.ToLower(strings.TrimSpace(s)))
	return t, t == FeeRecurring || t == FeeOneTime
}

// BillingFrequency is how often a fee item is charged.
type BillingFrequency string

const (
	BillOneTime    BillingFrequency = "one_time"
	BillMonthly    BillingFrequency = "monthly"
	BillQuarterly  BillingFrequency = "quarterly"
	BillHalfYearly BillingFrequency = "half_yearly"
	BillAnnual     BillingFrequency = "annual"
)

// BillingFrequencies lists every frequency in display order.
var BillingFrequencies = []BillingFrequency{BillOneTime, BillMonthly, BillQuarterly, BillHalfYearly, BillAnnual}

// ParseBillingFrequency parses a frequency case-insensitively.
func ParseBillingFrequency(s string) (BillingFrequency, bool) {
	f := BillingFrequency(strings.ToLower(strings.TrimSpace(s)))
	for _, v := range BillingFrequencies {
		if f == v {
			return f, true
		}
	}
	return f, false
}

// Label names the frequency for messages ("half-yearly").
func (f BillingFrequency) Label() string {
	return strings.ReplaceAll(string(f), "_", "-")
}

// AllowsInstallments reports whether a fee of this frequency (charged once
// per year or once only) can be split into installments.
func (f BillingFrequency) AllowsInstallments() bool { return f == BillOneTime || f == BillAnnual }

// FitsCategory reports whether the frequency suits the category type:
// one-time categories are charged once, recurring ones periodically.
func (f BillingFrequency) FitsCategory(t FeeCategoryType) bool {
	if t == FeeOneTime {
		return f == BillOneTime
	}
	return f != BillOneTime
}

// FeeStructureStatus is the lifecycle state of a fee structure.
type FeeStructureStatus string

const (
	FeeDraft     FeeStructureStatus = "draft"
	FeePublished FeeStructureStatus = "published"
	FeeArchived  FeeStructureStatus = "archived"
)

// ParseFeeStructureStatus parses a status case-insensitively.
func ParseFeeStructureStatus(s string) (FeeStructureStatus, bool) {
	st := FeeStructureStatus(strings.ToLower(strings.TrimSpace(s)))
	return st, st == FeeDraft || st == FeePublished || st == FeeArchived
}

// InstallmentMode is how an installment plan was entered.
type InstallmentMode string

const (
	InstallmentByAmount  InstallmentMode = "amount"
	InstallmentByPercent InstallmentMode = "percent"
)

// FeeCategory is a fee head (Tuition Fee, Admission Fee, …).
type FeeCategory struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	Code        string          `json:"code"`
	Description *string         `json:"description"`
	Type        FeeCategoryType `json:"category_type"`
	Status      Status          `json:"status"`
	// Structures is how many fee structures use the category; Published how
	// many of them are published or archived (kept as history).
	Structures int       `json:"structure_count"`
	Published  int       `json:"published_count"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// FeeCategoryRef summarises a category.
type FeeCategoryRef struct {
	ID     uuid.UUID       `json:"id"`
	Name   string          `json:"name"`
	Code   string          `json:"code"`
	Type   FeeCategoryType `json:"category_type"`
	Status Status          `json:"status"`
}

// FeeInstallment is one part of a fee item's installment plan.
type FeeInstallment struct {
	ID         uuid.UUID `json:"id"`
	ItemID     uuid.UUID `json:"item_id"`
	Number     int       `json:"installment_number"`
	Name       string    `json:"name"`
	Percentage *Percent  `json:"percentage"`
	Amount     Money     `json:"amount"`
	DueDate    string    `json:"due_date"` // YYYY-MM-DD
}

// FeeItem is one fee of a structure.
type FeeItem struct {
	ID              uuid.UUID        `json:"id"`
	StructureID     uuid.UUID        `json:"structure_id"`
	Category        FeeCategoryRef   `json:"category"`
	Amount          Money            `json:"amount"`
	Frequency       BillingFrequency `json:"billing_frequency"`
	IsCompulsory    bool             `json:"is_compulsory"`
	Description     *string          `json:"description"`
	DisplayOrder    int              `json:"display_order"`
	InstallmentMode *InstallmentMode `json:"installment_mode"`
	Installments    []FeeInstallment `json:"installments"`
	Version         int              `json:"version"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

// FrequencyTotal adds up a structure's items of one billing frequency.
// Amounts of different frequencies are never added together.
type FrequencyTotal struct {
	Frequency  BillingFrequency `json:"billing_frequency"`
	Items      int              `json:"items"`
	Compulsory Money            `json:"compulsory"`
	Optional   Money            `json:"optional"`
}

// FeeSummaryTotals is a structure's totals by frequency.
type FeeSummaryTotals struct {
	Items           int              `json:"items"`
	CompulsoryItems int              `json:"compulsory_items"`
	OptionalItems   int              `json:"optional_items"`
	ByFrequency     []FrequencyTotal `json:"by_frequency"` // only frequencies in use, in display order
}

// Summarize totals items per billing frequency.
func Summarize(items []FeeItem) FeeSummaryTotals {
	s := FeeSummaryTotals{ByFrequency: []FrequencyTotal{}}
	by := map[BillingFrequency]*FrequencyTotal{}
	for _, it := range items {
		s.Items++
		t := by[it.Frequency]
		if t == nil {
			t = &FrequencyTotal{Frequency: it.Frequency}
			by[it.Frequency] = t
		}
		t.Items++
		if it.IsCompulsory {
			s.CompulsoryItems++
			t.Compulsory += it.Amount
		} else {
			s.OptionalItems++
			t.Optional += it.Amount
		}
	}
	for _, f := range BillingFrequencies {
		if t := by[f]; t != nil {
			s.ByFrequency = append(s.ByFrequency, *t)
		}
	}
	return s
}

// FeeSectionRef is the section a structure overrides (nil for the whole class).
type FeeSectionRef struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Status Status    `json:"status"`
}

// FeeStructure is the fee policy of a class (or one section) in an academic year.
type FeeStructure struct {
	ID            uuid.UUID          `json:"id"`
	Name          string             `json:"name"`
	Code          string             `json:"code"`
	AcademicYear  YearRef            `json:"academic_year"`
	Class         ClassRef           `json:"class"`
	Section       *FeeSectionRef     `json:"section"`
	Description   *string            `json:"description"`
	Currency      string             `json:"currency"`
	Status        FeeStructureStatus `json:"status"`
	Revision      int                `json:"revision"`
	PreviousID    *uuid.UUID         `json:"previous_structure_id"`
	RevisedByID   *uuid.UUID         `json:"revised_by_structure_id"` // the newer revision, if any
	Version       int                `json:"version"`
	Summary       FeeSummaryTotals   `json:"summary"`
	PublishedAt   *time.Time         `json:"published_at"`
	PublishedBy   *ActorRef          `json:"published_by"`
	ArchivedAt    *time.Time         `json:"archived_at"`
	ArchivedBy    *ActorRef          `json:"archived_by"`
	ArchiveReason *string            `json:"archive_reason"`
	CreatedBy     *ActorRef          `json:"created_by"`
	UpdatedBy     *ActorRef          `json:"updated_by"`
	CreatedAt     time.Time          `json:"created_at"`
	UpdatedAt     time.Time          `json:"updated_at"`
}

// Scope describes who the structure applies to.
func (s *FeeStructure) Scope() string {
	if s.Section != nil {
		return s.Class.Name + " – Section " + s.Section.Name
	}
	return s.Class.Name + " (all sections)"
}

// FeeStats counts fee structures and categories.
type FeeStats struct {
	AcademicYear     *YearRef `json:"academic_year"`
	Structures       int      `json:"structures"`
	Published        int      `json:"published"`
	Draft            int      `json:"draft"`
	Archived         int      `json:"archived"`
	Categories       int      `json:"categories"`
	ActiveCategories int      `json:"active_categories"`
	// Classes of the year that have no published structure covering them.
	Classes           int `json:"classes"`
	ClassesNotCovered int `json:"classes_without_published_structure"`
}

// Activity actions for fees.
const (
	ActivityFeeCategoryCreated  = "fee_category.created"
	ActivityFeeCategoryUpdated  = "fee_category.updated"
	ActivityFeeCategoryStatus   = "fee_category.status_changed"
	ActivityFeeCategoryDeleted  = "fee_category.deleted"
	ActivityFeeStructureCreated = "fee_structure.created"
	ActivityFeeStructureUpdated = "fee_structure.updated"
	ActivityFeeStructureDeleted = "fee_structure.deleted"
	ActivityFeeItemsChanged     = "fee_structure.items_changed"
	ActivityFeeInstallments     = "fee_structure.installments_changed"
	ActivityFeeStructurePublish = "fee_structure.published"
	ActivityFeeStructureArchive = "fee_structure.archived"
	ActivityFeeStructureRevised = "fee_structure.revision_created"
)
