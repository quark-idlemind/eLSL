package lsl

import (
	"math"
	"testing"
)

// TestNegativeZeroFormatting locks in D6: the three float text paths disagree on
// the sign of an all-zero result (verified live 2026-06-20, exp-d6-verify*.lsl).
// negZero is a genuine -0.0; negTiny is a nonzero negative that rounds to zero.
func TestNegativeZeroFormatting(t *testing.T) {
	negZero := math.Copysign(0, -1) // -0.0
	negTiny := -1e-7

	cases := []struct {
		name string
		f    float64
		nz   NegZero
		want string
	}{
		// NegZeroTrue: bare (string), (string)list cast, llList2String.
		{"true/-0.0", negZero, NegZeroTrue, "-0.000000"},
		{"true/-1e-7", negTiny, NegZeroTrue, "0.000000"},
		{"true/+0.0", 0, NegZeroTrue, "0.000000"},
		// NegZeroStrip: llDumpList2String -- strips even a genuine -0.0.
		{"strip/-0.0", negZero, NegZeroStrip, "0.000000"},
		{"strip/-1e-7", negTiny, NegZeroStrip, "0.000000"},
		// NegZeroSign: llList2CSV -- glibc, signs every negative.
		{"sign/-0.0", negZero, NegZeroSign, "-0.000000"},
		{"sign/-1e-7", negTiny, NegZeroSign, "-0.000000"},
	}
	for _, c := range cases {
		if got := FormatFloatPrecZ(c.f, 6, c.nz); got != c.want {
			t.Errorf("FormatFloatPrecZ(%v, 6, %s) = %q, want %q", c.f, c.name, got, c.want)
		}
	}

	// And through the actual list functions (component-level too).
	if got := string(LLList2CSV(List{Float(negZero)})); got != "-0.000000" {
		t.Errorf("CSV[-0.0] = %q, want -0.000000", got)
	}
	if got := string(LLList2CSV(List{Float(negTiny)})); got != "-0.000000" {
		t.Errorf("CSV[-1e-7] = %q, want -0.000000", got)
	}
	if got := string(LLDumpList2String(List{Float(negZero)}, "|")); got != "0.000000" {
		t.Errorf("Dump[-0.0] = %q, want 0.000000", got)
	}
	if got := string(LLList2String(List{Float(negZero)}, 0)); got != "-0.000000" {
		t.Errorf("llList2String[-0.0] = %q, want -0.000000", got)
	}
	if got := string(LLList2String(List{Float(negTiny)}, 0)); got != "0.000000" {
		t.Errorf("llList2String[-1e-7] = %q, want 0.000000", got)
	}
	// Vector components follow the path rule.
	if got := string(LLList2CSV(List{Vector{Float(negZero), 2, 0}})); got != "<-0.000000, 2.000000, 0.000000>" {
		t.Errorf("CSV[<-0.0,2,0>] = %q", got)
	}
	if got := string(LLDumpList2String(List{Vector{Float(negZero), 2, 0}}, "|")); got != "<0.000000, 2.000000, 0.000000>" {
		t.Errorf("Dump[<-0.0,2,0>] = %q", got)
	}
}

