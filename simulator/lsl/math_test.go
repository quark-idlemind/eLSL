package lsl

import (
	"math"
	"testing"
)

// TestLLModPow checks SL's unsigned-32-bit llModPow semantics, ground-truthed
// in-world (see ../Fix-Plan.md item 2.1).
// TestLLLogNonPositive checks SL's llLog/llLog10 semantics for x <= 0:
// they return 0 instead of -Inf/NaN (see ../Fix-Plan.md item 2.4).
func TestLLLogNonPositive(t *testing.T) {
	if got := LLLog(0); got != 0 {
		t.Errorf("LLLog(0) = %v, want 0", got)
	}
	if got := LLLog(-1); got != 0 {
		t.Errorf("LLLog(-1) = %v, want 0", got)
	}
	if got := LLLog10(0); got != 0 {
		t.Errorf("LLLog10(0) = %v, want 0", got)
	}
	if got := LLLog10(-1); got != 0 {
		t.Errorf("LLLog10(-1) = %v, want 0", got)
	}
}

func TestLLModPow(t *testing.T) {
	cases := []struct {
		base, exp, mod Integer
		want           Integer
	}{
		{2, -1, 5, 3},
		{2, 3, -5, 8},
		{2, -1, 7, 1},
		{3, -1, 7, 6},
		{-2, 2, 5, 1},
		{-2, 3, 5, 4},
		{123456, 789, 1000007, 699375},
		{2, 31, 3, 2},
	}
	for _, c := range cases {
		got := LLModPow(c.base, c.exp, c.mod)
		if got != c.want {
			t.Errorf("LLModPow(%d, %d, %d) = %d, want %d", c.base, c.exp, c.mod, got, c.want)
		}
	}
}

// TestSLFloatToInt checks SL's (integer)/llFloor/llCeil/llRound saturation:
// NaN or any value outside the int32 range yields INT_MIN, not Go's
// implementation-defined (amd64-clamping) float->int32 conversion. The
// 2147483647.0 case is the float32 boundary: it is not exactly
// representable and rounds up to 2^31, one past INT_MAX (Report3,
// sl_bench/verify-int32max-float.lsl).
func TestSLFloatToInt(t *testing.T) {
	cases := []struct {
		name string
		f    Float
		want Integer
	}{
		{"NaN", Float(math.NaN()), -2147483648},
		{"+Inf", Float(math.Inf(1)), -2147483648},
		{"-Inf", Float(math.Inf(-1)), -2147483648},
		{"in range", 42.7, 42},
		{"in range negative", -42.7, -42},
		{"int32 max as float32 rounds to 2^31", 2147483647.0, -2147483648},
		{"int32 min", -2147483648.0, -2147483648},
	}
	for _, c := range cases {
		if got := SLFloatToInt(c.f); got != c.want {
			t.Errorf("SLFloatToInt(%v) = %d, want %d", c.f, got, c.want)
		}
	}
}

// TestLLFloorCeilRoundInt32Boundary checks llFloor/llCeil/llRound saturate
// to INT_MIN at the float32 INT_MAX boundary, matching (integer) cast
// (Report3, sl_bench/verify-int32max-float.lsl).
func TestLLFloorCeilRoundInt32Boundary(t *testing.T) {
	f := Float(2147483647.0)
	if got := LLFloor(f); got != -2147483648 {
		t.Errorf("LLFloor(%v) = %d, want -2147483648", f, got)
	}
	if got := LLCeil(f); got != -2147483648 {
		t.Errorf("LLCeil(%v) = %d, want -2147483648", f, got)
	}
	if got := LLRound(f); got != -2147483648 {
		t.Errorf("LLRound(%v) = %d, want -2147483648", f, got)
	}
}
