package service

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/database"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// TestPostgresRoutines runs class routines against a real database: creation
// rules, teacher-assignment validation, section/teacher/room/break conflicts,
// adjacent periods, bulk saving, optimistic versions, publication, teacher
// views, copying, archiving and the schema's own guarantees.
func TestPostgresRoutines(t *testing.T) {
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
	tag := strings.ToUpper(uuid.NewString()[:6])
	ref := "IT-" + tag
	t.Cleanup(func() {
		bg := context.Background()
		years := `SELECT id FROM academic_years WHERE name LIKE '` + ref + `%'`
		for _, q := range []string{
			`DELETE FROM activity_logs WHERE entity_type = 'class_routine' AND entity_id IN (SELECT id FROM class_routines WHERE academic_year_id IN (` + years + `))`,
			`DELETE FROM class_routines WHERE academic_year_id IN (` + years + `)`,
			`DELETE FROM teacher_assignments WHERE academic_year_id IN (` + years + `)`,
			`DELETE FROM class_subjects WHERE academic_year_id IN (` + years + `)`,
			`DELETE FROM teachers WHERE employee_id LIKE '` + ref + `%'`,
			`DELETE FROM subjects WHERE code LIKE 'T` + tag + `%'`,
			`DELETE FROM sections WHERE academic_year_id IN (` + years + `)`,
			`DELETE FROM classes WHERE name LIKE '` + ref + `%'`,
			`DELETE FROM academic_years WHERE name LIKE '` + ref + `%'`,
			`DELETE FROM users WHERE email LIKE '%` + strings.ToLower(tag) + `@itest.classora'`,
		} {
			if _, err := pool.Exec(bg, q); err != nil {
				t.Logf("cleanup: %v", err)
			}
		}
	})

	users := repository.NewPostgresUserRepository(pool)
	mkUser := func(name string, role models.Role) *models.User {
		u, err := users.Create(ctx, &models.User{Username: name + strings.ToLower(tag), Email: name + strings.ToLower(tag) + "@itest.classora",
			FirstName: "Rtn", LastName: "Tester", PasswordHash: "$2a$04$abcdefghijklmnopqrstuuJ0M2u0lSSGWl9w3Gz7dyRkXb5mJ6p1G", Role: role, Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	admin, mathsUser, otherUser := mkUser("rtnadmin", models.RoleAdmin), mkUser("rtnmath", models.RoleTeacher), mkUser("rtnother", models.RoleTeacher)
	day := func(s string) time.Time { d, _ := time.Parse(models.DateLayout, s); return d }
	base := 7300 + rand.Intn(200)*10
	yearRepo := repository.NewPostgresAcademicYearRepository(pool)
	mkYear := func(y int) *models.AcademicYear {
		yr, err := yearRepo.Create(ctx, &models.AcademicYear{Name: fmt.Sprintf("%s %d", ref, y), Status: models.YearUpcoming,
			StartDate: day(fmt.Sprintf("%d-01-01", y)), EndDate: day(fmt.Sprintf("%d-12-31", y))}, admin.ID)
		if err != nil {
			t.Fatal(err)
		}
		return yr
	}
	year, oldYear := mkYear(base), mkYear(base+1)
	classRepo := repository.NewPostgresClassRepository(pool)
	mkClass := func(n string, order int) *models.Class {
		c, err := classRepo.Create(ctx, &models.Class{Name: ref + " " + n, DisplayOrder: order, Status: models.StatusActive}, admin.ID)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c9, c10 := mkClass("Class 9", 9960), mkClass("Class 10", 9961)
	okSec := func(*models.ClassSection, models.ClassRef, models.YearRef) error { return nil }
	sectionRepo := repository.NewPostgresSectionRepository(pool)
	mkSection := func(c *models.Class, y *models.AcademicYear, n string) *models.ClassSection {
		s, err := sectionRepo.Create(ctx, &models.ClassSection{ClassID: c.ID, AcademicYearID: y.ID, Name: n, Status: models.StatusActive}, admin.ID, okSec)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s9A, s9B, s10B, sOld := mkSection(c9, year, "A"), mkSection(c9, year, "B"), mkSection(c10, year, "B"), mkSection(c9, oldYear, "A")
	subjectRepo := repository.NewPostgresSubjectRepository(pool)
	mkSubject := func(name, code string) *models.Subject {
		s, err := subjectRepo.Create(ctx, &models.Subject{Name: ref + " " + name, Code: "T" + tag + code, Type: models.SubjectCompulsory, Status: models.StatusActive}, admin.ID)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	maths, physics, english, chemistry := mkSubject("Mathematics", "M"), mkSubject("Physics", "P"), mkSubject("English", "E"), mkSubject("Chemistry", "C")
	yes := true
	csRepo := repository.NewPostgresClassSubjectRepository(pool)
	offer := func(c *models.Class, subs ...*models.Subject) {
		items := []repository.NewClassSubject{}
		for _, s := range subs {
			items = append(items, repository.NewClassSubject{SubjectID: s.ID, IsCompulsory: &yes})
		}
		if _, err := csRepo.Assign(ctx, c.ID, year.ID, items, admin.ID,
			func(models.ClassRef, models.YearRef, []models.SubjectRef, []repository.NewClassSubject) error {
				return nil
			}); err != nil {
			t.Fatal(err)
		}
	}
	offer(c9, maths, physics, english) // chemistry is not taught to Class 9
	offer(c10, maths, english)
	teacherRepo := repository.NewPostgresTeacherRepository(pool)
	mkTeacher := func(n int, u *models.User) *models.Teacher {
		var uid *uuid.UUID
		if u != nil {
			uid = &u.ID
		}
		tc, err := teacherRepo.Create(ctx, &models.Teacher{EmployeeID: fmt.Sprintf("%s-%d", ref, n), FullName: fmt.Sprintf("Teacher %d", n), Gender: models.GenderFemale,
			Phone: "01700000000", Designation: "Teacher", EmploymentType: models.EmploymentFullTime, JoiningDate: day("2020-01-01"), Status: models.StatusActive, UserID: uid})
		if err != nil {
			t.Fatal(err)
		}
		return tc
	}
	tMaths, tPhys, tEng, tMaths9B := mkTeacher(1, mathsUser), mkTeacher(2, otherUser), mkTeacher(3, nil), mkTeacher(4, nil)
	assign := NewTeacherAssignmentService(repository.NewPostgresTeacherAssignmentRepository(pool), teacherRepo, classRepo, nil)
	for _, a := range []struct {
		tc  *models.Teacher
		c   *models.Class
		sec *models.ClassSection
		sub *models.Subject
	}{
		{tMaths, c9, s9A, maths}, {tPhys, c9, s9A, physics}, {tEng, c9, s9A, english},
		{tMaths9B, c9, s9B, maths}, {tPhys, c9, s9B, physics}, // nobody teaches English in 9B
		{tMaths, c10, s10B, maths}, {tEng, c10, s10B, english},
	} {
		if _, err := assign.Create(ctx, admin, AssignTeacherInput{TeacherID: a.tc.ID.String(), AcademicYearID: year.ID.String(), ClassID: a.c.ID.String(),
			SectionID: a.sec.ID.String(), SubjectID: a.sub.ID.String()}); err != nil {
			t.Fatal(err)
		}
	}

	repo := repository.NewPostgresRoutineRepository(pool)
	svc := NewRoutineService(repo, repository.NewPostgresActivityRepository(pool), time.UTC)
	expect := func(name string, err error, code string) {
		t.Helper()
		if got := errCode(err); got != code {
			t.Errorf("%s: code = %q, want %q (%v)", name, got, code, err)
		}
	}
	detailHas := func(name string, err error, key, contains string) {
		t.Helper()
		var appErr *apperror.Error
		if !errors.As(err, &appErr) || !strings.Contains(appErr.Details[key], contains) {
			t.Errorf("%s: details[%q] should mention %q, got %v", name, key, contains, err)
		}
	}
	d := func(n int) *int { return &n }
	class := func(dow int, start, end string, sub *models.Subject, tc *models.Teacher, room string) EntryInput {
		return EntryInput{DayOfWeek: d(dow), StartTime: start, EndTime: end, SubjectID: sub.ID.String(), TeacherID: tc.ID.String(), RoomNumber: room}
	}
	sunThu := []int{4, 0, 1, 2, 3} // unsorted on purpose

	// --- Creating routines ---
	_, err = svc.Create(ctx, admin, RoutineInput{SectionID: uuid.NewString(), WorkingDays: sunThu})
	expect("unknown section", err, "VALIDATION_FAILED")
	_, err = svc.Create(ctx, admin, RoutineInput{SectionID: s9A.ID.String(), ClassID: c10.ID.String(), WorkingDays: sunThu})
	expect("section of another class", err, "VALIDATION_FAILED")
	_, err = svc.Create(ctx, admin, RoutineInput{SectionID: s9A.ID.String(), AcademicYearID: oldYear.ID.String(), WorkingDays: sunThu})
	expect("section of another year", err, "VALIDATION_FAILED")
	_, err = svc.Create(ctx, admin, RoutineInput{SectionID: s9A.ID.String(), WorkingDays: []int{0, 7}})
	expect("invalid working day", err, "VALIDATION_FAILED")
	_, err = svc.Create(ctx, admin, RoutineInput{SectionID: s9A.ID.String(), WorkingDays: []int{1, 1}})
	expect("duplicate working day", err, "VALIDATION_FAILED")
	_, err = svc.Create(ctx, admin, RoutineInput{SectionID: s9A.ID.String()})
	expect("no working days", err, "VALIDATION_FAILED")
	r9A, err := svc.Create(ctx, admin, RoutineInput{SectionID: s9A.ID.String(), ClassID: c9.ID.String(), AcademicYearID: year.ID.String(), Name: "  9A   weekly ", WorkingDays: sunThu})
	if err != nil {
		t.Fatal(err)
	}
	if r9A.Status != models.RoutineDraft || fmt.Sprint(r9A.WorkingDays) != "[0 1 2 3 4]" || r9A.Name == nil || *r9A.Name != "9A weekly" || len(r9A.Subjects) != 3 {
		t.Fatalf("created routine = %+v", r9A.ClassRoutine)
	}
	_, err = svc.Create(ctx, admin, RoutineInput{SectionID: s9A.ID.String(), WorkingDays: sunThu})
	expect("second current routine for the section", err, "ROUTINE_EXISTS")

	// --- Entries: validation, eligibility and section conflicts ---
	id9A := r9A.ID
	_, err = svc.AddEntry(ctx, admin, id9A, EntryInput{DayOfWeek: d(7), StartTime: "10:00", EndTime: "11:00", SubjectID: maths.ID.String(), TeacherID: tMaths.ID.String()})
	expect("invalid day", err, "VALIDATION_FAILED")
	_, err = svc.AddEntry(ctx, admin, id9A, class(0, "11:00", "10:00", maths, tMaths, ""))
	expect("end before start", err, "VALIDATION_FAILED")
	_, err = svc.AddEntry(ctx, admin, id9A, class(0, "10:00", "10:00", maths, tMaths, ""))
	expect("zero-length period", err, "VALIDATION_FAILED")
	_, err = svc.AddEntry(ctx, admin, id9A, class(0, "25:00", "26:00", maths, tMaths, ""))
	expect("malformed time", err, "VALIDATION_FAILED")
	_, err = svc.AddEntry(ctx, admin, id9A, EntryInput{DayOfWeek: d(0), StartTime: "10:00", EndTime: "11:00"})
	expect("class period without subject and teacher", err, "VALIDATION_FAILED")
	_, err = svc.AddEntry(ctx, admin, id9A, class(0, "10:00", "11:00", chemistry, tMaths, ""))
	expect("subject the class doesn't take", err, "ENTRY_INVALID")
	_, err = svc.AddEntry(ctx, admin, id9A, class(0, "10:00", "11:00", maths, tPhys, ""))
	expect("teacher not assigned to the subject", err, "ENTRY_INVALID")
	detailHas("teacher not assigned", err, "teacher_id", "not assigned to this subject or section")
	_, err = svc.AddEntry(ctx, admin, id9A, class(5, "10:00", "11:00", maths, tMaths, ""))
	expect("Friday is not a working day", err, "ENTRY_INVALID")
	_, err = svc.AddEntry(ctx, admin, id9A, EntryInput{DayOfWeek: d(0), StartTime: "12:00", EndTime: "12:30", EntryType: "break", TeacherID: tMaths.ID.String()})
	expect("break with a teacher", err, "VALIDATION_FAILED")

	got, err := svc.AddEntry(ctx, admin, id9A, class(0, "10:00", "11:00", maths, tMaths, "Room 101"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 1 || got.Entries[0].Teacher.ID != tMaths.ID || got.Entries[0].Subject.ID != maths.ID {
		t.Fatalf("entries after first add = %+v", got.Entries)
	}
	_, err = svc.AddEntry(ctx, admin, id9A, class(0, "10:30", "11:30", physics, tPhys, ""))
	expect("overlapping section period", err, "SECTION_CONFLICT")
	detailHas("section overlap", err, "start_time", "already has a scheduled period")
	if _, err := svc.AddEntry(ctx, admin, id9A, class(0, "11:00", "12:00", physics, tPhys, "")); err != nil {
		t.Fatalf("adjacent period (11:00 after 10:00–11:00) should be accepted: %v", err)
	}
	if _, err := svc.AddEntry(ctx, admin, id9A, EntryInput{DayOfWeek: d(0), StartTime: "12:00", EndTime: "12:30", EntryType: "break", Label: "Lunch break"}); err != nil {
		t.Fatalf("break: %v", err)
	}
	_, err = svc.AddEntry(ctx, admin, id9A, class(0, "12:15", "12:45", english, tEng, ""))
	expect("class during a break", err, "SECTION_CONFLICT")
	detailHas("class during a break", err, "start_time", "Lunch break")
	_, err = svc.AddEntry(ctx, admin, id9A, EntryInput{DayOfWeek: d(0), StartTime: "12:00", EndTime: "12:45", EntryType: "break", PeriodNumber: d(9)})
	expect("break overlapping a break", err, "SECTION_CONFLICT")

	// --- Teacher and room conflicts across sections ---
	r10B, err := svc.Create(ctx, admin, RoutineInput{SectionID: s10B.ID.String(), WorkingDays: []int{0, 1, 2, 3, 4, 6}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.AddEntry(ctx, admin, r10B.ID, class(0, "10:30", "11:30", maths, tMaths, ""))
	expect("teacher in two sections at once", err, "TEACHER_CONFLICT")
	detailHas("teacher overlap", err, "teacher_id", "already assigned to another class at this time")
	_, err = svc.AddEntry(ctx, admin, r10B.ID, class(0, "10:15", "10:45", english, tEng, "  room 101 "))
	expect("room in use (case and spaces ignored)", err, "ROOM_CONFLICT")
	detailHas("room overlap", err, "room_number", "already occupied")
	if _, err := svc.AddEntry(ctx, admin, r10B.ID, class(0, "09:00", "10:00", maths, tMaths, "Room 101")); err != nil {
		t.Fatalf("teacher and room just before their 9A period: %v", err)
	}
	if _, err := svc.AddEntry(ctx, admin, r10B.ID, class(6, "10:00", "11:00", maths, tMaths, "Room 101")); err != nil {
		t.Fatalf("same time on another day: %v", err)
	}

	// --- Bulk entry: all-or-nothing with per-row details ---
	before, _ := svc.Get(ctx, id9A)
	_, err = svc.AddEntries(ctx, admin, id9A, BulkEntriesInput{Entries: []EntryInput{
		class(1, "09:00", "10:00", maths, tMaths, ""),
		class(1, "09:30", "10:30", english, tEng, ""),
		class(1, "11:00", "12:00", physics, tPhys, ""),
	}})
	expect("bulk with an internal overlap", err, "SECTION_CONFLICT")
	detailHas("bulk overlap", err, "entries[1].start_time", "already has a scheduled period")
	_, err = svc.AddEntries(ctx, admin, id9A, BulkEntriesInput{Entries: []EntryInput{
		class(1, "09:00", "10:00", maths, tMaths, ""),
		class(1, "10:00", "11:00", maths, tPhys, ""),
	}})
	expect("bulk with an ineligible teacher", err, "ENTRY_INVALID")
	detailHas("bulk eligibility", err, "entries[1].teacher_id", "not assigned")
	_, err = svc.AddEntries(ctx, admin, id9A, BulkEntriesInput{Entries: []EntryInput{class(0, "09:00", "10:00", maths, tMaths, "")}})
	expect("bulk teacher clash with 10B", err, "TEACHER_CONFLICT")
	_, err = svc.AddEntries(ctx, admin, id9A, BulkEntriesInput{Entries: []EntryInput{{DayOfWeek: d(1), StartTime: "x", EndTime: "10:00"}}})
	expect("bulk malformed row", err, "VALIDATION_FAILED")
	if after, _ := svc.Get(ctx, id9A); len(after.Entries) != len(before.Entries) {
		t.Fatalf("failed bulk saves changed the routine: %d → %d entries", len(before.Entries), len(after.Entries))
	}
	bulk, err := svc.AddEntries(ctx, admin, id9A, BulkEntriesInput{Entries: []EntryInput{
		class(1, "09:00", "10:00", maths, tMaths, "Room 101"),
		class(1, "10:00", "11:00", english, tEng, ""),
		{DayOfWeek: d(1), StartTime: "11:00", EndTime: "11:20", EntryType: "break", Label: "Short break"},
		class(1, "11:20", "12:20", physics, tPhys, "Lab 1"),
		class(2, "09:00", "10:00", english, tEng, ""),
		class(3, "09:00", "10:00", physics, tPhys, ""),
		class(4, "09:00", "10:00", maths, tMaths, ""),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if bulk.Created != 7 || len(bulk.Routine.Entries) != 10 || bulk.Routine.Periods != 8 || bulk.Routine.Breaks != 2 || bulk.Routine.Teachers != 3 {
		t.Fatalf("bulk = created %d, entries %d, periods %d, breaks %d, teachers %d", bulk.Created, len(bulk.Routine.Entries), bulk.Routine.Periods, bulk.Routine.Breaks, bulk.Routine.Teachers)
	}

	// --- Editing: versions, moves and swaps ---
	var mon9, mon10 models.RoutineEntry
	for _, e := range bulk.Routine.Entries {
		if e.Day == 1 && e.StartTime == "09:00" {
			mon9 = e
		}
		if e.Day == 1 && e.StartTime == "10:00" {
			mon10 = e
		}
	}
	_, err = svc.UpdateEntry(ctx, admin, mon9.ID, EntryInput{DayOfWeek: d(1), StartTime: "09:00", EndTime: "09:50", SubjectID: maths.ID.String(), TeacherID: tMaths.ID.String(), Version: mon9.Version + 1})
	expect("stale version", err, "ROUTINE_CHANGED")
	_, err = svc.UpdateEntry(ctx, admin, mon9.ID, EntryInput{DayOfWeek: d(1), StartTime: "09:00", EndTime: "10:30", SubjectID: maths.ID.String(), TeacherID: tMaths.ID.String(), Version: mon9.Version})
	expect("moving onto the next period", err, "SECTION_CONFLICT")
	moved, err := svc.UpdateEntry(ctx, admin, mon9.ID, EntryInput{DayOfWeek: d(1), StartTime: "09:00", EndTime: "09:50", PeriodNumber: d(1), Label: "First period",
		SubjectID: maths.ID.String(), TeacherID: tMaths.ID.String(), RoomNumber: "Room 101", Version: mon9.Version})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range moved.Entries {
		if e.ID == mon9.ID && (e.EndTime != "09:50" || e.Version != mon9.Version+1 || e.PeriodNumber == nil || *e.PeriodNumber != 1) {
			t.Fatalf("moved entry = %+v", e)
		}
	}
	_, err = svc.UpdateEntry(ctx, admin, mon10.ID, EntryInput{DayOfWeek: d(1), StartTime: "10:00", EndTime: "11:00", PeriodNumber: d(1),
		SubjectID: english.ID.String(), TeacherID: tEng.ID.String(), Version: mon10.Version})
	expect("duplicate period number on a day", err, "SECTION_CONFLICT")
	detailHas("period number", err, "period_number", "Period 1 is already used")
	if _, err := svc.UpdateEntry(ctx, admin, uuid.New(), EntryInput{DayOfWeek: d(1), StartTime: "10:00", EndTime: "11:00", SubjectID: english.ID.String(), TeacherID: tEng.ID.String(), Version: 1}); errCode(err) != "NOT_FOUND" {
		t.Errorf("unknown entry: %v", err)
	}

	// --- Working days ---
	cur, _ := svc.Get(ctx, id9A)
	_, err = svc.Update(ctx, admin, id9A, RoutineInput{Name: "9A weekly", WorkingDays: []int{0, 2, 3, 4}, Version: cur.Version})
	expect("dropping a day that has periods", err, "VALIDATION_FAILED")
	detailHas("dropping Monday", err, "working_days", "Monday")
	upd, err := svc.Update(ctx, admin, id9A, RoutineInput{Name: "9A weekly", WorkingDays: []int{0, 1, 2, 3, 4, 6}, Version: cur.Version})
	if err != nil || len(upd.WorkingDays) != 6 {
		t.Fatalf("adding Saturday: %v", err)
	}
	_, err = svc.Update(ctx, admin, id9A, RoutineInput{Name: "x", WorkingDays: []int{0, 1, 2, 3, 4}, Version: cur.Version})
	expect("stale routine version", err, "ROUTINE_CHANGED")

	// --- Publication ---
	check, err := svc.PublishCheck(ctx, id9A)
	if err != nil || !check.Ready || check.Periods != 8 {
		t.Fatalf("publish check = %+v, %v", check, err)
	}
	var emptySat bool
	for _, w := range check.Warnings {
		if w.Code == "EMPTY_DAY" && w.Day != nil && *w.Day == 6 {
			emptySat = true
		}
	}
	if !emptySat {
		t.Errorf("expected a warning for Saturday without periods: %+v", check.Warnings)
	}
	r9B, err := svc.Create(ctx, admin, RoutineInput{SectionID: s9B.ID.String(), WorkingDays: sunThu})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Publish(ctx, admin, r9B.ID)
	expect("publishing an empty routine", err, "ROUTINE_NOT_READY")
	pub, err := svc.Publish(ctx, admin, id9A)
	if err != nil || pub.Status != models.RoutinePublished || pub.PublishedAt == nil || pub.PublishedBy == nil {
		t.Fatalf("publish: %+v, %v", pub, err)
	}
	_, err = svc.Publish(ctx, admin, id9A)
	expect("publishing twice", err, "ROUTINE_PUBLISHED")
	_, err = svc.AddEntry(ctx, admin, id9A, class(2, "10:00", "11:00", maths, tMaths, ""))
	expect("changing a published routine without a reason", err, "REASON_REQUIRED")
	in := class(2, "10:00", "11:00", maths, tMaths, "")
	in.Reason = "Extra maths period requested by the head teacher"
	if _, err := svc.AddEntry(ctx, admin, id9A, in); err != nil {
		t.Fatalf("published change with a reason: %v", err)
	}
	hist, err := svc.History(ctx, id9A)
	if err != nil || len(hist) < 5 || hist[0].Action != models.ActivityRoutineEntryAdded || hist[0].Metadata["reason"] != in.Reason {
		t.Fatalf("history = %+v, %v", hist, err)
	}
	_, err = svc.Delete(ctx, admin, id9A)
	expect("deleting a published routine", err, "ROUTINE_PUBLISHED")

	// --- Teacher views ---
	mine, err := svc.MyRoutine(ctx, mathsUser, year.ID.String())
	if err != nil || mine.AcademicYear.ID != year.ID {
		t.Fatalf("my routine: %+v, %v", mine, err)
	}
	for _, it := range mine.Items {
		if it.Routine.Status != models.RoutinePublished || it.Teacher == nil || it.Teacher.ID != tMaths.ID {
			t.Fatalf("teacher view shows %+v", it)
		}
	}
	if mine.Periods != 4 { // 9A: Sun 10:00, Mon 09:00, Tue 10:00, Thu 09:00 — not the 10B draft
		t.Fatalf("maths teacher's published periods = %d, want 4", mine.Periods)
	}
	theirs, err := svc.MyRoutine(ctx, otherUser, year.ID.String())
	if err != nil || theirs.Teacher.ID != tPhys.ID {
		t.Fatalf("other teacher's view: %+v, %v", theirs, err)
	}
	for _, it := range theirs.Items {
		if it.Teacher.ID != tPhys.ID {
			t.Fatalf("a teacher sees another teacher's period: %+v", it)
		}
	}
	nobody, err := svc.MyRoutine(ctx, admin, year.ID.String())
	if err != nil || len(nobody.Items) != 0 || nobody.Note == "" {
		t.Fatalf("account without a teacher record: %+v, %v", nobody, err)
	}
	all, err := svc.TeacherRoutine(ctx, tMaths.ID, RoutineScheduleInput{AcademicYearID: year.ID.String()})
	if err != nil || all.Periods != 6 { // plus the 10B draft's two periods
		t.Fatalf("admin teacher-wise view = %d periods, %v", all.Periods, err)
	}
	daily, err := svc.Daily(ctx, RoutineScheduleInput{AcademicYearID: year.ID.String(), Day: "sunday"})
	if err != nil || len(daily.Items) != 4 || daily.Day != 0 {
		t.Fatalf("Sunday's schedule = %d items, %v", len(daily.Items), err)
	}
	for i := 1; i < len(daily.Items); i++ {
		if daily.Items[i-1].StartTime > daily.Items[i].StartTime {
			t.Fatalf("daily schedule out of order")
		}
	}
	if _, err := svc.Daily(ctx, RoutineScheduleInput{Day: "funday"}); errCode(err) != "VALIDATION_FAILED" {
		t.Errorf("invalid day: %v", err)
	}
	if sec, err := svc.SectionRoutine(ctx, s9A.ID); err != nil || sec.ID != id9A {
		t.Fatalf("section routine: %v", err)
	}
	if _, err := svc.SectionRoutine(ctx, sOld.ID); errCode(err) != "NO_ROUTINE" {
		t.Errorf("section without a routine: %v", err)
	}

	// --- Copying ---
	preview, err := svc.Copy(ctx, admin, id9A, CopyRoutineInput{TargetSectionID: s9B.ID.String(), DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Ready || len(preview.Issues) != 1 || preview.Issues[0].Code != "ROUTINE_EXISTS" {
		t.Fatalf("copy onto a section with a routine must not overwrite it: %+v", preview.Issues)
	}
	if _, err := svc.Delete(ctx, admin, r9B.ID); err != nil {
		t.Fatalf("deleting the empty 9B draft: %v", err)
	}
	preview, err = svc.Copy(ctx, admin, id9A, CopyRoutineInput{TargetSectionID: s9B.ID.String(), DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[string]int{}
	needs := map[string]string{}
	exclude := []string{}
	for _, it := range preview.Items {
		statuses[it.Status]++
		switch it.Status {
		case "needs_teacher":
			needs[it.Entry.ID.String()] = it.Suggested.ID.String()
			if it.Suggested.ID != tMaths9B.ID {
				t.Errorf("suggested teacher for maths in 9B = %s", it.Suggested.FullName)
			}
		case "conflict", "no_teacher":
			exclude = append(exclude, it.Entry.ID.String())
		}
	}
	// Maths needs 9B's maths teacher; physics' teacher is busy in 9A at the
	// same times; nobody teaches English in 9B; the two breaks copy as they are.
	if preview.Ready || statuses["needs_teacher"] != 4 || statuses["conflict"] != 3 || statuses["no_teacher"] != 2 || statuses["ready"] != 2 {
		t.Fatalf("copy preview statuses = %v", statuses)
	}
	_, err = svc.Copy(ctx, admin, id9A, CopyRoutineInput{TargetSectionID: s9B.ID.String()})
	expect("copy with unresolved periods", err, "COPY_NOT_READY")
	// Keeping 9A's rooms would put two sections in Room 101 at once.
	keep, err := svc.Copy(ctx, admin, id9A, CopyRoutineInput{TargetSectionID: s9B.ID.String(), Teachers: needs, ExcludeEntryIDs: exclude, Rooms: "keep", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	roomClashes := 0
	for _, it := range keep.Items {
		if it.Status == "conflict" && strings.Contains(it.Message, "room is already occupied") {
			roomClashes++
		}
	}
	if keep.Ready || roomClashes != 2 {
		t.Fatalf("copy keeping rooms: ready %v, room clashes %d", keep.Ready, roomClashes)
	}
	copied, err := svc.Copy(ctx, admin, id9A, CopyRoutineInput{TargetSectionID: s9B.ID.String(), Name: "9B from 9A", Teachers: needs, ExcludeEntryIDs: exclude})
	if err != nil {
		t.Fatal(err)
	}
	if !copied.Ready || copied.Copied != 6 || copied.Routine == nil || copied.Routine.Status != models.RoutineDraft || copied.Routine.Periods != 4 {
		t.Fatalf("copy = %+v", copied)
	}
	r9BCopy, _ := svc.Get(ctx, copied.Routine.ID)
	for _, e := range r9BCopy.Entries {
		if e.RoomNumber != nil || (e.Teacher != nil && e.Teacher.ID != tMaths9B.ID) {
			t.Fatalf("copied entry = %+v (rooms are cleared by default; maths goes to 9B's teacher)", e)
		}
	}
	if fmt.Sprint(r9BCopy.WorkingDays) != "[0 1 2 3 4 6]" {
		t.Errorf("copy working days = %v", r9BCopy.WorkingDays)
	}

	// --- Concurrency: two sections booking one teacher at the same moment ---
	var wg sync.WaitGroup
	results := make([]error, 2)
	// The English teacher teaches 10B and 9A: book both at overlapping times.
	targets := []uuid.UUID{r10B.ID, id9A}
	inputs := []EntryInput{class(4, "13:00", "14:00", english, tEng, ""), class(4, "13:30", "14:30", english, tEng, "")}
	inputs[1].Reason = "Concurrency test"
	for i := range targets {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, results[i] = svc.AddEntry(ctx, admin, targets[i], inputs[i])
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, e := range results {
		if e == nil {
			ok++
		} else if c := errCode(e); c != "TEACHER_CONFLICT" {
			t.Errorf("concurrent booking failed with %q: %v", c, e)
		}
	}
	if ok != 1 {
		t.Fatalf("concurrent teacher bookings: %d succeeded, want exactly 1 (%v)", ok, results)
	}

	// --- The schema's own guarantees (bypassing the service) ---
	raw := func(dow int, start, end string, sub *models.Subject, tc *models.Teacher, room *string) error {
		_, err := pool.Exec(ctx, `INSERT INTO class_routine_entries (routine_id, academic_year_id, class_id, section_id, day_of_week, start_time, end_time, entry_type, subject_id, teacher_id, room_number)
			VALUES ($1, $2, $3, $4, $5, $6::time, $7::time, 'class', $8, $9, $10)`, id9A, year.ID, c9.ID, s9A.ID, dow, start, end, sub.ID, tc.ID, room)
		return err
	}
	pgCode := func(err error) string {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			return pgErr.Code + "/" + pgErr.ConstraintName
		}
		return fmt.Sprint(err)
	}
	if err := raw(0, "10:30", "10:45", english, tEng, nil); !strings.HasPrefix(pgCode(err), "23P01/class_routine_entries_section_overlap") {
		t.Errorf("database section overlap: %v", pgCode(err))
	}
	if err := raw(2, "14:00", "15:00", maths, tPhys, nil); !strings.HasPrefix(pgCode(err), "23503/class_routine_entries_teacher_assigned") {
		t.Errorf("database teacher assignment check: %v", pgCode(err))
	}
	if err := raw(6, "10:30", "11:00", maths, tMaths, nil); !strings.HasPrefix(pgCode(err), "23P01/class_routine_entries_teacher_overlap") {
		t.Errorf("database teacher overlap (10B Saturday 10:00–11:00): %v", pgCode(err))
	}
	room := "ROOM 101"
	if err := raw(6, "10:15", "10:30", english, tEng, &room); !strings.HasPrefix(pgCode(err), "23P01/class_routine_entries_room_overlap") {
		t.Errorf("database room overlap: %v", pgCode(err))
	}
	if err := raw(5, "10:00", "11:00", english, tEng, nil); !strings.HasPrefix(pgCode(err), "23514/class_routine_entries_working_day") {
		t.Errorf("database working-day check: %v", pgCode(err))
	}
	if _, err := pool.Exec(ctx, `INSERT INTO class_routines (academic_year_id, class_id, section_id, working_days) VALUES ($1, $2, $3, '{0}')`, year.ID, c10.ID, sOld.ID); !strings.HasPrefix(pgCode(err), "23503/class_routines_section_fkey") {
		t.Errorf("database section/class check: %v", pgCode(err))
	}
	if _, err := pool.Exec(ctx, `INSERT INTO class_routine_entries (routine_id, academic_year_id, class_id, section_id, day_of_week, start_time, end_time, entry_type)
		VALUES ($1, $2, $3, $4, 3, '15:00', '16:00', 'class')`, id9A, year.ID, c9.ID, s9A.ID); !strings.HasPrefix(pgCode(err), "23514/class_routine_entries_type_fields") {
		t.Errorf("database class period without subject: %v", pgCode(err))
	}

	// --- Statistics ---
	st, err := svc.Stats(ctx, year.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	if st.Active != 3 || st.Published != 1 || st.Draft != 2 || st.Sections != 3 || st.SectionsNoRoutine != 0 || st.Teachers != 4 {
		t.Fatalf("stats = %+v", st)
	}

	// --- Archiving keeps history and frees teachers and rooms ---
	_, err = svc.Archive(ctx, admin, r10B.ID, RoutineStatusInput{})
	expect("archiving a draft", err, "ROUTINE_DRAFT")
	arch, err := svc.Archive(ctx, admin, id9A, RoutineStatusInput{Reason: "Replaced by the second-term routine"})
	if err != nil || arch.Status != models.RoutineArchived || arch.ArchiveReason == nil || len(arch.Entries) == 0 {
		t.Fatalf("archive: %+v, %v", arch, err)
	}
	_, err = svc.AddEntry(ctx, admin, id9A, EntryInput{DayOfWeek: d(3), StartTime: "15:00", EndTime: "16:00", EntryType: "break", Reason: "x"})
	expect("editing an archived routine", err, "ROUTINE_ARCHIVED")
	_, err = svc.Publish(ctx, admin, id9A)
	expect("republishing an archived routine", err, "ROUTINE_ARCHIVED")
	_, err = svc.Delete(ctx, admin, id9A)
	expect("deleting an archived routine", err, "ROUTINE_ARCHIVED")
	if _, err := pool.Exec(ctx, `UPDATE class_routines SET status = 'draft' WHERE id = $1`, id9A); !strings.HasPrefix(pgCode(err), "23514/class_routines_archive_final") {
		t.Errorf("database archive is final: %v", pgCode(err))
	}
	if _, err := svc.AddEntry(ctx, admin, r10B.ID, class(0, "10:30", "11:30", maths, tMaths, "Room 101")); err != nil {
		t.Fatalf("teacher and room are free once 9A is archived: %v", err)
	}
	next, err := svc.Create(ctx, admin, RoutineInput{SectionID: s9A.ID.String(), WorkingDays: sunThu})
	if err != nil {
		t.Fatalf("new routine after archiving: %v", err)
	}
	if all, _ := svc.List(ctx, ListRoutinesInput{SectionID: s9A.ID.String()}); all.Total != 2 {
		t.Errorf("section 9A routines = %d, want 2 (archived history + new draft)", all.Total)
	}
	if res, _ := svc.List(ctx, ListRoutinesInput{AcademicYearID: year.ID.String(), Status: "archived"}); res.Total != 1 || res.Routines[0].ID != id9A {
		t.Errorf("archived filter = %+v", res)
	}
	if _, err := svc.List(ctx, ListRoutinesInput{Status: "deleted"}); errCode(err) != "VALIDATION_FAILED" {
		t.Errorf("invalid status filter: %v", err)
	}
	// Copying an archived routine into the new draft's section is refused (it has a routine).
	if p, _ := svc.Copy(ctx, admin, id9A, CopyRoutineInput{TargetSectionID: s9A.ID.String(), DryRun: true}); p.Ready {
		t.Errorf("copy onto a section with a draft should not be ready")
	}
	if _, err := svc.Delete(ctx, admin, next.ID); err != nil {
		t.Fatal(err)
	}

	// --- Completed academic years ---
	if _, err := pool.Exec(ctx, `UPDATE academic_years SET status = 'completed', completed_at = now() WHERE id = $1`, oldYear.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Create(ctx, admin, RoutineInput{SectionID: sOld.ID.String(), WorkingDays: sunThu})
	expect("routine for a completed year", err, "VALIDATION_FAILED")
}