// TestParseLSLFloat checks SL's (float)"..." prefix-parse semantics,
// ground-truthed in-world (see ../Fix-Plan.md item 2.8).
func TestParseLSLFloat(t *testing.T) {
	cases := []struct {
		s    string
		want float32
	}{
		{"3.5x", 3.5},
		{"0x1A", 26.0},
		{"3.5x", 3.5},
		{"", 0},
		{"abc", 0},
		{"  -2.5", -2.5},
		{".5", 0.5},
		// Exponent suffix without a preceding decimal point (sl_bench/
		// verify-float-exp-nodecimal.lsl): "1e5" is 100000, not 1.
		{"1e5", 100000},
		{"2e3", 2000},
		{"-1e2", -100},
		// Negative fraction (sl_bench/verify-float-negfrac.lsl): the sign
		// applies to the whole value, not just the integer part.
		{"-1.5", -1.5},
		{"-0.25", -0.25},
		{"-1.5e2", -150},
		// "inf"/"nan" are recognized by PREFIX, case-insensitive, with a
		// leading sign on "inf" but not "nan" (sl_bench/
		// verify-inf-nan-prefix.lsl).
		{"infx", float32(math.Inf(1))},
		{"-infx", float32(math.Inf(-1))},
		{"nanblah", float32(math.NaN())},
		{"-nanblah", float32(math.NaN())},
	}
	for _, c := range cases {
		got := ParseLSLFloat(c.s)
		if math.IsNaN(float64(c.want)) {
			if !math.IsNaN(float64(got)) {
				t.Errorf("ParseLSLFloat(%q) = %v, want NaN", c.s, got)
			}
			continue
		}
		if got != c.want {
			t.Errorf("ParseLSLFloat(%q) = %v, want %v", c.s, got, c.want)
		}
	}
	// Overflow: "1e999" exceeds float32 range and SL's cast yields
	// Infinity, not 0 (sl_bench/verify-float-exp-nodecimal.lsl).
	if got := ParseLSLFloat("1e999"); !math.IsInf(float64(got), 1) {
		t.Errorf("ParseLSLFloat(\"1e999\") = %v, want +Inf", got)
	}
	if got := ParseLSLFloat("-1e999"); !math.IsInf(float64(got), -1) {
		t.Errorf("ParseLSLFloat(\"-1e999\") = %v, want -Inf", got)
	}
}

// TestParseLSLInt checks SL's (integer)"..." prefix-parse semantics.
func TestParseLSLInt(t *testing.T) {
	cases := []struct {
		s    string
		want int32
	}{
		{"12abc", 12},
		{"0x1A", 26},
		{"", 0},
		{"abc", 0},
		{"  -5", -5},
		// D1: out-of-range decimal saturates to 0xFFFFFFFF (-1), sign ignored;
		// it does NOT wrap mod 2^32 (verified live 2026-06-20, exp-d1d11-verify).
		{"9999999999", -1},
		{"10000000000", -1},
		{"-9999999999", -1},
		{"99999999999999999999", -1}, // exceeds uint64 too
		{"4294967295", -1},           // == 0xFFFFFFFF, in range
		{"010", 10},                  // decimal, not octal
		// D11: hex 0x/0X recognized ONLY at raw index 0 (no leading ws/sign).
		{"0x10", 16},
		{"0X1F", 31},
		{"0xFF", 255},
		{"0x", 0},     // 0x prefix, no hex digits
		{"  0x10", 0}, // leading whitespace -> decimal path -> reads "0" -> 0
		{"-0x10", 0},  // leading sign -> decimal path -> 0
		{"+0x10", 0},
		{" 0x10", 0},
	}
	for _, c := range cases {
		got := ParseLSLInt(c.s)
		if got != c.want {
			t.Errorf("ParseLSLInt(%q) = %v, want %v", c.s, got, c.want)
		}
	}
}

// TestAsIntegerAsFloat_String checks lsl.AsInteger / lsl.AsFloat for the
// llList2Integer/llList2Float prefix-parse cases (Fix-Plan.md 2.8/2.10).
func TestAsIntegerAsFloat_String(t *testing.T) {
	if got := AsInteger(String("12abc")); got != 12 {
		t.Errorf("AsInteger(\"12abc\") = %v, want 12", got)
	}
	if got := AsInteger(String("0x1A")); got != 26 {
		t.Errorf("AsInteger(\"0x1A\") = %v, want 26", got)
	}
	if got := AsFloat(String("3.5x")); got != 3.5 {
		t.Errorf("AsFloat(\"3.5x\") = %v, want 3.5", got)
	}
}

