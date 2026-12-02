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

// StudentPortalService is the student portal (Feature 17) and the
// administrators' linking of student records to student accounts.
//
// Security model: the student is always the authenticated user. Every
// request resolves the student record linked to THAT account in the
// database (never a student id from the request); an account with no
// linked record, or a record marked inactive, gets nothing. Records
// addressed by their own id (invoices, payments, receipts, results,
// examinations) are checked by the shared portal reader to belong to that
// student. Everything except the student's own contact details, photo and
// account phone/password is read-only, and it reuses the existing modules.
type StudentPortalService struct {
	repo     repository.StudentPortalRepository
	students *StudentService
	users    *UserService
	activity repository.ActivityRepository
	rec      *portalRecords
}

// PortalDeps are the services the portals read from.
type PortalDeps = GuardianDeps

// NewStudentPortalService creates the service.
func NewStudentPortalService(repo repository.StudentPortalRepository, d PortalDeps, activity repository.ActivityRepository, loc *time.Location) *StudentPortalService {
	if loc == nil {
		loc = time.UTC
	}
	return &StudentPortalService{repo: repo, students: d.Students, users: d.Users, activity: activity, rec: d.records(loc)}
}

func (s *StudentPortalService) record(ctx context.Context, actor *models.User, action string, studentID uuid.UUID, summary string, meta map[string]any) {
	if s.activity == nil {
		return
	}
	if len(summary) > 255 {
		summary = summary[:252] + "..."
	}
	if err := s.activity.Record(ctx, models.ActivityEntry{ActorID: &actor.ID, Action: action, EntityType: "student", EntityID: &studentID, Summary: summary, Metadata: meta}); err != nil {
		slog.Warn("could not record activity", "action", action, "error", err)
	}
}

var (
	errNoStudentRecord = &apperror.Error{Status: http.StatusForbidden, Code: "STUDENT_RECORD_NOT_LINKED",
		Message: "Your account isn't linked to a student record yet. Please contact the school office."}
	errStudentRecordInactive = &apperror.Error{Status: http.StatusForbidden, Code: "STUDENT_RECORD_INACTIVE",
		Message: "Your student record is inactive. Please contact the school office."}
)

// me resolves the signed-in student's own record — from the account,
// never from the request — or refuses.
func (s *StudentPortalService) me(ctx context.Context, u *models.User) (uuid.UUID, error) {
	if u == nil || u.Role != models.RoleStudent || u.Status != models.StatusActive {
		return uuid.Nil, apperror.Forbidden("Only student accounts can use the student portal.")
	}
	ref, err := s.repo.StudentForAccount(ctx, u.ID)
	if errors.Is(err, repository.ErrNotFound) {
		return uuid.Nil, errNoStudentRecord
	}
	if err != nil {
		return uuid.Nil, apperror.Internal(err)
	}
	if ref.Status != models.StatusActive {
		return uuid.Nil, errStudentRecordInactive
	}
	return ref.ID, nil
}

// ---- profile and academics ----

// StudentGuardianInfo is the guardian recorded on the student's own record.
type StudentGuardianInfo struct {
	Name     string  `json:"name"`
	Relation *string `json:"relation"`
	Phone    string  `json:"phone"`
}

// StudentHeader is who the signed-in student is, for headers and cards.
type StudentHeader struct {
	ID              uuid.UUID               `json:"id"`
	AdmissionNumber string                  `json:"admission_number"`
	FullName        string                  `json:"full_name"`
	Status          models.Status           `json:"status"`
	PhotoURL        *string                 `json:"photo_url"` // the student-portal photo endpoint
	Enrollment      *models.ChildEnrollment `json:"enrollment"`
}

// StudentProfile is the student's own record as they may see it.
type StudentProfile struct {
	StudentHeader
	DateOfBirth   string              `json:"date_of_birth"`
	Gender        models.Gender       `json:"gender"`
	BloodGroup    *string             `json:"blood_group"`
	Phone         *string             `json:"phone"`
	Email         *string             `json:"email"`
	Address       string              `json:"address"`
	AdmissionDate string              `json:"admission_date"`
	FatherName    *string             `json:"father_name"`
	MotherName    *string             `json:"mother_name"`
	Guardian      StudentGuardianInfo `json:"guardian"`
	// Editable lists what the student may change themselves.
	Editable []string `json:"editable_fields"`
}

var studentEditable = []string{"phone", "email", "address", "photo"}

