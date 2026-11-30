package router

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestFinanceEndpointAccess(t *testing.T) {
	s := newTestServer(t, 100)
	id := uuid.NewString()
	endpoints := []struct{ method, path string }{
		{http.MethodGet, "/api/v1/finance/dashboard"},
		{http.MethodGet, "/api/v1/finance/transactions"},
		{http.MethodGet, "/api/v1/finance/cashbook"},
		{http.MethodGet, "/api/v1/finance/reports/daily-collection"},
		{http.MethodGet, "/api/v1/finance/reports/monthly-collection"},
		{http.MethodGet, "/api/v1/finance/reports/class-wise"},
		{http.MethodGet, "/api/v1/finance/reports/student-wise"},
		{http.MethodGet, "/api/v1/finance/reports/category-wise"},
		{http.MethodGet, "/api/v1/finance/reports/expenses"},
		{http.MethodGet, "/api/v1/finance/reports/income-expense"},
		{http.MethodGet, "/api/v1/finance/reports/export"},
		{http.MethodGet, "/api/v1/invoices"},
		{http.MethodGet, "/api/v1/invoices/" + id},
		{http.MethodGet, "/api/v1/invoices/" + id + "/items"},
		{http.MethodGet, "/api/v1/invoices/" + id + "/discounts"},
		{http.MethodPost, "/api/v1/invoices"},
		{http.MethodPost, "/api/v1/invoices/bulk"},
		{http.MethodPatch, "/api/v1/invoices/" + id + "/cancel"},
		{http.MethodPost, "/api/v1/invoices/" + id + "/discounts"},
		{http.MethodPost, "/api/v1/discounts/" + id + "/reverse"},
		{http.MethodGet, "/api/v1/payments"},
		{http.MethodGet, "/api/v1/payments/" + id},
		{http.MethodGet, "/api/v1/payments/" + id + "/receipt"},
		{http.MethodPost, "/api/v1/payments"},
		{http.MethodPost, "/api/v1/payments/" + id + "/verify"},
		{http.MethodPost, "/api/v1/payments/" + id + "/clear"},
		{http.MethodPost, "/api/v1/payments/" + id + "/bounce"},
		{http.MethodPost, "/api/v1/payments/" + id + "/reverse"},
		{http.MethodPost, "/api/v1/payments/" + id + "/refunds"},
		{http.MethodGet, "/api/v1/receipts/RCPT-1"},
		{http.MethodGet, "/api/v1/refunds"},
		{http.MethodGet, "/api/v1/students/" + id + "/fee-summary"},
		{http.MethodGet, "/api/v1/students/" + id + "/fee-ledger"},
		{http.MethodGet, "/api/v1/dues"},
		{http.MethodGet, "/api/v1/dues/summary"},
		{http.MethodGet, "/api/v1/financial-accounts"},
		{http.MethodPost, "/api/v1/financial-accounts"},
		{http.MethodPut, "/api/v1/financial-accounts/" + id},
		{http.MethodPatch, "/api/v1/financial-accounts/" + id + "/status"},
		{http.MethodGet, "/api/v1/expense-categories"},
		{http.MethodPost, "/api/v1/expense-categories"},
		{http.MethodPut, "/api/v1/expense-categories/" + id},
		{http.MethodGet, "/api/v1/expenses"},
		{http.MethodGet, "/api/v1/expenses/" + id},
		{http.MethodPost, "/api/v1/expenses"},
		{http.MethodPut, "/api/v1/expenses/" + id},
		{http.MethodPost, "/api/v1/expenses/" + id + "/record"},
		{http.MethodPost, "/api/v1/expenses/" + id + "/reverse"},
		{http.MethodDelete, "/api/v1/expenses/" + id},
	}
	body := map[string]any{}
	for _, ep := range endpoints {
		if res := s.do(ep.method, ep.path, "", body); res.status != http.StatusUnauthorized {
			t.Errorf("anonymous %s %s: %d", ep.method, ep.path, res.status)
		}
	}
	// Money is administrative: teachers, students and guardians get no finance access by default.
	for _, who := range []string{"teacher", "student", "guardian"} {
		cookie := s.login(who)
		for _, ep := range endpoints {
			if res := s.do(ep.method, ep.path, cookie, body); res.status != http.StatusForbidden {
				t.Errorf("%s %s %s: got %d, want 403", who, ep.method, ep.path, res.status)
			}
		}
	}
}

