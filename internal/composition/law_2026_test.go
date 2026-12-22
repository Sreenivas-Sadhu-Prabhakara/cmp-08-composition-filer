package composition

import (
	"strings"
	"testing"
)

func lineNos(lines []FormLine) string {
	var nos []string
	for _, l := range lines {
		nos = append(nos, l.No)
	}
	return strings.Join(nos, " ")
}

const (
	oldNos = "1 2 3 4"
	newNos = "1 1(a) 1(b) 2 3 4 5"
)

func ptr(p Paise) *Paise { return &p }

// The form's lines follow the day it is filed: 31 October 2026 is the last day
// of the old ones.
func TestFormLinesChangeOn1November2026(t *testing.T) {
	fy := FY(2026)
	for _, k := range []struct {
		q            int
		paidOn, asOf string
		want         string
	}{
		{2, "2026-10-31", "2026-12-22", oldNos},
		{2, "2026-11-01", "2026-12-22", newNos},
		{2, "", "2026-10-31", oldNos},
		{2, "", "2026-11-01", newNos},
		{3, "", "2026-10-15", newNos}, // cannot be filed before January 2027
		{1, "2026-07-10", "2026-12-22", oldNos},
	} {
		l := New()
		if err := l.PutQuarter(fy, k.q, Quarter{Taxable: rs(t, "100000"), PaidOn: k.paidOn}); err != nil {
			t.Fatal(err)
		}
		c := l.CMP08For(fy, k.q, day(k.asOf))
		if got := lineNos(c.Lines); got != k.want {
			t.Errorf("Q%d paid %q as of %s: lines %s, want %s", k.q, k.paidOn, k.asOf, got, k.want)
		}
		if (c.OldOutward != nil) != (k.want == oldNos) {
			t.Errorf("Q%d paid %q: the old line 1 is in the wrong export", k.q, k.paidOn)
		}
	}
	l := New()
	for filed, want := range map[string]string{"2026-10-31": "", "2026-11-01": newNos} {
		if err := l.PutYearMeta(2025, YearMeta{GSTR4FiledOn: filed}); err != nil {
			t.Fatal(err)
		}
		if got := lineNos(l.GSTR4For(2025, day("2026-12-22")).Lines); got != want {
			t.Errorf("GSTR-4 filed %s: lines %q, want %q", filed, got, want)
		}
	}
}

// A restaurant with ₹2,00,000 of orders through a food app: 5% on its own
// ₹8,00,000 only, and ₹10,00,000 towards the cap.
func TestAppSalesAreNotTaxedButCountTowardsTheCap(t *testing.T) {
	l := New()
	if err := l.SetBusiness(Business{Category: Restaurant}); err != nil {
		t.Fatal(err)
	}
	fy := FY(2026)
	q := Quarter{Taxable: rs(t, "800000"), ServicesTaxable: ptr(rs(t, "700000")), ECOServices: ptr(rs(t, "200000"))}
	if err := l.PutQuarter(fy, 3, q); err != nil {
		t.Fatal(err)
	}
	c := l.CMP08For(fy, 3, day("2027-01-10"))
	if c.TaxPayable.Total() != rs(t, "40000") || c.TotalToPay != rs(t, "40000") {
		t.Errorf("tax %s", c.TaxPayable.Total().Indian())
	}
	want := map[string][2]string{"1": {"100000", "2500"}, "1(a)": {"700000", "17500"}, "1(b)": {"200000", "0"}, "3": {"800000", "20000"}}
	for _, line := range c.Lines {
		if w, ok := want[line.No]; ok && (*line.Value != rs(t, w[0]) || line.CGST != rs(t, w[1]) || line.SGST != line.CGST) {
			t.Errorf("line %s = %s, CGST %s", line.No, line.Value.Indian(), line.CGST.Indian())
		}
	}
	if got := l.Cap(fy).YearToDate; got != rs(t, "1000000") {
		t.Errorf("turnover %s", got.Indian())
	}
	g := l.GSTR4For(fy, day("2027-04-10"))
	if lineNos(g.Lines) != newNos || *g.Lines[2].Value != rs(t, "200000") || g.RateWise[0].Value != rs(t, "800000") || g.Payable.Total() < rs(t, "40000") {
		t.Errorf("GSTR-4 %+v", g.Lines)
	}

	// On the old form there is no line for them, and the tool says so.
	q.PaidOn = "2026-07-10"
	if err := l.PutQuarter(fy, 1, q); err != nil {
		t.Fatal(err)
	}
	c = l.CMP08For(fy, 1, day("2026-07-20"))
	if c.OldOutward.Value != rs(t, "800000") || !strings.Contains(strings.Join(c.Notes, " "), "₹2,00,000.00 of sales on which an operator") {
		t.Errorf("old form: %+v %v", c.OldOutward, c.Notes)
	}
}

