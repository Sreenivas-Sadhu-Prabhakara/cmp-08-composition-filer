// Package composition holds the rules of the GST composition levy as a small
// retailer meets them: the quarterly tax on turnover, the CMP-08 statement, the
// annual GSTR-4 return, the turnover cap and the interest and late fee that
// follow a missed date. It is pure: no file, no clock, no network.
package composition

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Paise is an amount of Indian rupees in paise. Every amount in the tool is
// one of these; nothing is ever held in a binary float.
type Paise int64

// maxPaise bounds anything a user types: ₹1 lakh crore, far above any
// composition dealer, and far enough below int64 that rate arithmetic on it
// cannot overflow.
const maxPaise Paise = 1_00_000_00_00_000_00

// ParseRupees reads an amount as a person types it: "1,23,456.50", "₹ 4500",
// "4500.5". At most two decimal places; negative amounts are refused because
// nothing a composition dealer enters here can be negative. Empty is zero.
func ParseRupees(raw string) (Paise, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₹")
	s = strings.TrimPrefix(strings.TrimSpace(s), "Rs.")
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return 0, nil
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("%q: amounts cannot be negative", raw)
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	if hasFrac && (len(frac) == 0 || len(frac) > 2) {
		return 0, fmt.Errorf("%q: use at most two decimal places", raw)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	for _, c := range whole + frac {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("%q is not an amount in rupees", raw)
		}
	}
	if len(whole) > 15 {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount in rupees", raw)
	}
	f, _ := strconv.ParseInt(frac, 10, 64)
	p := Paise(w*100 + f)
	if p > maxPaise {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	return p, nil
}

// Rupees renders the amount as a plain decimal, "123456.50", the form used in
// the data file and the filing payloads.
func (p Paise) Rupees() string {
	sign := ""
	v := int64(p)
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// Indian renders the amount with Indian digit grouping, "₹1,23,456.50".
func (p Paise) Indian() string {
	sign := ""
	v := int64(p)
	if v < 0 {
		sign, v = "-", -v
	}
	digits := strconv.FormatInt(v/100, 10)
	grouped := digits
	if len(digits) > 3 {
		head, tail := digits[:len(digits)-3], digits[len(digits)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		grouped = strings.Join(parts, ",") + "," + tail
	}
	return fmt.Sprintf("%s₹%s.%02d", sign, grouped, v%100)
}

// MarshalJSON writes the amount as a decimal-rupee string so the data file is
// readable and exact.
func (p Paise) MarshalJSON() ([]byte, error) { return json.Marshal(p.Rupees()) }

// UnmarshalJSON accepts a decimal-rupee string. A bare JSON number is refused
// on purpose: it would have passed through a float somewhere on its way here.
func (p *Paise) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("amounts are sent as text in rupees, for example \"12500.50\"")
	}
	v, err := ParseRupees(s)
	if err != nil {
		return err
	}
	*p = v
	return nil
}

// divRound divides n by d, rounding half away from zero. n and d are positive
// in every caller; d is never zero.
func divRound(n, d int64) int64 {
	if n < 0 {
		return -divRound(-n, d)
	}
	return (n + d/2) / d
}

// RoundToRupee applies section 170 of the CGST Act 2017: fifty paise or more
// goes up to the next rupee, less than fifty is ignored.
func RoundToRupee(p Paise) Paise {
	return Paise(divRound(int64(p), 100) * 100)
}
