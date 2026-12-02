package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReportFilter holds the validated filters of a report. Reports only read
// the stored records of Features 03–19; nothing is re-graded or re-totalled.
type ReportFilter struct {
	YearID, ClassID, SectionID, StudentID, TeacherID, SubjectID, ExamID, CategoryID *uuid.UUID
	From, To                                                                        *time.Time
	Status, Gender, AdmissionType, Designation, EmploymentType, AssignmentType      string
	Priority, Role, Linked, Visibility, Search                                      string
	Day                                                                             *int
}

// RawTable is a page of report rows keyed by column.
type RawTable struct {
	Rows  []map[string]any
	Total int
}

// ReportRepository runs the reports that have no existing service.
type ReportRepository interface {
	// Run executes report key. limit/offset page the rows.
	Run(ctx context.Context, key string, f ReportFilter, limit, offset int) (*RawTable, error)
	// Names resolves ids to display names for report headers.
	Names(ctx context.Context, ids map[string]uuid.UUID) (map[string]string, error)
	// PaperTeachers maps "sectionID/subjectID" to the active subject teacher's name.
	PaperTeachers(ctx context.Context, examID uuid.UUID) (map[string]string, error)
	// GradeDistribution counts overall grades of an examination's results.
	GradeDistribution(ctx context.Context, examID uuid.UUID, classID, sectionID *uuid.UUID, publishedOnly bool) (*RawTable, error)
}

// ErrUnknownReport is returned for a report key without a query.
var ErrUnknownReport = fmt.Errorf("unknown report")

// PostgresReportRepository implements ReportRepository.
type PostgresReportRepository struct {
	db *pgxpool.Pool
}

// NewPostgresReportRepository creates the report repository.
func NewPostgresReportRepository(db *pgxpool.Pool) *PostgresReportRepository {
	return &PostgresReportRepository{db: db}
}

type reportQuery struct {
	q      *sqlBuilder
	where  []string
	cols   string
	from   string
	group  string
	order  string
	having string
}

func (rq *reportQuery) cond(c string) { rq.where = append(rq.where, c) }

func (rq *reportQuery) eq(col string, v *uuid.UUID) {
	if v != nil {
		rq.cond(col + " = " + rq.q.arg(*v))
	}
}

func (rq *reportQuery) str(col, v string) {
	if v != "" {
		rq.cond(col + " = " + rq.q.arg(v))
	}
}

func (rq *reportQuery) dates(col string, f ReportFilter) {
	if f.From != nil {
		rq.cond(col + " >= " + rq.q.arg(f.From.Format("2006-01-02")) + "::date")
	}
	if f.To != nil {
		rq.cond(col + " <= " + rq.q.arg(f.To.Format("2006-01-02")) + "::date")
	}
}

func (rq *reportQuery) search(v string, cols ...string) {
	if v == "" {
		return
	}
	p := rq.q.arg("%" + escapeLike(v) + "%")
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = c + " ILIKE " + p
	}
	rq.cond("(" + strings.Join(parts, " OR ") + ")")
}

func (r *PostgresReportRepository) run(ctx context.Context, rq *reportQuery, limit, offset int) (*RawTable, error) {
	sql := "SELECT " + rq.cols + ", count(*) OVER () AS __total FROM " + rq.from
	if len(rq.where) > 0 {
		sql += " WHERE " + strings.Join(rq.where, " AND ")
	}
	if rq.group != "" {
		sql += " GROUP BY " + rq.group
	}
	if rq.having != "" {
		sql += " HAVING " + rq.having
	}
	sql += " ORDER BY " + rq.order + " LIMIT " + rq.q.arg(limit) + " OFFSET " + rq.q.arg(offset)
	t, err := r.query(ctx, sql, rq.q.args...)
	if err != nil {
		return nil, err
	}
	if len(t.Rows) == 0 && offset > 0 {
		// Past the last page: count without paging.
		cnt := "SELECT count(*) FROM (SELECT 1 FROM " + rq.from
		if len(rq.where) > 0 {
			cnt += " WHERE " + strings.Join(rq.where, " AND ")
		}
		if rq.group != "" {
			cnt += " GROUP BY " + rq.group
		}
		if rq.having != "" {
			cnt += " HAVING " + rq.having
		}
		cnt += ") c"
		args := rq.q.args[:len(rq.q.args)-2]
		if err := r.db.QueryRow(ctx, cnt, args...).Scan(&t.Total); err != nil {
			return nil, err
		}
	}
	return t, nil
}

