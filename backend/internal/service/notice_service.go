package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// NoticeService manages official notices, their audiences and publication,
// and every user's in-app notification inbox (Feature 19).
//
// Only in-app notifications exist: no email, SMS, push or other channel.
// Recipients are resolved on the server from real relationships when a
// notice is published (students through their enrollments and linked
// accounts, guardians through active guardian links, teachers through
// active assignments) and each account gets at most one notification per
// notice. Users only ever read and change their OWN notifications, found by
// the signed-in account.
type NoticeService struct {
	repo     repository.NoticeRepository
	activity repository.ActivityRepository
	loc      *time.Location
	now      func() time.Time

	mu      sync.Mutex
	lastDue time.Time
}

// NewNoticeService creates the service.
func NewNoticeService(repo repository.NoticeRepository, activity repository.ActivityRepository, loc *time.Location) *NoticeService {
	if loc == nil {
		loc = time.UTC
	}
	return &NoticeService{repo: repo, activity: activity, loc: loc, now: time.Now}
}

func (s *NoticeService) record(ctx context.Context, actor *models.User, action, entity string, id uuid.UUID, summary string, meta map[string]any) {
	if s.activity == nil {
		return
	}
	var actorID *uuid.UUID
	if actor != nil {
		actorID = &actor.ID
	}
	if len(summary) > 255 {
		summary = summary[:252] + "..."
	}
	if err := s.activity.Record(ctx, models.ActivityEntry{ActorID: actorID, Action: action, EntityType: entity, EntityID: &id, Summary: summary, Metadata: meta}); err != nil {
		slog.Warn("could not record activity", "action", action, "error", err)
	}
}

var (
	errNoticeNotFound   = apperror.NotFound("Notice not found.")
	errCategoryNotFound = apperror.NotFound("Notice category not found.")
	errNotificationNF   = apperror.NotFound("Notification not found.")
)

func mapNoticeRepoError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repository.ErrNotFound):
		return errNoticeNotFound
	case errors.Is(err, repository.ErrNoticeCategoryTaken):
		return apperror.Conflict("NOTICE_CATEGORY_TAKEN", "A category with that name or code already exists.",
			map[string]string{"code": "Use a different name and code."})
	case errors.Is(err, repository.ErrNoticeCategoryInactive):
		return apperror.Validation(map[string]string{"category_id": "This category is inactive. Choose an active one."})
	case errors.Is(err, repository.ErrNoticeNotEditable):
		return apperror.Conflict("NOTICE_NOT_EDITABLE", "Only draft notices can be edited or deleted.", nil)
	case errors.Is(err, repository.ErrNoticeConflict):
		return apperror.Conflict("VERSION_CONFLICT", "This notice was changed by someone else. Reload and try again.", nil)
	case errors.Is(err, repository.ErrNoticeWrongStatus):
		return apperror.Conflict("INVALID_STATUS_CHANGE", "The notice isn't in a state that allows this.", nil)
	case errors.Is(err, repository.ErrNoticeNotDue):
		return apperror.Conflict("NOTICE_NOT_DUE", "This scheduled notice isn't due yet.", nil)
	case errors.Is(err, repository.ErrNoticeTargetInvalid):
		return apperror.Validation(map[string]string{"targets": "An audience rule refers to a record that doesn't exist."})
	case errors.Is(err, repository.ErrNoticeDuplicateTarget):
		return apperror.Validation(map[string]string{"targets": "The same audience rule is listed twice."})
	}
	return apperror.Internal(err)
}

// ---- categories ----

// NoticeCategoryInput is the body of POST/PUT /notice-categories.
type NoticeCategoryInput struct {
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
}

