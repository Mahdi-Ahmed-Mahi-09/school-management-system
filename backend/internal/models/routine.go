package models

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// RoutineStatus is the lifecycle state of a class routine.
type RoutineStatus string

const (
	RoutineDraft     RoutineStatus = "draft"
	RoutinePublished RoutineStatus = "published"
	RoutineArchived  RoutineStatus = "archived"
)

// RoutineStatuses lists every status in display order.
var RoutineStatuses = []RoutineStatus{RoutineDraft, RoutinePublished, RoutineArchived}

// ParseRoutineStatus parses a status case-insensitively.
func ParseRoutineStatus(s string) (RoutineStatus, bool) {
	st := RoutineStatus(strings.ToLower(strings.TrimSpace(s)))
	for _, v := range RoutineStatuses {
		if st == v {
			return st, true
		}
	}
	return st, false
}

// EntryType tells a teaching period from a break.
type EntryType string

const (
	EntryClass EntryType = "class"
	EntryBreak EntryType = "break"
)

// ParseEntryType parses an entry type case-insensitively.
func ParseEntryType(s string) (EntryType, bool) {
	t := EntryType(strings.ToLower(strings.TrimSpace(s)))
	return t, t == EntryClass || t == EntryBreak
}

// DayNames names days by number, like JavaScript's getDay(): 0 = Sunday.
var DayNames = [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// DayName names a day number ("" when out of range).
func DayName(d int) string {
	if d < 0 || d > 6 {
		return ""
	}
	return DayNames[d]
}

// ClockMinutes converts "HH:MM" to minutes after midnight (-1 when malformed).
func ClockMinutes(hhmm string) int {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}

// TimesOverlap reports whether two half-open periods [aStart, aEnd) and
// [bStart, bEnd) on the same day overlap. Times are "HH:MM", so they compare
// as strings; a period ending exactly when the next starts does not overlap.
func TimesOverlap(aStart, aEnd, bStart, bEnd string) bool {
	return aStart < bEnd && aEnd > bStart
}

// SameRoom compares room labels case- and space-insensitively; rooms that
// aren't set never clash.
func SameRoom(a, b *string) bool {
	if a == nil || b == nil {
		return false
	}
	x, y := strings.ToLower(strings.Join(strings.Fields(*a), " ")), strings.ToLower(strings.Join(strings.Fields(*b), " "))
	return x != "" && x == y
}

// RoutineSectionRef is the section a routine belongs to.
type RoutineSectionRef struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Code       *string   `json:"code"`
	RoomNumber *string   `json:"room_number"`
	Status     Status    `json:"status"`
}

// ClassRoutine is the weekly timetable of one section in one academic year.
type ClassRoutine struct {
	ID            uuid.UUID         `json:"id"`
	Name          *string           `json:"name"`
	AcademicYear  YearRef           `json:"academic_year"`
	Class         ClassRef          `json:"class"`
	Section       RoutineSectionRef `json:"section"`
	Status        RoutineStatus     `json:"status"`
	WorkingDays   []int             `json:"working_days"`
	Version       int               `json:"version"`
	Periods       int               `json:"period_count"` // class periods
	Breaks        int               `json:"break_count"`
	Teachers      int               `json:"teacher_count"` // distinct teachers
	PublishedAt   *time.Time        `json:"published_at"`
	PublishedBy   *ActorRef         `json:"published_by"`
	ArchivedAt    *time.Time        `json:"archived_at"`
	ArchivedBy    *ActorRef         `json:"archived_by"`
	ArchiveReason *string           `json:"archive_reason"`
	CreatedBy     *ActorRef         `json:"created_by"`
	UpdatedBy     *ActorRef         `json:"updated_by"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// Title is the routine's name, or "Class – Section" when it has none.
func (r *ClassRoutine) Title() string {
	if r.Name != nil {
		return *r.Name
	}
	return r.Class.Name + " – Section " + r.Section.Name
}

// RoutineEntry is one period of a routine: a class or a break.
type RoutineEntry struct {
	ID           uuid.UUID   `json:"id"`
	RoutineID    uuid.UUID   `json:"routine_id"`
	Day          int         `json:"day_of_week"`
	StartTime    string      `json:"start_time"` // HH:MM
	EndTime      string      `json:"end_time"`
	PeriodNumber *int        `json:"period_number"`
	Label        *string     `json:"label"`
	Type         EntryType   `json:"entry_type"`
	Subject      *SubjectRef `json:"subject"`
	Teacher      *TeacherRef `json:"teacher"`
	RoomNumber   *string     `json:"room_number"`
	Version      int         `json:"version"`
	UpdatedBy    *ActorRef   `json:"updated_by"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

// RoutineRef summarises a routine in schedule views.
type RoutineRef struct {
	ID     uuid.UUID     `json:"id"`
	Name   *string       `json:"name"`
	Status RoutineStatus `json:"status"`
}

// ScheduleItem is a routine entry with where it is taught, for teacher-wise
// and daily views.
type ScheduleItem struct {
	RoutineEntry
	Routine      RoutineRef        `json:"routine"`
	AcademicYear YearRef           `json:"academic_year"`
	Class        ClassRef          `json:"class"`
	Section      RoutineSectionRef `json:"section"`
}

// RoutineStats counts one academic year's routines.
type RoutineStats struct {
	AcademicYear *YearRef `json:"academic_year"`
	// Active routines are drafts and published ones (archived are history).
	Active    int `json:"active"`
	Published int `json:"published"`
	Draft     int `json:"draft"`
	Archived  int `json:"archived"`
	// Periods are class periods of active routines; Teachers the distinct
	// teachers who teach them.
	Periods  int `json:"periods"`
	Teachers int `json:"teachers"`
	// Sections of the year and how many of them have no active routine.
	Sections          int `json:"sections"`
	SectionsNoRoutine int `json:"sections_without_routine"`
	// PeriodsToday: class periods of published routines on today's weekday.
	PeriodsToday int `json:"periods_today"`
	Today        int `json:"today"` // today's weekday (0 = Sunday)
}

// Activity actions for class routines.
const (
	ActivityRoutineCreated      = "class_routine.created"
	ActivityRoutineUpdated      = "class_routine.updated"
	ActivityRoutineDeleted      = "class_routine.deleted"
	ActivityRoutineCopied       = "class_routine.copied"
	ActivityRoutineEntryAdded   = "class_routine.entry_added"
	ActivityRoutineEntryChanged = "class_routine.entry_changed"
	ActivityRoutineEntryRemoved = "class_routine.entry_removed"
	ActivityRoutinePublished    = "class_routine.published"
	ActivityRoutineArchived     = "class_routine.archived"
)