// query reads rows into maps; "__total" becomes RawTable.Total.
func (r *PostgresReportRepository) query(ctx context.Context, sql string, args ...any) (*RawTable, error) {
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	t := &RawTable{Rows: []map[string]any{}}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		row := make(map[string]any, len(vals))
		for i, v := range vals {
			name := fields[i].Name
			if name == "__total" {
				if n, ok := v.(int64); ok {
					t.Total = int(n)
				}
				continue
			}
			row[name] = v
		}
		t.Rows = append(t.Rows, row)
	}
	return t, rows.Err()
}

// Run executes one of the SQL-backed reports.
func (r *PostgresReportRepository) Run(ctx context.Context, key string, f ReportFilter, limit, offset int) (*RawTable, error) {
	rq := &reportQuery{q: &sqlBuilder{}}
	switch key {
	case "student-directory":
		yr := "NULL::uuid"
		if f.YearID != nil {
			yr = rq.q.arg(*f.YearID) + "::uuid"
		}
		rq.cols = `s.admission_number, s.full_name, s.gender, s.admission_date::text AS admission_date, y.name AS academic_year,
			c.name AS class, sec.name AS section, e.roll_number, e.status AS enrollment_status, s.status AS student_status, s.phone, s.guardian_phone`
		rq.from = `students s
			LEFT JOIN LATERAL (SELECT e.* FROM student_enrollments e WHERE e.student_id = s.id AND (` + yr + ` IS NULL OR e.academic_year_id = ` + yr + `)
			                   ORDER BY e.enrollment_date DESC, e.created_at DESC LIMIT 1) e ON TRUE
			LEFT JOIN sections sec ON sec.id = e.section_id LEFT JOIN classes c ON c.id = sec.class_id
			LEFT JOIN academic_years y ON y.id = e.academic_year_id`
		rq.eq("sec.class_id", f.ClassID)
		rq.eq("e.section_id", f.SectionID)
		rq.str("e.status", f.Status)
		rq.str("s.gender", f.Gender)
		rq.str("e.admission_type", f.AdmissionType)
		rq.dates("s.admission_date", f)
		rq.search(f.Search, "s.full_name", "s.admission_number")
		rq.order = "c.display_order NULLS LAST, c.name, sec.name, e.roll_number NULLS LAST, s.full_name"
	case "class-strength":
		rq.cols = `c.name AS class, sec.name AS section, sec.capacity, count(e.id) AS total,
			count(e.id) FILTER (WHERE e.status = 'enrolled') AS enrolled, count(e.id) FILTER (WHERE e.status <> 'enrolled') AS other_status,
			count(e.id) FILTER (WHERE s.gender = 'male') AS male, count(e.id) FILTER (WHERE s.gender = 'female') AS female,
			count(e.id) FILTER (WHERE s.gender = 'other') AS other_gender`
		rq.from = `sections sec JOIN classes c ON c.id = sec.class_id
			LEFT JOIN student_enrollments e ON e.section_id = sec.id LEFT JOIN students s ON s.id = e.student_id`
		rq.eq("sec.academic_year_id", f.YearID)
		rq.eq("sec.class_id", f.ClassID)
		rq.group = "c.id, c.name, c.display_order, sec.id, sec.name, sec.capacity"
		rq.order = "c.display_order, c.name, sec.name"
	case "admissions":
		rq.cols = `s.admission_date::text AS admission_date, s.full_name, s.admission_number, c.name AS class, sec.name AS section,
			e.admission_type, y.name AS academic_year, s.status AS student_status`
		rq.from = `students s
			LEFT JOIN LATERAL (SELECT e.* FROM student_enrollments e WHERE e.student_id = s.id ORDER BY e.enrollment_date, e.created_at LIMIT 1) e ON TRUE
			LEFT JOIN sections sec ON sec.id = e.section_id LEFT JOIN classes c ON c.id = sec.class_id
			LEFT JOIN academic_years y ON y.id = e.academic_year_id`
		rq.dates("s.admission_date", f)
		rq.eq("e.academic_year_id", f.YearID)
		rq.eq("sec.class_id", f.ClassID)
		rq.eq("e.section_id", f.SectionID)
		rq.str("e.admission_type", f.AdmissionType)
		rq.str("s.gender", f.Gender)
		rq.search(f.Search, "s.full_name", "s.admission_number")
		rq.order = "s.admission_date DESC, s.full_name"
	case "enrollments":
		rq.cols = `s.admission_number, s.full_name, y.name AS academic_year, c.name AS class, sec.name AS section, e.roll_number,
			e.status, e.admission_type, e.enrollment_date::text AS enrollment_date`
		rq.from = `student_enrollments e JOIN students s ON s.id = e.student_id JOIN sections sec ON sec.id = e.section_id
			JOIN classes c ON c.id = sec.class_id JOIN academic_years y ON y.id = e.academic_year_id`
		rq.eq("e.academic_year_id", f.YearID)
		rq.eq("sec.class_id", f.ClassID)
		rq.eq("e.section_id", f.SectionID)
		rq.str("e.status", f.Status)
		rq.str("e.admission_type", f.AdmissionType)
		rq.str("s.gender", f.Gender)
		rq.dates("e.enrollment_date", f)
		rq.search(f.Search, "s.full_name", "s.admission_number")
		rq.order = "c.display_order, c.name, sec.name, e.roll_number"
	case "teacher-directory":
		rq.cols = `t.employee_id, t.full_name, t.designation, t.specialization, t.joining_date::text AS joining_date,
			t.employment_type, t.status, (t.user_id IS NOT NULL) AS has_account`
		rq.from = `teachers t`
		rq.str("t.status", f.Status)
		rq.str("t.employment_type", f.EmploymentType)
		if f.Designation != "" {
			rq.cond("t.designation ILIKE " + rq.q.arg(escapeLike(f.Designation)))
		}
		rq.search(f.Search, "t.full_name", "t.employee_id")
		rq.order = "t.full_name, t.employee_id"
	case "teacher-assignments":
		rq.cols = `t.full_name AS teacher, t.employee_id, y.name AS academic_year, c.name AS class, sec.name AS section,
			sub.name AS subject, a.assignment_type, a.status, a.assigned_at`
		rq.from = `teacher_assignments a JOIN teachers t ON t.id = a.teacher_id JOIN academic_years y ON y.id = a.academic_year_id
			JOIN classes c ON c.id = a.class_id JOIN sections sec ON sec.id = a.section_id LEFT JOIN subjects sub ON sub.id = a.subject_id`
		rq.eq("a.academic_year_id", f.YearID)
		rq.eq("a.teacher_id", f.TeacherID)
		rq.eq("a.class_id", f.ClassID)
		rq.eq("a.section_id", f.SectionID)
		rq.eq("a.subject_id", f.SubjectID)
		rq.str("a.status", f.Status)
		rq.str("a.assignment_type", f.AssignmentType)
		if f.Designation != "" {
			rq.cond("t.designation ILIKE " + rq.q.arg(escapeLike(f.Designation)))
		}
		rq.order = "t.full_name, c.display_order, sec.name, sub.name NULLS FIRST"
	case "class-teachers":
		rq.cols = `y.name AS academic_year, c.name AS class, sec.name AS section, t.full_name AS class_teacher, t.employee_id`
		rq.from = `sections sec JOIN classes c ON c.id = sec.class_id JOIN academic_years y ON y.id = sec.academic_year_id
			LEFT JOIN teacher_assignments a ON a.section_id = sec.id AND a.assignment_type = 'class_teacher' AND a.status = 'active'
			LEFT JOIN teachers t ON t.id = a.teacher_id`
		rq.cond("sec.status = 'active'")
		rq.eq("sec.academic_year_id", f.YearID)
		rq.eq("sec.class_id", f.ClassID)
		rq.eq("sec.id", f.SectionID)
		if f.Status == "missing" {
			rq.cond("a.id IS NULL")
		}
		rq.order = "c.display_order, c.name, sec.name"
	case "teacher-workload":
		yr := rq.q.arg(*f.YearID)
		rq.cols = `t.employee_id, t.full_name, t.designation,
			count(DISTINCT a.subject_id) FILTER (WHERE a.assignment_type = 'subject_teacher') AS subjects,
			count(DISTINCT a.section_id) AS sections, count(a.id) AS active_assignments,
			bool_or(a.assignment_type = 'class_teacher') AS class_teacher,
			(SELECT count(*) FROM class_routine_entries re JOIN class_routines r ON r.id = re.routine_id
			 WHERE re.teacher_id = t.id AND re.entry_type = 'class' AND re.is_active AND r.status = 'published' AND r.academic_year_id = ` + yr + `) AS weekly_periods`
		rq.from = `teachers t JOIN teacher_assignments a ON a.teacher_id = t.id AND a.status = 'active' AND a.academic_year_id = ` + yr
		rq.eq("t.id", f.TeacherID)
		rq.str("t.status", f.Status)
		if f.Designation != "" {
			rq.cond("t.designation ILIKE " + rq.q.arg(escapeLike(f.Designation)))
		}
		rq.group = "t.id, t.employee_id, t.full_name, t.designation"
		rq.order = "t.full_name"
	case "examinations":
		rq.cols = `e.name, et.name AS exam_type, y.name AS academic_year, e.start_date::text AS start_date, e.end_date::text AS end_date, e.status,
			(SELECT count(*) FROM examination_classes ec WHERE ec.examination_id = e.id) AS classes,
			(SELECT count(*) FROM examination_schedules es WHERE es.examination_id = e.id) AS papers,
			(SELECT count(*) FROM exam_results r WHERE r.examination_id = e.id) AS results_processed,
			(SELECT count(*) FROM exam_results r WHERE r.examination_id = e.id AND r.published_at IS NOT NULL) AS results_published`
		rq.from = `examinations e JOIN exam_types et ON et.id = e.exam_type_id JOIN academic_years y ON y.id = e.academic_year_id`
		rq.eq("e.academic_year_id", f.YearID)
		rq.str("e.status", f.Status)
		if f.ClassID != nil {
			rq.cond("EXISTS (SELECT 1 FROM examination_classes ec WHERE ec.examination_id = e.id AND ec.class_id = " + rq.q.arg(*f.ClassID) + ")")
		}
		rq.dates("e.start_date", f)
		rq.search(f.Search, "e.name")
		rq.order = "e.start_date DESC, e.name"
	case "class-results":
		rq.cols = `s.full_name, s.admission_number, c.name AS class, sec.name AS section, r.roll_number,
			r.total_obtained::text AS total_obtained, r.total_full::text AS total_full, r.percentage::float8 AS percentage, r.gpa::text AS gpa,
			r.overall_grade, r.passed, r.failed_subjects, r.class_position, r.section_position, r.published_at`
		rq.from = `exam_results r JOIN students s ON s.id = r.student_id JOIN classes c ON c.id = r.class_id JOIN sections sec ON sec.id = r.section_id`
		rq.eq("r.examination_id", f.ExamID)
		rq.eq("r.class_id", f.ClassID)
		rq.eq("r.section_id", f.SectionID)
		if f.Visibility != "all" {
			rq.cond("r.published_at IS NOT NULL")
		}
		switch f.Status {
		case "passed":
			rq.cond("r.passed")
		case "failed":
			rq.cond("NOT r.passed")
		}
		rq.search(f.Search, "s.full_name", "s.admission_number")
		rq.order = "c.display_order, sec.name, r.roll_number"
	case "subject-performance":
		rq.cols = `sr.subject_name AS subject, sr.subject_code, max(sr.full_marks)::text AS full_marks, count(*) AS students,
			count(*) FILTER (WHERE sr.passed) AS passed, count(*) FILTER (WHERE NOT sr.passed) AS failed, count(*) FILTER (WHERE sr.absent) AS absent,
			round(avg(sr.obtained_marks) FILTER (WHERE NOT sr.absent), 2)::text AS average_marks,
			max(sr.obtained_marks) FILTER (WHERE NOT sr.absent)::text AS highest_marks,
			min(sr.obtained_marks) FILTER (WHERE NOT sr.absent)::text AS lowest_marks,
			round(100.0 * count(*) FILTER (WHERE sr.passed) / count(*), 2)::float8 AS pass_percentage`
		rq.from = `exam_subject_results sr JOIN exam_results r ON r.examination_id = sr.examination_id AND r.enrollment_id = sr.enrollment_id`
		rq.eq("sr.examination_id", f.ExamID)
		rq.eq("sr.class_id", f.ClassID)
		rq.eq("sr.section_id", f.SectionID)
		if f.Visibility != "all" {
			rq.cond("r.published_at IS NOT NULL")
		}
		rq.group = "sr.subject_id, sr.subject_name, sr.subject_code"
		rq.order = "sr.subject_name"
	case "routine-weekly":
		rq.cols = `y.name AS academic_year, c.name AS class, sec.name AS section, re.day_of_week, re.period_number,
			to_char(re.start_time, 'HH24:MI') AS start_time, to_char(re.end_time, 'HH24:MI') AS end_time, re.entry_type,
			COALESCE(sub.name, re.label, 'Break') AS subject, t.full_name AS teacher, COALESCE(re.room_number, sec.room_number) AS room, r.status AS routine_status`
		rq.from = `class_routine_entries re JOIN class_routines r ON r.id = re.routine_id JOIN academic_years y ON y.id = r.academic_year_id
			JOIN classes c ON c.id = r.class_id JOIN sections sec ON sec.id = r.section_id
			LEFT JOIN subjects sub ON sub.id = re.subject_id LEFT JOIN teachers t ON t.id = re.teacher_id`
		rq.cond("re.is_active")
		if f.Status == "draft" {
			rq.cond("r.status = 'draft'")
		} else {
			rq.cond("r.status = 'published'")
		}
		rq.eq("r.academic_year_id", f.YearID)
		rq.eq("r.class_id", f.ClassID)
		rq.eq("r.section_id", f.SectionID)
		rq.eq("re.teacher_id", f.TeacherID)
		rq.eq("re.subject_id", f.SubjectID)
		if f.Day != nil {
			rq.cond("re.day_of_week = " + rq.q.arg(*f.Day))
		}
		rq.order = "c.display_order, sec.name, re.day_of_week, re.start_time"
	case "routine-summary":
		rq.cols = `y.name AS academic_year, c.name AS class, sec.name AS section, r.name AS routine, array_to_string(r.working_days, ',') AS working_days,
			count(re.id) FILTER (WHERE re.entry_type = 'class') AS weekly_periods, count(re.id) FILTER (WHERE re.entry_type = 'break') AS weekly_breaks,
			count(DISTINCT re.teacher_id) AS teachers, count(DISTINCT re.subject_id) AS subjects, r.published_at`
		rq.from = `class_routines r JOIN academic_years y ON y.id = r.academic_year_id JOIN classes c ON c.id = r.class_id
			JOIN sections sec ON sec.id = r.section_id LEFT JOIN class_routine_entries re ON re.routine_id = r.id AND re.is_active`
		rq.cond("r.status = 'published'")
		rq.eq("r.academic_year_id", f.YearID)
		rq.eq("r.class_id", f.ClassID)
		rq.eq("r.section_id", f.SectionID)
		rq.group = "r.id, y.name, c.name, c.display_order, sec.name"
		rq.order = "c.display_order, sec.name"
	case "fee-structures":
		rq.cols = `fs.name, fs.code, y.name AS academic_year, c.name AS class, COALESCE(sec.name, 'All sections') AS section, fs.status, fs.revision,
			count(i.id) AS items, count(i.id) FILTER (WHERE i.is_compulsory) AS compulsory_items, count(i.id) FILTER (WHERE NOT i.is_compulsory) AS optional_items,
			string_agg(fc.name || ' — BDT ' || to_char(i.amount, 'FM999999990.00') || ' ' || replace(i.billing_frequency, '_', ' ') ||
			           CASE WHEN i.is_compulsory THEN '' ELSE ' (optional)' END, '; ' ORDER BY i.display_order) AS fee_items,
			string_agg(DISTINCT replace(i.billing_frequency, '_', ' '), ', ') AS billing_frequencies, fs.published_at`
		rq.from = `fee_structures fs JOIN academic_years y ON y.id = fs.academic_year_id JOIN classes c ON c.id = fs.class_id
			LEFT JOIN sections sec ON sec.id = fs.section_id LEFT JOIN fee_structure_items i ON i.structure_id = fs.id
			LEFT JOIN fee_categories fc ON fc.id = i.category_id`
		rq.eq("fs.academic_year_id", f.YearID)
		rq.eq("fs.class_id", f.ClassID)
		rq.str("fs.status", f.Status)
		rq.group = "fs.id, y.name, c.name, c.display_order, sec.name"
		rq.order = "y.name DESC, c.display_order, fs.name, fs.revision"
	case "guardian-accounts":
		rq.cols = `u.first_name || ' ' || u.last_name AS guardian, u.username, u.status AS account_status,
			count(l.id) FILTER (WHERE l.status = 'active') AS linked_children,
			string_agg(s.full_name || ' (' || l.relationship || ')', '; ' ORDER BY s.full_name) FILTER (WHERE l.status = 'active') AS children,
			u.created_at::date::text AS account_created`
		rq.from = `users u LEFT JOIN guardian_student_links l ON l.guardian_user_id = u.id LEFT JOIN students s ON s.id = l.student_id`
		rq.cond("u.role = 'guardian'")
		rq.str("u.status", f.Status)
		rq.search(f.Search, "u.first_name || ' ' || u.last_name", "u.username")
		rq.group = "u.id"
		switch f.Linked {
		case "yes":
			rq.having = "count(l.id) FILTER (WHERE l.status = 'active') > 0"
		case "no":
			rq.having = "count(l.id) FILTER (WHERE l.status = 'active') = 0"
		}
		rq.order = "u.first_name, u.last_name"
	case "student-accounts":
		yr := "NULL::uuid"
		if f.YearID != nil {
			yr = rq.q.arg(*f.YearID) + "::uuid"
		}
		rq.cols = `s.admission_number, s.full_name, s.status AS student_status, e.status AS enrollment_status, c.name AS class, sec.name AS section,
			u.username, u.status AS account_status, u.created_at::date::text AS account_created, s.account_linked_at`
		rq.from = `students s LEFT JOIN users u ON u.id = s.user_id
			LEFT JOIN LATERAL (SELECT e.* FROM student_enrollments e WHERE e.student_id = s.id AND (` + yr + ` IS NULL OR e.academic_year_id = ` + yr + `)
			                   ORDER BY e.enrollment_date DESC LIMIT 1) e ON TRUE
			LEFT JOIN sections sec ON sec.id = e.section_id LEFT JOIN classes c ON c.id = sec.class_id`
		switch f.Linked {
		case "yes":
			rq.cond("s.user_id IS NOT NULL")
		case "no":
			rq.cond("s.user_id IS NULL")
		}
		rq.str("u.status", f.Status)
		rq.eq("sec.class_id", f.ClassID)
		rq.search(f.Search, "s.full_name", "s.admission_number", "u.username")
		rq.order = "s.full_name, s.admission_number"
	case "notice-analytics":
		rq.cols = `n.title, nc.name AS category, n.priority, n.status, n.published_at, count(x.id) AS recipients,
			count(x.id) FILTER (WHERE x.is_read) AS read, count(x.id) FILTER (WHERE NOT x.is_read) AS unread,
			CASE WHEN count(x.id) > 0 THEN round(100.0 * count(x.id) FILTER (WHERE x.is_read) / count(x.id), 2)::float8 END AS read_percentage`
		rq.from = `notices n JOIN notice_categories nc ON nc.id = n.category_id LEFT JOIN notifications x ON x.notice_id = n.id`
		if f.Status != "" {
			rq.str("n.status", f.Status)
		} else {
			rq.cond("n.status IN ('published', 'archived')")
		}
		rq.eq("n.category_id", f.CategoryID)
		rq.str("n.priority", f.Priority)
		rq.dates("(n.published_at AT TIME ZONE 'Asia/Dhaka')::date", f)
		if f.Role != "" {
			rq.cond("EXISTS (SELECT 1 FROM notifications x2 JOIN users u2 ON u2.id = x2.user_id WHERE x2.notice_id = n.id AND u2.role = " + rq.q.arg(f.Role) + ")")
		}
		rq.search(f.Search, "n.title")
		rq.group = "n.id, nc.name"
		rq.order = "n.published_at DESC NULLS LAST, n.title"
	case "notice-roles":
		rq.cols = `u.role, count(DISTINCT x.notice_id) AS notices, count(x.id) AS notifications, count(x.id) FILTER (WHERE x.is_read) AS read,
			count(x.id) FILTER (WHERE NOT x.is_read) AS unread,
			round(100.0 * count(x.id) FILTER (WHERE x.is_read) / count(x.id), 2)::float8 AS read_percentage`
		rq.from = `notifications x JOIN notices n ON n.id = x.notice_id JOIN users u ON u.id = x.user_id`
		rq.cond("n.status IN ('published', 'archived')")
		rq.eq("n.category_id", f.CategoryID)
		rq.str("n.priority", f.Priority)
		rq.dates("(n.published_at AT TIME ZONE 'Asia/Dhaka')::date", f)
		rq.group = "u.role"
		rq.order = "u.role"
	case "notice-categories":
		rq.cols = `nc.name AS category, nc.status AS category_status, count(DISTINCT n.id) AS notices,
			count(DISTINCT n.id) FILTER (WHERE n.status = 'draft') AS drafts, count(DISTINCT n.id) FILTER (WHERE n.status = 'scheduled') AS scheduled,
			count(DISTINCT n.id) FILTER (WHERE n.status = 'published') AS published, count(DISTINCT n.id) FILTER (WHERE n.status = 'archived') AS archived,
			count(x.id) AS recipients, count(x.id) FILTER (WHERE x.is_read) AS read,
			CASE WHEN count(x.id) > 0 THEN round(100.0 * count(x.id) FILTER (WHERE x.is_read) / count(x.id), 2)::float8 END AS read_percentage`
		rq.from = `notice_categories nc LEFT JOIN notices n ON n.category_id = nc.id LEFT JOIN notifications x ON x.notice_id = n.id`
		rq.group = "nc.id, nc.name, nc.status"
		rq.order = "nc.name"
	default:
		return nil, ErrUnknownReport
	}
	return r.run(ctx, rq, limit, offset)
}