func (s *StudentPortalService) load(ctx context.Context, id uuid.UUID) (*models.Student, []models.Enrollment, *StudentHeader, error) {
	st, err := s.students.Get(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	hist, err := s.rec.history(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	return st, hist, &StudentHeader{ID: st.ID, AdmissionNumber: st.AdmissionNumber, FullName: st.FullName, Status: st.Status,
		PhotoURL: models.MyPhotoURL(st.PhotoUpdatedAt), Enrollment: latestEnrollment(hist)}, nil
}

func studentProfile(st *models.Student, h *StudentHeader) *StudentProfile {
	return &StudentProfile{StudentHeader: *h, DateOfBirth: st.DateOfBirth.Format(models.DateLayout), Gender: st.Gender, BloodGroup: st.BloodGroup,
		Phone: st.Phone, Email: st.Email, Address: st.Address, AdmissionDate: st.AdmissionDate.Format(models.DateLayout),
		FatherName: st.FatherName, MotherName: st.MotherName,
		Guardian: StudentGuardianInfo{Name: st.GuardianName, Relation: st.GuardianRelation, Phone: st.GuardianPhone}, Editable: studentEditable}
}

// Profile is the signed-in student's own record.
func (s *StudentPortalService) Profile(ctx context.Context, u *models.User) (*StudentProfile, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	st, _, h, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	return studentProfile(st, h), nil
}

// StudentContactInput is the body of PUT /student/profile. Only these
// fields exist: unknown fields (name, class, roll, …) are rejected by the
// strict JSON decoder, and omitted fields stay unchanged.
type StudentContactInput struct {
	Phone   *string `json:"phone"`
	Email   *string `json:"email"`
	Address *string `json:"address"`
}

// UpdateProfile changes the student's own phone, email and address. Their
// name, student ID, dates, class, section, roll and status are official
// records that only the school office can correct.
func (s *StudentPortalService) UpdateProfile(ctx context.Context, u *models.User, in StudentContactInput) (*StudentProfile, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	st, err := s.students.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	c := repository.StudentContact{Phone: st.Phone, Email: st.Email, Address: st.Address}
	errs := validation.Errors{}
	changed := []string{}
	if in.Phone != nil {
		c.Phone = optional(strings.TrimSpace(*in.Phone))
		if c.Phone != nil {
			validation.Phone(errs, "phone", *c.Phone)
		}
		changed = append(changed, "phone")
	}
	if in.Email != nil {
		c.Email = optional(validation.NormalizeEmail(*in.Email))
		if c.Email != nil {
			validation.Email(errs, "email", *c.Email)
		}
		changed = append(changed, "email")
	}
	if in.Address != nil {
		c.Address = validation.NormalizeText(*in.Address)
		validation.Text(errs, "address", "Address", c.Address, studentAddressMax, true, true)
		changed = append(changed, "address")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	if len(changed) > 0 {
		if err := s.repo.UpdateContact(ctx, id, c, u.ID); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return nil, errStudentNotFound
			}
			return nil, apperror.Internal(err)
		}
		s.record(ctx, u, models.ActivityStudentContactUpdated, id, fmt.Sprintf("%s updated their contact details", st.FullName),
			map[string]any{"fields": changed})
	}
	return s.Profile(ctx, u)
}

// Photo is the student's own photo.
func (s *StudentPortalService) Photo(ctx context.Context, u *models.User) (*models.Photo, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.students.Photo(ctx, id)
}

// SetPhoto replaces the student's own photo (validated by Feature 03).
func (s *StudentPortalService) SetPhoto(ctx context.Context, u *models.User, data []byte) (*StudentProfile, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	if _, err := s.students.SetPhoto(ctx, u, id, data); err != nil {
		return nil, err
	}
	return s.Profile(ctx, u)
}

// RemovePhoto removes the student's own photo.
func (s *StudentPortalService) RemovePhoto(ctx context.Context, u *models.User) (*StudentProfile, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	if _, err := s.students.RemovePhoto(ctx, u, id); err != nil {
		return nil, err
	}
	return s.Profile(ctx, u)
}

// StudentAcademics is the student's current and past enrollments.
type StudentAcademics struct {
	Student       StudentHeader            `json:"student"`
	AdmissionDate string                   `json:"admission_date"`
	Current       *models.ChildEnrollment  `json:"current"`
	History       []models.ChildEnrollment `json:"history"` // newest first, current included
}

// Academics is the student's current enrollment and academic history.
func (s *StudentPortalService) Academics(ctx context.Context, u *models.User) (*StudentAcademics, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	st, hist, h, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &StudentAcademics{Student: *h, AdmissionDate: st.AdmissionDate.Format(models.DateLayout), Current: h.Enrollment,
		History: make([]models.ChildEnrollment, 0, len(hist))}
	for _, e := range hist {
		out.History = append(out.History, childEnrollment(e))
	}
	return out, nil
}

// EnrollmentHistory is the student's enrollments, newest first.
func (s *StudentPortalService) EnrollmentHistory(ctx context.Context, u *models.User) ([]models.ChildEnrollment, error) {
	a, err := s.Academics(ctx, u)
	if err != nil {
		return nil, err
	}
	return a.History, nil
}

// ---- records (read-only, through the shared portal reader) ----

// AttendanceSummary is the student's attendance summary (default: current year).
func (s *StudentPortalService) AttendanceSummary(ctx context.Context, u *models.User, rawYear string) (*GuardianAttendanceSummary, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.attendanceSummary(ctx, id, rawYear)
}

// Attendance lists the student's attendance records.
func (s *StudentPortalService) Attendance(ctx context.Context, u *models.User, in ListAttendanceInput) (*GuardianAttendanceList, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.attendanceRecords(ctx, id, in)
}

// Examinations lists the (non-draft) examinations of the student's classes.
func (s *StudentPortalService) Examinations(ctx context.Context, u *models.User, in ListExamsInput) (*GuardianExamList, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.examinations(ctx, id, in)
}

// ExamTimetable is one examination's timetable for the student's class.
func (s *StudentPortalService) ExamTimetable(ctx context.Context, u *models.User, rawExam string) (*GuardianTimetable, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.examTimetable(ctx, id, rawExam)
}

// UpcomingExams are the student's upcoming published examinations.
func (s *StudentPortalService) UpcomingExams(ctx context.Context, u *models.User) ([]UpcomingExam, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	hist, err := s.rec.history(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.rec.upcomingExams(ctx, hist, 10)
}

// Results lists the student's published results.
func (s *StudentPortalService) Results(ctx context.Context, u *models.User, f ResultFilter) ([]GuardianResult, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.publishedResults(ctx, id, f)
}

// Result is one of the student's published results with subject details.
func (s *StudentPortalService) Result(ctx context.Context, u *models.User, rawResult string) (*GuardianResult, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.result(ctx, id, rawResult)
}

// StudentReportCard is a published report card with the student's details.
type StudentReportCard struct {
	*GuardianResult
	Student       StudentHeader `json:"student"`
	AdmissionDate string        `json:"admission_date"`
}

// ReportCard is the report card of one of the student's published results.
func (s *StudentPortalService) ReportCard(ctx context.Context, u *models.User, rawResult string) (*StudentReportCard, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	r, err := s.rec.result(ctx, id, rawResult) // own and published, or not found
	if err != nil {
		return nil, err
	}
	card, err := s.rec.reportCard(ctx, id, r.ExaminationID)
	if err != nil {
		return nil, err
	}
	st, _, h, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	return &StudentReportCard{GuardianResult: card, Student: *h, AdmissionDate: st.AdmissionDate.Format(models.DateLayout)}, nil
}

// Routine is the published routine of the student's current section.
func (s *StudentPortalService) Routine(ctx context.Context, u *models.User, rawDay string) (*GuardianRoutine, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.routine(ctx, id, rawDay)
}

// FeeSummary is the student's fee summary.
func (s *StudentPortalService) FeeSummary(ctx context.Context, u *models.User) (*GuardianFeeSummary, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.feeSummary(ctx, id)
}

// Invoices lists the student's invoices.
func (s *StudentPortalService) Invoices(ctx context.Context, u *models.User, in ListInvoicesInput) (*InvoiceList, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.invoices(ctx, id, in)
}

// Invoice is one of the student's invoices.
func (s *StudentPortalService) Invoice(ctx context.Context, u *models.User, rawInvoice string) (*InvoiceDetail, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.invoice(ctx, id, rawInvoice)
}

// Payments lists the student's payments.
func (s *StudentPortalService) Payments(ctx context.Context, u *models.User, in ListPaymentsInput) (*PaymentList, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.payments(ctx, id, in)
}

// Receipt is a receipt of one of the student's payments.
func (s *StudentPortalService) Receipt(ctx context.Context, u *models.User, rawReceipt string) (*Receipt, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.receipt(ctx, id, rawReceipt)
}

// FeeLedger is the student's fee statement with running balance.
func (s *StudentPortalService) FeeLedger(ctx context.Context, u *models.User, rawYear, rawFrom, rawTo string) (*StudentLedger, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.rec.feeLedger(ctx, id, rawYear, rawFrom, rawTo)
}

// ---- dashboard ----

// StudentActivity is one recent event taken from the student's records.
type StudentActivity struct {
	Kind   string    `json:"kind"` // result_published, payment, invoice
	At     time.Time `json:"at"`
	Title  string    `json:"title"`
	Detail string    `json:"detail"`
	RefID  string    `json:"ref_id"`
}

// StudentDashboard is the student portal's home page data.
type StudentDashboard struct {
	Student       StudentHeader              `json:"student"`
	Today         string                     `json:"today"`
	Attendance    *GuardianAttendanceSummary `json:"attendance"`
	UpcomingExams []UpcomingExam             `json:"upcoming_exams"`
	RecentResults []GuardianResult           `json:"recent_results"`
	Fees          *GuardianFeeSummary        `json:"fees"`
	TodayRoutine  *GuardianRoutine           `json:"today_routine"` // nil: no published routine
	Activity      []StudentActivity          `json:"recent_activity"`
	// Notices (Feature 19) aren't available yet; the portal says so.
	Notices models.Section[[]any] `json:"notices"`
}

// Dashboard aggregates the student's home page from real records.
func (s *StudentPortalService) Dashboard(ctx context.Context, u *models.User) (*StudentDashboard, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	_, hist, h, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &StudentDashboard{Student: *h, Today: s.rec.today().Format(models.DateLayout), Activity: []StudentActivity{},
		Notices: models.Unavailable[[]any](models.ModuleNotices)}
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
	if len(results) > 3 {
		results = results[:3]
	}
	out.RecentResults = results
	if out.Fees, err = s.rec.feeSummary(ctx, id); err != nil {
		return nil, err
	}
	if rt, err := s.rec.routine(ctx, id, "today"); err == nil {
		out.TodayRoutine = rt
	} else if !isNotFound(err) {
		return nil, err
	}
	for _, r := range results {
		name := "An examination"
		if r.Examination != nil {
			name = r.Examination.Name
		}
		out.Activity = append(out.Activity, StudentActivity{Kind: "result_published", At: *r.PublishedAt, Title: "Result published: " + name,
			Detail: fmt.Sprintf("GPA %d.%02d · Grade %s", int64(r.GPA)/100, int64(r.GPA)%100, r.Grade), RefID: r.ID.String()})
	}
	for _, p := range out.Fees.RecentPayments {
		out.Activity = append(out.Activity, StudentActivity{Kind: "payment", At: p.CreatedAt, Title: "Payment recorded: BDT " + p.Amount.String(),
			Detail: "Receipt " + p.ReceiptNumber, RefID: p.ID.String()})
	}
	for _, i := range out.Fees.OpenInvoices {
		out.Activity = append(out.Activity, StudentActivity{Kind: "invoice", At: i.CreatedAt, Title: "Invoice issued: " + i.PeriodLabel,
			Detail: i.Number + " · due " + i.DueDate, RefID: i.ID.String()})
	}
	sort.SliceStable(out.Activity, func(a, b int) bool { return out.Activity[a].At.After(out.Activity[b].At) })
	if len(out.Activity) > 6 {
		out.Activity = out.Activity[:6]
	}
	return out, nil
}

// Notices is the student's notices; Feature 19 isn't built yet.
func (s *StudentPortalService) Notices(ctx context.Context, u *models.User) (models.Section[[]any], error) {
	if _, err := s.me(ctx, u); err != nil {
		return models.Section[[]any]{}, err
	}
	return models.Unavailable[[]any](models.ModuleNotices), nil
}

// ---- account settings ----

// StudentAccount is the signed-in student's login account.
type StudentAccount struct {
	models.UserDTO
	Student StudentHeader `json:"student"`
}

// Account is the student's own login account and the record it's linked to.
func (s *StudentPortalService) Account(ctx context.Context, u *models.User) (*StudentAccount, error) {
	id, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	_, _, h, err := s.load(ctx, id)
	if err != nil {
		return nil, err
	}
	return &StudentAccount{UserDTO: u.ToDTO(), Student: *h}, nil
}

// StudentAccountInput is the body of PUT /student/account: only the
// account's phone. The name, email, username, role and link can't be
// changed here (unknown fields are rejected); passwords are changed with
// the existing PUT /profile/password, which checks the current password.
type StudentAccountInput struct {
	Phone *string `json:"phone"`
}

// UpdateAccount changes the account's phone through Feature 01's rules.
func (s *StudentPortalService) UpdateAccount(ctx context.Context, u *models.User, in StudentAccountInput) (*StudentAccount, error) {
	if _, err := s.me(ctx, u); err != nil {
		return nil, err
	}
	if in.Phone == nil {
		return s.Account(ctx, u)
	}
	updated, err := s.users.UpdateProfile(ctx, u, UpdateProfileInput{Phone: in.Phone})
	if err != nil {
		return nil, err
	}
	return s.Account(ctx, updated)
}

// ---- administrators: student record ↔ account links ----

var errStudentAccountLinkMissing = apperror.NotFound("Student not found.")

func mapStudentAccountRepoError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, repository.ErrNotFound):
		return errStudentAccountLinkMissing
	case errors.Is(err, repository.ErrStudentHasAccount):
		return apperror.Conflict("STUDENT_HAS_ACCOUNT", "This student already has a linked account. Remove that link first.", nil)
	case errors.Is(err, repository.ErrAccountLinkedElsewhere):
		return apperror.Conflict("ACCOUNT_ALREADY_LINKED", "That account is already linked to another student record.",
			map[string]string{"user_id": "That account is already linked to another student record."})
	case errors.Is(err, repository.ErrNotStudentAccount):
		return apperror.Validation(map[string]string{"user_id": "Choose an active account with the student role."})
	case errors.Is(err, repository.ErrStudentNoAccount):
		return apperror.Conflict("STUDENT_HAS_NO_ACCOUNT", "This student has no linked account.", nil)
	}
	return apperror.Internal(err)
}

