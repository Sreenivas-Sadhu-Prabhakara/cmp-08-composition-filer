package composition

import (
	"errors"
	"fmt"
	"strings"
)

// Business is who is filing.
type Business struct {
	Name     string   `json:"name"`
	GSTIN    string   `json:"gstin"`
	Category Category `json:"category"`
	// SpecialState marks a business in one of the special category States
	// where the goods cap is lower.
	SpecialState bool `json:"specialState"`
}

// Quarter is what the owner enters for one quarter. Every figure is the
// quarter's total, from the sales and purchase registers.
type Quarter struct {
	// Taxable is the value of taxable outward supplies in the State, without
	// ECOServices.
	Taxable Paise `json:"taxable"`
	// Exempt is the value of exempt outward supplies — loose grain, fresh
	// vegetables, milk and the like for a kirana.
	Exempt Paise `json:"exempt"`
	// ServicesTaxable and ServicesExempt are how much of Taxable and of Exempt
	// was services. CMP-08 has had a line for them since FormLinesFrom. nil
	// means the owner has not said, and the category decides (see split).
	ServicesTaxable *Paise `json:"servicesTaxable,omitempty"`
	ServicesExempt  *Paise `json:"servicesExempt,omitempty"`
	// ECOServices is services sold through an e-commerce operator that pays
	// the GST itself (CGST Act s. 9(5)), such as restaurant orders through a
	// food app. No composition tax, but part of aggregate turnover. nil means
	// the owner has not said.
	ECOServices *Paise `json:"ecoServices,omitempty"`
	// RCValue is the value of inward supplies on which the dealer pays tax
	// under reverse charge, including import of services. The tax on these
	// is at the normal rate for each supply, so the owner enters it.
	RCValue Paise `json:"rcValue"`
	RCIGST  Paise `json:"rcIgst"`
	RCCGST  Paise `json:"rcCgst"`
	RCSGST  Paise `json:"rcSgst"`
	RCCess  Paise `json:"rcCess"`
	// PaidOn is the day the CMP-08 was filed and its tax paid, YYYY-MM-DD.
	PaidOn string `json:"paidOn"`
}

// Empty is true when nothing has been entered for the quarter.
func (q Quarter) Empty() bool {
	return q == Quarter{}
}

func deref(p *Paise) Paise {
	if p == nil {
		return 0
	}
	return *p
}

// Own is the outward supplies the dealer pays the composition tax on or
// reports as exempt.
func (q Quarter) Own() Paise { return q.Taxable + q.Exempt }

// Turnover is what the quarter adds to aggregate turnover.
func (q Quarter) Turnover() Paise { return q.Own() + deref(q.ECOServices) }

// split gives the services part of the taxable and exempt sales. Where the
// owner has not said, a restaurant or a service provider is taken to sell
// services, and a trader or manufacturer goods.
func (q Quarter) split(c Category) (taxable, exempt Paise) {
	if c == Restaurant || c == Services {
		taxable, exempt = q.Taxable, q.Exempt
	}
	if q.ServicesTaxable != nil {
		taxable = *q.ServicesTaxable
	}
	if q.ServicesExempt != nil {
		exempt = *q.ServicesExempt
	}
	return taxable, exempt
}

// unsaid names the sales whose services part the owner has not given.
func (q Quarter) unsaid() string {
	taxable := q.Taxable > 0 && q.ServicesTaxable == nil
	exempt := q.Exempt > 0 && q.ServicesExempt == nil
	switch {
	case taxable && (exempt || q.Exempt == 0):
		return "these sales"
	case taxable:
		return "the taxable sales"
	case exempt:
		return "the exempt sales"
	}
	return ""
}

// assumedLine is where split puts sales the owner has said nothing about.
func assumedLine(c Category) string {
	if c == Restaurant || c == Services {
		return "services, on line 1(a)"
	}
	return "goods, on line 1"
}

// Year is one financial year of filings.
type Year struct {
	Quarters [4]Quarter `json:"quarters"`
	// Preceding is the aggregate turnover of the financial year before —
	// the figure that decides whether the scheme can be used this year.
	Preceding Paise `json:"preceding"`
	// Other is turnover this year under other GST registrations on the same
	// PAN, which counts towards the cap.
	Other Paise `json:"other"`
	// GSTR4FiledOn is the day the annual return was filed, YYYY-MM-DD.
	GSTR4FiledOn string `json:"gstr4FiledOn"`
}

// Ledger is everything the tool stores.
type Ledger struct {
	Business Business         `json:"business"`
	Params   Params           `json:"params"`
	Years    map[string]*Year `json:"years"`
}

// New starts an empty ledger for a trader, the commonest case.
func New() *Ledger {
	l := &Ledger{Business: Business{Category: Trader}, Years: map[string]*Year{}}
	l.Normalise()
	return l
}