// GradeDistribution counts the stored overall grades of an examination.
func (r *PostgresReportRepository) GradeDistribution(ctx context.Context, examID uuid.UUID, classID, sectionID *uuid.UUID, publishedOnly bool) (*RawTable, error) {
	rq := &reportQuery{q: &sqlBuilder{}}
	rq.cols = `r.overall_grade AS grade, count(*) AS students, max(r.gpa)::text AS highest_gpa`
	rq.from = `exam_results r`
	rq.eq("r.examination_id", &examID)
	rq.eq("r.class_id", classID)
	rq.eq("r.section_id", sectionID)
	if publishedOnly {
		rq.cond("r.published_at IS NOT NULL")
	}
	rq.group = "r.overall_grade"
	rq.order = "max(r.gpa) DESC"
	return r.run(ctx, rq, 20, 0)
}

// Names resolves ids to display names (unknown ids are left out).
func (r *PostgresReportRepository) Names(ctx context.Context, ids map[string]uuid.UUID) (map[string]string, error) {
	tables := map[string]string{
		"academic_year_id": "SELECT name FROM academic_years WHERE id = $1",
		"class_id":         "SELECT name FROM classes WHERE id = $1",
		"section_id":       "SELECT c.name || ' – ' || s.name FROM sections s JOIN classes c ON c.id = s.class_id WHERE s.id = $1",
		"student_id":       "SELECT full_name || ' (' || admission_number || ')' FROM students WHERE id = $1",
		"teacher_id":       "SELECT full_name || ' (' || employee_id || ')' FROM teachers WHERE id = $1",
		"subject_id":       "SELECT name FROM subjects WHERE id = $1",
		"examination_id":   "SELECT name FROM examinations WHERE id = $1",
		"account_id":       "SELECT name FROM financial_accounts WHERE id = $1",
		"category_id":      "SELECT name FROM notice_categories WHERE id = $1 UNION ALL SELECT name FROM expense_categories WHERE id = $1",
	}
	out := map[string]string{}
	for k, id := range ids {
		sql, ok := tables[k]
		if !ok {
			continue
		}
		var name string
		if err := r.db.QueryRow(ctx, sql+" LIMIT 1", id).Scan(&name); err == nil {
			out[k] = name
		}
	}
	return out, nil
}

// PaperTeachers maps section/subject pairs of an examination to the active
// subject teacher (Feature 09 assignments).
func (r *PostgresReportRepository) PaperTeachers(ctx context.Context, examID uuid.UUID) (map[string]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT a.section_id::text || '/' || a.subject_id::text, string_agg(DISTINCT t.full_name, ', ')
		FROM examination_schedules es
		JOIN teacher_assignments a ON a.class_id = es.class_id AND a.subject_id = es.subject_id AND a.academic_year_id = es.academic_year_id
		     AND a.status = 'active' AND a.assignment_type = 'subject_teacher'
		JOIN teachers t ON t.id = a.teacher_id
		WHERE es.examination_id = $1 GROUP BY 1`, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}
