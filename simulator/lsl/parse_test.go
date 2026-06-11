package lsl

import (
	"math"
	"testing"
)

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