// AccountLink is a student record's account link.
func (s *StudentPortalService) AccountLink(ctx context.Context, studentID uuid.UUID) (*models.StudentAccountLink, error) {
	l, err := s.repo.AccountLink(ctx, studentID)
	if err != nil {
		return nil, mapStudentAccountRepoError(err)
	}
	return l, nil
}

// LinkStudentAccountInput is the body of PUT /students/:id/account.
type LinkStudentAccountInput struct {
	UserID string `json:"user_id"`
	// Verified confirms the administrator checked that the account belongs
	// to this student; VerificationNote records how.
	Verified         bool   `json:"verified"`
	VerificationNote string `json:"verification_note"`
}

// UnlinkStudentAccountInput is the body of DELETE /students/:id/account.
type UnlinkStudentAccountInput struct {
	Reason string `json:"reason"`
}

// LinkAccount links a student account to a student record after the
// administrator confirms they verified it. Accounts are never linked
// automatically by matching names, emails or phone numbers.
func (s *StudentPortalService) LinkAccount(ctx context.Context, actor *models.User, studentID uuid.UUID, in LinkStudentAccountInput) (*models.StudentAccountLink, error) {
	errs := validation.Errors{}
	userID := parseRequiredID(errs, "user_id", in.UserID, "Choose the student's account.")
	note := validation.NormalizeText(in.VerificationNote)
	if !in.Verified {
		errs.Add("verified", "Confirm that you verified this account belongs to the student.")
	}
	validation.Text(errs, "verification_note", "How it was verified", note, 300, true, true)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	if err := s.repo.LinkAccount(ctx, studentID, userID, note, actor.ID); err != nil {
		return nil, mapStudentAccountRepoError(err)
	}
	l, err := s.AccountLink(ctx, studentID)
	if err != nil {
		return nil, err
	}
	s.record(ctx, actor, models.ActivityStudentAccountLinked, studentID, fmt.Sprintf("Linked account @%s to student %s (%s)",
		l.Account.Username, l.Student.FullName, l.Student.AdmissionNumber), map[string]any{"user_id": userID, "verification_note": note})
	return l, nil
}

