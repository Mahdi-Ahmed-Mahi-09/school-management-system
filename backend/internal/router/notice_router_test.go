package router

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestNoticeManagementIsAdminOnly(t *testing.T) {
	s := newTestServer(t, 100)
	id := uuid.NewString()
	endpoints := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/notices"},
		{http.MethodGet, "/api/v1/notices/statistics"},
		{http.MethodGet, "/api/v1/notices/" + id},
		{http.MethodPost, "/api/v1/notices"},
		{http.MethodPut, "/api/v1/notices/" + id},
		{http.MethodDelete, "/api/v1/notices/" + id},
		{http.MethodPost, "/api/v1/notices/" + id + "/preview-audience"},
		{http.MethodPost, "/api/v1/notices/" + id + "/publish"},
		{http.MethodPost, "/api/v1/notices/" + id + "/cancel"},
		{http.MethodPost, "/api/v1/notices/" + id + "/archive"},
		{http.MethodGet, "/api/v1/notices/" + id + "/recipients"},
		{http.MethodGet, "/api/v1/notices/" + id + "/delivery-summary"},
		{http.MethodGet, "/api/v1/notices/" + id + "/history"},
		{http.MethodGet, "/api/v1/notice-categories"},
		{http.MethodPost, "/api/v1/notice-categories"},
		{http.MethodPut, "/api/v1/notice-categories/" + id},
		{http.MethodPatch, "/api/v1/notice-categories/" + id + "/status"},
		{http.MethodGet, "/api/v1/admin/notices/summary"},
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
	}
	admin := s.login("admin")
	// Validation happens before anything is saved; publishing needs an explicit confirmation.
	res := s.do(http.MethodPost, "/api/v1/notices", admin, map[string]any{"title": "", "body": "", "category_id": "x", "priority": "panic",
		"targets": []map[string]any{{"target_type": "planet"}, {"target_type": "class", "include_students": true}, {"target_type": "section", "section_id": uuid.NewString()}}})
	if res.status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid notice: %d %s", res.status, res.raw)
	}
	for _, field := range []string{"title", "body", "category_id", "priority", "targets[0].target_type", "targets[1].academic_year_id", "targets[2].include_students"} {
		if _, ok := res.errorDetails()[field]; !ok {
			t.Errorf("no error for %s: %s", field, res.raw)
		}
	}
	if res := s.do(http.MethodPost, "/api/v1/notices", admin, map[string]any{"title": "x", "recipient_ids": []string{id}}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("unknown field accepted: %d", res.status)
	}
	if res := s.do(http.MethodPost, "/api/v1/notices/"+id+"/publish", admin, map[string]any{}); res.status != http.StatusUnprocessableEntity || !strings.Contains(res.raw, "confirm") {
		t.Errorf("publish without confirmation: %d %s", res.status, res.raw)
	}
}

func TestOwnNotificationsForEveryRole(t *testing.T) {
	s := newTestServer(t, 100)
	paths := []string{"/api/v1/notifications", "/api/v1/notifications/unread-count", "/api/v1/user/notices"}
	for _, p := range paths {
		if res := s.do(http.MethodGet, p, "", nil); res.status != http.StatusUnauthorized {
			t.Errorf("anonymous GET %s: %d", p, res.status)
		}
	}
	for _, who := range []string{"admin", "teacher", "student", "guardian"} {
		cookie := s.login(who)
		for _, p := range paths {
			if res := s.do(http.MethodGet, p, cookie, nil); res.status != http.StatusOK {
				t.Errorf("%s GET %s: %d %s", who, p, res.status, res.raw)
			}
		}
		// Another user's (or a missing) notification is simply not found.
		other := uuid.NewString()
		for _, ep := range []struct{ method, path string }{
			{http.MethodGet, "/api/v1/notifications/" + other},
			{http.MethodPatch, "/api/v1/notifications/" + other + "/read"},
			{http.MethodPatch, "/api/v1/notifications/" + other + "/unread"},
			{http.MethodGet, "/api/v1/user/notices/" + other},
			{http.MethodGet, "/api/v1/notifications/not-a-uuid"},
		} {
			if res := s.do(ep.method, ep.path, cookie, nil); res.status != http.StatusNotFound {
				t.Errorf("%s %s %s: %d", who, ep.method, ep.path, res.status)
			}
		}
		if res := s.do(http.MethodPost, "/api/v1/notifications/mark-all-read", cookie, nil); res.status != http.StatusOK {
			t.Errorf("%s mark all read: %d", who, res.status)
		}
		if res := s.do(http.MethodGet, "/api/v1/notifications?status=bogus", cookie, nil); res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s bad filter: %d", who, res.status)
		}
		// Ordinary users can't create notifications through the inbox.
		if res := s.do(http.MethodPost, "/api/v1/notifications", cookie, map[string]any{"user_id": uuid.NewString(), "title": "x"}); res.status != http.StatusMethodNotAllowed && res.status != http.StatusNotFound {
			t.Errorf("%s POST /notifications: %d", who, res.status)
		}
	}
}
