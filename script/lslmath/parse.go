package lslmath

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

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

// FormatG7 renders f to 7 significant digits the way Mono's float.ToString()
// does, which is the first step of every Mono (string) conversion of a float
// in SL; the second, to 6 or 5 decimal places, is the caller's.  The result is
// a decimal in strconv's 'g' or 'e' form ("1234569", "0.6096305",
// "1.677722e+07"), or strconv's spelling of a zero, an infinity or a NaN.
//
// Mono rounds the decimal digits half UP, away from zero, where strconv rounds
// an exact tie half to even.  The two differ only when f's exact decimal
// expansion ends at an 8th significant digit of 5.  Measured in SL 2026-12-13
// (B-F5, C102):
//
//	(string)1234568.5   1234569.000000    (strconv: 1234568)
//	(string)123456.25   123456.300000     (strconv: 123456.2)
//	(string)12345.625   12345.630000      (strconv: 12345.62)
//
// Only positive ties were measured.  A negative one is taken to round away
// from zero as well, since the formatter rounds the magnitude and adds the
// sign.
func FormatG7(f float32) string {
	x := float64(f)
	g7 := strconv.FormatFloat(x, 'g', 7, 32)
	if x == 0 || math.IsInf(x, 0) || math.IsNaN(x) {
		return g7
	}
	// Eight significant digits, correctly rounded.  They are f's exact value
	// only if f has no further digits, and only then can the eighth digit be
	// a tie at seven.
	e8 := strconv.FormatFloat(x, 'e', 7, 64) // "[-]d.ddddddde+XX"
	mant, exp, _ := strings.Cut(e8, "e")
	if mant[len(mant)-1] != '5' {
		return g7
	}
	r8, _ := new(big.Rat).SetString(e8)
	if r8.Cmp(new(big.Rat).SetFloat64(x)) != 0 {
		return g7
	}
	// An exact tie: drop the 5 and add one unit in the 7th digit, carrying
	// into a new leading digit if need be (9999999.5 -> 1.000000e+07).
	neg := mant[0] == '-'
	if neg {
		mant = mant[1:]
	}
	n, _ := strconv.Atoi(strings.Replace(mant[:len(mant)-1], ".", "", 1))
	e, _ := strconv.Atoi(exp)
	n++
	if n == 10000000 {
		n = 1000000
		e++
	}
	d := strconv.Itoa(n)
	out := d[:1] + "." + d[1:] + "e" + strconv.Itoa(e)
	if neg {
		out = "-" + out
	}
	return out
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}
