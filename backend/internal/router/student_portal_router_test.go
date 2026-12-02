package router

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func studentPortalEndpoints() []string {
	x := uuid.NewString()
	base := "/api/v1/student"
	return []string{base + "/dashboard", base + "/profile", base + "/photo", base + "/academics", base + "/enrollment-history",
		base + "/attendance", base + "/attendance/summary", base + "/examinations", base + "/examinations/upcoming",
		base + "/examinations/" + x + "/timetable", base + "/results", base + "/results/" + x, base + "/report-card/" + x,
		base + "/routine", base + "/routine/daily", base + "/fee-summary", base + "/invoices", base + "/invoices/" + x,
		base + "/payments", base + "/receipts/" + x, base + "/receipts/RCPT-2026-000001", base + "/fee-ledger", base + "/notices", base + "/account"}
}

func TestStudentPortalAccess(t *testing.T) {
	s := newTestServer(t, 100)
	paths := studentPortalEndpoints()
	for _, p := range paths {
		if res := s.do(http.MethodGet, p, "", nil); res.status != http.StatusUnauthorized {
			t.Errorf("anonymous GET %s: %d", p, res.status)
		}
	}
	// The portal is for students only: administrators, teachers and guardians are refused.
	for _, who := range []string{"admin", "teacher", "guardian"} {
		cookie := s.login(who)
		for _, p := range paths {
			if res := s.do(http.MethodGet, p, cookie, nil); res.status != http.StatusForbidden {
				t.Errorf("%s GET %s: got %d, want 403", who, p, res.status)
			}
		}
		for _, p := range []string{"/api/v1/student/profile", "/api/v1/student/account"} {
			if res := s.do(http.MethodPut, p, cookie, map[string]any{"phone": "+8801711000001"}); res.status != http.StatusForbidden {
				t.Errorf("%s PUT %s: %d", who, p, res.status)
			}
		}
	}
	// A student account without a linked student record gets nothing, on every route.
	student := s.login("student")
	for _, p := range paths {
		if res := s.do(http.MethodGet, p, student, nil); res.status != http.StatusForbidden || res.errorCode() != "STUDENT_RECORD_NOT_LINKED" {
			t.Errorf("unlinked student GET %s: %d %s", p, res.status, res.raw)
		}
	}
	// The identity never comes from the request: student ids in the query don't help.
	if res := s.do(http.MethodGet, "/api/v1/student/profile?student_id="+uuid.NewString(), student, nil); res.errorCode() != "STUDENT_RECORD_NOT_LINKED" {
		t.Errorf("student_id query: %d %s", res.status, res.raw)
	}
	// There are no per-student routes to address another student.
	for _, p := range []string{"/api/v1/student/" + uuid.NewString(), "/api/v1/student/students/" + uuid.NewString() + "/profile"} {
		if res := s.do(http.MethodGet, p, student, nil); res.status != http.StatusNotFound {
			t.Errorf("GET %s: %d", p, res.status)
		}
	}
	// Read-only records: no write methods exist.
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, p := range []string{"/api/v1/student/invoices", "/api/v1/student/payments", "/api/v1/student/attendance", "/api/v1/student/results",
			"/api/v1/student/routine", "/api/v1/student/examinations", "/api/v1/student/enrollment-history"} {
			if res := s.do(m, p, student, map[string]any{}); res.status != http.StatusNotFound && res.status != http.StatusMethodNotAllowed {
				t.Errorf("student %s %s: %d", m, p, res.status)
			}
		}
	}
	// Students can't use staff, finance or guardian endpoints.
	for _, p := range []string{"/api/v1/students", "/api/v1/students/" + uuid.NewString(), "/api/v1/invoices", "/api/v1/payments",
		"/api/v1/finance/dashboard", "/api/v1/admin/guardian-relationships", "/api/v1/users", "/api/v1/attendance/records",
		"/api/v1/guardian/dashboard", "/api/v1/guardian/children", "/api/v1/dashboard/admin"} {
		if res := s.do(http.MethodGet, p, student, nil); res.status != http.StatusForbidden && res.status != http.StatusNotFound {
			t.Errorf("student GET %s: %d", p, res.status)
		}
	}
	for _, ep := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/payments"},
		{http.MethodPost, "/api/v1/invoices"},
		{http.MethodPost, "/api/v1/invoices/" + uuid.NewString() + "/discounts"},
		{http.MethodPut, "/api/v1/students/" + uuid.NewString()},
		{http.MethodPut, "/api/v1/students/" + uuid.NewString() + "/account"},
		{http.MethodPost, "/api/v1/attendance/bulk"},
		{http.MethodPut, "/api/v1/attendance/" + uuid.NewString()},
		{http.MethodPatch, "/api/v1/users/" + uuid.NewString() + "/role"},
	} {
		if res := s.do(ep.method, ep.path, student, map[string]any{}); res.status != http.StatusForbidden && res.status != http.StatusNotFound {
			t.Errorf("student %s %s: %d", ep.method, ep.path, res.status)
		}
	}
}

