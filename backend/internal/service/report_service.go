package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/validation"
)

// Report column types tell the client (and the CSV writer) how to format values.
const (
	ColText     = "text"
	ColNumber   = "number"
	ColMoney    = "money"   // BDT decimal string
	ColPercent  = "percent" // number or null (N/A)
	ColDecimal  = "decimal" // marks / GPA
	ColDate     = "date"
	ColDateTime = "datetime"
	ColStatus   = "status"
	ColBool     = "bool"
)

// ReportColumn describes one column.
type ReportColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
}

// ReportStat is one summary figure.
type ReportStat struct {
	Label string `json:"label"`
	Value any    `json:"value"`
	Type  string `json:"type"`
}

// AppliedFilter is a filter in effect, for headers and printouts.
type AppliedFilter struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// ReportChart asks the client to chart a numeric column by a label column.
type ReportChart struct {
	X      string `json:"x"`
	Y      string `json:"y"`
	YLabel string `json:"y_label"`
	Type   string `json:"type"` // percent or number or money
}

// ReportFilterDef describes a filter a report accepts.
type ReportFilterDef struct {
	Key      string                 `json:"key"`
	Label    string                 `json:"label"`
	Type     string                 `json:"type"` // year, class, section, date, month, exam, student, teacher, subject, account, notice_category, expense_category, select, search
	Options  []models.SettingOption `json:"options,omitempty"`
	Required bool                   `json:"required"`
	Default  string                 `json:"default,omitempty"`
}

// ReportDef is one report of the catalogue.
type ReportDef struct {
	Key         string            `json:"key"`
	Title       string            `json:"title"`
	Category    string            `json:"category"`
	Description string            `json:"description"`
	Source      string            `json:"source"` // the module whose records it reads
	Filters     []ReportFilterDef `json:"filters"`
	Columns     []ReportColumn    `json:"columns"`
	Paged       bool              `json:"paged"`
	yearDefault bool
	run         func(ctx context.Context, r *reportRun) error
}

// ReportTable is a generated report.
type ReportTable struct {
	Key         string           `json:"key"`
	Title       string           `json:"title"`
	Category    string           `json:"category"`
	Description string           `json:"description"`
	Source      string           `json:"source"`
	Columns     []ReportColumn   `json:"columns"`
	Rows        []map[string]any `json:"rows"`
	Summary     []ReportStat     `json:"summary"`
	Notes       []string         `json:"notes"`
	Filters     []AppliedFilter  `json:"filters"`
	Chart       *ReportChart     `json:"chart"`
	Paged       bool             `json:"paged"`
	Page        int              `json:"page"`
	PageSize    int              `json:"page_size"`
	Total       int              `json:"total"`
	GeneratedAt time.Time        `json:"generated_at"`
}

// ReportCategory groups the catalogue.
type ReportCategory struct {
	Key     string      `json:"key"`
	Title   string      `json:"title"`
	Reports []ReportDef `json:"reports"`
}

type reportRun struct {
	s      *ReportService
	actor  *models.User
	raw    map[string]string
	f      repository.ReportFilter
	page   int
	size   int
	export bool
	out    *ReportTable
}

const (
	maxReportExportRows = 20000
	maxUnpagedRows      = 5000
	reportPageLimit     = 100
)

// ReportService builds reports from the existing modules' services and records.
type ReportService struct {
	repo       repository.ReportRepository
	sys        repository.SystemRepository
	attendance *AttendanceService
	finance    *FinanceService
	results    *ResultService
	promotions *PromotionService
	notices    *NoticeService
	now        func() time.Time
	defs       []ReportDef
	byKey      map[string]*ReportDef
}

// NewReportService creates the report service.
func NewReportService(repo repository.ReportRepository, sys repository.SystemRepository, attendance *AttendanceService, finance *FinanceService,
	results *ResultService, promotions *PromotionService, notices *NoticeService) *ReportService {
	s := &ReportService{repo: repo, sys: sys, attendance: attendance, finance: finance, results: results, promotions: promotions, notices: notices, now: time.Now}
	s.defs = reportCatalog()
	s.byKey = map[string]*ReportDef{}
	for i := range s.defs {
		s.byKey[s.defs[i].Key] = &s.defs[i]
	}
	return s
}

var reportCategories = []struct{ Key, Title string }{
	{"students", "Students & enrollment"}, {"teachers", "Teachers"}, {"attendance", "Attendance"}, {"examinations", "Examinations & results"},
	{"routines", "Class routines"}, {"finance", "Finance"}, {"accounts", "Guardian & student accounts"}, {"notices", "Notices & notifications"},
}

// Catalog lists the reports by category.
func (s *ReportService) Catalog() []ReportCategory {
	out := []ReportCategory{}
	for _, c := range reportCategories {
		rc := ReportCategory{Key: c.Key, Title: c.Title, Reports: []ReportDef{}}
		for _, d := range s.defs {
			if d.Category == c.Key {
				rc.Reports = append(rc.Reports, d)
			}
		}
		out = append(out, rc)
	}
	return out
}

// ---- filter parsing ----

var filterLabels = map[string]string{"academic_year_id": "Academic year", "class_id": "Class", "section_id": "Section", "student_id": "Student",
	"teacher_id": "Teacher", "subject_id": "Subject", "examination_id": "Examination", "account_id": "Account", "category_id": "Category"}

func (s *ReportService) parse(ctx context.Context, def *ReportDef, raw map[string]string) (repository.ReportFilter, []AppliedFilter, error) {
	errs := validation.Errors{}
	f := repository.ReportFilter{}
	applied := []AppliedFilter{}
	ids := map[string]uuid.UUID{}
	allowed := map[string]ReportFilterDef{}
	for _, fd := range def.Filters {
		allowed[fd.Key] = fd
	}
	clean := map[string]string{}
	for k, v := range raw {
		if _, ok := allowed[k]; ok {
			clean[k] = strings.TrimSpace(v)
		}
	}
	if def.yearDefault && clean["academic_year_id"] == "" {
		y, err := s.sys.CurrentYear(ctx)
		if err != nil {
			return f, nil, apperror.Internal(err)
		}
		if y != nil {
			clean["academic_year_id"] = y.ID.String()
		}
	}
	for _, fd := range def.Filters {
		v := clean[fd.Key]
		if v == "" && fd.Default != "" {
			v = fd.Default
			clean[fd.Key] = v
		}
		if v == "" {
			if fd.Required {
				errs.Add(fd.Key, "Choose "+strings.ToLower(fd.Label)+".")
			}
			continue
		}
		switch fd.Type {
		case "year", "class", "section", "exam", "student", "teacher", "subject", "account", "notice_category", "expense_category":
			id := optionalID(errs, fd.Key, v)
			if id == nil {
				continue
			}
			ids[fd.Key] = *id
			switch fd.Key {
			case "academic_year_id":
				f.YearID = id
			case "class_id":
				f.ClassID = id
			case "section_id":
				f.SectionID = id
			case "student_id":
				f.StudentID = id
			case "teacher_id":
				f.TeacherID = id
			case "subject_id":
				f.SubjectID = id
			case "examination_id":
				f.ExamID = id
			case "category_id", "account_id":
				if fd.Key == "category_id" {
					f.CategoryID = id
				}
			}
		case "date":
			d := parseOptionalDate(errs, fd.Key, v)
			if d == nil {
				continue
			}
			switch fd.Key {
			case "from":
				f.From = d
			case "to":
				f.To = d
			}
			applied = append(applied, AppliedFilter{Key: fd.Key, Label: fd.Label, Value: v})
		case "month":
			if _, err := time.Parse("2006-01", v); err != nil {
				errs.Add(fd.Key, "Choose a month (YYYY-MM).")
				continue
			}
			applied = append(applied, AppliedFilter{Key: fd.Key, Label: fd.Label, Value: v})
		case "select":
			label := ""
			for _, o := range fd.Options {
				if fmt.Sprint(o.Value) == v {
					label = o.Label
				}
			}
			if label == "" {
				errs.Add(fd.Key, "Choose one of the listed options.")
				continue
			}
			switch fd.Key {
			case "status":
				f.Status = v
			case "gender":
				f.Gender = v
			case "admission_type":
				f.AdmissionType = v
			case "employment_type":
				f.EmploymentType = v
			case "assignment_type":
				f.AssignmentType = v
			case "priority":
				f.Priority = v
			case "role":
				f.Role = v
			case "linked":
				f.Linked = v
			case "visibility":
				f.Visibility = v
			case "day":
				d, _ := strconv.Atoi(v)
				f.Day = &d
			}
			applied = append(applied, AppliedFilter{Key: fd.Key, Label: fd.Label, Value: label})
		case "search", "text":
			if len([]rune(v)) > maxSearchLength {
				errs.Add(fd.Key, "Search must be at most 100 characters.")
				continue
			}
			if fd.Key == "designation" {
				f.Designation = v
			} else {
				f.Search = v
			}
			applied = append(applied, AppliedFilter{Key: fd.Key, Label: fd.Label, Value: v})
		}
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		errs.Add("to", "The end date must be on or after the start date.")
	}
	if errs.Any() {
		return f, nil, apperror.Validation(errs)
	}
	names, err := s.repo.Names(ctx, ids)
	if err != nil {
		return f, nil, apperror.Internal(err)
	}
	idApplied := []AppliedFilter{}
	for _, fd := range def.Filters {
		if _, ok := ids[fd.Key]; !ok {
			continue
		}
		name, ok := names[fd.Key]
		if !ok {
			return f, nil, apperror.Validation(map[string]string{fd.Key: fd.Label + " doesn't exist."})
		}
		idApplied = append(idApplied, AppliedFilter{Key: fd.Key, Label: filterLabels[fd.Key], Value: name})
	}
	for k, v := range clean {
		raw[k] = v
	}
	return f, append(idApplied, applied...), nil
}