var categoryCode = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,29}$`)

func parseNoticeCategory(in NoticeCategoryInput) (repository.NoticeCategoryWrite, error) {
	errs := validation.Errors{}
	w := repository.NoticeCategoryWrite{Name: validation.NormalizeName(in.Name), Code: strings.ToUpper(strings.TrimSpace(in.Code)),
		Description: optional(validation.NormalizeText(in.Description))}
	validation.Text(errs, "name", "Name", w.Name, 80, true, false)
	if !categoryCode.MatchString(w.Code) {
		errs.Add("code", "Use 2–30 capital letters, numbers, dashes or underscores.")
	}
	if w.Description != nil {
		validation.Text(errs, "description", "Description", *w.Description, 300, false, true)
	}
	if errs.Any() {
		return w, apperror.Validation(errs)
	}
	return w, nil
}

// Categories lists categories (status: active or inactive).
func (s *NoticeService) Categories(ctx context.Context, rawStatus, search string) ([]models.NoticeCategory, error) {
	f := repository.NoticeCategoryFilter{Search: search}
	if strings.TrimSpace(rawStatus) != "" {
		st, ok := models.ParseStatus(rawStatus)
		if !ok {
			return nil, apperror.Validation(map[string]string{"status": "Choose active or inactive."})
		}
		f.Status = &st
	}
	out, err := s.repo.Categories(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return out, nil
}

// Category reads one category.
func (s *NoticeService) Category(ctx context.Context, id uuid.UUID) (*models.NoticeCategory, error) {
	c, err := s.repo.Category(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errCategoryNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return c, nil
}

// CreateCategory adds a category.
func (s *NoticeService) CreateCategory(ctx context.Context, actor *models.User, in NoticeCategoryInput) (*models.NoticeCategory, error) {
	w, err := parseNoticeCategory(in)
	if err != nil {
		return nil, err
	}
	id, err := s.repo.CreateCategory(ctx, w, actor.ID)
	if err != nil {
		return nil, mapNoticeRepoError(err)
	}
	s.record(ctx, actor, models.ActivityNoticeCategoryCreated, "notice_category", id, "Added notice category "+w.Name, map[string]any{"code": w.Code})
	return s.Category(ctx, id)
}

// UpdateCategory changes a category. A category already used by notices
// keeps its code (historical notices refer to it).
func (s *NoticeService) UpdateCategory(ctx context.Context, actor *models.User, id uuid.UUID, in NoticeCategoryInput) (*models.NoticeCategory, error) {
	cur, err := s.Category(ctx, id)
	if err != nil {
		return nil, err
	}
	w, err := parseNoticeCategory(in)
	if err != nil {
		return nil, err
	}
	if cur.Notices > 0 && w.Code != cur.Code {
		return nil, apperror.Conflict("NOTICE_CATEGORY_IN_USE", "This category is used by notices, so its code can't change.",
			map[string]string{"code": "Keep the code of a category that is in use."})
	}
	if err := s.repo.UpdateCategory(ctx, id, w, actor.ID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, errCategoryNotFound
		}
		return nil, mapNoticeRepoError(err)
	}
	s.record(ctx, actor, models.ActivityNoticeCategoryUpdated, "notice_category", id, "Updated notice category "+w.Name, nil)
	return s.Category(ctx, id)
}

// SetCategoryStatus activates or deactivates a category. Categories are
// never deleted, so historical notices keep theirs.
func (s *NoticeService) SetCategoryStatus(ctx context.Context, actor *models.User, id uuid.UUID, rawStatus string) (*models.NoticeCategory, error) {
	st, ok := models.ParseStatus(rawStatus)
	if !ok {
		return nil, apperror.Validation(map[string]string{"status": "Choose active or inactive."})
	}
	if err := s.repo.SetCategoryStatus(ctx, id, st, actor.ID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, errCategoryNotFound
		}
		return nil, mapNoticeRepoError(err)
	}
	c, err := s.Category(ctx, id)
	if err != nil {
		return nil, err
	}
	s.record(ctx, actor, models.ActivityNoticeCategoryUpdated, "notice_category", id, fmt.Sprintf("Marked notice category %s %s", c.Name, st), map[string]any{"status": st})
	return c, nil
}

// ---- notices: input ----

// NoticeTargetInput is one audience rule in a request.
type NoticeTargetInput struct {
	Type             string `json:"target_type"`
	Role             string `json:"role"`
	AcademicYearID   string `json:"academic_year_id"`
	ClassID          string `json:"class_id"`
	SectionID        string `json:"section_id"`
	UserID           string `json:"user_id"`
	IncludeStudents  bool   `json:"include_students"`
	IncludeGuardians bool   `json:"include_guardians"`
	IncludeTeachers  bool   `json:"include_teachers"`
}

// NoticeInput is the body of POST/PUT /notices.
type NoticeInput struct {
	Title      string              `json:"title"`
	Body       string              `json:"body"`
	CategoryID string              `json:"category_id"`
	Priority   string              `json:"priority"`
	PublishAt  string              `json:"publish_at"` // RFC 3339, or YYYY-MM-DDTHH:MM in school time; empty = when published
	ExpiresAt  string              `json:"expires_at"`
	Targets    []NoticeTargetInput `json:"targets"`
	Version    int                 `json:"version"`
}

const maxNoticeTargets = 50

func idPtr(v uuid.UUID) *uuid.UUID {
	if v == uuid.Nil {
		return nil
	}
	return &v
}

// cleanText keeps plain text only: control characters (except line breaks
// and tabs) are removed. Notices are stored and shown as text, never HTML,
// so markup is displayed literally and can't run.
func cleanText(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, s))
}

func (s *NoticeService) parseTime(errs validation.Errors, field, raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return &t
	}
	if t, err := time.ParseInLocation("2006-01-02T15:04", raw, s.loc); err == nil {
		return &t
	}
	if t, err := time.ParseInLocation(models.DateLayout, raw, s.loc); err == nil {
		return &t
	}
	errs.Add(field, "Enter a valid date and time.")
	return nil
}

func targetKey(t repository.TargetSpec) string {
	s := func(id *uuid.UUID) string {
		if id == nil {
			return ""
		}
		return id.String()
	}
	role := ""
	if t.Role != nil {
		role = string(*t.Role)
	}
	return strings.Join([]string{string(t.Type), role, s(t.YearID), s(t.ClassID), s(t.SectionID), s(t.UserID)}, "|")
}

func (s *NoticeService) parseTargets(ctx context.Context, errs validation.Errors, list []NoticeTargetInput) []repository.TargetSpec {
	if len(list) > maxNoticeTargets {
		errs.Add("targets", fmt.Sprintf("A notice can have at most %d audience rules.", maxNoticeTargets))
		return nil
	}
	out := []repository.TargetSpec{}
	seen := map[string]bool{}
	for i, in := range list {
		prefix := fmt.Sprintf("targets[%d].", i)
		t := repository.TargetSpec{Type: models.NoticeTargetType(strings.TrimSpace(in.Type))}
		group := false
		switch t.Type {
		case models.TargetAllUsers:
		case models.TargetRole:
			r, ok := models.ParseRole(in.Role)
			if !ok {
				errs.Add(prefix+"role", "Choose admin, teacher, student or guardian.")
				continue
			}
			t.Role = &r
		case models.TargetUser:
			t.UserID = idPtr(parseRequiredID(errs, prefix+"user_id", in.UserID, "Choose the user."))
		case models.TargetAcademicYear:
			t.YearID, group = idPtr(parseRequiredID(errs, prefix+"academic_year_id", in.AcademicYearID, "Choose the academic year.")), true
		case models.TargetClass:
			t.YearID = idPtr(parseRequiredID(errs, prefix+"academic_year_id", in.AcademicYearID, "Choose the academic year."))
			t.ClassID, group = idPtr(parseRequiredID(errs, prefix+"class_id", in.ClassID, "Choose the class.")), true
		case models.TargetSection:
			t.SectionID, group = idPtr(parseRequiredID(errs, prefix+"section_id", in.SectionID, "Choose the section.")), true
			t.YearID, t.ClassID = optionalID(errs, prefix+"academic_year_id", in.AcademicYearID), optionalID(errs, prefix+"class_id", in.ClassID)
		default:
			errs.Add(prefix+"target_type", "Choose all_users, role, academic_year, class, section or user.")
			continue
		}
		if group {
			t.Students, t.Guardians, t.Teachers = in.IncludeStudents, in.IncludeGuardians, in.IncludeTeachers
			if !t.Students && !t.Guardians && !t.Teachers {
				errs.Add(prefix+"include_students", "Choose students, guardians and/or teachers of the group.")
				continue
			}
		}
		if errs.Any() {
			continue
		}
		if err := s.repo.CheckTarget(ctx, &t); err != nil {
			if errors.Is(err, repository.ErrNoticeTargetInvalid) {
				errs.Add(prefix+"target_type", "This rule refers to a record that doesn't exist (or a section of another class or year).")
				continue
			}
			errs.Add(prefix+"target_type", "Couldn't check this rule.")
			continue
		}
		k := targetKey(t)
		if seen[k] {
			errs.Add(prefix+"target_type", "This audience rule is already listed.")
			continue
		}
		seen[k] = true
		out = append(out, t)
	}
	return out
}

func (s *NoticeService) parseNotice(ctx context.Context, in NoticeInput) (repository.NoticeWrite, error) {
	errs := validation.Errors{}
	w := repository.NoticeWrite{Title: cleanText(strings.Join(strings.Fields(in.Title), " ")), Body: cleanText(in.Body)}
	validation.Text(errs, "title", "Title", w.Title, 200, true, false)
	if w.Body == "" {
		errs.Add("body", "Write the notice.")
	} else if len([]rune(w.Body)) > 20000 {
		errs.Add("body", "The notice must be at most 20,000 characters.")
	}
	w.CategoryID = parseRequiredID(errs, "category_id", in.CategoryID, "Choose a category.")
	w.Priority = models.PriorityNormal
	if raw := strings.TrimSpace(strings.ToLower(in.Priority)); raw != "" {
		w.Priority = models.NoticePriority(raw)
		if !w.Priority.IsValid() {
			errs.Add("priority", "Choose low, normal, high or urgent.")
		}
	}
	w.PublishAt = s.parseTime(errs, "publish_at", in.PublishAt)
	w.ExpiresAt = s.parseTime(errs, "expires_at", in.ExpiresAt)
	if w.ExpiresAt != nil {
		start := s.now()
		if w.PublishAt != nil {
			start = *w.PublishAt
		}
		if !w.ExpiresAt.After(start) {
			errs.Add("expires_at", "The expiry must be after the publication time.")
		}
	}
	w.Targets = s.parseTargets(ctx, errs, in.Targets)
	if errs.Any() {
		return w, apperror.Validation(errs)
	}
	return w, nil
}

// ---- notices: management ----

// NoticeView is a notice with whether it has expired.
type NoticeView struct {
	*models.SchoolNotice
	Expired bool `json:"expired"`
}

func (s *NoticeService) view(n *models.SchoolNotice) NoticeView {
	return NoticeView{SchoolNotice: n, Expired: n.ExpiresAt != nil && !n.ExpiresAt.After(s.now())}
}

// ListNoticesInput filters the management list.
type ListNoticesInput struct {
	Status, Priority, CategoryID, Role, AcademicYearID, ClassID, SectionID string
	PublishFrom, PublishTo, ExpiresFrom, ExpiresTo, Search                 string
	Page, PageSize                                                         int
}

// NoticeList is a page of notices.
type NoticeList struct {
	Notices               []NoticeView
	Total, Page, PageSize int
}

func (s *NoticeService) dayBound(errs validation.Errors, field, raw string, end bool) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	d, err := time.ParseInLocation(models.DateLayout, raw, s.loc)
	if err != nil {
		errs.Add(field, "Use YYYY-MM-DD.")
		return nil
	}
	if end {
		d = d.AddDate(0, 0, 1)
	}
	return &d
}

// Notices lists notices for administrators.
func (s *NoticeService) Notices(ctx context.Context, in ListNoticesInput) (*NoticeList, error) {
	s.processDue(ctx, false)
	errs := validation.Errors{}
	f := repository.NoticeFilter{CategoryID: optionalID(errs, "category_id", in.CategoryID), YearID: optionalID(errs, "academic_year_id", in.AcademicYearID),
		ClassID: optionalID(errs, "class_id", in.ClassID), SectionID: optionalID(errs, "section_id", in.SectionID), Search: strings.TrimSpace(in.Search),
		PublishFrom: s.dayBound(errs, "publish_from", in.PublishFrom, false), PublishTo: s.dayBound(errs, "publish_to", in.PublishTo, true),
		ExpiresFrom: s.dayBound(errs, "expires_from", in.ExpiresFrom, false), ExpiresTo: s.dayBound(errs, "expires_to", in.ExpiresTo, true)}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st := models.NoticeStatus(raw)
		if !st.IsValid() {
			errs.Add("status", "Choose draft, scheduled, published, archived or cancelled.")
		}
		f.Status = &st
	}
	if raw := strings.TrimSpace(in.Priority); raw != "" {
		p := models.NoticePriority(raw)
		if !p.IsValid() {
			errs.Add("priority", "Choose low, normal, high or urgent.")
		}
		f.Priority = &p
	}
	if raw := strings.TrimSpace(in.Role); raw != "" {
		r, ok := models.ParseRole(raw)
		if !ok {
			errs.Add("role", "Choose admin, teacher, student or guardian.")
		}
		f.Role = &r
	}
	if len([]rune(f.Search)) > maxSearchLength {
		errs.Add("search", "Search must be at most 100 characters.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, err := s.repo.Notices(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := &NoticeList{Notices: make([]NoticeView, 0, len(list)), Total: total, Page: f.Page, PageSize: f.PageSize}
	for i := range list {
		out.Notices = append(out.Notices, s.view(&list[i]))
	}
	return out, nil
}

// Notice reads one notice.
func (s *NoticeService) Notice(ctx context.Context, id uuid.UUID) (*NoticeView, error) {
	n, err := s.repo.Notice(ctx, id)
	if err != nil {
		return nil, mapNoticeRepoError(err)
	}
	v := s.view(n)
	return &v, nil
}

// CreateNotice saves a draft. Saving never publishes.
func (s *NoticeService) CreateNotice(ctx context.Context, actor *models.User, in NoticeInput) (*NoticeView, error) {
	w, err := s.parseNotice(ctx, in)
	if err != nil {
		return nil, err
	}
	id, err := s.repo.CreateNotice(ctx, w, actor.ID)
	if err != nil {
		return nil, mapNoticeRepoError(err)
	}
	s.record(ctx, actor, models.ActivityNoticeCreated, "notice", id, "Drafted notice "+w.Title, map[string]any{"targets": len(w.Targets)})
	return s.Notice(ctx, id)
}

// UpdateNotice changes a draft and its audience.
func (s *NoticeService) UpdateNotice(ctx context.Context, actor *models.User, id uuid.UUID, in NoticeInput) (*NoticeView, error) {
	if in.Version < 1 {
		return nil, apperror.Validation(map[string]string{"version": "Reload the notice and try again."})
	}
	w, err := s.parseNotice(ctx, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateNotice(ctx, id, in.Version, w, actor.ID); err != nil {
		return nil, mapNoticeRepoError(err)
	}
	s.record(ctx, actor, models.ActivityNoticeUpdated, "notice", id, "Edited draft notice "+w.Title, map[string]any{"targets": len(w.Targets)})
	return s.Notice(ctx, id)
}

// DeleteNotice deletes a draft (never delivered, so nothing is lost).
func (s *NoticeService) DeleteNotice(ctx context.Context, actor *models.User, id uuid.UUID) (*models.SchoolNotice, error) {
	n, err := s.repo.DeleteNotice(ctx, id)
	if err != nil {
		return nil, mapNoticeRepoError(err)
	}
	s.record(ctx, actor, models.ActivityNoticeDeleted, "notice", id, "Deleted draft notice "+n.Title, nil)
	return n, nil
}

// AudiencePreview is who a notice would reach now: counts only.
type AudiencePreview struct {
	Notice   NoticeView                `json:"notice"`
	Audience *repository.AudienceCount `json:"audience"`
}

func specsOf(n *models.SchoolNotice) []repository.TargetSpec {
	out := []repository.TargetSpec{}
	for _, t := range n.Targets {
		spec := repository.TargetSpec{Type: t.Type, Role: t.Role, Students: t.IncludeStudents, Guardians: t.IncludeGuardians, Teachers: t.IncludeTeachers}
		if t.AcademicYear != nil {
			id := t.AcademicYear.ID
			spec.YearID = &id
		}
		if t.Class != nil {
			id := t.Class.ID
			spec.ClassID = &id
		}
		if t.Section != nil {
			id := t.Section.ID
			spec.SectionID = &id
		}
		if t.User != nil {
			id := t.User.ID
			spec.UserID = &id
		}
		out = append(out, spec)
	}
	return out
}

// PreviewAudience counts the accounts a notice's rules reach now (backend
// resolution; nobody's details are returned).
func (s *NoticeService) PreviewAudience(ctx context.Context, id uuid.UUID) (*AudiencePreview, error) {
	n, err := s.Notice(ctx, id)
	if err != nil {
		return nil, err
	}
	a, err := s.repo.Audience(ctx, specsOf(n.SchoolNotice))
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &AudiencePreview{Notice: *n, Audience: a}, nil
}

// PublishNoticeInput is the body of POST /notices/:id/publish. With a
// future publish_at the notice is scheduled; otherwise it is published now.
type PublishNoticeInput struct {
	PublishAt string `json:"publish_at"`
	Version   int    `json:"version"`
	// Confirm must be true: publishing is never a side effect.
	Confirm bool `json:"confirm"`
}

// PublishResult reports a publication or schedule.
type PublishResult struct {
	Notice    NoticeView `json:"notice"`
	Scheduled bool       `json:"scheduled"`
	Delivered int        `json:"delivered"`
}

// Publish publishes a draft now, or schedules it for a future time. It
// refuses when the rules reach nobody.
func (s *NoticeService) Publish(ctx context.Context, actor *models.User, id uuid.UUID, in PublishNoticeInput) (*PublishResult, error) {
	errs := validation.Errors{}
	at := s.parseTime(errs, "publish_at", in.PublishAt)
	if !in.Confirm {
		errs.Add("confirm", "Confirm that you want to publish this notice.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	n, err := s.Notice(ctx, id)
	if err != nil {
		return nil, err
	}
	if n.Status != models.NoticeDraft {
		return nil, apperror.Conflict("INVALID_STATUS_CHANGE", fmt.Sprintf("Only drafts can be published or scheduled; this notice is %s.", n.Status), nil)
	}
	if in.Version > 0 && in.Version != n.Version {
		return nil, mapNoticeRepoError(repository.ErrNoticeConflict)
	}
	if len(n.Targets) == 0 {
		return nil, apperror.Validation(map[string]string{"targets": "Choose who the notice is for before publishing."})
	}
	if at == nil {
		at = n.PublishAt
	}
	now := s.now()
	if n.ExpiresAt != nil && !n.ExpiresAt.After(now) {
		return nil, apperror.Validation(map[string]string{"expires_at": "The expiry has already passed. Change it before publishing."})
	}
	if at != nil && n.ExpiresAt != nil && !n.ExpiresAt.After(*at) {
		return nil, apperror.Validation(map[string]string{"publish_at": "The publication time must be before the expiry."})
	}
	aud, err := s.repo.Audience(ctx, specsOf(n.SchoolNotice))
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if aud.Total == 0 {
		return nil, &apperror.Error{Status: http.StatusUnprocessableEntity, Code: "NO_RECIPIENTS",
			Message: "These audience rules reach no active account. Change the audience before publishing."}
	}
	if at != nil && at.After(now.Add(time.Minute)) {
		if err := s.repo.Schedule(ctx, id, n.Version, *at, actor.ID); err != nil {
			return nil, mapNoticeRepoError(err)
		}
		s.record(ctx, actor, models.ActivityNoticeScheduled, "notice", id, fmt.Sprintf("Scheduled notice %s for %s", n.Title, at.In(s.loc).Format("2 Jan 2006 15:04")),
			map[string]any{"publish_at": at, "expected_recipients": aud.Total})
		v, err := s.Notice(ctx, id)
		if err != nil {
			return nil, err
		}
		return &PublishResult{Notice: *v, Scheduled: true}, nil
	}
	delivered, err := s.repo.Publish(ctx, id, models.NoticeDraft, now, &actor.ID)
	if err != nil {
		return nil, mapNoticeRepoError(err)
	}
	s.record(ctx, actor, models.ActivityNoticePublished, "notice", id, fmt.Sprintf("Published notice %s to %d account%s", n.Title, delivered, plural(delivered)),
		map[string]any{"recipients": delivered})
	v, err := s.Notice(ctx, id)
	if err != nil {
		return nil, err
	}
	return &PublishResult{Notice: *v, Delivered: delivered}, nil
}

// NoticeReasonInput carries a reason (cancellation).
type NoticeReasonInput struct {
	Reason string `json:"reason"`
}

// Cancel cancels a scheduled notice; nothing is delivered.
func (s *NoticeService) Cancel(ctx context.Context, actor *models.User, id uuid.UUID, in NoticeReasonInput) (*NoticeView, error) {
	reason := validation.NormalizeText(in.Reason)
	errs := validation.Errors{}
	validation.Text(errs, "reason", "Reason", reason, 300, true, true)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	if err := s.repo.Cancel(ctx, id, reason, actor.ID); err != nil {
		if errors.Is(err, repository.ErrNoticeWrongStatus) {
			return nil, apperror.Conflict("INVALID_STATUS_CHANGE", "Only scheduled notices can be cancelled.", nil)
		}
		return nil, mapNoticeRepoError(err)
	}
	v, err := s.Notice(ctx, id)
	if err != nil {
		return nil, err
	}
	s.record(ctx, actor, models.ActivityNoticeCancelled, "notice", id, "Cancelled scheduled notice "+v.Title, map[string]any{"reason": reason})
	return v, nil
}

// Archive takes a published notice off the notice boards. Deliveries and
// read history are kept.
func (s *NoticeService) Archive(ctx context.Context, actor *models.User, id uuid.UUID) (*NoticeView, error) {
	if err := s.repo.Archive(ctx, id, actor.ID); err != nil {
		if errors.Is(err, repository.ErrNoticeWrongStatus) {
			return nil, apperror.Conflict("INVALID_STATUS_CHANGE", "Only published notices can be archived.", nil)
		}
		return nil, mapNoticeRepoError(err)
	}
	v, err := s.Notice(ctx, id)
	if err != nil {
		return nil, err
	}
	s.record(ctx, actor, models.ActivityNoticeArchived, "notice", id, "Archived notice "+v.Title, nil)
	return v, nil
}

// ProcessDue publishes every scheduled notice whose time has come. It is
// idempotent: each notice is published once (its row is locked and its
// status checked), and each account is notified once (unique index). It
// returns how many notices were published.
func (s *NoticeService) ProcessDue(ctx context.Context) (int, error) {
	now := s.now()
	ids, err := s.repo.DueNotices(ctx, now, 50)
	if err != nil {
		return 0, err
	}
	done := 0
	for _, id := range ids {
		delivered, err := s.repo.Publish(ctx, id, models.NoticeScheduled, now, nil)
		if errors.Is(err, repository.ErrNoticeWrongStatus) || errors.Is(err, repository.ErrNoticeNotDue) {
			continue // published (or cancelled) by another request meanwhile
		}
		if err != nil {
			slog.Error("could not publish scheduled notice", "notice", id, "error", err)
			continue
		}
		done++
		s.record(ctx, nil, models.ActivityNoticePublished, "notice", id, fmt.Sprintf("Published scheduled notice to %d account%s", delivered, plural(delivered)),
			map[string]any{"recipients": delivered, "scheduled": true})
	}
	return done, nil
}

// processDue runs ProcessDue at most every 20 seconds per server (forced
// runs ignore the throttle). It runs before inboxes and notice lists are
// read, and on a timer (see RunScheduler), so a due notice is never shown
// early and appears promptly.
func (s *NoticeService) processDue(ctx context.Context, force bool) {
	s.mu.Lock()
	if !force && time.Since(s.lastDue) < 20*time.Second {
		s.mu.Unlock()
		return
	}
	s.lastDue = time.Now()
	s.mu.Unlock()
	if _, err := s.ProcessDue(ctx); err != nil {
		slog.Warn("processing due notices failed", "error", err)
	}
}

// RunScheduler publishes due notices every interval until ctx ends.
func (s *NoticeService) RunScheduler(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		s.processDue(ctx, true)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Stats counts notices and notifications.
func (s *NoticeService) Stats(ctx context.Context) (*models.NoticeStats, error) {
	s.processDue(ctx, false)
	st, err := s.repo.Stats(ctx)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return st, nil
}

// RecipientList is a page of a notice's recipients.
type RecipientList struct {
	Recipients            []models.NoticeRecipient
	Total, Page, PageSize int
}

// Recipients lists who a notice was delivered to (no contact details).
func (s *NoticeService) Recipients(ctx context.Context, id uuid.UUID, rawRead, rawRole, search string, page, size int) (*RecipientList, error) {
	if _, err := s.Notice(ctx, id); err != nil {
		return nil, err
	}
	errs := validation.Errors{}
	f := repository.RecipientFilter{Search: strings.TrimSpace(search)}
	switch strings.TrimSpace(rawRead) {
	case "":
	case "read", "true":
		v := true
		f.Read = &v
	case "unread", "false":
		v := false
		f.Read = &v
	default:
		errs.Add("read", "Choose read or unread.")
	}
	if raw := strings.TrimSpace(rawRole); raw != "" {
		r, ok := models.ParseRole(raw)
		if !ok {
			errs.Add("role", "Choose admin, teacher, student or guardian.")
		}
		f.Role = &r
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(page, size)
	list, total, err := s.repo.Recipients(ctx, id, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &RecipientList{Recipients: list, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// Delivery summarises a notice's in-app deliveries.
func (s *NoticeService) Delivery(ctx context.Context, id uuid.UUID) (*repository.DeliverySummary, error) {
	d, err := s.repo.Delivery(ctx, id)
	if err != nil {
		return nil, mapNoticeRepoError(err)
	}
	return d, nil
}

// History lists a notice's activity.
func (s *NoticeService) History(ctx context.Context, id uuid.UUID) ([]models.ActivityItem, error) {
	if _, err := s.Notice(ctx, id); err != nil {
		return nil, err
	}
	h, err := s.repo.History(ctx, id)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return h, nil
}

// NoticeSummary is the administrators' notice overview.
type NoticeSummary struct {
	Stats  *models.NoticeStats `json:"stats"`
	Recent []NoticeView        `json:"recent"`
}

// Summary is the overview: statistics and the latest published notices.
func (s *NoticeService) Summary(ctx context.Context) (*NoticeSummary, error) {
	st, err := s.Stats(ctx)
	if err != nil {
		return nil, err
	}
	recent, err := s.repo.RecentPublished(ctx, s.now(), 5)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := &NoticeSummary{Stats: st, Recent: []NoticeView{}}
	for i := range recent {
		out.Recent = append(out.Recent, s.view(&recent[i]))
	}
	return out, nil
}

// RecentForDashboard is the admin dashboard's "recent notices" section.
func (s *NoticeService) RecentForDashboard(ctx context.Context, limit int) ([]models.Notice, error) {
	recent, err := s.repo.RecentPublished(ctx, s.now(), limit)
	if err != nil {
		return nil, err
	}
	out := []models.Notice{}
	for _, n := range recent {
		aud := []string{}
		for _, t := range n.Targets {
			aud = append(aud, targetLabel(t))
		}
		out = append(out, models.Notice{ID: n.ID, Title: n.Title, Preview: previewText(n.Body, 140), Audience: strings.Join(aud, ", "), Status: string(n.Status),
			PublishedAt: *n.PublishedAt})
	}
	return out, nil
}

func previewText(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return strings.TrimSpace(string(r[:max-1])) + "…"
	}
	return s
}

func targetLabel(t models.NoticeTarget) string {
	who := func() string {
		parts := []string{}
		if t.IncludeStudents {
			parts = append(parts, "students")
		}
		if t.IncludeGuardians {
			parts = append(parts, "guardians")
		}
		if t.IncludeTeachers {
			parts = append(parts, "teachers")
		}
		return strings.Join(parts, " & ")
	}
	switch t.Type {
	case models.TargetAllUsers:
		return "Everyone"
	case models.TargetRole:
		return "All " + string(*t.Role) + "s"
	case models.TargetUser:
		return t.User.FullName
	case models.TargetAcademicYear:
		return who() + " of " + t.AcademicYear.Name
	case models.TargetClass:
		return who() + " of " + t.Class.Name
	case models.TargetSection:
		return who() + " of " + t.Class.Name + " – " + t.Section.Name
	}
	return string(t.Type)
}

// ---- a user's notices and inbox (always the signed-in account) ----

// UserNoticesInput filters a user's notices; History adds archived and
// expired ones.
type UserNoticesInput struct {
	History            bool
	CategoryID, Search string
	Page, PageSize     int
}

// UserNoticeList is a page of a user's notices.
type UserNoticeList struct {
	Notices               []repository.UserNotice
	Total, Page, PageSize int
}

// UserNotices lists the published notices delivered to the user (history
// adds archived and expired ones).
func (s *NoticeService) UserNotices(ctx context.Context, u *models.User, in UserNoticesInput) (*UserNoticeList, error) {
	s.processDue(ctx, false)
	errs := validation.Errors{}
	f := repository.UserNoticeFilter{History: in.History, CategoryID: optionalID(errs, "category_id", in.CategoryID), Search: strings.TrimSpace(in.Search)}
	if len([]rune(f.Search)) > maxSearchLength {
		errs.Add("search", "Search must be at most 100 characters.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, err := s.repo.UserNotices(ctx, u.ID, s.now(), f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &UserNoticeList{Notices: list, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

// RecentNotices is a short list of the user's active notices (dashboards).
func (s *NoticeService) RecentNotices(ctx context.Context, u *models.User, limit int) models.Section[[]repository.UserNotice] {
	l, err := s.UserNotices(ctx, u, UserNoticesInput{Page: 1, PageSize: limit})
	if err != nil {
		return models.Available([]repository.UserNotice{})
	}
	return models.Available(l.Notices)
}

// UserNotice is one notice delivered to the user; any other is not found.
func (s *NoticeService) UserNotice(ctx context.Context, u *models.User, rawID string) (*repository.UserNotice, error) {
	s.processDue(ctx, false)
	id, err := uuid.Parse(strings.TrimSpace(rawID))
	if err != nil {
		return nil, errNoticeNotFound
	}
	n, err := s.repo.UserNotice(ctx, u.ID, id, s.now())
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errNoticeNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return n, nil
}

// ListNotificationsInput filters the inbox.
type ListNotificationsInput struct {
	Status, Type, From, To string
	Page, PageSize         int
}

// NotificationList is a page of the inbox.
type NotificationList struct {
	Notifications         []models.Notification
	Total, Page, PageSize int
	Unread                int
}

// Notifications lists the signed-in user's own notifications.
func (s *NoticeService) Notifications(ctx context.Context, u *models.User, in ListNotificationsInput) (*NotificationList, error) {
	s.processDue(ctx, false)
	errs := validation.Errors{}
	f := repository.NotificationFilter{From: s.dayBound(errs, "from", in.From, false), To: s.dayBound(errs, "to", in.To, true)}
	switch strings.TrimSpace(in.Status) {
	case "", "all":
	case "read":
		v := true
		f.Read = &v
	case "unread":
		v := false
		f.Read = &v
	default:
		errs.Add("status", "Choose all, read or unread.")
	}
	if raw := strings.TrimSpace(in.Type); raw != "" {
		t := models.NotificationType(raw)
		if !t.IsValid() {
			errs.Add("type", "Choose a valid notification type.")
		}
		f.Type = &t
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, err := s.repo.Notifications(ctx, u.ID, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	unread, err := s.repo.UnreadCount(ctx, u.ID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &NotificationList{Notifications: list, Total: total, Page: f.Page, PageSize: f.PageSize, Unread: unread}, nil
}

// UnreadCount counts the user's unread notifications.
func (s *NoticeService) UnreadCount(ctx context.Context, u *models.User) (int, error) {
	s.processDue(ctx, false)
	n, err := s.repo.UnreadCount(ctx, u.ID)
	if err != nil {
		return 0, apperror.Internal(err)
	}
	return n, nil
}

func (s *NoticeService) ownID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, errNotificationNF
	}
	return id, nil
}

// Notification reads one of the user's own notifications.
func (s *NoticeService) Notification(ctx context.Context, u *models.User, raw string) (*models.Notification, error) {
	id, err := s.ownID(raw)
	if err != nil {
		return nil, err
	}
	n, err := s.repo.Notification(ctx, u.ID, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errNotificationNF
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return n, nil
}

// SetRead marks one of the user's own notifications read or unread.
// Another user's notification is "not found".
func (s *NoticeService) SetRead(ctx context.Context, u *models.User, raw string, read bool) (*models.Notification, error) {
	id, err := s.ownID(raw)
	if err != nil {
		return nil, err
	}
	n, err := s.repo.SetRead(ctx, u.ID, id, read)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errNotificationNF
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return n, nil
}

// MarkAllRead marks all the user's notifications read.
func (s *NoticeService) MarkAllRead(ctx context.Context, u *models.User) (int, error) {
	n, err := s.repo.MarkAllRead(ctx, u.ID)
	if err != nil {
		return 0, apperror.Internal(err)
	}
	return n, nil
}

// ---- system events ----

// Notify implements EventNotifier: in-app notifications for an event,
// once per account and event key. Failures are logged; the event's own
// operation has already succeeded and is not undone.
func (s *NoticeService) Notify(ctx context.Context, targets []repository.TargetSpec, n repository.EventNotification) {
	if n.Priority == "" {
		n.Priority = models.PriorityNormal
	}
	if _, err := s.repo.NotifyEvent(ctx, targets, n); err != nil {
		slog.Error("could not create event notifications", "event", n.EventKey, "error", err)
	}
}

// noticeBoard gives a portal its notices through the notice service.
type noticeBoard struct{ notices *NoticeService }

// SetNotices connects the portal to the notice service (Feature 19).
func (b *noticeBoard) SetNotices(n *NoticeService) { b.notices = n }

func (b *noticeBoard) recentNotices(ctx context.Context, u *models.User) models.Section[[]repository.UserNotice] {
	if b.notices == nil {
		return models.Unavailable[[]repository.UserNotice](models.ModuleNotices)
	}
	return b.notices.RecentNotices(ctx, u, 5)
}

func (b *noticeBoard) board(ctx context.Context, u *models.User, in UserNoticesInput) (*UserNoticeList, error) {
	if b.notices == nil {
		return &UserNoticeList{Notices: []repository.UserNotice{}, Page: 1, PageSize: DefaultPageSize}, nil
	}
	return b.notices.UserNotices(ctx, u, in)
}
