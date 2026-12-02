package service

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/database"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// TestPostgresNotices runs Feature 19 against a real database: recipient
// resolution through enrollments, linked accounts, guardian links and
// teacher assignments; de-duplication; publication, scheduling (due
// processing, idempotency, concurrency), cancellation, archival and expiry;
// the personal inbox (own records only) and event notifications.
func TestPostgresNotices(t *testing.T) {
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
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM notifications WHERE user_id IN (SELECT id FROM users WHERE email LIKE '%' || $1 || '@itest.classora')`, lower)
		for _, q := range []string{
			`DELETE FROM notices WHERE title LIKE 'NT ' || $1 || '%'`,
			`DELETE FROM notice_categories WHERE code LIKE 'NT' || $1 || '%'`,
			`DELETE FROM guardian_student_links WHERE student_id IN (SELECT id FROM students WHERE admission_number LIKE 'NT' || $1 || '%')`,
			`DELETE FROM student_enrollments WHERE student_id IN (SELECT id FROM students WHERE admission_number LIKE 'NT' || $1 || '%')`,
			`DELETE FROM teacher_assignments WHERE teacher_id IN (SELECT id FROM teachers WHERE employee_id LIKE 'NT' || $1 || '%')`,
			`DELETE FROM class_subjects WHERE subject_id IN (SELECT id FROM subjects WHERE code LIKE 'NT' || $1 || '%')`,
			`DELETE FROM subjects WHERE code LIKE 'NT' || $1 || '%'`,
			`DELETE FROM students WHERE admission_number LIKE 'NT' || $1 || '%'`,
			`DELETE FROM teachers WHERE employee_id LIKE 'NT' || $1 || '%'`,
			`DELETE FROM sections WHERE class_id IN (SELECT id FROM classes WHERE name = 'NT ' || $1)`,
			`DELETE FROM classes WHERE name = 'NT ' || $1`,
			`DELETE FROM academic_years WHERE name = 'NT ' || $1`,
			`DELETE FROM activity_logs WHERE summary LIKE '%NT ' || $1 || '%'`,
		} {
			_, _ = pool.Exec(bg, q, tag)
		}
		_, _ = pool.Exec(bg, `DELETE FROM users WHERE email LIKE '%' || $1 || '@itest.classora'`, lower)
	})
	users := repository.NewPostgresUserRepository(pool)
	mkUser := func(name string, role models.Role, status models.Status) *models.User {
		u, err := users.Create(ctx, &models.User{Username: name + lower, Email: name + lower + "@itest.classora", FirstName: name, LastName: "Test",
			PasswordHash: "$2a$04$abcdefghijklmnopqrstuuJ0M2u0lSSGWl9w3Gz7dyRkXb5mJ6p1G", Role: role, Status: status})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	admin := mkUser("ntadmin", models.RoleAdmin, models.StatusActive)
	su1, su2, su3 := mkUser("ntstu1", models.RoleStudent, models.StatusActive), mkUser("ntstu2", models.RoleStudent, models.StatusActive), mkUser("ntstu3", models.RoleStudent, models.StatusActive)
	g1, g2 := mkUser("ntguard1", models.RoleGuardian, models.StatusActive), mkUser("ntguard2", models.RoleGuardian, models.StatusActive)
	tu1, tu2 := mkUser("ntteach1", models.RoleTeacher, models.StatusActive), mkUser("ntteach2", models.RoleTeacher, models.StatusActive)

	// A year of its own (academic years can't overlap).
	yr := 2200 + int(uuid.New()[0])*3 + int(uuid.New()[1])%3
	year := id(`INSERT INTO academic_years (name, start_date, end_date) VALUES ('NT ' || $1, make_date($2, 1, 1), make_date($2, 12, 31)) RETURNING id`, tag, yr)
	class := id(`INSERT INTO classes (name, display_order) VALUES ('NT ' || $1, 901) RETURNING id`, tag)
	otherClass := id(`INSERT INTO classes (name, display_order) VALUES ('NT ' || $1 || ' other', 902) RETURNING id`, tag)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM classes WHERE id = $1`, otherClass) })
	secA := id(`INSERT INTO sections (class_id, academic_year_id, name) VALUES ($1, $2, 'A') RETURNING id`, class, year)
	secB := id(`INSERT INTO sections (class_id, academic_year_id, name) VALUES ($1, $2, 'B') RETURNING id`, class, year)
	secEmpty := id(`INSERT INTO sections (class_id, academic_year_id, name) VALUES ($1, $2, 'C') RETURNING id`, class, year)
	subj := id(`INSERT INTO subjects (name, code) VALUES ('NT Maths ' || $1, 'NT' || $1) RETURNING id`, tag)
	exec(`INSERT INTO class_subjects (class_id, subject_id, academic_year_id, is_compulsory) VALUES ($1, $2, $3, true)`, class, subj, year)
	day := func(s string) time.Time { d, _ := time.Parse(models.DateLayout, s); return d }
	students := repository.NewPostgresStudentRepository(pool)
	mkStudent := func(n string, sec uuid.UUID, account *models.User) uuid.UUID {
		s, err := students.Create(ctx, &models.Student{AdmissionNumber: "NT" + tag + "-" + n, FullName: "Pupil " + n, DateOfBirth: day("2012-03-04"),
			Gender: models.GenderFemale, Address: "Dhaka", GuardianName: "G", GuardianPhone: "01700000000", EmergencyContactName: "C",
			EmergencyContactPhone: "01700000001", AdmissionDate: day("2020-01-01"), Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		if account != nil {
			exec(`UPDATE students SET user_id = $2, account_linked_at = now(), account_verification_note = 'checked' WHERE id = $1`, s.ID, account.ID)
		}
		n2 := map[string]int{"1": 1, "2": 2, "3": 1, "4": 3, "5": 4}[n]
		exec(`INSERT INTO student_enrollments (student_id, academic_year_id, section_id, roll_number, enrollment_date) VALUES ($1, $2, $3, $4, make_date($5, 1, 5))`, s.ID, year, sec, n2, yr)
		return s.ID
	}
	s1, s2 := mkStudent("1", secA, su1), mkStudent("2", secA, su2)
	s3 := mkStudent("3", secB, su3)
	mkStudent("4", secA, nil) // no account: never a recipient
	su5 := mkUser("ntstu5", models.RoleStudent, models.StatusActive)
	mkStudent("5", secA, su5)
	exec(`UPDATE users SET status = 'inactive' WHERE id = $1`, su5.ID) // deactivated account: never a recipient
	link := func(g *models.User, s uuid.UUID) {
		exec(`INSERT INTO guardian_student_links (guardian_user_id, student_id, relationship, verification_note, linked_by) VALUES ($1, $2, 'father', 'checked', $3)`, g.ID, s, admin.ID)
	}
	link(g1, s1)
	link(g1, s2) // two children in the same section: one notification
	link(g2, s3)
	teacher := func(n string, u *models.User, sec uuid.UUID) {
		tid := id(`INSERT INTO teachers (employee_id, full_name, gender, phone, designation, employment_type, joining_date, user_id)
			VALUES ('NT' || $1 || $2, 'Teacher ' || $2, 'male', '01700000000', 'Teacher', 'full_time', '2020-01-01', $3) RETURNING id`, tag, n, u.ID)
		exec(`INSERT INTO teacher_assignments (teacher_id, academic_year_id, class_id, section_id, subject_id, assignment_type) VALUES ($1, $2, $3, $4, $5, 'subject_teacher')`,
			tid, year, class, sec, subj)
	}
	teacher("1", tu1, secA)
	teacher("2", tu2, secB)

	repo := repository.NewPostgresNoticeRepository(pool)
	svc := NewNoticeService(repo, repository.NewPostgresActivityRepository(pool), time.UTC)
	now := time.Now().UTC()
	svc.now = func() time.Time { return now }

	cat, err := svc.CreateCategory(ctx, admin, NoticeCategoryInput{Name: "NT " + tag + " Circular", Code: "NT" + tag})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateCategory(ctx, admin, NoticeCategoryInput{Name: "NT " + tag + " Other", Code: "nt" + tag}); errCode(err) != "NOTICE_CATEGORY_TAKEN" {
		t.Errorf("duplicate code: %v", err)
	}
	sid := func(u uuid.UUID) string { return u.String() }
	section := func(sec uuid.UUID, students, guardians, teachers bool) NoticeTargetInput {
		return NoticeTargetInput{Type: "section", SectionID: sid(sec), IncludeStudents: students, IncludeGuardians: guardians, IncludeTeachers: teachers}
	}
	draft := func(title string, targets ...NoticeTargetInput) *NoticeView {
		t.Helper()
		v, err := svc.CreateNotice(ctx, admin, NoticeInput{Title: "NT " + tag + " " + title, Body: "Line one\r\nLine two <script>alert(1)</script>\x07", CategoryID: sid(cat.ID),
			Priority: "high", Targets: targets})
		if err != nil {
			t.Fatalf("draft %s: %v", title, err)
		}
		return v
	}
	audience := func(v *NoticeView) *repository.AudienceCount {
		t.Helper()
		p, err := svc.PreviewAudience(ctx, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p.Audience
	}

	// Resolution through real relationships, de-duplicated.
	n1 := draft("combined", section(secA, true, true, false), NoticeTargetInput{Type: "user", UserID: sid(su3.ID)}, section(secB, false, true, false))
	if !strings.Contains(n1.Body, "<script>") || strings.ContainsRune(n1.Body, '\x07') || strings.Contains(n1.Body, "\r") {
		t.Errorf("body not kept as clean plain text: %q", n1.Body)
	}
	a := audience(n1)
	if a.Total != 5 || a.ByRole[models.RoleStudent] != 3 || a.ByRole[models.RoleGuardian] != 2 {
		t.Errorf("combined audience (su1, su2, su3, g1 once, g2): %+v", a)
	}
	if a := audience(draft("class all", NoticeTargetInput{Type: "class", AcademicYearID: sid(year), ClassID: sid(class), IncludeStudents: true, IncludeTeachers: true})); a.Total != 5 || a.ByRole[models.RoleTeacher] != 2 {
		t.Errorf("class students + teachers: %+v", a)
	}
	if a := audience(draft("year guardians", NoticeTargetInput{Type: "academic_year", AcademicYearID: sid(year), IncludeGuardians: true})); a.Total != 2 {
		t.Errorf("year guardians: %+v", a)
	}
	allTeachers := count(`SELECT count(*) FROM users WHERE role = 'teacher' AND status = 'active'`)
	if a := audience(draft("teachers", NoticeTargetInput{Type: "role", Role: "teacher"})); a.Total != allTeachers {
		t.Errorf("role teacher: %d, want %d", a.Total, allTeachers)
	}
	if a := audience(draft("everyone", NoticeTargetInput{Type: "all_users"})); a.Total != count(`SELECT count(*) FROM users WHERE status = 'active'`) {
		t.Errorf("all users: %d", a.Total)
	}

	// Invalid and duplicate targets are refused.
	for name, targets := range map[string][]NoticeTargetInput{
		"section of another class": {{Type: "section", SectionID: sid(secA), ClassID: sid(otherClass), IncludeStudents: true}},
		"missing section":          {{Type: "section", SectionID: uuid.NewString(), IncludeStudents: true}},
		"class without sections":   {{Type: "class", AcademicYearID: sid(year), ClassID: sid(otherClass), IncludeStudents: true}},
		"inactive user":            {{Type: "user", UserID: sid(su5.ID)}},
		"no members":               {{Type: "section", SectionID: sid(secA)}},
		"duplicate":                {section(secA, true, false, false), section(secA, true, false, false)},
		"bad role":                 {{Type: "role", Role: "parent"}},
	} {
		if _, err := svc.CreateNotice(ctx, admin, NoticeInput{Title: "NT " + tag + " bad", Body: "x", CategoryID: sid(cat.ID), Targets: targets}); errCode(err) != "VALIDATION_FAILED" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := svc.CreateNotice(ctx, admin, NoticeInput{Title: "NT " + tag + " expiry", Body: "x", CategoryID: sid(cat.ID), PublishAt: now.Add(48 * time.Hour).Format(time.RFC3339),
		ExpiresAt: now.Add(24 * time.Hour).Format(time.RFC3339)}); errCode(err) != "VALIDATION_FAILED" {
		t.Errorf("expiry before publication: %v", err)
	}

	// Publication: one notification per account, never twice.
	if _, err := svc.Publish(ctx, admin, n1.ID, PublishNoticeInput{}); errCode(err) != "VALIDATION_FAILED" {
		t.Errorf("publish without confirmation: %v", err)
	}
	res, err := svc.Publish(ctx, admin, n1.ID, PublishNoticeInput{Confirm: true})
	if err != nil || res.Delivered != 5 || res.Scheduled || res.Notice.Status != models.NoticePublished || res.Notice.RecipientCount != 5 {
		t.Fatalf("publish: %+v %v", res, err)
	}
	if _, err := svc.Publish(ctx, admin, n1.ID, PublishNoticeInput{Confirm: true}); errCode(err) != "INVALID_STATUS_CHANGE" {
		t.Errorf("second publish: %v", err)
	}
	if _, err := repo.Publish(ctx, n1.ID, models.NoticePublished, now, &admin.ID); err != repository.ErrNoticeWrongStatus {
		t.Errorf("repository second publish: %v", err)
	}
	if c := count(`SELECT count(*) FROM notifications WHERE notice_id = $1`, n1.ID); c != 5 {
		t.Errorf("notifications for n1: %d", c)
	}
	if c := count(`SELECT count(*) FROM notifications WHERE notice_id = $1 AND user_id = $2`, n1.ID, g1.ID); c != 1 {
		t.Errorf("guardian of two children notified %d times", c)
	}
	if _, err := svc.UpdateNotice(ctx, admin, n1.ID, NoticeInput{Title: "x", Body: "x", CategoryID: sid(cat.ID), Version: res.Notice.Version}); errCode(err) != "NOTICE_NOT_EDITABLE" {
		t.Errorf("editing a published notice: %v", err)
	}
	if _, err := svc.DeleteNotice(ctx, admin, n1.ID); errCode(err) != "NOTICE_NOT_EDITABLE" {
		t.Errorf("deleting a published notice: %v", err)
	}
	empty := draft("empty section", section(secEmpty, true, true, true))
	if _, err := svc.Publish(ctx, admin, empty.ID, PublishNoticeInput{Confirm: true}); errCode(err) != "NO_RECIPIENTS" {
		t.Errorf("publish to nobody: %v", err)
	}
	if _, err := svc.DeleteNotice(ctx, admin, empty.ID); err != nil {
		t.Errorf("delete draft: %v", err)
	}
	if _, err := svc.UpdateCategory(ctx, admin, cat.ID, NoticeCategoryInput{Name: cat.Name, Code: "NT" + tag + "X"}); errCode(err) != "NOTICE_CATEGORY_IN_USE" {
		t.Errorf("renaming the code of a used category: %v", err)
	}

	// Each user sees only their own notices and notifications.
	if l, _ := svc.UserNotices(ctx, g1, UserNoticesInput{Page: 1, PageSize: 10}); l.Total != 1 {
		t.Errorf("g1 notices: %d", l.Total)
	}
	if _, err := svc.UserNotice(ctx, tu1, n1.ID.String()); errCode(err) != "NOT_FOUND" {
		t.Errorf("untargeted teacher reads the notice: %v", err)
	}
	inbox, err := svc.Notifications(ctx, su1, ListNotificationsInput{Page: 1, PageSize: 10})
	if err != nil || inbox.Total != 1 || inbox.Unread != 1 || inbox.Notifications[0].Type != models.NotifyNotice {
		t.Fatalf("su1 inbox: %+v %v", inbox, err)
	}
	mine := inbox.Notifications[0].ID.String()
	if _, err := svc.SetRead(ctx, su2, mine, true); errCode(err) != "NOT_FOUND" {
		t.Errorf("su2 marks su1's notification: %v", err)
	}
	if _, err := svc.Notification(ctx, su2, mine); errCode(err) != "NOT_FOUND" {
		t.Errorf("su2 reads su1's notification: %v", err)
	}
	if n, err := svc.SetRead(ctx, su1, mine, true); err != nil || !n.IsRead || n.ReadAt == nil {
		t.Errorf("mark read: %+v %v", n, err)
	}
	if c, _ := svc.UnreadCount(ctx, su1); c != 0 {
		t.Errorf("unread after read: %d", c)
	}
	if n, _ := svc.SetRead(ctx, su1, mine, false); n.IsRead || n.ReadAt != nil {
		t.Errorf("mark unread: %+v", n)
	}
	if c, _ := svc.UnreadCount(ctx, su1); c != 1 {
		t.Errorf("unread after unread: %d", c)
	}
	if n, _ := svc.MarkAllRead(ctx, su1); n != 1 {
		t.Errorf("mark all read: %d", n)
	}
	if d, _ := svc.Delivery(ctx, n1.ID); d.Eligible != 5 || d.Created != 5 || d.Read != 1 || d.Unread != 4 {
		t.Errorf("delivery summary: %+v", d)
	}
	if l, _ := svc.Recipients(ctx, n1.ID, "unread", "guardian", "", 1, 10); l.Total != 2 {
		t.Errorf("unread guardian recipients: %d", l.Total)
	}

	// Scheduling: hidden until due, published once, even concurrently.
	n2 := draft("scheduled", section(secA, true, false, false))
	sched, err := svc.Publish(ctx, admin, n2.ID, PublishNoticeInput{Confirm: true, PublishAt: now.Add(2 * time.Hour).Format(time.RFC3339)})
	if err != nil || !sched.Scheduled || sched.Notice.Status != models.NoticeScheduled {
		t.Fatalf("schedule: %+v %v", sched, err)
	}
	if c := count(`SELECT count(*) FROM notifications WHERE notice_id = $1`, n2.ID); c != 0 {
		t.Errorf("scheduled notice delivered early: %d", c)
	}
	if _, err := svc.UserNotice(ctx, su1, n2.ID.String()); errCode(err) != "NOT_FOUND" {
		t.Errorf("scheduled notice visible early: %v", err)
	}
	if done, _ := svc.ProcessDue(ctx); done != 0 {
		t.Errorf("processed before due: %d", done)
	}
	if _, err := repo.Publish(ctx, n2.ID, models.NoticeScheduled, now, nil); err != repository.ErrNoticeNotDue {
		t.Errorf("repository publish before due: %v", err)
	}
	n3 := draft("cancelled", section(secA, true, false, false))
	if _, err := svc.Publish(ctx, admin, n3.ID, PublishNoticeInput{Confirm: true, PublishAt: now.Add(2 * time.Hour).Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cancel(ctx, admin, n3.ID, NoticeReasonInput{}); errCode(err) != "VALIDATION_FAILED" {
		t.Errorf("cancel without reason: %v", err)
	}
	if v, err := svc.Cancel(ctx, admin, n3.ID, NoticeReasonInput{Reason: "Date changed"}); err != nil || v.Status != models.NoticeCancelled {
		t.Errorf("cancel: %+v %v", v, err)
	}
	later := now.Add(3 * time.Hour)
	svc.now = func() time.Time { return later }
	var wg sync.WaitGroup
	results := make([]int, 3)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], _ = svc.ProcessDue(ctx)
		}(i)
	}
	wg.Wait()
	if results[0]+results[1]+results[2] < 1 {
		t.Errorf("due notice not published: %v", results)
	}
	if c := count(`SELECT count(*) FROM notifications WHERE notice_id = $1`, n2.ID); c != 2 {
		t.Errorf("scheduled notice deliveries after concurrent processing: %d", c)
	}
	if done, _ := svc.ProcessDue(ctx); done != 0 {
		t.Errorf("processing again published %d", done)
	}
	if c := count(`SELECT count(*) FROM notifications WHERE notice_id = $1`, n3.ID); c != 0 {
		t.Errorf("cancelled notice delivered: %d", c)
	}
	if v, _ := svc.Notice(ctx, n2.ID); v.Status != models.NoticePublished || v.PublishedAt == nil {
		t.Errorf("scheduled notice state: %+v", v)
	}

	// Archive and expiry: off the notice board, history and reads kept.
	if _, err := svc.Archive(ctx, admin, n1.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := svc.UserNotices(ctx, su1, UserNoticesInput{Page: 1, PageSize: 10}); l.Total != 1 {
		t.Errorf("active notices after archive (n2 only): %d", l.Total)
	}
	if l, _ := svc.UserNotices(ctx, su1, UserNoticesInput{History: true, Page: 1, PageSize: 10}); l.Total != 2 {
		t.Errorf("history: %d", l.Total)
	}
	if c := count(`SELECT count(*) FROM notifications WHERE notice_id = $1 AND is_read`, n1.ID); c != 1 {
		t.Errorf("read history lost on archive: %d", c)
	}
	exec(`UPDATE notices SET expires_at = $2 WHERE id = $1`, n2.ID, later.Add(-time.Minute))
	if l, _ := svc.UserNotices(ctx, su1, UserNoticesInput{Page: 1, PageSize: 10}); l.Total != 0 {
		t.Errorf("expired notice still active: %d", l.Total)
	}

	// Event notifications: once per account and event, students and guardians.
	ev := repository.EventNotification{Type: models.NotifyPayment, Title: "NT " + tag + " payment", Message: "Receipt", EventKey: "nt:" + tag}
	svc.Notify(ctx, studentAudience(s1), ev)
	svc.Notify(ctx, studentAudience(s1), ev)
	if c := count(`SELECT count(*) FROM notifications WHERE event_key = $1`, "nt:"+tag); c != 2 {
		t.Errorf("event notifications (su1 + g1, once each): %d", c)
	}
	if c := count(`SELECT count(*) FROM notifications WHERE event_key = $1 AND user_id = $2`, "nt:"+tag, su2.ID); c != 0 {
		t.Errorf("sibling notified for another student's payment: %d", c)
	}
	svc.Notify(ctx, classAudience(year, []uuid.UUID{class}), repository.EventNotification{Type: models.NotifyExamination, Title: "NT " + tag + " exam", Message: "x", EventKey: "ntx:" + tag})
	if c := count(`SELECT count(*) FROM notifications WHERE event_key = $1`, "ntx:"+tag); c != 7 {
		t.Errorf("class audience (3 students, 2 guardians, 2 teachers): %d", c)
	}

	// Inactive categories can't be used for new notices.
	if _, err := svc.SetCategoryStatus(ctx, admin, cat.ID, "inactive"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateNotice(ctx, admin, NoticeInput{Title: "NT " + tag + " x", Body: "x", CategoryID: sid(cat.ID)}); errCode(err) != "VALIDATION_FAILED" {
		t.Errorf("inactive category: %v", err)
	}
	st, err := svc.Stats(ctx)
	if err != nil || st.Total < 7 || st.Archived < 1 || st.Cancelled < 1 {
		t.Errorf("stats: %+v %v", st, err)
	}
	_ = s2
	_ = tu2
}
