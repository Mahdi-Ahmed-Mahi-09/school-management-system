package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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

const (
	routineNameMax    = 120
	routineLabelMax   = 60
	routineRoomMax    = 40
	routineReasonMax  = 500
	maxRoutineEntries = 150 // per routine
	maxBulkEntries    = 80
)

var (
	errRoutineNotFound = apperror.NotFound("Class routine not found.")
	errEntryNotFound   = apperror.NotFound("Routine period not found.")
)

// RoutineInput is the body of POST /routines and PUT /routines/:id.
type RoutineInput struct {
	// Create only: the section, and optionally its class and year to confirm.
	AcademicYearID string `json:"academic_year_id"`
	ClassID        string `json:"class_id"`
	SectionID      string `json:"section_id"`
	Name           string `json:"name"`
	WorkingDays    []int  `json:"working_days"`
	// Update only: the version read, and a reason for published routines.
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}

// EntryInput is one period: the body of the single-entry endpoints and an item of bulk requests.
type EntryInput struct {
	DayOfWeek    *int   `json:"day_of_week"`
	StartTime    string `json:"start_time"` // HH:MM (24-hour)
	EndTime      string `json:"end_time"`
	PeriodNumber *int   `json:"period_number"`
	Label        string `json:"label"`
	EntryType    string `json:"entry_type"` // class (default) or break
	SubjectID    string `json:"subject_id"`
	TeacherID    string `json:"teacher_id"`
	RoomNumber   string `json:"room_number"`
	Version      int    `json:"version"` // update only
	Reason       string `json:"reason"`  // required for published routines
}

// BulkEntriesInput is the body of POST /routines/:id/entries/bulk.
type BulkEntriesInput struct {
	Entries []EntryInput `json:"entries"`
	Reason  string       `json:"reason"`
}

// CopyRoutineInput is the body of POST /routines/:id/copy.
type CopyRoutineInput struct {
	TargetSectionID string `json:"target_section_id"`
	Name            string `json:"name"`
	// Teachers picks the teacher for source entries (entry id → teacher id).
	Teachers map[string]string `json:"teachers"`
	// ExcludeEntryIDs leaves source entries out of the copy.
	ExcludeEntryIDs []string `json:"exclude_entry_ids"`
	// Rooms: "clear" (default), "keep" the source rooms, or use the target "section"'s room.
	Rooms  string `json:"rooms"`
	DryRun bool   `json:"dry_run"`
}

// RoutineStatusInput is the body of the archive endpoint.
type RoutineStatusInput struct {
	Reason string `json:"reason"`
}

// ListRoutinesInput holds raw listing parameters.
type ListRoutinesInput struct {
	AcademicYearID, ClassID, SectionID, Status, Search string
	Page, PageSize                                     int
}

// ListRoutinesResult is a page of routines.
type ListRoutinesResult struct {
	Routines []models.ClassRoutine
	Total    int
	Page     int
	PageSize int
}

// RoutineScheduleInput holds raw schedule-view parameters.
type RoutineScheduleInput struct {
	AcademicYearID, Day, ClassID, SectionID, Status string
}

// RoutineIssue is one finding of a routine check.
type RoutineIssue struct {
	Code    string     `json:"code"`
	Message string     `json:"message"`
	EntryID *uuid.UUID `json:"entry_id,omitempty"`
	Day     *int       `json:"day_of_week,omitempty"`
}

// RoutineCheck says whether a routine can be published and what to look at.
type RoutineCheck struct {
	Ready    bool           `json:"ready"`
	Issues   []RoutineIssue `json:"issues"`   // block publishing
	Warnings []RoutineIssue `json:"warnings"` // shown, don't block
	Periods  int            `json:"periods"`
	Breaks   int            `json:"breaks"`
	Days     int            `json:"working_days"`
}

// RoutineDetail is a routine with its entries, subjects and current check.
type RoutineDetail struct {
	*models.ClassRoutine
	Entries  []models.RoutineEntry       `json:"entries"`
	Subjects []repository.RoutineSubject `json:"subjects"`
	Check    *RoutineCheck               `json:"check"`
}

// BulkEntriesResult reports a bulk save.
type BulkEntriesResult struct {
	Created int            `json:"created"`
	Routine *RoutineDetail `json:"routine"`
}

// CopyItem is one source entry in a copy preview.
type CopyItem struct {
	Entry models.RoutineEntry `json:"entry"`
	// Status: ready, excluded, needs_teacher, no_teacher, subject_unavailable or conflict.
	Status  string             `json:"status"`
	Message string             `json:"message,omitempty"`
	Teacher *models.TeacherRef `json:"teacher"` // the teacher the copy will use
	// Suggested is the eligible teacher for needs_teacher items.
	Suggested *models.TeacherRef `json:"suggested_teacher,omitempty"`
	Room      *string            `json:"room_number"`
}

// CopyTargetView describes the copy destination.
type CopyTargetView struct {
	AcademicYear models.YearRef           `json:"academic_year"`
	Class        models.ClassRef          `json:"class"`
	Section      models.RoutineSectionRef `json:"section"`
}

// CopyResult is a copy preview, and the new routine once created.
type CopyResult struct {
	Source  *models.ClassRoutine `json:"source"`
	Target  *CopyTargetView      `json:"target"`
	Items   []CopyItem           `json:"items"`
	Ready   bool                 `json:"ready"`
	Issues  []RoutineIssue       `json:"issues"`
	Copied  int                  `json:"copied"`
	Routine *models.ClassRoutine `json:"routine"`
}

// TeacherSchedule is one teacher's periods in an academic year.
type TeacherSchedule struct {
	Teacher      *models.TeacherRef    `json:"teacher"`
	AcademicYear *models.YearRef       `json:"academic_year"`
	Items        []models.ScheduleItem `json:"items"`
	Periods      int                   `json:"periods"`
	Note         string                `json:"note,omitempty"`
}

// DailySchedule is every period of one weekday.
type DailySchedule struct {
	AcademicYear *models.YearRef       `json:"academic_year"`
	Day          int                   `json:"day_of_week"`
	Items        []models.ScheduleItem `json:"items"`
}

// RoutineService manages class routines (Feature 13).
type RoutineService struct {
	repo     repository.RoutineRepository
	activity repository.ActivityRepository
	loc      *time.Location
	now      func() time.Time
	notifierHolder
}

// NewRoutineService creates a RoutineService; activity may be nil.
func NewRoutineService(repo repository.RoutineRepository, activity repository.ActivityRepository, loc *time.Location) *RoutineService {
	if loc == nil {
		loc = time.UTC
	}
	return &RoutineService{repo: repo, activity: activity, loc: loc, now: time.Now}
}

func (s *RoutineService) weekday() int { return int(s.now().In(s.loc).Weekday()) }