// Run generates a report (a page of it, or every row when export is true).
func (s *ReportService) Run(ctx context.Context, actor *models.User, key string, raw map[string]string, page, size int, export bool) (*ReportTable, error) {
	def, ok := s.byKey[key]
	if !ok {
		return nil, apperror.NotFound("That report doesn't exist.")
	}
	if raw == nil {
		raw = map[string]string{}
	}
	f, applied, err := s.parse(ctx, def, raw)
	if err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 25
	}
	if size > reportPageLimit {
		size = reportPageLimit
	}
	out := &ReportTable{Key: def.Key, Title: def.Title, Category: def.Category, Description: def.Description, Source: def.Source, Columns: def.Columns,
		Rows: []map[string]any{}, Summary: []ReportStat{}, Notes: []string{}, Filters: applied, Paged: def.Paged && !export,
		Page: page, PageSize: size, GeneratedAt: s.now()}
	r := &reportRun{s: s, actor: actor, raw: raw, f: f, page: page, size: size, export: export, out: out}
	if err := def.run(ctx, r); err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) {
			return nil, err
		}
		return nil, apperror.Internal(err)
	}
	if !out.Paged {
		out.Total = len(out.Rows)
		out.Page, out.PageSize = 1, len(out.Rows)
	}
	return out, nil
}

// ---- runner helpers ----

// sql runs a repository report into the table.
func (r *reportRun) sql(ctx context.Context, key string) error {
	limit, offset := maxUnpagedRows, 0
	if r.export {
		limit = maxReportExportRows
	} else if r.out.Paged {
		limit, offset = r.size, (r.page-1)*r.size
	}
	t, err := r.s.repo.Run(ctx, key, r.f, limit, offset)
	if err != nil {
		return err
	}
	r.out.Rows, r.out.Total = t.Rows, t.Total
	return nil
}

func (r *reportRun) stat(label string, v any, typ string) {
	r.out.Summary = append(r.out.Summary, ReportStat{Label: label, Value: v, Type: typ})
}

// pages calls fetch for one page (or every page up to the export limit).
func (r *reportRun) pages(fetch func(page, size int) (int, error)) error {
	if !r.export {
		total, err := fetch(r.page, r.size)
		r.out.Total = total
		return err
	}
	for page := 1; page <= maxReportExportRows/MaxPageSize; page++ {
		total, err := fetch(page, MaxPageSize)
		if err != nil {
			return err
		}
		r.out.Total = total
		if page*MaxPageSize >= total {
			break
		}
	}
	return nil
}

func sumInt(rows []map[string]any, key string) int64 {
	var n int64
	for _, row := range rows {
		switch v := row[key].(type) {
		case int64:
			n += v
		case int32:
			n += int64(v)
		case int:
			n += int64(v)
		}
	}
	return n
}

func yesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

func statPct(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func dayNames(csv string) string {
	parts := []string{}
	for _, p := range strings.Split(csv, ",") {
		if d, err := strconv.Atoi(strings.TrimSpace(p)); err == nil && d >= 0 && d <= 6 {
			parts = append(parts, models.DayNames[d][:3])
		}
	}
	return strings.Join(parts, ", ")
}

func (r *reportRun) attendanceQuery() ReportQuery {
	return ReportQuery{AcademicYearID: r.raw["academic_year_id"], ClassID: r.raw["class_id"], SectionID: r.raw["section_id"], StudentID: r.raw["student_id"],
		Date: r.raw["date"], Month: r.raw["month"], From: r.raw["from"], To: r.raw["to"]}
}

func (r *reportRun) financeInput() FinanceReportInput {
	return FinanceReportInput{From: r.raw["from"], To: r.raw["to"], AcademicYearID: r.raw["academic_year_id"], ClassID: r.raw["class_id"],
		SectionID: r.raw["section_id"], AccountID: r.raw["account_id"], StudentID: r.raw["student_id"]}
}

// ---- filters ----

func opts(pairs ...string) []models.SettingOption {
	out := []models.SettingOption{}
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, models.SettingOption{Value: pairs[i], Label: pairs[i+1]})
	}
	return out
}

var (
	fYear       = ReportFilterDef{Key: "academic_year_id", Label: "Academic year", Type: "year"}
	fClass      = ReportFilterDef{Key: "class_id", Label: "Class", Type: "class"}
	fSection    = ReportFilterDef{Key: "section_id", Label: "Section", Type: "section"}
	fFrom       = ReportFilterDef{Key: "from", Label: "From", Type: "date"}
	fTo         = ReportFilterDef{Key: "to", Label: "To", Type: "date"}
	fSearch     = ReportFilterDef{Key: "search", Label: "Search", Type: "search"}
	fExam       = ReportFilterDef{Key: "examination_id", Label: "Examination", Type: "exam", Required: true}
	fTeacher    = ReportFilterDef{Key: "teacher_id", Label: "Teacher", Type: "teacher"}
	fSubject    = ReportFilterDef{Key: "subject_id", Label: "Subject", Type: "subject"}
	fAccount    = ReportFilterDef{Key: "account_id", Label: "Account", Type: "account"}
	fGender     = ReportFilterDef{Key: "gender", Label: "Gender", Type: "select", Options: opts("male", "Male", "female", "Female", "other", "Other")}
	fAdmission  = ReportFilterDef{Key: "admission_type", Label: "Admission type", Type: "select", Options: opts("new", "New", "continuing", "Continuing", "readmission", "Readmission")}
	fEnrollment = ReportFilterDef{Key: "status", Label: "Enrollment status", Type: "select", Options: opts("enrolled", "Enrolled", "promoted", "Promoted",
		"repeated", "Repeated", "completed", "Completed", "withdrawn", "Withdrawn", "transferred", "Transferred")}
	fVisibility = ReportFilterDef{Key: "visibility", Label: "Results", Type: "select", Default: "published",
		Options: opts("published", "Published only", "all", "All processed (internal)")}
	fLinked     = ReportFilterDef{Key: "linked", Label: "Linked", Type: "select", Options: opts("yes", "Linked", "no", "Not linked")}
	fAcctStatus = ReportFilterDef{Key: "status", Label: "Account status", Type: "select", Options: opts("active", "Active", "inactive", "Inactive")}
	fNoticeCat  = ReportFilterDef{Key: "category_id", Label: "Category", Type: "notice_category"}
	fPriority   = ReportFilterDef{Key: "priority", Label: "Priority", Type: "select", Options: opts("low", "Low", "normal", "Normal", "high", "High", "urgent", "Urgent")}
	fDesig      = ReportFilterDef{Key: "designation", Label: "Designation", Type: "text"}
)

func cols(pairs ...string) []ReportColumn {
	out := []ReportColumn{}
	for i := 0; i+2 < len(pairs)+1; i += 3 {
		out = append(out, ReportColumn{Key: pairs[i], Label: pairs[i+1], Type: pairs[i+2]})
	}
	return out
}

func sqlRunner(key string, after func(ctx context.Context, r *reportRun) error) func(ctx context.Context, r *reportRun) error {
	return func(ctx context.Context, r *reportRun) error {
		if err := r.sql(ctx, key); err != nil {
			return err
		}
		if after != nil {
			return after(ctx, r)
		}
		return nil
	}
}

func totalStat(label string) func(ctx context.Context, r *reportRun) error {
	return func(_ context.Context, r *reportRun) error {
		r.stat(label, r.out.Total, ColNumber)
		return nil
	}
}

// ---- the catalogue ----

