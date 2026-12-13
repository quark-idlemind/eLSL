package lslmath

import "strconv"

// ParseHexFloatPrefix parses the C hexadecimal floating-point number at the
// start of s, the way strtod does, for SL's (float) string cast: "0x" or
// "0X", hex digits with an optional '.' among them, then an optional binary
// exponent 'p' or 'P' with an optional sign and decimal digits.  The caller
// has already skipped leading whitespace and consumed any sign.
//
// Measured in SL 2026-12-13 (A-F2, C95):
//
//	(float)"0x1p3"    8.0       (float)"0x1.8p1"   3.0
//	(float)"0x.8"     0.5       (float)"-0x1p3"    -8.0
//	(float)"0x10"     16.0      (float)"\n0x1p3"   8.0
//
// A plain hex integer is the exponent-less, point-less case of the same form.
// The mantissa needs at least one hex digit, before or after the point; "0x"
// or "0x." alone returns ok=false, and the caller reads the leading "0" as a
// decimal.  An exponent is consumed only when a digit follows the 'p' (and
// its sign): "0x1p" is 1 with "p" left over, as strtod has it.
//
// The value is rounded to bitSize (32 or 64) bits, and is +/-Inf or 0 on
// overflow or underflow; n is the number of bytes consumed.
func ParseHexFloatPrefix(s string, bitSize int) (v float64, n int, ok bool) {
	if len(s) < 2 || s[0] != '0' || (s[1] != 'x' && s[1] != 'X') {
		return 0, 0, false
	}
	j := 2
	digits := 0
	for j < len(s) && isHexDigit(s[j]) {
		j++
		digits++
	}
	if j < len(s) && s[j] == '.' {
		j++
		for j < len(s) && isHexDigit(s[j]) {
			j++
			digits++
		}
	}
	if digits == 0 {
		return 0, 0, false
	}
	hasExp := false
	if j < len(s) && (s[j] == 'p' || s[j] == 'P') {
		k := j + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if k < len(s) && s[k] >= '0' && s[k] <= '9' {
			for k < len(s) && s[k] >= '0' && s[k] <= '9' {
				k++
			}
			hasExp = true
			j = k
		}
	}
	// Go's ParseFloat takes the same syntax but insists on the exponent, so
	// the mantissa is passed with an explicit one.  On overflow or underflow
	// it returns ErrRange together with the +/-Inf or 0 strtod would give.
	text := s[:j]
	if !hasExp {
		text += "p0"
	}
	v, err := strconv.ParseFloat(text, bitSize)
	if err != nil {
		if ne, isNum := err.(*strconv.NumError); !isNum || ne.Err != strconv.ErrRange {
			return 0, 0, false
		}
	}
	return v, j, true
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
