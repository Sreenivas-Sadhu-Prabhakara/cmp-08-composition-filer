package composition

import (
	"fmt"
	"strings"
)

const gstinChars = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"

// GSTINCheckChar computes the fifteenth character of a GSTIN from the first
// fourteen: each character's base-36 value is weighted alternately by 1 and 2,
// each product contributes its base-36 quotient plus remainder, and the check
// character makes the total a multiple of 36.
func GSTINCheckChar(first14 string) (byte, error) {
	if len(first14) != 14 {
		return 0, fmt.Errorf("need 14 characters, got %d", len(first14))
	}
	sum := 0
	for i := 0; i < 14; i++ {
		v := strings.IndexByte(gstinChars, first14[i])
		if v < 0 {
			return 0, fmt.Errorf("%q is not a GSTIN character", first14[i])
		}
		product := v * (1 + i%2)
		sum += product/36 + product%36
	}
	return gstinChars[(36-sum%36)%36], nil
}

// ValidateGSTIN checks the shape and the check character of a GSTIN and
// returns it upper-cased. It says nothing about whether the registration is
// active — only the GST portal knows that, and this tool never asks it.
func ValidateGSTIN(raw string) (string, error) {
	g := strings.ToUpper(strings.TrimSpace(raw))
	if len(g) != 15 {
		return "", fmt.Errorf("a GSTIN has 15 characters; %q has %d", raw, len(g))
	}
	isDigit := func(b byte) bool { return b >= '0' && b <= '9' }
	isLetter := func(b byte) bool { return b >= 'A' && b <= 'Z' }
	ok := isDigit(g[0]) && isDigit(g[1])
	for i := 2; i < 7; i++ {
		ok = ok && isLetter(g[i])
	}
	for i := 7; i < 11; i++ {
		ok = ok && isDigit(g[i])
	}
	ok = ok && isLetter(g[11])
	if !ok {
		return "", fmt.Errorf("%q does not look like a GSTIN: two digits of state code, then the ten-character PAN", raw)
	}
	want, err := GSTINCheckChar(g[:14])
	if err != nil {
		return "", fmt.Errorf("%q: %w", raw, err)
	}
	if g[14] != want {
		return "", fmt.Errorf("%q fails the GSTIN check character — look for a mistyped character", raw)
	}
	return g, nil
}
