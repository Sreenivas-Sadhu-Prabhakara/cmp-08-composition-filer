package composition

import (
	"fmt"
	"strings"
	"time"
)

// Heads is an amount split across the tax heads a CMP-08 and GSTR-4 carry.
type Heads struct {
	IGST Paise `json:"igst"`
	CGST Paise `json:"cgst"`
	SGST Paise `json:"sgst"`
	Cess Paise `json:"cess"`
}

func (h Heads) Plus(o Heads) Heads {
	return Heads{h.IGST + o.IGST, h.CGST + o.CGST, h.SGST + o.SGST, h.Cess + o.Cess}
}

// Total is the sum of the four heads.
func (h Heads) Total() Paise { return h.IGST + h.CGST + h.SGST + h.Cess }

func (h Heads) rounded() Heads {
	return Heads{RoundToRupee(h.IGST), RoundToRupee(h.CGST), RoundToRupee(h.SGST), RoundToRupee(h.Cess)}
}

// Row is a value with the tax on it, one line of a return.
type Row struct {
	Value Paise `json:"value"`
	Heads
}

// Status of a filing on a given day.
const (
	StatusNotEntered = "not-entered" // nothing typed in for the quarter
	StatusOpen       = "open"        // the period has not ended yet
	StatusDue        = "due"         // ended, not filed, not yet late
	StatusOverdue    = "overdue"     // past the due date and not filed
	StatusFiled      = "filed"       // filed on time
	StatusFiledLate  = "filed-late"  // filed after the due date
)

// CMP08 is the quarterly statement-cum-challan, laid out as the form's
// summary of self-assessed liability, with the workings beside it.
type CMP08 struct {
	Form      string `json:"form"`
	GSTIN     string `json:"gstin"`
	LegalName string `json:"legalName"`
	FY        string `json:"financialYear"`
	Quarter   int    `json:"quarter"`
	Period    string `json:"period"`

	// Lines are the summary as the form has it on the day it is filed.
	Lines []FormLine `json:"lines"`
	// OldOutward is line 1 of the form before FormLinesFrom, absent after.
	OldOutward *Row `json:"outwardSuppliesInclExempt,omitempty"`

	// Outward is the dealer's own supplies: goods and services together,
	// without those on which an operator pays the tax.
	Outward       Row   `json:"-"`
	Services      Row   `json:"-"`
	ECO           Paise `json:"-"`
	ReverseCharge Row   `json:"inwardReverseChargeInclImportOfServices"`
	TaxPayable    Row   `json:"taxPayable"`
	Interest      Heads `json:"interestPayable"`
	TotalToPay    Paise `json:"totalToPay"`

	// Workings.
	Base      Paise  `json:"taxBase"`
	RatePct   string `json:"compositionRate"`
	CGSTExact Paise  `json:"cgstBeforeRounding"`
	SGSTExact Paise  `json:"sgstBeforeRounding"`

	Due      string   `json:"dueDate"`
	PaidOn   string   `json:"paidOn"`
	DaysLate int      `json:"daysLate"`
	Status   string   `json:"status"`
	Notes    []string `json:"notes"`
}

// pct renders basis points as a percentage: 100 → "1%", 50 → "0.5%".
func pct(bp int) string {
	s := fmt.Sprintf("%d.%02d", bp/100, bp%100)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s + "%"
}

// headTax is the composition tax on base for one of the two equal heads.
func headTax(base Paise, rateBP int) Paise {
	return Paise(divRound(int64(base)*int64(rateBP), 20000))
}

// Interest is simple interest at rateBP a year on amount for days, the way
// section 50 of the CGST Act charges it on tax paid late, rounded per s. 170.
func Interest(amount Paise, rateBP, days int) Paise {
	if amount <= 0 || days <= 0 || rateBP <= 0 {
		return 0
	}
	return RoundToRupee(Paise(divRound(int64(amount)*int64(rateBP)*int64(days), 10000*365)))
}

// FormLine is one line of the liability summary: Table 3 of CMP-08 and
// Table 5 of GSTR-4, which have the same lines.
type FormLine struct {
	No    string `json:"line"`
	Label string `json:"description"`
	Value *Paise `json:"value,omitempty"`
	Heads
}

