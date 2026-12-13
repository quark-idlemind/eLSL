package lsl

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/quark-idlemind/elsl/script/lslmath"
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

// NegZero selects how a float whose magnitude prints as all-zero ("0.000000")
// shows (or hides) a leading minus sign.  SL has three float-to-text paths that
// disagree on this (D6; verified live 2026-06-20, explore/exp-d6-verify*.lsl):
type NegZero int

const (
	// NegZeroTrue shows '-' only for a GENUINE IEEE negative zero (the value is
	// exactly 0 with the sign bit set); a nonzero negative that merely rounds to
	// zero magnitude (e.g. -1e-7, or llAxisAngle2Rot(<1,0,0>,PI).s) prints
	// without a sign.  This is the Mono (string) cast, the (string)list cast,
	// and llList2String -- e.g. (string)(-0.0) == "-0.000000" but
	// (string)(-1e-7) == "0.000000".
	NegZeroTrue NegZero = iota
	// NegZeroStrip never shows '-' on an all-zero result, even for a genuine
	// -0.0.  This is llDumpList2String -- llDumpList2String([-0.0]) == "0.000000".
	NegZeroStrip
	// NegZeroSign shows '-' whenever the sign bit is set (genuine -0.0 AND a
	// tiny negative that rounds to zero), matching glibc printf("%f").  This is
	// llList2CSV -- llList2CSV([-0.0]) and llList2CSV([-1e-7]) are both
	// "-0.000000".
	NegZeroSign
)

// FormatFloatPrec formats f the way Second Life's (string) cast does: with
// prec decimal places (6 for a lone float, 5 for a vector/rotation
// component) but only 7 significant digits of precision.  SL runs on Mono,
// whose float.ToString() keeps 7 significant digits (G7), so a value whose
// integer part already has 7+ digits is rounded there before the decimals
// are filled in -- e.g. (string)16777216.0 is "16777220.000000", not
// "16777216.000000", and (string)1234.56775 is "1234.568000".  We reproduce
// that by rounding to 7 significant digits first, then formatting to prec
// decimal places.  Negative zero follows NegZeroTrue (the (string) cast rule).
func FormatFloatPrec(f float64, prec int) string {
	return FormatFloatPrecZ(f, prec, NegZeroTrue)
}

// FormatFloatPrecZ is FormatFloatPrec with an explicit negative-zero policy for
// the list/CSV/dump callers that diverge from the bare (string) cast.
func FormatFloatPrecZ(f float64, prec int, nz NegZero) string {
	if math.IsInf(f, 1) {
		return "Infinity"
	}
	if math.IsInf(f, -1) {
		return "-Infinity"
	}
	if math.IsNaN(f) {
		return "NaN"
	}
	// Round to 7 significant digits (SL's G7 rule, an exact tie half up --
	// B-F5; lslmath.FormatG7, which the compiler shares), then round
	// that EXACT DECIMAL to prec places, half away from zero -- Mono's number
	// formatter renders a single at 7 significant decimal digits and rounds
	// the decimal digits directly.  Re-parsing the G7 string through a binary
	// float double-rounds: float32 0.6096305251 has G7 form "0.6096305",
	// which must print as "0.609631", but the nearest binary value to
	// 0.6096305 is 0.60963049999... which would round DOWN (D48, found by
	// slfuzz --bits seed 22, in-world 2026-07-09).  Exact-decimal handling
	// also keeps round numbers like "1e+38" printing as 1 followed by 38
	// zeros rather than the float64-exact 999999...568 form.
	s := fixedFromG7(lslmath.FormatG7(float32(f)), prec)
	if len(s) > 0 && s[0] == '-' {
		allZero := true
		for _, c := range s[1:] {
			if c != '0' && c != '.' {
				allZero = false
				break
			}
		}
		if allZero {
			// The string is "-0.000...".  Whether to keep the sign depends on the
			// path (see NegZero).  float32(f) != 0 means the value was a nonzero
			// negative that merely rounded to zero (not a genuine -0.0).
			switch nz {
			case NegZeroStrip:
				s = s[1:]
			case NegZeroTrue:
				if float32(f) != 0 {
					s = s[1:]
				}
			case NegZeroSign:
				// keep the sign whenever the sign bit was set (glibc %f)
			}
		}
	}
	return s
}

