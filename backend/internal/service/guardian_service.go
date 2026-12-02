package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// GuardianService is the guardian portal (Feature 16) and the
// administrators' guardian–student linking.
//
// Security model: the guardian is always the authenticated user (never an
// id from the request). Every request about a student first loads the
// guardian's ACTIVE link to that student (child); without one the student
// is "not found", so a guardian can't even learn whether an id exists.
// Records addressed by their own id (invoices, payments, receipts,
// results, examinations) are then checked to belong to that student.
// Everything is read-only and reuses the existing modules' services.
type GuardianService struct {
	repo        repository.GuardianRepository
	students    *StudentService
	enrollments *EnrollmentService
	attendance  *AttendanceService
	exams       *ExaminationService
	results     *ResultService
	routines    *RoutineService
	finance     *FinanceService
	users       *UserService
	activity    repository.ActivityRepository
	rec         *portalRecords
	noticeBoard
}

// GuardianDeps are the services the portal reads from.
type GuardianDeps struct {
	Students    *StudentService
	Enrollments *EnrollmentService
	Attendance  *AttendanceService
	Exams       *ExaminationService
	Results     *ResultService
	Routines    *RoutineService
	Finance     *FinanceService
	Users       *UserService
}

// NewGuardianService creates the service.
func NewGuardianService(repo repository.GuardianRepository, d GuardianDeps, activity repository.ActivityRepository, loc *time.Location) *GuardianService {
	if loc == nil {
		loc = time.UTC
	}
	return &GuardianService{repo: repo, students: d.Students, enrollments: d.Enrollments, attendance: d.Attendance, exams: d.Exams, results: d.Results,
		routines: d.Routines, finance: d.Finance, users: d.Users, activity: activity, rec: d.records(loc)}
}

// records is the shared read-only reader over these services.
func (d GuardianDeps) records(loc *time.Location) *portalRecords {
	return &portalRecords{students: d.Students, enrollments: d.Enrollments, attendance: d.Attendance, exams: d.Exams, resultSvc: d.Results,
		routines: d.Routines, finance: d.Finance, loc: loc, now: time.Now}
}

func (s *GuardianService) record(ctx context.Context, actor *models.User, action string, id uuid.UUID, summary string, meta map[string]any) {
	if s.activity == nil {
		return
	}
	if len(summary) > 255 {
		summary = summary[:252] + "..."
	}
	if err := s.activity.Record(ctx, models.ActivityEntry{ActorID: &actor.ID, Action: action, EntityType: "guardian_link", EntityID: &id, Summary: summary, Metadata: meta}); err != nil {
		slog.Warn("could not record activity", "action", action, "error", err)
	}
}

var errChildNotFound = &apperror.Error{Status: http.StatusNotFound, Code: "CHILD_NOT_FOUND", Message: "This student isn't linked to your account."}

