package lsl

import "testing"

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
