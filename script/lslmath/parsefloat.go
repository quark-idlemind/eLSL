package lslmath

import (
	"math"
	"strconv"
	"strings"
)

// nonFiniteFloat reports the value of s if it is one of the special
// forms SL's (float) string cast recognizes as Infinity/-Infinity/NaN, with
// the sign already consumed by the caller (Fix-Plan.md 2.8,
// sl_bench/verify-inf-nan.lsl).  SL checks only the leading characters: any
// string starting with "inf" (case-insensitive) becomes +/-Infinity
// regardless of what follows (e.g. "infinity", "infx", "infinit" all fold
// the same way), and any string starting with "nan" becomes NaN -- a
// leading "-" does not negate it (sl_bench/verify-inf-nan-prefix.lsl).
func nonFiniteFloat(s string, neg bool) (float32, bool) {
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

// ParseFloatPrefix parses an LSL float at the start of s with the same
// rules as ParseFloat, additionally returning the number of bytes consumed
// and ok=false when s does not begin with a valid number (which ParseFloat
// cannot distinguish from a parsed zero).  The consumed count follows strtod:
// a full "infinity" prefix eats 8 characters, a bare "inf" prefix 3, "nan" 3.
// The vector/rotation string casts need both extras: their components parse
// with these rules but must be followed IMMEDIATELY by the ',' separator
// (see ParseVectorComponents).
func ParseFloatPrefix(s string) (float32, int, bool) {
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
	if v, ok := nonFiniteFloat(s[i:], neg); ok {
		n := 3 // "inf" / "nan"
		if strings.HasPrefix(strings.ToLower(s[i:]), "infinity") {
			n = 8
		}
		return v, i + n, true
	}
	// A C hex float, "0x1.8p1" (A-F2); a hex integer is its simplest case.
	if f, n, ok := ParseHexFloatPrefix(s[i:], 32); ok {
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

// ParseVectorComponents parses the "<f,f,..." prefix grammar shared by SL's
// (vector) and (rotation) string casts, n components (3 or 4) (verified live
// 2026-07-01, sl_bench/verify-sim-review{,2,3}.lsl P4, P7-P12):
//   - the '<' must be the FIRST character (no leading whitespace: "  <1,2,3>"
//     is ZERO);
//   - each component parses like (float)"..." (leading whitespace, sign,
//     inf/nan, 0x hex, and exponents are all accepted: "<0x10,2,3>" is
//     <16,2,3> and "<1, 2,3>" is fine);
//   - the character immediately after each parsed component must be the ','
//     separator -- whitespace BEFORE a comma is malformed ("<1 ,2,3>" is
//     ZERO) -- except that an exponent marker with no digits after it belongs
//     to the number ("<1e,2,3>", "<1.5E,2,3>" and "<1e+,2,3>" are <1,2,3>,
//     <1.5,2,3> and <1,2,3>, where (float)"1e" is 1 with "e" left over;
//     measured in SL 2026-12-13, see danglingExponent);
//   - everything after the last component is ignored: no closing '>' is
//     required and trailing junk is accepted ("<1,2,3", "<1,2,3>junk", and
//     "<1,2,3,4,5>"-as-rotation all parse).
//
// Any malformed component fails the whole cast (ok=false); the caller
// substitutes ZERO_VECTOR / the identity rotation.
func ParseVectorComponents(s string, n int) ([4]float32, bool) {
	var out [4]float32
	if len(s) == 0 || s[0] != '<' {
		return out, false
	}
	i := 1
	for k := 0; k < n; k++ {
		v, used, ok := ParseFloatPrefix(s[i:])
		if !ok {
			return [4]float32{}, false
		}
		out[k] = v
		i += used + danglingExponent(s[i:i+used], s[i+used:])
		if k < n-1 {
			if i >= len(s) || s[i] != ',' {
				return [4]float32{}, false
			}
			i++
		}
	}
	return out, true
}

// danglingExponent returns how many bytes of rest belong to the number tok that
// ParseFloatPrefix has just consumed, when tok ended before an exponent marker
// that has no digits: 'e' or 'E' after a decimal number, 'p' or 'P' after a
// hex one, each with an optional sign.  SL's vector and rotation casts take
// that marker as part of the component, so the ',' that follows it is the
// separator; (float)"1e" alone stops before the 'e', which is why this is not
// ParseFloatPrefix's own business.  Only ONE marker is taken ("<1.5ee,2,3>" is
// ZERO), and none after a number that already has an exponent.
func danglingExponent(tok, rest string) int {
	if rest == "" {
		return 0
	}
	t := strings.TrimLeft(tok, " \t\n\r")
	t = strings.TrimLeft(t, "+-")
	lower := strings.ToLower(t)
	marker, hasExp := byte('e'), false
	if strings.HasPrefix(lower, "0x") {
		marker = 'p'
		hasExp = strings.Contains(lower, "p")
	} else {
		if strings.HasPrefix(lower, "inf") || strings.HasPrefix(lower, "nan") {
			return 0
		}
		hasExp = strings.Contains(lower, "e")
	}
	if hasExp || (rest[0]|0x20) != marker {
		return 0
	}
	n := 1
	if n < len(rest) && (rest[n] == '+' || rest[n] == '-') {
		n++
	}
	return n
}
