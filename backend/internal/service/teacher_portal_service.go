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

// TeacherPortalService is the teacher portal (Feature 18).
//
// Security model: the teacher is always the authenticated account. Every
// request resolves the teacher record linked to THAT account (Feature 04's
// teachers.user_id, never an id from the request) and the teacher's ACTIVE
// assignments (Feature 09). Sections, students and results are only served
// when they fall inside those assignments: a class teacher sees the whole
// section's results, a subject teacher only their own subjects'.
// Attendance marking, marks entry and submission are NOT duplicated here:
// they stay in Features 10 and 12, whose services already limit teachers to
// their assigned sections and papers.
type TeacherPortalService struct {
	repo        repository.TeacherPortalRepository
	teachers    *TeacherService
	students    *StudentService
	assignments *TeacherAssignmentService
	attendance  *AttendanceService
	exams       *ExaminationService
	results     *ResultService
	routines    *RoutineService
	users       *UserService
	activity    repository.ActivityRepository
	loc         *time.Location
	now         func() time.Time
	noticeBoard
}

// TeacherPortalDeps are the services the teacher portal uses.
type TeacherPortalDeps struct {
	Teachers    *TeacherService
	Students    *StudentService
	Assignments *TeacherAssignmentService
	Attendance  *AttendanceService
	Exams       *ExaminationService
	Results     *ResultService
	Routines    *RoutineService
	Users       *UserService
}

// NewTeacherPortalService creates the service.
func NewTeacherPortalService(repo repository.TeacherPortalRepository, d TeacherPortalDeps, activity repository.ActivityRepository, loc *time.Location) *TeacherPortalService {
	if loc == nil {
		loc = time.UTC
	}
	return &TeacherPortalService{repo: repo, teachers: d.Teachers, students: d.Students, assignments: d.Assignments, attendance: d.Attendance, exams: d.Exams,
		results: d.Results, routines: d.Routines, users: d.Users, activity: activity, loc: loc, now: time.Now}
}

func (s *TeacherPortalService) today() string { return s.now().In(s.loc).Format(models.DateLayout) }

var (
	errNoTeacherRecord = &apperror.Error{Status: http.StatusForbidden, Code: "TEACHER_RECORD_NOT_LINKED",
		Message: "Your account isn't linked to a teacher record yet. Please ask an administrator to link it."}
	errTeacherRecordInactive = &apperror.Error{Status: http.StatusForbidden, Code: "TEACHER_RECORD_INACTIVE",
		Message: "Your teacher record is inactive. Please contact the school administration."}
	errSectionNotAssigned = &apperror.Error{Status: http.StatusForbidden, Code: "SECTION_NOT_ASSIGNED",
		Message: "This section isn't one of your assigned sections."}
	errTeacherStudentNotFound = &apperror.Error{Status: http.StatusNotFound, Code: "STUDENT_NOT_FOUND",
		Message: "This student isn't in any of your assigned sections."}
)

// me resolves the signed-in teacher's own record from the account.
func (s *TeacherPortalService) me(ctx context.Context, u *models.User) (*repository.PortalTeacher, error) {
	if u == nil || u.Role != models.RoleTeacher || u.Status != models.StatusActive {
		return nil, apperror.Forbidden("Only teacher accounts can use the teacher portal.")
	}
	t, err := s.repo.TeacherForAccount(ctx, u.ID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, errNoTeacherRecord
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if t.Status != models.StatusActive {
		return nil, errTeacherRecordInactive
	}
	return t, nil
}

// ---- teaching scope (Feature 09) ----

// TeachingSection is one section the teacher is actively assigned to.
type TeachingSection struct {
	AcademicYear   models.YearRef      `json:"academic_year"`
	Class          models.ClassRef     `json:"class"`
	Section        models.SectionRef   `json:"section"`
	IsClassTeacher bool                `json:"is_class_teacher"`
	Subjects       []models.SubjectRef `json:"subjects"` // the subjects this teacher teaches here
	Enrolled       int                 `json:"enrolled"`
}

func (t *TeachingSection) teaches(subjectID uuid.UUID) bool {
	for _, sub := range t.Subjects {
		if sub.ID == subjectID {
			return true
		}
	}
	return false
}

type teachingScope struct {
	teacher  *repository.PortalTeacher
	all      []models.TeacherAssignment
	sections []*TeachingSection
	byID     map[uuid.UUID]*TeachingSection
}

func (sc *teachingScope) sectionIDs() []uuid.UUID {
	out := make([]uuid.UUID, 0, len(sc.sections))
	for _, t := range sc.sections {
		out = append(out, t.Section.ID)
	}
	return out
}

// section authorises one section id (from a path or query) against the
// teacher's ACTIVE assignments.
func (sc *teachingScope) section(raw string) (*TeachingSection, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, errSectionNotAssigned
	}
	t, ok := sc.byID[id]
	if !ok {
		return nil, errSectionNotAssigned
	}
	return t, nil
}