func TestFinanceRequestsAreValidated(t *testing.T) {
	s := newTestServer(t, 100)
	admin := s.login("admin")
	id := uuid.NewString()
	key := uuid.NewString()
	payment := func(over map[string]any) map[string]any {
		b := map[string]any{"student_id": id, "account_id": id, "method": "cash", "amount": "100", "idempotency_key": key,
			"allocations": []any{map[string]any{"invoice_id": id, "amount": "100"}}}
		for k, v := range over {
			b[k] = v
		}
		return b
	}
	expense := func(over map[string]any) map[string]any {
		b := map[string]any{"category_id": id, "account_id": id, "description": "Bill", "amount": "100", "expense_date": "2020-01-01", "method": "cash", "idempotency_key": key}
		for k, v := range over {
			b[k] = v
		}
		return b
	}
	bulk := map[string]any{"academic_year_id": id, "class_id": id, "period_type": "month", "period": "2026-01", "due_date": "2026-01-10"}
	cases := []struct {
		name, method, path string
		body               map[string]any
		field              string
	}{
		{"bulk without class", http.MethodPost, "/api/v1/invoices/bulk", map[string]any{"academic_year_id": id, "period_type": "month", "period": "2026-01", "due_date": "2026-01-10"}, "class_id"},
		{"bulk bad period", http.MethodPost, "/api/v1/invoices/bulk", map[string]any{"academic_year_id": id, "class_id": id, "period_type": "month", "period": "2026-13", "due_date": "2026-01-10"}, "period"},
		{"bulk bad period type", http.MethodPost, "/api/v1/invoices/bulk", map[string]any{"academic_year_id": id, "class_id": id, "period_type": "weekly", "due_date": "2026-01-10"}, "period"},
		{"bulk without due date", http.MethodPost, "/api/v1/invoices/bulk", map[string]any{"academic_year_id": id, "class_id": id, "period_type": "month", "period": "2026-01"}, "due_date"},
		{"individual without enrollment", http.MethodPost, "/api/v1/invoices", map[string]any{"period_type": "annual", "due_date": "2026-01-10"}, "enrollment_id"},
		{"cancel without reason", http.MethodPatch, "/api/v1/invoices/" + id + "/cancel", map[string]any{}, "reason"},
		{"discount bad type", http.MethodPost, "/api/v1/invoices/" + id + "/discounts", map[string]any{"discount_type": "bonus", "amount": "10", "reason": "x"}, "discount_type"},
		{"discount over 100%", http.MethodPost, "/api/v1/invoices/" + id + "/discounts", map[string]any{"discount_type": "percentage", "percentage": "101", "reason": "x"}, "percentage"},
		{"discount without reason", http.MethodPost, "/api/v1/invoices/" + id + "/discounts", map[string]any{"discount_type": "fixed", "amount": "10"}, "reason"},
		{"discount negative", http.MethodPost, "/api/v1/invoices/" + id + "/discounts", map[string]any{"discount_type": "fixed", "amount": "-10", "reason": "x"}, "amount"},
		{"payment without student", http.MethodPost, "/api/v1/payments", payment(map[string]any{"student_id": ""}), "student_id"},
		{"payment bad method", http.MethodPost, "/api/v1/payments", payment(map[string]any{"method": "stripe"}), "method"},
		{"payment negative", http.MethodPost, "/api/v1/payments", payment(map[string]any{"amount": "-100"}), "amount"},
		{"payment three decimals", http.MethodPost, "/api/v1/payments", payment(map[string]any{"amount": "1.005"}), "amount"},
		{"payment zero", http.MethodPost, "/api/v1/payments", payment(map[string]any{"amount": "0"}), "amount"},
		{"payment future date", http.MethodPost, "/api/v1/payments", payment(map[string]any{"payment_date": "2999-01-01"}), "payment_date"},
		{"bKash without transaction id", http.MethodPost, "/api/v1/payments", payment(map[string]any{"method": "bkash_manual"}), "reference"},
		{"cheque without number", http.MethodPost, "/api/v1/payments", payment(map[string]any{"method": "cheque"}), "reference"},
		{"payment without key", http.MethodPost, "/api/v1/payments", payment(map[string]any{"idempotency_key": ""}), "idempotency_key"},
		{"payment without invoices", http.MethodPost, "/api/v1/payments", payment(map[string]any{"allocations": []any{}}), "allocations"},
		{"allocations not matching", http.MethodPost, "/api/v1/payments", payment(map[string]any{"amount": "150"}), "allocations"},
		{"bounce without reason", http.MethodPost, "/api/v1/payments/" + id + "/bounce", map[string]any{}, "reason"},
		{"reverse without reason", http.MethodPost, "/api/v1/payments/" + id + "/reverse", map[string]any{}, "reason"},
		{"refund without reason", http.MethodPost, "/api/v1/payments/" + id + "/refunds", map[string]any{"amount": "10", "method": "cash"}, "reason"},
		{"refund negative", http.MethodPost, "/api/v1/payments/" + id + "/refunds", map[string]any{"amount": "-10", "method": "cash", "reason": "x"}, "amount"},
		{"account without name", http.MethodPost, "/api/v1/financial-accounts", map[string]any{"account_type": "cash"}, "name"},
		{"account bad type", http.MethodPost, "/api/v1/financial-accounts", map[string]any{"name": "Till", "account_type": "crypto"}, "account_type"},
		{"account negative opening", http.MethodPost, "/api/v1/financial-accounts", map[string]any{"name": "Till", "account_type": "cash", "opening_balance": "-1"}, "opening_balance"},
		{"account bad status", http.MethodPatch, "/api/v1/financial-accounts/" + id + "/status", map[string]any{"status": "deleted"}, "status"},
		{"expense category without name", http.MethodPost, "/api/v1/expense-categories", map[string]any{}, "name"},
		{"expense without category", http.MethodPost, "/api/v1/expenses", expense(map[string]any{"category_id": ""}), "category_id"},
		{"expense negative", http.MethodPost, "/api/v1/expenses", expense(map[string]any{"amount": "-5"}), "amount"},
		{"expense future", http.MethodPost, "/api/v1/expenses", expense(map[string]any{"expense_date": "2999-01-01"}), "expense_date"},
		{"expense without description", http.MethodPost, "/api/v1/expenses", expense(map[string]any{"description": ""}), "description"},
		{"expense reverse without reason", http.MethodPost, "/api/v1/expenses/" + id + "/reverse", map[string]any{}, "reason"},
	}
	for _, c := range cases {
		res := s.do(c.method, c.path, admin, c.body)
		if res.status != http.StatusUnprocessableEntity || res.errorDetails()[c.field] == nil {
			t.Errorf("%s: %d %s", c.name, res.status, res.raw)
		}
	}
	for _, q := range []string{"from=2026-02-01&to=2026-01-01", "from=2020-01-01&to=2026-01-01", "from=yesterday"} {
		if res := s.do(http.MethodGet, "/api/v1/finance/reports/daily-collection?"+q, admin, nil); res.status != http.StatusUnprocessableEntity {
			t.Errorf("daily collection ?%s: %d %s", q, res.status, res.raw)
		}
	}
	if res := s.do(http.MethodGet, "/api/v1/finance/reports/class-wise", admin, nil); res.status != http.StatusUnprocessableEntity {
		t.Errorf("class-wise without a year: %d", res.status)
	}
	if res := s.do(http.MethodGet, "/api/v1/finance/reports/export?report=salaries", admin, nil); res.status != http.StatusUnprocessableEntity {
		t.Errorf("unknown export: %d %s", res.status, res.raw)
	}
	for _, q := range []string{"status=settled", "method=stripe", "student_id=x"} {
		path := "/api/v1/invoices?" + q
		if q == "method=stripe" {
			path = "/api/v1/payments?" + q
		}
		if res := s.do(http.MethodGet, path, admin, nil); res.status != http.StatusUnprocessableEntity {
			t.Errorf("list %s: %d %s", path, res.status, res.raw)
		}
	}
	// Balances, statuses and receipt numbers are the server's; clients can't send them.
	for name, extra := range map[string]map[string]any{
		"payment status":    {"status": "completed"},
		"receipt number":    {"receipt_number": "RCPT-1"},
		"card number":       {"card_number": "4111111111111111"},
		"mobile wallet pin": {"pin": "1234"},
		"otp":               {"otp": "123456"},
	} {
		if res := s.do(http.MethodPost, "/api/v1/payments", admin, payment(extra)); res.status != http.StatusUnprocessableEntity {
			t.Errorf("%s accepted: %d %s", name, res.status, res.raw)
		}
	}
	extra := map[string]any{}
	for k, v := range bulk {
		extra[k] = v
	}
	extra["paid_total"] = "5"
	if res := s.do(http.MethodPost, "/api/v1/invoices/bulk", admin, extra); res.status != http.StatusUnprocessableEntity {
		t.Errorf("client paid total accepted: %s", res.raw)
	}
}
