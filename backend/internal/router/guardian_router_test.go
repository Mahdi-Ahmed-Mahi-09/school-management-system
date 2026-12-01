package router

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func guardianChildEndpoints(id string) []string {
	x := uuid.NewString()
	base := "/api/v1/guardian/children/" + id
	return []string{base, base + "/profile", base + "/overview", base + "/photo", base + "/attendance", base + "/attendance/summary",
		base + "/examinations", base + "/examinations/" + x + "/timetable", base + "/results", base + "/results/" + x,
		base + "/report-card?examination_id=" + x, base + "/routine", base + "/routine/daily", base + "/fee-summary", base + "/invoices",
		base + "/invoices/" + x, base + "/payments", base + "/receipts/" + x, base + "/receipts/RCPT-2026-000001", base + "/fee-ledger"}
}

func TestGuardianPortalAccess(t *testing.T) {
	s := newTestServer(t, 100)
	id := uuid.NewString()
	paths := append([]string{"/api/v1/guardian/dashboard", "/api/v1/guardian/children", "/api/v1/guardian/profile"}, guardianChildEndpoints(id)...)
	for _, p := range paths {
		if res := s.do(http.MethodGet, p, "", nil); res.status != http.StatusUnauthorized {
			t.Errorf("anonymous GET %s: %d", p, res.status)
		}
	}
	// The portal is for guardians only: administrators, teachers and students are refused.
	for _, who := range []string{"admin", "teacher", "student"} {
		cookie := s.login(who)
		for _, p := range paths {
			if res := s.do(http.MethodGet, p, cookie, nil); res.status != http.StatusForbidden {
				t.Errorf("%s GET %s: got %d, want 403", who, p, res.status)
			}
		}
	}
	guardian := s.login("guardian")
	for _, p := range []string{"/api/v1/guardian/dashboard", "/api/v1/guardian/children", "/api/v1/guardian/profile"} {
		if res := s.do(http.MethodGet, p, guardian, nil); res.status != http.StatusOK {
			t.Errorf("guardian GET %s: %d %s", p, res.status, res.raw)
		}
	}
	// Notices (Feature 19) are reported as unavailable, not invented.
	if res := s.do(http.MethodGet, "/api/v1/guardian/dashboard", guardian, nil); !strings.Contains(res.raw, `"notices":{"status":"unavailable"`) {
		t.Errorf("notices: %s", res.raw)
	}
	// A student the guardian isn't linked to is "not found" on every route, whatever other ids are used.
	for _, sid := range []string{id, "not-a-uuid"} {
		for _, p := range guardianChildEndpoints(sid) {
			if res := s.do(http.MethodGet, p, guardian, nil); res.status != http.StatusNotFound || !strings.Contains(res.raw, "CHILD_NOT_FOUND") {
				t.Errorf("unlinked child GET %s: %d %s", p, res.status, res.raw)
			}
		}
	}
	// Read-only: no write methods exist on child routes.
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, p := range []string{"/api/v1/guardian/children/" + id + "/invoices", "/api/v1/guardian/children/" + id + "/payments", "/api/v1/guardian/children/" + id + "/attendance"} {
			if res := s.do(m, p, guardian, map[string]any{}); res.status != http.StatusNotFound && res.status != http.StatusMethodNotAllowed {
				t.Errorf("guardian %s %s: %d", m, p, res.status)
			}
		}
	}
	// Guardians can't use staff endpoints.
	for _, p := range []string{"/api/v1/students", "/api/v1/invoices", "/api/v1/payments", "/api/v1/finance/dashboard", "/api/v1/admin/guardian-relationships", "/api/v1/users", "/api/v1/attendance/records"} {
		if res := s.do(http.MethodGet, p, guardian, nil); res.status != http.StatusForbidden && res.status != http.StatusNotFound {
			t.Errorf("guardian GET %s: %d", p, res.status)
		}
	}
	if res := s.do(http.MethodPost, "/api/v1/payments", guardian, map[string]any{}); res.status != http.StatusForbidden {
		t.Errorf("guardian recording a payment: %d", res.status)
	}
	if res := s.do(http.MethodPost, "/api/v1/admin/guardian-relationships", guardian, map[string]any{"guardian_user_id": uuid.NewString(), "student_id": id}); res.status != http.StatusForbidden {
		t.Errorf("guardian linking themselves: %d", res.status)
	}
}