// newLines says whether a form filed on filedOn has the lines in force from
// FormLinesFrom. A form not filed yet counts as filed on asOf, or on the first
// day it can be if that is later.
func newLines(filedOn string, periodEnd, asOf time.Time) bool {
	day, _ := ParseDate(filedOn)
	if day.IsZero() {
		day = asOf
		if !day.After(periodEnd) {
			day = periodEnd.AddDate(0, 0, 1)
		}
	}
	return !day.Before(FormLinesFrom)
}

// formLines lays the summary out. outward includes services; eco does not
// belong to either.
func formLines(isNew bool, outward, services Row, eco Paise, reverse, payable Row, interest, paid Heads) []FormLine {
	line := func(no, label string, r Row) FormLine { return FormLine{no, label, &r.Value, r.Heads} }
	out := []FormLine{line("1", "Outward supplies, including exempt", outward)}
	sum := "Tax payable (1 + 2)"
	if isNew {
		// Rounded on the whole first, so the lines add up to the tax payable.
		goods := Row{outward.Value - services.Value, Heads{CGST: outward.CGST - services.CGST, SGST: outward.SGST - services.SGST}}
		out = []FormLine{
			line("1", "Outward supplies of goods, including exempt", goods),
			line("1(a)", "Outward supplies of services, including exempt, other than those in 1(b)", services),
			line("1(b)", "Services through an e-commerce operator that pays the tax under section 9(5)", Row{Value: eco}),
		}
		sum = "Tax payable (1 + 1(a) + 2)"
	}
	out = append(out,
		line("2", "Inward supplies under reverse charge, incl. import of services", reverse),
		line("3", sum, payable),
		FormLine{No: "4", Label: "Interest payable (s. 50)", Heads: interest})
	if isNew {
		out = append(out, FormLine{No: "5", Label: "Tax and interest paid", Heads: paid})
	}
	return out
}

const newLinesNote = "These are the lines in force from 1 November 2026 (Notification 05/2026-Central Tax). It does not say which period is the first to use them: check the lines shown on the portal."

// oldECONote explains what happened to eco on a form that had no line for it.
func oldECONote(eco Paise) string {
	return fmt.Sprintf("%s of sales on which an operator pays the GST is left out of line 1 of the CMP-08 and of the tax, because the form had no line for it before 1 November 2026. That is this tool's reading, not an official instruction. It counts towards your turnover. If you filed with these sales on line 1, you paid more tax than shown here: ask a tax adviser about the difference.", eco.Indian())
}