func reportCatalog() []ReportDef {
	return []ReportDef{
		// Students & enrollment (Features 03 and 08)
		{Key: "student-directory", Title: "Student directory", Category: "students", Source: "Students & enrollments",
			Description: "Every student with their placement in the selected academic year.", Paged: true, yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, fSection, fEnrollment, fGender, fAdmission, {Key: "from", Label: "Admitted from", Type: "date"}, {Key: "to", Label: "Admitted to", Type: "date"}, fSearch},
			Columns: cols("admission_number", "Student ID", ColText, "full_name", "Student", ColText, "gender", "Gender", ColStatus, "admission_date", "Admission date", ColDate,
				"academic_year", "Academic year", ColText, "class", "Class", ColText, "section", "Section", ColText, "roll_number", "Roll", ColNumber,
				"enrollment_status", "Enrollment", ColStatus, "student_status", "Record", ColStatus, "phone", "Phone", ColText, "guardian_phone", "Guardian phone", ColText),
			run: sqlRunner("student-directory", totalStat("Students"))},
		{Key: "class-strength", Title: "Class-wise students", Category: "students", Source: "Enrollments",
			Description: "Enrolled students per section with status and gender distribution.", yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass},
			Columns: cols("class", "Class", ColText, "section", "Section", ColText, "capacity", "Capacity", ColNumber, "total", "Total", ColNumber,
				"enrolled", "Currently enrolled", ColNumber, "other_status", "Promoted / left", ColNumber, "male", "Male", ColNumber, "female", "Female", ColNumber, "other_gender", "Other", ColNumber),
			run: sqlRunner("class-strength", func(_ context.Context, r *reportRun) error {
				for _, row := range r.out.Rows {
					row["label"] = fmt.Sprint(row["class"]) + " – " + fmt.Sprint(row["section"])
				}
				r.stat("Sections", len(r.out.Rows), ColNumber)
				r.stat("Enrollments", sumInt(r.out.Rows, "total"), ColNumber)
				r.stat("Currently enrolled", sumInt(r.out.Rows, "enrolled"), ColNumber)
				r.out.Chart = &ReportChart{X: "label", Y: "enrolled", YLabel: "Currently enrolled", Type: ColNumber}
				return nil
			})},
		{Key: "admissions", Title: "Admissions", Category: "students", Source: "Students & enrollments",
			Description: "Students admitted in a date range with the class they joined.", Paged: true,
			Filters: []ReportFilterDef{{Key: "from", Label: "Admitted from", Type: "date"}, {Key: "to", Label: "Admitted to", Type: "date"}, fYear, fClass, fSection, fAdmission, fGender, fSearch},
			Columns: cols("admission_date", "Admission date", ColDate, "full_name", "Student", ColText, "admission_number", "Student ID", ColText, "class", "Class", ColText,
				"section", "Section", ColText, "admission_type", "Admission type", ColStatus, "academic_year", "Academic year", ColText, "student_status", "Record", ColStatus),
			run: sqlRunner("admissions", totalStat("Admissions"))},
		{Key: "enrollments", Title: "Enrollments", Category: "students", Source: "Enrollments (Feature 08)",
			Description: "Enrollment records of an academic year.", Paged: true, yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, fSection, fEnrollment, fAdmission, fGender, {Key: "from", Label: "Enrolled from", Type: "date"}, {Key: "to", Label: "Enrolled to", Type: "date"}, fSearch},
			Columns: cols("admission_number", "Student ID", ColText, "full_name", "Student", ColText, "academic_year", "Academic year", ColText, "class", "Class", ColText,
				"section", "Section", ColText, "roll_number", "Roll", ColNumber, "status", "Status", ColStatus, "admission_type", "Admission type", ColStatus, "enrollment_date", "Enrollment date", ColDate),
			run: sqlRunner("enrollments", totalStat("Enrollments"))},
		{Key: "promotions", Title: "Promotions", Category: "students", Source: "Promotion service (Feature 08)",
			Description: "Promotion batches with the counts recorded when each was processed.", Paged: true,
			Filters: []ReportFilterDef{fYear},
			Columns: cols("processed_at", "Processed", ColDateTime, "source_year", "From year", ColText, "target_year", "To year", ColText, "total", "Students", ColNumber,
				"promoted", "Promoted", ColNumber, "repeated", "Repeated", ColNumber, "completed", "Completed", ColNumber, "excluded", "Excluded", ColNumber,
				"skipped", "Skipped", ColNumber, "status", "Status", ColStatus, "processed_by", "Processed by", ColText),
			run: func(ctx context.Context, r *reportRun) error {
				return r.pages(func(page, size int) (int, error) {
					list, total, _, _, err := r.s.promotions.List(ctx, r.raw["academic_year_id"], page, size)
					for _, b := range list {
						by := ""
						if b.ProcessedBy != nil {
							by = b.ProcessedBy.Name
						}
						r.out.Rows = append(r.out.Rows, map[string]any{"processed_at": b.ProcessedAt, "source_year": b.SourceYear.Name, "target_year": b.TargetYear.Name,
							"total": b.TotalStudents, "promoted": b.PromotedCount, "repeated": b.RepeatedCount, "completed": b.CompletedCount,
							"excluded": b.ExcludedCount, "skipped": b.SkippedCount, "status": b.Status, "processed_by": by})
					}
					return total, err
				})
			}},

		// Teachers (Features 04 and 09)
		{Key: "teacher-directory", Title: "Teacher directory", Category: "teachers", Source: "Teachers (Feature 04)",
			Description: "Teachers with designation and employment details (no salary or personal contacts).", Paged: true,
			Filters: []ReportFilterDef{{Key: "status", Label: "Employment status", Type: "select", Options: opts("active", "Active", "inactive", "Inactive")},
				{Key: "employment_type", Label: "Employment type", Type: "select", Options: opts("full_time", "Full time", "part_time", "Part time")}, fDesig, fSearch},
			Columns: cols("employee_id", "Teacher ID", ColText, "full_name", "Teacher", ColText, "designation", "Designation", ColText, "specialization", "Specialization", ColText,
				"joining_date", "Joining date", ColDate, "employment_type", "Employment", ColStatus, "status", "Status", ColStatus, "has_account", "Portal account", ColBool),
			run: sqlRunner("teacher-directory", totalStat("Teachers"))},
		{Key: "teacher-assignments", Title: "Teacher assignments", Category: "teachers", Source: "Teacher assignments (Feature 09)",
			Description: "Subject and class teacher assignments.", Paged: true, yearDefault: true,
			Filters: []ReportFilterDef{fYear, fTeacher, fClass, fSection, fSubject,
				{Key: "assignment_type", Label: "Type", Type: "select", Options: opts("subject_teacher", "Subject teacher", "class_teacher", "Class teacher")},
				{Key: "status", Label: "Status", Type: "select", Default: "active", Options: opts("active", "Active", "inactive", "Ended")}, fDesig},
			Columns: cols("teacher", "Teacher", ColText, "employee_id", "Teacher ID", ColText, "academic_year", "Academic year", ColText, "class", "Class", ColText,
				"section", "Section", ColText, "subject", "Subject", ColText, "assignment_type", "Type", ColStatus, "status", "Status", ColStatus, "assigned_at", "Assigned", ColDateTime),
			run: sqlRunner("teacher-assignments", totalStat("Assignments"))},
		{Key: "class-teachers", Title: "Class teachers", Category: "teachers", Source: "Teacher assignments (Feature 09)",
			Description: "The class teacher of every active section.", yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, {Key: "status", Label: "Show", Type: "select", Options: opts("missing", "Sections without a class teacher")}},
			Columns: cols("academic_year", "Academic year", ColText, "class", "Class", ColText, "section", "Section", ColText, "class_teacher", "Class teacher", ColText, "employee_id", "Teacher ID", ColText),
			run: sqlRunner("class-teachers", func(_ context.Context, r *reportRun) error {
				missing := 0
				for _, row := range r.out.Rows {
					if row["class_teacher"] == nil {
						missing++
					}
				}
				r.stat("Sections", len(r.out.Rows), ColNumber)
				r.stat("Without a class teacher", missing, ColNumber)
				return nil
			})},
		{Key: "teacher-workload", Title: "Teacher workload", Category: "teachers", Source: "Assignments and published routines",
			Description: "Active assignments and weekly class periods from published routines.", yearDefault: true,
			Filters: []ReportFilterDef{{Key: "academic_year_id", Label: "Academic year", Type: "year", Required: true}, fTeacher,
				{Key: "status", Label: "Employment status", Type: "select", Options: opts("active", "Active", "inactive", "Inactive")}, fDesig},
			Columns: cols("employee_id", "Teacher ID", ColText, "full_name", "Teacher", ColText, "designation", "Designation", ColText, "subjects", "Subjects", ColNumber,
				"sections", "Sections", ColNumber, "active_assignments", "Active assignments", ColNumber, "class_teacher", "Class teacher", ColBool, "weekly_periods", "Weekly periods", ColNumber),
			run: sqlRunner("teacher-workload", func(_ context.Context, r *reportRun) error {
				r.stat("Teachers", len(r.out.Rows), ColNumber)
				r.stat("Weekly periods", sumInt(r.out.Rows, "weekly_periods"), ColNumber)
				r.out.Chart = &ReportChart{X: "full_name", Y: "weekly_periods", YLabel: "Weekly periods", Type: ColNumber}
				r.out.Notes = append(r.out.Notes, "Weekly periods count class periods in published routines only.")
				return nil
			})},

		// Attendance (Feature 10's own report service)
		{Key: "attendance-daily", Title: "Daily attendance", Category: "attendance", Source: "Attendance service (Feature 10)",
			Description: "Each section's attendance on one date, including unmarked students.",
			Filters:     []ReportFilterDef{fYear, {Key: "date", Label: "Date", Type: "date"}, fClass, fSection},
			Columns: cols("class", "Class", ColText, "section", "Section", ColText, "enrolled", "Enrolled", ColNumber, "present", "Present", ColNumber, "absent", "Absent", ColNumber,
				"late", "Late", ColNumber, "leave", "Leave", ColNumber, "unmarked", "Unmarked", ColNumber, "percentage", "Attendance %", ColPercent, "state", "Session", ColStatus),
			run: func(ctx context.Context, r *reportRun) error {
				q := r.attendanceQuery()
				d, err := r.s.attendance.Day(ctx, r.actor, q)
				if err != nil {
					return err
				}
				for _, sct := range d.Sections {
					r.out.Rows = append(r.out.Rows, map[string]any{"class": sct.Class.Name, "section": sct.Section.Name, "label": sct.Class.Name + " – " + sct.Section.Name,
						"enrolled": sct.Enrolled, "present": sct.Present, "absent": sct.Absent, "late": sct.Late, "leave": sct.Leave, "unmarked": sct.Unmarked,
						"percentage": statPct(sct.Percentage), "state": sct.State})
				}
				r.out.Filters = append(r.out.Filters, AppliedFilter{Key: "date", Label: "Date", Value: d.Date})
				r.stat("Date", d.Date, ColDate)
				r.stat("Enrolled", d.Totals.Enrolled, ColNumber)
				r.stat("Present", d.Totals.Present, ColNumber)
				r.stat("Absent", d.Totals.Absent, ColNumber)
				r.stat("Late", d.Totals.Late, ColNumber)
				r.stat("Leave", d.Totals.Leave, ColNumber)
				r.stat("Unmarked", d.Totals.Unmarked, ColNumber)
				r.stat("Attendance", statPct(d.Totals.Percentage), ColPercent)
				r.out.Chart = &ReportChart{X: "label", Y: "percentage", YLabel: "Attendance %", Type: ColPercent}
				return nil
			}},
		{Key: "attendance-monthly", Title: "Monthly attendance", Category: "attendance", Source: "Attendance service (Feature 10)",
			Description: "Each student's attendance in one month.",
			Filters:     []ReportFilterDef{fYear, {Key: "month", Label: "Month", Type: "month", Required: true}, {Key: "class_id", Label: "Class", Type: "class", Required: true}, fSection},
			Columns: cols("admission_number", "Student ID", ColText, "student", "Student", ColText, "section", "Section", ColText, "roll_number", "Roll", ColNumber,
				"marked", "Recorded days", ColNumber, "present", "Present", ColNumber, "absent", "Absent", ColNumber, "late", "Late", ColNumber, "leave", "Leave", ColNumber, "percentage", "Attendance %", ColPercent),
			run: func(ctx context.Context, r *reportRun) error {
				m, err := r.s.attendance.Monthly(ctx, r.actor, r.attendanceQuery())
				if err != nil {
					return err
				}
				for _, st := range m.Students {
					r.out.Rows = append(r.out.Rows, map[string]any{"admission_number": st.Student.AdmissionNumber, "student": st.Student.FullName,
						"section": st.Class.Name + " – " + st.Section.Name, "roll_number": st.RollNumber, "marked": st.Marked + st.Leave, "present": st.Present,
						"absent": st.Absent, "late": st.Late, "leave": st.Leave, "percentage": statPct(st.Percentage)})
				}
				r.stat("Days with attendance", m.Sessions, ColNumber)
				r.stat("Students", len(m.Students), ColNumber)
				r.stat("Attendance", statPct(m.Totals.Percentage), ColPercent)
				return nil
			}},
		{Key: "attendance-student", Title: "Student attendance history", Category: "attendance", Source: "Attendance service (Feature 10)",
			Description: "Every attendance record of one student.", Paged: true,
			Filters: []ReportFilterDef{{Key: "student_id", Label: "Student", Type: "student", Required: true}, fYear, fFrom, fTo},
			Columns: cols("date", "Date", ColDate, "status", "Status", ColStatus, "academic_year", "Academic year", ColText, "class", "Class", ColText, "section", "Section", ColText,
				"roll_number", "Roll", ColNumber, "remarks", "Remarks", ColText),
			run: func(ctx context.Context, r *reportRun) error {
				id := *r.f.StudentID
				sum, err := r.s.attendance.StudentSummary(ctx, id, r.raw["academic_year_id"])
				if err != nil {
					return err
				}
				if err := r.pages(func(page, size int) (int, error) {
					l, err := r.s.attendance.StudentRecords(ctx, id, ListAttendanceInput{AcademicYearID: r.raw["academic_year_id"], From: r.raw["from"], To: r.raw["to"], Page: page, PageSize: size})
					if err != nil {
						return 0, err
					}
					for _, a := range l.Records {
						rem := ""
						if a.Remarks != nil {
							rem = *a.Remarks
						}
						r.out.Rows = append(r.out.Rows, map[string]any{"date": a.Date, "status": string(a.Status), "academic_year": a.AcademicYear.Name, "class": a.Class.Name,
							"section": a.Section.Name, "roll_number": a.RollNumber, "remarks": rem})
					}
					return l.Total, nil
				}); err != nil {
					return err
				}
				if sum.AcademicYear != nil {
					r.stat("Academic year", sum.AcademicYear.Name, ColText)
				}
				r.stat("Present", sum.Stats.Present, ColNumber)
				r.stat("Absent", sum.Stats.Absent, ColNumber)
				r.stat("Late", sum.Stats.Late, ColNumber)
				r.stat("Leave", sum.Stats.Leave, ColNumber)
				r.stat("Attendance (year)", statPct(sum.Stats.Percentage), ColPercent)
				return nil
			}},
		{Key: "attendance-class-wise", Title: "Class-wise attendance", Category: "attendance", Source: "Attendance service (Feature 10)",
			Description: "Compares the sections of a class over a date range.",
			Filters:     []ReportFilterDef{fYear, {Key: "class_id", Label: "Class", Type: "class", Required: true}, fFrom, fTo},
			Columns: cols("class", "Class", ColText, "section", "Section", ColText, "enrolled", "Enrolled", ColNumber, "sessions", "Days recorded", ColNumber, "present", "Present", ColNumber,
				"absent", "Absent", ColNumber, "late", "Late", ColNumber, "leave", "Leave", ColNumber, "percentage", "Attendance %", ColPercent),
			run: func(ctx context.Context, r *reportRun) error {
				rep, err := r.s.attendance.ClassWise(ctx, r.actor, r.attendanceQuery())
				if err != nil {
					return err
				}
				for _, g := range rep.Groups {
					sec := ""
					if g.Section != nil {
						sec = g.Section.Name
					}
					r.out.Rows = append(r.out.Rows, map[string]any{"class": g.Class.Name, "section": sec, "enrolled": g.Enrolled, "sessions": g.Sessions,
						"present": g.Present, "absent": g.Absent, "late": g.Late, "leave": g.Leave, "percentage": statPct(g.Percentage)})
				}
				r.stat("Period", rep.From+" to "+rep.To, ColText)
				r.stat("Days recorded", rep.Sessions, ColNumber)
				r.stat("Attendance", statPct(rep.Totals.Percentage), ColPercent)
				r.out.Chart = &ReportChart{X: "section", Y: "percentage", YLabel: "Attendance %", Type: ColPercent}
				return nil
			}},
		{Key: "attendance-range", Title: "Attendance by date range", Category: "attendance", Source: "Attendance service (Feature 10)",
			Description: "Daily totals over a date range, school-wide or for one class or section.",
			Filters:     []ReportFilterDef{fYear, fFrom, fTo, fClass, fSection},
			Columns: cols("date", "Date", ColDate, "present", "Present", ColNumber, "absent", "Absent", ColNumber, "late", "Late", ColNumber, "leave", "Leave", ColNumber,
				"marked", "Marked", ColNumber, "percentage", "Attendance %", ColPercent),
			run: func(ctx context.Context, r *reportRun) error {
				rep, err := r.s.attendance.ClassWise(ctx, r.actor, r.attendanceQuery())
				if err != nil {
					return err
				}
				for _, d := range rep.Daily {
					r.out.Rows = append(r.out.Rows, map[string]any{"date": d.Date, "present": d.Present, "absent": d.Absent, "late": d.Late, "leave": d.Leave,
						"marked": d.Marked, "percentage": statPct(d.Percentage)})
				}
				r.stat("Period", rep.From+" to "+rep.To, ColText)
				r.stat("Days recorded", rep.Sessions, ColNumber)
				r.stat("Present", rep.Totals.Present, ColNumber)
				r.stat("Absent", rep.Totals.Absent, ColNumber)
				r.stat("Late", rep.Totals.Late, ColNumber)
				r.stat("Leave", rep.Totals.Leave, ColNumber)
				r.stat("Attendance", statPct(rep.Totals.Percentage), ColPercent)
				r.out.Chart = &ReportChart{X: "date", Y: "percentage", YLabel: "Attendance %", Type: ColPercent}
				r.out.Notes = append(r.out.Notes, "Only days with recorded attendance are listed. No weekends or holidays are assumed.")
				return nil
			}},

		// Examinations & results (Features 11 and 12)
		{Key: "examinations", Title: "Examinations", Category: "examinations", Source: "Examinations (Feature 11)",
			Description: "Examinations with their classes, papers and result progress.", Paged: true, yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, {Key: "status", Label: "Status", Type: "select", Options: opts("draft", "Draft", "published", "Published", "completed", "Completed", "cancelled", "Cancelled")},
				{Key: "from", Label: "Starts from", Type: "date"}, {Key: "to", Label: "Starts to", Type: "date"}, fSearch},
			Columns: cols("name", "Examination", ColText, "exam_type", "Type", ColText, "academic_year", "Academic year", ColText, "start_date", "Start", ColDate, "end_date", "End", ColDate,
				"status", "Status", ColStatus, "classes", "Classes", ColNumber, "papers", "Papers", ColNumber, "results_processed", "Results processed", ColNumber, "results_published", "Results published", ColNumber),
			run: sqlRunner("examinations", totalStat("Examinations"))},
		{Key: "marks-completion", Title: "Marks entry completion", Category: "examinations", Source: "Marks service (Feature 12)",
			Description: "Each paper and section's mark sheet: entries, pending students and submission stage.",
			Filters:     []ReportFilterDef{fExam, fClass, fSection},
			Columns: cols("class", "Class", ColText, "section", "Section", ColText, "subject", "Subject", ColText, "exam_date", "Exam date", ColDate, "teacher", "Subject teacher", ColText,
				"students", "Students", ColNumber, "marked", "Entered", ColNumber, "absent", "Absent", ColNumber, "pending", "Pending", ColNumber, "status", "Sheet status", ColStatus, "submitted_at", "Submitted", ColDateTime),
			run: func(ctx context.Context, r *reportRun) error {
				sheets, err := r.s.results.Sheets(ctx, r.actor, *r.f.ExamID)
				if err != nil {
					return err
				}
				teachers, err := r.s.repo.PaperTeachers(ctx, *r.f.ExamID)
				if err != nil {
					return err
				}
				counts := map[string]int{}
				for _, sh := range sheets {
					if r.f.ClassID != nil && sh.Paper.Class.ID != *r.f.ClassID || r.f.SectionID != nil && sh.Section.ID != *r.f.SectionID {
						continue
					}
					status := string(sh.Status)
					if !sh.Started {
						status = "not_started"
					}
					counts[status]++
					pending := sh.Students - sh.Marked
					if pending < 0 {
						pending = 0
					}
					var teacher any
					if t, ok := teachers[sh.Section.ID.String()+"/"+sh.Paper.Subject.ID.String()]; ok {
						teacher = t
					}
					r.out.Rows = append(r.out.Rows, map[string]any{"class": sh.Paper.Class.Name, "section": sh.Section.Name, "subject": sh.Paper.Subject.Name,
						"exam_date": sh.Paper.Date, "teacher": teacher, "students": sh.Students, "marked": sh.Marked, "absent": sh.Absent, "pending": pending,
						"status": status, "submitted_at": sh.SubmittedAt})
				}
				r.stat("Mark sheets", len(r.out.Rows), ColNumber)
				for _, k := range []string{"not_started", "draft", "submitted", "verified", "finalized"} {
					if counts[k] > 0 {
						r.stat(strings.ToUpper(k[:1])+strings.ReplaceAll(k[1:], "_", " "), counts[k], ColNumber)
					}
				}
				return nil
			}},
		{Key: "class-results", Title: "Class-wise results", Category: "examinations", Source: "Stored results (Feature 12)",
			Description: "Each student's overall result exactly as processed by the result service.", Paged: true,
			Filters: []ReportFilterDef{fExam, fClass, fSection, fVisibility, {Key: "status", Label: "Outcome", Type: "select", Options: opts("passed", "Passed", "failed", "Failed")}, fSearch},
			Columns: cols("full_name", "Student", ColText, "admission_number", "Student ID", ColText, "class", "Class", ColText, "section", "Section", ColText, "roll_number", "Roll", ColNumber,
				"total_obtained", "Total marks", ColDecimal, "total_full", "Out of", ColDecimal, "percentage", "Percentage", ColPercent, "gpa", "GPA", ColDecimal,
				"overall_grade", "Grade", ColText, "passed", "Passed", ColBool, "failed_subjects", "Failed subjects", ColNumber, "class_position", "Class position", ColNumber,
				"section_position", "Section position", ColNumber, "published_at", "Published", ColDateTime),
			run: sqlRunner("class-results", func(_ context.Context, r *reportRun) error {
				r.stat("Students", r.out.Total, ColNumber)
				if r.f.Visibility == "all" {
					r.out.Notes = append(r.out.Notes, "Includes processed results that aren't published yet (internal). Unpublished rows have no publication date.")
				}
				return nil
			})},
		{Key: "subject-performance", Title: "Subject-wise performance", Category: "examinations", Source: "Stored subject results (Feature 12)",
			Description: "Pass rate and marks per subject from the stored subject results.",
			Filters:     []ReportFilterDef{fExam, fClass, fSection, fVisibility},
			Columns: cols("subject", "Subject", ColText, "subject_code", "Code", ColText, "full_marks", "Full marks", ColDecimal, "students", "Students", ColNumber, "passed", "Passed", ColNumber,
				"failed", "Failed", ColNumber, "absent", "Absent", ColNumber, "average_marks", "Average", ColDecimal, "highest_marks", "Highest", ColDecimal,
				"lowest_marks", "Lowest", ColDecimal, "pass_percentage", "Pass %", ColPercent),
			run: sqlRunner("subject-performance", func(_ context.Context, r *reportRun) error {
				r.stat("Subjects", len(r.out.Rows), ColNumber)
				r.out.Chart = &ReportChart{X: "subject", Y: "pass_percentage", YLabel: "Pass %", Type: ColPercent}
				r.out.Notes = append(r.out.Notes, "Averages, highest and lowest marks exclude absent students.")
				return nil
			})},
		{Key: "exam-summary", Title: "Examination summary", Category: "examinations", Source: "Result service (Feature 12)",
			Description: "Overall outcome of an examination and the grade distribution.",
			Filters:     []ReportFilterDef{fExam, fClass, fSection, fVisibility},
			Columns:     cols("grade", "Grade", ColText, "students", "Students", ColNumber, "share", "Share", ColPercent, "highest_gpa", "Highest GPA", ColDecimal),
			run: func(ctx context.Context, r *reportRun) error {
				st, err := r.s.results.StatusFor(ctx, *r.f.ExamID, r.raw["class_id"], r.raw["section_id"])
				if err != nil {
					return err
				}
				dist, err := r.s.repo.GradeDistribution(ctx, *r.f.ExamID, r.f.ClassID, r.f.SectionID, r.f.Visibility != "all")
				if err != nil {
					return err
				}
				total := sumInt(dist.Rows, "students")
				for _, row := range dist.Rows {
					if total > 0 {
						row["share"] = float64(sumInt([]map[string]any{row}, "students")*10000/total) / 100
					}
					r.out.Rows = append(r.out.Rows, row)
				}
				x := st.Stats
				r.stat("Result stage", st.Run.Stage, ColStatus)
				r.stat("Eligible students", x.Students, ColNumber)
				r.stat("Results processed", x.Processed, ColNumber)
				r.stat("Results published", x.Published, ColNumber)
				r.stat("Passed", x.Passed, ColNumber)
				r.stat("Failed", x.Failed, ColNumber)
				r.stat("Pass percentage", float64(x.PassPercentage)/100, ColPercent)
				r.stat("Average GPA", x.AverageGPA.String(), ColDecimal)
				r.stat("Highest GPA", x.HighestGPA.String(), ColDecimal)
				r.stat("Highest total marks", x.HighestTotal.String(), ColDecimal)
				r.out.Chart = &ReportChart{X: "grade", Y: "students", YLabel: "Students", Type: ColNumber}
				r.out.Notes = append(r.out.Notes, "Figures come from the result service over every processed result; the distribution follows the Results filter.")
				return nil
			}},
		{Key: "merit-list", Title: "Merit list", Category: "examinations", Source: "Result service (Feature 12)",
			Description: "Officially processed positions (ties share a position).",
			Filters:     []ReportFilterDef{fExam, fClass, fSection, fVisibility},
			Columns: cols("position", "Position", ColNumber, "full_name", "Student", ColText, "admission_number", "Student ID", ColText, "class", "Class", ColText, "section", "Section", ColText,
				"roll_number", "Roll", ColNumber, "total_obtained", "Total marks", ColDecimal, "percentage", "Percentage", ColPercent, "gpa", "GPA", ColDecimal, "overall_grade", "Grade", ColText),
			run: func(ctx context.Context, r *reportRun) error {
				list, err := r.s.results.MeritList(ctx, *r.f.ExamID, r.raw["class_id"], r.raw["section_id"])
				if err != nil {
					return err
				}
				for _, m := range list {
					res := m.Result
					if r.f.Visibility != "all" && res.PublishedAt == nil {
						continue
					}
					var pos any
					if m.Position != nil {
						pos = *m.Position
					}
					r.out.Rows = append(r.out.Rows, map[string]any{"position": pos, "full_name": res.Student.FullName, "admission_number": res.Student.AdmissionNumber,
						"class": res.Class.Name, "section": res.Section.Name, "roll_number": res.RollNumber, "total_obtained": res.TotalObtained.String(),
						"percentage": float64(res.Percentage) / 100, "gpa": res.GPA.String(), "overall_grade": res.Grade})
				}
				r.stat("Ranked students", len(r.out.Rows), ColNumber)
				return nil
			}},

		// Class routines (Feature 13)
		{Key: "routine-weekly", Title: "Weekly routine", Category: "routines", Source: "Class routines (Feature 13)",
			Description: "Periods of published routines by class, section, teacher or day.", yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, fSection, fTeacher, fSubject,
				{Key: "day", Label: "Day", Type: "select", Options: opts("0", "Sunday", "1", "Monday", "2", "Tuesday", "3", "Wednesday", "4", "Thursday", "5", "Friday", "6", "Saturday")},
				{Key: "status", Label: "Routines", Type: "select", Options: opts("draft", "Drafts (admin review)")}},
			Columns: cols("class", "Class", ColText, "section", "Section", ColText, "day", "Day", ColText, "period_number", "Period", ColNumber, "start_time", "Start", ColText,
				"end_time", "End", ColText, "subject", "Subject", ColText, "teacher", "Teacher", ColText, "room", "Room", ColText, "entry_type", "Type", ColStatus),
			run: sqlRunner("routine-weekly", func(_ context.Context, r *reportRun) error {
				for _, row := range r.out.Rows {
					if d, ok := row["day_of_week"].(int16); ok && d >= 0 && d <= 6 {
						row["day"] = models.DayNames[d]
					}
					delete(row, "day_of_week")
				}
				r.stat("Periods", len(r.out.Rows), ColNumber)
				if r.f.Status == "draft" {
					r.out.Notes = append(r.out.Notes, "Draft routines aren't visible to teachers, students or guardians.")
				}
				return nil
			})},
		{Key: "routine-summary", Title: "Routine summary", Category: "routines", Source: "Class routines (Feature 13)",
			Description: "Working days and weekly periods of each published routine.", yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, fSection},
			Columns: cols("class", "Class", ColText, "section", "Section", ColText, "routine", "Routine", ColText, "working_days", "Working days", ColText,
				"weekly_periods", "Weekly periods", ColNumber, "weekly_breaks", "Breaks", ColNumber, "teachers", "Teachers", ColNumber, "subjects", "Subjects", ColNumber, "published_at", "Published", ColDateTime),
			run: sqlRunner("routine-summary", func(_ context.Context, r *reportRun) error {
				for _, row := range r.out.Rows {
					row["working_days"] = dayNames(fmt.Sprint(row["working_days"]))
				}
				r.stat("Published routines", len(r.out.Rows), ColNumber)
				r.stat("Weekly periods", sumInt(r.out.Rows, "weekly_periods"), ColNumber)
				return nil
			})},

		// Finance (Features 14 and 15 — their services and ledger)
		{Key: "fee-structures", Title: "Fee structures", Category: "finance", Source: "Fee structures (Feature 14)",
			Description: "Fee structures with their fee items, frequencies and compulsory/optional items.", yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, {Key: "status", Label: "Status", Type: "select", Options: opts("draft", "Draft", "published", "Published", "archived", "Archived")}},
			Columns: cols("name", "Structure", ColText, "code", "Code", ColText, "academic_year", "Academic year", ColText, "class", "Class", ColText, "section", "Section", ColText,
				"status", "Status", ColStatus, "revision", "Revision", ColNumber, "items", "Items", ColNumber, "compulsory_items", "Compulsory", ColNumber, "optional_items", "Optional", ColNumber,
				"billing_frequencies", "Frequencies", ColText, "fee_items", "Fee items", ColText),
			run: sqlRunner("fee-structures", func(_ context.Context, r *reportRun) error {
				r.stat("Structures", len(r.out.Rows), ColNumber)
				r.out.Notes = append(r.out.Notes, "Amounts are per billing period and aren't added across different frequencies.")
				return nil
			})},
		{Key: "invoices", Title: "Invoices", Category: "finance", Source: "Invoice service (Feature 15)",
			Description: "Invoices with their stored amounts, payments and balances.", Paged: true, yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, fSection, {Key: "status", Label: "Status", Type: "select", Options: opts("unpaid", "Unpaid", "partially_paid", "Partially paid",
				"paid", "Paid", "overdue", "Overdue", "open", "Open (unpaid or partly paid)", "cancelled", "Cancelled")},
				{Key: "from", Label: "Issued from", Type: "date"}, {Key: "to", Label: "Issued to", Type: "date"}, fSearch},
			Columns: cols("invoice_number", "Invoice", ColText, "student", "Student", ColText, "admission_number", "Student ID", ColText, "academic_year", "Academic year", ColText,
				"class", "Class", ColText, "section", "Section", ColText, "period", "Period", ColText, "issue_date", "Issued", ColDate, "due_date", "Due", ColDate,
				"net_payable", "Net payable", ColMoney, "paid", "Paid", ColMoney, "outstanding", "Outstanding", ColMoney, "status", "Status", ColStatus, "overdue", "Overdue", ColBool),
			run: func(ctx context.Context, r *reportRun) error {
				var stats *repository.InvoiceStats
				err := r.pages(func(page, size int) (int, error) {
					l, err := r.s.finance.Invoices(ctx, ListInvoicesInput{AcademicYearID: r.raw["academic_year_id"], ClassID: r.raw["class_id"], SectionID: r.raw["section_id"],
						Status: r.raw["status"], IssueFrom: r.raw["from"], IssueTo: r.raw["to"], Search: r.raw["search"], Page: page, PageSize: size})
					if err != nil {
						return 0, err
					}
					stats = l.Stats
					for _, i := range l.Invoices {
						r.out.Rows = append(r.out.Rows, invoiceRow(i))
					}
					return l.Total, nil
				})
				if err != nil {
					return err
				}
				if stats != nil {
					r.stat("Invoices", stats.Total, ColNumber)
					r.stat("Net payable", stats.NetPayable, ColMoney)
					r.stat("Collected", stats.Collected, ColMoney)
					r.stat("Outstanding", stats.Outstanding, ColMoney)
					r.stat("Overdue", stats.OverdueAmount, ColMoney)
				}
				r.out.Notes = append(r.out.Notes, "Invoiced amounts are charges, not cash received.")
				return nil
			}},
		{Key: "payments", Title: "Payment collection", Category: "finance", Source: "Payment service (Feature 15)",
			Description: "Recorded payments with method, account and status.", Paged: true,
			Filters: []ReportFilterDef{fFrom, fTo, fAccount,
				{Key: "method", Label: "Method", Type: "select", Options: paymentMethodOptions()},
				{Key: "status", Label: "Status", Type: "select", Options: opts("completed", "Completed", "pending_clearance", "Cheque pending clearance", "bounced", "Bounced",
					"partially_refunded", "Partially refunded", "refunded", "Refunded", "reversed", "Reversed")}, fSearch},
			Columns: cols("payment_number", "Payment", ColText, "receipt_number", "Receipt", ColText, "payment_date", "Date", ColDate, "student", "Student", ColText,
				"admission_number", "Student ID", ColText, "method", "Method", ColStatus, "account", "Account", ColText, "amount", "Amount", ColMoney,
				"refunded", "Refunded", ColMoney, "net_amount", "Net", ColMoney, "status", "Status", ColStatus),
			run: func(ctx context.Context, r *reportRun) error {
				err := r.pages(func(page, size int) (int, error) {
					l, err := r.s.finance.Payments(ctx, ListPaymentsInput{AccountID: r.raw["account_id"], Method: r.raw["method"], Status: r.raw["status"],
						From: r.raw["from"], To: r.raw["to"], Search: r.raw["search"], Page: page, PageSize: size})
					if err != nil {
						return 0, err
					}
					for _, p := range l.Payments {
						r.out.Rows = append(r.out.Rows, map[string]any{"payment_number": p.Number, "receipt_number": p.ReceiptNumber, "payment_date": p.PaymentDate,
							"student": p.Student.FullName, "admission_number": p.Student.AdmissionNumber, "method": string(p.Method), "account": p.Account.Name,
							"amount": p.Amount, "refunded": p.RefundedTotal, "net_amount": p.NetAmount, "status": string(p.Status)})
					}
					return l.Total, nil
				})
				if err != nil {
					return err
				}
				r.stat("Payments", r.out.Total, ColNumber)
				r.out.Notes = append(r.out.Notes, "Cheques pending clearance and bounced cheques aren't collections; see Payment methods or Income & expense for collected totals.")
				return nil
			}},
		{Key: "dues", Title: "Outstanding dues", Category: "finance", Source: "Invoice service (Feature 15)",
			Description: "Open invoices with their outstanding balance.", Paged: true, yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, fSection, {Key: "status", Label: "Show", Type: "select", Default: "open", Options: opts("open", "All open invoices", "overdue", "Overdue only")}, fSearch},
			Columns: cols("student", "Student", ColText, "admission_number", "Student ID", ColText, "class", "Class", ColText, "section", "Section", ColText,
				"invoice_number", "Invoice", ColText, "due_date", "Due", ColDate, "net_payable", "Net payable", ColMoney, "paid", "Paid", ColMoney,
				"outstanding", "Outstanding", ColMoney, "overdue", "Overdue", ColBool),
			run: func(ctx context.Context, r *reportRun) error {
				var stats *repository.InvoiceStats
				err := r.pages(func(page, size int) (int, error) {
					l, err := r.s.finance.Invoices(ctx, ListInvoicesInput{AcademicYearID: r.raw["academic_year_id"], ClassID: r.raw["class_id"], SectionID: r.raw["section_id"],
						Status: r.raw["status"], Search: r.raw["search"], Page: page, PageSize: size})
					if err != nil {
						return 0, err
					}
					stats = l.Stats
					for _, i := range l.Invoices {
						r.out.Rows = append(r.out.Rows, invoiceRow(i))
					}
					return l.Total, nil
				})
				if err != nil {
					return err
				}
				if stats != nil {
					r.stat("Open invoices", stats.Total, ColNumber)
					r.stat("Outstanding", stats.Outstanding, ColMoney)
					r.stat("Overdue", stats.OverdueAmount, ColMoney)
				}
				return nil
			}},
		{Key: "expenses", Title: "Expenses", Category: "finance", Source: "Expense records (Feature 15)",
			Description: "Expense records with category, account and status.", Paged: true,
			Filters: []ReportFilterDef{fFrom, fTo, {Key: "category_id", Label: "Category", Type: "expense_category"}, fAccount,
				{Key: "status", Label: "Status", Type: "select", Options: opts("recorded", "Recorded", "draft", "Draft", "reversed", "Reversed")}, fSearch},
			Columns: cols("expense_number", "Expense", ColText, "category", "Category", ColText, "description", "Description", ColText, "expense_date", "Date", ColDate,
				"account", "Account", ColText, "amount", "Amount", ColMoney, "status", "Status", ColStatus),
			run: func(ctx context.Context, r *reportRun) error {
				var amount models.Money
				err := r.pages(func(page, size int) (int, error) {
					l, err := r.s.finance.Expenses(ctx, ListExpensesInput{CategoryID: r.raw["category_id"], AccountID: r.raw["account_id"], Status: r.raw["status"],
						From: r.raw["from"], To: r.raw["to"], Search: r.raw["search"], Page: page, PageSize: size})
					if err != nil {
						return 0, err
					}
					amount = l.Amount
					for _, e := range l.Expenses {
						r.out.Rows = append(r.out.Rows, map[string]any{"expense_number": e.Number, "category": e.Category.Name, "description": e.Description,
							"expense_date": e.ExpenseDate, "account": e.Account.Name, "amount": e.Amount, "status": string(e.Status)})
					}
					return l.Total, nil
				})
				if err != nil {
					return err
				}
				r.stat("Expenses", r.out.Total, ColNumber)
				r.stat("Recorded amount", amount, ColMoney)
				return nil
			}},
		{Key: "income-expense", Title: "Income & expense", Category: "finance", Source: "Finance ledger (Feature 15)",
			Description: "Actual cash flow from the ledger: collections, refunds and expenses.",
			Filters:     []ReportFilterDef{fFrom, fTo, fAccount},
			Columns:     cols("line", "Line", ColText, "amount", "Amount", ColMoney, "kind", "Kind", ColText),
			run: func(ctx context.Context, r *reportRun) error {
				ie, err := r.s.finance.IncomeExpense(ctx, r.financeInput())
				if err != nil {
					return err
				}
				add := func(line string, m models.Money, kind string) {
					r.out.Rows = append(r.out.Rows, map[string]any{"line": line, "amount": m, "kind": kind})
				}
				add("Payment collections", ie.Collections, "Cash in")
				add("Refunds", ie.Refunds, "Cash out")
				add("Payment reversals", ie.Reversals, "Cash out")
				add("Expenses", ie.Expenses, "Cash out")
				add("Expense reversals", ie.ExpenseReversals, "Cash in")
				add("Net cash flow", ie.NetCashFlow, "Result")
				if ie.From != "" {
					r.stat("Period", ie.From+" to "+ie.To, ColText)
				}
				r.stat("Collections", ie.Collections, ColMoney)
				r.stat("Refunds", ie.Refunds, ColMoney)
				r.stat("Expenses", ie.Expenses, ColMoney)
				r.stat("Net cash flow", ie.NetCashFlow, ColMoney)
				r.stat("Invoiced in period (not cash)", ie.Invoiced, ColMoney)
				r.out.Notes = append(r.out.Notes, "Unpaid invoices are never counted as income; pending cheques count only once cleared.")
				return nil
			}},
		{Key: "cashbook", Title: "Cashbook", Category: "finance", Source: "Finance ledger (Feature 15)",
			Description: "Opening balance, receipts, refunds, expenses and closing balance per day.",
			Filters:     []ReportFilterDef{fFrom, fTo, fAccount},
			Columns: cols("date", "Date", ColDate, "opening", "Opening", ColMoney, "receipts", "Receipts", ColMoney, "refunds", "Refunds", ColMoney,
				"expenses", "Expenses", ColMoney, "other_in", "Other in", ColMoney, "closing", "Closing", ColMoney),
			run: func(ctx context.Context, r *reportRun) error {
				cb, err := r.s.finance.Cashbook(ctx, r.financeInput())
				if err != nil {
					return err
				}
				for _, d := range cb.Days {
					r.out.Rows = append(r.out.Rows, map[string]any{"date": d.Date, "opening": d.Opening, "receipts": d.Receipts, "refunds": d.Refunds,
						"expenses": d.Expenses, "other_in": d.Other, "closing": d.Closing})
				}
				if cb.Account != nil {
					r.stat("Account", cb.Account.Name, ColText)
				} else {
					r.stat("Account", "All accounts", ColText)
				}
				r.stat("Opening balance", cb.Opening, ColMoney)
				r.stat("Receipts", cb.Receipts, ColMoney)
				r.stat("Refunds", cb.Refunds, ColMoney)
				r.stat("Expenses", cb.Expenses, ColMoney)
				r.stat("Closing balance", cb.Closing, ColMoney)
				return nil
			}},
		{Key: "payment-methods", Title: "Payment methods", Category: "finance", Source: "Finance ledger (Feature 15)",
			Description: "Collections by payment method (cleared payments only).",
			Filters:     []ReportFilterDef{fFrom, fTo, fAccount},
			Columns:     cols("method", "Method", ColStatus, "amount", "Collected", ColMoney, "share", "Share", ColPercent),
			run: func(ctx context.Context, r *reportRun) error {
				days, err := r.s.finance.DailyCollection(ctx, r.financeInput())
				if err != nil {
					return err
				}
				by := map[string]models.Money{}
				var total, refunds models.Money
				for _, d := range days {
					for _, m := range d.ByMethod {
						by[m.Name] += m.Amount
						total += m.Amount
					}
					refunds += d.Refunded
				}
				for _, o := range paymentMethodOptions() {
					m := fmt.Sprint(o.Value)
					var share any
					if total > 0 {
						share = float64(int64(by[m])*10000/int64(total)) / 100
					}
					r.out.Rows = append(r.out.Rows, map[string]any{"method": m, "label": o.Label, "amount": by[m], "share": share, "chart_amount": by[m].String()})
				}
				r.stat("Collected", total, ColMoney)
				r.stat("Refunds and reversals", refunds, ColMoney)
				r.out.Chart = &ReportChart{X: "label", Y: "chart_amount", YLabel: "Collected (BDT)", Type: ColMoney}
				r.out.Notes = append(r.out.Notes, "Counts payments posted to the ledger: pending and bounced cheques are excluded.")
				return nil
			}},

		// Guardian & student accounts (Features 01, 16 and 17)
		{Key: "guardian-accounts", Title: "Guardian accounts", Category: "accounts", Source: "Accounts and guardian links (Feature 16)",
			Description: "Guardian accounts with their actively linked children.", Paged: true,
			Filters: []ReportFilterDef{fAcctStatus, {Key: "linked", Label: "Children", Type: "select", Options: opts("yes", "With linked children", "no", "Without active links")}, fSearch},
			Columns: cols("guardian", "Guardian", ColText, "username", "Username", ColText, "account_status", "Account", ColStatus, "linked_children", "Linked children", ColNumber,
				"children", "Children (relationship)", ColText, "account_created", "Account created", ColDate),
			run: sqlRunner("guardian-accounts", totalStat("Guardians"))},
		{Key: "student-accounts", Title: "Student accounts", Category: "accounts", Source: "Students and accounts (Feature 17)",
			Description: "Students with their portal account link and enrollment status.", Paged: true, yearDefault: true,
			Filters: []ReportFilterDef{fYear, fClass, fLinked, fAcctStatus, fSearch},
			Columns: cols("admission_number", "Student ID", ColText, "full_name", "Student", ColText, "student_status", "Record", ColStatus, "enrollment_status", "Enrollment", ColStatus,
				"class", "Class", ColText, "section", "Section", ColText, "username", "Account", ColText, "account_status", "Account status", ColStatus,
				"account_created", "Account created", ColDate, "account_linked_at", "Linked", ColDateTime),
			run: sqlRunner("student-accounts", totalStat("Students"))},

		// Notices & notifications (Feature 19)
		{Key: "notice-analytics", Title: "Notice performance", Category: "notices", Source: "Notices and notifications (Feature 19)",
			Description: "Recipients and read rates of published notices.", Paged: true,
			Filters: []ReportFilterDef{{Key: "from", Label: "Published from", Type: "date"}, {Key: "to", Label: "Published to", Type: "date"}, fNoticeCat, fPriority,
				{Key: "role", Label: "Recipient role", Type: "select", Options: opts("admin", "Administrators", "teacher", "Teachers", "student", "Students", "guardian", "Guardians")},
				{Key: "status", Label: "Status", Type: "select", Options: opts("published", "Published", "archived", "Archived")}, fSearch},
			Columns: cols("title", "Notice", ColText, "category", "Category", ColText, "priority", "Priority", ColStatus, "status", "Status", ColStatus, "published_at", "Published", ColDateTime,
				"recipients", "Recipients", ColNumber, "read", "Read", ColNumber, "unread", "Unread", ColNumber, "read_percentage", "Read %", ColPercent),
			run: sqlRunner("notice-analytics", func(ctx context.Context, r *reportRun) error {
				st, err := r.s.notices.Stats(ctx)
				if err != nil {
					return err
				}
				r.stat("Total notices", st.Total, ColNumber)
				r.stat("Drafts", st.Draft, ColNumber)
				r.stat("Scheduled", st.Scheduled, ColNumber)
				r.stat("Published", st.Published, ColNumber)
				r.stat("Archived", st.Archived, ColNumber)
				r.stat("Notice deliveries", st.Recipients, ColNumber)
				r.stat("Unread deliveries", st.UnreadNotices, ColNumber)
				if st.Recipients > 0 {
					r.stat("Read rate", float64((st.Recipients-st.UnreadNotices)*10000/st.Recipients)/100, ColPercent)
				}
				r.out.Notes = append(r.out.Notes, "Counts only — no notification content is shown.")
				return nil
			})},
		{Key: "notice-roles", Title: "Read rate by role", Category: "notices", Source: "Notices and notifications (Feature 19)",
			Description: "Notice notifications and read rates per recipient role.",
			Filters:     []ReportFilterDef{{Key: "from", Label: "Published from", Type: "date"}, {Key: "to", Label: "Published to", Type: "date"}, fNoticeCat, fPriority},
			Columns:     cols("role", "Role", ColStatus, "notices", "Notices", ColNumber, "notifications", "Delivered", ColNumber, "read", "Read", ColNumber, "unread", "Unread", ColNumber, "read_percentage", "Read %", ColPercent),
			run: sqlRunner("notice-roles", func(_ context.Context, r *reportRun) error {
				r.stat("Delivered", sumInt(r.out.Rows, "notifications"), ColNumber)
				r.stat("Read", sumInt(r.out.Rows, "read"), ColNumber)
				r.out.Chart = &ReportChart{X: "role", Y: "read_percentage", YLabel: "Read %", Type: ColPercent}
				return nil
			})},
		{Key: "notice-categories", Title: "Notice categories", Category: "notices", Source: "Notices (Feature 19)",
			Description: "Notices per category and status with read rates.",
			Filters:     []ReportFilterDef{},
			Columns: cols("category", "Category", ColText, "category_status", "Category status", ColStatus, "notices", "Notices", ColNumber, "drafts", "Drafts", ColNumber,
				"scheduled", "Scheduled", ColNumber, "published", "Published", ColNumber, "archived", "Archived", ColNumber, "recipients", "Deliveries", ColNumber,
				"read", "Read", ColNumber, "read_percentage", "Read %", ColPercent),
			run: sqlRunner("notice-categories", func(_ context.Context, r *reportRun) error {
				r.stat("Categories", len(r.out.Rows), ColNumber)
				r.stat("Notices", sumInt(r.out.Rows, "notices"), ColNumber)
				return nil
			})},
	}
}

