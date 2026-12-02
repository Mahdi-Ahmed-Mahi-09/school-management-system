package models

import (
	"time"

	"github.com/google/uuid"
)

// SettingType is the kind of value a setting holds.
type SettingType string

const (
	SettingEnum SettingType = "enum" // one of Options
	SettingBool SettingType = "bool"
	SettingInt  SettingType = "int"  // between Min and Max
	SettingText SettingType = "text" // up to MaxLength characters
	SettingDays SettingType = "days" // a non-empty set of weekdays 0–6 (0 = Sunday)
)

// SettingOption is one allowed value of an enum setting.
type SettingOption struct {
	Value any    `json:"value"`
	Label string `json:"label"`
}

// SettingDef describes a supported setting. Only settings the application
// actually honours are defined; values are validated against the definition.
type SettingDef struct {
	Key         string          `json:"key"`
	Group       string          `json:"group"`
	Label       string          `json:"label"`
	Description string          `json:"description"`
	Type        SettingType     `json:"type"`
	Default     any             `json:"default"`
	Options     []SettingOption `json:"options,omitempty"`
	Min         int             `json:"min,omitempty"`
	Max         int             `json:"max,omitempty"`
	MaxLength   int             `json:"max_length,omitempty"`
	// Locked settings are shown for information and can't be changed.
	Locked bool `json:"locked"`
	// Public settings are needed by every signed-in role to display pages.
	Public bool `json:"-"`
}

// SettingDefs are the settings Classora supports, in display order.
var SettingDefs = []SettingDef{
	{Key: "general.date_format", Group: "general", Label: "Date format", Description: "How dates are shown throughout Classora. Stored dates are not changed.",
		Type: SettingEnum, Default: "medium", Public: true, Options: []SettingOption{{"medium", "2 Dec 2026"}, {"day_month_year", "02/12/2026"}, {"iso", "2026-12-02"}}},
	{Key: "general.time_format", Group: "general", Label: "Time format", Description: "12-hour (1:30 PM) or 24-hour (13:30) clock.",
		Type: SettingEnum, Default: "12h", Public: true, Options: []SettingOption{{"12h", "12-hour"}, {"24h", "24-hour"}}},
	{Key: "general.timezone", Group: "general", Label: "Time zone", Description: "Times are stored in UTC and shown in the school's time zone.",
		Type: SettingEnum, Default: "Asia/Dhaka", Public: true, Locked: true, Options: []SettingOption{{"Asia/Dhaka", "Asia/Dhaka (Bangladesh, UTC+6)"}}},
	{Key: "general.page_size", Group: "general", Label: "Rows per page", Description: "Default page size of reports and the audit log.",
		Type: SettingEnum, Default: 25, Public: true, Options: []SettingOption{{10, "10"}, {15, "15"}, {25, "25"}, {50, "50"}}},
	{Key: "attendance.low_threshold", Group: "attendance", Label: "Low attendance highlight (%)",
		Description: "Attendance below this percentage is highlighted in reports. It doesn't change how attendance is calculated.",
		Type:        SettingInt, Default: 75, Min: 50, Max: 95, Public: true},
	{Key: "routine.default_working_days", Group: "routine", Label: "Default working days for new routines",
		Description: "Pre-selected when a new class routine is created. Existing and published routines keep their own days.",
		Type:        SettingDays, Default: []int{0, 1, 2, 3, 4}, Public: true},
	{Key: "finance.currency_display", Group: "finance", Label: "Currency display",
		Description: "How Bangladeshi Taka amounts are shown. Amounts themselves are never converted or changed.",
		Type:        SettingEnum, Default: "code", Public: true, Options: []SettingOption{{"code", "BDT 1,500.00"}, {"symbol", "৳1,500.00"}}},
	{Key: "notifications.show_badge", Group: "notifications", Label: "Show unread badge on the bell",
		Description: "Shows the unread count on every user's notification bell. Notifications are still delivered when it's hidden.",
		Type:        SettingBool, Default: true, Public: true},
	{Key: "notifications.refresh_seconds", Group: "notifications", Label: "Unread count refresh",
		Description: "How often an open page refreshes the unread count (it also refreshes on navigation and focus).",
		Type:        SettingEnum, Default: 60, Public: true, Options: []SettingOption{{30, "Every 30 seconds"}, {60, "Every minute"}, {120, "Every 2 minutes"}, {300, "Every 5 minutes"}}},
	{Key: "reports.print_school_header", Group: "reports", Label: "School details on printed reports",
		Description: "Prints the school name, address and contact details at the top of reports.", Type: SettingBool, Default: true, Public: true},
	{Key: "reports.print_footer", Group: "reports", Label: "Printed report footer", Description: "Optional note printed at the bottom of reports.",
		Type: SettingText, Default: "", MaxLength: 200, Public: true},
}