func TestStudentPortalRestrictedFields(t *testing.T) {
	s := newTestServer(t, 100)
	student := s.login("student")
	// Official fields don't exist in the profile body: they're rejected
	// before anything is looked up.
	for _, field := range []string{"full_name", "admission_number", "date_of_birth", "admission_date", "class_id", "section_id",
		"roll_number", "status", "academic_year_id", "enrollment_status", "user_id", "student_id", "guardian_name"} {
		if res := s.do(http.MethodPut, "/api/v1/student/profile", student, map[string]any{field: "x"}); res.status != http.StatusUnprocessableEntity {
			t.Errorf("profile field %s accepted: %d %s", field, res.status, res.raw)
		}
	}
	// The account body only takes a phone: no role, email, username, name or link.
	for _, field := range []string{"role", "email", "username", "first_name", "last_name", "status", "student_id", "user_id"} {
		if res := s.do(http.MethodPut, "/api/v1/student/account", student, map[string]any{field: "x"}); res.status != http.StatusUnprocessableEntity {
			t.Errorf("account field %s accepted: %d %s", field, res.status, res.raw)
		}
	}
}

func TestStudentAccountAdministration(t *testing.T) {
	s := newTestServer(t, 100)
	id := uuid.NewString()
	endpoints := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/students/" + id + "/account"},
		{http.MethodPut, "/api/v1/students/" + id + "/account"},
		{http.MethodDelete, "/api/v1/students/" + id + "/account"},
		{http.MethodGet, "/api/v1/users/" + id + "/student"},
	}
	for _, who := range []string{"teacher", "student", "guardian"} {
		cookie := s.login(who)
		for _, ep := range endpoints {
			if res := s.do(ep.method, ep.path, cookie, map[string]any{}); res.status != http.StatusForbidden {
				t.Errorf("%s %s %s: %d", who, ep.method, ep.path, res.status)
			}
		}
	}
	admin := s.login("admin")
	link := "/api/v1/students/" + id + "/account"
	// Linking needs an account, an explicit verification and a note on how it was verified.
	for name, body := range map[string]map[string]any{
		"no account":   {"verified": true, "verification_note": "ID card checked"},
		"not verified": {"user_id": uuid.NewString(), "verification_note": "ID card checked"},
		"no note":      {"user_id": uuid.NewString(), "verified": true},
		"blank note":   {"user_id": uuid.NewString(), "verified": true, "verification_note": "   "},
	} {
		res := s.do(http.MethodPut, link, admin, body)
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, res.status, res.raw)
		}
	}
	if res := s.do(http.MethodPut, link, admin, map[string]any{"user_id": uuid.NewString(), "verified": true, "verification_note": "x", "match_by": "phone"}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("unknown field accepted: %d", res.status)
	}
	// The repository refuses accounts that aren't active student accounts.
	if res := s.do(http.MethodPut, link, admin, map[string]any{"user_id": uuid.NewString(), "verified": true, "verification_note": "ID card checked"}); res.status != http.StatusUnprocessableEntity || !strings.Contains(res.raw, "student role") {
		t.Errorf("non-student account: %d %s", res.status, res.raw)
	}
	// Unlinking needs a reason.
	if res := s.do(http.MethodDelete, link, admin, map[string]any{}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("unlink without reason: %d", res.status)
	}
	if res := s.do(http.MethodGet, "/api/v1/students/not-a-uuid/account", admin, nil); res.status != http.StatusNotFound {
		t.Errorf("bad id: %d", res.status)
	}
	if res := s.do(http.MethodGet, "/api/v1/users/"+id+"/student", admin, nil); res.status != http.StatusOK || !strings.Contains(res.raw, `"data":null`) {
		t.Errorf("unlinked account's student: %d %s", res.status, res.raw)
	}
}