// UnlinkAccount removes a record's account link (with a reason). The
// account loses portal access on its next request.
func (s *StudentPortalService) UnlinkAccount(ctx context.Context, actor *models.User, studentID uuid.UUID, in UnlinkStudentAccountInput) (*models.StudentAccountLink, error) {
	reason := validation.NormalizeText(in.Reason)
	errs := validation.Errors{}
	validation.Text(errs, "reason", "Reason", reason, 300, true, true)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	old, err := s.repo.UnlinkAccount(ctx, studentID, actor.ID)
	if err != nil {
		return nil, mapStudentAccountRepoError(err)
	}
	l, err := s.AccountLink(ctx, studentID)
	if err != nil {
		return nil, err
	}
	s.record(ctx, actor, models.ActivityStudentAccountUnlinked, studentID, fmt.Sprintf("Removed the account link of student %s (%s)",
		l.Student.FullName, l.Student.AdmissionNumber), map[string]any{"user_id": old, "reason": reason})
	return l, nil
}

// StudentForAccount is the student record linked to an account, or nil.
func (s *StudentPortalService) StudentForAccount(ctx context.Context, userID uuid.UUID) (*models.StudentAccountLink, error) {
	ref, err := s.repo.StudentForAccount(ctx, userID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return s.AccountLink(ctx, ref.ID)
}
