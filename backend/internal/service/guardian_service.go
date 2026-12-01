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
	loc         *time.Location
	now         func() time.Time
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
		routines: d.Routines, finance: d.Finance, users: d.Users, activity: activity, loc: loc, now: time.Now}
}

func (s *GuardianService) today() time.Time {
	n := s.now().In(s.loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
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

func recordNotFound(what string) error {
	return &apperror.Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: what + " not found."}
}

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

func childEnrollment(e models.Enrollment) models.ChildEnrollment {
	return models.ChildEnrollment{ID: e.ID, AcademicYear: e.AcademicYear, Class: e.Class, Section: e.Section, RollNumber: e.RollNumber,
		Status: e.Status, Date: e.EnrollmentDate, IsCurrent: e.AcademicYear.IsCurrent}
}

// latestEnrollment prefers the current academic year, else the newest.
func latestEnrollment(list []models.Enrollment) *models.ChildEnrollment {
	if len(list) == 0 {
		return nil
	}
	for _, e := range list {
		if e.AcademicYear.IsCurrent {
			c := childEnrollment(e)
			return &c
		}
	}
	c := childEnrollment(list[0]) // History is newest first
	return &c
}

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

func classYears(hist []models.Enrollment) []repository.ClassYear {
	out := []repository.ClassYear{}
	for _, e := range hist {
		out = append(out, repository.ClassYear{ClassID: e.Class.ID, YearID: e.AcademicYear.ID})
	}
	return out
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

// ---- attendance (Feature 10) ----

// GuardianAttendance is one attendance record as guardians see it.
type GuardianAttendance struct {
	Date         string                  `json:"date"`
	Status       models.AttendanceStatus `json:"status"`
	Remarks      *string                 `json:"remarks"`
	AcademicYear models.YearRef          `json:"academic_year"`
	Class        models.ClassRef         `json:"class"`
	Section      models.SectionRef       `json:"section"`
}

func guardianAttendance(list []models.Attendance) []GuardianAttendance {
	out := make([]GuardianAttendance, 0, len(list))
	for _, a := range list {
		out = append(out, GuardianAttendance{Date: a.Date, Status: a.Status, Remarks: a.Remarks, AcademicYear: a.AcademicYear, Class: a.Class, Section: a.Section})
	}
	return out
}

// GuardianAttendanceSummary is a child's attendance in one academic year,
// calculated by Feature 10 ((present + late) / (present + absent + late)).
type GuardianAttendanceSummary struct {
	AcademicYears []models.YearRef       `json:"academic_years"`
	AcademicYear  *models.YearRef        `json:"academic_year"`
	Stats         models.AttendanceStats `json:"stats"`
	Months        []MonthStatsView       `json:"months"`
	Recent        []GuardianAttendance   `json:"recent"`
}

// AttendanceSummary is a child's attendance summary (default: current year).
func (s *GuardianService) AttendanceSummary(ctx context.Context, guardian *models.User, rawID, rawYear string) (*GuardianAttendanceSummary, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	sum, err := s.attendance.StudentSummary(ctx, l.Student.ID, rawYear)
	if err != nil {
		return nil, err
	}
	return &GuardianAttendanceSummary{AcademicYears: sum.AcademicYears, AcademicYear: sum.AcademicYear, Stats: sum.Stats, Months: sum.Months,
		Recent: guardianAttendance(sum.Recent)}, nil
}

// GuardianAttendanceList is a page of a child's attendance records.
type GuardianAttendanceList struct {
	Records               []GuardianAttendance
	Total, Page, PageSize int
}

// Attendance lists a child's attendance records (year, date range, status).
func (s *GuardianService) Attendance(ctx context.Context, guardian *models.User, rawID string, in ListAttendanceInput) (*GuardianAttendanceList, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	res, err := s.attendance.StudentRecords(ctx, l.Student.ID, in)
	if err != nil {
		return nil, err
	}
	return &GuardianAttendanceList{Records: guardianAttendance(res.Records), Total: res.Total, Page: res.Page, PageSize: res.PageSize}, nil
}

// ---- examinations (Feature 11) ----

// GuardianExam is an examination as guardians see it.
type GuardianExam struct {
	ID           uuid.UUID          `json:"id"`
	Name         string             `json:"name"`
	Type         models.ExamTypeRef `json:"exam_type"`
	AcademicYear models.YearRef     `json:"academic_year"`
	StartDate    string             `json:"start_date"`
	EndDate      string             `json:"end_date"`
	Description  *string            `json:"description"`
	Instructions *string            `json:"instructions"`
	Status       models.ExamStatus  `json:"status"`
	CancelReason *string            `json:"cancel_reason"`
}

func guardianExam(x *models.Examination) GuardianExam {
	return GuardianExam{ID: x.ID, Name: x.Name, Type: x.Type, AcademicYear: x.AcademicYear, StartDate: x.StartDate, EndDate: x.EndDate,
		Description: x.Description, Instructions: x.Instructions, Status: x.Status, CancelReason: x.CancelReason}
}

// GuardianPaper is one paper of a child's examination timetable.
type GuardianPaper struct {
	Subject      models.SubjectRef `json:"subject"`
	IsCompulsory bool              `json:"is_compulsory"`
	Date         string            `json:"exam_date"`
	StartTime    string            `json:"start_time"`
	EndTime      string            `json:"end_time"`
	RoomNumber   *string           `json:"room_number"`
	Instructions *string           `json:"instructions"`
}

// GuardianTimetable is an examination's timetable for the child's class.
type GuardianTimetable struct {
	Examination GuardianExam    `json:"examination"`
	Class       models.ClassRef `json:"class"`
	Papers      []GuardianPaper `json:"papers"`
}

// GuardianExamList is a page of a child's examinations.
type GuardianExamList struct {
	Exams                 []GuardianExam
	Total, Page, PageSize int
}

// Examinations lists the (non-draft) examinations of a child's classes.
func (s *GuardianService) Examinations(ctx context.Context, guardian *models.User, rawID string, in ListExamsInput) (*GuardianExamList, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	hist, err := s.enrollments.History(ctx, l.Student.ID)
	if err != nil {
		return nil, err
	}
	in.ClassID, in.ExamTypeID, in.Search = "", "", ""
	res, err := s.exams.StudentExams(ctx, classYears(hist), in)
	if err != nil {
		return nil, err
	}
	out := &GuardianExamList{Exams: make([]GuardianExam, 0, len(res.Exams)), Total: res.Total, Page: res.Page, PageSize: res.PageSize}
	for i := range res.Exams {
		out.Exams = append(out.Exams, guardianExam(&res.Exams[i]))
	}
	return out, nil
}

func (s *GuardianService) timetable(ctx context.Context, studentID, examID uuid.UUID, hist []models.Enrollment) (*GuardianTimetable, error) {
	tt, err := s.exams.StudentTimetable(ctx, examID, classYears(hist))
	if err != nil {
		return nil, err
	}
	out := &GuardianTimetable{Examination: guardianExam(tt.Examination), Class: tt.Classes[0].Class, Papers: []GuardianPaper{}}
	for _, sch := range tt.Classes[0].Schedules {
		out.Papers = append(out.Papers, GuardianPaper{Subject: sch.Subject, IsCompulsory: sch.IsCompulsory, Date: sch.Date, StartTime: sch.StartTime,
			EndTime: sch.EndTime, RoomNumber: sch.RoomNumber, Instructions: sch.Instructions})
	}
	sort.SliceStable(out.Papers, func(i, j int) bool {
		return out.Papers[i].Date+out.Papers[i].StartTime < out.Papers[j].Date+out.Papers[j].StartTime
	})
	return out, nil
}

// ExamTimetable is one examination's timetable for the child's class.
func (s *GuardianService) ExamTimetable(ctx context.Context, guardian *models.User, rawID, rawExam string) (*GuardianTimetable, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	examID, err := uuid.Parse(strings.TrimSpace(rawExam))
	if err != nil {
		return nil, errExamNotFound
	}
	hist, err := s.enrollments.History(ctx, l.Student.ID)
	if err != nil {
		return nil, err
	}
	return s.timetable(ctx, l.Student.ID, examID, hist)
}

// ---- results (Feature 12): published only ----

// GuardianResult is a published result with its examination.
type GuardianResult struct {
	*models.ExamResult
	Examination *GuardianExam `json:"examination"`
}

func published(r *models.ExamResult) bool { return r != nil && r.PublishedAt != nil }

// Results lists a child's PUBLISHED results, newest examination first.
func (s *GuardianService) Results(ctx context.Context, guardian *models.User, rawID, rawYear string) ([]GuardianResult, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	errs := validation.Errors{}
	year := optionalID(errs, "academic_year_id", rawYear)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	list, err := s.results.StudentResults(ctx, l.Student.ID)
	if err != nil {
		return nil, err
	}
	exams, err := s.examIndex(ctx, l.Student.ID)
	if err != nil {
		return nil, err
	}
	out := []GuardianResult{}
	for i := range list {
		r := &list[i]
		x, ok := exams[r.ExaminationID]
		if !published(r) || !ok || (year != nil && x.AcademicYear.ID != *year) {
			continue
		}
		r.SubjectResults = nil
		out = append(out, GuardianResult{ExamResult: r, Examination: x})
	}
	return out, nil
}

// examIndex maps the child's (non-draft) examinations by id.
func (s *GuardianService) examIndex(ctx context.Context, studentID uuid.UUID) (map[uuid.UUID]*GuardianExam, error) {
	hist, err := s.enrollments.History(ctx, studentID)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]*GuardianExam{}
	for page := 1; page <= 20; page++ {
		res, err := s.exams.StudentExams(ctx, classYears(hist), ListExamsInput{Page: page, PageSize: MaxPageSize})
		if err != nil {
			return nil, err
		}
		for i := range res.Exams {
			g := guardianExam(&res.Exams[i])
			out[g.ID] = &g
		}
		if page*res.PageSize >= res.Total {
			break
		}
	}
	return out, nil
}

// Result is one published result with subject-wise details. A result of
// another student, or one not published, is not found.
func (s *GuardianService) Result(ctx context.Context, guardian *models.User, rawID, rawResult string) (*GuardianResult, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	resultID, err := uuid.Parse(strings.TrimSpace(rawResult))
	if err != nil {
		return nil, recordNotFound("Result")
	}
	r, err := s.results.Result(ctx, resultID)
	if err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return nil, recordNotFound("Result")
		}
		return nil, err
	}
	if r.Student.ID != l.Student.ID || !published(r) {
		return nil, recordNotFound("Result")
	}
	exams, err := s.examIndex(ctx, l.Student.ID)
	if err != nil {
		return nil, err
	}
	return &GuardianResult{ExamResult: r, Examination: exams[r.ExaminationID]}, nil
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
	card, err := s.results.ReportCard(ctx, examID, l.Student.ID)
	if err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return nil, recordNotFound("Published report card")
		}
		return nil, err
	}
	if !card.Published {
		return nil, recordNotFound("Published report card")
	}
	x := guardianExam(&card.Examination)
	return &GuardianResult{ExamResult: &card.Result, Examination: &x}, nil
}

