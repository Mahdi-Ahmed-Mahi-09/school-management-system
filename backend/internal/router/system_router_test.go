package router

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/models"
	"github.com/Mahdi-Ahmed-Mahi-09/school-management-system/backend/internal/repository"
)

// defaultSettings is a system repository with no saved settings or profile;
// only the calls the router tests reach are implemented.
type defaultSettings struct{ repository.SystemRepository }

func (defaultSettings) Settings(context.Context) (map[string]models.StoredSetting, error) {
	return map[string]models.StoredSetting{}, nil
}
func (defaultSettings) Profile(context.Context) (*models.SchoolProfile, error) {
	return &models.SchoolProfile{}, nil
}

func TestReportsSettingsAndAuditAreAdminOnly(t *testing.T) {
	s := newTestServer(t, 100)
	endpoints := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/reports"},
		{http.MethodGet, "/api/v1/admin/reports/overview"},
		{http.MethodGet, "/api/v1/admin/reports/student-directory"},
		{http.MethodGet, "/api/v1/admin/reports/invoices"},
		{http.MethodGet, "/api/v1/admin/reports/student-directory/export"},
		{http.MethodGet, "/api/v1/admin/reports/export?report=payments"},
		{http.MethodGet, "/api/v1/admin/settings"},
		{http.MethodPut, "/api/v1/admin/settings"},
		{http.MethodGet, "/api/v1/admin/settings/history"},
		{http.MethodGet, "/api/v1/admin/settings/school-profile"},
		{http.MethodPut, "/api/v1/admin/settings/school-profile"},
		{http.MethodPut, "/api/v1/admin/settings/school-logo"},
		{http.MethodDelete, "/api/v1/admin/settings/school-logo"},
		{http.MethodGet, "/api/v1/admin/system-overview"},
		{http.MethodGet, "/api/v1/admin/system-overview/statistics"},
		{http.MethodGet, "/api/v1/admin/system-overview/health"},
		{http.MethodGet, "/api/v1/admin/system-overview/recent-activity"},
		{http.MethodGet, "/api/v1/admin/audit-logs"},
		{http.MethodGet, "/api/v1/admin/audit-logs/options"},
		{http.MethodGet, "/api/v1/admin/audit-logs/1"},
	}
	for _, ep := range endpoints {
		if res := s.do(ep.method, ep.path, "", map[string]any{}); res.status != http.StatusUnauthorized {
			t.Errorf("anonymous %s %s: %d", ep.method, ep.path, res.status)
		}
	}
	for _, who := range []string{"teacher", "student", "guardian"} {
		cookie := s.login(who)
		for _, ep := range endpoints {
			if res := s.do(ep.method, ep.path, cookie, map[string]any{}); res.status != http.StatusForbidden {
				t.Errorf("%s %s %s: got %d, want 403", who, ep.method, ep.path, res.status)
			}
		}
		// Display settings are needed by every role to render pages.
		if res := s.do(http.MethodGet, "/api/v1/settings/display", cookie, nil); res.status != http.StatusOK {
			t.Errorf("%s display settings: %d %s", who, res.status, res.raw)
		}
	}
	if res := s.do(http.MethodGet, "/api/v1/settings/display", "", nil); res.status != http.StatusUnauthorized {
		t.Errorf("anonymous display settings: %d", res.status)
	}

	admin := s.login("admin")
	if res := s.do(http.MethodGet, "/api/v1/admin/reports", admin, nil); res.status != http.StatusOK {
		t.Errorf("catalog: %d %s", res.status, res.raw)
	}
	if res := s.do(http.MethodGet, "/api/v1/admin/reports/no-such-report", admin, nil); res.status != http.StatusNotFound {
		t.Errorf("unknown report: %d", res.status)
	}
	if res := s.do(http.MethodGet, "/api/v1/admin/reports/export", admin, nil); res.status != http.StatusUnprocessableEntity {
		t.Errorf("export without report: %d", res.status)
	}
	// Settings are validated against their definitions; locked and unknown
	// settings and unknown body fields are refused.
	res := s.do(http.MethodPut, "/api/v1/admin/settings", admin, map[string]any{"values": map[string]any{
		"general.date_format": "dd-mm", "general.page_size": 7, "attendance.low_threshold": 120, "routine.default_working_days": []int{},
		"notifications.show_badge": "yes", "general.timezone": "UTC", "grading.scale": "custom", "reports.print_footer": "a\u0000b"}})
	if res.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid settings: %d %s", res.status, res.raw)
	}
	for _, k := range []string{"general.date_format", "general.page_size", "attendance.low_threshold", "routine.default_working_days",
		"notifications.show_badge", "general.timezone", "grading.scale", "reports.print_footer"} {
		if _, ok := res.errorDetails()["values."+k]; !ok {
			t.Errorf("no error for %s: %s", k, res.raw)
		}
	}
	if res := s.do(http.MethodPut, "/api/v1/admin/settings", admin, map[string]any{"values": map[string]any{}, "applied_by": uuid.NewString()}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("unknown field accepted: %d", res.status)
	}
	res = s.do(http.MethodPut, "/api/v1/admin/settings/school-profile", admin, map[string]any{"school_name": "", "email": "not-an-email", "phone": "call me",
		"website": "javascript:alert(1)", "established_year": 1066, "school_code": "a b"})
	if res.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid profile: %d %s", res.status, res.raw)
	}
	for _, k := range []string{"school_name", "email", "phone", "website", "established_year", "school_code"} {
		if _, ok := res.errorDetails()[k]; !ok {
			t.Errorf("no profile error for %s: %s", k, res.raw)
		}
	}
	if res := s.do(http.MethodGet, "/api/v1/admin/audit-logs/abc", admin, nil); res.status != http.StatusNotFound {
		t.Errorf("bad audit id: %d", res.status)
	}
}
