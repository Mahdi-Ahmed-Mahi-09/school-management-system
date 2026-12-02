package service

import (
	"context"
	"errors"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// Health states. A state is only reported for something actually checked.
const (
	HealthHealthy     = "HEALTHY"
	HealthDegraded    = "DEGRADED"
	HealthUnavailable = "UNAVAILABLE"
)

const slowDatabase = 500 * time.Millisecond

// SystemService builds the system overview, health checks and audit trail.
type SystemService struct {
	repo       repository.SystemRepository
	attendance *AttendanceService
	finance    *FinanceService
	migrations func() ([]string, error) // migration versions shipped with this build
	now        func() time.Time

	mu       sync.Mutex
	lastDBOK *time.Time
}

// NewSystemService creates the system service.
func NewSystemService(repo repository.SystemRepository, attendance *AttendanceService, finance *FinanceService, migrations func() ([]string, error)) *SystemService {
	return &SystemService{repo: repo, attendance: attendance, finance: finance, migrations: migrations, now: time.Now}
}

// HealthCheck is one checked component.
type HealthCheck struct {
	Key       string    `json:"key"`
	Label     string    `json:"label"`
	Status    string    `json:"status"`
	Detail    string    `json:"detail"`
	CheckedAt time.Time `json:"checked_at"`
}

// SystemHealth is the result of the health checks. No credentials, hosts,
// paths or environment values are ever included.
type SystemHealth struct {
	Status           string        `json:"status"`
	Checks           []HealthCheck `json:"checks"`
	DatabaseLatency  *int64        `json:"database_latency_ms"`
	MigrationVersion string        `json:"migration_version"`
	PendingMigration int           `json:"pending_migrations"`
	AppVersion       string        `json:"app_version"`
	LastDatabaseOK   *time.Time    `json:"last_successful_database_check"`
	CheckedAt        time.Time     `json:"checked_at"`
}

func appVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	rev, modified := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if rev != "" && modified {
		rev += " (modified)"
	}
	return rev
}

// Health checks the API, the database and the schema version.
func (s *SystemService) Health(ctx context.Context) *SystemHealth {
	now := s.now()
	h := &SystemHealth{CheckedAt: now, AppVersion: appVersion()}
	h.Checks = append(h.Checks, HealthCheck{Key: "api", Label: "Backend API", Status: HealthHealthy, Detail: "Responding to requests.", CheckedAt: now})

	dbCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	start := time.Now()
	err := s.repo.Ping(dbCtx)
	latency := time.Since(start)
	db := HealthCheck{Key: "database", Label: "PostgreSQL database", CheckedAt: now}
	switch {
	case err != nil:
		db.Status, db.Detail = HealthUnavailable, "The database didn't answer."
	case latency > slowDatabase:
		db.Status, db.Detail = HealthDegraded, "The database answered slowly."
	default:
		db.Status, db.Detail = HealthHealthy, "Connected."
	}
	if err == nil {
		ms := latency.Milliseconds()
		h.DatabaseLatency = &ms
		s.mu.Lock()
		t := now
		s.lastDBOK = &t
		s.mu.Unlock()
	}
	s.mu.Lock()
	h.LastDatabaseOK = s.lastDBOK
	s.mu.Unlock()
	h.Checks = append(h.Checks, db)

	mig := HealthCheck{Key: "migrations", Label: "Database schema", CheckedAt: now}
	if err != nil {
		mig.Status, mig.Detail = HealthUnavailable, "Can't be checked while the database is unavailable."
	} else if applied, aerr := s.repo.AppliedMigrations(dbCtx); aerr != nil {
		mig.Status, mig.Detail = HealthUnavailable, "The migration history couldn't be read."
	} else {
		if len(applied) > 0 {
			h.MigrationVersion = applied[len(applied)-1]
		}
		known, kerr := s.migrations()
		if kerr != nil {
			mig.Status, mig.Detail = HealthDegraded, "The bundled migrations couldn't be read."
		} else {
			done := map[string]bool{}
			for _, v := range applied {
				done[v] = true
			}
			for _, v := range known {
				if !done[v] {
					h.PendingMigration++
				}
			}
			if h.PendingMigration > 0 {
				mig.Status, mig.Detail = HealthDegraded, strconv.Itoa(h.PendingMigration)+" migration(s) not applied."
			} else {
				mig.Status, mig.Detail = HealthHealthy, "Up to date ("+h.MigrationVersion+")."
			}
		}
	}
	h.Checks = append(h.Checks, mig)

	h.Status = HealthHealthy
	for _, c := range h.Checks {
		if c.Status == HealthUnavailable {
			h.Status = HealthUnavailable
			break
		}
		if c.Status == HealthDegraded {
			h.Status = HealthDegraded
		}
	}
	return h
}