// TestVectorRotationCastGrammar locks in D45: SL's (vector)/(rotation) string
// casts parse a strict PREFIX grammar (verified live 2026-07-01,
// sl_bench/verify-sim-review{,2,3}.lsl P4, P7-P12): '<' must be the first
// character, each component parses like (float)"..." (leading spaces, signs,
// hex, inf/nan, exponents OK), the character immediately after each component
// must be ',', and everything after the last component is ignored (no closing
// '>' required, trailing junk accepted).  Any malformed component fails the
// whole cast to ZERO_VECTOR / the identity rotation.
func TestVectorRotationCastGrammar(t *testing.T) {
	vcases := []struct {
		s    string
		want Vector
	}{
		{"<1,2,3>junk", Vector{1, 2, 3}},     // P4: trailing junk ignored
		{"<1,2,3,4>", Vector{1, 2, 3}},       // P4: extra component ignored
		{"<a,2,3>", Vector{}},                // P4: bad component -> ZERO
		{"<1,2,3", Vector{1, 2, 3}},          // P4/P10: no closing '>'
		{"< 1.5 , 2 , 3 >", Vector{}},        // P7: space BEFORE comma -> ZERO
		{"<1,2>", Vector{}},                  // P7: missing component
		{"<1,,3>", Vector{}},                 // P7: empty component
		{"<0x10,2,3>", Vector{16, 2, 3}},     // P7: hex component
		{"<1e2,2,3>", Vector{100, 2, 3}},     // P8: exponent
		{"  <1,2,3>", Vector{}},              // P8: leading whitespace -> ZERO
		{"<1 2,3>", Vector{}},                // P8: missing comma
		{"<1,2,3.5junk>", Vector{1, 2, 3.5}}, // P10: junk after last float
		{"<1,2,>", Vector{}},                 // P10: empty last component
		{"<+1,-2,3>", Vector{1, -2, 3}},      // P10: signs
		{"<1, 2,3>", Vector{1, 2, 3}},        // P11: space AFTER comma is fine
		{"<1 ,2,3>", Vector{}},               // P11: space before comma
		{"< 1,2,3>", Vector{1, 2, 3}},        // P11: space after '<' is fine
		{"<1,2, 3>", Vector{1, 2, 3}},        // P11: space before last comp
		{"<1,2,3 >", Vector{1, 2, 3}},        // P12: space before '>' (ignored tail)
		{"<-0x10,2,3>", Vector{-16, 2, 3}},   // P12: sign+hex
		{"<.5,2,3>", Vector{0.5, 2, 3}},      // P12: bare .5
		{"", Vector{}},
		{"1,2,3", Vector{}}, // no '<'
		// A dangling exponent marker belongs to the number (U5, measured
		// 2026-12-13): the ',' after it is the separator.
		{"<1e,2,3>", Vector{1, 2, 3}},
		{"<1e+,2,3>", Vector{1, 2, 3}},
		{"<1.5E,2,3>", Vector{1.5, 2, 3}},
		{"<1.5e-,2,3>", Vector{1.5, 2, 3}},
		{"<0x1p,2,3>", Vector{1, 2, 3}},
		{"<1.5ee,2,3>", Vector{}}, // one marker only
		{"<1x,2,3>", Vector{}},
		{"<1,2,3e>", Vector{1, 2, 3}},
	}
	for _, c := range vcases {
		if got := AsVector(String(c.s)); got != c.want {
			t.Errorf("AsVector(%q) = %v, want %v", c.s, got, c.want)
		}
	}
	// P8: inf component; P12: nan component (compare fields, NaN != NaN).
	if got := AsVector(String("<inf,2,3>")); !math.IsInf(float64(got.X), 1) || got.Y != 2 || got.Z != 3 {
		t.Errorf("AsVector(\"<inf,2,3>\") = %v, want <Inf,2,3>", got)
	}
	if got := AsVector(String("<nan,2,3>")); !math.IsNaN(float64(got.X)) || got.Y != 2 || got.Z != 3 {
		t.Errorf("AsVector(\"<nan,2,3>\") = %v, want <NaN,2,3>", got)
	}

	ident := Quaternion{S: 1}
	rcases := []struct {
		s    string
		want Quaternion
	}{
		{"<1,2,3,4>junk", Quaternion{1, 2, 3, 4}}, // P9: trailing junk
		{"<1,2,3,4", Quaternion{1, 2, 3, 4}},      // P9: no closing '>'
		{"<1,2,3,4,5>", Quaternion{1, 2, 3, 4}},   // P9: extra component
		{"bogus", ident},                          // P9: invalid -> identity
		{"<1,2,3>", ident},                        // missing 4th component
	}
	for _, c := range rcases {
		if got := AsQuaternion(String(c.s)); got != c.want {
			t.Errorf("AsQuaternion(%q) = %v, want %v", c.s, got, c.want)
		}
	}
}
