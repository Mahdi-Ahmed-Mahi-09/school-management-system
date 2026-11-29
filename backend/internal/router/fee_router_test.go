package router

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestFeeEndpointAccess(t *testing.T) {
	s := newTestServer(t, 100)
	id := uuid.NewString()
	endpoints := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/fee-categories"},
		{http.MethodGet, "/api/v1/fee-categories/" + id},
		{http.MethodPost, "/api/v1/fee-categories"},
		{http.MethodPut, "/api/v1/fee-categories/" + id},
		{http.MethodPatch, "/api/v1/fee-categories/" + id + "/status"},
		{http.MethodDelete, "/api/v1/fee-categories/" + id},
		{http.MethodGet, "/api/v1/fee-structures"},
		{http.MethodGet, "/api/v1/fee-structures/statistics"},
		{http.MethodGet, "/api/v1/fee-structures/applicable"},
		{http.MethodGet, "/api/v1/fee-structures/" + id},
		{http.MethodGet, "/api/v1/fee-structures/" + id + "/preview"},
		{http.MethodGet, "/api/v1/fee-structures/" + id + "/items"},
		{http.MethodGet, "/api/v1/fee-structures/" + id + "/history"},
		{http.MethodGet, "/api/v1/fee-structures/" + id + "/publish-check"},
		{http.MethodPost, "/api/v1/fee-structures"},
		{http.MethodPut, "/api/v1/fee-structures/" + id},
		{http.MethodDelete, "/api/v1/fee-structures/" + id},
		{http.MethodPost, "/api/v1/fee-structures/" + id + "/items"},
		{http.MethodPut, "/api/v1/fee-structures/" + id + "/items/order"},
		{http.MethodPost, "/api/v1/fee-structures/" + id + "/publish"},
		{http.MethodPost, "/api/v1/fee-structures/" + id + "/archive"},
		{http.MethodPost, "/api/v1/fee-structures/" + id + "/revisions"},
		{http.MethodPut, "/api/v1/fee-structure-items/" + id},
		{http.MethodDelete, "/api/v1/fee-structure-items/" + id},
		{http.MethodGet, "/api/v1/fee-structure-items/" + id + "/installments"},
		{http.MethodPut, "/api/v1/fee-structure-items/" + id + "/installments"},
		{http.MethodDelete, "/api/v1/fee-structure-items/" + id + "/installments"},
		{http.MethodGet, "/api/v1/enrollments/" + id + "/fee-structure"},
	}
	body := map[string]any{}
	for _, ep := range endpoints {
		if res := s.do(ep.method, ep.path, "", body); res.status != http.StatusUnauthorized {
			t.Errorf("anonymous %s %s: %d", ep.method, ep.path, res.status)
		}
	}
	// Fee policies are administrative: teachers, students and guardians are refused.
	for _, who := range []string{"teacher", "student", "guardian"} {
		cookie := s.login(who)
		for _, ep := range endpoints {
			if res := s.do(ep.method, ep.path, cookie, body); res.status != http.StatusForbidden {
				t.Errorf("%s %s %s: got %d, want 403", who, ep.method, ep.path, res.status)
			}
		}
	}
}

