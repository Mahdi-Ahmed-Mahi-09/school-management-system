package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// Feature 20 errors.
var (
	ErrSettingsConflict = errors.New("settings were changed by someone else")
	ErrProfileConflict  = errors.New("school profile was changed by someone else")
	ErrProfileMissing   = errors.New("school profile not saved yet")
)

// SettingWrite is one changed setting.
type SettingWrite struct {
	Key           string
	Value         any
	Previous      any // nil when the default was in effect
	ExpectVersion int // 0 when no row exists yet
}

// ProfileWrite holds validated school information.
type ProfileWrite struct {
	SchoolName                                                string
	SchoolCode, Address, Phone, Email, Website, PrincipalName *string
	EstablishedYear                                           *int
	Changed                                                   []string // field names, for the audit log
}

// AuditFilter filters the audit trail.
type AuditFilter struct {
	ActorID        *uuid.UUID
	Module, Action string
	From, To       *time.Time // dates in the school's time zone, inclusive
	Search         string
	Page, PageSize int
}

// AuditOptions lists the modules, actions and actors present in the log.
type AuditOptions struct {
	Modules []string            `json:"modules"`
	Actions []string            `json:"actions"`
	Actors  []models.AuditActor `json:"actors"`
}

// OverviewCounts are the system overview's database totals.
type OverviewCounts struct {
	Students, ActiveStudents, Teachers, ActiveTeachers, Guardians, ActiveGuardians int
	Classes, Sections, Subjects, Users, ActiveUsers                                int
	Enrolled, EnrollmentsThisYear                                                  int
	ExamsPublished, ExamsUpcoming, ExamsTotal                                      int
	ResultsPublished, ResultsProcessed, ResultsPassedPublished                     int
	AverageGPAPublished                                                            *models.Marks
	ActiveAssignments, PublishedRoutines, ActiveFeeStructures                      int
	PublishedNotices, ScheduledNotices, UnreadNotifications, Notifications         int
	LinkedStudents, LinkedGuardians                                                int
}

// SystemRepository stores settings and the school profile and reads the
// audit trail, overview totals and database health.
type SystemRepository interface {
	Settings(ctx context.Context) (map[string]models.StoredSetting, error)
	SaveSettings(ctx context.Context, writes []SettingWrite, actorID uuid.UUID, reason *string, summary string) error
	SettingChanges(ctx context.Context, key string, page, size int) ([]models.SettingChange, int, error)

	Profile(ctx context.Context) (*models.SchoolProfile, error)
	SaveProfile(ctx context.Context, w ProfileWrite, version int, actorID uuid.UUID) (*models.SchoolProfile, error)
	Logo(ctx context.Context) ([]byte, string, time.Time, error)
	SetLogo(ctx context.Context, data []byte, contentType string, actorID uuid.UUID) error

	AuditLogs(ctx context.Context, f AuditFilter) ([]models.AuditEntry, int, error)
	AuditLog(ctx context.Context, id int64) (*models.AuditEntry, error)
	AuditOptions(ctx context.Context) (*AuditOptions, error)

	CurrentYear(ctx context.Context) (*models.YearRef, error)
	Overview(ctx context.Context, yearID *uuid.UUID, today time.Time) (*OverviewCounts, error)
	Ping(ctx context.Context) error
	AppliedMigrations(ctx context.Context) ([]string, error)
}
