package service

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/database"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// TestPostgresReportsAndSettings runs Feature 20 against a real database:
// SQL reports (filters, counts, paging), settings (validation, history,
// conflicts, locked values), the school profile, the audit trail with its
// database guards, and the health checks.
func TestPostgresReportsAndSettings(t *testing.T) {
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
	var profileBefore bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM school_profile)`).Scan(&profileBefore); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		for _, q := range []string{
			`ALTER TABLE setting_changes DISABLE TRIGGER setting_changes_guard`,
			`DELETE FROM setting_changes WHERE changed_by IN (SELECT id FROM users WHERE email LIKE '%' || $1 || '@itest.classora')`,
			`ALTER TABLE setting_changes ENABLE TRIGGER setting_changes_guard`,
			`DELETE FROM system_settings WHERE updated_by IN (SELECT id FROM users WHERE email LIKE '%' || $1 || '@itest.classora')`,
			`DELETE FROM notifications WHERE user_id IN (SELECT id FROM users WHERE email LIKE '%' || $1 || '@itest.classora')`,
			`DELETE FROM notices WHERE title LIKE 'RS ' || upper($1) || '%'`,
			`DELETE FROM guardian_student_links WHERE student_id IN (SELECT id FROM students WHERE admission_number LIKE 'RS' || upper($1) || '%')`,
			`DELETE FROM student_enrollments WHERE student_id IN (SELECT id FROM students WHERE admission_number LIKE 'RS' || upper($1) || '%')`,
			`DELETE FROM teacher_assignments WHERE teacher_id IN (SELECT id FROM teachers WHERE employee_id LIKE 'RS' || upper($1) || '%')`,
			`DELETE FROM class_subjects WHERE subject_id IN (SELECT id FROM subjects WHERE code LIKE 'RS' || upper($1) || '%')`,
			`DELETE FROM subjects WHERE code LIKE 'RS' || upper($1) || '%'`,
			`DELETE FROM students WHERE admission_number LIKE 'RS' || upper($1) || '%'`,
			`DELETE FROM teachers WHERE employee_id LIKE 'RS' || upper($1) || '%'`,
			`DELETE FROM sections WHERE class_id IN (SELECT id FROM classes WHERE name = 'RS ' || upper($1))`,
			`DELETE FROM classes WHERE name = 'RS ' || upper($1)`,
			`DELETE FROM academic_years WHERE name = 'RS ' || upper($1)`,
			`DELETE FROM activity_logs WHERE summary LIKE '%RS ' || upper($1) || '%' OR actor_id IN (SELECT id FROM users WHERE email LIKE '%' || $1 || '@itest.classora')`,
		} {
			_, _ = pool.Exec(bg, strings.ReplaceAll(q, "$1", "'"+lower+"'"))
		}
		if !profileBefore {
			_, _ = pool.Exec(bg, `DELETE FROM school_profile`)
		}
		_, _ = pool.Exec(bg, `DELETE FROM users WHERE email LIKE '%' || $1 || '@itest.classora'`, lower)
	})

	users := repository.NewPostgresUserRepository(pool)
	mkUser := func(name string, role models.Role) *models.User {
		u, err := users.Create(ctx, &models.User{Username: name + lower, Email: name + lower + "@itest.classora", FirstName: name, LastName: "RS " + tag,
			PasswordHash: "$2a$04$abcdefghijklmnopqrstuuJ0M2u0lSSGWl9w3Gz7dyRkXb5mJ6p1G", Role: role, Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	admin, admin2 := mkUser("rsadmin", models.RoleAdmin), mkUser("rsadmin2", models.RoleAdmin)
	su1 := mkUser("rsstu1", models.RoleStudent)
	g1, g2 := mkUser("rsguard1", models.RoleGuardian), mkUser("rsguard2", models.RoleGuardian)
	tu := mkUser("rsteach", models.RoleTeacher)

	yr := 2300 + int(uuid.New()[0])*3 + int(uuid.New()[1])%3
	year := id(`INSERT INTO academic_years (name, start_date, end_date) VALUES ('RS ' || $1, make_date($2, 1, 1), make_date($2, 12, 31)) RETURNING id`, tag, yr)
	class := id(`INSERT INTO classes (name, display_order) VALUES ('RS ' || $1, 951) RETURNING id`, tag)
	secA := id(`INSERT INTO sections (class_id, academic_year_id, name, capacity) VALUES ($1, $2, 'A', 40) RETURNING id`, class, year)
	secB := id(`INSERT INTO sections (class_id, academic_year_id, name) VALUES ($1, $2, 'B') RETURNING id`, class, year)
	subj := id(`INSERT INTO subjects (name, code) VALUES ('RS Maths ' || $1, 'RS' || $1) RETURNING id`, tag)
	exec(`INSERT INTO class_subjects (class_id, subject_id, academic_year_id, is_compulsory) VALUES ($1, $2, $3, true)`, class, subj, year)
	day := func(s string) time.Time { d, _ := time.Parse(models.DateLayout, s); return d }
	students := repository.NewPostgresStudentRepository(pool)
	mkStudent := func(n, name string, gender models.Gender, admitted string, sec uuid.UUID, roll int, admission string) uuid.UUID {
		s, err := students.Create(ctx, &models.Student{AdmissionNumber: "RS" + tag + "-" + n, FullName: name + " " + tag, DateOfBirth: day("2012-03-04"),
			Gender: gender, Address: "Dhaka", GuardianName: "G", GuardianPhone: "01700000000", EmergencyContactName: "C",
			EmergencyContactPhone: "01700000001", AdmissionDate: day(admitted), Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO student_enrollments (student_id, academic_year_id, section_id, roll_number, enrollment_date, admission_type)
			VALUES ($1, $2, $3, $4, make_date($5, 1, 5), $6)`, s.ID, year, sec, roll, yr, admission)
		return s.ID
	}
	s1 := mkStudent("1", "Ayesha", models.GenderFemale, "2020-01-10", secA, 1, "new")
	s2 := mkStudent("2", "Bashir", models.GenderMale, "2021-06-01", secA, 2, "continuing")
	mkStudent("3", "=HYPERLINK(1)", models.GenderFemale, "2021-06-15", secB, 1, "readmission")
	exec(`UPDATE students SET user_id = $2, account_linked_at = now(), account_verification_note = 'checked' WHERE id = $1`, s1, su1.ID)
	exec(`INSERT INTO guardian_student_links (guardian_user_id, student_id, relationship, verification_note, linked_by) VALUES ($1, $2, 'father', 'checked', $3), ($1, $4, 'father', 'checked', $3)`,
		g1.ID, s1, admin.ID, s2)
	tid := id(`INSERT INTO teachers (employee_id, full_name, gender, phone, designation, employment_type, joining_date, user_id, salary)
		VALUES ('RS' || $1 || '1', 'Teacher ' || $1, 'male', '01700000000', 'Senior Teacher', 'full_time', '2020-01-01', $2, 55000) RETURNING id`, tag, tu.ID)
	exec(`INSERT INTO teacher_assignments (teacher_id, academic_year_id, class_id, section_id, subject_id, assignment_type) VALUES ($1, $2, $3, $4, $5, 'subject_teacher')`,
		tid, year, class, secA, subj)
	exec(`INSERT INTO teacher_assignments (teacher_id, academic_year_id, class_id, section_id, assignment_type) VALUES ($1, $2, $3, $4, 'class_teacher')`, tid, year, class, secA)

	activity := repository.NewPostgresActivityRepository(pool)
	sysRepo := repository.NewPostgresSystemRepository(pool)
	notices := NewNoticeService(repository.NewPostgresNoticeRepository(pool), activity, time.UTC)
	reports := NewReportService(repository.NewPostgresReportRepository(pool), sysRepo, NewAttendanceService(repository.NewPostgresAttendanceRepository(pool), activity, time.UTC),
		NewFinanceService(repository.NewPostgresFinanceRepository(pool), activity, time.UTC), nil, NewPromotionService(repository.NewPostgresPromotionRepository(pool), activity), notices)
	run := func(key string, raw map[string]string, page, size int) *ReportTable {
		t.Helper()
		out, err := reports.Run(ctx, admin, key, raw, page, size, false)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		return out
	}
	y := year.String()

	t.Run("student reports", func(t *testing.T) {
		d := run("student-directory", map[string]string{"academic_year_id": y, "class_id": class.String()}, 1, 2)
		if d.Total != 3 || len(d.Rows) != 2 || !d.Paged {
			t.Fatalf("directory paging: total %d rows %d", d.Total, len(d.Rows))
		}
		if d.Rows[0]["full_name"] != "Ayesha "+tag || d.Rows[0]["section"] != "A" {
			t.Errorf("directory order: %v", d.Rows[0])
		}
		if p2 := run("student-directory", map[string]string{"academic_year_id": y, "class_id": class.String()}, 2, 2); len(p2.Rows) != 1 || p2.Total != 3 {
			t.Errorf("page 2: %d rows total %d", len(p2.Rows), p2.Total)
		}
		if p9 := run("student-directory", map[string]string{"academic_year_id": y, "class_id": class.String()}, 9, 2); len(p9.Rows) != 0 || p9.Total != 3 {
			t.Errorf("past the last page: %d rows total %d", len(p9.Rows), p9.Total)
		}
		if f := run("student-directory", map[string]string{"academic_year_id": y, "class_id": class.String(), "gender": "male"}, 1, 10); f.Total != 1 {
			t.Errorf("gender filter: %d", f.Total)
		}
		var names []string
		for _, a := range rsYearFilters(run("student-directory", map[string]string{"academic_year_id": y, "section_id": secB.String()}, 1, 10)) {
			names = append(names, a)
		}
		if len(names) != 1 || names[0] != "Year: RS "+tag {
			t.Errorf("applied filters: %v", names)
		}
		cs := run("class-strength", map[string]string{"academic_year_id": y}, 1, 10)
		if len(cs.Rows) != 2 || cs.Rows[0]["total"] != int64(2) || cs.Rows[0]["male"] != int64(1) || cs.Rows[0]["capacity"] != int32(40) {
			t.Errorf("class strength: %v", cs.Rows)
		}
		ad := run("admissions", map[string]string{"from": "2021-01-01", "to": "2021-12-31", "class_id": class.String()}, 1, 10)
		if ad.Total != 2 || ad.Rows[0]["admission_date"] != "2021-06-15" {
			t.Errorf("admissions in range: %d %v", ad.Total, ad.Rows)
		}
		en := run("enrollments", map[string]string{"academic_year_id": y, "admission_type": "readmission"}, 1, 10)
		if en.Total != 1 || en.Rows[0]["admission_number"] != "RS"+tag+"-3" {
			t.Errorf("enrollments filter: %v", en.Rows)
		}
		if _, err := reports.Run(ctx, admin, "admissions", map[string]string{"from": "2021-12-31", "to": "2021-01-01"}, 1, 10, false); !rsIsValidation(err, "to") {
			t.Errorf("reversed range: %v", err)
		}
		if _, err := reports.Run(ctx, admin, "student-directory", map[string]string{"class_id": uuid.NewString()}, 1, 10, false); !rsIsValidation(err, "class_id") {
			t.Errorf("unknown class: %v", err)
		}
		if _, err := reports.Run(ctx, admin, "student-directory", map[string]string{"gender": "robot"}, 1, 10, false); !rsIsValidation(err, "gender") {
			t.Errorf("bad option: %v", err)
		}
	})

	t.Run("teacher reports never expose salary", func(t *testing.T) {
		dir := run("teacher-directory", map[string]string{"search": "RS" + tag}, 1, 10)
		if dir.Total != 1 || dir.Rows[0]["designation"] != "Senior Teacher" || dir.Rows[0]["has_account"] != true {
			t.Fatalf("directory: %v", dir.Rows)
		}
		for k := range dir.Rows[0] {
			if strings.Contains(k, "salary") || k == "phone" || k == "email" {
				t.Errorf("teacher directory exposes %s", k)
			}
		}
		ct := run("class-teachers", map[string]string{"academic_year_id": y, "class_id": class.String()}, 1, 10)
		if len(ct.Rows) != 2 || ct.Rows[0]["class_teacher"] != "Teacher "+tag || ct.Rows[1]["class_teacher"] != nil || ct.Summary[1].Value != 1 {
			t.Errorf("class teachers: %v %v", ct.Rows, ct.Summary)
		}
		wl := run("teacher-workload", map[string]string{"academic_year_id": y, "teacher_id": tid.String()}, 1, 10)
		if len(wl.Rows) != 1 || wl.Rows[0]["active_assignments"] != int64(2) || wl.Rows[0]["subjects"] != int64(1) || wl.Rows[0]["class_teacher"] != true || wl.Rows[0]["weekly_periods"] != int64(0) {
			t.Errorf("workload: %v", wl.Rows)
		}
	})

	t.Run("account reports", func(t *testing.T) {
		ga := run("guardian-accounts", map[string]string{"search": lower, "linked": "yes"}, 1, 10)
		if ga.Total != 1 || ga.Rows[0]["linked_children"] != int64(2) || !strings.Contains(ga.Rows[0]["children"].(string), "Ayesha "+tag+" (father)") {
			t.Errorf("guardians with children: %v", ga.Rows)
		}
		if gn := run("guardian-accounts", map[string]string{"search": "rsguard2" + lower, "linked": "no"}, 1, 10); gn.Total != 1 {
			t.Errorf("guardians without links: %d", gn.Total)
		}
		_ = g2
		sa := run("student-accounts", map[string]string{"academic_year_id": y, "class_id": class.String(), "linked": "no"}, 1, 10)
		if sa.Total != 2 {
			t.Errorf("students without accounts: %d", sa.Total)
		}
	})

	t.Run("notice analytics counts deliveries without content", func(t *testing.T) {
		cat := id(`SELECT id FROM notice_categories WHERE code = 'GENERAL'`)
		n := id(`INSERT INTO notices (title, body, category_id, status, published_at, recipient_count, created_by) VALUES ('RS ' || $1, 'secret body', $2, 'published', now(), 3, $3) RETURNING id`,
			tag, cat, admin.ID)
		exec(`INSERT INTO notifications (user_id, notice_id, type, title, message, is_read, read_at) VALUES
			($1, $4, 'notice', 'RS', 'secret body', true, now()), ($2, $4, 'notice', 'RS', 'secret body', false, NULL), ($3, $4, 'notice', 'RS', 'secret body', false, NULL)`,
			su1.ID, g1.ID, tu.ID, n)
		na := run("notice-analytics", map[string]string{"search": "RS " + tag}, 1, 10)
		if na.Total != 1 || na.Rows[0]["recipients"] != int64(3) || na.Rows[0]["read"] != int64(1) || na.Rows[0]["read_percentage"] != 33.33 {
			t.Fatalf("analytics: %v", na.Rows)
		}
		for _, v := range na.Rows[0] {
			if s, ok := v.(string); ok && strings.Contains(s, "secret") {
				t.Errorf("notification content exposed")
			}
		}
		if f := run("notice-analytics", map[string]string{"search": "RS " + tag, "role": "admin"}, 1, 10); f.Total != 0 {
			t.Errorf("role filter: %d", f.Total)
		}
		roles := run("notice-roles", nil, 1, 10)
		if len(roles.Rows) == 0 {
			t.Error("no role rows")
		}
	})

	t.Run("csv export formats and escapes values", func(t *testing.T) {
		out, err := reports.Run(ctx, admin, "student-directory", map[string]string{"academic_year_id": y, "section_id": secB.String()}, 1, 1, true)
		if err != nil {
			t.Fatal(err)
		}
		exp := out.CSV(SchoolLocation())
		if len(exp.Rows) != 1 || exp.Header[0] != "Student ID" || exp.Rows[0][1] != "=HYPERLINK(1) "+tag {
			t.Fatalf("csv: %v %v", exp.Header, exp.Rows)
		}
		if _, err := reports.Run(ctx, admin, "class-results", map[string]string{"examination_id": uuid.NewString()}, 1, 10, false); !rsIsValidation(err, "examination_id") {
			t.Errorf("unknown examination: %v", err)
		}
		if _, err := reports.Run(ctx, admin, "class-results", nil, 1, 10, false); !rsIsValidation(err, "examination_id") {
			t.Errorf("examination is required: %v", err)
		}
		if v := csvValue(nil, ColPercent, time.UTC); v != "N/A" {
			t.Errorf("empty percentage: %q", v)
		}
		if v := csvValue(models.Money(150050), ColMoney, time.UTC); v != "1500.50" {
			t.Errorf("money: %q", v)
		}
	})

	t.Run("settings: validation, history, no-ops and conflicts", func(t *testing.T) {
		svc := NewSettingsService(sysRepo)
		res, err := svc.Update(ctx, admin, UpdateSettingsInput{Values: map[string]any{"general.date_format": "iso", "attendance.low_threshold": float64(80),
			"routine.default_working_days": []any{float64(4), float64(0), float64(1), float64(4)}}, Reason: "Term starts"})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Changed) != 3 {
			t.Fatalf("changed: %v", res.Changed)
		}
		v := svc.Value(ctx, "routine.default_working_days").([]int)
		if len(v) != 3 || v[0] != 0 || v[2] != 4 {
			t.Errorf("days normalised: %v", v)
		}
		again, err := svc.Update(ctx, admin, UpdateSettingsInput{Values: map[string]any{"general.date_format": "iso"}})
		if err != nil || len(again.Changed) != 0 {
			t.Errorf("unchanged value saved again: %v %v", again, err)
		}
		if _, err := svc.Update(ctx, admin, UpdateSettingsInput{Values: map[string]any{"general.timezone": "UTC"}}); !rsIsValidation(err, "values.general.timezone") {
			t.Errorf("locked setting changed: %v", err)
		}
		if _, err := svc.Update(ctx, admin, UpdateSettingsInput{Values: map[string]any{"attendance.low_threshold": 80.5}}); !rsIsValidation(err, "values.attendance.low_threshold") {
			t.Errorf("fractional threshold: %v", err)
		}
		if _, err := svc.Update(ctx, admin2, UpdateSettingsInput{Values: map[string]any{"general.date_format": "medium"}}); err != nil {
			t.Fatal(err)
		}
		h, err := svc.Changes(ctx, "general.date_format", 1, 10)
		if err != nil {
			t.Fatal(err)
		}
		mine := []models.SettingChange{}
		for _, c := range h.Changes {
			if c.ChangedBy != nil && (c.ChangedBy.ID == admin.ID || c.ChangedBy.ID == admin2.ID) {
				mine = append(mine, c)
			}
		}
		if len(mine) != 2 || mine[0].PreviousValue != "iso" || mine[0].NewValue != "medium" || mine[1].PreviousValue != nil || *mine[1].Reason != "Term starts" || mine[0].Label != "Date format" {
			t.Errorf("history: %+v", mine)
		}
		// A stale version (someone saved in between) is refused as a whole.
		stored, _ := sysRepo.Settings(ctx)
		err = sysRepo.SaveSettings(ctx, []repository.SettingWrite{{Key: "general.date_format", Value: "iso", ExpectVersion: stored["general.date_format"].Version - 1}}, admin.ID, nil, "x")
		if !errors.Is(err, repository.ErrSettingsConflict) {
			t.Errorf("stale write: %v", err)
		}
		var logged int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM activity_logs WHERE action = 'settings.updated' AND actor_id IN ($1, $2)`, admin.ID, admin2.ID).Scan(&logged)
		if logged != 2 {
			t.Errorf("settings activity entries: %d", logged)
		}
		if _, err := pool.Exec(ctx, `UPDATE setting_changes SET new_value = '"x"' WHERE changed_by = $1`, admin.ID); err == nil {
			t.Error("settings history was edited")
		}
		if _, err := pool.Exec(ctx, `DELETE FROM setting_changes WHERE changed_by = $1`, admin.ID); err == nil {
			t.Error("settings history was deleted")
		}
		d, err := svc.Display(ctx)
		if err != nil || d.Values["general.date_format"] != "medium" {
			t.Errorf("display: %v %v", d, err)
		}
		if d.Values["attendance.low_threshold"] != 80 {
			t.Errorf("display threshold: %v", d.Values["attendance.low_threshold"])
		}
	})

	t.Run("school profile", func(t *testing.T) {
		if profileBefore {
			t.Skip("the test database already has a school profile")
		}
		svc := NewSettingsService(sysRepo)
		if err := svc.SetLogo(ctx, admin, []byte("\x89PNG\r\n\x1a\n0000")); err == nil || !strings.Contains(err.Error(), "") {
			var ae *apperror.Error
			if !errors.As(err, &ae) || ae.Code != "SCHOOL_PROFILE_MISSING" {
				t.Errorf("logo before profile: %v", err)
			}
		}
		p, err := svc.SaveProfile(ctx, admin, SchoolProfileInput{SchoolName: "  Classora   High School ", Email: "Office@School.EDU.bd", Phone: "+8801711000000",
			Website: "https://school.edu.bd", EstablishedYear: rsPtr(1990)})
		if err != nil {
			t.Fatal(err)
		}
		if !p.Configured || p.SchoolName != "Classora High School" || *p.Email != "office@school.edu.bd" || p.Version != 1 {
			t.Errorf("profile: %+v", p)
		}
		if _, err := svc.SaveProfile(ctx, admin, SchoolProfileInput{SchoolName: "Other", Version: 0}); !rsIsConflict(err) {
			t.Errorf("second create: %v", err)
		}
		p2, err := svc.SaveProfile(ctx, admin, SchoolProfileInput{SchoolName: "Classora High School", Email: "office@school.edu.bd", Phone: "+8801711000000",
			Website: "https://school.edu.bd", EstablishedYear: rsPtr(1990), Version: 1})
		if err != nil || p2.Version != 1 {
			t.Errorf("unchanged save bumped the version: %v %v", p2, err)
		}
		if _, err := svc.SaveProfile(ctx, admin, SchoolProfileInput{SchoolName: "New name", Version: 7}); !rsIsConflict(err) {
			t.Errorf("stale version: %v", err)
		}
		if err := svc.SetLogo(ctx, admin, []byte("not an image")); !rsIsValidation(err, "logo") {
			t.Errorf("invalid logo: %v", err)
		}
	})

	t.Run("audit trail", func(t *testing.T) {
		exec(`INSERT INTO activity_logs (actor_id, action, entity_type, summary, metadata) VALUES ($1, 'user.updated', 'user', 'RS ' || $2 || ' audit', '{"password_hash": "x", "role": "admin", "nested": {"token": "y", "ok": 1}}')`, admin.ID, tag)
		sys := NewSystemService(sysRepo, nil, nil, database.KnownVersions)
		l, err := sys.AuditLogs(ctx, AuditInput{Search: "RS " + tag + " audit", Module: "user", ActorID: admin.ID.String(), Page: 1, PageSize: 5})
		if err != nil || l.Total != 1 {
			t.Fatalf("audit filter: %v %v", l, err)
		}
		e := l.Entries[0]
		if _, ok := e.Metadata["password_hash"]; ok || e.Metadata["role"] != "admin" || e.Actor == nil || e.Actor.Username != "rsadmin"+lower {
			t.Errorf("entry: %+v", e)
		}
		if nested := e.Metadata["nested"].(map[string]any); nested["token"] != nil || nested["ok"] == nil {
			t.Errorf("nested metadata not redacted: %v", nested)
		}
		one, err := sys.AuditLog(ctx, e.ID)
		if err != nil || one.ID != e.ID {
			t.Errorf("one entry: %v", err)
		}
		if _, err := sys.AuditLog(ctx, 1<<62); err == nil {
			t.Error("missing entry found")
		}
		if _, err := pool.Exec(ctx, `UPDATE activity_logs SET summary = 'changed' WHERE id = $1`, e.ID); err == nil {
			t.Error("activity log entry was edited")
		}
		if _, err := sys.AuditLogs(ctx, AuditInput{Module: "user; DROP TABLE x", Page: 1}); !rsIsValidation(err, "module") {
			t.Errorf("module validation: %v", err)
		}
		if _, err := sys.AuditLogs(ctx, AuditInput{From: "2026-12-02", To: "2026-12-01", Page: 1}); !rsIsValidation(err, "to") {
			t.Errorf("date range validation: %v", err)
		}
		opts, err := sys.AuditOptions(ctx)
		if err != nil || len(opts.Modules) == 0 {
			t.Errorf("options: %v", err)
		}
		// Removing an account keeps its history (the actor is cleared, nothing else changes).
		tmp := mkUser("rstemp", models.RoleAdmin)
		exec(`INSERT INTO activity_logs (actor_id, action, entity_type, summary) VALUES ($1, 'user.updated', 'user', 'RS ' || $2 || ' temp')`, tmp.ID, tag)
		exec(`DELETE FROM users WHERE id = $1`, tmp.ID)
		var actor *uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT actor_id FROM activity_logs WHERE summary = 'RS ' || $1 || ' temp'`, tag).Scan(&actor); err != nil || actor != nil {
			t.Errorf("history after account removal: %v %v", actor, err)
		}
	})

	t.Run("health", func(t *testing.T) {
		sys := NewSystemService(sysRepo, nil, nil, database.KnownVersions)
		h := sys.Health(ctx)
		if h.Status != HealthHealthy || h.PendingMigration != 0 || h.MigrationVersion != "0020_reports_settings" || h.LastDatabaseOK == nil {
			t.Errorf("health: %+v", h)
		}
		pending := NewSystemService(sysRepo, nil, nil, func() ([]string, error) { return []string{"9999_future"}, nil })
		if h := pending.Health(ctx); h.Status != HealthDegraded || h.PendingMigration != 1 {
			t.Errorf("pending migration: %+v", h)
		}
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if h := sys.Health(cancelled); h.Status != HealthUnavailable || h.DatabaseLatency != nil {
			t.Errorf("unreachable database: %+v", h)
		}
	})
}

func rsYearFilters(t *ReportTable) []string {
	out := []string{}
	for _, a := range t.Filters {
		if a.Key == "academic_year_id" {
			out = append(out, "Year: "+a.Value)
		}
	}
	return out
}

func rsPtr[T any](v T) *T { return &v }

func rsIsValidation(err error, field string) bool {
	var ae *apperror.Error
	if !errors.As(err, &ae) || ae.Status != 422 {
		return false
	}
	_, ok := ae.Details[field]
	return ok
}

func rsIsConflict(err error) bool {
	var ae *apperror.Error
	return errors.As(err, &ae) && ae.Status == 409
}