func paymentMethodOptions() []models.SettingOption {
	return opts("cash", "Cash", "bank_transfer", "Bank transfer", "cheque", "Cheque", "bkash_manual", "bKash (manual)", "nagad_manual", "Nagad (manual)",
		"rocket_manual", "Rocket (manual)", "other", "Other")
}

func invoiceRow(i models.Invoice) map[string]any {
	return map[string]any{"invoice_number": i.Number, "student": i.Student.FullName, "admission_number": i.Student.AdmissionNumber, "academic_year": i.AcademicYear.Name,
		"class": i.Class.Name, "section": i.Section.Name, "period": i.PeriodLabel, "issue_date": i.IssueDate, "due_date": i.DueDate, "net_payable": i.NetPayable,
		"paid": i.PaidTotal, "outstanding": i.Outstanding, "status": string(i.Status), "overdue": i.Overdue}
}

// ---- CSV ----

// CSV renders a generated report as CSV rows (values formatted per column).
func (t *ReportTable) CSV(loc *time.Location) *CSVExport {
	exp := &CSVExport{Filename: slug(t.Key, t.GeneratedAt.In(loc).Format(models.DateLayout))}
	for _, c := range t.Columns {
		h := c.Label
		if c.Type == ColMoney {
			h += " (BDT)"
		}
		if c.Type == ColPercent {
			h += " (%)"
		}
		exp.Header = append(exp.Header, h)
	}
	for _, row := range t.Rows {
		cells := make([]string, len(t.Columns))
		for i, c := range t.Columns {
			cells[i] = csvValue(row[c.Key], c.Type, loc)
		}
		exp.Rows = append(exp.Rows, cells)
	}
	return exp
}