// fixedFromG7 converts a 'g'-format decimal string (the G7 rendering of a
// float32) to fixed notation with prec decimal places, rounding the EXACT
// decimal value half away from zero (Mono's display rounding).  See the D48
// comment in FormatFloatPrecZ; script/lex.go float2str carries the same
// logic for the compiler's (string) folds.
func fixedFromG7(g7 string, prec int) string {
	neg := strings.HasPrefix(g7, "-")
	if neg {
		g7 = g7[1:]
	}
	r, ok := new(big.Rat).SetString(g7)
	if !ok {
		return g7
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(prec)), nil)
	r.Mul(r, new(big.Rat).SetInt(scale))
	q, rem := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	rem.Abs(rem).Lsh(rem, 1) // 2*|rem| >= denom -> round away from zero
	if rem.Cmp(r.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	digits := q.String()
	if prec > 0 {
		if len(digits) <= prec {
			digits = strings.Repeat("0", prec-len(digits)+1) + digits
		}
		digits = digits[:len(digits)-prec] + "." + digits[len(digits)-prec:]
	}
	if neg {
		digits = "-" + digits
	}
	return digits
}

// isHexDigit reports whether c is an ASCII hex digit.
func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// ParseLSLInt mimics LSL's (integer)"..." cast.  Hex is recognized ONLY when the
// string begins with "0x"/"0X" at index 0 -- no leading whitespace and no sign
// (D11, verified live 2026-06-20: "  0x10" and "-0x10" both take the DECIMAL
// path, which reads the leading 0, stops at 'x', and yields 0).  Otherwise it is
// decimal: skip leading whitespace, an optional sign, then digits, stopping at
// the first non-digit (so "12abc" -> 12).  No valid digits yields 0; trailing
// junk is tolerated.  An out-of-range decimal magnitude (> 0xFFFFFFFF) SATURATES
// to 0xFFFFFFFF (= -1), regardless of sign -- SL does not wrap mod 2^32 (D1,
// verified live: "9999999999", "10000000000", and "-9999999999" all -> -1, while
// "4294967295" == 0xFFFFFFFF -> -1).  In-range magnitudes keep the low-32-bit
// reinterpret (e.g. "3000000000" -> -1294967296, [[project_neg1_literal]]).
func ParseLSLInt(s string) int32 {
	if len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		j := 2
		for j < len(s) && isHexDigit(s[j]) {
			j++
		}
		if j == 2 {
			return 0
		}
		u, err := strconv.ParseUint(s[2:j], 16, 64)
		if err != nil || u > 0xFFFFFFFF {
			return -1 // saturate like the decimal path (K2)
		}
		return int32(uint32(u))
	}
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j == i {
		return 0
	}
	u, err := strconv.ParseUint(s[i:j], 10, 64)
	if err != nil || u > 0xFFFFFFFF {
		return -1 // saturate to 0xFFFFFFFF; sign is ignored once out of range
	}
	n := int64(int32(uint32(u)))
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
		// A leading "-" does not change NaN's value or its word-form output
		// ("NaN", and NaN != everything), but it DOES set the IEEE sign bit,
		// which surfaces only in the glibc llList2CSV path as "-nan" vs "nan"
		// (verified live 2026-06-20, explore/exp-d3-verify2.lsl).
		if neg {
			return float32(math.Copysign(math.NaN(), -1)), true
		}
		return float32(math.NaN()), true
	}
	return 0, false
}

// ParseLSLFloat mimics LSL's (float)"..." cast: skip leading whitespace, an
// optional sign, then either a C hex float ((float)"0x1A" == 26.0,
// (float)"0x1.8p1" == 3.0; see lslmath.ParseHexFloatPrefix), "inf"/"infinity"/"nan"
// (case-insensitive, yielding Infinity/NaN), or the longest valid decimal
// prefix (digits, optional ".digits", optional exponent).  No valid number
// yields 0.  The result is rounded to float32 (SL's cast is single
// precision).
func ParseLSLFloat(s string) float32 {
	v, _, ok := ParseLSLFloatPrefix(s)
	if !ok {
		return 0
	}
	return v
}

// ParseLSLFloatPrefix parses an LSL float at the start of s with the same
// rules as ParseLSLFloat, additionally returning the number of bytes consumed
// and ok=false when s does not begin with a valid number (which ParseLSLFloat
// cannot distinguish from a parsed zero).  The consumed count follows strtod:
// a full "infinity" prefix eats 8 characters, a bare "inf" prefix 3, "nan" 3.
// The vector/rotation string casts need both extras: their components parse
// with these rules but must be followed IMMEDIATELY by the ',' separator
// (see parseComponents).
func ParseLSLFloatPrefix(s string) (float32, int, bool) {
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
		n := 3 // "inf" / "nan"
		if strings.HasPrefix(strings.ToLower(s[i:]), "infinity") {
			n = 8
		}
		return v, i + n, true
	}
	// A C hex float, "0x1.8p1" (A-F2); a hex integer is its simplest case.
	if f, n, ok := lslmath.ParseHexFloatPrefix(s[i:], 32); ok {
		if neg {
			f = -f
		}
		return float32(f), i + n, true
	}
	// "0x" with no following hex digits falls through to decimal parsing of
	// the leading "0".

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
		return 0, 0, false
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
			return float32(f), end, true
		}
		return 0, 0, false
	}
	return float32(f), end, true
}