func TestGuardianProfileUpdate(t *testing.T) {
	s := newTestServer(t, 100)
	guardian := s.login("guardian")
	if res := s.do(http.MethodPut, "/api/v1/guardian/profile", guardian, map[string]any{"phone": "+8801711000099"}); res.status != http.StatusOK || !strings.Contains(res.raw, "+8801711000099") {
		t.Errorf("update phone: %d %s", res.status, res.raw)
	}
	// Role, email, ids and children can't be changed through the profile.
	for _, field := range []string{"role", "email", "id", "username", "children", "student_id"} {
		if res := s.do(http.MethodPut, "/api/v1/guardian/profile", guardian, map[string]any{field: "x"}); res.status != http.StatusUnprocessableEntity {
			t.Errorf("profile field %s accepted: %d %s", field, res.status, res.raw)
		}
	}
	if res := s.do(http.MethodPut, "/api/v1/guardian/profile", guardian, map[string]any{"phone": "not a phone"}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("invalid phone: %d", res.status)
	}
}

func TestGuardianLinkAdministration(t *testing.T) {
	s := newTestServer(t, 100)
	id := uuid.NewString()
	endpoints := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/guardian-relationships"},
		{http.MethodGet, "/api/v1/admin/guardian-relationships/" + id},
		{http.MethodPost, "/api/v1/admin/guardian-relationships"},
		{http.MethodPatch, "/api/v1/admin/guardian-relationships/" + id},
		{http.MethodPatch, "/api/v1/admin/guardian-relationships/" + id + "/status"},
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
	ok := func(over map[string]any) map[string]any {
		b := map[string]any{"guardian_user_id": uuid.NewString(), "student_id": uuid.NewString(), "relationship": "father", "verified": true, "verification_note": "Birth certificate checked"}
		for k, v := range over {
			b[k] = v
		}
		return b
	}
	cases := []struct {
		name  string
		body  map[string]any
		field string
	}{
		{"no guardian", ok(map[string]any{"guardian_user_id": ""}), "guardian_user_id"},
		{"no student", ok(map[string]any{"student_id": "x"}), "student_id"},
		{"bad relationship", ok(map[string]any{"relationship": "cousin"}), "relationship"},
		{"other needs details", ok(map[string]any{"relationship": "other"}), "relationship_note"},
		{"not verified", ok(map[string]any{"verified": false}), "verified"},
		{"no verification note", ok(map[string]any{"verification_note": " "}), "verification_note"},
	}
	for _, c := range cases {
		res := s.do(http.MethodPost, "/api/v1/admin/guardian-relationships", admin, c.body)
		if res.status != http.StatusUnprocessableEntity || res.errorDetails()[c.field] == nil {
			t.Errorf("%s: %d %s", c.name, res.status, res.raw)
		}
	}
	if res := s.do(http.MethodPost, "/api/v1/admin/guardian-relationships", admin, ok(map[string]any{"auto_match": true})); res.status != http.StatusUnprocessableEntity {
		t.Errorf("unknown field accepted: %d", res.status)
	}
	if res := s.do(http.MethodPatch, "/api/v1/admin/guardian-relationships/"+id+"/status", admin, map[string]any{"status": "active", "reason": "x"}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("reactivation must be a new link: %d %s", res.status, res.raw)
	}
	if res := s.do(http.MethodPatch, "/api/v1/admin/guardian-relationships/"+id+"/status", admin, map[string]any{"status": "inactive"}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("deactivation needs a reason: %d", res.status)
	}
	if res := s.do(http.MethodGet, "/api/v1/admin/guardian-relationships?status=deleted", admin, nil); res.status != http.StatusUnprocessableEntity {
		t.Errorf("bad status filter: %d", res.status)
	}
	if res := s.do(http.MethodGet, "/api/v1/admin/guardian-relationships", admin, nil); res.status != http.StatusOK {
		t.Errorf("list: %d", res.status)
	}
}
