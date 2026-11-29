package models

import (
	"encoding/json"
	"testing"
)

func TestParseMoney(t *testing.T) {
	ok := map[string]Money{"0": 0, "12": 1200, "12.5": 1250, "12.05": 1205, "1,500.75": 150075, "0012.00": 1200, "9999999999.99": 999999999999}
	for in, want := range ok {
		got, err := ParseMoney(in)
		if err != nil || got != want {
			t.Errorf("ParseMoney(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	bad := map[string]error{"-1": ErrMoneyNegative, "1.234": ErrMoneyFormat, "1.": ErrMoneyFormat, ".5": ErrMoneyFormat, "abc": ErrMoneyFormat, "1e3": ErrMoneyFormat,
		"10000000000": ErrMoneyTooLarge, "": ErrMoneyFormat}
	for in, want := range bad {
		if _, err := ParseMoney(in); err != want {
			t.Errorf("ParseMoney(%q) error = %v; want %v", in, err, want)
		}
	}
	if b, _ := json.Marshal(Money(150005)); string(b) != `"1500.05"` {
		t.Errorf("Money JSON = %s", b)
	}
	if Money(7).String() != "0.07" {
		t.Errorf("small amount = %s", Money(7))
	}
}

func TestParsePercent(t *testing.T) {
	if p, err := ParsePercent("33.33"); err != nil || p != 3333 {
		t.Errorf("33.33 = %d, %v", p, err)
	}
	if _, err := ParsePercent("100.01"); err == nil {
		t.Error("over 100% accepted")
	}
	if p, _ := ParsePercent("100"); p != FullPercent {
		t.Error("100% wrong")
	}
}

// Shares are rounded down to the paisa and the last one takes the remainder,
// so they always add up exactly to the total.
func TestSplitByPercent(t *testing.T) {
	cases := []struct {
		total    Money
		percents []Percent
		want     []Money
	}{
		{1200000, []Percent{2500, 2500, 2500, 2500}, []Money{300000, 300000, 300000, 300000}},
		{100000, []Percent{3333, 3333, 3334}, []Money{33330, 33330, 33340}},
		{100, []Percent{3333, 3333, 3334}, []Money{33, 33, 34}},
		{1001, []Percent{5000, 5000}, []Money{500, 501}},
		{99999, []Percent{FullPercent}, []Money{99999}},
	}
	for _, c := range cases {
		got := SplitByPercent(c.total, c.percents)
		var sum Money
		for i := range got {
			sum += got[i]
			if got[i] != c.want[i] {
				t.Errorf("SplitByPercent(%d, %v)[%d] = %d, want %d", c.total, c.percents, i, got[i], c.want[i])
			}
		}
		if sum != c.total {
			t.Errorf("shares of %d add up to %d", c.total, sum)
		}
	}
}

// Different billing frequencies are totalled separately, never mixed.
func TestSummarize(t *testing.T) {
	s := Summarize([]FeeItem{
		{Amount: 200000, Frequency: BillOneTime, IsCompulsory: true},
		{Amount: 100000, Frequency: BillMonthly, IsCompulsory: true},
		{Amount: 80000, Frequency: BillHalfYearly, IsCompulsory: true},
		{Amount: 30000, Frequency: BillAnnual, IsCompulsory: false},
		{Amount: 50000, Frequency: BillAnnual, IsCompulsory: false},
		{Amount: 25000, Frequency: BillMonthly, IsCompulsory: false},
	})
	if s.Items != 6 || s.CompulsoryItems != 3 || s.OptionalItems != 3 || len(s.ByFrequency) != 4 {
		t.Fatalf("summary = %+v", s)
	}
	want := []FrequencyTotal{
		{BillOneTime, 1, 200000, 0}, {BillMonthly, 2, 100000, 25000}, {BillHalfYearly, 1, 80000, 0}, {BillAnnual, 2, 0, 80000},
	}
	for i, w := range want {
		if s.ByFrequency[i] != w {
			t.Errorf("by frequency[%d] = %+v, want %+v", i, s.ByFrequency[i], w)
		}
	}
}

func TestFrequencyRules(t *testing.T) {
	if !BillOneTime.FitsCategory(FeeOneTime) || BillMonthly.FitsCategory(FeeOneTime) || BillOneTime.FitsCategory(FeeRecurring) || !BillAnnual.FitsCategory(FeeRecurring) {
		t.Error("frequency/category rule")
	}
	if !BillAnnual.AllowsInstallments() || !BillOneTime.AllowsInstallments() || BillMonthly.AllowsInstallments() || BillQuarterly.AllowsInstallments() {
		t.Error("installment rule")
	}
	if BillHalfYearly.Label() != "half-yearly" {
		t.Error("label")
	}
}
