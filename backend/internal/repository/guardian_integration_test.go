package repository_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/database"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// TestPostgresGuardianLinks exercises guardian–student links and the
// schema's guarantees: one active link per guardian and student, one
// primary guardian per student, guardian accounts only, deactivation that
// revokes access at once and history that can't be edited.
func TestPostgresGuardianLinks(t *testing.T) {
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
	tag := strings.ToLower(uuid.NewString()[:8])
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, `DELETE FROM guardian_student_links WHERE student_id IN (SELECT id FROM students WHERE admission_number LIKE 'GL' || upper($1) || '%')`, tag)
		_, _ = pool.Exec(bg, `DELETE FROM students WHERE admission_number LIKE 'GL' || upper($1) || '%'`, tag)
		_, _ = pool.Exec(bg, `DELETE FROM users WHERE email LIKE '%' || $1 || '@itest.classora'`, tag)
	})
	users := repository.NewPostgresUserRepository(pool)
	mkUser := func(name string, role models.Role) *models.User {
		u, err := users.Create(ctx, &models.User{Username: name + tag, Email: name + tag + "@itest.classora", FirstName: name, LastName: "Test",
			PasswordHash: "$2a$04$abcdefghijklmnopqrstuuJ0M2u0lSSGWl9w3Gz7dyRkXb5mJ6p1G", Role: role, Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	admin, g1, g2, teacher := mkUser("gladmin", models.RoleAdmin), mkUser("glfather", models.RoleGuardian), mkUser("glmother", models.RoleGuardian), mkUser("glteacher", models.RoleTeacher)
	students := repository.NewPostgresStudentRepository(pool)
	day := func(s string) time.Time { d, _ := time.Parse(models.DateLayout, s); return d }
	mkStudent := func(n string) *models.Student {
		s, err := students.Create(ctx, &models.Student{AdmissionNumber: "GL" + strings.ToUpper(tag) + n, FullName: "Child " + n, DateOfBirth: day("2014-01-01"),
			Gender: models.GenderFemale, Address: "Sylhet", GuardianName: "G", GuardianPhone: "01700000000", EmergencyContactName: "C",
			EmergencyContactPhone: "01700000001", AdmissionDate: day("2020-01-01"), Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s1, s2 := mkStudent("1"), mkStudent("2")
	repo := repository.NewPostgresGuardianRepository(pool)
	link := func(g *models.User, s *models.Student, rel models.GuardianRelationship, primary bool) (uuid.UUID, error) {
		return repo.CreateLink(ctx, repository.NewGuardianLink{GuardianUserID: g.ID, StudentID: s.ID, Relationship: rel, IsPrimary: primary,
			VerificationNote: "Birth certificate checked", ActorID: admin.ID})
	}

	l11, err := link(g1, s1, models.RelationFather, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := link(g1, s2, models.RelationFather, true); err != nil {
		t.Fatal("one guardian, two children:", err)
	}
	if _, err := link(g1, s1, models.RelationFather, false); !errors.Is(err, repository.ErrGuardianAlreadyLinked) {
		t.Errorf("duplicate active link: %v", err)
	}
	if _, err := link(teacher, s1, models.RelationOther, false); !errors.Is(err, repository.ErrNotGuardianAccount) {
		t.Errorf("teacher account linked: %v", err)
	}
	if _, err := link(g1, &models.Student{ID: uuid.New()}, models.RelationFather, false); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unknown student: %v", err)
	}
	// The database refuses non-guardian accounts even if the code didn't check.
	var pgErr *pgconn.PgError
	_, err = pool.Exec(ctx, `INSERT INTO guardian_student_links (guardian_user_id, student_id, relationship, verification_note) VALUES ($1, $2, 'other', 'x')`, teacher.ID, s2.ID)
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "guardian_links_guardian_role" {
		t.Errorf("role guard: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO guardian_student_links (guardian_user_id, student_id, relationship, verification_note) VALUES ($1, $2, 'father', ' ')`, g2.ID, s2.ID)
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "guardian_links_verified" {
		t.Errorf("verification note required: %v", err)
	}

	// Two guardians for one student; making the second primary moves the flag.
	l21, err := link(g2, s1, models.RelationMother, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateLink(ctx, l21, repository.GuardianLinkChange{Relationship: models.RelationMother, IsPrimary: true, Version: 1}, admin.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := repo.Link(ctx, l11); l.IsPrimary {
		t.Error("the student has two primary guardians")
	}
	if err := repo.UpdateLink(ctx, l21, repository.GuardianLinkChange{Relationship: models.RelationMother, Version: 1}, admin.ID); !errors.Is(err, repository.ErrGuardianLinkConflict) {
		t.Errorf("stale version: %v", err)
	}
	if list, total, _ := repo.Links(ctx, repository.GuardianLinkFilter{StudentID: &s1.ID, Page: 1, PageSize: 10}); total != 2 || len(list) != 2 {
		t.Errorf("guardians of S1 = %d", total)
	}

	// Concurrent duplicate links: exactly one wins.
	s3 := mkStudent("3")
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) { defer wg.Done(); _, errs[i] = link(g2, s3, models.RelationMother, false) }(i)
	}
	wg.Wait()
	won := 0
	for _, e := range errs {
		if e == nil {
			won++
		} else if !errors.Is(e, repository.ErrGuardianAlreadyLinked) {
			t.Errorf("concurrent link: %v", e)
		}
	}
	if won != 1 {
		t.Errorf("%d concurrent links succeeded", won)
	}

	// Access follows the active link only.
	if _, err := repo.ActiveLink(ctx, g2.ID, s2.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unlinked student visible: %v", err)
	}
	if err := repo.DeactivateLink(ctx, l21, "Custody changed", admin.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ActiveLink(ctx, g2.ID, s1.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("deactivated link still grants access: %v", err)
	}
	if err := repo.DeactivateLink(ctx, l21, "again", admin.ID); !errors.Is(err, repository.ErrGuardianLinkInactive) {
		t.Errorf("deactivating twice: %v", err)
	}
	if err := repo.UpdateLink(ctx, l21, repository.GuardianLinkChange{Relationship: models.RelationMother, Version: 3}, admin.ID); !errors.Is(err, repository.ErrGuardianLinkInactive) {
		t.Errorf("editing history: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE guardian_student_links SET status = 'active', deactivated_at = NULL, deactivation_reason = NULL WHERE id = $1`, l21); !errors.As(err, &pgErr) || pgErr.ConstraintName != "guardian_links_history" {
		t.Errorf("reactivating in the database: %v", err)
	}
	// A new verified link grants access again; the old one stays as history.
	if _, err := link(g2, s1, models.RelationMother, false); err != nil {
		t.Fatal(err)
	}
	inactive := models.StatusInactive
	if _, total, _ := repo.Links(ctx, repository.GuardianLinkFilter{StudentID: &s1.ID, Status: &inactive, Page: 1, PageSize: 10}); total != 1 {
		t.Errorf("history rows = %d", total)
	}
	children, err := repo.ActiveLinks(ctx, g1.ID)
	if err != nil || len(children) != 2 {
		t.Errorf("G1 children = %d (%v)", len(children), err)
	}
}
