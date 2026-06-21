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
		{"0x", 0},      // 0x prefix, no hex digits
		{"  0x10", 0},  // leading whitespace -> decimal path -> reads "0" -> 0
		{"-0x10", 0},   // leading sign -> decimal path -> 0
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
