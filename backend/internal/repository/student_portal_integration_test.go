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

// TestPostgresStudentAccounts exercises the student record ↔ account link
// (Feature 17): student accounts only, one account per record and one
// record per account (even under concurrent requests), verification
// recorded, unlinking that revokes access at once, and contact updates
// that touch nothing but phone, email and address.
func TestPostgresStudentAccounts(t *testing.T) {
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
		_, _ = pool.Exec(bg, `DELETE FROM students WHERE admission_number LIKE 'SA' || upper($1) || '%'`, tag)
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
	admin := mkUser("saadmin", models.RoleAdmin)
	acc1, acc2, acc3 := mkUser("sastu1", models.RoleStudent), mkUser("sastu2", models.RoleStudent), mkUser("sastu3", models.RoleStudent)
	teacher, guardian := mkUser("sateacher", models.RoleTeacher), mkUser("saguard", models.RoleGuardian)
	students := repository.NewPostgresStudentRepository(pool)
	day := func(s string) time.Time { d, _ := time.Parse(models.DateLayout, s); return d }
	mkStudent := func(n string) *models.Student {
		s, err := students.Create(ctx, &models.Student{AdmissionNumber: "SA" + strings.ToUpper(tag) + n, FullName: "Pupil " + n, DateOfBirth: day("2012-03-04"),
			Gender: models.GenderMale, Address: "Dhaka", GuardianName: "G", GuardianPhone: "01700000000", EmergencyContactName: "C",
			EmergencyContactPhone: "01700000001", AdmissionDate: day("2020-01-01"), Status: models.StatusActive})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s1, s2, s3 := mkStudent("1"), mkStudent("2"), mkStudent("3")
	repo := repository.NewPostgresStudentPortalRepository(pool)

	// Nothing is linked by default — not even when names or emails match.
	if _, err := repo.StudentForAccount(ctx, acc1.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("unlinked account resolved: %v", err)
	}
	if err := repo.LinkAccount(ctx, s1.ID, acc1.ID, "Admission form and ID card checked", admin.ID); err != nil {
		t.Fatal(err)
	}
	ref, err := repo.StudentForAccount(ctx, acc1.ID)
	if err != nil || ref.ID != s1.ID || ref.AdmissionNumber != s1.AdmissionNumber {
		t.Fatalf("resolve: %+v %v", ref, err)
	}
	l, err := repo.AccountLink(ctx, s1.ID)
	if err != nil || l.Account == nil || l.Account.ID != acc1.ID || l.LinkedBy == nil || l.LinkedBy.ID != admin.ID ||
		l.VerificationNote == nil || *l.VerificationNote != "Admission form and ID card checked" || l.LinkedAt == nil {
		t.Fatalf("link: %+v %v", l, err)
	}
	if l, err := repo.AccountLink(ctx, s2.ID); err != nil || l.Account != nil || l.LinkedAt != nil {
		t.Errorf("unlinked record: %+v %v", l, err)
	}
	if _, err := repo.AccountLink(ctx, uuid.New()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unknown record: %v", err)
	}

	// One account per record, one record per account.
	if err := repo.LinkAccount(ctx, s1.ID, acc2.ID, "checked", admin.ID); !errors.Is(err, repository.ErrStudentHasAccount) {
		t.Errorf("second account on a record: %v", err)
	}
	if err := repo.LinkAccount(ctx, s2.ID, acc1.ID, "checked", admin.ID); !errors.Is(err, repository.ErrAccountLinkedElsewhere) {
		t.Errorf("one account, two records: %v", err)
	}
	// Only active student accounts.
	for _, u := range []*models.User{admin, teacher, guardian} {
		if err := repo.LinkAccount(ctx, s2.ID, u.ID, "checked", admin.ID); !errors.Is(err, repository.ErrNotStudentAccount) {
			t.Errorf("%s account linked: %v", u.Role, err)
		}
	}
	if err := repo.LinkAccount(ctx, s2.ID, uuid.New(), "checked", admin.ID); !errors.Is(err, repository.ErrNotStudentAccount) {
		t.Errorf("unknown account linked: %v", err)
	}
	if err := repo.LinkAccount(ctx, uuid.New(), acc2.ID, "checked", admin.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unknown record: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET status = 'inactive' WHERE id = $1`, acc3.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.LinkAccount(ctx, s3.ID, acc3.ID, "checked", admin.ID); !errors.Is(err, repository.ErrNotStudentAccount) {
		t.Errorf("inactive account linked: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET status = 'active' WHERE id = $1`, acc3.ID); err != nil {
		t.Fatal(err)
	}

	// The database enforces the same rules if the code didn't check.
	var pgErr *pgconn.PgError
	if _, err := pool.Exec(ctx, `UPDATE students SET user_id = $2, account_linked_at = now(), account_verification_note = 'x' WHERE id = $1`, s2.ID, teacher.ID); !errors.As(err, &pgErr) || pgErr.ConstraintName != "students_account_student_role" {
		t.Errorf("teacher linked in the database: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE students SET user_id = $2, account_linked_at = now(), account_verification_note = 'x' WHERE id = $1`, s2.ID, acc1.ID); !errors.As(err, &pgErr) || pgErr.ConstraintName != "students_user_id_key" {
		t.Errorf("duplicate account in the database: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE students SET user_id = $2, account_linked_at = now() WHERE id = $1`, s2.ID, acc2.ID); !errors.As(err, &pgErr) || pgErr.ConstraintName != "students_account_link_verified" {
		t.Errorf("unverified link in the database: %v", err)
	}

	// Concurrent links of one account to two records: exactly one wins.
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, s := range []*models.Student{s2, s3} {
		wg.Add(1)
		go func(i int, s *models.Student) {
			defer wg.Done()
			errs[i] = repo.LinkAccount(ctx, s.ID, acc2.ID, "checked", admin.ID)
		}(i, s)
	}
	wg.Wait()
	won := 0
	for _, e := range errs {
		switch {
		case e == nil:
			won++
		case errors.Is(e, repository.ErrAccountLinkedElsewhere):
		default:
			t.Errorf("concurrent link: %v", e)
		}
	}
	if won != 1 {
		t.Errorf("%d concurrent links succeeded", won)
	}

	// Contact updates change phone, email and address only.
	before, _ := students.GetByID(ctx, s1.ID)
	phone, email := "+8801711222333", "pupil1@example.com"
	if err := repo.UpdateContact(ctx, s1.ID, repository.StudentContact{Phone: &phone, Email: &email, Address: "Road 5, Sylhet"}, acc1.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := students.GetByID(ctx, s1.ID)
	if *after.Phone != phone || *after.Email != email || after.Address != "Road 5, Sylhet" || after.UpdatedBy == nil || *after.UpdatedBy != acc1.ID {
		t.Errorf("contact not saved: %+v", after)
	}
	if after.FullName != before.FullName || after.AdmissionNumber != before.AdmissionNumber || !after.AdmissionDate.Equal(before.AdmissionDate) ||
		after.GuardianName != before.GuardianName || after.Status != before.Status || !after.DateOfBirth.Equal(before.DateOfBirth) {
		t.Errorf("official fields changed: %+v", after)
	}
	if err := repo.UpdateContact(ctx, uuid.New(), repository.StudentContact{Address: "x"}, acc1.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unknown record: %v", err)
	}

	// Unlinking revokes access at once and frees both sides.
	old, err := repo.UnlinkAccount(ctx, s1.ID, admin.ID)
	if err != nil || old != acc1.ID {
		t.Fatalf("unlink: %v %v", old, err)
	}
	if _, err := repo.StudentForAccount(ctx, acc1.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("unlinked account still resolves: %v", err)
	}
	if _, err := repo.UnlinkAccount(ctx, s1.ID, admin.ID); !errors.Is(err, repository.ErrStudentNoAccount) {
		t.Errorf("unlinking twice: %v", err)
	}
	if l, _ := repo.AccountLink(ctx, s1.ID); l.Account != nil || l.VerificationNote != nil {
		t.Errorf("link details left behind: %+v", l)
	}
	if err := repo.LinkAccount(ctx, s1.ID, acc1.ID, "Re-verified at the office", admin.ID); err != nil {
		t.Errorf("relinking after verification: %v", err)
	}
	// Deleting the account (cascade SET NULL) leaves the record unlinked.
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, acc1.ID); err != nil {
		t.Fatal(err)
	}
	if l, err := repo.AccountLink(ctx, s1.ID); err != nil || l.Account != nil {
		t.Errorf("deleted account still linked: %+v %v", l, err)
	}
}
