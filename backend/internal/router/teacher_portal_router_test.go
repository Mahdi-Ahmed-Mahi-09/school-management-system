package router

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func teacherPortalEndpoints() []string {
	x, y := uuid.NewString(), uuid.NewString()
	base := "/api/v1/teacher"
	return []string{base + "/dashboard", base + "/profile", base + "/photo", base + "/my-assignments", base + "/my-classes", base + "/my-subjects",
		base + "/my-students", base + "/classes/" + x + "/sections/" + y, base + "/classes/" + x + "/sections/" + y + "/students",
		base + "/students/" + x, base + "/students/" + x + "/photo", base + "/routine", base + "/routine/daily", base + "/examinations",
		base + "/examinations/" + x + "/timetable", base + "/marks", base + "/results", base + "/results/examinations/" + x + "/sections/" + y,
		base + "/results/" + x, base + "/notices", base + "/account"}
}

func TestTeacherPortalAccess(t *testing.T) {
	s := newTestServer(t, 100)
	paths := teacherPortalEndpoints()
	for _, p := range paths {
		if res := s.do(http.MethodGet, p, "", nil); res.status != http.StatusUnauthorized {
			t.Errorf("anonymous GET %s: %d", p, res.status)
		}
	}
	// The portal is for teachers only: administrators, students and guardians are refused.
	for _, who := range []string{"admin", "student", "guardian"} {
		cookie := s.login(who)
		for _, p := range paths {
			if res := s.do(http.MethodGet, p, cookie, nil); res.status != http.StatusForbidden {
				t.Errorf("%s GET %s: got %d, want 403", who, p, res.status)
			}
		}
		for _, p := range []string{"/api/v1/teacher/profile", "/api/v1/teacher/account"} {
			if res := s.do(http.MethodPut, p, cookie, map[string]any{"phone": "+8801711000001"}); res.status != http.StatusForbidden {
				t.Errorf("%s PUT %s: %d", who, p, res.status)
			}
		}
	}
	// A teacher account without a linked teacher record gets nothing.
	teacher := s.login("teacher")
	for _, p := range paths {
		if res := s.do(http.MethodGet, p, teacher, nil); res.status != http.StatusForbidden || res.errorCode() != "TEACHER_RECORD_NOT_LINKED" {
			t.Errorf("unlinked teacher GET %s: %d %s", p, res.status, res.raw)
		}
	}
	// The identity never comes from the request.
	if res := s.do(http.MethodGet, "/api/v1/teacher/profile?teacher_id="+uuid.NewString(), teacher, nil); res.errorCode() != "TEACHER_RECORD_NOT_LINKED" {
		t.Errorf("teacher_id query: %d %s", res.status, res.raw)
	}
	// Read-only workspace: no write methods on assignments, classes, students, routine or results.
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, p := range []string{"/api/v1/teacher/my-assignments", "/api/v1/teacher/my-classes", "/api/v1/teacher/my-students", "/api/v1/teacher/routine",
			"/api/v1/teacher/results", "/api/v1/teacher/students/" + uuid.NewString(), "/api/v1/teacher/examinations"} {
			if res := s.do(m, p, teacher, map[string]any{}); res.status != http.StatusNotFound && res.status != http.StatusMethodNotAllowed {
				t.Errorf("teacher %s %s: %d", m, p, res.status)
			}
		}
	}
	// Teachers can't use administration, finance, student or guardian endpoints.
	for _, p := range []string{"/api/v1/users", "/api/v1/teachers", "/api/v1/students", "/api/v1/teacher-assignments", "/api/v1/invoices", "/api/v1/payments",
		"/api/v1/finance/dashboard", "/api/v1/fee-structures", "/api/v1/student/dashboard", "/api/v1/guardian/dashboard", "/api/v1/admin/guardian-relationships"} {
		if res := s.do(http.MethodGet, p, teacher, nil); res.status != http.StatusForbidden && res.status != http.StatusNotFound {
			t.Errorf("teacher GET %s: %d", p, res.status)
		}
	}
	for _, ep := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/teacher-assignments"},
		{http.MethodPatch, "/api/v1/teacher-assignments/" + uuid.NewString() + "/status"},
		{http.MethodPut, "/api/v1/teachers/" + uuid.NewString()},
		{http.MethodPatch, "/api/v1/examination-schedules/" + uuid.NewString() + "/marks/verify"},
		{http.MethodPatch, "/api/v1/examination-schedules/" + uuid.NewString() + "/marks/finalize"},
		{http.MethodPost, "/api/v1/examinations/" + uuid.NewString() + "/publish-results"},
		{http.MethodPatch, "/api/v1/examinations/" + uuid.NewString() + "/publish"},
		{http.MethodPost, "/api/v1/payments"},
		{http.MethodPatch, "/api/v1/users/" + uuid.NewString() + "/role"},
	} {
		if res := s.do(ep.method, ep.path, teacher, map[string]any{}); res.status != http.StatusForbidden {
			t.Errorf("teacher %s %s: %d", ep.method, ep.path, res.status)
		}
	}
}

func TestTeacherPortalRestrictedFields(t *testing.T) {
	s := newTestServer(t, 100)
	teacher := s.login("teacher")
	for _, field := range []string{"full_name", "employee_id", "designation", "salary", "status", "joining_date", "employment_type", "user_id", "teacher_id", "assignments"} {
		if res := s.do(http.MethodPut, "/api/v1/teacher/profile", teacher, map[string]any{field: "x"}); res.status != http.StatusUnprocessableEntity {
			t.Errorf("profile field %s accepted: %d %s", field, res.status, res.raw)
		}
	}
	for _, field := range []string{"role", "email", "username", "first_name", "status", "teacher_id"} {
		if res := s.do(http.MethodPut, "/api/v1/teacher/account", teacher, map[string]any{field: "x"}); res.status != http.StatusUnprocessableEntity || !strings.Contains(res.raw, "VALIDATION") {
			t.Errorf("account field %s accepted: %d %s", field, res.status, res.raw)
		}
	}
}