func mapRoutineRepoError(err error) error {
	var appErr *apperror.Error
	switch {
	case errors.As(err, &appErr):
		return appErr
	case errors.Is(err, repository.ErrNotFound):
		return errRoutineNotFound
	case errors.Is(err, repository.ErrYearNotFound):
		return apperror.Validation(map[string]string{"academic_year_id": "That academic year doesn't exist."})
	case errors.Is(err, repository.ErrRoutineExists):
		return apperror.Conflict("ROUTINE_EXISTS", "This section already has a routine. Open it, or archive it before creating another.", nil)
	case errors.Is(err, repository.ErrRoutineSectionOverlap):
		return apperror.Conflict("SECTION_CONFLICT", "This section already has a scheduled period during this time. Nothing was saved.", nil)
	case errors.Is(err, repository.ErrRoutineTeacherOverlap):
		return apperror.Conflict("TEACHER_CONFLICT", "The teacher is already assigned to another class at this time. Nothing was saved.", nil)
	case errors.Is(err, repository.ErrRoutineRoomOverlap):
		return apperror.Conflict("ROOM_CONFLICT", "The selected room is already occupied at this time. Nothing was saved.", nil)
	case errors.Is(err, repository.ErrRoutinePeriodTaken):
		msg := "That period number is already used on this day."
		return apperror.Conflict("PERIOD_TAKEN", msg, map[string]string{"period_number": msg})
	case errors.Is(err, repository.ErrRoutineTeacherNotAssigned):
		msg := "The selected teacher is not assigned to this subject or section."
		return apperror.Conflict("TEACHER_NOT_ASSIGNED", msg, map[string]string{"teacher_id": msg})
	case errors.Is(err, repository.ErrRoutineNotWorkingDay):
		msg := "Periods can only be scheduled on the routine's working days."
		return apperror.Validation(map[string]string{"day_of_week": msg, "working_days": msg})
	case errors.Is(err, repository.ErrRoutineArchived):
		return apperror.Conflict("ROUTINE_ARCHIVED", "This routine is archived and kept as history, so it can't be changed.", nil)
	case errors.Is(err, repository.ErrRoutineConflict):
		return apperror.Conflict("ROUTINE_CHANGED",
			"This routine was changed by someone else at the same time. Nothing was saved; reload and try again.", nil)
	default:
		return apperror.Internal(err)
	}
}

func (s *RoutineService) record(ctx context.Context, actor *models.User, action string, id uuid.UUID, summary string, meta map[string]any) {
	if s.activity == nil {
		return
	}
	if len(summary) > 255 {
		summary = summary[:252] + "..."
	}
	if err := s.activity.Record(ctx, models.ActivityEntry{
		ActorID: &actor.ID, Action: action, EntityType: "class_routine", EntityID: &id, Summary: summary, Metadata: meta,
	}); err != nil {
		slog.Warn("could not record activity", "action", action, "error", err)
	}
}

func routineLabel(r *models.ClassRoutine) string {
	return fmt.Sprintf("%s – Section %s (%s)", r.Class.Name, r.Section.Name, r.AcademicYear.Name)
}

// ---- shared rules ----

func routineError(status int, code, msg string, details map[string]string) error {
	return &apperror.Error{Status: status, Code: code, Message: msg, Details: details}
}

func yearClosed(y models.YearRef) error {
	if y.Status == models.YearCompleted {
		return routineError(http.StatusConflict, "ACADEMIC_YEAR_COMPLETED",
			fmt.Sprintf("The %s academic year is completed, so its routines can't be changed.", y.Name), nil)
	}
	return nil
}

// editable checks a change to a routine or its entries: drafts are free,
// published routines need a reason, archived routines and completed years are locked.
func editable(r *models.ClassRoutine, reason *string) error {
	if r.Status == models.RoutineArchived {
		return routineError(http.StatusConflict, "ROUTINE_ARCHIVED", "This routine is archived and kept as history, so it can't be changed.", nil)
	}
	if err := yearClosed(r.AcademicYear); err != nil {
		return err
	}
	if r.Status == models.RoutinePublished && reason == nil {
		msg := "This routine is published. Give a reason for the change; it is kept in the routine's history."
		return routineError(http.StatusUnprocessableEntity, "REASON_REQUIRED", msg, map[string]string{"reason": msg})
	}
	return nil
}

func parseRoutineReason(errs validation.Errors, raw string) *string {
	r := optional(validation.NormalizeText(raw))
	if r != nil {
		validation.Text(errs, "reason", "Reason", *r, routineReasonMax, false, true)
	}
	return r
}

// parseWorkingDays validates and sorts working days (0 = Sunday … 6 = Saturday).
func parseWorkingDays(errs validation.Errors, days []int) []int {
	if len(days) == 0 {
		errs.Add("working_days", "Choose at least one working day.")
		return nil
	}
	seen := map[int]bool{}
	out := []int{}
	for _, d := range days {
		if d < 0 || d > 6 {
			errs.Add("working_days", "Working days must be days of the week (0 = Sunday … 6 = Saturday).")
			return nil
		}
		if seen[d] {
			errs.Add("working_days", "Each working day can only be chosen once.")
			return nil
		}
		seen[d] = true
		out = append(out, d)
	}
	sort.Ints(out)
	return out
}

func parseRoutineName(errs validation.Errors, raw string) *string {
	n := optional(validation.NormalizeName(raw))
	if n != nil {
		validation.Text(errs, "name", "Routine name", *n, routineNameMax, false, false)
	}
	return n
}

func dayList(days []int) string {
	names := make([]string, len(days))
	for i, d := range days {
		names[i] = models.DayName(d)
	}
	return strings.Join(names, ", ")
}

// ---- reads ----

