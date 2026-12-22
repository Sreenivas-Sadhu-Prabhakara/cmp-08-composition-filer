package composition

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FY is an Indian financial year, named by the calendar year it starts in:
// FY(2025) runs from 1 April 2025 to 31 March 2026 and is written "2025-26".
type FY int

// ParseFY reads "2025-26" (or "2025-2026", or "2025").
func ParseFY(raw string) (FY, error) {
	s := strings.TrimSpace(raw)
	head, tail, hasTail := strings.Cut(s, "-")
	start, err := strconv.Atoi(head)
	if err != nil || start < 2017 || start > 2200 {
		return 0, fmt.Errorf("%q is not a financial year such as 2025-26 (GST began in 2017)", raw)
	}
	if hasTail {
		end, err := strconv.Atoi(tail)
		if err != nil || (end != (start+1)%100 && end != start+1) {
			return 0, fmt.Errorf("%q is not a financial year such as 2025-26", raw)
		}
	}
	return FY(start), nil
}

func (f FY) String() string { return fmt.Sprintf("%d-%02d", int(f), (int(f)+1)%100) }

// Start and End are the first and last days of the year.
func (f FY) Start() time.Time { return date(int(f), time.April, 1) }
func (f FY) End() time.Time   { return date(int(f)+1, time.March, 31) }

// FYOf is the financial year a day falls in.
func FYOf(t time.Time) FY {
	if t.Month() < time.April {
		return FY(t.Year() - 1)
	}
	return FY(t.Year())
}

// QuarterLabel names a quarter of the year, 1 to 4.
func QuarterLabel(q int) string {
	return [...]string{"", "Apr–Jun", "Jul–Sep", "Oct–Dec", "Jan–Mar"}[q]
}

// QuarterEnd is the last day of quarter q (1–4) of the year.
func (f FY) QuarterEnd(q int) time.Time {
	// The first day of the quarter after, less one day.
	return f.Start().AddDate(0, 3*q, -1)
}

// CMP08Due is the date by which the quarter's CMP-08 is filed and its tax
// paid: day `day` of the month after the quarter (rule 62, CGST Rules 2017;
// the 18th by default).
func (f FY) CMP08Due(q, day int) time.Time {
	next := f.Start().AddDate(0, 3*q, 0)
	return date(next.Year(), next.Month(), day)
}

// GSTR4Due is the date by which the year's GSTR-4 is filed, in the calendar
// year the financial year ends: 30 June, or 30 April up to LastOldGSTR4Year.
func (f FY) GSTR4Due(p Params) time.Time {
	if f <= LastOldGSTR4Year {
		return date(int(f)+1, time.Month(p.GSTR4OldDueMonth), p.GSTR4OldDueDay)
	}
	return date(int(f)+1, time.Month(p.GSTR4DueMonth), p.GSTR4DueDay)
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// ParseDate reads a YYYY-MM-DD date. Empty gives the zero time.
func ParseDate(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date in the form 2025-07-18", raw)
	}
	return t, nil
}

// DaysLate counts whole days from the due date to the day it was done. Done
// on or before the due date is zero.
func DaysLate(due, done time.Time) int {
	if !done.After(due) {
		return 0
	}
	return int(done.Sub(due).Hours() / 24)
}