// ---- class routine (Feature 13): published only ----

// GuardianPeriod is one period of a routine.
type GuardianPeriod struct {
	Day          int              `json:"day_of_week"`
	StartTime    string           `json:"start_time"`
	EndTime      string           `json:"end_time"`
	PeriodNumber *int             `json:"period_number"`
	Label        *string          `json:"label"`
	Type         models.EntryType `json:"entry_type"`
	Subject      *struct {
		Name string `json:"name"`
		Code string `json:"code"`
	} `json:"subject"`
	Teacher *struct {
		FullName    string `json:"full_name"`
		Designation string `json:"designation"`
	} `json:"teacher"`
	RoomNumber *string `json:"room_number"`
}

// GuardianRoutine is a child's published weekly routine.
type GuardianRoutine struct {
	Name         *string          `json:"name"`
	AcademicYear models.YearRef   `json:"academic_year"`
	Class        models.ClassRef  `json:"class"`
	Section      string           `json:"section"`
	RoomNumber   *string          `json:"room_number"`
	WorkingDays  []int            `json:"working_days"`
	PublishedAt  *time.Time       `json:"published_at"`
	Today        int              `json:"today"` // 0 = Sunday, school time
	Periods      []GuardianPeriod `json:"periods"`
}

var errNoPublishedRoutine = &apperror.Error{Status: http.StatusNotFound, Code: "NO_ROUTINE", Message: "No class routine has been published for this class yet."}

