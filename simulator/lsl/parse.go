package lsl

import (
	"math"
	"strconv"
	"strings"
)

// rangeKeep computes the [lo, hi] (inclusive, possibly empty) span of
// indices to KEEP for llGetSubString / llList2List given wrapped start/end
// indices into a sequence of length n.  ok is false if the span is empty.
//
// SL supports start > end as an "exclusion" range that keeps the ORIGINAL
// order: prefix[0..end] + suffix[start..n-1] (probed in-world, Fix-Plan.md
// item 2.11).  Since that's not a single contiguous span, callers handle the
// inverted case themselves; rangeKeep only covers the normal st <= en case
// (after wrap), clamping st into [0, n) and en into [.., n-1].
func rangeKeep(st, en, n int) (lo, hi int, ok bool) {
	if st < 0 {
		st = 0
	}
	if en >= n {
		en = n - 1
	}
	if st > en || st >= n {
		return 0, 0, false
	}
	return st, en, true
}

// FormatFloatPrec formats f the way Second Life's (string) cast does: with
// prec decimal places (6 for a lone float, 5 for a vector/rotation
// component) but only 7 significant digits of precision.  SL runs on Mono,
// whose float.ToString() keeps 7 significant digits (G7), so a value whose
// integer part already has 7+ digits is rounded there before the decimals
// are filled in -- e.g. (string)16777216.0 is "16777220.000000", not
// "16777216.000000", and (string)1234.56775 is "1234.568000".  We reproduce
// that by rounding to 7 significant digits first, then formatting to prec
// decimal places.
func FormatFloatPrec(f float64, prec int) string {
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	if math.IsNaN(f) {
		return "NaN"
	}
	g7, _ := strconv.ParseFloat(strconv.FormatFloat(float64(float32(f)), 'g', 7, 32), 64)
	s := strconv.FormatFloat(g7, 'f', prec, 64)
	// SL does not emit a negative zero: a value that rounds to zero at this
	// precision prints without a sign (confirmed in-world: the S component of
	// llAxisAngle2Rot(<1,0,0>, PI) prints "0.00000", not "-0.00000").
	if len(s) > 0 && s[0] == '-' {
		allZero := true
		for _, c := range s[1:] {
			if c != '0' && c != '.' {
				allZero = false
				break
			}
		}
		if allZero {
			s = s[1:]
		}
	}
	return s
}

// isHexDigit reports whether c is an ASCII hex digit.
func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// ParseLSLInt mimics LSL's (integer)"..." cast: skip leading whitespace, an
// optional sign, then either 0x-prefixed hex digits or decimal digits,
// stopping at the first character that isn't valid (so "12abc" -> 12).  No
// valid digits yields 0.  Unlike strconv, trailing junk is tolerated rather
// than an error.
func ParseLSLInt(s string) int32 {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	var n int64
	if i+1 < len(s) && s[i] == '0' && (s[i+1] == 'x' || s[i+1] == 'X') {
		j := i + 2
		for j < len(s) && isHexDigit(s[j]) {
			j++
		}
		if j > i+2 {
			n, _ = strconv.ParseInt(s[i+2:j], 16, 64)
		}
	} else {
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j > i {
			n, _ = strconv.ParseInt(s[i:j], 10, 64)
		}
	}
	if neg {
		n = -n
	}
	return int32(n)
}

// nonFiniteFloatValue reports the value of s if it is one of the special
// forms SL's (float) string cast recognizes as Infinity/-Infinity/NaN, with
// the sign already consumed by the caller (Fix-Plan.md 2.8,
// sl_bench/verify-inf-nan.lsl).  SL checks only the leading characters: any
// string starting with "inf" (case-insensitive) becomes +/-Infinity
// regardless of what follows (e.g. "infinity", "infx", "infinit" all fold
// the same way), and any string starting with "nan" becomes NaN -- a
// leading "-" does not negate it (sl_bench/verify-inf-nan-prefix.lsl).
func nonFiniteFloatValue(s string, neg bool) (float32, bool) {
	ls := strings.ToLower(s)
	switch {
	case strings.HasPrefix(ls, "inf"):
		if neg {
			return float32(math.Inf(-1)), true
		}
		return float32(math.Inf(1)), true
	case strings.HasPrefix(ls, "nan"):
		return float32(math.NaN()), true
	}
	return 0, false
}

// ParseLSLFloat mimics LSL's (float)"..." cast: skip leading whitespace, an
// optional sign, then either a 0x-prefixed hex integer (parsed as an integer
// and converted to float -- (float)"0x1A" == 26.0), "inf"/"infinity"/"nan"
// (case-insensitive, yielding Infinity/NaN), or the longest valid decimal
// prefix (digits, optional ".digits", optional exponent).  No valid number
// yields 0.  The result is rounded to float32 (SL's cast is single
// precision).
func ParseLSLFloat(s string) float32 {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	start := i
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	if v, ok := nonFiniteFloatValue(s[i:], neg); ok {
		return v
	}
	if i+1 < len(s) && s[i] == '0' && (s[i+1] == 'x' || s[i+1] == 'X') {
		j := i + 2
		for j < len(s) && isHexDigit(s[j]) {
			j++
		}
		if j > i+2 {
			n, _ := strconv.ParseInt(s[i+2:j], 16, 64)
			f := float64(n)
			if neg {
				f = -f
			}
			return float32(f)
		}
		// "0x" with no following hex digits: falls through to decimal
		// parsing of the leading "0".
	}

	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j < len(s) && s[j] == '.' {
		j++
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
	}
	if j == i || (j == i+1 && s[i] == '.') {
		return 0
	}
	end := j
	// Optional exponent, only if it's followed by digits.
	if j < len(s) && (s[j] == 'e' || s[j] == 'E') {
		k := j + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if k < len(s) && s[k] >= '0' && s[k] <= '9' {
			for k < len(s) && s[k] >= '0' && s[k] <= '9' {
				k++
			}
			end = k
		}
	}
	f, err := strconv.ParseFloat(s[start:end], 32)
	if err != nil {
		// strconv reports ErrRange but still returns +/-Inf (overflow) or
		// +/-0 (underflow); SL's cast yields that magnitude rather than 0
		// (sl_bench/verify-float-exp-nodecimal.lsl: (float)"1e999" ==
		// Infinity).  Any other error (malformed input) yields 0.
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return float32(f)
		}
		return 0
	}
	return float32(f)
}