// CMP08For computes quarter q of the year as it stands on asOf.
func (l *Ledger) CMP08For(fy FY, q int, asOf time.Time) CMP08 {
	p := l.Params
	in := l.Year(fy).Quarters[q-1]
	out := CMP08{
		Form:      "GST CMP-08",
		GSTIN:     l.Business.GSTIN,
		LegalName: l.Business.Name,
		FY:        fy.String(),
		Quarter:   q,
		Period:    QuarterLabel(q) + " " + fy.String(),
		RatePct:   pct(p.RateBP),
		PaidOn:    in.PaidOn,
		Notes:     []string{},
	}
	due := fy.CMP08Due(q, p.CMP08DueDay)
	out.Due = due.Format("2006-01-02")

	out.Base = in.Taxable
	if p.IncludeExempt {
		out.Base += in.Exempt
	} else if in.Exempt > 0 {
		out.Notes = append(out.Notes, "Exempt supplies are reported in the value but are outside the tax base for this category (rule 7 taxes a trader on taxable supplies only).")
	}
	out.CGSTExact = headTax(out.Base, p.RateBP)
	out.SGSTExact = out.CGSTExact

	out.Outward = Row{Value: in.Own(), Heads: Heads{CGST: RoundToRupee(out.CGSTExact), SGST: RoundToRupee(out.SGSTExact)}}
	svcTaxable, svcExempt := in.split(l.Business.Category)
	svcBase := svcTaxable
	if p.IncludeExempt {
		svcBase += svcExempt
	}
	svcTax := RoundToRupee(headTax(svcBase, p.RateBP))
	out.Services = Row{Value: svcTaxable + svcExempt, Heads: Heads{CGST: svcTax, SGST: svcTax}}
	out.ECO = deref(in.ECOServices)
	out.ReverseCharge = Row{Value: in.RCValue, Heads: Heads{in.RCIGST, in.RCCGST, in.RCSGST, in.RCCess}.rounded()}
	out.TaxPayable = Row{Value: out.Outward.Value + out.ReverseCharge.Value, Heads: out.Outward.Heads.Plus(out.ReverseCharge.Heads)}

	paid, _ := ParseDate(in.PaidOn)
	switch {
	case !paid.IsZero():
		out.DaysLate = DaysLate(due, paid)
		out.Status = StatusFiled
		if out.DaysLate > 0 {
			out.Status = StatusFiledLate
		}
	case !asOf.After(fy.QuarterEnd(q)):
		out.Status = StatusOpen
	case asOf.After(due):
		out.DaysLate = DaysLate(due, asOf)
		out.Status = StatusOverdue
		out.Notes = append(out.Notes, fmt.Sprintf("Overdue: interest shown is to %s, and grows each day until paid.", asOf.Format("2 Jan 2006")))
	default:
		out.Status = StatusDue
	}
	if in.Empty() && paid.IsZero() {
		out.Notes = append(out.Notes, "Nothing entered for this quarter. A CMP-08 is still due if you had no sales: file it as nil.")
		if out.Status != StatusOpen {
			out.Status = StatusNotEntered
		}
	}

	t := out.TaxPayable.Heads
	out.Interest = Heads{
		IGST: Interest(t.IGST, p.InterestBP, out.DaysLate),
		CGST: Interest(t.CGST, p.InterestBP, out.DaysLate),
		SGST: Interest(t.SGST, p.InterestBP, out.DaysLate),
		Cess: Interest(t.Cess, p.InterestBP, out.DaysLate),
	}
	out.TotalToPay = t.Total() + out.Interest.Total()

	isNew := newLines(in.PaidOn, fy.QuarterEnd(q), asOf)
	var done Heads
	if !paid.IsZero() {
		done = t.Plus(out.Interest)
	}
	out.Lines = formLines(isNew, out.Outward, out.Services, out.ECO, out.ReverseCharge, out.TaxPayable, out.Interest, done)
	if isNew {
		out.Notes = append(out.Notes, newLinesNote)
		if which := in.unsaid(); which != "" {
			out.Notes = append(out.Notes, "You have not said how much of "+which+" was services. All of it is shown as "+assumedLine(l.Business.Category)+".")
		}
	} else {
		out.OldOutward = &out.Outward
		if out.ECO > 0 {
			out.Notes = append(out.Notes, oldECONote(out.ECO))
		}
	}
	if (l.Business.Category == Trader || l.Business.Category == Manufacturer) && out.ECO > 0 {
		out.Notes = append(out.Notes, fmt.Sprintf("No composition tax is charged on the %s of app sales. That is right for services only. If any of it was goods sold through an app or marketplace, you owe the tax on them: enter them under taxable sales.", out.ECO.Indian()))
	}
	if l.Business.Category == Restaurant && in.Own() > 0 && in.ECOServices == nil && !fy.QuarterEnd(q).Before(RestaurantECOFrom) {
		out.Notes = append(out.Notes, "If these sales include orders through a food app that pays the GST itself, the tax shown is too high. Take them out of the sales and enter them under app sales; enter 0 if there were none.")
	}
	return out
}

// Cap levels.
const (
	CapOK      = "ok"
	CapWatch   = "watch"
	CapNear    = "near"
	CapCrossed = "crossed"
)

// CapStatus is how close the year's aggregate turnover is to the scheme's cap.
type CapStatus struct {
	Limit      Paise `json:"limit"`
	YearToDate Paise `json:"yearToDate"`
	Headroom   Paise `json:"headroom"`
	// PctBP is the year-to-date as a share of the cap, in basis points.
	PctBP int    `json:"pctBP"`
	Level string `json:"level"`
	// CrossedIn is the first quarter (1–4) in which the running total went
	// over the cap, 0 if it has not.
	CrossedIn int `json:"crossedIn"`
	// Projected is the year's turnover if the rest of the year runs at the
	// pace of the quarters entered so far; 0 with nothing entered.
	Projected      Paise    `json:"projected"`
	ProjectedLevel string   `json:"projectedLevel"`
	Preceding      Paise    `json:"preceding"`
	EligibleByPrev bool     `json:"eligibleByPreceding"`
	Messages       []string `json:"messages"`
}

