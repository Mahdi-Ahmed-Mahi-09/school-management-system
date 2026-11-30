package models

import (
	"testing"
	"time"
)

func TestParseBillingPeriod(t *testing.T) {
	cases := []struct {
		typ, value, key, ref, label string
		start, end                  string
	}{
		{"month", "2027-01", "2027-01", "M2027-01", "January 2027", "2027-01-01", "2027-01-31"},
		{"month", "2028-02", "2028-02", "M2028-02", "February 2028", "2028-02-01", "2028-02-29"},
		{"quarter", "2027-q3", "2027-Q3", "Q2027-3", "Third quarter 2027", "2027-07-01", "2027-09-30"},
		{"half_year", "2027-H2", "2027-H2", "H2027-2", "Second half-year 2027", "2027-07-01", "2027-12-31"},
		{"annual", "", "ANNUAL", "ANNUAL", "Annual", "", ""},
		{"one_time", "", "ONE-TIME", "ONCE", "One-time fees", "", ""},
		{"installment", "2", "INST-2", "I2", "Installment 2", "", ""},
	}
	for _, c := range cases {
		p, err := ParseBillingPeriod(c.typ, c.value)
		if err != nil {
			t.Fatalf("%s %s: %v", c.typ, c.value, err)
		}
		if p.Key != c.key || p.Ref != c.ref || p.Label != c.label {
			t.Errorf("%s %s = %+v", c.typ, c.value, p)
		}
		if c.start != "" && (p.Start.Format(DateLayout) != c.start || p.End.Format(DateLayout) != c.end) {
			t.Errorf("%s %s bounds = %s – %s", c.typ, c.value, p.Start.Format(DateLayout), p.End.Format(DateLayout))
		}
	}
	for _, bad := range [][2]string{{"month", "2027-13"}, {"month", "Jan"}, {"quarter", "2027-Q5"}, {"half_year", "2027-H3"}, {"installment", "0"}, {"installment", "x"}, {"weekly", ""}} {
		if _, err := ParseBillingPeriod(bad[0], bad[1]); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

// Fees with an installment plan are billed only by installment; the others
// only by their own frequency.
func TestPeriodMatches(t *testing.T) {
	month, _ := ParseBillingPeriod("month", "2027-01")
	inst, _ := ParseBillingPeriod("installment", "1")
	annual, _ := ParseBillingPeriod("annual", "")
	if !month.Matches(BillMonthly, false) || month.Matches(BillAnnual, false) || month.Matches(BillMonthly, true) {
		t.Error("month matching")
	}
	if !inst.Matches(BillAnnual, true) || inst.Matches(BillAnnual, false) {
		t.Error("installment matching")
	}
	if !annual.Matches(BillAnnual, false) || annual.Matches(BillAnnual, true) {
		t.Error("annual with a plan must be billed by installment")
	}
}

func TestInvoiceStatusFor(t *testing.T) {
	if InvoiceStatusFor(500000, 0, 0) != InvoiceUnpaid || InvoiceStatusFor(500000, 0, 200000) != InvoicePartiallyPaid ||
		InvoiceStatusFor(500000, 0, 500000) != InvoicePaid || InvoiceStatusFor(500000, 100000, 400000) != InvoicePaid ||
		InvoiceStatusFor(500000, 500000, 0) != InvoicePaid {
		t.Error("status for amounts")
	}
	inv := Invoice{Status: InvoicePartiallyPaid, Outstanding: 300000, DueDate: "2027-01-10"}
	inv.MarkOverdue("2027-01-11")
	if !inv.Overdue {
		t.Error("past due with a balance is overdue")
	}
	inv.MarkOverdue("2027-01-10")
	if inv.Overdue {
		t.Error("due today is not overdue")
	}
	inv.Outstanding = 0
	inv.MarkOverdue("2027-02-01")
	if inv.Overdue {
		t.Error("settled invoices are never overdue")
	}
	if PercentOf(333333, 1000) != 33333 || PercentOf(100000, 2550) != 25500 {
		t.Error("percent of")
	}
	_ = time.Now
}

func TestPaymentMethods(t *testing.T) {
	if PayCash.NeedsReference() || !PayBkash.NeedsReference() || !PayCheque.NeedsReference() {
		t.Error("references")
	}
	if PayCash.NeedsVerification() || PayCheque.NeedsVerification() || !PayNagad.NeedsVerification() {
		t.Error("verification")
	}
	if _, ok := ParsePaymentMethod("bkash"); ok {
		t.Error("gateway-style method names are not accepted")
	}
	if !PaymentCompleted.Collected() || PaymentPendingClearance.Collected() || PaymentBounced.Collected() || PaymentReversed.Collected() {
		t.Error("collected")
	}
}
