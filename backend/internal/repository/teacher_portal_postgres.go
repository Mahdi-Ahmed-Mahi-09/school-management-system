package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
)

// PostgresTeacherPortalRepository reads the teacher portal's own data.
type PostgresTeacherPortalRepository struct {
	db *pgxpool.Pool
}

// NewPostgresTeacherPortalRepository creates the repository.
func NewPostgresTeacherPortalRepository(db *pgxpool.Pool) *PostgresTeacherPortalRepository {
	return &PostgresTeacherPortalRepository{db: db}
}

var _ TeacherPortalRepository = (*PostgresTeacherPortalRepository)(nil)

// TeacherForAccount resolves the teacher linked to an account.
func (r *PostgresTeacherPortalRepository) TeacherForAccount(ctx context.Context, userID uuid.UUID) (*PortalTeacher, error) {
	var (
		t      PortalTeacher
		status string
	)
	err := r.db.QueryRow(ctx, `SELECT id, employee_id, full_name, status, photo_updated_at FROM teachers WHERE user_id = $1`, userID).
		Scan(&t.ID, &t.EmployeeID, &t.FullName, &status, &t.PhotoUpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("resolve teacher for account: %w", err)
	}
	t.Status = models.Status(status)
	return &t, nil
}

// UpdateContact changes only phone, email and address.
func (r *PostgresTeacherPortalRepository) UpdateContact(ctx context.Context, teacherID uuid.UUID, c TeacherContact, actorID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `UPDATE teachers SET phone = $2, email = $3, address = $4, updated_by = $5, updated_at = now() WHERE id = $1`,
		teacherID, c.Phone, c.Email, c.Address, actorID)
	if err != nil {
		return fmt.Errorf("update teacher contact: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const teacherStudentSelect = `
	SELECT e.id, s.id, s.admission_number, s.full_name, s.status, s.photo_updated_at, e.roll_number, e.status,
	       y.id, y.name, y.status, y.is_current, y.start_date, y.end_date,
	       c.id, c.name, c.code, c.display_order, c.status, sec.id, sec.name, sec.code, sec.status
	FROM student_enrollments e
	JOIN students s ON s.id = e.student_id
	JOIN sections sec ON sec.id = e.section_id
	JOIN classes c ON c.id = sec.class_id
	JOIN academic_years y ON y.id = e.academic_year_id`

func scanTeacherStudent(row pgx.Row) (*TeacherStudent, error) {
	var (
		t                                    TeacherStudent
		sStatus, eStatus, yStatus, cSt, secS string
		start, end                           time.Time
	)
	if err := row.Scan(&t.EnrollmentID, &t.StudentID, &t.Admission, &t.FullName, &sStatus, &t.PhotoUpdatedAt, &t.RollNumber, &eStatus,
		&t.AcademicYear.ID, &t.AcademicYear.Name, &yStatus, &t.AcademicYear.IsCurrent, &start, &end,
		&t.Class.ID, &t.Class.Name, &t.Class.Code, &t.Class.DisplayOrder, &cSt, &t.Section.ID, &t.Section.Name, &t.Section.Code, &secS); err != nil {
		return nil, err
	}
	t.StudentStatus, t.Status = models.Status(sStatus), models.EnrollmentStatus(eStatus)
	t.AcademicYear.Status = models.AcademicYearStatus(yStatus)
	t.AcademicYear.StartDate, t.AcademicYear.EndDate = start.Format(models.DateLayout), end.Format(models.DateLayout)
	t.Class.Status, t.Section.Status, t.Section.ClassID = models.Status(cSt), models.Status(secS), t.Class.ID
	return &t, nil
}

// Students lists the enrollments of the given sections, in class, section
// and roll order. An empty section list returns nothing.
func (r *PostgresTeacherPortalRepository) Students(ctx context.Context, f TeacherStudentFilter) ([]TeacherStudent, int, error) {
	out := []TeacherStudent{}
	if len(f.SectionIDs) == 0 {
		return out, 0, nil
	}
	args := []any{f.SectionIDs}
	where := ` WHERE e.section_id = ANY($1)`
	if f.Status != nil {
		args = append(args, string(*f.Status))
		where += fmt.Sprintf(` AND e.status = $%d`, len(args))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		args = append(args, "%"+escapeLike(strings.ToLower(q))+"%")
		where += fmt.Sprintf(` AND (lower(s.full_name) LIKE $%d ESCAPE '\' OR lower(s.admission_number) LIKE $%d ESCAPE '\')`, len(args), len(args))
	}
	var total int
	if err := r.db.QueryRow(ctx, `SELECT count(*) FROM student_enrollments e JOIN students s ON s.id = e.student_id`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count teacher students: %w", err)
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	rows, err := r.db.Query(ctx, teacherStudentSelect+where+
		fmt.Sprintf(` ORDER BY y.start_date DESC, c.display_order, lower(c.name), lower(sec.name), e.roll_number LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list teacher students: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		t, err := scanTeacherStudent(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *t)
	}
	return out, total, rows.Err()
}

// StudentInSections is the student's enrollment in one of the sections.
func (r *PostgresTeacherPortalRepository) StudentInSections(ctx context.Context, studentID uuid.UUID, sectionIDs []uuid.UUID) (*TeacherStudent, error) {
	if len(sectionIDs) == 0 {
		return nil, ErrNotFound
	}
	t, err := scanTeacherStudent(r.db.QueryRow(ctx, teacherStudentSelect+` WHERE e.student_id = $1 AND e.section_id = ANY($2) ORDER BY y.start_date DESC LIMIT 1`,
		studentID, sectionIDs))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("student in sections: %w", err)
	}
	return t, nil
}

// EnrolledCounts counts currently enrolled students per section.
func (r *PostgresTeacherPortalRepository) EnrolledCounts(ctx context.Context, sectionIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(sectionIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `SELECT section_id, count(*) FROM student_enrollments WHERE section_id = ANY($1) AND status = 'enrolled' GROUP BY section_id`, sectionIDs)
	if err != nil {
		return nil, fmt.Errorf("count enrolled: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id uuid.UUID
			n  int
		)
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}
