package composition

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func rs(t *testing.T, s string) Paise {
	t.Helper()
	p, err := ParseRupees(s)
	if err != nil {
		t.Fatalf("ParseRupees(%q): %v", s, err)
	}
	return p
}

func day(s string) time.Time {
	t, err := ParseDate(s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestParseRupees(t *testing.T) {
	cases := map[string]Paise{
		"":              0,
		"0":             0,
		"4500":          450000,
		"4500.5":        450050,
		"₹ 1,23,456.78": 12345678,
		"Rs. 99.09":     9909,
		".5":            50,
	}
	for in, want := range cases {
		if got := rs(t, in); got != want {
			t.Errorf("ParseRupees(%q) = %d, want %d", in, got, want)
		}
	}
	for _, bad := range []string{"-5", "1.234", "12a", "1.", "1e5", "99999999999999999"} {
		if _, err := ParseRupees(bad); err == nil {
			t.Errorf("ParseRupees(%q) accepted a bad amount", bad)
		}
	}
}

func TestFormatting(t *testing.T) {
	cases := map[Paise]string{0: "₹0.00", 5: "₹0.05", 99900: "₹999.00", 100000: "₹1,000.00",
		12345678: "₹1,23,456.78", 1500000000: "₹1,50,00,000.00", -12345: "-₹123.45"}
	for in, want := range cases {
		if got := in.Indian(); got != want {
			t.Errorf("Indian(%d) = %q, want %q", in, got, want)
		}
	}
	if got := Paise(450050).Rupees(); got != "4500.50" {
		t.Errorf("Rupees = %q", got)
	}
}

func TestPaiseJSONIsExactText(t *testing.T) {
	raw, _ := json.Marshal(struct{ A Paise }{12345678})
	if string(raw) != `{"A":"123456.78"}` {
		t.Fatalf("marshal = %s", raw)
	}
	var back struct{ A Paise }
	if err := json.Unmarshal([]byte(`{"A":"1,00,000.10"}`), &back); err != nil || back.A != 10000010 {
		t.Fatalf("unmarshal = %d, %v", back.A, err)
	}
	if err := json.Unmarshal([]byte(`{"A":0.1}`), &back); err == nil {
		t.Fatal("a bare float was accepted")
	}
}

func TestRoundToRupeeSection170(t *testing.T) {
	cases := map[Paise]Paise{0: 0, 49: 0, 50: 100, 617284: 617300, 617249: 617200, 617250: 617300}
	for in, want := range cases {
		if got := RoundToRupee(in); got != want {
			t.Errorf("RoundToRupee(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestGSTIN(t *testing.T) {
	// A widely published sample GSTIN.
	g, err := ValidateGSTIN(" 27aapfu0939f1zv ")
	if err != nil || g != "27AAPFU0939F1ZV" {
		t.Fatalf("ValidateGSTIN = %q, %v", g, err)
	}
	for _, bad := range []string{"27AAPFU0939F1ZW", "27AAPFU0939F1Z", "2XAAPFU0939F1ZV", "27AAPF10939F1ZV"} {
		if _, err := ValidateGSTIN(bad); err == nil {
			t.Errorf("ValidateGSTIN(%q) passed", bad)
		}
	}
	// The check character always round-trips.
	c, _ := GSTINCheckChar("29ABCDE1234F1Z")
	if _, err := ValidateGSTIN("29ABCDE1234F1Z" + string(c)); err != nil {
		t.Fatalf("self-computed check character failed: %v", err)
	}
}

func TestFinancialYear(t *testing.T) {
	for _, in := range []string{"2025-26", "2025-2026", "2025"} {
		fy, err := ParseFY(in)
		if err != nil || fy != 2025 {
			t.Errorf("ParseFY(%q) = %v, %v", in, fy, err)
		}
	}
	for _, bad := range []string{"2025-27", "1999-00", "abc", "2016-17"} {
		if _, err := ParseFY(bad); err == nil {
			t.Errorf("ParseFY(%q) accepted", bad)
		}
	}
	fy := FY(2025)
	if fy.String() != "2025-26" || FY(2099).String() != "2099-00" {
		t.Errorf("String = %s / %s", fy, FY(2099))
	}
	ends := []string{"2025-06-30", "2025-09-30", "2025-12-31", "2026-03-31"}
	dues := []string{"2025-07-18", "2025-10-18", "2026-01-18", "2026-04-18"}
	for q := 1; q <= 4; q++ {
		if got := fy.QuarterEnd(q).Format("2006-01-02"); got != ends[q-1] {
			t.Errorf("QuarterEnd(%d) = %s", q, got)
		}
		if got := fy.CMP08Due(q, 18).Format("2006-01-02"); got != dues[q-1] {
			t.Errorf("CMP08Due(%d) = %s", q, got)
		}
	}
	if got := fy.GSTR4Due(DefaultParams(Trader, false)).Format("2006-01-02"); got != "2026-06-30" {
		t.Errorf("GSTR4Due = %s", got)
	}
	// The due date moved from 30 April to 30 June between these two years.
	if got := FY(2023).GSTR4Due(DefaultParams(Trader, false)).Format("2006-01-02"); got != "2024-04-30" {
		t.Errorf("GSTR4Due 2023-24 = %s", got)
	}
	if got := FY(2024).GSTR4Due(DefaultParams(Trader, false)).Format("2006-01-02"); got != "2025-06-30" {
		t.Errorf("GSTR4Due 2024-25 = %s", got)
	}
	if FYOf(day("2026-03-31")) != 2025 || FYOf(day("2026-04-01")) != 2026 {
		t.Error("FYOf is wrong at the year boundary")
	}
	if DaysLate(day("2025-07-18"), day("2025-07-18")) != 0 || DaysLate(day("2025-07-18"), day("2025-07-28")) != 10 {
		t.Error("DaysLate")
	}
}

func TestParamsValidate(t *testing.T) {
	for _, c := range []Category{Trader, Manufacturer, Restaurant, Services} {
		for _, special := range []bool{false, true} {
			if err := DefaultParams(c, special).Validate(); err != nil {
				t.Errorf("defaults for %s/%v invalid: %v", c, special, err)
			}
		}
	}
	if DefaultParams(Trader, true).Limit != 75*lakh || DefaultParams(Services, true).Limit != 50*lakh {
		t.Error("special-State and services caps")
	}
	bad := []func(*Params){
		func(p *Params) { p.RateBP = 10000 },
		func(p *Params) { p.RateBP = 101 },
		func(p *Params) { p.Limit = 0 },
		func(p *Params) { p.NearPct = p.WatchPct },
		func(p *Params) { p.CMP08DueDay = 31 },
		func(p *Params) { p.GSTR4DueMonth, p.GSTR4DueDay = 2, 29 },
		func(p *Params) { p.GSTR4DueMonth = 13 },
		func(p *Params) { p.LateFeeCap = -1 },
	}
	for i, mutate := range bad {
		p := DefaultParams(Trader, false)
		mutate(&p)
		if p.Validate() == nil {
			t.Errorf("bad params %d accepted", i)
		}
	}
}

// The worked example in the README and the explainer.
func TestCMP08WorkedExampleTraderPaidLate(t *testing.T) {
	l := New()
	fy := FY(2025)
	q := Quarter{Taxable: rs(t, "12,34,567.89"), Exempt: rs(t, "3,00,000"), PaidOn: "2025-07-28"}
	if err := l.PutQuarter(fy, 1, q); err != nil {
		t.Fatal(err)
	}
	c := l.CMP08For(fy, 1, day("2025-08-01"))
	checks := []struct {
		name      string
		got, want Paise
	}{
		{"base excludes exempt", c.Base, rs(t, "1234567.89")},
		{"cgst exact", c.CGSTExact, rs(t, "6172.84")},
		{"cgst rounded", c.Outward.CGST, rs(t, "6173")},
		{"sgst rounded", c.Outward.SGST, rs(t, "6173")},
		{"outward value incl exempt", c.Outward.Value, rs(t, "1534567.89")},
		{"tax payable", c.TaxPayable.Total(), rs(t, "12346")},
		{"interest cgst", c.Interest.CGST, rs(t, "30")},
		{"total", c.TotalToPay, rs(t, "12406")},
	}
	for _, k := range checks {
		if k.got != k.want {
			t.Errorf("%s = %s, want %s", k.name, k.got.Indian(), k.want.Indian())
		}
	}
	if c.Due != "2025-07-18" || c.DaysLate != 10 || c.Status != StatusFiledLate {
		t.Errorf("due %s late %d status %s", c.Due, c.DaysLate, c.Status)
	}
}

func TestCMP08RestaurantTaxesExemptAndReverseCharge(t *testing.T) {
	l := New()
	if err := l.SetBusiness(Business{Name: "Annapoorna", Category: Restaurant}); err != nil {
		t.Fatal(err)
	}
	fy := FY(2025)
	q := Quarter{Taxable: rs(t, "800000"), Exempt: rs(t, "200000"), RCValue: rs(t, "50000"),
		RCCGST: rs(t, "4500"), RCSGST: rs(t, "4500"), PaidOn: "2025-07-15"}
	if err := l.PutQuarter(fy, 1, q); err != nil {
		t.Fatal(err)
	}
	c := l.CMP08For(fy, 1, day("2025-08-01"))
	if c.Base != rs(t, "1000000") || c.Outward.CGST != rs(t, "25000") {
		t.Errorf("restaurant base %s cgst %s", c.Base.Indian(), c.Outward.CGST.Indian())
	}
	if c.TaxPayable.CGST != rs(t, "29500") || c.TaxPayable.Value != rs(t, "1050000") {
		t.Errorf("tax payable %+v", c.TaxPayable)
	}
	if c.Status != StatusFiled || c.Interest.Total() != 0 {
		t.Errorf("on-time status %s interest %d", c.Status, c.Interest.Total())
	}
}

func TestCMP08Statuses(t *testing.T) {
	l := New()
	fy := FY(2025)
	_ = l.PutQuarter(fy, 2, Quarter{Taxable: rs(t, "100000")})
	cases := []struct {
		q    int
		asOf string
		want string
	}{
		{2, "2025-09-30", StatusOpen},
		{2, "2025-10-18", StatusDue},
		{2, "2025-10-19", StatusOverdue},
		{1, "2025-07-01", StatusNotEntered},
		{3, "2025-11-01", StatusOpen},
	}
	for _, k := range cases {
		if got := l.CMP08For(fy, k.q, day(k.asOf)).Status; got != k.want {
			t.Errorf("Q%d on %s = %s, want %s", k.q, k.asOf, got, k.want)
		}
	}
	// Overdue interest accrues to the as-of day: ₹500 a head, 365 days at 18% = ₹90.
	c := l.CMP08For(fy, 2, day("2026-10-18"))
	if c.DaysLate != 365 || c.Interest.CGST != rs(t, "90") {
		t.Errorf("overdue: %d days, interest %s", c.DaysLate, c.Interest.CGST.Indian())
	}
}

func TestPutQuarterValidation(t *testing.T) {
	l := New()
	fy := FY(2025)
	if l.PutQuarter(fy, 5, Quarter{}) == nil {
		t.Error("quarter 5 accepted")
	}
	if l.PutQuarter(fy, 1, Quarter{PaidOn: "2025-06-30"}) == nil {
		t.Error("CMP-08 filed inside its own quarter accepted")
	}
	if l.PutQuarter(fy, 1, Quarter{PaidOn: "30/07/2025"}) == nil {
		t.Error("bad date accepted")
	}
	if l.PutQuarter(fy, 1, Quarter{RCCGST: 100}) == nil {
		t.Error("reverse-charge tax without a value accepted")
	}
	if l.PutYearMeta(fy, YearMeta{GSTR4FiledOn: "2026-03-31"}) == nil {
		t.Error("GSTR-4 filed before year end accepted")
	}
}

func TestSetBusiness(t *testing.T) {
	l := New()
	if l.SetBusiness(Business{Category: "wholesaler"}) == nil {
		t.Error("unknown category accepted")
	}
	if l.SetBusiness(Business{Category: Trader, GSTIN: "27AAPFU0939F1ZX"}) == nil {
		t.Error("bad GSTIN accepted")
	}
	l.Params.CMP08DueDay = 20
	if err := l.SetBusiness(Business{Category: Restaurant, SpecialState: true}); err != nil {
		t.Fatal(err)
	}
	if l.Params.RateBP != 500 || l.Params.Limit != 75*lakh || l.Params.CMP08DueDay != 20 {
		t.Errorf("category change: %+v", l.Params)
	}
}

func TestCapLevels(t *testing.T) {
	l := New() // ₹1.5 crore cap, warn at 80% and 90%
	fy := FY(2025)
	put := func(q int, amount string) {
		t.Helper()
		if err := l.PutQuarter(fy, q, Quarter{Taxable: rs(t, amount)}); err != nil {
			t.Fatal(err)
		}
	}
	put(1, "30,00,000")
	c := l.Cap(fy)
	if c.Level != CapOK || c.PctBP != 2000 || c.Projected != rs(t, "1,20,00,000") || c.ProjectedLevel != CapWatch {
		t.Errorf("Q1: %+v", c)
	}
	put(2, "50,00,000")
	if c = l.Cap(fy); c.ProjectedLevel != CapCrossed || len(c.Messages) != 1 || !strings.Contains(c.Messages[0], "pace") {
		t.Errorf("Q2 projection: %+v", c)
	}
	put(3, "40,00,000") // 1.2 crore = exactly 80%
	if c = l.Cap(fy); c.Level != CapWatch {
		t.Errorf("80%%: %s", c.Level)
	}
	_ = l.PutYearMeta(fy, YearMeta{Other: rs(t, "15,00,000")}) // 1.35 crore = 90%
	if c = l.Cap(fy); c.Level != CapNear || c.Headroom != rs(t, "15,00,000") {
		t.Errorf("90%%: %+v", c)
	}
	put(4, "15,00,000.01")
	c = l.Cap(fy)
	if c.Level != CapCrossed || c.CrossedIn != 4 || c.Headroom != 0 || !strings.Contains(c.Messages[0], "CMP-04") {
		t.Errorf("crossed: %+v", c)
	}
}

func TestCapPrecedingYear(t *testing.T) {
	l := New()
	fy := FY(2025)
	_ = l.PutYearMeta(fy, YearMeta{Preceding: rs(t, "1,50,00,000")})
	if !l.Cap(fy).EligibleByPrev {
		t.Error("exactly at the cap should still be eligible")
	}
	_ = l.PutYearMeta(fy, YearMeta{Preceding: rs(t, "1,50,00,000.01")})
	if c := l.Cap(fy); c.EligibleByPrev || len(c.Messages) == 0 {
		t.Errorf("over the cap last year: %+v", c)
	}
}

func TestGSTR4(t *testing.T) {
	l := New()
	fy := FY(2025)
	quarters := []Quarter{
		{Taxable: rs(t, "1000000"), PaidOn: "2025-07-18"},
		{Taxable: rs(t, "1200000"), PaidOn: "2025-10-28"}, // 10 days late
		{Taxable: rs(t, "900000"), Exempt: rs(t, "100000"), PaidOn: "2026-01-10"},
		{Taxable: rs(t, "1100000")}, // not filed
	}
	for i, q := range quarters {
		if err := l.PutQuarter(fy, i+1, q); err != nil {
			t.Fatal(err)
		}
	}
	g := l.GSTR4For(fy, day("2026-04-10"))
	if g.RateWise[0].Value != rs(t, "4200000") || g.RateWise[0].CGST != rs(t, "21000") || g.RateWise[0].RatePct != "1%" {
		t.Errorf("rate-wise %+v", g.RateWise[0])
	}
	if g.Total.OutwardValue != rs(t, "4300000") {
		t.Errorf("outward total %s", g.Total.OutwardValue.Indian())
	}
	// Q2: ₹6,000 a head, 10 days at 18% = ₹29.59 → ₹30.
	if g.Quarterly[1].Interest.CGST != rs(t, "30") {
		t.Errorf("Q2 interest %s", g.Quarterly[1].Interest.CGST.Indian())
	}
	if g.Balance.CGST != rs(t, "5500") || g.Status != StatusDue || len(g.Warnings) != 1 {
		t.Errorf("balance %s status %s warnings %v", g.Balance.CGST.Indian(), g.Status, g.Warnings)
	}
	_ = l.PutYearMeta(fy, YearMeta{GSTR4FiledOn: "2026-07-10"})
	g = l.GSTR4For(fy, day("2026-08-01"))
	if g.DaysLate != 10 || g.LateFee != rs(t, "500") || g.Status != StatusFiledLate {
		t.Errorf("late GSTR-4: %d days fee %s %s", g.DaysLate, g.LateFee.Indian(), g.Status)
	}
}

func TestLateFeeCaps(t *testing.T) {
	p := DefaultParams(Trader, false)
	if LateFee(0, false, p) != 0 || LateFee(100, false, p) != rs(t, "2000") || LateFee(10, true, p) != rs(t, "200") || LateFee(100, true, p) != rs(t, "500") {
		t.Error("late fee caps")
	}
}

func TestNilYearIsNilReturn(t *testing.T) {
	l := New()
	g := l.GSTR4For(FY(2024), day("2025-09-01"))
	if !g.Nil || g.Status != StatusOverdue || g.LateFee != rs(t, "500") {
		t.Errorf("nil year: nil=%v status=%s fee=%s", g.Nil, g.Status, g.LateFee.Indian())
	}
}

func TestReportAndNormalise(t *testing.T) {
	var l Ledger
	if err := json.Unmarshal([]byte(`{"business":{"category":"bogus"},"years":{"2025-26":null}}`), &l); err != nil {
		t.Fatal(err)
	}
	l.Normalise()
	if l.Business.Category != Trader || l.Params.RateBP != 100 || len(l.Years) != 0 {
		t.Errorf("normalise: %+v", l)
	}
	r := l.Report(FY(2025), day("2025-05-01"))
	if len(r.Quarters) != 4 || r.FY != "2025-26" || r.GSTR4.Status != StatusOpen {
		t.Errorf("report: %+v", r)
	}
}

func TestPct(t *testing.T) {
	for bp, want := range map[int]string{100: "1%", 500: "5%", 50: "0.5%", 600: "6%", 1800: "18%", 125: "1.25%"} {
		if got := pct(bp); got != want {
			t.Errorf("pct(%d) = %s", bp, got)
		}
	}
}
