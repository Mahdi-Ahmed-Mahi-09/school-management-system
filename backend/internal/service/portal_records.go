package service

import (
	"context"
	"errors"
	"fmt"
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

// portalRecords reads ONE student's records for the read-only portals:
// the guardian portal (Feature 16) and the student portal (Feature 17).
//
// Callers authorise the student first (the guardian's active link, or the
// student account's own linked record) and pass only that student's id.
// Records addressed by their own id — invoices, payments, receipts,
// results, examinations — are checked here to belong to that same
// student, so substituting another student's id is "not found". Nothing is
// calculated here: attendance, results, routines and fees come from the
// modules that own them, and only published/visible records are returned.
type portalRecords struct {
	students    *StudentService
	enrollments *EnrollmentService
	attendance  *AttendanceService
	exams       *ExaminationService
	resultSvc   *ResultService
	routines    *RoutineService
	finance     *FinanceService
	loc         *time.Location
	now         func() time.Time
}

func (p *portalRecords) today() time.Time {
	n := p.now().In(p.loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func recordNotFound(what string) error {
	return &apperror.Error{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: what + " not found."}
}

func isNotFound(err error) bool {
	var ae *apperror.Error
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// ---- enrollments (Feature 08) ----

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

func classYears(hist []models.Enrollment) []repository.ClassYear {
	out := []repository.ClassYear{}
	for _, e := range hist {
		out = append(out, repository.ClassYear{ClassID: e.Class.ID, YearID: e.AcademicYear.ID})
	}
	return out
}

func (p *portalRecords) history(ctx context.Context, studentID uuid.UUID) ([]models.Enrollment, error) {
	return p.enrollments.History(ctx, studentID)
}

// ---- attendance (Feature 10) ----

// GuardianAttendance is one attendance record as the portals show it.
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

// GuardianAttendanceSummary is a student's attendance in one academic year,
// calculated by Feature 10 ((present + late) / (present + absent + late)).
type GuardianAttendanceSummary struct {
	AcademicYears []models.YearRef       `json:"academic_years"`
	AcademicYear  *models.YearRef        `json:"academic_year"`
	Stats         models.AttendanceStats `json:"stats"`
	Months        []MonthStatsView       `json:"months"`
	Recent        []GuardianAttendance   `json:"recent"`
}

// GuardianAttendanceList is a page of a student's attendance records.
type GuardianAttendanceList struct {
	Records               []GuardianAttendance
	Total, Page, PageSize int
}

func (p *portalRecords) attendanceSummary(ctx context.Context, studentID uuid.UUID, rawYear string) (*GuardianAttendanceSummary, error) {
	sum, err := p.attendance.StudentSummary(ctx, studentID, rawYear)
	if err != nil {
		return nil, err
	}
	return &GuardianAttendanceSummary{AcademicYears: sum.AcademicYears, AcademicYear: sum.AcademicYear, Stats: sum.Stats, Months: sum.Months,
		Recent: guardianAttendance(sum.Recent)}, nil
}

func (p *portalRecords) attendanceRecords(ctx context.Context, studentID uuid.UUID, in ListAttendanceInput) (*GuardianAttendanceList, error) {
	res, err := p.attendance.StudentRecords(ctx, studentID, in)
	if err != nil {
		return nil, err
	}
	return &GuardianAttendanceList{Records: guardianAttendance(res.Records), Total: res.Total, Page: res.Page, PageSize: res.PageSize}, nil
}

// ---- examinations (Feature 11) ----

// GuardianExam is an examination as the portals show it.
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

// GuardianPaper is one paper of a student's examination timetable.
type GuardianPaper struct {
	Subject      models.SubjectRef `json:"subject"`
	IsCompulsory bool              `json:"is_compulsory"`
	Date         string            `json:"exam_date"`
	StartTime    string            `json:"start_time"`
	EndTime      string            `json:"end_time"`
	RoomNumber   *string           `json:"room_number"`
	Instructions *string           `json:"instructions"`
}

// GuardianTimetable is an examination's timetable for the student's class.
type GuardianTimetable struct {
	Examination GuardianExam    `json:"examination"`
	Class       models.ClassRef `json:"class"`
	Papers      []GuardianPaper `json:"papers"`
}

// GuardianExamList is a page of a student's examinations.
type GuardianExamList struct {
	Exams                 []GuardianExam
	Total, Page, PageSize int
}

// examinations lists the (non-draft) examinations of the student's classes.
func (p *portalRecords) examinations(ctx context.Context, studentID uuid.UUID, in ListExamsInput) (*GuardianExamList, error) {
	hist, err := p.history(ctx, studentID)
	if err != nil {
		return nil, err
	}
	in.ClassID, in.ExamTypeID, in.Search = "", "", ""
	res, err := p.exams.StudentExams(ctx, classYears(hist), in)
	if err != nil {
		return nil, err
	}
	out := &GuardianExamList{Exams: make([]GuardianExam, 0, len(res.Exams)), Total: res.Total, Page: res.Page, PageSize: res.PageSize}
	for i := range res.Exams {
		out.Exams = append(out.Exams, guardianExam(&res.Exams[i]))
	}
	return out, nil
}

func (p *portalRecords) timetable(ctx context.Context, examID uuid.UUID, hist []models.Enrollment) (*GuardianTimetable, error) {
	tt, err := p.exams.StudentTimetable(ctx, examID, classYears(hist))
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

// examTimetable is one examination's timetable for the student's class;
// an examination of other classes, or a draft, is not found.
func (p *portalRecords) examTimetable(ctx context.Context, studentID uuid.UUID, rawExam string) (*GuardianTimetable, error) {
	examID, err := uuid.Parse(strings.TrimSpace(rawExam))
	if err != nil {
		return nil, errExamNotFound
	}
	hist, err := p.history(ctx, studentID)
	if err != nil {
		return nil, err
	}
	return p.timetable(ctx, examID, hist)
}

// UpcomingExam is an upcoming examination with the student's next paper.
type UpcomingExam struct {
	Examination GuardianExam    `json:"examination"`
	NextPaper   *GuardianPaper  `json:"next_paper"`
	Papers      int             `json:"papers"`
	Upcoming    []GuardianPaper `json:"upcoming_papers"` // papers from today on
}

// upcomingExams are the published examinations not yet over, soonest first.
func (p *portalRecords) upcomingExams(ctx context.Context, hist []models.Enrollment, limit int) ([]UpcomingExam, error) {
	today := p.today().Format(models.DateLayout)
	exams, err := p.exams.StudentExams(ctx, classYears(hist), ListExamsInput{From: today, Status: string(models.ExamPublished), PageSize: limit})
	if err != nil {
		return nil, err
	}
	out := []UpcomingExam{}
	for i := range exams.Exams {
		tt, err := p.timetable(ctx, exams.Exams[i].ID, hist)
		if err != nil {
			continue
		}
		u := UpcomingExam{Examination: tt.Examination, Papers: len(tt.Papers), Upcoming: []GuardianPaper{}}
		for j := range tt.Papers {
			if tt.Papers[j].Date >= today {
				if u.NextPaper == nil {
					u.NextPaper = &tt.Papers[j]
				}
				u.Upcoming = append(u.Upcoming, tt.Papers[j])
			}
		}
		out = append(out, u)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Examination.StartDate < out[j].Examination.StartDate })
	return out, nil
}

// ---- results (Feature 12): published only ----

// GuardianResult is a published result with its examination.
type GuardianResult struct {
	*models.ExamResult
	Examination *GuardianExam `json:"examination"`
}

func published(r *models.ExamResult) bool { return r != nil && r.PublishedAt != nil }

// ResultFilter narrows a student's published results.
type ResultFilter struct {
	AcademicYearID, ExaminationID, ClassID string
}

// results lists the student's PUBLISHED results, newest examination first.
func (p *portalRecords) publishedResults(ctx context.Context, studentID uuid.UUID, f ResultFilter) ([]GuardianResult, error) {
	errs := validation.Errors{}
	year := optionalID(errs, "academic_year_id", f.AcademicYearID)
	exam := optionalID(errs, "examination_id", f.ExaminationID)
	class := optionalID(errs, "class_id", f.ClassID)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	list, err := p.resultSvc.StudentResults(ctx, studentID)
	if err != nil {
		return nil, err
	}
	exams, err := p.examIndex(ctx, studentID)
	if err != nil {
		return nil, err
	}
	out := []GuardianResult{}
	for i := range list {
		r := &list[i]
		x, ok := exams[r.ExaminationID]
		if !published(r) || !ok || (year != nil && x.AcademicYear.ID != *year) || (exam != nil && x.ID != *exam) ||
			(class != nil && r.Class.ID != *class) {
			continue
		}
		r.SubjectResults = nil
		out = append(out, GuardianResult{ExamResult: r, Examination: x})
	}
	return out, nil
}

// examIndex maps the student's (non-draft) examinations by id.
func (p *portalRecords) examIndex(ctx context.Context, studentID uuid.UUID) (map[uuid.UUID]*GuardianExam, error) {
	hist, err := p.history(ctx, studentID)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]*GuardianExam{}
	for page := 1; page <= 20; page++ {
		res, err := p.exams.StudentExams(ctx, classYears(hist), ListExamsInput{Page: page, PageSize: MaxPageSize})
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

// result is one published result with subject-wise details. A result of
// another student, or one not published, is not found.
func (p *portalRecords) result(ctx context.Context, studentID uuid.UUID, rawResult string) (*GuardianResult, error) {
	resultID, err := uuid.Parse(strings.TrimSpace(rawResult))
	if err != nil {
		return nil, recordNotFound("Result")
	}
	r, err := p.resultSvc.Result(ctx, resultID)
	if err != nil {
		if isNotFound(err) {
			return nil, recordNotFound("Result")
		}
		return nil, err
	}
	if r.Student.ID != studentID || !published(r) {
		return nil, recordNotFound("Result")
	}
	exams, err := p.examIndex(ctx, studentID)
	if err != nil {
		return nil, err
	}
	return &GuardianResult{ExamResult: r, Examination: exams[r.ExaminationID]}, nil
}

// reportCard is the student's published report card for an examination.
func (p *portalRecords) reportCard(ctx context.Context, studentID, examID uuid.UUID) (*GuardianResult, error) {
	card, err := p.resultSvc.ReportCard(ctx, examID, studentID)
	if err != nil {
		if isNotFound(err) {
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

// GuardianRoutine is a student's published weekly routine.
type GuardianRoutine struct {
	Name         *string          `json:"name"`
	AcademicYear models.YearRef   `json:"academic_year"`
	Class        models.ClassRef  `json:"class"`
	Section      string           `json:"section"`
	RoomNumber   *string          `json:"room_number"`
	WorkingDays  []int            `json:"working_days"`
	PublishedAt  *time.Time       `json:"published_at"`
	Today        int              `json:"today"` // 0 = Sunday, school time
	Now          string           `json:"now"`   // HH:MM, school time
	Periods      []GuardianPeriod `json:"periods"`
}

var errNoPublishedRoutine = &apperror.Error{Status: http.StatusNotFound, Code: "NO_ROUTINE", Message: "No class routine has been published for this class yet."}

// routine is the published routine of the student's current section; with
// a day (0–6, or "today") only that day's periods.
func (p *portalRecords) routine(ctx context.Context, studentID uuid.UUID, rawDay string) (*GuardianRoutine, error) {
	hist, err := p.history(ctx, studentID)
	if err != nil {
		return nil, err
	}
	en := latestEnrollment(hist)
	if en == nil {
		return nil, errNoPublishedRoutine
	}
	day := -1
	now := p.now().In(p.loc)
	today := int(now.Weekday())
	switch raw := strings.TrimSpace(strings.ToLower(rawDay)); raw {
	case "":
	case "today":
		day = today
	default:
		if _, err := fmt.Sscanf(raw, "%d", &day); err != nil || day < 0 || day > 6 || fmt.Sprint(day) != raw {
			return nil, apperror.Validation(map[string]string{"day": "Choose a day from 0 (Sunday) to 6 (Saturday), or today."})
		}
	}
	rt, err := p.routines.SectionRoutine(ctx, en.Section.ID)
	if err != nil {
		if isNotFound(err) {
			return nil, errNoPublishedRoutine
		}
		return nil, err
	}
	if rt.Status != models.RoutinePublished {
		return nil, errNoPublishedRoutine
	}
	out := &GuardianRoutine{Name: rt.Name, AcademicYear: rt.AcademicYear, Class: rt.Class, Section: rt.Section.Name, RoomNumber: rt.Section.RoomNumber,
		WorkingDays: rt.WorkingDays, PublishedAt: rt.PublishedAt, Today: today, Now: now.Format("15:04"), Periods: []GuardianPeriod{}}
	for _, e := range rt.Entries {
		if day >= 0 && e.Day != day {
			continue
		}
		gp := GuardianPeriod{Day: e.Day, StartTime: e.StartTime, EndTime: e.EndTime, PeriodNumber: e.PeriodNumber, Label: e.Label, Type: e.Type, RoomNumber: e.RoomNumber}
		if e.Subject != nil {
			gp.Subject = &struct {
				Name string `json:"name"`
				Code string `json:"code"`
			}{e.Subject.Name, e.Subject.Code}
		}
		if e.Teacher != nil {
			gp.Teacher = &struct {
				FullName    string `json:"full_name"`
				Designation string `json:"designation"`
			}{e.Teacher.FullName, e.Teacher.Designation}
		}
		out.Periods = append(out.Periods, gp)
	}
	return out, nil
}

// ---- fees and payments (Feature 15): read-only ----

func stripInvoice(i *models.Invoice) { i.CreatedBy = nil }

func stripPayment(p *models.Payment) {
	p.RecordedBy, p.VerifiedBy, p.Remarks = nil, nil, nil
}

func stripRefund(r *models.Refund) { r.ProcessedBy = nil }

// GuardianFeeSummary is a student's fees at a glance.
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

func (p *portalRecords) feeSummary(ctx context.Context, studentID uuid.UUID) (*GuardianFeeSummary, error) {
	sum, err := p.finance.StudentFeeSummary(ctx, studentID)
	if err != nil {
		return nil, err
	}
	ledger, err := p.finance.StudentLedger(ctx, studentID, "", "", "")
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

func (p *portalRecords) invoices(ctx context.Context, studentID uuid.UUID, in ListInvoicesInput) (*InvoiceList, error) {
	in.StudentID, in.ClassID, in.SectionID, in.Search = studentID.String(), "", "", ""
	res, err := p.finance.Invoices(ctx, in)
	if err != nil {
		return nil, err
	}
	for i := range res.Invoices {
		stripInvoice(&res.Invoices[i])
	}
	return res, nil
}

// invoice is one of the student's invoices; another student's is not found.
func (p *portalRecords) invoice(ctx context.Context, studentID uuid.UUID, rawInvoice string) (*InvoiceDetail, error) {
	id, err := uuid.Parse(strings.TrimSpace(rawInvoice))
	if err != nil {
		return nil, recordNotFound("Invoice")
	}
	inv, err := p.finance.Invoice(ctx, id)
	if err != nil {
		if isNotFound(err) {
			return nil, recordNotFound("Invoice")
		}
		return nil, err
	}
	if inv.Student.ID != studentID {
		return nil, recordNotFound("Invoice")
	}
	stripInvoice(inv.Invoice)
	for i := range inv.Discounts {
		inv.Discounts[i].ApprovedBy, inv.Discounts[i].ReversedBy = nil, nil
	}
	return inv, nil
}

func (p *portalRecords) payments(ctx context.Context, studentID uuid.UUID, in ListPaymentsInput) (*PaymentList, error) {
	in.StudentID, in.AccountID, in.Search, in.Verification = studentID.String(), "", "", ""
	res, err := p.finance.Payments(ctx, in)
	if err != nil {
		return nil, err
	}
	for i := range res.Payments {
		stripPayment(&res.Payments[i])
	}
	return res, nil
}

// receipt is a receipt of the student's payment, by payment id or receipt
// number; another student's receipt is not found.
func (p *portalRecords) receipt(ctx context.Context, studentID uuid.UUID, rawReceipt string) (*Receipt, error) {
	ref := strings.TrimSpace(rawReceipt)
	var (
		r   *Receipt
		err error
	)
	if id, perr := uuid.Parse(ref); perr == nil {
		r, err = p.finance.PaymentReceipt(ctx, id)
	} else {
		r, err = p.finance.ReceiptByNumber(ctx, ref)
	}
	if err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Status == http.StatusUnprocessableEntity) {
			return nil, recordNotFound("Receipt")
		}
		return nil, err
	}
	if r.Student.ID != studentID {
		return nil, recordNotFound("Receipt")
	}
	stripPayment(r.Payment)
	for i := range r.Refunds {
		stripRefund(&r.Refunds[i])
	}
	return r, nil
}

func (p *portalRecords) feeLedger(ctx context.Context, studentID uuid.UUID, rawYear, rawFrom, rawTo string) (*StudentLedger, error) {
	return p.finance.StudentLedger(ctx, studentID, rawYear, rawFrom, rawTo)
}
