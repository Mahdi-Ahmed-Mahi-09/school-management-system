package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/apperror"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/database"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// TestPostgresFees runs fee categories and fee structures against a real
// database: validation, frequencies kept apart, exact installment plans,
// publication conflicts, section overrides, revisions, archiving and the
// schema's guarantees that published fee history never changes.
func TestPostgresFees(t *testing.T) {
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
	code := func(s string) string { return "F" + tag + "-" + s }
	t.Cleanup(func() {
		bg := context.Background()
		years := `SELECT id FROM academic_years WHERE name LIKE '` + ref + `%'`
		for _, q := range []string{
			// History is protected by triggers; the test removes its own rows with them disabled.
			`ALTER TABLE fee_structures DISABLE TRIGGER fee_structures_guard`,
			`ALTER TABLE fee_structure_items DISABLE TRIGGER fee_structure_items_guard`,
			`ALTER TABLE fee_installments DISABLE TRIGGER fee_installments_guard`,
			`DELETE FROM activity_logs WHERE entity_type IN ('fee_structure', 'fee_category') AND summary LIKE '%` + tag + `%'`,
			`DELETE FROM fee_structures WHERE academic_year_id IN (` + years + `) AND previous_structure_id IS NOT NULL`,
			`DELETE FROM fee_structures WHERE academic_year_id IN (` + years + `)`,
			`ALTER TABLE fee_structures ENABLE TRIGGER fee_structures_guard`,
			`ALTER TABLE fee_structure_items ENABLE TRIGGER fee_structure_items_guard`,
			`ALTER TABLE fee_installments ENABLE TRIGGER fee_installments_guard`,
			`DELETE FROM fee_categories WHERE code LIKE 'F` + tag + `%'`,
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

	admin, err := repository.NewPostgresUserRepository(pool).Create(ctx, &models.User{Username: "feeadmin" + strings.ToLower(tag), Email: "feeadmin" + strings.ToLower(tag) + "@itest.classora",
		FirstName: "Fee", LastName: "Tester", PasswordHash: "$2a$04$abcdefghijklmnopqrstuuJ0M2u0lSSGWl9w3Gz7dyRkXb5mJ6p1G", Role: models.RoleAdmin, Status: models.StatusActive})
	if err != nil {
		t.Fatal(err)
	}
	day := func(s string) time.Time { d, _ := time.Parse(models.DateLayout, s); return d }
	base := 7600 + rand.Intn(150)*10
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
	ds := func(m, d int) string { return fmt.Sprintf("%d-%02d-%02d", base, m, d) }
	classRepo := repository.NewPostgresClassRepository(pool)
	mkClass := func(n string, order int) *models.Class {
		c, err := classRepo.Create(ctx, &models.Class{Name: ref + " " + n, DisplayOrder: order, Status: models.StatusActive}, admin.ID)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c8, c9 := mkClass("Class 8", 9970), mkClass("Class 9", 9971)
	okSec := func(*models.ClassSection, models.ClassRef, models.YearRef) error { return nil }
	sectionRepo := repository.NewPostgresSectionRepository(pool)
	mkSection := func(c *models.Class, y *models.AcademicYear, n string) *models.ClassSection {
		s, err := sectionRepo.Create(ctx, &models.ClassSection{ClassID: c.ID, AcademicYearID: y.ID, Name: n, Status: models.StatusActive}, admin.ID, okSec)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s8A, s8B, s9A := mkSection(c8, year, "A"), mkSection(c8, year, "B"), mkSection(c9, year, "A")
	mkSection(c8, oldYear, "A")

	svc := NewFeeService(repository.NewPostgresFeeRepository(pool), repository.NewPostgresActivityRepository(pool))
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
	n := func(s string) json.Number { return json.Number(s) }
	yes, no := true, false

	// --- Fee categories ---
	cat := func(name, c, typ string) *models.FeeCategory {
		k, err := svc.CreateCategory(ctx, admin, FeeCategoryInput{Name: ref + " " + name, Code: code(c), CategoryType: typ})
		if err != nil {
			t.Fatalf("category %s: %v", name, err)
		}
		return k
	}
	admission, tuition, exam, sports, session := cat("Admission Fee", "ADM", "one_time"), cat("Tuition Fee", "TUI", "recurring"), cat("Examination Fee", "EXM", "recurring"),
		cat("Sports Fee", "SPT", "recurring"), cat("Session Fee", "SES", "recurring")
	library, lab := cat("Library Fee", "LIB", "recurring"), cat("Laboratory Fee", "LAB", "recurring")
	_, err = svc.CreateCategory(ctx, admin, FeeCategoryInput{Name: ref + " Other", Code: code("adm"), CategoryType: "recurring"})
	expect("duplicate category code (case-insensitive)", err, "FEE_CATEGORY_CODE_TAKEN")
	_, err = svc.CreateCategory(ctx, admin, FeeCategoryInput{Name: strings.ToUpper(ref + " tuition fee"), Code: code("X1"), CategoryType: "recurring"})
	expect("duplicate category name", err, "FEE_CATEGORY_NAME_TAKEN")
	_, err = svc.CreateCategory(ctx, admin, FeeCategoryInput{Name: ref + " Bad", Code: code("X2"), CategoryType: "weekly"})
	expect("invalid category type", err, "VALIDATION_FAILED")
	_, err = svc.CreateCategory(ctx, admin, FeeCategoryInput{Name: "", Code: "bad code!", CategoryType: "recurring"})
	expect("missing name and bad code", err, "VALIDATION_FAILED")
	if _, err := svc.SetCategoryStatus(ctx, admin, library.ID, FeeCategoryStatusInput{Status: "inactive"}); err != nil {
		t.Fatal(err)
	}
	spare := cat("Spare Fee", "SPR", "one_time")
	if _, err := svc.DeleteCategory(ctx, admin, spare.ID); err != nil {
		t.Fatalf("deleting an unused category: %v", err)
	}
	if list, total, _, _, err := svc.Categories(ctx, ListFeeCategoriesInput{Search: ref, Status: "active"}); err != nil || total != 6 || len(list) != 6 {
		t.Fatalf("active categories = %d, %v", total, err)
	}

	// --- Creating structures ---
	item := func(k *models.FeeCategory, amount, freq string, compulsory bool) FeeItemInput {
		c := compulsory
		return FeeItemInput{CategoryID: k.ID.String(), Amount: n(amount), BillingFrequency: freq, IsCompulsory: &c}
	}
	basics := func(c string) FeeStructureInput {
		return FeeStructureInput{Name: ref + " Class 8 fees", Code: code(c), AcademicYearID: year.ID.String(), ClassID: c8.ID.String()}
	}
	in := basics("C8")
	in.AcademicYearID = uuid.NewString()
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("unknown academic year", err, "VALIDATION_FAILED")
	in = basics("C8")
	in.ClassID = uuid.NewString()
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("unknown class", err, "VALIDATION_FAILED")
	in = basics("C8")
	in.SectionID = s9A.ID.String()
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("section of another class", err, "VALIDATION_FAILED")
	detailHas("section of another class", err, "section_id", "doesn't belong")
	in = basics("C8")
	in.Items = []FeeItemInput{item(tuition, "0", "monthly", true)}
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("zero amount", err, "VALIDATION_FAILED")
	in.Items = []FeeItemInput{item(tuition, "-5", "monthly", true), item(exam, "10.555", "half_yearly", true), item(sports, "abc", "annual", false)}
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("negative, three-decimal and non-numeric amounts", err, "VALIDATION_FAILED")
	detailHas("negative", err, "items[0].amount", "negative")
	detailHas("decimals", err, "items[1].amount", "two decimals")
	in.Items = []FeeItemInput{item(admission, "2000", "monthly", true)}
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("one-time category billed monthly", err, "VALIDATION_FAILED")
	in.Items = []FeeItemInput{item(library, "300", "annual", false)}
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("inactive category", err, "VALIDATION_FAILED")
	in.Items = []FeeItemInput{item(tuition, "1000", "monthly", true), item(tuition, "900", "monthly", true)}
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("duplicate category in a structure", err, "VALIDATION_FAILED")
	in.Items = []FeeItemInput{item(tuition, "1000", "weekly", true)}
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("unknown frequency", err, "VALIDATION_FAILED")

	in = basics("c8")
	in.Description = "Fees for all sections of Class 8"
	in.Items = []FeeItemInput{
		item(admission, "2000", "one_time", true), item(tuition, "1000", "monthly", true), item(exam, "800", "half_yearly", true),
		item(sports, "500", "annual", false), item(session, "12000", "annual", true),
	}
	c8fees, err := svc.CreateStructure(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if c8fees.Status != models.FeeDraft || c8fees.Code != code("C8") || c8fees.Section != nil || len(c8fees.Items) != 5 || c8fees.Currency != "BDT" {
		t.Fatalf("created = %+v", c8fees.FeeStructure)
	}
	// Frequencies are totalled separately: never one misleading grand total.
	sum := c8fees.Summary
	got := map[models.BillingFrequency]string{}
	for _, f := range sum.ByFrequency {
		got[f.Frequency] = f.Compulsory.String() + "/" + f.Optional.String()
	}
	want := map[models.BillingFrequency]string{models.BillOneTime: "2000.00/0.00", models.BillMonthly: "1000.00/0.00", models.BillHalfYearly: "800.00/0.00", models.BillAnnual: "12000.00/500.00"}
	if fmt.Sprint(got) != fmt.Sprint(want) || sum.Items != 5 || sum.CompulsoryItems != 4 || sum.OptionalItems != 1 || sum.ByFrequency[0].Frequency != models.BillOneTime {
		t.Fatalf("summary = %+v", sum)
	}
	_, err = svc.CreateStructure(ctx, admin, basics("C8"))
	expect("structure code taken", err, "FEE_STRUCTURE_CODE_TAKEN")
	in = basics("OLD")
	in.AcademicYearID = oldYear.ID.String()
	if _, err := pool.Exec(ctx, `UPDATE academic_years SET status = 'completed', completed_at = now() WHERE id = $1`, oldYear.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateStructure(ctx, admin, in)
	expect("completed academic year", err, "VALIDATION_FAILED")

	// --- Items ---
	id := c8fees.ID
	itemOf := func(d *FeeStructureDetail, k *models.FeeCategory) models.FeeItem {
		for _, it := range d.Items {
			if it.Category.ID == k.ID {
				return it
			}
		}
		t.Fatalf("no %s item", k.Name)
		return models.FeeItem{}
	}
	d, err := svc.AddItems(ctx, admin, id, FeeItemsInput{Items: []FeeItemInput{item(lab, "300.50", "annual", false)}})
	if err != nil || len(d.Items) != 6 {
		t.Fatalf("add item: %v", err)
	}
	_, err = svc.AddItems(ctx, admin, id, FeeItemsInput{Items: []FeeItemInput{item(lab, "300", "annual", false)}})
	expect("adding a category twice", err, "VALIDATION_FAILED")
	labItem := itemOf(d, lab)
	_, err = svc.UpdateItem(ctx, admin, labItem.ID, FeeItemInput{CategoryID: lab.ID.String(), Amount: n("350"), BillingFrequency: "annual", IsCompulsory: &no, Version: labItem.Version + 1})
	expect("stale item version", err, "FEE_STRUCTURE_CHANGED")
	d, err = svc.UpdateItem(ctx, admin, labItem.ID, FeeItemInput{CategoryID: lab.ID.String(), Amount: n("350.25"), BillingFrequency: "annual", IsCompulsory: &yes, Version: labItem.Version})
	if err != nil || itemOf(d, lab).Amount != 35025 || !itemOf(d, lab).IsCompulsory {
		t.Fatalf("update item: %v", err)
	}
	if d, err = svc.DeleteItem(ctx, admin, labItem.ID); err != nil || len(d.Items) != 5 {
		t.Fatalf("delete item: %v", err)
	}
	order := []string{}
	for i := len(d.Items) - 1; i >= 0; i-- {
		order = append(order, d.Items[i].ID.String())
	}
	if d, err = svc.ReorderItems(ctx, admin, id, FeeOrderInput{ItemIDs: order}); err != nil || d.Items[0].Category.ID != session.ID {
		t.Fatalf("reorder: %v", err)
	}
	_, err = svc.ReorderItems(ctx, admin, id, FeeOrderInput{ItemIDs: order[:2]})
	expect("incomplete order", err, "VALIDATION_FAILED")

	// --- Installments ---
	tuitionItem, sessionItem, admissionItem := itemOf(d, tuition), itemOf(d, session), itemOf(d, admission)
	inst := func(name, amount, pct, due string) FeeInstallmentInput {
		return FeeInstallmentInput{Name: name, Amount: n(amount), Percentage: n(pct), DueDate: due}
	}
	_, err = svc.SetInstallments(ctx, admin, tuitionItem.ID, FeePlanInput{Mode: "amount", Installments: []FeeInstallmentInput{inst("1", "500", "", ds(1, 10)), inst("2", "500", "", ds(2, 10))}})
	expect("installments of a monthly fee", err, "VALIDATION_FAILED")
	quarters := func(a ...string) []FeeInstallmentInput {
		return []FeeInstallmentInput{inst("1st installment", a[0], "", ds(1, 10)), inst("2nd installment", a[1], "", ds(4, 10)), inst("3rd installment", a[2], "", ds(7, 10)), inst("4th installment", a[3], "", ds(10, 10))}
	}
	_, err = svc.SetInstallments(ctx, admin, sessionItem.ID, FeePlanInput{Mode: "amount", Installments: quarters("3000", "3000", "3000", "2999.99")})
	expect("fixed amounts short by a paisa", err, "VALIDATION_FAILED")
	detailHas("total mismatch", err, "installments", "0.01 BDT short of")
	_, err = svc.SetInstallments(ctx, admin, sessionItem.ID, FeePlanInput{Mode: "amount", Installments: quarters("3000", "3000", "0", "6000")})
	expect("zero installment", err, "VALIDATION_FAILED")
	dup := quarters("3000", "3000", "3000", "3000")
	two := 2
	dup[2].Number, dup[1].Number = &two, &two
	_, err = svc.SetInstallments(ctx, admin, sessionItem.ID, FeePlanInput{Mode: "amount", Installments: dup})
	expect("duplicate installment numbers", err, "VALIDATION_FAILED")
	late := quarters("3000", "3000", "3000", "3000")
	late[3].DueDate = fmt.Sprintf("%d-01-10", base+1)
	_, err = svc.SetInstallments(ctx, admin, sessionItem.ID, FeePlanInput{Mode: "amount", Installments: late})
	expect("due after the academic year", err, "VALIDATION_FAILED")
	unordered := quarters("3000", "3000", "3000", "3000")
	unordered[2].DueDate = ds(3, 1)
	_, err = svc.SetInstallments(ctx, admin, sessionItem.ID, FeePlanInput{Mode: "amount", Installments: unordered})
	expect("due dates out of order", err, "VALIDATION_FAILED")
	_, err = svc.SetInstallments(ctx, admin, sessionItem.ID, FeePlanInput{Mode: "amount", Installments: quarters("3000", "3000", "3000", "3000")[:1]})
	expect("a single installment", err, "VALIDATION_FAILED")
	d, err = svc.SetInstallments(ctx, admin, sessionItem.ID, FeePlanInput{Mode: "amount", Installments: quarters("3000", "3000", "3000", "3000")})
	if err != nil {
		t.Fatal(err)
	}
	if its := itemOf(d, session).Installments; len(its) != 4 || its[0].Amount != 300000 || its[3].DueDate != ds(10, 10) || its[0].Percentage != nil {
		t.Fatalf("fixed plan = %+v", its)
	}
	// Percentages: 33.33 + 33.33 + 33.34 of 2000.00; the last share keeps the total exact.
	pct := func(a, b, c string) []FeeInstallmentInput {
		return []FeeInstallmentInput{inst("First", "", a, ds(1, 15)), inst("Second", "", b, ds(5, 15)), inst("Third", "", c, ds(9, 15))}
	}
	_, err = svc.SetInstallments(ctx, admin, admissionItem.ID, FeePlanInput{Mode: "percent", Installments: pct("33.33", "33.33", "33.33")})
	expect("percentages not adding up to 100", err, "VALIDATION_FAILED")
	detailHas("percent total", err, "installments", "99.99%")
	_, err = svc.SetInstallments(ctx, admin, admissionItem.ID, FeePlanInput{Mode: "percent", Installments: pct("50", "-10", "60")})
	expect("negative percentage", err, "VALIDATION_FAILED")
	d, err = svc.SetInstallments(ctx, admin, admissionItem.ID, FeePlanInput{Mode: "percent", Installments: pct("33.33", "33.33", "33.34")})
	if err != nil {
		t.Fatal(err)
	}
	if its := itemOf(d, admission).Installments; its[0].Amount != 66660 || its[1].Amount != 66660 || its[2].Amount != 66680 || its[2].Percentage.String() != "33.34" {
		t.Fatalf("percentage plan = %+v", its)
	}
	// A new amount re-splits a percentage plan exactly …
	adm := itemOf(d, admission)
	d, err = svc.UpdateItem(ctx, admin, adm.ID, FeeItemInput{CategoryID: admission.ID.String(), Amount: n("1000.01"), BillingFrequency: "one_time", IsCompulsory: &yes, Version: adm.Version})
	if err != nil {
		t.Fatal(err)
	}
	var total models.Money
	for _, x := range itemOf(d, admission).Installments {
		total += x.Amount
	}
	if total != 100001 || itemOf(d, admission).Installments[0].Amount != 33330 {
		t.Fatalf("re-split = %+v", itemOf(d, admission).Installments)
	}
	// … but a fixed-amount plan has to be changed first.
	ses := itemOf(d, session)
	_, err = svc.UpdateItem(ctx, admin, ses.ID, FeeItemInput{CategoryID: session.ID.String(), Amount: n("13000"), BillingFrequency: "annual", IsCompulsory: &yes, Version: ses.Version})
	expect("new amount with a fixed plan", err, "VALIDATION_FAILED")
	_, err = svc.UpdateItem(ctx, admin, ses.ID, FeeItemInput{CategoryID: session.ID.String(), Amount: n("12000"), BillingFrequency: "monthly", IsCompulsory: &yes, Version: ses.Version})
	expect("monthly with an installment plan", err, "VALIDATION_FAILED")

	// --- Publication ---
	empty, err := svc.CreateStructure(ctx, admin, FeeStructureInput{Name: ref + " Class 9 fees", Code: code("C9"), AcademicYearID: year.ID.String(), ClassID: c9.ID.String()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Publish(ctx, admin, empty.ID)
	expect("publishing an empty structure", err, "FEE_STRUCTURE_NOT_READY")
	check, err := svc.PublishCheck(ctx, id)
	if err != nil || !check.Ready {
		t.Fatalf("check = %+v, %v", check, err)
	}
	pub, err := svc.Publish(ctx, admin, id)
	if err != nil || pub.Status != models.FeePublished || pub.PublishedAt == nil || pub.PublishedBy == nil {
		t.Fatalf("publish: %v", err)
	}
	_, err = svc.UpdateItem(ctx, admin, tuitionItem.ID, FeeItemInput{CategoryID: tuition.ID.String(), Amount: n("1100"), BillingFrequency: "monthly", IsCompulsory: &yes, Version: tuitionItem.Version})
	expect("editing a published structure", err, "FEE_STRUCTURE_PUBLISHED")
	_, err = svc.SetInstallments(ctx, admin, sessionItem.ID, FeePlanInput{Mode: "amount", Installments: quarters("3000", "3000", "3000", "3000")})
	expect("changing a published plan", err, "FEE_STRUCTURE_PUBLISHED")
	_, err = svc.DeleteStructure(ctx, admin, id)
	expect("deleting a published structure", err, "FEE_STRUCTURE_PUBLISHED")
	_, err = svc.UpdateCategory(ctx, admin, tuition.ID, FeeCategoryInput{Name: ref + " Tuition", Code: code("TUI"), CategoryType: "recurring"})
	expect("renaming a category used by a published structure", err, "FEE_CATEGORY_IN_USE")
	if _, err := svc.UpdateCategory(ctx, admin, tuition.ID, FeeCategoryInput{Name: tuition.Name, Code: tuition.Code, CategoryType: "recurring", Description: "Charged every month"}); err != nil {
		t.Fatalf("describing a used category: %v", err)
	}
	_, err = svc.DeleteCategory(ctx, admin, tuition.ID)
	expect("deleting a referenced category", err, "FEE_CATEGORY_IN_USE")

	// A second whole-class structure for the same year and class conflicts.
	in = basics("C8-ALT")
	in.Items = []FeeItemInput{item(tuition, "900", "monthly", true)}
	alt, err := svc.CreateStructure(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Publish(ctx, admin, alt.ID)
	expect("conflicting published structure", err, "FEE_STRUCTURE_NOT_READY")
	// A section override is allowed and takes precedence for that section.
	in = basics("C8A")
	in.Name, in.SectionID = ref+" Class 8 Section A fees", s8A.ID.String()
	in.Items = []FeeItemInput{item(tuition, "1200", "monthly", true)}
	over, err := svc.CreateStructure(ctx, admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if over, err = svc.Publish(ctx, admin, over.ID); err != nil {
		t.Fatalf("publishing a section override: %v", err)
	}
	app, err := svc.Applicable(ctx, s8A.ID.String(), "")
	if err != nil || app.Scope != "section" || app.Structure.ID != over.ID {
		t.Fatalf("section A follows its override: %+v, %v", app, err)
	}
	app, err = svc.Applicable(ctx, s8B.ID.String(), "")
	if err != nil || app.Scope != "class" || app.Structure.ID != id {
		t.Fatalf("section B follows the class: %+v, %v", app, err)
	}
	app, err = svc.Applicable(ctx, s9A.ID.String(), "")
	if err != nil || app.Structure != nil || app.Note == "" {
		t.Fatalf("class 9 has none published: %+v, %v", app, err)
	}

	// --- Revisions ---
	rev, err := svc.Revise(ctx, admin, id)
	if err != nil {
		t.Fatal(err)
	}
	if rev.Revision != 2 || rev.Status != models.FeeDraft || rev.PreviousID == nil || *rev.PreviousID != id || len(rev.Items) != 5 || len(itemOf(rev, session).Installments) != 4 {
		t.Fatalf("revision = %+v", rev.FeeStructure)
	}
	_, err = svc.Revise(ctx, admin, id)
	expect("second revision", err, "REVISION_EXISTS")
	_, err = svc.UpdateStructure(ctx, admin, rev.ID, FeeStructureInput{Name: rev.Name, Code: code("C8-NEW"), Version: rev.Version})
	expect("revision changing its code", err, "VALIDATION_FAILED")
	rt := itemOf(rev, tuition)
	if rev, err = svc.UpdateItem(ctx, admin, rt.ID, FeeItemInput{CategoryID: tuition.ID.String(), Amount: n("1100"), BillingFrequency: "monthly", IsCompulsory: &yes, Version: rt.Version}); err != nil {
		t.Fatal(err)
	}
	if check, _ := svc.PublishCheck(ctx, rev.ID); !check.Ready || check.Supersedes == nil || check.Supersedes.ID != id {
		t.Fatalf("revision check = %+v", check)
	}
	if rev, err = svc.Publish(ctx, admin, rev.ID); err != nil || rev.Status != models.FeePublished {
		t.Fatalf("publishing the revision: %v", err)
	}
	old, err := svc.Structure(ctx, id)
	if err != nil || old.Status != models.FeeArchived || old.ArchiveReason == nil || !strings.Contains(*old.ArchiveReason, "revision 2") {
		t.Fatalf("superseded structure = %+v, %v", old.FeeStructure, err)
	}
	if itemOf(old, tuition).Amount != 100000 {
		t.Fatalf("the old published amount changed: %s", itemOf(old, tuition).Amount)
	}
	hist, err := svc.History(ctx, rev.ID)
	if err != nil || len(hist.Revisions) != 2 || hist.Revisions[0].Status != models.FeeArchived || len(hist.Activity) < 5 {
		t.Fatalf("history = %d revisions, %d entries, %v", len(hist.Revisions), len(hist.Activity), err)
	}

	// --- Archiving ---
	_, err = svc.Archive(ctx, admin, alt.ID, FeeStatusInput{})
	expect("archiving a draft", err, "FEE_STRUCTURE_DRAFT")
	if _, err := svc.Archive(ctx, admin, over.ID, FeeStatusInput{Reason: "Section A follows the class fees again"}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Revise(ctx, admin, over.ID)
	expect("revising an archived structure", err, "FEE_STRUCTURE_ARCHIVED")
	_, err = svc.Publish(ctx, admin, over.ID)
	expect("republishing an archived structure", err, "FEE_STRUCTURE_ARCHIVED")
	if app, _ := svc.Applicable(ctx, s8A.ID.String(), ""); app.Structure == nil || app.Structure.ID != rev.ID {
		t.Fatalf("after archiving the override, section A follows the class revision")
	}

	// --- The schema's own guarantees ---
	pgCode := func(err error) string {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			return pgErr.Code + "/" + pgErr.ConstraintName
		}
		return fmt.Sprint(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE fee_structures SET name = 'Changed' WHERE id = $1`, rev.ID); !strings.HasPrefix(pgCode(err), "23514/fee_structures_history_kept") {
		t.Errorf("published structure renamed: %v", pgCode(err))
	}
	if _, err := pool.Exec(ctx, `UPDATE fee_structure_items SET amount = 1 WHERE structure_id = $1`, id); !strings.HasPrefix(pgCode(err), "23514/fee_structures_history_kept") {
		t.Errorf("archived amounts changed: %v", pgCode(err))
	}
	if _, err := pool.Exec(ctx, `DELETE FROM fee_structures WHERE id = $1`, id); !strings.HasPrefix(pgCode(err), "23514/fee_structures_history_kept") {
		t.Errorf("archived structure deleted: %v", pgCode(err))
	}
	if _, err := pool.Exec(ctx, `UPDATE fee_structures SET status = 'published' WHERE id = $1`, id); !strings.HasPrefix(pgCode(err), "23514/fee_structures_history_kept") {
		t.Errorf("archived structure restored: %v", pgCode(err))
	}
	altItem := alt.Items[0].ID
	if _, err := pool.Exec(ctx, `INSERT INTO fee_installments (item_id, installment_number, name, amount, due_date) VALUES ($1, 1, 'x', 1, $2)`, altItem, ds(3, 1)); err == nil {
		t.Errorf("installment on a monthly item accepted")
	}
	if _, err := pool.Exec(ctx, `UPDATE fee_structure_items SET billing_frequency = 'annual', installment_mode = 'amount' WHERE id = $1`, altItem); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fee_installments (item_id, installment_number, name, amount, due_date) VALUES ($1, 1, 'x', 100, $2)`, altItem, ds(3, 1)); !strings.HasPrefix(pgCode(err), "23514/fee_installments_total") {
		t.Errorf("installments not adding up: %v", pgCode(err))
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fee_installments (item_id, installment_number, name, amount, due_date) VALUES ($1, 1, 'x', 900, $2)`, altItem, fmt.Sprintf("%d-03-01", base+5)); !strings.HasPrefix(pgCode(err), "23514/fee_installments_due_in_year") {
		t.Errorf("installment outside the year: %v", pgCode(err))
	}
	if _, err := pool.Exec(ctx, `INSERT INTO fee_structures (name, code, academic_year_id, class_id, section_id) VALUES ('x', $1, $2, $3, $4)`, code("BAD"), year.ID, c9.ID, s8A.ID); !strings.HasPrefix(pgCode(err), "23503/fee_structures_section_fkey") {
		t.Errorf("section of another class: %v", pgCode(err))
	}
	if _, err := pool.Exec(ctx, `UPDATE fee_structure_items SET amount = -1 WHERE id = $1`, altItem); !strings.HasPrefix(pgCode(err), "23514/fee_structure_items_amount_range") {
		t.Errorf("negative amount: %v", pgCode(err))
	}

	// --- Listing and statistics ---
	freq := "half_yearly"
	if list, total, _, _, err := svc.Structures(ctx, ListFeeStructuresInput{AcademicYearID: year.ID.String(), Frequency: freq}); err != nil || total != 2 || list[0].Summary.Items == 0 {
		t.Fatalf("structures with a half-yearly fee = %d, %v", total, err)
	}
	if _, total, _, _, _ := svc.Structures(ctx, ListFeeStructuresInput{AcademicYearID: year.ID.String(), Scope: "class", Status: "draft"}); total != 2 {
		t.Errorf("class-wide drafts = %d, want 2 (Class 9 and the alternative)", total)
	}
	if _, total, _, _, _ := svc.Structures(ctx, ListFeeStructuresInput{CategoryID: session.ID.String()}); total != 2 {
		t.Errorf("structures with the session fee = %d", total)
	}
	if _, _, _, _, err := svc.Structures(ctx, ListFeeStructuresInput{Frequency: "weekly"}); errCode(err) != "VALIDATION_FAILED" {
		t.Errorf("invalid frequency filter: %v", err)
	}
	st, err := svc.Stats(ctx, year.ID.String())
	if err != nil || st.Structures != 5 || st.Published != 1 || st.Draft != 2 || st.Archived != 2 || st.Classes != 2 || st.ClassesNotCovered != 1 {
		t.Fatalf("stats = %+v, %v", st, err)
	}
	if _, err := svc.DeleteStructure(ctx, admin, empty.ID); err != nil {
		t.Fatalf("deleting a draft: %v", err)
	}
}