// Routine is the published routine of the child's current section; with a
// day (0–6, or "today") only that day's periods.
func (s *GuardianService) Routine(ctx context.Context, guardian *models.User, rawID, rawDay string) (*GuardianRoutine, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	hist, err := s.enrollments.History(ctx, l.Student.ID)
	if err != nil {
		return nil, err
	}
	en := latestEnrollment(hist)
	if en == nil {
		return nil, errNoPublishedRoutine
	}
	day := -1
	today := int(s.now().In(s.loc).Weekday())
	switch raw := strings.TrimSpace(strings.ToLower(rawDay)); raw {
	case "":
	case "today":
		day = today
	default:
		if _, err := fmt.Sscanf(raw, "%d", &day); err != nil || day < 0 || day > 6 || fmt.Sprint(day) != raw {
			return nil, apperror.Validation(map[string]string{"day": "Choose a day from 0 (Sunday) to 6 (Saturday), or today."})
		}
	}
	rt, err := s.routines.SectionRoutine(ctx, en.Section.ID)
	if err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return nil, errNoPublishedRoutine
		}
		return nil, err
	}
	if rt.Status != models.RoutinePublished {
		return nil, errNoPublishedRoutine
	}
	out := &GuardianRoutine{Name: rt.Name, AcademicYear: rt.AcademicYear, Class: rt.Class, Section: rt.Section.Name, RoomNumber: rt.Section.RoomNumber,
		WorkingDays: rt.WorkingDays, PublishedAt: rt.PublishedAt, Today: today, Periods: []GuardianPeriod{}}
	for _, e := range rt.Entries {
		if day >= 0 && e.Day != day {
			continue
		}
		p := GuardianPeriod{Day: e.Day, StartTime: e.StartTime, EndTime: e.EndTime, PeriodNumber: e.PeriodNumber, Label: e.Label, Type: e.Type, RoomNumber: e.RoomNumber}
		if e.Subject != nil {
			p.Subject = &struct {
				Name string `json:"name"`
				Code string `json:"code"`
			}{e.Subject.Name, e.Subject.Code}
		}
		if e.Teacher != nil {
			p.Teacher = &struct {
				FullName    string `json:"full_name"`
				Designation string `json:"designation"`
			}{e.Teacher.FullName, e.Teacher.Designation}
		}
		out.Periods = append(out.Periods, p)
	}
	return out, nil
}