func (s *TeacherPortalService) scope(ctx context.Context, u *models.User) (*teachingScope, error) {
	t, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	all, err := s.assignments.ForTeacher(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	sc := &teachingScope{teacher: t, all: all, byID: map[uuid.UUID]*TeachingSection{}}
	for _, a := range all {
		if a.Status != models.StatusActive {
			continue
		}
		ts, ok := sc.byID[a.Section.ID]
		if !ok {
			ts = &TeachingSection{AcademicYear: a.AcademicYear, Class: a.Class, Section: a.Section, Subjects: []models.SubjectRef{}}
			sc.byID[a.Section.ID] = ts
			sc.sections = append(sc.sections, ts)
		}
		if a.Type == models.AssignmentClassTeacher {
			ts.IsClassTeacher = true
		} else if a.Subject != nil && !ts.teaches(a.Subject.ID) {
			ts.Subjects = append(ts.Subjects, *a.Subject)
		}
	}
	counts, err := s.repo.EnrolledCounts(ctx, sc.sectionIDs())
	if err != nil {
		return nil, apperror.Internal(err)
	}
	for _, ts := range sc.sections {
		ts.Enrolled = counts[ts.Section.ID]
		sort.Slice(ts.Subjects, func(i, j int) bool { return ts.Subjects[i].Name < ts.Subjects[j].Name })
	}
	sort.SliceStable(sc.sections, func(i, j int) bool {
		a, b := sc.sections[i], sc.sections[j]
		if a.AcademicYear.StartDate != b.AcademicYear.StartDate {
			return a.AcademicYear.StartDate > b.AcademicYear.StartDate
		}
		if a.Class.DisplayOrder != b.Class.DisplayOrder {
			return a.Class.DisplayOrder < b.Class.DisplayOrder
		}
		return a.Class.Name+a.Section.Name < b.Class.Name+b.Section.Name
	})
	return sc, nil
}

// ---- profile ----

// TeacherHeader is who the signed-in teacher is.
type TeacherHeader struct {
	ID             uuid.UUID     `json:"id"`
	EmployeeID     string        `json:"employee_id"`
	FullName       string        `json:"full_name"`
	Designation    string        `json:"designation"`
	Specialization *string       `json:"specialization"`
	Status         models.Status `json:"status"`
	PhotoURL       *string       `json:"photo_url"` // the teacher-portal photo endpoint
}

// TeacherProfile is the teacher's own record without salary, notes or
// emergency contact.
type TeacherProfile struct {
	TeacherHeader
	Gender         models.Gender         `json:"gender"`
	DateOfBirth    *string               `json:"date_of_birth"`
	Phone          string                `json:"phone"`
	Email          *string               `json:"email"`
	Address        *string               `json:"address"`
	Qualification  *string               `json:"qualification"`
	EmploymentType models.EmploymentType `json:"employment_type"`
	JoiningDate    string                `json:"joining_date"`
	Sections       []*TeachingSection    `json:"assigned_sections"`
	Subjects       []models.SubjectRef   `json:"assigned_subjects"`
	Editable       []string              `json:"editable_fields"`
}

func myTeacherPhotoURL(updated *time.Time) *string {
	if updated == nil {
		return nil
	}
	u := fmt.Sprintf("/api/v1/teacher/photo?v=%d", updated.UnixMilli())
	return &u
}

func teacherHeader(t *models.Teacher) TeacherHeader {
	return TeacherHeader{ID: t.ID, EmployeeID: t.EmployeeID, FullName: t.FullName, Designation: t.Designation, Specialization: t.Specialization,
		Status: t.Status, PhotoURL: myTeacherPhotoURL(t.PhotoUpdatedAt)}
}

func distinctSubjects(sections []*TeachingSection) []models.SubjectRef {
	seen := map[uuid.UUID]bool{}
	out := []models.SubjectRef{}
	for _, ts := range sections {
		for _, sub := range ts.Subjects {
			if !seen[sub.ID] {
				seen[sub.ID] = true
				out = append(out, sub)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Profile is the signed-in teacher's own record.
func (s *TeacherPortalService) Profile(ctx context.Context, u *models.User) (*TeacherProfile, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	t, err := s.teachers.Get(ctx, sc.teacher.ID)
	if err != nil {
		return nil, err
	}
	p := &TeacherProfile{TeacherHeader: teacherHeader(t), Gender: t.Gender, Phone: t.Phone, Email: t.Email, Address: t.Address, Qualification: t.Qualification,
		EmploymentType: t.EmploymentType, JoiningDate: t.JoiningDate.Format(models.DateLayout), Sections: sc.sections, Subjects: distinctSubjects(sc.sections),
		Editable: []string{"phone", "email", "address", "photo"}}
	if p.Sections == nil {
		p.Sections = []*TeachingSection{}
	}
	if t.DateOfBirth != nil {
		d := t.DateOfBirth.Format(models.DateLayout)
		p.DateOfBirth = &d
	}
	return p, nil
}

// TeacherContactInput is the body of PUT /teacher/profile. Only these
// fields exist (unknown fields are rejected); omitted ones stay unchanged.
type TeacherContactInput struct {
	Phone   *string `json:"phone"`
	Email   *string `json:"email"`
	Address *string `json:"address"`
}

// UpdateProfile changes the teacher's own phone, email and address. Name,
// employee ID, designation, employment, salary and assignments are official
// records that only administrators change.
func (s *TeacherPortalService) UpdateProfile(ctx context.Context, u *models.User, in TeacherContactInput) (*TeacherProfile, error) {
	me, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	t, err := s.teachers.Get(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	c := repository.TeacherContact{Phone: t.Phone, Email: t.Email, Address: t.Address}
	errs := validation.Errors{}
	changed := []string{}
	if in.Phone != nil {
		c.Phone = strings.TrimSpace(*in.Phone)
		requiredPhone(errs, "phone", "Phone", c.Phone)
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
		c.Address = optional(validation.NormalizeText(*in.Address))
		if c.Address != nil {
			validation.Text(errs, "address", "Address", *c.Address, 500, false, true)
		}
		changed = append(changed, "address")
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	if len(changed) > 0 {
		if err := s.repo.UpdateContact(ctx, me.ID, c, u.ID); err != nil {
			return nil, apperror.Internal(err)
		}
		if s.activity != nil {
			id := me.ID
			if err := s.activity.Record(ctx, models.ActivityEntry{ActorID: &u.ID, Action: models.ActivityTeacherContactUpdated, EntityType: "teacher", EntityID: &id,
				Summary: fmt.Sprintf("%s updated their contact details", t.FullName), Metadata: map[string]any{"fields": changed}}); err != nil {
				slog.Warn("could not record activity", "error", err)
			}
		}
	}
	return s.Profile(ctx, u)
}

// Photo is the teacher's own photo.
func (s *TeacherPortalService) Photo(ctx context.Context, u *models.User) (*models.Photo, error) {
	me, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	return s.teachers.Photo(ctx, me.ID)
}

// SetPhoto replaces the teacher's own photo (validated by Feature 04).
func (s *TeacherPortalService) SetPhoto(ctx context.Context, u *models.User, data []byte) (*TeacherProfile, error) {
	me, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	if _, err := s.teachers.SetPhoto(ctx, u, me.ID, data); err != nil {
		return nil, err
	}
	return s.Profile(ctx, u)
}

// RemovePhoto removes the teacher's own photo.
func (s *TeacherPortalService) RemovePhoto(ctx context.Context, u *models.User) (*TeacherProfile, error) {
	me, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	if _, err := s.teachers.RemovePhoto(ctx, u, me.ID); err != nil {
		return nil, err
	}
	return s.Profile(ctx, u)
}

// TeacherAccount is the signed-in teacher's login account.
type TeacherAccount struct {
	models.UserDTO
	Teacher TeacherHeader `json:"teacher"`
}

// Account is the teacher's own login account and record.
func (s *TeacherPortalService) Account(ctx context.Context, u *models.User) (*TeacherAccount, error) {
	me, err := s.me(ctx, u)
	if err != nil {
		return nil, err
	}
	t, err := s.teachers.Get(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	return &TeacherAccount{UserDTO: u.ToDTO(), Teacher: teacherHeader(t)}, nil
}

// TeacherAccountInput is the body of PUT /teacher/account: only the
// account's phone (passwords change through PUT /profile/password).
type TeacherAccountInput struct {
	Phone *string `json:"phone"`
}

// UpdateAccount changes the account's phone through Feature 01's rules.
func (s *TeacherPortalService) UpdateAccount(ctx context.Context, u *models.User, in TeacherAccountInput) (*TeacherAccount, error) {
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

// ---- assignments, classes and subjects ----

// ListMyAssignmentsInput filters the teacher's own assignments.
type ListMyAssignmentsInput struct {
	AcademicYearID, ClassID, SectionID, SubjectID, Type, Status string
}

// MyAssignments lists the teacher's own assignments, history included.
func (s *TeacherPortalService) MyAssignments(ctx context.Context, u *models.User, in ListMyAssignmentsInput) ([]models.TeacherAssignment, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	errs := validation.Errors{}
	year, class := optionalID(errs, "academic_year_id", in.AcademicYearID), optionalID(errs, "class_id", in.ClassID)
	section, subject := optionalID(errs, "section_id", in.SectionID), optionalID(errs, "subject_id", in.SubjectID)
	var typ *models.AssignmentType
	if raw := strings.TrimSpace(in.Type); raw != "" {
		t := models.AssignmentType(raw)
		if t != models.AssignmentClassTeacher && t != models.AssignmentSubjectTeacher {
			errs.Add("assignment_type", "Choose subject_teacher or class_teacher.")
		}
		typ = &t
	}
	var status *models.Status
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st, ok := models.ParseStatus(raw)
		if !ok {
			errs.Add("status", "Choose active or inactive.")
		}
		status = &st
	}
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out := []models.TeacherAssignment{}
	for _, a := range sc.all {
		if (year != nil && a.AcademicYear.ID != *year) || (class != nil && a.Class.ID != *class) || (section != nil && a.Section.ID != *section) ||
			(subject != nil && (a.Subject == nil || a.Subject.ID != *subject)) || (typ != nil && a.Type != *typ) || (status != nil && a.Status != *status) {
			continue
		}
		a.CreatedBy, a.UpdatedBy = nil, nil
		out = append(out, a)
	}
	return out, nil
}

// MyClasses lists the sections the teacher is actively assigned to.
func (s *TeacherPortalService) MyClasses(ctx context.Context, u *models.User) ([]*TeachingSection, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	if sc.sections == nil {
		return []*TeachingSection{}, nil
	}
	return sc.sections, nil
}

// TeachingSubject is a subject the teacher teaches, with its sections.
type TeachingSubject struct {
	Subject  models.SubjectRef  `json:"subject"`
	Sections []*TeachingSection `json:"sections"`
}

// MySubjects lists the subjects the teacher actively teaches.
func (s *TeacherPortalService) MySubjects(ctx context.Context, u *models.User) ([]TeachingSubject, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	out := []TeachingSubject{}
	for _, sub := range distinctSubjects(sc.sections) {
		ts := TeachingSubject{Subject: sub, Sections: []*TeachingSection{}}
		for _, sec := range sc.sections {
			if sec.teaches(sub.ID) {
				ts.Sections = append(ts.Sections, sec)
			}
		}
		out = append(out, ts)
	}
	return out, nil
}

// SectionOverview is one assigned section with its attendance today and
// this year (Feature 10's calculation).
type SectionOverview struct {
	*TeachingSection
	Attendance *models.AttendanceStats `json:"attendance"` // this academic year so far; nil if none
	Today      *SectionDayView         `json:"today"`      // today's session, when the year is running
}

// Section is one of the teacher's sections; another section is refused.
func (s *TeacherPortalService) Section(ctx context.Context, u *models.User, rawClass, rawSection string) (*SectionOverview, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	ts, err := sc.section(rawSection)
	if err != nil {
		return nil, err
	}
	if rawClass != "" && rawClass != ts.Class.ID.String() {
		return nil, errSectionNotAssigned
	}
	out := &SectionOverview{TeachingSection: ts}
	if rep, err := s.attendance.ClassWise(ctx, u, ReportQuery{AcademicYearID: ts.AcademicYear.ID.String(), SectionID: ts.Section.ID.String()}); err == nil && rep.Sessions > 0 {
		st := rep.Totals
		out.Attendance = &st
	}
	if ts.AcademicYear.IsCurrent {
		if day, err := s.attendance.Day(ctx, u, ReportQuery{AcademicYearID: ts.AcademicYear.ID.String(), SectionID: ts.Section.ID.String()}); err == nil {
			for i := range day.Sections {
				if day.Sections[i].Section.ID == ts.Section.ID {
					out.Today = &day.Sections[i]
				}
			}
		}
	}
	return out, nil
}

// ---- students ----

// TeacherStudentView is a student of one of the teacher's sections, with
// only what a teacher needs (no guardian contacts, fees or payments).
type TeacherStudentView struct {
	ID              uuid.UUID               `json:"id"`
	AdmissionNumber string                  `json:"admission_number"`
	FullName        string                  `json:"full_name"`
	PhotoURL        *string                 `json:"photo_url"` // the teacher-scoped photo endpoint
	EnrollmentID    uuid.UUID               `json:"enrollment_id"`
	RollNumber      int                     `json:"roll_number"`
	Status          models.EnrollmentStatus `json:"enrollment_status"`
	AcademicYear    models.YearRef          `json:"academic_year"`
	Class           models.ClassRef         `json:"class"`
	Section         models.SectionRef       `json:"section"`
}

func teacherStudentView(t repository.TeacherStudent) TeacherStudentView {
	v := TeacherStudentView{ID: t.StudentID, AdmissionNumber: t.Admission, FullName: t.FullName, EnrollmentID: t.EnrollmentID, RollNumber: t.RollNumber,
		Status: t.Status, AcademicYear: t.AcademicYear, Class: t.Class, Section: t.Section}
	if t.PhotoUpdatedAt != nil {
		u := fmt.Sprintf("/api/v1/teacher/students/%s/photo?v=%d", t.StudentID, t.PhotoUpdatedAt.UnixMilli())
		v.PhotoURL = &u
	}
	return v
}

// TeacherStudentList is a page of students.
type TeacherStudentList struct {
	Students              []TeacherStudentView
	Total, Page, PageSize int
}

// ListMyStudentsInput filters the teacher's students.
type ListMyStudentsInput struct {
	SectionID, Search, Status string
	Page, PageSize            int
}

// MyStudents lists the students of the teacher's sections (or one of them).
func (s *TeacherPortalService) MyStudents(ctx context.Context, u *models.User, in ListMyStudentsInput) (*TeacherStudentList, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	f := repository.TeacherStudentFilter{SectionIDs: sc.sectionIDs(), Search: strings.TrimSpace(in.Search)}
	if strings.TrimSpace(in.SectionID) != "" {
		ts, err := sc.section(in.SectionID)
		if err != nil {
			return nil, err
		}
		f.SectionIDs = []uuid.UUID{ts.Section.ID}
	}
	errs := validation.Errors{}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		st, ok := models.ParseEnrollmentStatus(raw)
		if !ok {
			errs.Add("status", "Choose a valid enrollment status.")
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
	list, total, err := s.repo.Students(ctx, f)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out := &TeacherStudentList{Students: make([]TeacherStudentView, 0, len(list)), Total: total, Page: f.Page, PageSize: f.PageSize}
	for _, t := range list {
		out.Students = append(out.Students, teacherStudentView(t))
	}
	return out, nil
}

// student authorises one student: enrolled in one of the teacher's ACTIVE
// sections, or not found.
func (s *TeacherPortalService) student(ctx context.Context, sc *teachingScope, raw string) (*repository.TeacherStudent, *TeachingSection, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, nil, errTeacherStudentNotFound
	}
	t, err := s.repo.StudentInSections(ctx, id, sc.sectionIDs())
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, errTeacherStudentNotFound
	}
	if err != nil {
		return nil, nil, apperror.Internal(err)
	}
	return t, sc.byID[t.Section.ID], nil
}

// TeacherResultView is a published result as a teacher may see it: class
// teachers see every subject, subject teachers only their own subjects (and
// not the overall GPA, which depends on other teachers' subjects).
type TeacherResultView struct {
	ID              uuid.UUID              `json:"id"`
	ExaminationID   uuid.UUID              `json:"examination_id"`
	Student         models.StudentRef      `json:"student"`
	Class           models.ClassRef        `json:"class"`
	Section         models.SectionRef      `json:"section"`
	RollNumber      int                    `json:"roll_number"`
	Scope           string                 `json:"scope"` // class or subjects
	Subjects        int                    `json:"subjects,omitempty"`
	FailedSubjects  int                    `json:"failed_subjects,omitempty"`
	TotalObtained   *models.Marks          `json:"total_obtained,omitempty"`
	TotalFull       *models.Marks          `json:"total_full,omitempty"`
	Percentage      *models.Marks          `json:"percentage,omitempty"`
	GPA             *models.Marks          `json:"gpa,omitempty"`
	Grade           string                 `json:"overall_grade,omitempty"`
	Passed          *bool                  `json:"passed,omitempty"`
	ClassPosition   *int                   `json:"class_position,omitempty"`
	SectionPosition *int                   `json:"section_position,omitempty"`
	PublishedAt     *time.Time             `json:"published_at"`
	SubjectResults  []models.SubjectResult `json:"subject_results"`
}

func teacherResult(r models.ExamResult, ts *TeachingSection) TeacherResultView {
	r.Student.PhotoURL = nil
	v := TeacherResultView{ID: r.ID, ExaminationID: r.ExaminationID, Student: r.Student, Class: r.Class, Section: r.Section, RollNumber: r.RollNumber,
		PublishedAt: r.PublishedAt, SubjectResults: []models.SubjectResult{}}
	if ts.IsClassTeacher {
		v.Scope = "class"
		v.Subjects, v.FailedSubjects, v.Grade, v.ClassPosition, v.SectionPosition = r.Subjects, r.FailedSubjects, r.Grade, r.ClassPosition, r.SectionPosition
		v.TotalObtained, v.TotalFull, v.Percentage, v.GPA, v.Passed = &r.TotalObtained, &r.TotalFull, &r.Percentage, &r.GPA, &r.Passed
		v.SubjectResults = append(v.SubjectResults, r.SubjectResults...)
		return v
	}
	v.Scope = "subjects"
	for _, sr := range r.SubjectResults {
		if ts.teaches(sr.SubjectID) {
			v.SubjectResults = append(v.SubjectResults, sr)
		}
	}
	return v
}

// TeacherStudentDetail is one student of the teacher's sections.
type TeacherStudentDetail struct {
	TeacherStudentView
	TeachingSection *TeachingSection           `json:"teaching"`
	Attendance      *GuardianAttendanceSummary `json:"attendance"`
	Results         []TeacherExamResult        `json:"results"`
}

// TeacherExamResult is a published result with its examination.
type TeacherExamResult struct {
	Examination *GuardianExam `json:"examination"`
	TeacherResultView
}

// Student is one student of the teacher's sections: enrollment, the
// section's attendance summary and published results within the teacher's
// scope. A student outside the teacher's sections is not found.
func (s *TeacherPortalService) Student(ctx context.Context, u *models.User, rawStudent string) (*TeacherStudentDetail, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	t, ts, err := s.student(ctx, sc, rawStudent)
	if err != nil {
		return nil, err
	}
	out := &TeacherStudentDetail{TeacherStudentView: teacherStudentView(*t), TeachingSection: ts, Results: []TeacherExamResult{}}
	sum, err := s.attendance.StudentSummary(ctx, t.StudentID, t.AcademicYear.ID.String())
	if err != nil {
		return nil, err
	}
	out.Attendance = &GuardianAttendanceSummary{AcademicYears: []models.YearRef{t.AcademicYear}, AcademicYear: sum.AcademicYear, Stats: sum.Stats,
		Months: sum.Months, Recent: guardianAttendance(sum.Recent)}
	list, err := s.results.StudentResults(ctx, t.StudentID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		r := list[i]
		if !published(&r) || r.Section.ID != ts.Section.ID {
			continue
		}
		full, err := s.results.Result(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		v := teacherResult(*full, ts)
		if v.Scope == "subjects" && len(v.SubjectResults) == 0 {
			continue
		}
		var exam *GuardianExam
		if x, err := s.exams.repo.GetByID(ctx, r.ExaminationID); err == nil {
			g := guardianExam(x)
			exam = &g
		}
		out.Results = append(out.Results, TeacherExamResult{Examination: exam, TeacherResultView: v})
	}
	return out, nil
}

// StudentPhoto is the photo of a student in the teacher's sections.
func (s *TeacherPortalService) StudentPhoto(ctx context.Context, u *models.User, rawStudent string) (*models.Photo, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	t, _, err := s.student(ctx, sc, rawStudent)
	if err != nil {
		return nil, err
	}
	return s.students.Photo(ctx, t.StudentID)
}

// ---- routine (Feature 13, published only) ----

// Routine is the teacher's published weekly teaching schedule; with a day
// (0–6 or "today") only that day.
func (s *TeacherPortalService) Routine(ctx context.Context, u *models.User, rawYear, rawDay string) (*TeacherSchedule, error) {
	if _, err := s.me(ctx, u); err != nil {
		return nil, err
	}
	day := -1
	switch raw := strings.TrimSpace(strings.ToLower(rawDay)); raw {
	case "":
	case "today":
		day = int(s.now().In(s.loc).Weekday())
	default:
		if _, err := fmt.Sscanf(raw, "%d", &day); err != nil || day < 0 || day > 6 || fmt.Sprint(day) != raw {
			return nil, apperror.Validation(map[string]string{"day": "Choose a day from 0 (Sunday) to 6 (Saturday), or today."})
		}
	}
	rt, err := s.routines.MyRoutine(ctx, u, rawYear)
	if err != nil {
		return nil, err
	}
	rt.Items = s.withBreaks(ctx, rt.Items)
	if day >= 0 {
		items := []models.ScheduleItem{}
		for _, it := range rt.Items {
			if it.Day == day {
				items = append(items, it)
			}
		}
		rt.Items = items
	}
	sort.SliceStable(rt.Items, func(i, j int) bool {
		if rt.Items[i].Day != rt.Items[j].Day {
			return rt.Items[i].Day < rt.Items[j].Day
		}
		return rt.Items[i].StartTime < rt.Items[j].StartTime
	})
	return rt, nil
}

// withBreaks adds the break periods of the published routines the
// teacher's periods come from, on the days the teacher teaches that
// section and within the span of their periods there (breaks belong to
// the section's routine, not to a teacher, so Feature 13's teacher
// schedule leaves them out).
func (s *TeacherPortalService) withBreaks(ctx context.Context, items []models.ScheduleItem) []models.ScheduleItem {
	type span struct{ from, to string }
	type key struct {
		routine uuid.UUID
		day     int
	}
	spans := map[key]*span{}
	sections := map[uuid.UUID]uuid.UUID{} // routine → section
	for _, it := range items {
		k := key{it.Routine.ID, it.Day}
		sp, ok := spans[k]
		if !ok {
			sp = &span{it.StartTime, it.EndTime}
			spans[k] = sp
		}
		if it.StartTime < sp.from {
			sp.from = it.StartTime
		}
		if it.EndTime > sp.to {
			sp.to = it.EndTime
		}
		sections[it.Routine.ID] = it.Section.ID
	}
	out := append([]models.ScheduleItem{}, items...)
	for routineID, sectionID := range sections {
		rt, err := s.routines.SectionRoutine(ctx, sectionID)
		if err != nil || rt.ID != routineID || rt.Status != models.RoutinePublished {
			continue
		}
		for _, e := range rt.Entries {
			sp, ok := spans[key{routineID, e.Day}]
			if e.Type != models.EntryBreak || !ok || e.StartTime < sp.from || e.EndTime > sp.to {
				continue
			}
			out = append(out, models.ScheduleItem{RoutineEntry: e, Routine: models.RoutineRef{ID: rt.ID, Name: rt.Name, Status: rt.Status},
				AcademicYear: rt.AcademicYear, Class: rt.Class, Section: rt.Section})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Day != out[j].Day {
			return out[i].Day < out[j].Day
		}
		return out[i].StartTime < out[j].StartTime
	})
	return out
}

// ---- examinations (Feature 11) and marks status (Feature 12) ----

// Examinations lists the published (or past) examinations of the classes
// the teacher teaches.
func (s *TeacherPortalService) Examinations(ctx context.Context, u *models.User, in ListExamsInput) (*ListExamsResult, string, error) {
	if _, err := s.me(ctx, u); err != nil {
		return nil, "", err
	}
	return s.exams.TeacherExams(ctx, u, in)
}

// ExamTimetable is an examination's timetable for the teacher's classes.
func (s *TeacherPortalService) ExamTimetable(ctx context.Context, u *models.User, rawExam string) (*Timetable, error) {
	if _, err := s.me(ctx, u); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(strings.TrimSpace(rawExam))
	if err != nil {
		return nil, errExamNotFound
	}
	return s.exams.Timetable(ctx, u, id, "", "")
}

// MarksExam is an examination with the teacher's mark sheets in it.
type MarksExam struct {
	Examination models.Examination `json:"examination"`
	Sheets      []models.MarkSheet `json:"sheets"`
}

// Marks lists the teacher's mark sheets (their papers in their sections)
// with their status, for an academic year (default: every year).
func (s *TeacherPortalService) Marks(ctx context.Context, u *models.User, rawYear string) ([]MarksExam, error) {
	if _, err := s.me(ctx, u); err != nil {
		return nil, err
	}
	exams, _, err := s.results.MarkExams(ctx, u, rawYear)
	if err != nil {
		return nil, err
	}
	out := []MarksExam{}
	for _, x := range exams {
		sheets, err := s.results.Sheets(ctx, u, x.ID)
		if err != nil {
			return nil, err
		}
		// The overview only carries each sheet's status; started sheets get
		// their submission, verification and "returned" details from the
		// sheet itself (same teacher-scoped Feature 12 read).
		for i := range sheets {
			if !sheets[i].Started {
				continue
			}
			v, err := s.results.Sheet(ctx, u, sheets[i].Paper.ScheduleID, sheets[i].Section.ID.String())
			if err != nil {
				return nil, err
			}
			full := v.Sheet
			full.Students, full.Marked, full.Absent = sheets[i].Students, sheets[i].Marked, sheets[i].Absent
			sheets[i] = full
		}
		out = append(out, MarksExam{Examination: x, Sheets: sheets})
	}
	return out, nil
}

// ---- published results (Feature 12) ----

// SectionResultSummary is one examination's published results in one of
// the teacher's sections.
type SectionResultSummary struct {
	Examination GuardianExam        `json:"examination"`
	Class       models.ClassRef     `json:"class"`
	Section     models.SectionRef   `json:"section"`
	Scope       string              `json:"scope"` // class or subjects
	Subjects    []models.SubjectRef `json:"subjects"`
	Students    int                 `json:"students"`
	Passed      int                 `json:"passed"` // overall (class) or in all of the teacher's subjects
	Failed      int                 `json:"failed"`
	PublishedAt *time.Time          `json:"published_at"`
}

func summarise(x GuardianExam, ts *TeachingSection, rows []TeacherResultView) SectionResultSummary {
	sum := SectionResultSummary{Examination: x, Class: ts.Class, Section: ts.Section, Scope: "subjects", Subjects: ts.Subjects}
	if ts.IsClassTeacher {
		sum.Scope = "class"
	}
	for _, r := range rows {
		sum.Students++
		if sum.PublishedAt == nil || (r.PublishedAt != nil && r.PublishedAt.After(*sum.PublishedAt)) {
			sum.PublishedAt = r.PublishedAt
		}
		ok := true
		if r.Passed != nil {
			ok = *r.Passed
		} else {
			for _, sr := range r.SubjectResults {
				ok = ok && sr.Passed
			}
		}
		if ok {
			sum.Passed++
		} else {
			sum.Failed++
		}
	}
	return sum
}

func (s *TeacherPortalService) sectionResults(ctx context.Context, examID uuid.UUID, ts *TeachingSection) ([]TeacherResultView, error) {
	list, err := s.results.PublishedResults(ctx, examID)
	if err != nil {
		return nil, err
	}
	out := []TeacherResultView{}
	for _, r := range list {
		if r.Section.ID != ts.Section.ID {
			continue
		}
		v := teacherResult(r, ts)
		if v.Scope == "subjects" && len(v.SubjectResults) == 0 {
			continue
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].RollNumber < out[j].RollNumber })
	return out, nil
}

// Results summarises published results in the teacher's active sections
// (optionally one academic year).
func (s *TeacherPortalService) Results(ctx context.Context, u *models.User, rawYear string) ([]SectionResultSummary, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	out := []SectionResultSummary{}
	exams, _, err := s.exams.TeacherExams(ctx, u, ListExamsInput{AcademicYearID: rawYear, PageSize: MaxPageSize})
	if err != nil {
		return nil, err
	}
	for i := range exams.Exams {
		x := exams.Exams[i]
		g := guardianExam(&x)
		for _, ts := range sc.sections {
			if ts.AcademicYear.ID != x.AcademicYear.ID {
				continue
			}
			rows, err := s.sectionResults(ctx, x.ID, ts)
			if err != nil {
				return nil, err
			}
			if len(rows) > 0 {
				out = append(out, summarise(g, ts, rows))
			}
		}
	}
	return out, nil
}

// SectionResults is one examination's published results in one of the
// teacher's sections.
type SectionResults struct {
	SectionResultSummary
	Results []TeacherResultView `json:"results"`
}

// SectionResults lists an examination's published results in one of the
// teacher's sections (whole results for class teachers, own subjects for
// subject teachers).
func (s *TeacherPortalService) SectionResults(ctx context.Context, u *models.User, rawExam, rawSection string) (*SectionResults, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	ts, err := sc.section(rawSection)
	if err != nil {
		return nil, err
	}
	examID, err := uuid.Parse(strings.TrimSpace(rawExam))
	if err != nil {
		return nil, errExamNotFound
	}
	x, err := s.exams.repo.GetByID(ctx, examID)
	if err != nil || x.Status == models.ExamDraft {
		return nil, errExamNotFound
	}
	rows, err := s.sectionResults(ctx, examID, ts)
	if err != nil {
		return nil, err
	}
	return &SectionResults{SectionResultSummary: summarise(guardianExam(x), ts, rows), Results: rows}, nil
}

// Result is one published result of a student in the teacher's sections,
// limited to the teacher's scope. Anything else is not found.
func (s *TeacherPortalService) Result(ctx context.Context, u *models.User, rawResult string) (*TeacherExamResult, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(strings.TrimSpace(rawResult))
	if err != nil {
		return nil, recordNotFound("Result")
	}
	r, err := s.results.Result(ctx, id)
	if err != nil {
		if isNotFound(err) {
			return nil, recordNotFound("Result")
		}
		return nil, err
	}
	ts, ok := sc.byID[r.Section.ID]
	if !ok || !published(r) {
		return nil, recordNotFound("Result")
	}
	v := teacherResult(*r, ts)
	if v.Scope == "subjects" && len(v.SubjectResults) == 0 {
		return nil, recordNotFound("Result")
	}
	out := &TeacherExamResult{TeacherResultView: v}
	if x, err := s.exams.repo.GetByID(ctx, r.ExaminationID); err == nil {
		g := guardianExam(x)
		out.Examination = &g
	}
	return out, nil
}

// ---- dashboard ----

// PendingSheet is a mark sheet still waiting for the teacher.
type PendingSheet struct {
	Examination models.Examination `json:"examination"`
	Sheet       models.MarkSheet   `json:"sheet"`
}

// TeacherCounts are the dashboard's headline numbers.
type TeacherCounts struct {
	Classes            int `json:"classes"`
	Sections           int `json:"sections"`
	Subjects           int `json:"subjects"`
	Students           int `json:"students"`
	TodayPeriods       int `json:"today_periods"`
	PendingMarks       int `json:"pending_marks"`
	AttendanceDone     int `json:"attendance_done_today"`
	AttendanceSections int `json:"attendance_sections_today"`
}

// TeacherActivity is one recent event from the teacher's records.
type TeacherActivity struct {
	Kind   string    `json:"kind"` // marks_submitted, marks_returned, result_published, attendance_saved
	At     time.Time `json:"at"`
	Title  string    `json:"title"`
	Detail string    `json:"detail"`
	RefID  string    `json:"ref_id"`
}

// TeacherDashboard is the teacher portal's home.
type TeacherDashboard struct {
	Teacher       TeacherHeader                           `json:"teacher"`
	AcademicYear  *models.YearRef                         `json:"academic_year"`
	Today         string                                  `json:"today"`
	Weekday       int                                     `json:"weekday"`
	Now           string                                  `json:"now"` // HH:MM, school time
	Counts        TeacherCounts                           `json:"counts"`
	TodaySchedule []models.ScheduleItem                   `json:"today_schedule"`
	Upcoming      []models.ScheduleItem                   `json:"upcoming_periods"` // the next periods after now, this week
	Attendance    []SectionDayView                        `json:"attendance_today"`
	PendingMarks  []PendingSheet                          `json:"pending_marks"`
	UpcomingExams []models.Examination                    `json:"upcoming_exams"`
	Results       []SectionResultSummary                  `json:"recent_results"`
	Activity      []TeacherActivity                       `json:"recent_activity"`
	Notices       models.Section[[]repository.UserNotice] `json:"notices"`
}

// Dashboard aggregates the teacher's home page from real records.
func (s *TeacherPortalService) Dashboard(ctx context.Context, u *models.User) (*TeacherDashboard, error) {
	sc, err := s.scope(ctx, u)
	if err != nil {
		return nil, err
	}
	t, err := s.teachers.Get(ctx, sc.teacher.ID)
	if err != nil {
		return nil, err
	}
	now := s.now().In(s.loc)
	out := &TeacherDashboard{Teacher: teacherHeader(t), Today: s.today(), Weekday: int(now.Weekday()), Now: now.Format("15:04"),
		TodaySchedule: []models.ScheduleItem{}, Upcoming: []models.ScheduleItem{}, Attendance: []SectionDayView{}, PendingMarks: []PendingSheet{},
		UpcomingExams: []models.Examination{}, Activity: []TeacherActivity{}, Notices: s.recentNotices(ctx, u)}

	classes := map[uuid.UUID]bool{}
	for _, ts := range sc.sections {
		if !ts.AcademicYear.IsCurrent {
			continue
		}
		if out.AcademicYear == nil {
			y := ts.AcademicYear
			out.AcademicYear = &y
		}
		classes[ts.Class.ID] = true
		out.Counts.Sections++
		out.Counts.Students += ts.Enrolled
	}
	current := []*TeachingSection{}
	for _, ts := range sc.sections {
		if ts.AcademicYear.IsCurrent {
			current = append(current, ts)
		}
	}
	out.Counts.Classes, out.Counts.Subjects = len(classes), len(distinctSubjects(current))

	rt, err := s.routines.MyRoutine(ctx, u, "")
	if err != nil {
		return nil, err
	}
	if out.AcademicYear == nil {
		out.AcademicYear = rt.AcademicYear
	}
	items := s.withBreaks(ctx, rt.Items)
	nowHM := now.Format("15:04")
	for _, it := range items {
		if it.Day == out.Weekday {
			out.TodaySchedule = append(out.TodaySchedule, it)
			if it.Type != models.EntryBreak {
				out.Counts.TodayPeriods++
			}
		}
	}
	// Upcoming: the rest of today, then the following days of the week.
	for offset := 0; offset < 7 && len(out.Upcoming) < 5; offset++ {
		d := (out.Weekday + offset) % 7
		for _, it := range items {
			if it.Day != d || it.Type == models.EntryBreak || (offset == 0 && it.EndTime <= nowHM) {
				continue
			}
			if len(out.Upcoming) < 5 {
				out.Upcoming = append(out.Upcoming, it)
			}
		}
	}

	if out.Counts.Sections > 0 && out.AcademicYear != nil && out.Today >= out.AcademicYear.StartDate && out.Today <= out.AcademicYear.EndDate {
		day, err := s.attendance.Day(ctx, u, ReportQuery{AcademicYearID: out.AcademicYear.ID.String()})
		if err != nil {
			return nil, err
		}
		for _, sv := range day.Sections {
			if _, ok := sc.byID[sv.Section.ID]; !ok {
				continue
			}
			out.Attendance = append(out.Attendance, sv)
			out.Counts.AttendanceSections++
			if sv.State == DayComplete {
				out.Counts.AttendanceDone++
			}
			if sv.LastSavedAt != nil {
				out.Activity = append(out.Activity, TeacherActivity{Kind: "attendance_saved", At: *sv.LastSavedAt,
					Title: fmt.Sprintf("Attendance saved: %s – %s", sv.Class.Name, sv.Section.Name), Detail: fmt.Sprintf("%d present · %d absent", sv.Present, sv.Absent), RefID: sv.Section.ID.String()})
			}
		}
	}

	yearID := ""
	if out.AcademicYear != nil {
		yearID = out.AcademicYear.ID.String()
	}
	marks, err := s.Marks(ctx, u, yearID)
	if err != nil {
		return nil, err
	}
	for _, m := range marks {
		for _, sh := range m.Sheets {
			if sh.Status == models.SheetDraft {
				out.PendingMarks = append(out.PendingMarks, PendingSheet{Examination: m.Examination, Sheet: sh})
				if sh.ReopenedAt != nil {
					out.Activity = append(out.Activity, TeacherActivity{Kind: "marks_returned", At: *sh.ReopenedAt,
						Title: fmt.Sprintf("Marks returned: %s · %s", sh.Paper.Subject.Name, sh.Section.Name), Detail: strOrEmpty(sh.ReopenReason), RefID: sh.Paper.ScheduleID.String()})
				}
			}
			if sh.SubmittedAt != nil && sh.Status != models.SheetDraft && sh.SubmittedBy != nil && sh.SubmittedBy.ID == u.ID {
				out.Activity = append(out.Activity, TeacherActivity{Kind: "marks_submitted", At: *sh.SubmittedAt,
					Title: fmt.Sprintf("Marks submitted: %s · %s", sh.Paper.Subject.Name, sh.Section.Name), Detail: m.Examination.Name + " · " + string(sh.Status), RefID: sh.Paper.ScheduleID.String()})
			}
		}
	}
	out.Counts.PendingMarks = len(out.PendingMarks)

	if yearID != "" {
		up, _, err := s.exams.TeacherExams(ctx, u, ListExamsInput{AcademicYearID: yearID, From: out.Today, Status: string(models.ExamPublished), PageSize: 5})
		if err != nil {
			return nil, err
		}
		out.UpcomingExams = up.Exams
		res, err := s.Results(ctx, u, yearID)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(res, func(i, j int) bool { return timeOf(res[i].PublishedAt).After(timeOf(res[j].PublishedAt)) })
		if len(res) > 4 {
			res = res[:4]
		}
		out.Results = res
		for _, r := range res {
			if r.PublishedAt != nil {
				out.Activity = append(out.Activity, TeacherActivity{Kind: "result_published", At: *r.PublishedAt,
					Title: fmt.Sprintf("Results published: %s", r.Examination.Name), Detail: fmt.Sprintf("%s – %s · %d passed, %d failed", r.Class.Name, r.Section.Name, r.Passed, r.Failed),
					RefID: r.Examination.ID.String() + "/" + r.Section.ID.String()})
			}
		}
	}
	if out.Results == nil {
		out.Results = []SectionResultSummary{}
	}
	sort.SliceStable(out.Activity, func(i, j int) bool { return out.Activity[i].At.After(out.Activity[j].At) })
	if len(out.Activity) > 8 {
		out.Activity = out.Activity[:8]
	}
	return out, nil
}

func strOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func timeOf(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// Notices is the teacher's notices; Feature 19 isn't built yet.
func (s *TeacherPortalService) Notices(ctx context.Context, u *models.User, in UserNoticesInput) (*UserNoticeList, error) {
	if _, err := s.me(ctx, u); err != nil {
		return nil, err
	}
	return s.board(ctx, u, in)
}