func capLevel(amount, limit Paise, p Params) string {
	switch {
	case amount > limit:
		return CapCrossed
	case int64(amount)*100 >= int64(limit)*int64(p.NearPct):
		return CapNear
	case int64(amount)*100 >= int64(limit)*int64(p.WatchPct):
		return CapWatch
	}
	return CapOK
}

// Cap works out the year's position against the turnover cap. Aggregate
// turnover counts taxable and exempt supplies, services on which an operator
// pays the tax, and turnover under other registrations on the same PAN; inward reverse-charge supplies are not
// turnover. Other-registration turnover is counted from the first quarter,
// which warns early rather than late.
func (l *Ledger) Cap(fy FY) CapStatus {
	p := l.Params
	y := l.Year(fy)
	out := CapStatus{Limit: p.Limit, Preceding: y.Preceding, Messages: []string{}}

	running := y.Other
	last := 0
	for i, q := range y.Quarters {
		running += q.Turnover()
		if q.Turnover() > 0 {
			last = i + 1
		}
		if out.CrossedIn == 0 && running > p.Limit {
			out.CrossedIn = i + 1
		}
	}
	out.YearToDate = running
	out.Headroom = max(p.Limit-running, 0)
	out.PctBP = int(divRound(int64(running)*10000, int64(p.Limit)))
	out.Level = capLevel(running, p.Limit, p)
	if last > 0 {
		out.Projected = Paise(divRound(int64(running)*4, int64(last)))
		out.ProjectedLevel = capLevel(out.Projected, p.Limit, p)
	}
	out.EligibleByPrev = y.Preceding <= p.Limit

	if !out.EligibleByPrev {
		out.Messages = append(out.Messages, fmt.Sprintf(
			"Last year's aggregate turnover of %s is over the %s cap: the composition scheme is not open to you for %s (CGST Act s. 10(1)).",
			y.Preceding.Indian(), p.Limit.Indian(), fy))
	}
	switch out.Level {
	case CapCrossed:
		out.Messages = append(out.Messages, fmt.Sprintf(
			"Aggregate turnover passed the %s cap during %s. The composition option lapses from the day it was crossed (CGST Act s. 10(3)): "+
				"from then on you charge tax at normal rates and issue tax invoices, and you intimate the change on GST CMP-04 within 7 days (CGST Rules r. 6(2)) — check current rules. "+
				"This tool's figures for that quarter assume composition throughout, so supplies after the crossing need re-working.",
			p.Limit.Indian(), QuarterLabel(out.CrossedIn)))
	case CapNear:
		out.Messages = append(out.Messages, fmt.Sprintf("Within %d%% of the cap: only %s of turnover is left this year before the scheme lapses.", 100-p.NearPct, out.Headroom.Indian()))
	case CapWatch:
		out.Messages = append(out.Messages, fmt.Sprintf("Past %d%% of the cap: %s of headroom left this year.", p.WatchPct, out.Headroom.Indian()))
	}
	if out.Level != CapCrossed && last > 0 && last < 4 && out.ProjectedLevel == CapCrossed {
		out.Messages = append(out.Messages, fmt.Sprintf(
			"At the pace so far the year would close near %s, over the cap. Plan for it before it happens.", out.Projected.Indian()))
	}
	return out
}

// GSTR4 is the annual return, with each section filled from the year's
// CMP-08s, and the late fee if it went in late.
type GSTR4 struct {
	Form      string `json:"form"`
	GSTIN     string `json:"gstin"`
	LegalName string `json:"legalName"`
	FY        string `json:"financialYear"`
	Category  string `json:"category"`

	// Summary of self-assessed liability as per CMP-08, quarter by quarter.
	Quarterly []QuarterSummary `json:"selfAssessedLiabilityAsPerCMP08"`
	Total     QuarterSummary   `json:"selfAssessedLiabilityTotal"`
	// Lines are Table 5 as it stands from FormLinesFrom, absent before.
	Lines []FormLine `json:"table5Lines,omitempty"`

	// Tax-rate-wise outward supplies for the year.
	RateWise []RateRow `json:"rateWiseOutwardSupplies"`
	// Inward supplies attracting reverse charge, totalled. Rate-wise detail
	// of these lives in the purchase register; the tool only has totals.
	ReverseCharge Row `json:"inwardReverseChargeTotal"`

	// Tax and interest payable for the year, what was paid through the
	// CMP-08s marked paid, and what is still to pay.
	Payable Heads `json:"taxAndInterestPayable"`
	Paid    Heads `json:"paidThroughCMP08"`
	Balance Heads `json:"balanceToPay"`

	Due      string   `json:"dueDate"`
	FiledOn  string   `json:"filedOn"`
	DaysLate int      `json:"daysLate"`
	Nil      bool     `json:"nilReturn"`
	LateFee  Paise    `json:"lateFee"`
	Status   string   `json:"status"`
	Warnings []string `json:"warnings"`
}

