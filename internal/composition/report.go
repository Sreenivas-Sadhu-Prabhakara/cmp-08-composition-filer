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

	// The four lines of the summary.
	Outward       Row   `json:"outwardSuppliesInclExempt"`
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

	out.Outward = Row{Value: in.Taxable + in.Exempt, Heads: Heads{CGST: RoundToRupee(out.CGSTExact), SGST: RoundToRupee(out.SGSTExact)}}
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
// turnover counts taxable and exempt supplies and turnover under other
// registrations on the same PAN; inward reverse-charge supplies are not
// turnover. Other-registration turnover is counted from the first quarter,
// which warns early rather than late.
func (l *Ledger) Cap(fy FY) CapStatus {
	p := l.Params
	y := l.Year(fy)
	out := CapStatus{Limit: p.Limit, Preceding: y.Preceding, Messages: []string{}}

	running := y.Other
	last := 0
	for i, q := range y.Quarters {
		running += q.Taxable + q.Exempt
		if q.Taxable+q.Exempt > 0 {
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
	due := fy.GSTR4Due(p.GSTR4DueMonth, p.GSTR4DueDay)
	out.Due = due.Format("2006-01-02")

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