// Rounding each line on its own would make line 1 + 1(a) differ from the tax
// payable by a rupee.
func TestLinesAddUpToTheTaxPayable(t *testing.T) {
	l := New()
	fy := FY(2026)
	// 0.5% of ₹100 is 50 paise, which rounds up; of ₹200 it is ₹1.
	if err := l.PutQuarter(fy, 3, Quarter{Taxable: rs(t, "200"), ServicesTaxable: ptr(rs(t, "100"))}); err != nil {
		t.Fatal(err)
	}
	c := l.CMP08For(fy, 3, day("2027-01-10"))
	if c.Lines[0].CGST+c.Lines[1].CGST != c.TaxPayable.CGST || c.TaxPayable.CGST != rs(t, "1") || c.Lines[0].CGST < 0 {
		t.Errorf("lines %+v", c.Lines)
	}
}

func TestUnsaidSplitFollowsTheCategoryAndIsPointedOut(t *testing.T) {
	for _, k := range []struct {
		c    Category
		line int
		say  string
	}{{Trader, 0, "goods, on line 1"}, {Manufacturer, 0, "goods, on line 1"}, {Restaurant, 1, "services, on line 1(a)"}, {Services, 1, "services, on line 1(a)"}} {
		l := New()
		if err := l.SetBusiness(Business{Category: k.c}); err != nil {
			t.Fatal(err)
		}
		_ = l.PutQuarter(2026, 3, Quarter{Taxable: rs(t, "1000"), Exempt: rs(t, "500")})
		c := l.CMP08For(2026, 3, day("2026-12-22"))
		notes := strings.Join(c.Notes, " ")
		if *c.Lines[k.line].Value != rs(t, "1500") || !strings.Contains(notes, k.say) {
			t.Errorf("%s: %+v %v", k.c, c.Lines[:2], c.Notes)
		}
		if strings.Contains(notes, "food app") != (k.c == Restaurant) {
			t.Errorf("%s: food app note: %v", k.c, c.Notes)
		}
	}
}

func TestSplitValidation(t *testing.T) {
	l := New()
	if l.PutQuarter(2026, 3, Quarter{Taxable: 100, ServicesTaxable: ptr(101)}) == nil || l.PutQuarter(2026, 3, Quarter{Exempt: 100, ServicesExempt: ptr(101)}) == nil {
		t.Error("services larger than the sales they are part of were accepted")
	}
	// Until 31 December 2021 the restaurant paid the tax on app orders itself.
	_ = l.SetBusiness(Business{Category: Restaurant})
	if l.PutQuarter(2021, 3, Quarter{ECOServices: ptr(100)}) == nil {
		t.Error("app sales accepted for October to December 2021")
	}
	if err := l.PutQuarter(2021, 4, Quarter{ECOServices: ptr(100)}); err != nil {
		t.Errorf("app sales refused for January to March 2022: %v", err)
	}
}

func TestGSTR4LateFeeCountsFromTheDateOfItsYear(t *testing.T) {
	l := New()
	for _, k := range []struct {
		fy    FY
		filed string
		days  int
		fee   string
	}{
		{2023, "2024-04-30", 0, "0"},
		{2023, "2024-05-10", 10, "500"},
		{2024, "2025-06-30", 0, "0"},
		{2024, "2025-07-10", 10, "500"},
	} {
		_ = l.PutQuarter(k.fy, 1, Quarter{Taxable: rs(t, "100000")})
		if err := l.PutYearMeta(k.fy, YearMeta{GSTR4FiledOn: k.filed}); err != nil {
			t.Fatal(err)
		}
		g := l.GSTR4For(k.fy, day("2026-12-22"))
		if g.DaysLate != k.days || g.LateFee != rs(t, k.fee) {
			t.Errorf("%s filed %s: %d days, %s", k.fy, k.filed, g.DaysLate, g.LateFee.Indian())
		}
		if said := strings.Contains(strings.Join(g.Warnings, " "), "30 April"); said != (k.fy == 2023) {
			t.Errorf("%s: warnings %v", k.fy, g.Warnings)
		}
	}
}