func csvValue(v any, typ string, loc *time.Location) string {
	switch x := v.(type) {
	case nil:
		if typ == ColPercent {
			return "N/A"
		}
		return ""
	case *time.Time:
		if x == nil {
			return ""
		}
		return csvValue(*x, typ, loc)
	case time.Time:
		if typ == ColDate {
			return x.Format(models.DateLayout)
		}
		return x.In(loc).Format("2006-01-02 15:04")
	case bool:
		return yesNo(x)
	case float64:
		return strconv.FormatFloat(x, 'f', 2, 64)
	case *float64:
		if x == nil {
			return csvValue(nil, typ, loc)
		}
		return strconv.FormatFloat(*x, 'f', 2, 64)
	case fmt.Stringer:
		return x.String()
	case string:
		return x
	}
	return fmt.Sprint(v)
}

// ---- report overview ----

// ReportsOverview is the reports dashboard's headline figures.
type ReportsOverview struct {
	AcademicYear      *models.YearRef `json:"academic_year"`
	Students          int             `json:"total_students"`
	ActiveStudents    int             `json:"active_students"`
	Teachers          int             `json:"total_teachers"`
	Guardians         int             `json:"total_guardians"`
	Classes           int             `json:"total_classes"`
	Sections          int             `json:"total_sections"`
	Enrolled          int             `json:"enrolled_students"`
	PublishedExams    int             `json:"published_examinations"`
	PublishedResults  int             `json:"published_results"`
	AverageAttendance *float64        `json:"average_attendance"`
	AttendanceDays    int             `json:"attendance_days"`
	Outstanding       *models.Money   `json:"outstanding_fees"`
	Collected         *models.Money   `json:"collected_payments"`
	CollectedFrom     string          `json:"collected_from"`
	CollectedTo       string          `json:"collected_to"`
	PublishedNotices  int             `json:"published_notices"`
	Unavailable       []string        `json:"unavailable"`
}