// SettingDefFor finds a setting definition.
func SettingDefFor(key string) (SettingDef, bool) {
	for _, d := range SettingDefs {
		if d.Key == key {
			return d, true
		}
	}
	return SettingDef{}, false
}

// StoredSetting is a value saved in system_settings.
type StoredSetting struct {
	Key       string
	Value     any
	Version   int
	UpdatedBy *ActorRef
	UpdatedAt time.Time
}

// SettingChange is one entry of the settings history.
type SettingChange struct {
	ID            int64     `json:"id"`
	Key           string    `json:"key"`
	Label         string    `json:"label"`
	PreviousValue any       `json:"previous_value"` // nil: the default was in effect
	NewValue      any       `json:"new_value"`
	Reason        *string   `json:"reason"`
	ChangedBy     *ActorRef `json:"changed_by"`
	ChangedAt     time.Time `json:"changed_at"`
}

// SchoolProfile is the school's own information. Configured is false until
// an administrator saves it; nothing is pre-filled.
type SchoolProfile struct {
	Configured      bool       `json:"configured"`
	SchoolName      string     `json:"school_name"`
	SchoolCode      *string    `json:"school_code"`
	Address         *string    `json:"address"`
	Phone           *string    `json:"phone"`
	Email           *string    `json:"email"`
	Website         *string    `json:"website"`
	EstablishedYear *int       `json:"established_year"`
	PrincipalName   *string    `json:"principal_name"`
	HasLogo         bool       `json:"has_logo"`
	LogoUpdatedAt   *time.Time `json:"logo_updated_at"`
	Version         int        `json:"version"`
	UpdatedBy       *ActorRef  `json:"updated_by"`
	UpdatedAt       *time.Time `json:"updated_at"`
}

// AuditEntry is one activity log record as shown in the audit trail.
type AuditEntry struct {
	ID         int64          `json:"id"`
	Action     string         `json:"action"`
	Module     string         `json:"module"`
	EntityType string         `json:"entity_type"`
	EntityID   *uuid.UUID     `json:"entity_id"`
	Summary    string         `json:"summary"`
	Metadata   map[string]any `json:"metadata,omitempty"`
	Actor      *AuditActor    `json:"actor"`
	CreatedAt  time.Time      `json:"created_at"`
}

// AuditActor is who performed an audited action (no contact details).
type AuditActor struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Username string    `json:"username"`
	Role     Role      `json:"role"`
}

// Activity actions for settings.
const (
	ActivitySettingsUpdated      = "settings.updated"
	ActivitySchoolProfileUpdated = "settings.school_profile_updated"
	ActivitySchoolLogoUpdated    = "settings.school_logo_updated"
)

// GradeBand is one row of the grading scale.
type GradeBand struct {
	MinPercent int64  `json:"min_percent"`
	MaxPercent int64  `json:"max_percent"`
	Letter     string `json:"grade"`
	Point      Marks  `json:"grade_point"`
}

// GradeScale returns the grading scale used by result processing (read-only).
func GradeScale() []GradeBand {
	out := make([]GradeBand, 0, len(gradeBands)+1)
	upper := int64(100)
	for i, b := range gradeBands {
		max := upper
		if i > 0 {
			max = gradeBands[i-1].MinPercent - 1
		}
		out = append(out, GradeBand{MinPercent: b.MinPercent, MaxPercent: max, Letter: b.Grade.Letter, Point: Marks(b.Grade.Point)})
	}
	out = append(out, GradeBand{MinPercent: 0, MaxPercent: gradeBands[len(gradeBands)-1].MinPercent - 1, Letter: GradeF.Letter, Point: Marks(GradeF.Point)})
	return out
}