// QuarterSummary is one quarter's line in the GSTR-4 liability summary.
type QuarterSummary struct {
	Period       string `json:"period"`
	OutwardValue Paise  `json:"outwardValueInclExempt"`
	RCValue      Paise  `json:"inwardReverseChargeValue"`
	Tax          Heads  `json:"taxPaid"`
	Interest     Heads  `json:"interestPaid"`
}

// RateRow is one line of the rate-wise outward supplies.
type RateRow struct {
	RatePct string `json:"rate"`
	Value   Paise  `json:"taxableValue"`
	CGST    Paise  `json:"cgst"`
	SGST    Paise  `json:"sgst"`
}

// GSTR4For computes the year's annual return as it stands on asOf.
func (l *Ledger) GSTR4For(fy FY, asOf time.Time) GSTR4 {
	p := l.Params
	y := l.Year(fy)
	out := GSTR4{
		Form:      "GSTR-4 (annual return for composition taxpayers)",
		GSTIN:     l.Business.GSTIN,
		LegalName: l.Business.Name,
		FY:        fy.String(),
		Category:  string(l.Business.Category),
		FiledOn:   y.GSTR4FiledOn,
		Quarterly: []QuarterSummary{},
		Warnings:  []string{},
	}
	due := fy.GSTR4Due(p)
	out.Due = due.Format("2006-01-02")

	var outward, services Row
	var eco, oldECO Paise
	var unsaid []string
	rate := RateRow{RatePct: pct(p.RateBP)}
	out.Total.Period = "Total " + fy.String()
	for q := 1; q <= 4; q++ {
		c := l.CMP08For(fy, q, asOf)
		qs := QuarterSummary{
			Period:       c.Period,
			OutwardValue: c.Outward.Value,
			RCValue:      c.ReverseCharge.Value,
			Tax:          c.TaxPayable.Heads,
			Interest:     c.Interest,
		}
		out.Quarterly = append(out.Quarterly, qs)
		out.Total.OutwardValue += qs.OutwardValue
		out.Total.RCValue += qs.RCValue
		out.Total.Tax = out.Total.Tax.Plus(qs.Tax)
		out.Total.Interest = out.Total.Interest.Plus(qs.Interest)

		outward = Row{outward.Value + c.Outward.Value, outward.Heads.Plus(c.Outward.Heads)}
		services = Row{services.Value + c.Services.Value, services.Heads.Plus(c.Services.Heads)}
		eco += c.ECO
		if c.OldOutward != nil {
			oldECO += c.ECO
		}
		if y.Quarters[q-1].unsaid() != "" {
			unsaid = append(unsaid, QuarterLabel(q))
		}
		rate.Value += c.Base
		rate.CGST += c.Outward.CGST
		rate.SGST += c.Outward.SGST
		out.ReverseCharge.Value += c.ReverseCharge.Value
		out.ReverseCharge.Heads = out.ReverseCharge.Heads.Plus(c.ReverseCharge.Heads)

		owed := c.TaxPayable.Heads.Plus(c.Interest)
		out.Payable = out.Payable.Plus(owed)
		switch c.Status {
		case StatusFiled, StatusFiledLate:
			out.Paid = out.Paid.Plus(owed)
		case StatusOverdue, StatusDue, StatusNotEntered:
			out.Warnings = append(out.Warnings, fmt.Sprintf("CMP-08 for %s is not marked filed — file it before GSTR-4.", c.Period))
		case StatusOpen:
			out.Warnings = append(out.Warnings, fmt.Sprintf("%s has not ended yet; these figures are incomplete.", c.Period))
		}
	}
	out.RateWise = []RateRow{rate}
	if newLines(y.GSTR4FiledOn, fy.End(), asOf) {
		payable := Row{outward.Value + out.ReverseCharge.Value, out.Total.Tax}
		out.Lines = formLines(true, outward, services, eco, out.ReverseCharge, payable, out.Total.Interest, out.Paid)
		out.Warnings = append(out.Warnings, newLinesNote)
		if len(unsaid) > 0 {
			out.Warnings = append(out.Warnings, "You have not said how much of the sales in "+strings.Join(unsaid, ", ")+" was services. Table 5 shows that part as "+assumedLine(l.Business.Category)+". Enter the services in those quarters.")
		}
	}
	if oldECO > 0 {
		out.Warnings = append(out.Warnings, oldECONote(oldECO))
	}
	if rule := fy.GSTR4Due(DefaultParams(l.Business.Category, false)); !due.Equal(rule) {
		out.Warnings = append(out.Warnings, fmt.Sprintf("The due date %s comes from your own setting under Rates and dates. The rule for this year is %s, unless it was extended.", due.Format("2 January 2006"), rule.Format("2 January 2006")))
	} else if fy <= LastOldGSTR4Year {
		out.Warnings = append(out.Warnings, "GSTR-4 for years up to "+LastOldGSTR4Year.String()+" was due on 30 April. This tool used 30 June for them until December 2026, so its late fee could be too low. If the date was extended for this year, change it under Rates and dates.")
	}
	out.Balance = Heads{
		out.Payable.IGST - out.Paid.IGST, out.Payable.CGST - out.Paid.CGST,
		out.Payable.SGST - out.Paid.SGST, out.Payable.Cess - out.Paid.Cess,
	}
	out.Nil = out.Total.Tax.Total() == 0

	if cap := l.Cap(fy); cap.Level == CapCrossed {
		out.Warnings = append(out.Warnings, "Turnover crossed the cap this year; the part of the year after the crossing is not a composition period and GSTR-4 covers only the composition period — check current rules.")
	}

	filed, _ := ParseDate(y.GSTR4FiledOn)
	switch {
	case !filed.IsZero():
		out.DaysLate = DaysLate(due, filed)
		out.Status = StatusFiled
		if out.DaysLate > 0 {
			out.Status = StatusFiledLate
		}
	case !asOf.After(fy.End()):
		out.Status = StatusOpen
	case asOf.After(due):
		out.DaysLate = DaysLate(due, asOf)
		out.Status = StatusOverdue
		if asOf.After(due.AddDate(ReturnBarYears, 0, 0)) {
			out.Warnings = append(out.Warnings, "This return was due more than three years ago, so the portal no longer accepts it (GSTN advisory, 29 October 2025). Ask your GST officer whether it can be opened again.")
		}
	default:
		out.Status = StatusDue
	}
	out.LateFee = LateFee(out.DaysLate, out.Nil, p)
	return out
}

