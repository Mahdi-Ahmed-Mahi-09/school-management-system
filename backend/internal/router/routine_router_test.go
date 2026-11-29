package router

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestRoutineEndpointAccess(t *testing.T) {
	s := newTestServer(t, 100)
	id := uuid.NewString()
	adminOnly := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/routines"},
		{http.MethodGet, "/api/v1/routines/statistics"},
		{http.MethodGet, "/api/v1/routines/daily"},
		{http.MethodGet, "/api/v1/routines/" + id},
		{http.MethodGet, "/api/v1/routines/" + id + "/entries"},
		{http.MethodGet, "/api/v1/routines/" + id + "/history"},
		{http.MethodGet, "/api/v1/routines/" + id + "/publish-check"},
		{http.MethodPost, "/api/v1/routines"},
		{http.MethodPut, "/api/v1/routines/" + id},
		{http.MethodDelete, "/api/v1/routines/" + id},
		{http.MethodPost, "/api/v1/routines/" + id + "/entries"},
		{http.MethodPost, "/api/v1/routines/" + id + "/entries/bulk"},
		{http.MethodPost, "/api/v1/routines/" + id + "/copy"},
		{http.MethodPost, "/api/v1/routines/" + id + "/publish"},
		{http.MethodPatch, "/api/v1/routines/" + id + "/archive"},
		{http.MethodPut, "/api/v1/routine-entries/" + id},
		{http.MethodDelete, "/api/v1/routine-entries/" + id},
		{http.MethodGet, "/api/v1/sections/" + id + "/routine"},
		{http.MethodGet, "/api/v1/teachers/" + id + "/routine"},
	}
	all := append(append([]struct{ method, path string }{}, adminOnly...), struct{ method, path string }{http.MethodGet, "/api/v1/my-routine"})
	body := map[string]any{}
	for _, ep := range all {
		if res := s.do(ep.method, ep.path, "", body); res.status != http.StatusUnauthorized {
			t.Errorf("anonymous %s %s: %d", ep.method, ep.path, res.status)
		}
	}
	for _, who := range []string{"student", "guardian"} {
		cookie := s.login(who)
		for _, ep := range all {
			if res := s.do(ep.method, ep.path, cookie, body); res.status != http.StatusForbidden {
				t.Errorf("%s %s %s: got %d, want 403", who, ep.method, ep.path, res.status)
			}
		}
	}
	// Teachers can't read, create, edit, delete, copy, publish or archive
	// routines, nor read other teachers' schedules; only /my-routine is theirs.
	teacher := s.login("teacher")
	for _, ep := range adminOnly {
		if res := s.do(ep.method, ep.path, teacher, body); res.status != http.StatusForbidden {
			t.Errorf("teacher %s %s: got %d, want 403", ep.method, ep.path, res.status)
		}
	}
}

