package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

var (
	// ErrRoutineExists: the section already has a current (draft or published) routine.
	ErrRoutineExists = errors.New("section already has a current routine")
	// ErrRoutineConflict: another change was saved at the same time (a version
	// mismatch, a duplicate or a reference that disappeared); nothing was saved.
	ErrRoutineConflict = errors.New("routine changed concurrently")
	// Overlap errors are raised by the exclusion constraints.
	ErrRoutineSectionOverlap = errors.New("section periods overlap")
	ErrRoutineTeacherOverlap = errors.New("teacher periods overlap")
	ErrRoutineRoomOverlap    = errors.New("room periods overlap")
	// ErrRoutinePeriodTaken: the period number is already used on that day.
	ErrRoutinePeriodTaken = errors.New("period number already used on that day")
	// ErrRoutineTeacherNotAssigned is raised by the entry trigger.
	ErrRoutineTeacherNotAssigned = errors.New("teacher not assigned to the subject in the section")
	// ErrRoutineNotWorkingDay: an entry falls on a day that isn't a working day.
	ErrRoutineNotWorkingDay = errors.New("entry is not on a working day")
	// ErrRoutineArchived: archived routines can't be changed or restored.
	ErrRoutineArchived = errors.New("routine is archived")
)

// RoutineFilter controls routine listings.
type RoutineFilter struct {
	AcademicYearID *uuid.UUID
	ClassID        *uuid.UUID
	SectionID      *uuid.UUID
	Status         *models.RoutineStatus
	Search         string
	Page, PageSize int
}

// RoutineFields are the editable fields of a routine.
type RoutineFields struct {
	Name        *string
	WorkingDays []int
}

// RoutineSubject is a subject the class takes that year, with the teacher
// actively assigned to it in the section (nil when nobody is).
type RoutineSubject struct {
	Subject      models.SubjectRef  `json:"subject"`
	IsCompulsory bool               `json:"is_compulsory"`
	Teacher      *models.TeacherRef `json:"teacher"`
}

// BusyEntry is a class period of another current routine of the same
// academic year, used to detect teacher and room clashes.
type BusyEntry struct {
	EntryID       uuid.UUID
	RoutineID     uuid.UUID
	RoutineStatus models.RoutineStatus
	ClassName     string
	SectionName   string
	Day           int
	Start, End    string // HH:MM
	SubjectName   string
	TeacherID     *uuid.UUID
	TeacherName   string
	Room          *string
}

// RoutineContext is a routine with what checks need, read under locks for writes.
type RoutineContext struct {
	Routine models.ClassRoutine
	Entries []models.RoutineEntry
	// Subjects the class takes in the routine's year, with assigned teachers.
	Subjects []RoutineSubject
	// Others: class periods of the year's other current routines.
	Others []BusyEntry
}

// RoutineTarget is a section a routine is created for or copied to.
type RoutineTarget struct {
	Found   bool
	Year    models.YearRef
	Class   models.ClassRef
	Section models.RoutineSectionRef
	// Current is the section's current routine, if any.
	Current *models.ClassRoutine
	// Subjects and Others as in RoutineContext, for the target's year.
	Subjects []RoutineSubject
	Others   []BusyEntry
}

// EntryFields are the fields of a routine entry.
type EntryFields struct {
	Day          int
	Start, End   string // HH:MM
	PeriodNumber *int
	Label        *string
	Type         models.EntryType
	SubjectID    *uuid.UUID
	TeacherID    *uuid.UUID
	Room         *string
}

// EntryUpdate changes an entry; Version is the version the caller read.
type EntryUpdate struct {
	ID      uuid.UUID
	Version int
	EntryFields
}

// EntryWrite is what a planner decided for a routine's entries.
type EntryWrite struct {
	Creates []EntryFields
	Updates []EntryUpdate
	Deletes []uuid.UUID
}

// RoutineStatusChange is a status transition decided by a planner.
type RoutineStatusChange struct {
	Status models.RoutineStatus
	Reason *string
}

// ScheduleFilter selects schedule items (teacher-wise and daily views).
type ScheduleFilter struct {
	AcademicYearID uuid.UUID
	TeacherID      *uuid.UUID
	Day            *int
	ClassID        *uuid.UUID
	SectionID      *uuid.UUID
	// Statuses limits the routines (empty: draft and published).
	Statuses []models.RoutineStatus
}

// RoutineRepository persists class routines and their entries.
type RoutineRepository interface {
	List(ctx context.Context, f RoutineFilter) ([]models.ClassRoutine, int, error)
	// Stats counts the year's routines; weekday picks "periods today".
	Stats(ctx context.Context, yearID uuid.UUID, weekday int) (*models.RoutineStats, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.ClassRoutine, error)
	// Context reads a routine with its entries, subjects and the year's other periods.
	Context(ctx context.Context, id uuid.UUID) (*RoutineContext, error)
	EntryByID(ctx context.Context, id uuid.UUID) (*models.RoutineEntry, error)
	// SectionRoutine returns the section's current routine (ErrNotFound when none).
	SectionRoutine(ctx context.Context, sectionID uuid.UUID) (*models.ClassRoutine, error)
	// Target reads a section as a routine target (Found false when missing).
	Target(ctx context.Context, sectionID uuid.UUID) (*RoutineTarget, error)

	// Create locks the year, reads the target and creates the routine if check allows.
	Create(ctx context.Context, sectionID uuid.UUID, f RoutineFields, actorID uuid.UUID, check func(t *RoutineTarget) error) (*models.ClassRoutine, error)
	// Update saves plan's fields.
	Update(ctx context.Context, id, actorID uuid.UUID, plan func(rc *RoutineContext) (*RoutineFields, error)) (*models.ClassRoutine, error)
	// Delete removes a routine and its entries if check allows.
	Delete(ctx context.Context, id uuid.UUID, check func(rc *RoutineContext) error) (*models.ClassRoutine, error)
	// SaveEntries saves plan's entry changes in one transaction and returns the new state.
	SaveEntries(ctx context.Context, id, actorID uuid.UUID, plan func(rc *RoutineContext) (*EntryWrite, error)) (*RoutineContext, error)
	// Copy creates a draft routine for the target section with plan's entries.
	Copy(ctx context.Context, sourceID, targetSectionID uuid.UUID, actorID uuid.UUID,
		plan func(src *RoutineContext, t *RoutineTarget) (*RoutineFields, []EntryFields, error)) (*models.ClassRoutine, error)
	// SetStatus saves plan's status transition.
	SetStatus(ctx context.Context, id, actorID uuid.UUID, plan func(rc *RoutineContext) (*RoutineStatusChange, error)) (*models.ClassRoutine, error)

	// Schedule lists class periods and breaks with where they are taught.
	Schedule(ctx context.Context, f ScheduleFilter) ([]models.ScheduleItem, error)
	// Year reads an academic year; Nil means the current one (nil when none).
	Year(ctx context.Context, id uuid.UUID) (*models.YearRef, error)
	// Teacher reads a teacher (ErrNotFound when missing).
	Teacher(ctx context.Context, id uuid.UUID) (*models.TeacherRef, error)
	// TeacherByUser returns the teacher linked to a login (nil when none).
	TeacherByUser(ctx context.Context, userID uuid.UUID) (*models.TeacherRef, error)
	// History lists the routine's audit trail, newest first.
	History(ctx context.Context, id uuid.UUID) ([]models.ActivityItem, error)
}