// SystemOverview is the administrative overview.
type SystemOverview struct {
	AcademicYear *models.YearRef     `json:"academic_year"`
	Statistics   map[string]any      `json:"statistics"`
	Academic     map[string]any      `json:"academic"`
	Attendance   map[string]any      `json:"attendance"`
	Finance      map[string]any      `json:"finance"`
	Operations   map[string]any      `json:"operations"`
	Recent       []models.AuditEntry `json:"recent_activity"`
	Health       *SystemHealth       `json:"health"`
}

// Overview gathers the school-wide figures from the existing modules.
func (s *SystemService) Overview(ctx context.Context, actor *models.User) (*SystemOverview, error) {
	y, err := s.repo.CurrentYear(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	var yearID *uuid.UUID
	if y != nil {
		yearID = &y.ID
	}
	today := s.now().In(dhaka())
	c, err := s.repo.Overview(ctx, yearID, today)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	o := &SystemOverview{AcademicYear: y}
	o.Statistics = map[string]any{"total_students": c.Students, "active_students": c.ActiveStudents, "total_teachers": c.Teachers, "active_teachers": c.ActiveTeachers,
		"total_guardians": c.Guardians, "active_guardians": c.ActiveGuardians, "total_classes": c.Classes, "total_sections": c.Sections, "total_subjects": c.Subjects,
		"total_users": c.Users, "active_users": c.ActiveUsers, "linked_student_accounts": c.LinkedStudents, "guardians_with_children": c.LinkedGuardians}
	o.Academic = map[string]any{"enrolled_students": c.Enrolled, "enrollments": c.EnrollmentsThisYear, "examinations": c.ExamsTotal,
		"published_examinations": c.ExamsPublished, "upcoming_examinations": c.ExamsUpcoming, "processed_results": c.ResultsProcessed,
		"published_results": c.ResultsPublished, "average_gpa": nil, "pass_percentage": nil}
	if c.AverageGPAPublished != nil {
		o.Academic["average_gpa"] = c.AverageGPAPublished.String()
	}
	if c.ResultsPublished > 0 {
		o.Academic["pass_percentage"] = float64(c.ResultsPassedPublished*10000/c.ResultsPublished) / 100
	}
	if y != nil {
		if d, err := s.attendance.Day(ctx, actor, ReportQuery{AcademicYearID: y.ID.String()}); err == nil {
			o.Attendance = map[string]any{"status": "available", "date": d.Date, "enrolled": d.Totals.Enrolled, "present": d.Totals.Present, "absent": d.Totals.Absent,
				"late": d.Totals.Late, "leave": d.Totals.Leave, "unmarked": d.Totals.Unmarked, "percentage": d.Totals.Percentage,
				"sections": d.Totals.Sections, "sections_completed": d.Totals.Completed}
		}
	}
	if o.Attendance == nil {
		o.Attendance = map[string]any{"status": "unavailable"}
	}
	if d, err := s.finance.Dashboard(ctx); err == nil {
		o.Finance = map[string]any{"status": "available", "total_invoiced": d.Invoiced, "collected_this_month": d.CollectedThisMonth, "collected_today": d.CollectedToday,
			"refunds_this_month": d.RefundsThisMonth, "outstanding": d.Outstanding, "overdue": d.Overdue, "expenses_this_month": d.ExpensesThisMonth,
			"net_cash_flow_this_month": d.NetCashFlowMonth, "pending_cheques": d.PendingCheques}
	} else {
		o.Finance = map[string]any{"status": "unavailable"}
	}
	o.Operations = map[string]any{"active_teacher_assignments": c.ActiveAssignments, "published_routines": c.PublishedRoutines, "active_fee_structures": c.ActiveFeeStructures,
		"published_notices": c.PublishedNotices, "scheduled_notices": c.ScheduledNotices, "unread_notifications": c.UnreadNotifications, "notifications": c.Notifications}
	recent, _, err := s.repo.AuditLogs(ctx, repository.AuditFilter{Page: 1, PageSize: 12})
	if err != nil {
		return nil, apperror.Internal(err)
	}
	for i := range recent {
		recent[i].Metadata = nil
	}
	o.Recent = recent
	o.Health = s.Health(ctx)
	return o, nil
}

// ---- audit trail ----

// AuditInput holds the raw audit log filters.
type AuditInput struct {
	ActorID, Module, Action, From, To, Search string
	Page, PageSize                            int
}

// AuditList is a page of audit entries.
type AuditList struct {
	Entries        []models.AuditEntry
	Total          int
	Page, PageSize int
}

var sensitiveKey = []string{"password", "token", "secret", "hash", "credential", "cookie", "session"}

// redact removes sensitive-looking keys from metadata (defence in depth:
// modules don't log such values).
func redact(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		lk := strings.ToLower(k)
		skip := false
		for _, s := range sensitiveKey {
			if strings.Contains(lk, s) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		if nested, ok := v.(map[string]any); ok {
			v = redact(nested)
		}
		out[k] = v
	}
	return out
}

var auditTokenPattern = func(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r == '_' || r == '.') {
			return false
		}
	}
	return len(s) <= 64
}