// Overview computes the reports dashboard cards for an academic year
// (default: the current one) using the modules' own services.
func (s *ReportService) Overview(ctx context.Context, actor *models.User, rawYear string) (*ReportsOverview, error) {
	errs := validation.Errors{}
	yearID := optionalID(errs, "academic_year_id", rawYear)
	if errs.Any() {
		return nil, apperror.Validation(errs)
	}
	out := &ReportsOverview{Unavailable: []string{}}
	if yearID == nil {
		y, err := s.sys.CurrentYear(ctx)
		if err != nil {
			return nil, apperror.Internal(err)
		}
		out.AcademicYear = y
		if y != nil {
			yearID = &y.ID
		}
	} else {
		names, err := s.repo.Names(ctx, map[string]uuid.UUID{"academic_year_id": *yearID})
		if err != nil {
			return nil, apperror.Internal(err)
		}
		if _, ok := names["academic_year_id"]; !ok {
			return nil, apperror.Validation(map[string]string{"academic_year_id": "That academic year doesn't exist."})
		}
	}
	today := s.now().In(dhaka())
	c, err := s.sys.Overview(ctx, yearID, today)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	out.Students, out.ActiveStudents, out.Teachers, out.Guardians = c.Students, c.ActiveStudents, c.Teachers, c.Guardians
	out.Classes, out.Sections, out.Enrolled = c.Classes, c.Sections, c.Enrolled
	out.PublishedExams, out.PublishedResults, out.PublishedNotices = c.ExamsPublished, c.ResultsPublished, c.PublishedNotices
	if yearID != nil {
		rep, err := s.attendance.ClassWise(ctx, actor, ReportQuery{AcademicYearID: yearID.String()})
		if err == nil {
			out.AverageAttendance, out.AttendanceDays = rep.Totals.Percentage, rep.Sessions
			if out.AcademicYear == nil {
				y := rep.AcademicYear
				out.AcademicYear = &y
			}
		} else {
			out.Unavailable = append(out.Unavailable, "attendance")
		}
	}
	if d, err := s.finance.Dashboard(ctx); err == nil {
		o := d.Outstanding
		out.Outstanding = &o
	} else {
		out.Unavailable = append(out.Unavailable, "outstanding_fees")
	}
	if out.AcademicYear != nil {
		from, to := out.AcademicYear.StartDate, out.AcademicYear.EndDate
		if t := today.Format(models.DateLayout); t < to {
			to = t
		}
		if from <= to {
			if ie, err := s.finance.IncomeExpense(ctx, FinanceReportInput{From: from, To: to}); err == nil {
				col := ie.Collections
				out.Collected, out.CollectedFrom, out.CollectedTo = &col, from, to
			} else {
				out.Unavailable = append(out.Unavailable, "collected_payments")
			}
		}
	}
	sort.Strings(out.Unavailable)
	return out, nil
}

// dhaka is the school's time zone (falls back to a fixed UTC+6).
func dhaka() *time.Location {
	if loc, err := time.LoadLocation("Asia/Dhaka"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Dhaka", 6*3600)
}

// SchoolLocation is the school's time zone for dates in reports and exports.
func SchoolLocation() *time.Location { return dhaka() }