// LateFee for a GSTR-4 filed days late: a fee per day up to a cap, with lower
// figures for a nil return.
func LateFee(days int, isNil bool, p Params) Paise {
	if days <= 0 {
		return 0
	}
	perDay, ceiling := p.LateFeePerDay, p.LateFeeCap
	if isNil {
		perDay, ceiling = p.LateFeePerDayNil, p.LateFeeCapNil
	}
	return min(perDay*Paise(days), ceiling)
}

// YearReport is everything the interface shows for one year.
type YearReport struct {
	FY       string    `json:"financialYear"`
	AsOf     string    `json:"asOf"`
	Input    Year      `json:"input"`
	Quarters []CMP08   `json:"quarters"`
	Cap      CapStatus `json:"cap"`
	GSTR4    GSTR4     `json:"gstr4"`
}

// Report computes the whole year on asOf.
func (l *Ledger) Report(fy FY, asOf time.Time) YearReport {
	out := YearReport{FY: fy.String(), AsOf: asOf.Format("2006-01-02"), Input: l.Year(fy), Cap: l.Cap(fy)}
	for q := 1; q <= 4; q++ {
		out.Quarters = append(out.Quarters, l.CMP08For(fy, q, asOf))
	}
	out.GSTR4 = l.GSTR4For(fy, asOf)
	return out
}
