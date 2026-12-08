package composition

import (
	"errors"
	"fmt"
	"time"
)

// Category is the kind of composition dealer. The rate, the tax base and the
// turnover cap all follow from it.
type Category string

const (
	Trader       Category = "trader"
	Manufacturer Category = "manufacturer"
	Restaurant   Category = "restaurant"
	Services     Category = "services"
)

// CategoryInfo describes a category for the interface and the explainer.
type CategoryInfo struct {
	Code  Category `json:"code"`
	Label string   `json:"label"`
	Basis string   `json:"basis"`
}

// Categories lists the four composition categories in the order a retailer is
// most likely to want them.
func Categories() []CategoryInfo {
	return []CategoryInfo{
		{Trader, "Trader — kirana, retail shop, reseller of goods (1%)", "CGST Act 2017 s. 10(1)(c); CGST Rules 2017 r. 7"},
		{Manufacturer, "Manufacturer of goods (1%)", "CGST Act 2017 s. 10(1)(a); CGST Rules 2017 r. 7"},
		{Restaurant, "Restaurant / food service (5%)", "CGST Act 2017 s. 10(1)(b); CGST Rules 2017 r. 7"},
		{Services, "Service provider under the s. 10(2A) option (6%)", "CGST Act 2017 s. 10(2A); Notification 2/2019-Central Tax (Rate)"},
	}
}

// ParseCategory accepts one of the four codes.
func ParseCategory(raw string) (Category, error) {
	for _, c := range Categories() {
		if string(c.Code) == raw {
			return c.Code, nil
		}
	}
	return "", fmt.Errorf("%q is not a composition category: use trader, manufacturer, restaurant or services", raw)
}

// Params are every number the tool's arithmetic uses. Each one is editable in
// the interface, because rates, caps and due dates move by notification.
type Params struct {
	// RateBP is the total composition rate in basis points (100 = 1%),
	// split equally between central tax and state/UT tax.
	RateBP int `json:"rateBP"`
	// IncludeExempt is whether exempt supplies are part of the tax base.
	// Rule 7 taxes a trader on taxable supplies only, and a manufacturer or
	// restaurant on the whole turnover in the State.
	IncludeExempt bool `json:"includeExempt"`
	// Limit is the aggregate-turnover cap for the scheme.
	Limit Paise `json:"limit"`
	// WatchPct and NearPct are the share of the cap at which the tool starts
	// warning. A convention of this tool, not of the law.
	WatchPct int `json:"watchPct"`
	NearPct  int `json:"nearPct"`
	// CMP08DueDay is the day of the month after the quarter by which CMP-08
	// is filed and the tax paid.
	CMP08DueDay int `json:"cmp08DueDay"`
	// GSTR4DueMonth and GSTR4DueDay are the date after the financial year by
	// which GSTR-4 is filed.
	GSTR4DueMonth int `json:"gstr4DueMonth"`
	GSTR4DueDay   int `json:"gstr4DueDay"`
	// InterestBP is the yearly interest rate on tax paid late, in basis points.
	InterestBP int `json:"interestBP"`
	// Late fee for a GSTR-4 filed late: per day, and the most it can reach,
	// each for a return with tax and for a nil return. Totals across CGST
	// and SGST.
	LateFeePerDay    Paise `json:"lateFeePerDay"`
	LateFeePerDayNil Paise `json:"lateFeePerDayNil"`
	LateFeeCap       Paise `json:"lateFeeCap"`
	LateFeeCapNil    Paise `json:"lateFeeCapNil"`
}

const (
	lakh  Paise = 1_00_000 * 100
	crore Paise = 100 * lakh
)

// DefaultParams returns the starting figures for a category. specialState
// selects the lower goods cap that applies in certain special category States.
func DefaultParams(c Category, specialState bool) Params {
	p := Params{
		RateBP:           100,
		Limit:            150 * lakh,
		WatchPct:         80,
		NearPct:          90,
		CMP08DueDay:      18,
		GSTR4DueMonth:    6,
		GSTR4DueDay:      30,
		InterestBP:       1800,
		LateFeePerDay:    50 * 100,
		LateFeePerDayNil: 20 * 100,
		LateFeeCap:       2000 * 100,
		LateFeeCapNil:    500 * 100,
	}
	switch c {
	case Manufacturer:
		p.IncludeExempt = true
	case Restaurant:
		p.RateBP = 500
		p.IncludeExempt = true
	case Services:
		p.RateBP = 600
		p.Limit = 50 * lakh
	}
	if specialState && c != Services {
		p.Limit = 75 * lakh
	}
	return p
}

// Validate refuses figures that would make the arithmetic meaningless, such
// as a rate typed as 100 when 1 was meant.
func (p Params) Validate() error {
	switch {
	case p.RateBP <= 0 || p.RateBP > 2800:
		return fmt.Errorf("a rate of %d basis points is outside 0.01%%–28%%", p.RateBP)
	case p.RateBP%2 != 0:
		return errors.New("the rate is split equally between central and state tax, so it must be an even number of basis points")
	case p.Limit <= 0:
		return errors.New("the turnover cap must be above zero")
	case p.WatchPct <= 0 || p.NearPct <= p.WatchPct || p.NearPct >= 100:
		return errors.New("warning levels must rise: 0 < watch < near < 100")
	case p.CMP08DueDay < 1 || p.CMP08DueDay > 28:
		return errors.New("the CMP-08 due day must be between 1 and 28")
	case p.InterestBP < 0 || p.InterestBP > 5000:
		return errors.New("the interest rate must be between 0% and 50% a year")
	case p.LateFeePerDay < 0 || p.LateFeePerDayNil < 0 || p.LateFeeCap < 0 || p.LateFeeCapNil < 0:
		return errors.New("late fees cannot be negative")
	}
	if p.GSTR4DueMonth < 1 || p.GSTR4DueMonth > 12 {
		return errors.New("the GSTR-4 due month must be between 1 and 12")
	}
	// 2001 is not a leap year, so 29 February is refused as it should be.
	d := time.Date(2001, time.Month(p.GSTR4DueMonth), p.GSTR4DueDay, 0, 0, 0, 0, time.UTC)
	if p.GSTR4DueDay < 1 || d.Day() != p.GSTR4DueDay {
		return fmt.Errorf("day %d does not exist in month %d", p.GSTR4DueDay, p.GSTR4DueMonth)
	}
	return nil
}