// AuditLogs lists the audit trail.
func (s *SystemService) AuditLogs(ctx context.Context, in AuditInput) (*AuditList, error) {
	errs := validation.Errors{}
	f := repository.AuditFilter{ActorID: optionalID(errs, "actor_id", in.ActorID), Module: strings.TrimSpace(in.Module), Action: strings.TrimSpace(in.Action),
		Search: strings.TrimSpace(in.Search)}
	if !auditTokenPattern(f.Module) {
		errs.Add("module", "Choose a module from the list.")
	}
	if !auditTokenPattern(f.Action) {
		errs.Add("action", "Choose an action from the list.")
	}
	if len([]rune(f.Search)) > maxSearchLength {
		errs.Add("search", "Search must be at most 100 characters.")
	}
	loc := dhaka()
	parse := func(field, raw string) *time.Time {
		d := parseOptionalDate(errs, field, raw)
		if d == nil {
			return nil
		}
		t := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
		return &t
	}
	f.From, f.To = parse("from", in.From), parse("to", in.To)
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		errs.Add("to", "The end date must be on or after the start date.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, err := s.repo.AuditLogs(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	for i := range list {
		list[i].Metadata = redact(list[i].Metadata)
	}
	return &AuditList{Entries: list, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// AuditLog returns one entry with its (redacted) details.
func (s *SystemService) AuditLog(ctx context.Context, id int64) (*models.AuditEntry, error) {
	e, err := s.repo.AuditLog(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperror.NotFound("That activity record doesn't exist.")
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	e.Metadata = redact(e.Metadata)
	return e, nil
}

// AuditOptions lists the modules, actions and people in the audit trail.
func (s *SystemService) AuditOptions(ctx context.Context) (*repository.AuditOptions, error) {
	o, err := s.repo.AuditOptions(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return o, nil
}