// ---- fees and payments (Feature 15): read-only ----

func stripInvoice(i *models.Invoice) { i.CreatedBy = nil }

func stripPayment(p *models.Payment) {
	p.RecordedBy, p.VerifiedBy, p.Remarks = nil, nil, nil
}

func stripRefund(r *models.Refund) { r.ProcessedBy = nil }

// GuardianFeeSummary is a child's fees at a glance.
type GuardianFeeSummary struct {
	Charged        models.Money     `json:"total_invoiced"`
	Discounts      models.Money     `json:"total_discounts"`
	Paid           models.Money     `json:"total_paid"`
	Outstanding    models.Money     `json:"outstanding"`
	Overdue        models.Money     `json:"overdue"`
	PendingCheques models.Money     `json:"pending_cheques"`
	OpenInvoices   []models.Invoice `json:"open_invoices"`
	RecentPayments []models.Payment `json:"recent_payments"`
}

// FeeSummary is a child's fee summary (all academic years).
func (s *GuardianService) FeeSummary(ctx context.Context, guardian *models.User, rawID string) (*GuardianFeeSummary, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	sum, err := s.finance.StudentFeeSummary(ctx, l.Student.ID)
	if err != nil {
		return nil, err
	}
	ledger, err := s.finance.StudentLedger(ctx, l.Student.ID, "", "", "")
	if err != nil {
		return nil, err
	}
	out := &GuardianFeeSummary{Charged: ledger.Charges, Discounts: ledger.Discounts, Paid: ledger.Payments, Outstanding: sum.Outstanding,
		Overdue: sum.Overdue, PendingCheques: sum.PendingCheques, OpenInvoices: sum.OpenInvoices, RecentPayments: sum.RecentPayments}
	for i := range out.OpenInvoices {
		stripInvoice(&out.OpenInvoices[i])
	}
	for i := range out.RecentPayments {
		stripPayment(&out.RecentPayments[i])
	}
	return out, nil
}

// Invoices lists a child's invoices.
func (s *GuardianService) Invoices(ctx context.Context, guardian *models.User, rawID string, in ListInvoicesInput) (*InvoiceList, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	in.StudentID, in.ClassID, in.SectionID, in.Search = l.Student.ID.String(), "", "", ""
	res, err := s.finance.Invoices(ctx, in)
	if err != nil {
		return nil, err
	}
	for i := range res.Invoices {
		stripInvoice(&res.Invoices[i])
	}
	return res, nil
}

// Invoice is one of the child's invoices; another student's is not found.
func (s *GuardianService) Invoice(ctx context.Context, guardian *models.User, rawID, rawInvoice string) (*InvoiceDetail, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(strings.TrimSpace(rawInvoice))
	if err != nil {
		return nil, recordNotFound("Invoice")
	}
	inv, err := s.finance.Invoice(ctx, id)
	if err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
			return nil, recordNotFound("Invoice")
		}
		return nil, err
	}
	if inv.Student.ID != l.Student.ID {
		return nil, recordNotFound("Invoice")
	}
	stripInvoice(inv.Invoice)
	for i := range inv.Discounts {
		inv.Discounts[i].ApprovedBy, inv.Discounts[i].ReversedBy = nil, nil
	}
	return inv, nil
}