// child authorises the guardian for one student: the active link or 404.
func (s *GuardianService) child(ctx context.Context, guardian *models.User, rawStudentID string) (*models.GuardianLink, error) {
	if guardian == nil || guardian.Role != models.RoleGuardian {
		return nil, apperror.Forbidden("Only guardian accounts can use the guardian portal.")
	}
	id, err := uuid.Parse(strings.TrimSpace(rawStudentID))
	if err != nil {
		return nil, errChildNotFound
	}
	link, err := s.repo.ActiveLink(ctx, guardian.ID, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errChildNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return link, nil
}

// ---- views (only what a guardian needs) ----

func (s *GuardianService) childView(ctx context.Context, l *models.GuardianLink) (*models.Child, []models.Enrollment, *models.Student, error) {
	st, err := s.students.Get(ctx, l.Student.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	hist, err := s.enrollments.History(ctx, l.Student.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	return &models.Child{ID: st.ID, AdmissionNumber: st.AdmissionNumber, FullName: st.FullName, Status: st.Status,
		PhotoURL: models.ChildPhotoURL(st.ID, st.PhotoUpdatedAt), Relationship: l.Relationship, IsPrimary: l.IsPrimary,
		Enrollment: latestEnrollment(hist)}, hist, st, nil
}

// ---- children ----

// Children lists the signed-in guardian's linked children.
func (s *GuardianService) Children(ctx context.Context, guardian *models.User) ([]models.Child, error) {
	links, err := s.repo.ActiveLinks(ctx, guardian.ID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := make([]models.Child, 0, len(links))
	for i := range links {
		c, _, _, err := s.childView(ctx, &links[i])
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, nil
}

// ChildProfile is a linked child's read-only profile.
func (s *GuardianService) ChildProfile(ctx context.Context, guardian *models.User, rawID string) (*models.ChildProfile, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	c, hist, st, err := s.childView(ctx, l)
	if err != nil {
		return nil, err
	}
	p := &models.ChildProfile{Child: *c, DateOfBirth: st.DateOfBirth.Format(models.DateLayout), Gender: st.Gender, BloodGroup: st.BloodGroup,
		Phone: st.Phone, Email: st.Email, Address: st.Address, AdmissionDate: st.AdmissionDate.Format(models.DateLayout), LinkedAt: l.LinkedAt,
		Enrollments: make([]models.ChildEnrollment, 0, len(hist))}
	for _, e := range hist {
		p.Enrollments = append(p.Enrollments, childEnrollment(e))
	}
	return p, nil
}

// ChildPhoto is a linked child's photo.
func (s *GuardianService) ChildPhoto(ctx context.Context, guardian *models.User, rawID string) (*models.Photo, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.students.Photo(ctx, l.Student.ID)
}

// ---- records: every method authorises the child first, then reads
// through the shared portal reader (portal_records.go) ----

// AttendanceSummary is a child's attendance summary (default: current year).
func (s *GuardianService) AttendanceSummary(ctx context.Context, guardian *models.User, rawID, rawYear string) (*GuardianAttendanceSummary, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.attendanceSummary(ctx, l.Student.ID, rawYear)
}

// Attendance lists a child's attendance records (year, date range, status).
func (s *GuardianService) Attendance(ctx context.Context, guardian *models.User, rawID string, in ListAttendanceInput) (*GuardianAttendanceList, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.attendanceRecords(ctx, l.Student.ID, in)
}

// Examinations lists the (non-draft) examinations of a child's classes.
func (s *GuardianService) Examinations(ctx context.Context, guardian *models.User, rawID string, in ListExamsInput) (*GuardianExamList, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.examinations(ctx, l.Student.ID, in)
}

// ExamTimetable is one examination's timetable for the child's class.
func (s *GuardianService) ExamTimetable(ctx context.Context, guardian *models.User, rawID, rawExam string) (*GuardianTimetable, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.examTimetable(ctx, l.Student.ID, rawExam)
}

// Results lists a child's PUBLISHED results, newest examination first.
func (s *GuardianService) Results(ctx context.Context, guardian *models.User, rawID, rawYear string) ([]GuardianResult, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.publishedResults(ctx, l.Student.ID, ResultFilter{AcademicYearID: rawYear})
}

// Result is one published result with subject-wise details. A result of
// another student, or one not published, is not found.
func (s *GuardianService) Result(ctx context.Context, guardian *models.User, rawID, rawResult string) (*GuardianResult, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.result(ctx, l.Student.ID, rawResult)
}

// ReportCard is a child's published report card for an examination.
func (s *GuardianService) ReportCard(ctx context.Context, guardian *models.User, rawID, rawExam string) (*GuardianResult, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	errs := validation.Errors{}
	examID := parseRequiredID(errs, "examination_id", rawExam, "Choose an examination.")
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	return s.rec.reportCard(ctx, l.Student.ID, examID)
}

// Routine is the published routine of the child's current section; with a
// day (0–6, or "today") only that day's periods.
func (s *GuardianService) Routine(ctx context.Context, guardian *models.User, rawID, rawDay string) (*GuardianRoutine, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.routine(ctx, l.Student.ID, rawDay)
}

// FeeSummary is a child's fee summary (all academic years).
func (s *GuardianService) FeeSummary(ctx context.Context, guardian *models.User, rawID string) (*GuardianFeeSummary, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.feeSummary(ctx, l.Student.ID)
}

// Invoices lists a child's invoices.
func (s *GuardianService) Invoices(ctx context.Context, guardian *models.User, rawID string, in ListInvoicesInput) (*InvoiceList, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.invoices(ctx, l.Student.ID, in)
}

// Invoice is one of the child's invoices; another student's is not found.
func (s *GuardianService) Invoice(ctx context.Context, guardian *models.User, rawID, rawInvoice string) (*InvoiceDetail, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.invoice(ctx, l.Student.ID, rawInvoice)
}

// Payments lists a child's payments.
func (s *GuardianService) Payments(ctx context.Context, guardian *models.User, rawID string, in ListPaymentsInput) (*PaymentList, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.payments(ctx, l.Student.ID, in)
}

// Receipt is a receipt of the child's payment, by payment id or receipt
// number; another student's receipt is not found.
func (s *GuardianService) Receipt(ctx context.Context, guardian *models.User, rawID, rawReceipt string) (*Receipt, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.receipt(ctx, l.Student.ID, rawReceipt)
}

// FeeLedger is a child's fee ledger with running balance.
func (s *GuardianService) FeeLedger(ctx context.Context, guardian *models.User, rawID, rawYear, rawFrom, rawTo string) (*StudentLedger, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.rec.feeLedger(ctx, l.Student.ID, rawYear, rawFrom, rawTo)
}

// ---- dashboard ----

// ChildOverview is the dashboard of one child.
type ChildOverview struct {
	Child         models.Child               `json:"child"`
	Attendance    *GuardianAttendanceSummary `json:"attendance"`
	UpcomingExams []UpcomingExam             `json:"upcoming_exams"`
	LatestResult  *GuardianResult            `json:"latest_result"`
	Fees          *GuardianFeeSummary        `json:"fees"`
	TodayRoutine  *GuardianRoutine           `json:"today_routine"`
}

// Overview aggregates one child's dashboard from real records.
func (s *GuardianService) Overview(ctx context.Context, guardian *models.User, rawID string) (*ChildOverview, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	c, hist, _, err := s.childView(ctx, l)
	if err != nil {
		return nil, err
	}
	id := l.Student.ID
	out := &ChildOverview{Child: *c}
	if out.Attendance, err = s.rec.attendanceSummary(ctx, id, ""); err != nil {
		return nil, err
	}
	if out.UpcomingExams, err = s.rec.upcomingExams(ctx, hist, 5); err != nil {
		return nil, err
	}
	results, err := s.rec.publishedResults(ctx, id, ResultFilter{})
	if err != nil {
		return nil, err
	}
	if len(results) > 0 {
		out.LatestResult = &results[0]
	}
	if out.Fees, err = s.rec.feeSummary(ctx, id); err != nil {
		return nil, err
	}
	if rt, err := s.rec.routine(ctx, id, "today"); err == nil {
		out.TodayRoutine = rt
	}
	return out, nil
}

// GuardianDashboard is the portal's home: the guardian and their children.
type GuardianDashboard struct {
	Guardian models.UserDTO `json:"guardian"`
	Children []models.Child `json:"children"`
	Today    string         `json:"today"`
	// Notices (Feature 19) aren't available yet; the portal says so.
	Notices models.Section[[]repository.UserNotice] `json:"notices"`
}

// Dashboard is the guardian's home page data.
func (s *GuardianService) Dashboard(ctx context.Context, guardian *models.User) (*GuardianDashboard, error) {
	children, err := s.Children(ctx, guardian)
	if err != nil {
		return nil, err
	}
	return &GuardianDashboard{Guardian: guardian.ToDTO(), Children: children, Today: s.rec.today().Format(models.DateLayout),
		Notices: s.recentNotices(ctx, guardian)}, nil
}

// ---- guardian profile ----

// GuardianProfile is the signed-in guardian's account with their links.
type GuardianProfile struct {
	models.UserDTO
	Children []GuardianProfileChild `json:"children"`
}

// GuardianProfileChild is one child on the guardian's profile.
type GuardianProfileChild struct {
	StudentID       uuid.UUID                   `json:"student_id"`
	FullName        string                      `json:"full_name"`
	AdmissionNumber string                      `json:"admission_number"`
	Relationship    models.GuardianRelationship `json:"relationship"`
	IsPrimary       bool                        `json:"is_primary"`
	LinkedAt        time.Time                   `json:"linked_at"`
}

// Profile is the guardian's own profile with linked children.
func (s *GuardianService) Profile(ctx context.Context, guardian *models.User) (*GuardianProfile, error) {
	links, err := s.repo.ActiveLinks(ctx, guardian.ID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := &GuardianProfile{UserDTO: guardian.ToDTO(), Children: make([]GuardianProfileChild, 0, len(links))}
	for _, l := range links {
		out.Children = append(out.Children, GuardianProfileChild{StudentID: l.Student.ID, FullName: l.Student.FullName, AdmissionNumber: l.Student.AdmissionNumber,
			Relationship: l.Relationship, IsPrimary: l.IsPrimary, LinkedAt: l.LinkedAt})
	}
	return out, nil
}

// UpdateProfile changes the guardian's own name and phone through the
// existing profile rules (Feature 01). Nothing else can be changed.
func (s *GuardianService) UpdateProfile(ctx context.Context, guardian *models.User, in UpdateProfileInput) (*GuardianProfile, error) {
	u, err := s.users.UpdateProfile(ctx, guardian, in)
	if err != nil {
		return nil, err
	}
	return s.Profile(ctx, u)
}

// ---- administrators: guardian–student links ----

// ListGuardianLinksInput filters links.
type ListGuardianLinksInput struct {
	GuardianUserID, StudentID, Status, Search string
	Page, PageSize                            int
}

// GuardianLinkList is a page of links.
type GuardianLinkList struct {
	Links                 []models.GuardianLink
	Total, Page, PageSize int
}

// Links lists guardian–student links (history included).
func (s *GuardianService) Links(ctx context.Context, in ListGuardianLinksInput) (*GuardianLinkList, error) {
	errs := validation.Errors{}
	f := repository.GuardianLinkFilter{GuardianUserID: optionalID(errs, "guardian_user_id", in.GuardianUserID), StudentID: optionalID(errs, "student_id", in.StudentID),
		Search: strings.TrimSpace(in.Search)}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st, ok := models.ParseStatus(raw)
		if !ok {
			errs.Add("status", "Choose active or inactive.")
		}
		f.Status = &st
	}
	if len([]rune(f.Search)) > maxSearchLength {
		errs.Add("search", "Search must be at most 100 characters.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	f.Page, f.PageSize = normalizePaging(in.Page, in.PageSize)
	list, total, err := s.repo.Links(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &GuardianLinkList{Links: list, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

var errLinkNotFound = apperror.NotFound("Guardian link not found.")

// Link reads one link.
func (s *GuardianService) Link(ctx context.Context, id uuid.UUID) (*models.GuardianLink, error) {
	l, err := s.repo.Link(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errLinkNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return l, nil
}

// CreateGuardianLinkInput is the body of POST /admin/guardian-relationships.
type CreateGuardianLinkInput struct {
	GuardianUserID   string `json:"guardian_user_id"`
	StudentID        string `json:"student_id"`
	Relationship     string `json:"relationship"`
	RelationshipNote string `json:"relationship_note"`
	IsPrimary        bool   `json:"is_primary"`
	// Verified confirms the administrator checked the relationship;
	// VerificationNote records how (e.g. "Birth certificate checked").
	Verified         bool   `json:"verified"`
	VerificationNote string `json:"verification_note"`
}

// UpdateGuardianLinkInput is the body of PATCH /admin/guardian-relationships/:id.
type UpdateGuardianLinkInput struct {
	Relationship     string `json:"relationship"`
	RelationshipNote string `json:"relationship_note"`
	IsPrimary        bool   `json:"is_primary"`
	Version          int    `json:"version"`
}

// GuardianLinkStatusInput is the body of PATCH /admin/guardian-relationships/:id/status.
type GuardianLinkStatusInput struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func parseRelationship(errs validation.Errors, rawRel, rawNote string) (models.GuardianRelationship, *string) {
	rel, ok := models.ParseGuardianRelationship(rawRel)
	if !ok {
		errs.Add("relationship", "Choose father, mother, legal_guardian or other.")
	}
	note := optional(validation.NormalizeName(rawNote))
	if note != nil {
		validation.Text(errs, "relationship_note", "Relationship details", *note, 60, false, false)
	}
	if ok && rel == models.RelationOther && note == nil {
		errs.Add("relationship_note", "Describe the relationship (for example: grandfather, uncle).")
	}
	return rel, note
}

func mapGuardianRepoError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repository.ErrNotFound):
		return errLinkNotFound
	case errors.Is(err, repository.ErrGuardianAlreadyLinked):
		return apperror.Conflict("GUARDIAN_ALREADY_LINKED", "This guardian is already linked to this student.", nil)
	case errors.Is(err, repository.ErrPrimaryGuardianExists):
		return apperror.Conflict("PRIMARY_GUARDIAN_EXISTS", "This student already has a primary guardian. Try again.", nil)
	case errors.Is(err, repository.ErrNotGuardianAccount):
		return apperror.Validation(map[string]string{"guardian_user_id": "Choose an active account with the guardian role."})
	case errors.Is(err, repository.ErrGuardianLinkInactive):
		return apperror.Conflict("GUARDIAN_LINK_INACTIVE", "This link was deactivated and is kept as history. Create a new link instead.", nil)
	case errors.Is(err, repository.ErrGuardianLinkConflict):
		return apperror.Conflict("VERSION_CONFLICT", "This link was changed by someone else. Reload and try again.", nil)
	}
	return apperror.Internal(err)
}

// CreateLink links a guardian account to a student after the
// administrator confirms the relationship was verified. Accounts are never
// linked automatically by matching names or phone numbers.
func (s *GuardianService) CreateLink(ctx context.Context, actor *models.User, in CreateGuardianLinkInput) (*models.GuardianLink, error) {
	errs := validation.Errors{}
	guardianID := parseRequiredID(errs, "guardian_user_id", in.GuardianUserID, "Choose the guardian account.")
	studentID := parseRequiredID(errs, "student_id", in.StudentID, "Choose the student.")
	rel, note := parseRelationship(errs, in.Relationship, in.RelationshipNote)
	verification := validation.NormalizeText(in.VerificationNote)
	if !in.Verified {
		errs.Add("verified", "Confirm that you verified this guardian's relationship to the student.")
	}
	validation.Text(errs, "verification_note", "How it was verified", verification, 300, true, true)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	if _, err := s.students.Get(ctx, studentID); err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return nil, apperror.Validation(map[string]string{"student_id": "That student doesn't exist."})
		}
		return nil, err
	}
	id, err := s.repo.CreateLink(ctx, repository.NewGuardianLink{GuardianUserID: guardianID, StudentID: studentID, Relationship: rel, RelationshipNote: note,
		IsPrimary: in.IsPrimary, VerificationNote: verification, ActorID: actor.ID})
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperror.Validation(map[string]string{"student_id": "That student doesn't exist."})
	}
	if err != nil {
		return nil, mapGuardianRepoError(err)
	}
	l, err := s.Link(ctx, id)
	if err != nil {
		return nil, err
	}
	s.record(ctx, actor, models.ActivityGuardianLinked, id, fmt.Sprintf("Linked guardian %s to %s (%s) as %s", l.Guardian.FullName, l.Student.FullName,
		l.Student.AdmissionNumber, strings.ToLower(rel.Label())), map[string]any{"guardian_user_id": guardianID, "student_id": studentID, "primary": in.IsPrimary})
	return l, nil
}

// UpdateLink changes an active link's relationship or primary flag.
func (s *GuardianService) UpdateLink(ctx context.Context, actor *models.User, id uuid.UUID, in UpdateGuardianLinkInput) (*models.GuardianLink, error) {
	errs := validation.Errors{}
	rel, note := parseRelationship(errs, in.Relationship, in.RelationshipNote)
	if in.Version < 1 {
		errs.Add("version", "Reload the link and try again.")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	if err := s.repo.UpdateLink(ctx, id, repository.GuardianLinkChange{Relationship: rel, RelationshipNote: note, IsPrimary: in.IsPrimary, Version: in.Version}, actor.ID); err != nil {
		return nil, mapGuardianRepoError(err)
	}
	l, err := s.Link(ctx, id)
	if err != nil {
		return nil, err
	}
	s.record(ctx, actor, models.ActivityGuardianLinkUpdated, id, fmt.Sprintf("Updated the link of %s to %s", l.Guardian.FullName, l.Student.FullName),
		map[string]any{"relationship": rel, "primary": in.IsPrimary})
	return l, nil
}

// SetLinkStatus deactivates a link (with a reason); access ends at once.
// Links are never reactivated: a new, verified link is created instead.
func (s *GuardianService) SetLinkStatus(ctx context.Context, actor *models.User, id uuid.UUID, in GuardianLinkStatusInput) (*models.GuardianLink, error) {
	errs := validation.Errors{}
	st, ok := models.ParseStatus(in.Status)
	switch {
	case !ok:
		errs.Add("status", "Choose inactive.")
	case st == models.StatusActive:
		errs.Add("status", "Deactivated links stay as history. Create a new, verified link to grant access again.")
	}
	reason := validation.NormalizeText(in.Reason)
	validation.Text(errs, "reason", "Reason", reason, 300, true, true)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	if err := s.repo.DeactivateLink(ctx, id, reason, actor.ID); err != nil {
		return nil, mapGuardianRepoError(err)
	}
	l, err := s.Link(ctx, id)
	if err != nil {
		return nil, err
	}
	s.record(ctx, actor, models.ActivityGuardianUnlinked, id, fmt.Sprintf("Removed %s's access to %s (%s)", l.Guardian.FullName, l.Student.FullName, l.Student.AdmissionNumber),
		map[string]any{"reason": reason})
	return l, nil
}

// Notices is the guardian's notice board: notices delivered to their own
// account (including those for their linked children's classes).
func (s *GuardianService) Notices(ctx context.Context, guardian *models.User, in UserNoticesInput) (*UserNoticeList, error) {
	if guardian == nil || guardian.Role != models.RoleGuardian {
		return nil, apperror.Forbidden("Only guardian accounts can use the guardian portal.")
	}
	return s.board(ctx, guardian, in)
}