// List returns a filtered page of routines.
func (s *RoutineService) List(ctx context.Context, in ListRoutinesInput) (*ListRoutinesResult, error) {
	errs := validation.Errors{}
	f := repository.RoutineFilter{
		AcademicYearID: optionalID(errs, "academic_year_id", in.AcademicYearID),
		ClassID:        optionalID(errs, "class_id", in.ClassID),
		SectionID:      optionalID(errs, "section_id", in.SectionID),
		Search:         strings.TrimSpace(in.Search),
	}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st, ok := models.ParseRoutineStatus(raw)
		if !ok {
			errs.Add("status", "Choose draft, published or archived.")
		}
		f.Status = &st
	}
	if len(f.Search) > 100 {
		errs.Add("search", "Search is too long.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	items, total, err := s.repo.List(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &ListRoutinesResult{Routines: items, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// Stats counts an academic year's routines (the current year by default).
func (s *RoutineService) Stats(ctx context.Context, rawYear string) (*models.RoutineStats, error) {
	errs := validation.Errors{}
	id := optionalID(errs, "academic_year_id", rawYear)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	yearID := uuid.Nil
	if id != nil {
		yearID = *id
	}
	st, err := s.repo.Stats(ctx, yearID, s.weekday())
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	return st, nil
}

func (s *RoutineService) detail(rc *repository.RoutineContext) *RoutineDetail {
	r := rc.Routine
	return &RoutineDetail{ClassRoutine: &r, Entries: rc.Entries, Subjects: rc.Subjects, Check: routineCheck(rc)}
}

// Get returns a routine with its entries, subjects and check.
func (s *RoutineService) Get(ctx context.Context, id uuid.UUID) (*RoutineDetail, error) {
	rc, err := s.repo.Context(ctx, id)
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	return s.detail(rc), nil
}

// Entries lists a routine's entries.
func (s *RoutineService) Entries(ctx context.Context, id uuid.UUID) ([]models.RoutineEntry, error) {
	d, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return d.Entries, nil
}

// PublishCheck reports whether a routine can be published.
func (s *RoutineService) PublishCheck(ctx context.Context, id uuid.UUID) (*RoutineCheck, error) {
	d, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return d.Check, nil
}

// SectionRoutine returns a section's current routine.
func (s *RoutineService) SectionRoutine(ctx context.Context, sectionID uuid.UUID) (*RoutineDetail, error) {
	r, err := s.repo.SectionRoutine(ctx, sectionID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, &apperror.Error{Status: http.StatusNotFound, Code: "NO_ROUTINE", Message: "This section has no current routine."}
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return s.Get(ctx, r.ID)
}

// History lists a routine's audit trail.
func (s *RoutineService) History(ctx context.Context, id uuid.UUID) ([]models.ActivityItem, error) {
	if _, err := s.repo.GetByID(ctx, id); err != nil {
		return nil, mapRoutineRepoError(err)
	}
	items, err := s.repo.History(ctx, id)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return items, nil
}

// ---- routines ----

// Create creates a draft routine for a section.
func (s *RoutineService) Create(ctx context.Context, actor *models.User, in RoutineInput) (*RoutineDetail, error) {
	errs := validation.Errors{}
	sectionID := parseRequiredID(errs, "section_id", in.SectionID, "Choose a section.")
	yearID := optionalID(errs, "academic_year_id", in.AcademicYearID)
	classID := optionalID(errs, "class_id", in.ClassID)
	f := repository.RoutineFields{Name: parseRoutineName(errs, in.Name), WorkingDays: parseWorkingDays(errs, in.WorkingDays)}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	created, err := s.repo.Create(ctx, sectionID, f, actor.ID, func(t *repository.RoutineTarget) error {
		switch {
		case !t.Found:
			return apperror.Validation(map[string]string{"section_id": "That section doesn't exist."})
		case yearID != nil && *yearID != t.Year.ID:
			return apperror.Validation(map[string]string{"section_id": "That section doesn't belong to the selected academic year."})
		case classID != nil && *classID != t.Class.ID:
			return apperror.Validation(map[string]string{"section_id": "That section doesn't belong to the selected class."})
		case t.Year.Status == models.YearCompleted:
			return apperror.Validation(map[string]string{"academic_year_id": fmt.Sprintf("The %s academic year is completed; routines can only be planned for active or upcoming years.", t.Year.Name)})
		case t.Section.Status != models.StatusActive:
			return apperror.Validation(map[string]string{"section_id": "That section is inactive."})
		case t.Class.Status != models.StatusActive:
			return apperror.Validation(map[string]string{"class_id": "That class is inactive."})
		case t.Current != nil:
			return apperror.Conflict("ROUTINE_EXISTS",
				fmt.Sprintf("%s – Section %s already has a %s routine. Open it, or archive it before creating another.", t.Class.Name, t.Section.Name, t.Current.Status),
				map[string]string{"routine_id": t.Current.ID.String()})
		}
		return nil
	})
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	s.record(ctx, actor, models.ActivityRoutineCreated, created.ID, "Created the routine for "+routineLabel(created),
		map[string]any{"working_days": created.WorkingDays, "name": created.Name})
	return s.Get(ctx, created.ID)
}

// Update changes a routine's name and working days.
func (s *RoutineService) Update(ctx context.Context, actor *models.User, id uuid.UUID, in RoutineInput) (*RoutineDetail, error) {
	errs := validation.Errors{}
	f := repository.RoutineFields{Name: parseRoutineName(errs, in.Name), WorkingDays: parseWorkingDays(errs, in.WorkingDays)}
	reason := parseRoutineReason(errs, in.Reason)
	if in.Version < 1 {
		errs.Add("version", "Reload the routine and try again.")
	}
	if strings.TrimSpace(in.SectionID) != "" || strings.TrimSpace(in.ClassID) != "" || strings.TrimSpace(in.AcademicYearID) != "" {
		errs.Add("section_id", "A routine can't be moved to another section. Copy it instead.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var before models.ClassRoutine
	updated, err := s.repo.Update(ctx, id, actor.ID, func(rc *repository.RoutineContext) (*repository.RoutineFields, error) {
		before = rc.Routine
		if err := editable(&rc.Routine, reason); err != nil {
			return nil, err
		}
		if rc.Routine.Version != in.Version {
			return nil, repository.ErrRoutineConflict
		}
		keep := map[int]bool{}
		for _, d := range f.WorkingDays {
			keep[d] = true
		}
		dropped := map[int]int{}
		for _, e := range rc.Entries {
			if !keep[e.Day] {
				dropped[e.Day]++
			}
		}
		if len(dropped) > 0 {
			days := []int{}
			for d := range dropped {
				days = append(days, d)
			}
			sort.Ints(days)
			return nil, apperror.Validation(map[string]string{"working_days": fmt.Sprintf("%s still has periods. Move or remove them before removing the day.", dayList(days))})
		}
		return &f, nil
	})
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	meta := map[string]any{"before": map[string]any{"name": before.Name, "working_days": before.WorkingDays},
		"after": map[string]any{"name": updated.Name, "working_days": updated.WorkingDays}}
	if reason != nil {
		meta["reason"] = *reason
	}
	s.record(ctx, actor, models.ActivityRoutineUpdated, id, "Updated the routine of "+routineLabel(updated), meta)
	return s.Get(ctx, id)
}

// Delete removes a draft routine and its periods.
func (s *RoutineService) Delete(ctx context.Context, actor *models.User, id uuid.UUID) (*models.ClassRoutine, error) {
	deleted, err := s.repo.Delete(ctx, id, func(rc *repository.RoutineContext) error {
		switch rc.Routine.Status {
		case models.RoutinePublished:
			return routineError(http.StatusConflict, "ROUTINE_PUBLISHED", "Published routines can't be deleted. Archive it instead to keep it as history.", nil)
		case models.RoutineArchived:
			return routineError(http.StatusConflict, "ROUTINE_ARCHIVED", "Archived routines are kept as history and can't be deleted.", nil)
		}
		return yearClosed(rc.Routine.AcademicYear)
	})
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	s.record(ctx, actor, models.ActivityRoutineDeleted, id, "Deleted the draft routine of "+routineLabel(deleted),
		map[string]any{"periods": deleted.Periods, "breaks": deleted.Breaks})
	return deleted, nil
}

// ---- entries ----

// parseEntry validates one entry's fields; prefix keys the errors ("" or "entries[i].").
func parseEntry(errs validation.Errors, prefix string, in EntryInput) repository.EntryFields {
	var f repository.EntryFields
	if in.DayOfWeek == nil || *in.DayOfWeek < 0 || *in.DayOfWeek > 6 {
		errs.Add(prefix+"day_of_week", "Choose a day of the week.")
	} else {
		f.Day = *in.DayOfWeek
	}
	start, okS := parseClock(errs, prefix+"start_time", in.StartTime)
	end, okE := parseClock(errs, prefix+"end_time", in.EndTime)
	if okS && okE && start >= end {
		errs.Add(prefix+"end_time", "The end time must be after the start time.")
	}
	f.Start, f.End = start, end
	if in.PeriodNumber != nil {
		if *in.PeriodNumber < 1 || *in.PeriodNumber > 30 {
			errs.Add(prefix+"period_number", "The period number must be between 1 and 30.")
		} else {
			n := *in.PeriodNumber
			f.PeriodNumber = &n
		}
	}
	f.Label = optional(validation.NormalizeName(in.Label))
	if f.Label != nil {
		validation.Text(errs, prefix+"label", "Label", *f.Label, routineLabelMax, false, false)
	}
	typ := models.EntryClass
	if raw := strings.TrimSpace(in.EntryType); raw != "" {
		t, ok := models.ParseEntryType(raw)
		if !ok {
			errs.Add(prefix+"entry_type", "Choose a class period or a break.")
		}
		typ = t
	}
	f.Type = typ
	room := optional(validation.NormalizeName(in.RoomNumber))
	switch typ {
	case models.EntryClass:
		sid := parseRequiredID(errs, prefix+"subject_id", in.SubjectID, "Choose a subject.")
		tid := parseRequiredID(errs, prefix+"teacher_id", in.TeacherID, "Choose a teacher.")
		f.SubjectID, f.TeacherID = &sid, &tid
		if room != nil {
			validation.Text(errs, prefix+"room_number", "Room", *room, routineRoomMax, false, false)
		}
		f.Room = room
	case models.EntryBreak:
		if strings.TrimSpace(in.SubjectID) != "" {
			errs.Add(prefix+"subject_id", "A break has no subject.")
		}
		if strings.TrimSpace(in.TeacherID) != "" {
			errs.Add(prefix+"teacher_id", "A break has no teacher.")
		}
		if room != nil {
			errs.Add(prefix+"room_number", "A break has no room.")
		}
	}
	return f
}

// slot is an entry in the routine's final state, for clash checks.
type slot struct {
	key     string     // detail key prefix ("" or "entries[i].")
	id      *uuid.UUID // existing entry
	changed bool       // created or changed by this request
	f       repository.EntryFields
	subject string // subject name ("" for breaks)
	teacher string
}

func (sl slot) describe() string {
	what := "a break"
	switch {
	case sl.f.Type == models.EntryClass && sl.subject != "":
		what = sl.subject
	case sl.f.Label != nil:
		what = *sl.f.Label
	}
	return fmt.Sprintf("%s (%s–%s)", what, sl.f.Start, sl.f.End)
}

func slotFromEntry(e models.RoutineEntry) slot {
	sl := slot{id: &e.ID, f: repository.EntryFields{Day: e.Day, Start: e.StartTime, End: e.EndTime, PeriodNumber: e.PeriodNumber,
		Label: e.Label, Type: e.Type, Room: e.RoomNumber}}
	if e.Subject != nil {
		id := e.Subject.ID
		sl.f.SubjectID, sl.subject = &id, e.Subject.Name
	}
	if e.Teacher != nil {
		id := e.Teacher.ID
		sl.f.TeacherID, sl.teacher = &id, e.Teacher.FullName
	}
	return sl
}

func subjectIndex(subjects []repository.RoutineSubject) map[uuid.UUID]repository.RoutineSubject {
	out := map[uuid.UUID]repository.RoutineSubject{}
	for _, s := range subjects {
		out[s.Subject.ID] = s
	}
	return out
}

// checkEligible checks a class slot's subject and teacher against the
// section's subjects and teacher assignments (Feature 07, Feature 09).
func checkEligible(details map[string]string, sl *slot, subjects map[uuid.UUID]repository.RoutineSubject) {
	if sl.f.Type != models.EntryClass {
		return
	}
	sub, ok := subjects[*sl.f.SubjectID]
	if !ok {
		details[sl.key+"subject_id"] = "This subject isn't taught to this class in the routine's academic year."
		return
	}
	sl.subject = sub.Subject.Name
	if sub.Subject.Status != models.StatusActive {
		details[sl.key+"subject_id"] = sub.Subject.Name + " is inactive."
		return
	}
	switch {
	case sub.Teacher == nil:
		details[sl.key+"teacher_id"] = fmt.Sprintf("No teacher is assigned to teach %s in this section. Assign one in Teacher Assignment first.", sub.Subject.Name)
	case sub.Teacher.ID != *sl.f.TeacherID:
		details[sl.key+"teacher_id"] = fmt.Sprintf("The selected teacher is not assigned to this subject or section. %s teaches %s here.", sub.Teacher.FullName, sub.Subject.Name)
	case sub.Teacher.Status != models.StatusActive:
		details[sl.key+"teacher_id"] = sub.Teacher.FullName + " is inactive."
	default:
		sl.teacher = sub.Teacher.FullName
	}
}

// routineClashes reports changed slots that overlap another period of the section,
// reuse a period number, or need a teacher or room that another current
// routine of the year uses at the same time. Adjacent periods don't clash.
func routineClashes(final []slot, others []repository.BusyEntry) map[string]string {
	out := map[string]string{}
	add := func(key, msg string) {
		if _, ok := out[key]; !ok {
			out[key] = msg
		}
	}
	for i, a := range final {
		if !a.changed {
			continue
		}
		day := models.DayName(a.f.Day)
		for j, b := range final {
			if i == j || a.f.Day != b.f.Day {
				continue
			}
			if models.TimesOverlap(a.f.Start, a.f.End, b.f.Start, b.f.End) {
				add(a.key+"start_time", fmt.Sprintf("This section already has a scheduled period during this time: %s on %s.", b.describe(), day))
			}
			if a.f.PeriodNumber != nil && b.f.PeriodNumber != nil && *a.f.PeriodNumber == *b.f.PeriodNumber {
				add(a.key+"period_number", fmt.Sprintf("Period %d is already used on %s.", *a.f.PeriodNumber, day))
			}
		}
		if a.f.Type != models.EntryClass {
			continue
		}
		for _, o := range others {
			if o.Day != a.f.Day || !models.TimesOverlap(a.f.Start, a.f.End, o.Start, o.End) {
				continue
			}
			if a.f.TeacherID != nil && o.TeacherID != nil && *a.f.TeacherID == *o.TeacherID {
				add(a.key+"teacher_id", fmt.Sprintf("Teacher is already assigned to another class at this time: %s teaches %s to %s – Section %s on %s, %s–%s.",
					o.TeacherName, o.SubjectName, o.ClassName, o.SectionName, day, o.Start, o.End))
			}
			if models.SameRoom(a.f.Room, o.Room) {
				add(a.key+"room_number", fmt.Sprintf("Selected room is already occupied: %s – Section %s has %s in %s on %s, %s–%s.",
					o.ClassName, o.SectionName, o.SubjectName, *o.Room, day, o.Start, o.End))
			}
		}
	}
	return out
}

// firstMessage picks a stable message from details for the error summary.
func firstMessage(details map[string]string) string {
	keys := make([]string, 0, len(details))
	for k := range details {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return ""
	}
	return details[keys[0]]
}

func clashError(details map[string]string) error {
	code := "SCHEDULE_CONFLICT"
	kinds := map[string]bool{}
	for k := range details {
		switch {
		case strings.HasSuffix(k, "teacher_id"):
			kinds["TEACHER_CONFLICT"] = true
		case strings.HasSuffix(k, "room_number"):
			kinds["ROOM_CONFLICT"] = true
		default:
			kinds["SECTION_CONFLICT"] = true
		}
	}
	if len(kinds) == 1 {
		for k := range kinds {
			code = k
		}
	}
	msg := firstMessage(details)
	if len(details) > 1 {
		msg = fmt.Sprintf("%s (%d conflicts in total.) Nothing was saved.", msg, len(details))
	} else {
		msg += " Nothing was saved."
	}
	return apperror.Conflict(code, msg, details)
}

// entryChange is a request's change to a routine's entries.
type entryChange struct {
	creates []slot
	update  *slot // with id set
	version int
	delete  *uuid.UUID
}

// planEntries applies a change to the routine's entries and checks the result.
func planEntries(rc *repository.RoutineContext, ch entryChange, reason *string) (*repository.EntryWrite, []slot, error) {
	if err := editable(&rc.Routine, reason); err != nil {
		return nil, nil, err
	}
	final := []slot{}
	var found bool
	for _, e := range rc.Entries {
		switch {
		case ch.delete != nil && e.ID == *ch.delete:
			found = true
			continue
		case ch.update != nil && e.ID == *ch.update.id:
			found = true
			if e.Version != ch.version {
				return nil, nil, repository.ErrRoutineConflict
			}
			continue
		}
		final = append(final, slotFromEntry(e))
	}
	if (ch.delete != nil || ch.update != nil) && !found {
		return nil, nil, errEntryNotFound
	}
	changed := append([]slot{}, ch.creates...)
	if ch.update != nil {
		changed = append(changed, *ch.update)
	}
	if len(final)+len(changed) > maxRoutineEntries {
		return nil, nil, apperror.Validation(map[string]string{"entries": fmt.Sprintf("A routine can have at most %d periods.", maxRoutineEntries)})
	}
	details := map[string]string{}
	subjects := subjectIndex(rc.Subjects)
	working := map[int]bool{}
	for _, d := range rc.Routine.WorkingDays {
		working[d] = true
	}
	for i := range changed {
		sl := &changed[i]
		sl.changed = true
		if !working[sl.f.Day] {
			details[sl.key+"day_of_week"] = fmt.Sprintf("%s isn't a working day of this routine. Add it to the working days first.", models.DayName(sl.f.Day))
		}
		checkEligible(details, sl, subjects)
	}
	if len(details) > 0 {
		return nil, nil, apperror.Conflict("ENTRY_INVALID", firstMessage(details), details)
	}
	final = append(final, changed...)
	if c := routineClashes(final, rc.Others); len(c) > 0 {
		return nil, nil, clashError(c)
	}
	w := &repository.EntryWrite{}
	for _, sl := range ch.creates {
		w.Creates = append(w.Creates, sl.f)
	}
	if ch.update != nil {
		w.Updates = append(w.Updates, repository.EntryUpdate{ID: *ch.update.id, Version: ch.version, EntryFields: ch.update.f})
	}
	if ch.delete != nil {
		w.Deletes = append(w.Deletes, *ch.delete)
	}
	return w, changed, nil
}

func entryMeta(f repository.EntryFields, subject, teacher string) map[string]any {
	m := map[string]any{"day": models.DayName(f.Day), "start_time": f.Start, "end_time": f.End, "entry_type": f.Type}
	if subject != "" {
		m["subject"] = subject
	}
	if teacher != "" {
		m["teacher"] = teacher
	}
	if f.Room != nil {
		m["room_number"] = *f.Room
	}
	if f.PeriodNumber != nil {
		m["period_number"] = *f.PeriodNumber
	}
	if f.Label != nil {
		m["label"] = *f.Label
	}
	return m
}

func withReason(m map[string]any, reason *string) map[string]any {
	if reason != nil {
		m["reason"] = *reason
	}
	return m
}

// AddEntry adds one period to a routine.
func (s *RoutineService) AddEntry(ctx context.Context, actor *models.User, id uuid.UUID, in EntryInput) (*RoutineDetail, error) {
	errs := validation.Errors{}
	f := parseEntry(errs, "", in)
	reason := parseRoutineReason(errs, in.Reason)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var added []slot
	rc, err := s.repo.SaveEntries(ctx, id, actor.ID, func(rc *repository.RoutineContext) (*repository.EntryWrite, error) {
		w, changed, err := planEntries(rc, entryChange{creates: []slot{{f: f}}}, reason)
		added = changed
		return w, err
	})
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	sl := added[0]
	s.record(ctx, actor, models.ActivityRoutineEntryAdded, id,
		fmt.Sprintf("Added %s on %s to %s", sl.describe(), models.DayName(f.Day), routineLabel(&rc.Routine)),
		withReason(map[string]any{"after": entryMeta(f, sl.subject, sl.teacher)}, reason))
	return s.detail(rc), nil
}

// AddEntries adds several periods to a routine in one transaction; nothing is
// saved unless every period is valid.
func (s *RoutineService) AddEntries(ctx context.Context, actor *models.User, id uuid.UUID, in BulkEntriesInput) (*BulkEntriesResult, error) {
	errs := validation.Errors{}
	switch {
	case len(in.Entries) == 0:
		errs.Add("entries", "Add at least one period.")
	case len(in.Entries) > maxBulkEntries:
		errs.Add("entries", fmt.Sprintf("Add at most %d periods at a time.", maxBulkEntries))
	}
	reason := parseRoutineReason(errs, in.Reason)
	creates := make([]slot, 0, len(in.Entries))
	for i, e := range in.Entries {
		prefix := fmt.Sprintf("entries[%d].", i)
		creates = append(creates, slot{key: prefix, f: parseEntry(errs, prefix, e)})
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	rc, err := s.repo.SaveEntries(ctx, id, actor.ID, func(rc *repository.RoutineContext) (*repository.EntryWrite, error) {
		w, _, err := planEntries(rc, entryChange{creates: creates}, reason)
		return w, err
	})
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	s.record(ctx, actor, models.ActivityRoutineEntryAdded, id,
		fmt.Sprintf("Added %d periods to %s", len(creates), routineLabel(&rc.Routine)),
		withReason(map[string]any{"count": len(creates)}, reason))
	return &BulkEntriesResult{Created: len(creates), Routine: s.detail(rc)}, nil
}

// UpdateEntry changes one period.
func (s *RoutineService) UpdateEntry(ctx context.Context, actor *models.User, entryID uuid.UUID, in EntryInput) (*RoutineDetail, error) {
	errs := validation.Errors{}
	f := parseEntry(errs, "", in)
	reason := parseRoutineReason(errs, in.Reason)
	if in.Version < 1 {
		errs.Add("version", "Reload the routine and try again.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	cur, err := s.repo.EntryByID(ctx, entryID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, errEntryNotFound
		}
		return nil, apperror.Internal(err)
	}
	before := slotFromEntry(*cur)
	var after slot
	rc, err := s.repo.SaveEntries(ctx, cur.RoutineID, actor.ID, func(rc *repository.RoutineContext) (*repository.EntryWrite, error) {
		w, changed, err := planEntries(rc, entryChange{update: &slot{id: &entryID, f: f}, version: in.Version}, reason)
		if err == nil {
			after = changed[0]
		}
		return w, err
	})
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	s.record(ctx, actor, models.ActivityRoutineEntryChanged, cur.RoutineID,
		fmt.Sprintf("Changed %s on %s in %s", before.describe(), models.DayName(before.f.Day), routineLabel(&rc.Routine)),
		withReason(map[string]any{"entry_id": entryID, "before": entryMeta(before.f, before.subject, before.teacher),
			"after": entryMeta(after.f, after.subject, after.teacher)}, reason))
	return s.detail(rc), nil
}

// DeleteEntry removes one period.
func (s *RoutineService) DeleteEntry(ctx context.Context, actor *models.User, entryID uuid.UUID, rawReason string) (*RoutineDetail, error) {
	errs := validation.Errors{}
	reason := parseRoutineReason(errs, rawReason)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	cur, err := s.repo.EntryByID(ctx, entryID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, errEntryNotFound
		}
		return nil, apperror.Internal(err)
	}
	before := slotFromEntry(*cur)
	rc, err := s.repo.SaveEntries(ctx, cur.RoutineID, actor.ID, func(rc *repository.RoutineContext) (*repository.EntryWrite, error) {
		w, _, err := planEntries(rc, entryChange{delete: &entryID}, reason)
		return w, err
	})
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	s.record(ctx, actor, models.ActivityRoutineEntryRemoved, cur.RoutineID,
		fmt.Sprintf("Removed %s on %s from %s", before.describe(), models.DayName(before.f.Day), routineLabel(&rc.Routine)),
		withReason(map[string]any{"entry_id": entryID, "before": entryMeta(before.f, before.subject, before.teacher)}, reason))
	return s.detail(rc), nil
}

// ---- checks & publication ----

// routineCheck reviews a routine: issues block publishing, warnings don't.
func routineCheck(rc *repository.RoutineContext) *RoutineCheck {
	r := &rc.Routine
	c := &RoutineCheck{Issues: []RoutineIssue{}, Warnings: []RoutineIssue{}, Days: len(r.WorkingDays)}
	issue := func(code, msg string, e *models.RoutineEntry) {
		it := RoutineIssue{Code: code, Message: msg}
		if e != nil {
			id, d := e.ID, e.Day
			it.EntryID, it.Day = &id, &d
		}
		c.Issues = append(c.Issues, it)
	}
	warn := func(code, msg string, day *int) {
		c.Warnings = append(c.Warnings, RoutineIssue{Code: code, Message: msg, Day: day})
	}
	if r.AcademicYear.Status == models.YearCompleted {
		issue("YEAR_COMPLETED", fmt.Sprintf("The %s academic year is completed.", r.AcademicYear.Name), nil)
	}
	if r.Section.Status != models.StatusActive {
		issue("SECTION_INACTIVE", fmt.Sprintf("Section %s is inactive.", r.Section.Name), nil)
	}
	if r.Class.Status != models.StatusActive {
		issue("CLASS_INACTIVE", r.Class.Name+" is inactive.", nil)
	}
	if len(r.WorkingDays) == 0 {
		issue("NO_WORKING_DAYS", "Choose the routine's working days.", nil)
	}
	working := map[int]bool{}
	for _, d := range r.WorkingDays {
		working[d] = true
	}
	subjects := subjectIndex(rc.Subjects)
	perDay := map[int]int{}
	taught := map[uuid.UUID]bool{}
	for i := range rc.Entries {
		e := &rc.Entries[i]
		day := models.DayName(e.Day)
		if !working[e.Day] {
			issue("NOT_WORKING_DAY", fmt.Sprintf("A period on %s (%s–%s) falls outside the working days.", day, e.StartTime, e.EndTime), e)
		}
		if e.Type == models.EntryBreak {
			c.Breaks++
			continue
		}
		c.Periods++
		perDay[e.Day]++
		if e.Subject == nil || e.Teacher == nil {
			issue("ENTRY_INCOMPLETE", fmt.Sprintf("The period on %s at %s has no subject or teacher.", day, e.StartTime), e)
			continue
		}
		taught[e.Subject.ID] = true
		where := fmt.Sprintf("%s on %s at %s", e.Subject.Name, day, e.StartTime)
		sub, ok := subjects[e.Subject.ID]
		switch {
		case !ok:
			issue("SUBJECT_NOT_OFFERED", fmt.Sprintf("%s: the class no longer takes this subject.", where), e)
		case e.Subject.Status != models.StatusActive:
			issue("SUBJECT_INACTIVE", fmt.Sprintf("%s: the subject is inactive.", where), e)
		case e.Teacher.Status != models.StatusActive:
			issue("TEACHER_INACTIVE", fmt.Sprintf("%s: %s is inactive.", where, e.Teacher.FullName), e)
		case sub.Teacher == nil || sub.Teacher.ID != e.Teacher.ID:
			issue("TEACHER_NOT_ASSIGNED", fmt.Sprintf("%s: %s is no longer assigned to teach this subject in the section.", where, e.Teacher.FullName), e)
		}
	}
	// Overlaps can't be saved, but report them if they ever appear.
	slots := make([]slot, len(rc.Entries))
	for i, e := range rc.Entries {
		slots[i] = slotFromEntry(e)
		slots[i].changed = true
		slots[i].key = e.ID.String() + "."
	}
	for k, msg := range routineClashes(slots, rc.Others) {
		id, _ := uuid.Parse(strings.SplitN(k, ".", 2)[0])
		for i := range rc.Entries {
			if rc.Entries[i].ID == id {
				code := "SECTION_CONFLICT"
				switch {
				case strings.HasSuffix(k, "teacher_id"):
					code = "TEACHER_CONFLICT"
				case strings.HasSuffix(k, "room_number"):
					code = "ROOM_CONFLICT"
				}
				issue(code, msg, &rc.Entries[i])
			}
		}
	}
	if c.Periods == 0 {
		issue("NO_PERIODS", "Add at least one class period before publishing.", nil)
	}
	for _, d := range r.WorkingDays {
		if perDay[d] == 0 {
			day := d
			warn("EMPTY_DAY", fmt.Sprintf("No class periods on %s.", models.DayName(d)), &day)
		}
	}
	for _, sub := range rc.Subjects {
		if sub.Subject.Status != models.StatusActive {
			continue
		}
		if !taught[sub.Subject.ID] {
			if sub.Teacher == nil {
				warn("SUBJECT_NO_TEACHER", fmt.Sprintf("%s has no periods and no teacher assigned in this section.", sub.Subject.Name), nil)
			} else if sub.IsCompulsory {
				warn("SUBJECT_NOT_SCHEDULED", fmt.Sprintf("%s (compulsory) has no periods in this routine.", sub.Subject.Name), nil)
			}
		}
	}
	sort.SliceStable(c.Issues, func(i, j int) bool {
		di, dj := -1, -1
		if c.Issues[i].Day != nil {
			di = *c.Issues[i].Day
		}
		if c.Issues[j].Day != nil {
			dj = *c.Issues[j].Day
		}
		return di < dj
	})
	c.Ready = len(c.Issues) == 0
	return c
}

// Publish publishes a draft routine that passes every check.
func (s *RoutineService) Publish(ctx context.Context, actor *models.User, id uuid.UUID) (*RoutineDetail, error) {
	updated, err := s.repo.SetStatus(ctx, id, actor.ID, func(rc *repository.RoutineContext) (*repository.RoutineStatusChange, error) {
		switch rc.Routine.Status {
		case models.RoutinePublished:
			return nil, routineError(http.StatusConflict, "ROUTINE_PUBLISHED", "This routine is already published.", nil)
		case models.RoutineArchived:
			return nil, routineError(http.StatusConflict, "ROUTINE_ARCHIVED", "Archived routines can't be published again. Copy it into a new routine instead.", nil)
		}
		if err := yearClosed(rc.Routine.AcademicYear); err != nil {
			return nil, err
		}
		if c := routineCheck(rc); !c.Ready {
			details := map[string]string{}
			for i, it := range c.Issues {
				details[fmt.Sprintf("issues[%d]", i)] = it.Message
			}
			msg := fmt.Sprintf("This routine can't be published yet: %s", c.Issues[0].Message)
			if len(c.Issues) > 1 {
				msg += fmt.Sprintf(" (%d issues in total.)", len(c.Issues))
			}
			return nil, apperror.Conflict("ROUTINE_NOT_READY", msg, details)
		}
		return &repository.RoutineStatusChange{Status: models.RoutinePublished}, nil
	})
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	s.record(ctx, actor, models.ActivityRoutinePublished, id, "Published the routine of "+routineLabel(updated),
		map[string]any{"periods": updated.Periods, "breaks": updated.Breaks, "working_days": updated.WorkingDays})
	s.notifyRoutine(ctx, updated)
	return s.Get(ctx, id)
}

// Archive archives a published routine, keeping it as history.
func (s *RoutineService) Archive(ctx context.Context, actor *models.User, id uuid.UUID, in RoutineStatusInput) (*RoutineDetail, error) {
	errs := validation.Errors{}
	reason := parseRoutineReason(errs, in.Reason)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	updated, err := s.repo.SetStatus(ctx, id, actor.ID, func(rc *repository.RoutineContext) (*repository.RoutineStatusChange, error) {
		switch rc.Routine.Status {
		case models.RoutineArchived:
			return nil, routineError(http.StatusConflict, "ROUTINE_ARCHIVED", "This routine is already archived.", nil)
		case models.RoutineDraft:
			return nil, routineError(http.StatusConflict, "ROUTINE_DRAFT", "Only published routines are archived. Delete the draft instead.", nil)
		}
		return &repository.RoutineStatusChange{Status: models.RoutineArchived, Reason: reason}, nil
	})
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	s.record(ctx, actor, models.ActivityRoutineArchived, id, "Archived the routine of "+routineLabel(updated),
		withReason(map[string]any{"periods": updated.Periods}, reason))
	return s.Get(ctx, id)
}

// ---- copy ----

// planCopy maps the source routine's entries onto the target section.
func planCopy(src *repository.RoutineContext, t *repository.RoutineTarget, teachers map[uuid.UUID]uuid.UUID, exclude map[uuid.UUID]bool, rooms string) (*CopyResult, []repository.EntryFields) {
	res := &CopyResult{Source: &src.Routine, Items: []CopyItem{}, Issues: []RoutineIssue{}}
	targetIssue := func(code, msg string) { res.Issues = append(res.Issues, RoutineIssue{Code: code, Message: msg}) }
	if !t.Found {
		targetIssue("TARGET_NOT_FOUND", "That section doesn't exist.")
		return res, nil
	}
	res.Target = &CopyTargetView{AcademicYear: t.Year, Class: t.Class, Section: t.Section}
	switch {
	case t.Section.ID == src.Routine.Section.ID && t.Current != nil && t.Current.ID == src.Routine.ID:
		targetIssue("SAME_ROUTINE", "Choose another section: a routine can't be copied onto itself.")
	case t.Current != nil:
		targetIssue("ROUTINE_EXISTS", fmt.Sprintf("%s – Section %s already has a %s routine. Nothing is overwritten: archive or delete it first, or copy to another section.",
			t.Class.Name, t.Section.Name, t.Current.Status))
	}
	if t.Year.Status == models.YearCompleted {
		targetIssue("YEAR_COMPLETED", fmt.Sprintf("The %s academic year is completed.", t.Year.Name))
	}
	if t.Section.Status != models.StatusActive {
		targetIssue("SECTION_INACTIVE", fmt.Sprintf("Section %s is inactive.", t.Section.Name))
	}
	if t.Class.Status != models.StatusActive {
		targetIssue("CLASS_INACTIVE", t.Class.Name+" is inactive.")
	}
	subjects := subjectIndex(t.Subjects)
	final := []slot{}
	idx := map[int]int{} // final index → item index
	for _, e := range src.Entries {
		it := CopyItem{Entry: e, Status: "ready"}
		sl := slotFromEntry(e)
		sl.changed, sl.key = true, e.ID.String()+"."
		switch rooms {
		case "keep":
			it.Room = e.RoomNumber
		case "section":
			if e.Type == models.EntryClass {
				it.Room = t.Section.RoomNumber
			}
		}
		sl.f.Room = it.Room
		if exclude[e.ID] {
			it.Status, it.Message = "excluded", "Left out of the copy."
			res.Items = append(res.Items, it)
			continue
		}
		if e.Type == models.EntryClass && e.Subject != nil && e.Teacher != nil {
			sub, ok := subjects[e.Subject.ID]
			switch {
			case !ok:
				it.Status, it.Message = "subject_unavailable", fmt.Sprintf("%s isn't taught to %s in %s.", e.Subject.Name, t.Class.Name, t.Year.Name)
			case sub.Subject.Status != models.StatusActive:
				it.Status, it.Message = "subject_unavailable", e.Subject.Name+" is inactive."
			case sub.Teacher == nil:
				it.Status, it.Message = "no_teacher", fmt.Sprintf("No teacher is assigned to teach %s in Section %s. Assign one in Teacher Assignment, or leave this period out.", e.Subject.Name, t.Section.Name)
			case sub.Teacher.Status != models.StatusActive:
				it.Status, it.Message = "no_teacher", sub.Teacher.FullName+" is inactive."
			case sub.Teacher.ID == e.Teacher.ID:
				tr := *sub.Teacher
				it.Teacher = &tr
			default:
				if pick, ok := teachers[e.ID]; ok && pick == sub.Teacher.ID {
					tr := *sub.Teacher
					it.Teacher = &tr
				} else {
					tr := *sub.Teacher
					it.Status, it.Suggested = "needs_teacher", &tr
					it.Message = fmt.Sprintf("%s isn't assigned to %s in Section %s; %s is. Confirm the teacher for this period.",
						e.Teacher.FullName, e.Subject.Name, t.Section.Name, sub.Teacher.FullName)
				}
			}
			if it.Teacher != nil {
				id := it.Teacher.ID
				sl.f.TeacherID, sl.teacher = &id, it.Teacher.FullName
			}
		}
		res.Items = append(res.Items, it)
		if it.Status == "ready" {
			idx[len(final)] = len(res.Items) - 1
			final = append(final, sl)
		}
	}
	// Teacher and room clashes with the target year's current routines.
	for k, msg := range routineClashes(final, t.Others) {
		id, _ := uuid.Parse(strings.SplitN(k, ".", 2)[0])
		for fi, sl := range final {
			if sl.id != nil && *sl.id == id {
				it := &res.Items[idx[fi]]
				if it.Status == "ready" {
					it.Status, it.Message = "conflict", msg
				}
			}
		}
	}
	entries := []repository.EntryFields{}
	res.Ready = len(res.Issues) == 0
	for _, it := range res.Items {
		switch it.Status {
		case "ready":
			e := it.Entry
			f := repository.EntryFields{Day: e.Day, Start: e.StartTime, End: e.EndTime, PeriodNumber: e.PeriodNumber, Label: e.Label, Type: e.Type, Room: it.Room}
			if e.Type == models.EntryClass {
				sid, tid := e.Subject.ID, it.Teacher.ID
				f.SubjectID, f.TeacherID = &sid, &tid
			}
			entries = append(entries, f)
		case "excluded":
		default:
			res.Ready = false
		}
	}
	res.Copied = len(entries)
	return res, entries
}

// Copy previews (dry run) or creates a draft copy of a routine for another section.
func (s *RoutineService) Copy(ctx context.Context, actor *models.User, id uuid.UUID, in CopyRoutineInput) (*CopyResult, error) {
	errs := validation.Errors{}
	target := parseRequiredID(errs, "target_section_id", in.TargetSectionID, "Choose the section to copy to.")
	name := parseRoutineName(errs, in.Name)
	teachers := map[uuid.UUID]uuid.UUID{}
	for k, v := range in.Teachers {
		eid, err1 := uuid.Parse(strings.TrimSpace(k))
		tid, err2 := uuid.Parse(strings.TrimSpace(v))
		if err1 != nil || err2 != nil {
			errs.Add("teachers", "Invalid teacher choice.")
			break
		}
		teachers[eid] = tid
	}
	exclude := map[uuid.UUID]bool{}
	for _, raw := range in.ExcludeEntryIDs {
		eid, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			errs.Add("exclude_entry_ids", "Invalid period.")
			break
		}
		exclude[eid] = true
	}
	rooms := strings.ToLower(strings.TrimSpace(in.Rooms))
	if rooms == "" {
		rooms = "clear"
	}
	if rooms != "clear" && rooms != "keep" && rooms != "section" {
		errs.Add("rooms", "Choose clear, keep or section.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	var res *CopyResult
	errDryRun := errors.New("dry run")
	created, err := s.repo.Copy(ctx, id, target, actor.ID, func(src *repository.RoutineContext, t *repository.RoutineTarget) (*repository.RoutineFields, []repository.EntryFields, error) {
		var entries []repository.EntryFields
		res, entries = planCopy(src, t, teachers, exclude, rooms)
		if in.DryRun {
			return nil, nil, errDryRun
		}
		if !res.Ready {
			msg := "This routine can't be copied yet. Resolve or leave out the highlighted periods."
			if len(res.Issues) > 0 {
				msg = res.Issues[0].Message
			}
			return nil, nil, apperror.Conflict("COPY_NOT_READY", msg, nil)
		}
		return &repository.RoutineFields{Name: name, WorkingDays: src.Routine.WorkingDays}, entries, nil
	})
	if errors.Is(err, errDryRun) {
		return res, nil
	}
	if err != nil {
		return nil, mapRoutineRepoError(err)
	}
	res.Routine = created
	s.record(ctx, actor, models.ActivityRoutineCopied, created.ID,
		fmt.Sprintf("Copied the routine of %s to %s", routineLabel(res.Source), routineLabel(created)),
		map[string]any{"source_routine_id": res.Source.ID, "copied": res.Copied, "excluded": len(exclude), "rooms": rooms})
	return res, nil
}

// ---- schedule views ----

func parseScheduleStatuses(errs validation.Errors, raw string) []models.RoutineStatus {
	out := []models.RoutineStatus{}
	for _, part := range strings.Split(raw, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		st, ok := models.ParseRoutineStatus(part)
		if !ok {
			errs.Add("status", "Choose draft, published or archived.")
			return nil
		}
		out = append(out, st)
	}
	return out
}

func (s *RoutineService) year(ctx context.Context, id *uuid.UUID) (*models.YearRef, error) {
	yid := uuid.Nil
	if id != nil {
		yid = *id
	}
	y, err := s.repo.Year(ctx, yid)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if y == nil && id != nil {
		return nil, apperror.Validation(map[string]string{"academic_year_id": "That academic year doesn't exist."})
	}
	return y, nil
}

func countPeriods(items []models.ScheduleItem) int {
	n := 0
	for _, it := range items {
		if it.Type == models.EntryClass {
			n++
		}
	}
	return n
}

// TeacherRoutine returns a teacher's periods in an academic year (admin view).
func (s *RoutineService) TeacherRoutine(ctx context.Context, teacherID uuid.UUID, in RoutineScheduleInput) (*TeacherSchedule, error) {
	errs := validation.Errors{}
	yearID := optionalID(errs, "academic_year_id", in.AcademicYearID)
	statuses := parseScheduleStatuses(errs, in.Status)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	t, err := s.repo.Teacher(ctx, teacherID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperror.NotFound("Teacher not found.")
		}
		return nil, apperror.Internal(err)
	}
	y, err := s.year(ctx, yearID)
	if err != nil {
		return nil, err
	}
	out := &TeacherSchedule{Teacher: t, AcademicYear: y, Items: []models.ScheduleItem{}}
	if y == nil {
		out.Note = "No academic year is current. Choose an academic year."
		return out, nil
	}
	id := t.ID
	if out.Items, err = s.repo.Schedule(ctx, repository.ScheduleFilter{AcademicYearID: y.ID, TeacherID: &id, Statuses: statuses}); err != nil {
		return nil, apperror.Internal(err)
	}
	out.Periods = countPeriods(out.Items)
	return out, nil
}

// MyRoutine returns the signed-in teacher's published periods.
func (s *RoutineService) MyRoutine(ctx context.Context, actor *models.User, rawYear string) (*TeacherSchedule, error) {
	errs := validation.Errors{}
	yearID := optionalID(errs, "academic_year_id", rawYear)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out := &TeacherSchedule{Items: []models.ScheduleItem{}}
	t, err := s.repo.TeacherByUser(ctx, actor.ID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if t == nil {
		out.Note = "Your account isn't linked to a teacher record, so there is no teaching schedule to show."
		return out, nil
	}
	out.Teacher = t
	if t.Status != models.StatusActive {
		out.Note = "Your teacher record is inactive."
		return out, nil
	}
	y, err := s.year(ctx, yearID)
	if err != nil {
		return nil, err
	}
	out.AcademicYear = y
	if y == nil {
		out.Note = "No academic year is current."
		return out, nil
	}
	id := t.ID
	// Teachers only ever see published routines.
	if out.Items, err = s.repo.Schedule(ctx, repository.ScheduleFilter{AcademicYearID: y.ID, TeacherID: &id, Statuses: []models.RoutineStatus{models.RoutinePublished}}); err != nil {
		return nil, apperror.Internal(err)
	}
	out.Periods = countPeriods(out.Items)
	if len(out.Items) == 0 {
		out.Note = "You have no periods in a published routine of this academic year yet."
	}
	return out, nil
}

// Daily returns every period of one weekday (today by default).
func (s *RoutineService) Daily(ctx context.Context, in RoutineScheduleInput) (*DailySchedule, error) {
	errs := validation.Errors{}
	yearID := optionalID(errs, "academic_year_id", in.AcademicYearID)
	classID := optionalID(errs, "class_id", in.ClassID)
	sectionID := optionalID(errs, "section_id", in.SectionID)
	statuses := parseScheduleStatuses(errs, in.Status)
	day := s.weekday()
	if raw := strings.TrimSpace(in.Day); raw != "" {
		d, err := parseDay(raw)
		if err != nil {
			errs.Add("day", "Choose a day of the week (0 = Sunday … 6 = Saturday).")
		}
		day = d
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	y, err := s.year(ctx, yearID)
	if err != nil {
		return nil, err
	}
	out := &DailySchedule{AcademicYear: y, Day: day, Items: []models.ScheduleItem{}}
	if y == nil {
		return out, nil
	}
	if out.Items, err = s.repo.Schedule(ctx, repository.ScheduleFilter{AcademicYearID: y.ID, Day: &day, ClassID: classID, SectionID: sectionID, Statuses: statuses}); err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

// parseDay accepts 0–6 or a day name ("sunday", "sun").
func parseDay(raw string) (int, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if len(raw) == 1 && raw[0] >= '0' && raw[0] <= '6' {
		return int(raw[0] - '0'), nil
	}
	for i, n := range models.DayNames {
		ln := strings.ToLower(n)
		if raw == ln || (len(raw) >= 3 && strings.HasPrefix(ln, raw)) {
			return i, nil
		}
	}
	return 0, errors.New("invalid day")
}