// Payments lists a child's payments.
func (s *GuardianService) Payments(ctx context.Context, guardian *models.User, rawID string, in ListPaymentsInput) (*PaymentList, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	in.StudentID, in.AccountID, in.Search, in.Verification = l.Student.ID.String(), "", "", ""
	res, err := s.finance.Payments(ctx, in)
	if err != nil {
		return nil, err
	}
	for i := range res.Payments {
		stripPayment(&res.Payments[i])
	}
	return res, nil
}

// Receipt is a receipt of the child's payment, by payment id or receipt
// number; another student's receipt is not found.
func (s *GuardianService) Receipt(ctx context.Context, guardian *models.User, rawID, rawReceipt string) (*Receipt, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	ref := strings.TrimSpace(rawReceipt)
	var r *Receipt
	if id, perr := uuid.Parse(ref); perr == nil {
		r, err = s.finance.PaymentReceipt(ctx, id)
	} else {
		r, err = s.finance.ReceiptByNumber(ctx, ref)
	}
	if err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Status == http.StatusUnprocessableEntity) {
			return nil, recordNotFound("Receipt")
		}
		return nil, err
	}
	if r.Student.ID != l.Student.ID {
		return nil, recordNotFound("Receipt")
	}
	stripPayment(r.Payment)
	for i := range r.Refunds {
		stripRefund(&r.Refunds[i])
	}
	return r, nil
}

// FeeLedger is a child's fee ledger with running balance.
func (s *GuardianService) FeeLedger(ctx context.Context, guardian *models.User, rawID, rawYear, rawFrom, rawTo string) (*StudentLedger, error) {
	l, err := s.child(ctx, guardian, rawID)
	if err != nil {
		return nil, err
	}
	return s.finance.StudentLedger(ctx, l.Student.ID, rawYear, rawFrom, rawTo)
}

// ---- dashboard ----

// UpcomingExam is the next examination with the child's next paper.
type UpcomingExam struct {
	Examination GuardianExam   `json:"examination"`
	NextPaper   *GuardianPaper `json:"next_paper"`
	Papers      int            `json:"papers"`
}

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
	out := &ChildOverview{Child: *c, UpcomingExams: []UpcomingExam{}}
	if out.Attendance, err = s.AttendanceSummary(ctx, guardian, rawID, ""); err != nil {
		return nil, err
	}
	today := s.today().Format(models.DateLayout)
	exams, err := s.exams.StudentExams(ctx, classYears(hist), ListExamsInput{From: today, Status: string(models.ExamPublished), PageSize: 5})
	if err != nil {
		return nil, err
	}
	for i := range exams.Exams {
		tt, err := s.timetable(ctx, l.Student.ID, exams.Exams[i].ID, hist)
		if err != nil {
			continue
		}
		u := UpcomingExam{Examination: tt.Examination, Papers: len(tt.Papers)}
		for j := range tt.Papers {
			if tt.Papers[j].Date >= today {
				u.NextPaper = &tt.Papers[j]
				break
			}
		}
		out.UpcomingExams = append(out.UpcomingExams, u)
	}
	sort.SliceStable(out.UpcomingExams, func(i, j int) bool {
		return out.UpcomingExams[i].Examination.StartDate < out.UpcomingExams[j].Examination.StartDate
	})
	results, err := s.Results(ctx, guardian, rawID, "")
	if err != nil {
		return nil, err
	}
	if len(results) > 0 {
		out.LatestResult = &results[0]
	}
	if out.Fees, err = s.FeeSummary(ctx, guardian, rawID); err != nil {
		return nil, err
	}
	if rt, err := s.Routine(ctx, guardian, rawID, "today"); err == nil {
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
	Notices models.Section[[]any] `json:"notices"`
}

// Dashboard is the guardian's home page data.
func (s *GuardianService) Dashboard(ctx context.Context, guardian *models.User) (*GuardianDashboard, error) {
	children, err := s.Children(ctx, guardian)
	if err != nil {
		return nil, err
	}
	return &GuardianDashboard{Guardian: guardian.ToDTO(), Children: children, Today: s.today().Format(models.DateLayout),
		Notices: models.Unavailable[[]any](models.ModuleNotices)}, nil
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
