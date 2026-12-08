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
	// Taxable is the value of taxable outward supplies in the State.
	Taxable Paise `json:"taxable"`
	// Exempt is the value of exempt outward supplies — loose grain, fresh
	// vegetables, milk and the like for a kirana.
	Exempt Paise `json:"exempt"`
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