func said(notes []string, part string) bool { return strings.Contains(strings.Join(notes, " "), part) }

// A shop's goods on a marketplace are taxed in its own hands, so the field for
// app sales must not swallow them without a word.
func TestTraderIsWarnedThatAppSalesMustBeServices(t *testing.T) {
	for _, k := range []struct {
		c    Category
		want bool
	}{{Trader, true}, {Manufacturer, true}, {Restaurant, false}, {Services, false}} {
		l := New()
		_ = l.SetBusiness(Business{Category: k.c})
		_ = l.PutQuarter(2026, 3, Quarter{Taxable: rs(t, "100000"), ECOServices: ptr(rs(t, "400000"))})
		if got := said(l.CMP08For(2026, 3, day("2027-01-10")).Notes, "you owe the tax on them"); got != k.want {
			t.Errorf("%s: warned %v", k.c, got)
		}
	}
}

func TestAssumedSplitIsPointedOutWhereverItIsUsed(t *testing.T) {
	l := New()
	_ = l.PutQuarter(2026, 3, Quarter{Taxable: rs(t, "1000"), ServicesTaxable: ptr(0), Exempt: rs(t, "500")})
	if c := l.CMP08For(2026, 3, day("2027-01-10")); !said(c.Notes, "how much of the exempt sales was services") {
		t.Errorf("half an answer: %v", c.Notes)
	}
	// Filed on the old form, which needed no split, but Table 5 of GSTR-4 does.
	_ = l.PutQuarter(2025, 1, Quarter{Taxable: rs(t, "1000"), PaidOn: "2025-07-10"})
	_ = l.PutQuarter(2025, 2, Quarter{Taxable: rs(t, "1000"), ServicesTaxable: ptr(0), PaidOn: "2025-10-10"})
	if g := l.GSTR4For(2025, day("2026-11-01")); !said(g.Warnings, "sales in Apr–Jun was services") {
		t.Errorf("GSTR-4 on the new lines: %v", g.Warnings)
	}
	if g := l.GSTR4For(2025, day("2026-10-31")); said(g.Warnings, "was services") {
		t.Errorf("GSTR-4 on the old lines: %v", g.Warnings)
	}
}

// Moving app sales out of a filed quarter shows what was due, not what was paid.
func TestAppSalesInAFiledOldQuarterSayWhatWasPaidMayDiffer(t *testing.T) {
	l := New()
	_ = l.SetBusiness(Business{Category: Restaurant})
	_ = l.PutQuarter(2026, 1, Quarter{Taxable: rs(t, "800000"), ECOServices: ptr(rs(t, "200000")), PaidOn: "2026-07-10"})
	if c := l.CMP08For(2026, 1, day("2026-12-22")); !said(c.Notes, "you paid more tax than shown here") {
		t.Errorf("CMP-08: %v", c.Notes)
	}
	if g := l.GSTR4For(2026, day("2027-04-10")); lineNos(g.Lines) != newNos || !said(g.Warnings, "you paid more tax than shown here") {
		t.Errorf("GSTR-4: %v", g.Warnings)
	}
}

func TestGSTR4OlderThanThreeYearsCannotBeFiled(t *testing.T) {
	l := New()
	for asOf, want := range map[string]bool{"2026-04-30": false, "2026-05-01": true} {
		if got := said(l.GSTR4For(2022, day(asOf)).Warnings, "no longer accepts it"); got != want {
			t.Errorf("FY 2022-23 on %s: %v", asOf, got)
		}
	}
	_ = l.PutYearMeta(2022, YearMeta{GSTR4FiledOn: "2023-04-20"})
	if said(l.GSTR4For(2022, day("2026-12-22")).Warnings, "no longer accepts it") {
		t.Error("a filed return is called too old to file")
	}
}

// Someone who typed 30 April to work on FY 2023-24 still has it for every year.
func TestOwnDueDateIsNamedWithTheRule(t *testing.T) {
	l := New()
	l.Params.GSTR4DueMonth, l.Params.GSTR4DueDay = 4, 30
	if g := l.GSTR4For(2025, day("2026-05-10")); !said(g.Warnings, "The rule for this year is 30 June 2026") {
		t.Errorf("FY 2025-26: %v", g.Warnings)
	}
	if g := l.GSTR4For(2023, day("2024-05-10")); said(g.Warnings, "your own setting") {
		t.Errorf("FY 2023-24: %v", g.Warnings)
	}
}