// Normalise fills anything a hand-edited or older data file left out.
func (l *Ledger) Normalise() {
	if _, err := ParseCategory(string(l.Business.Category)); err != nil {
		l.Business.Category = Trader
	}
	if l.Params.GSTR4OldDueMonth == 0 {
		// Saved before the tool kept a date for the older years. Someone who
		// had moved the one date then keeps it for those years.
		l.Params.GSTR4OldDueMonth, l.Params.GSTR4OldDueDay = 4, 30
		if p := l.Params; p.GSTR4DueMonth != 6 || p.GSTR4DueDay != 30 {
			l.Params.GSTR4OldDueMonth, l.Params.GSTR4OldDueDay = p.GSTR4DueMonth, p.GSTR4DueDay
		}
	}
	if l.Params.Validate() != nil {
		l.Params = DefaultParams(l.Business.Category, l.Business.SpecialState)
	}
	if l.Years == nil {
		l.Years = map[string]*Year{}
	}
	for k, y := range l.Years {
		if y == nil {
			delete(l.Years, k)
		}
	}
}

// SetBusiness validates and stores the business. A change of category or of
// special-State status resets the rates and cap to that category's defaults,
// since the old ones would be wrong; due dates and fees are kept.
func (l *Ledger) SetBusiness(b Business) error {
	b.Name = strings.TrimSpace(b.Name)
	if _, err := ParseCategory(string(b.Category)); err != nil {
		return err
	}
	if strings.TrimSpace(b.GSTIN) != "" {
		g, err := ValidateGSTIN(b.GSTIN)
		if err != nil {
			return err
		}
		b.GSTIN = g
	} else {
		b.GSTIN = ""
	}
	if b.Category != l.Business.Category || b.SpecialState != l.Business.SpecialState {
		d := DefaultParams(b.Category, b.SpecialState)
		l.Params.RateBP, l.Params.IncludeExempt, l.Params.Limit = d.RateBP, d.IncludeExempt, d.Limit
	}
	l.Business = b
	return nil
}

// SetParams validates and stores the figures.
func (l *Ledger) SetParams(p Params) error {
	if err := p.Validate(); err != nil {
		return err
	}
	l.Params = p
	return nil
}

// year returns the year, creating it if asked.
func (l *Ledger) year(fy FY, create bool) *Year {
	y := l.Years[fy.String()]
	if y == nil && create {
		y = &Year{}
		l.Years[fy.String()] = y
	}
	return y
}

// Year returns a copy of the year, empty if nothing is recorded.
func (l *Ledger) Year(fy FY) Year {
	if y := l.year(fy, false); y != nil {
		return *y
	}
	return Year{}
}

// PutQuarter stores quarter q (1–4) of the year.
func (l *Ledger) PutQuarter(fy FY, q int, in Quarter) error {
	if q < 1 || q > 4 {
		return fmt.Errorf("quarter %d does not exist: use 1 to 4", q)
	}
	paid, err := ParseDate(in.PaidOn)
	if err != nil {
		return err
	}
	if !paid.IsZero() && !paid.After(fy.QuarterEnd(q)) {
		return fmt.Errorf("a CMP-08 for %s %s cannot be filed on %s, before the quarter has ended",
			QuarterLabel(q), fy, in.PaidOn)
	}
	if in.RCValue == 0 && (in.RCIGST|in.RCCGST|in.RCSGST|in.RCCess) != 0 {
		return errors.New("reverse-charge tax was entered without the value of the supplies it is on")
	}
	if deref(in.ServicesTaxable) > in.Taxable || deref(in.ServicesExempt) > in.Exempt {
		return errors.New("the services part cannot be more than the sales it is part of")
	}
	if deref(in.ECOServices) > 0 && l.Business.Category == Restaurant && fy.QuarterEnd(q).Before(RestaurantECOFrom) {
		return fmt.Errorf("before %s the restaurant itself paid the tax on orders through an app: enter them as taxable sales",
			RestaurantECOFrom.Format("2 January 2006"))
	}
	l.year(fy, true).Quarters[q-1] = in
	return nil
}

// YearMeta is the part of a year that is not a quarter.
type YearMeta struct {
	Preceding    Paise  `json:"preceding"`
	Other        Paise  `json:"other"`
	GSTR4FiledOn string `json:"gstr4FiledOn"`
}

// PutYearMeta stores the year's turnover facts and the GSTR-4 filing date.
func (l *Ledger) PutYearMeta(fy FY, m YearMeta) error {
	filed, err := ParseDate(m.GSTR4FiledOn)
	if err != nil {
		return err
	}
	if !filed.IsZero() && !filed.After(fy.End()) {
		return fmt.Errorf("GSTR-4 for %s cannot be filed on %s, before the year has ended", fy, m.GSTR4FiledOn)
	}
	y := l.year(fy, true)
	y.Preceding, y.Other, y.GSTR4FiledOn = m.Preceding, m.Other, m.GSTR4FiledOn
	return nil
}