func TestFeeRequestsAreValidated(t *testing.T) {
	s := newTestServer(t, 100)
	admin := s.login("admin")
	id := uuid.NewString()
	item := func(amount any, freq string) map[string]any {
		return map[string]any{"category_id": id, "amount": amount, "billing_frequency": freq}
	}
	cases := []struct {
		name, method, path string
		body               map[string]any
		field              string
	}{
		{"category without name", http.MethodPost, "/api/v1/fee-categories", map[string]any{"code": "TUI", "category_type": "recurring"}, "name"},
		{"category bad code", http.MethodPost, "/api/v1/fee-categories", map[string]any{"name": "Tuition", "code": "TUI FEE!", "category_type": "recurring"}, "code"},
		{"category bad type", http.MethodPost, "/api/v1/fee-categories", map[string]any{"name": "Tuition", "code": "TUI", "category_type": "weekly"}, "category_type"},
		{"category bad status", http.MethodPatch, "/api/v1/fee-categories/" + id + "/status", map[string]any{"status": "deleted"}, "status"},
		{"structure without class", http.MethodPost, "/api/v1/fee-structures", map[string]any{"name": "X", "code": "X", "academic_year_id": id}, "class_id"},
		{"structure without year", http.MethodPost, "/api/v1/fee-structures", map[string]any{"name": "X", "code": "X", "class_id": id}, "academic_year_id"},
		{"structure bad code", http.MethodPost, "/api/v1/fee-structures", map[string]any{"name": "X", "code": "a b", "class_id": id, "academic_year_id": id}, "code"},
		{"negative amount", http.MethodPost, "/api/v1/fee-structures", map[string]any{"name": "X", "code": "X", "class_id": id, "academic_year_id": id, "items": []any{item(-5, "monthly")}}, "items[0].amount"},
		{"three decimals", http.MethodPost, "/api/v1/fee-structures", map[string]any{"name": "X", "code": "X", "class_id": id, "academic_year_id": id, "items": []any{item("10.555", "monthly")}}, "items[0].amount"},
		{"zero amount", http.MethodPost, "/api/v1/fee-structures/" + id + "/items", map[string]any{"items": []any{item(0, "annual")}}, "items[0].amount"},
		{"bad frequency", http.MethodPost, "/api/v1/fee-structures/" + id + "/items", map[string]any{"items": []any{item(100, "weekly")}}, "items[0].billing_frequency"},
		{"no items", http.MethodPost, "/api/v1/fee-structures/" + id + "/items", map[string]any{"items": []any{}}, "items"},
		{"update without version", http.MethodPut, "/api/v1/fee-structures/" + id, map[string]any{"name": "X", "code": "X"}, "version"},
		{"moving a structure", http.MethodPut, "/api/v1/fee-structures/" + id, map[string]any{"name": "X", "code": "X", "version": 1, "class_id": id}, "class_id"},
		{"item update without version", http.MethodPut, "/api/v1/fee-structure-items/" + id, item(100, "monthly"), "version"},
		{"empty order", http.MethodPut, "/api/v1/fee-structures/" + id + "/items/order", map[string]any{"item_ids": []string{}}, "item_ids"},
	}
	for _, c := range cases {
		res := s.do(c.method, c.path, admin, c.body)
		if res.status != http.StatusUnprocessableEntity || res.errorDetails()[c.field] == nil {
			t.Errorf("%s: %d %s", c.name, res.status, res.raw)
		}
	}
	for _, q := range []string{"status=paid", "billing_frequency=weekly", "class_id=x", "scope=student"} {
		if res := s.do(http.MethodGet, "/api/v1/fee-structures?"+q, admin, nil); res.status != http.StatusUnprocessableEntity {
			t.Errorf("list ?%s: %d %s", q, res.status, res.raw)
		}
	}
	if res := s.do(http.MethodGet, "/api/v1/fee-structures/applicable", admin, nil); res.status != http.StatusUnprocessableEntity {
		t.Errorf("applicable without a section: %d", res.status)
	}
	// Totals and statuses are computed by the server, never accepted from clients.
	if res := s.do(http.MethodPost, "/api/v1/fee-structures", admin, map[string]any{"name": "X", "code": "X", "class_id": id, "academic_year_id": id, "total_amount": 5}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("client total accepted: %s", res.raw)
	}
	if res := s.do(http.MethodPost, "/api/v1/fee-structures", admin, map[string]any{"name": "X", "code": "X", "class_id": id, "academic_year_id": id, "status": "published"}); res.status != http.StatusUnprocessableEntity {
		t.Errorf("client status accepted: %s", res.raw)
	}
}
