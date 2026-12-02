package repository_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/database"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// TestPostgresTeacherPortal exercises the teacher portal's own queries
// (Feature 18): resolving the teacher from the account, students limited to
// given sections, a student's enrollment in those sections only, enrolled
// counts, contact-only updates and the database guard that only teacher
// accounts are linked to teacher records.
func TestPostgresTeacherPortal(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := database.MigrateUp(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	tag := strings.ToUpper(uuid.NewString()[:8])
	lower := strings.ToLower(tag)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	id := func(q string, args ...any) uuid.UUID {
		t.Helper()
		var v uuid.UUID
		if err := pool.QueryRow(ctx, q, args...).Scan(&v); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return v
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`DELETE FROM student_enrollments WHERE student_id IN (SELECT id FROM students WHERE admission_number LIKE 'TP' || $1 || '%')`,
			`DELETE FROM teacher_assignments WHERE teacher_id IN (SELECT id FROM teachers WHERE employee_id LIKE 'TP' || $1 || '%')`,
			`DELETE FROM class_subjects WHERE subject_id IN (SELECT id FROM subjects WHERE code LIKE 'TP' || $1 || '%')`,
			`DELETE FROM subjects WHERE code LIKE 'TP' || $1 || '%'`,
			`DELETE FROM students WHERE admission_number LIKE 'TP' || $1 || '%'`,
			`DELETE FROM teachers WHERE employee_id LIKE 'TP' || $1 || '%'`,
			`DELETE FROM sections WHERE class_id IN (SELECT id FROM classes WHERE name = 'TP ' || $1)`,
			`DELETE FROM classes WHERE name = 'TP ' || $1`,
			`DELETE FROM academic_years WHERE name = 'TP ' || $1`,
		} {
			_, _ = pool.Exec(bg, q, tag)
		}
		_, _ = pool.Exec(bg, `DELETE FROM users WHERE email LIKE '%' || $1 || '@itest.classora'`, lower)
	})
	users := repository.NewPostgresUserRepository(pool)
	mkUser := func(name string, role models.Role) *models.User {
		u, err := users.Create(ctx, &models.User{Username: name + lower, Email: name + lower + "@itest.classora", FirstName: name, LastName: "Test",
			PasswordHash: "$2a$04$abcdefghijklmnopqrstuuJ0M2u0lSSGWl9w3Gz7dyRkXb5mJ6p1G", Role: role, Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	tu1, tu2, su := mkUser("tpteach1", models.RoleTeacher), mkUser("tpteach2", models.RoleTeacher), mkUser("tpstud", models.RoleStudent)

	year := id(`INSERT INTO academic_years (name, start_date, end_date) VALUES ('TP ' || $1, '2026-01-01', '2026-12-31') RETURNING id`, tag)
	class := id(`INSERT INTO classes (name, display_order) VALUES ('TP ' || $1, 900) RETURNING id`, tag)
	secA := id(`INSERT INTO sections (class_id, academic_year_id, name) VALUES ($1, $2, 'A') RETURNING id`, class, year)
	secB := id(`INSERT INTO sections (class_id, academic_year_id, name) VALUES ($1, $2, 'B') RETURNING id`, class, year)
	subj := id(`INSERT INTO subjects (name, code) VALUES ('TP Maths ' || $1, 'TP' || $1) RETURNING id`, tag)
	exec(`INSERT INTO class_subjects (class_id, subject_id, academic_year_id, is_compulsory) VALUES ($1, $2, $3, true)`, class, subj, year)
	mkTeacher := func(n string, user *uuid.UUID) uuid.UUID {
		return id(`INSERT INTO teachers (employee_id, full_name, gender, phone, designation, employment_type, joining_date, user_id)
			VALUES ('TP' || $1 || $2, 'Teacher ' || $2, 'male', '01700000000', 'Assistant Teacher', 'full_time', '2020-01-01', $3) RETURNING id`, tag, n, user)
	}
	t1 := mkTeacher("1", &tu1.ID)
	t2 := mkTeacher("2", nil)
	exec(`INSERT INTO teacher_assignments (teacher_id, academic_year_id, class_id, section_id, subject_id, assignment_type) VALUES ($1, $2, $3, $4, $5, 'subject_teacher')`,
		t1, year, class, secA, subj)
	students := repository.NewPostgresStudentRepository(pool)
	day := func(s string) time.Time { d, _ := time.Parse(models.DateLayout, s); return d }
	mkStudent := func(n, name string, sec uuid.UUID, roll int, status string) uuid.UUID {
		s, err := students.Create(ctx, &models.Student{AdmissionNumber: "TP" + tag + "-" + n, FullName: name, DateOfBirth: day("2012-03-04"),
			Gender: models.GenderFemale, Address: "Dhaka", GuardianName: "G", GuardianPhone: "01700000000", EmergencyContactName: "C",
			EmergencyContactPhone: "01700000001", AdmissionDate: day("2020-01-01"), Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO student_enrollments (student_id, academic_year_id, section_id, roll_number, enrollment_date, status) VALUES ($1, $2, $3, $4, '2026-01-05', $5)`,
			s.ID, year, sec, roll, status)
		return s.ID
	}
	a1 := mkStudent("1", "Ayesha", secA, 2, "enrolled")
	mkStudent("2", "Bashir", secA, 1, "enrolled")
	mkStudent("3", "Chaity", secA, 3, "withdrawn")
	b1 := mkStudent("4", "Dipu", secB, 1, "enrolled")

	repo := repository.NewPostgresTeacherPortalRepository(pool)
	// The teacher comes from the account link only.
	got, err := repo.TeacherForAccount(ctx, tu1.ID)
	if err != nil || got.ID != t1 || got.Status != models.StatusActive {
		t.Fatalf("resolve: %+v %v", got, err)
	}
	if _, err := repo.TeacherForAccount(ctx, tu2.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unlinked teacher account resolved: %v", err)
	}

	// Students are limited to the sections passed in, in roll order.
	list, total, err := repo.Students(ctx, repository.TeacherStudentFilter{SectionIDs: []uuid.UUID{secA}, Page: 1, PageSize: 10})
	if err != nil || total != 3 || len(list) != 3 || list[0].FullName != "Bashir" || list[1].FullName != "Ayesha" {
		t.Fatalf("section A students: %d %+v %v", total, list, err)
	}
	for _, s := range list {
		if s.Section.ID != secA {
			t.Errorf("student from another section: %+v", s)
		}
	}
	enrolled := models.EnrollmentEnrolled
	if _, total, _ := repo.Students(ctx, repository.TeacherStudentFilter{SectionIDs: []uuid.UUID{secA}, Status: &enrolled, Page: 1, PageSize: 10}); total != 2 {
		t.Errorf("enrolled only: %d", total)
	}
	if list, total, _ := repo.Students(ctx, repository.TeacherStudentFilter{SectionIDs: []uuid.UUID{secA}, Search: "ayes", Page: 1, PageSize: 10}); total != 1 || list[0].StudentID != a1 {
		t.Errorf("search: %d", total)
	}
	if list, total, _ := repo.Students(ctx, repository.TeacherStudentFilter{SectionIDs: []uuid.UUID{secA}, Search: "%", Page: 1, PageSize: 10}); total != 0 || len(list) != 0 {
		t.Errorf("LIKE wildcard not escaped: %d", total)
	}
	if list, total, _ := repo.Students(ctx, repository.TeacherStudentFilter{Page: 1, PageSize: 10}); total != 0 || len(list) != 0 {
		t.Errorf("no sections must mean no students: %d", total)
	}
	if list, _, _ := repo.Students(ctx, repository.TeacherStudentFilter{SectionIDs: []uuid.UUID{secA}, Page: 2, PageSize: 2}); len(list) != 1 {
		t.Errorf("paging: %d", len(list))
	}

	// A student is only found through the given sections.
	if s, err := repo.StudentInSections(ctx, a1, []uuid.UUID{secA}); err != nil || s.StudentID != a1 || s.RollNumber != 2 {
		t.Errorf("own student: %+v %v", s, err)
	}
	if _, err := repo.StudentInSections(ctx, b1, []uuid.UUID{secA}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("other section's student found: %v", err)
	}
	if _, err := repo.StudentInSections(ctx, a1, nil); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("no sections: %v", err)
	}
	counts, err := repo.EnrolledCounts(ctx, []uuid.UUID{secA, secB})
	if err != nil || counts[secA] != 2 || counts[secB] != 1 {
		t.Errorf("enrolled counts: %v %v", counts, err)
	}

	// Contact-only update.
	email, addr := "t1@example.com", "Road 1, Sylhet"
	if err := repo.UpdateContact(ctx, t1, repository.TeacherContact{Phone: "+8801711222333", Email: &email, Address: &addr}, tu1.ID); err != nil {
		t.Fatal(err)
	}
	var phone, name, designation string
	if err := pool.QueryRow(ctx, `SELECT phone, full_name, designation FROM teachers WHERE id = $1`, t1).Scan(&phone, &name, &designation); err != nil ||
		phone != "+8801711222333" || name != "Teacher 1" || designation != "Assistant Teacher" {
		t.Errorf("contact update: %s %s %s %v", phone, name, designation, err)
	}
	if err := repo.UpdateContact(ctx, uuid.New(), repository.TeacherContact{Phone: "1"}, tu1.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unknown teacher: %v", err)
	}

	// Only teacher accounts can be linked to a teacher record (migration 0018).
	var pgErr *pgconn.PgError
	if _, err := pool.Exec(ctx, `UPDATE teachers SET user_id = $2 WHERE id = $1`, t2, su.ID); !errors.As(err, &pgErr) || pgErr.ConstraintName != "teachers_account_teacher_role" {
		t.Errorf("student account linked to a teacher record: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE teachers SET user_id = $2 WHERE id = $1`, t2, tu1.ID); !errors.As(err, &pgErr) || pgErr.ConstraintName != "teachers_user_id_key" {
		t.Errorf("one account linked to two teachers: %v", err)
	}
	exec(`UPDATE teachers SET user_id = $2 WHERE id = $1`, t2, tu2.ID)
	if got, err := repo.TeacherForAccount(ctx, tu2.ID); err != nil || got.ID != t2 {
		t.Errorf("linked teacher account: %+v %v", got, err)
	}
	// Unrelated edits of a linked teacher still work.
	exec(`UPDATE teachers SET designation = 'Senior Teacher' WHERE id = $1`, t2)
}