func TestRoutineRequestsAreValidated(t *testing.T) {
	s := newTestServer(t, 100)
	admin := s.login("admin")
	id := uuid.NewString()
	day := func(n int) map[string]any {
		return map[string]any{"day_of_week": n, "start_time": "10:00", "end_time": "11:00", "subject_id": id, "teacher_id": id}
	}
	cases := []struct {
		name, method, path string
		body               map[string]any
		field              string
	}{
		{"routine without section", http.MethodPost, "/api/v1/routines", map[string]any{"working_days": []int{0}}, "section_id"},
		{"routine without working days", http.MethodPost, "/api/v1/routines", map[string]any{"section_id": id}, "working_days"},
		{"working day out of range", http.MethodPost, "/api/v1/routines", map[string]any{"section_id": id, "working_days": []int{0, 7}}, "working_days"},
		{"duplicate working day", http.MethodPost, "/api/v1/routines", map[string]any{"section_id": id, "working_days": []int{2, 2}}, "working_days"},
		{"update without version", http.MethodPut, "/api/v1/routines/" + id, map[string]any{"working_days": []int{0}}, "version"},
		{"moving a routine", http.MethodPut, "/api/v1/routines/" + id, map[string]any{"working_days": []int{0}, "version": 1, "section_id": id}, "section_id"},
		{"invalid day", http.MethodPost, "/api/v1/routines/" + id + "/entries", day(7), "day_of_week"},
		{"missing day", http.MethodPost, "/api/v1/routines/" + id + "/entries", map[string]any{"start_time": "10:00", "end_time": "11:00", "subject_id": id, "teacher_id": id}, "day_of_week"},
		{"end before start", http.MethodPost, "/api/v1/routines/" + id + "/entries", map[string]any{"day_of_week": 0, "start_time": "11:00", "end_time": "10:00", "subject_id": id, "teacher_id": id}, "end_time"},
		{"malformed time", http.MethodPost, "/api/v1/routines/" + id + "/entries", map[string]any{"day_of_week": 0, "start_time": "10am", "end_time": "11:00", "subject_id": id, "teacher_id": id}, "start_time"},
		{"class without subject", http.MethodPost, "/api/v1/routines/" + id + "/entries", map[string]any{"day_of_week": 0, "start_time": "10:00", "end_time": "11:00", "teacher_id": id}, "subject_id"},
		{"class without teacher", http.MethodPost, "/api/v1/routines/" + id + "/entries", map[string]any{"day_of_week": 0, "start_time": "10:00", "end_time": "11:00", "subject_id": id}, "teacher_id"},
		{"invalid subject id", http.MethodPost, "/api/v1/routines/" + id + "/entries", map[string]any{"day_of_week": 0, "start_time": "10:00", "end_time": "11:00", "subject_id": "maths", "teacher_id": id}, "subject_id"},
		{"break with subject", http.MethodPost, "/api/v1/routines/" + id + "/entries", map[string]any{"day_of_week": 0, "start_time": "10:00", "end_time": "10:15", "entry_type": "break", "subject_id": id}, "subject_id"},
		{"unknown entry type", http.MethodPost, "/api/v1/routines/" + id + "/entries", map[string]any{"day_of_week": 0, "start_time": "10:00", "end_time": "10:15", "entry_type": "lunch"}, "entry_type"},
		{"period number out of range", http.MethodPost, "/api/v1/routines/" + id + "/entries", map[string]any{"day_of_week": 0, "start_time": "10:00", "end_time": "11:00", "subject_id": id, "teacher_id": id, "period_number": 0}, "period_number"},
		{"bulk without entries", http.MethodPost, "/api/v1/routines/" + id + "/entries/bulk", map[string]any{"entries": []any{}}, "entries"},
		{"bulk row error", http.MethodPost, "/api/v1/routines/" + id + "/entries/bulk", map[string]any{"entries": []any{day(1), day(9)}}, "entries[1].day_of_week"},
		{"entry update without version", http.MethodPut, "/api/v1/routine-entries/" + id, day(1), "version"},
		{"copy without target", http.MethodPost, "/api/v1/routines/" + id + "/copy", map[string]any{"dry_run": true}, "target_section_id"},
		{"copy with unknown room mode", http.MethodPost, "/api/v1/routines/" + id + "/copy", map[string]any{"target_section_id": id, "rooms": "swap"}, "rooms"},
	}
	for _, c := range cases {
		res := s.do(c.method, c.path, admin, c.body)
		if res.status != http.StatusUnprocessableEntity || res.errorDetails()[c.field] == nil {
			t.Errorf("%s: %d %s", c.name, res.status, res.raw)
		}
	}
	for _, q := range []string{"status=deleted", "class_id=x", "page=abc"} {
		if res := s.do(http.MethodGet, "/api/v1/routines?"+q, admin, nil); res.status != http.StatusUnprocessableEntity {
			t.Errorf("list ?%s: %d %s", q, res.status, res.raw)
		}
	}
	if res := s.do(http.MethodGet, "/api/v1/routines/daily?day=funday", admin, nil); res.status != http.StatusUnprocessableEntity {
		t.Errorf("daily with an invalid day: %d %s", res.status, res.raw)
	}
	if res := s.do(http.MethodPost, "/api/v1/routines", admin, map[string]any{"section_id": id, "working_days": []int{0}, "status": "published"}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("client-set status accepted: %s", res.raw)
	}
}
