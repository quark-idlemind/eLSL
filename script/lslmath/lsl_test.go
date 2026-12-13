package lslmath

import (
	"math"
	"testing"
)

// f32bits returns the raw bits of a float32.
func f32bits(f float32) uint32 { return math.Float32bits(f) }

// ulpDiff returns the absolute ULP distance between two float32 values.
// Treats +0 and -0 as equal (both map to bit 0 on the sign-magnitude scale).
func ulpDiff(a, b float32) uint32 {
	ai, bi := int32(f32bits(a)), int32(f32bits(b))
	// Convert from sign-magnitude to two's-complement ordering.
	if ai < 0 {
		ai = -2147483648 - ai
	}
	if bi < 0 {
		bi = -2147483648 - bi
	}
	d := ai - bi
	if d < 0 {
		return uint32(-d)
	}
	return uint32(d)
}

func checkF32(t *testing.T, label string, got, want float32, maxULP uint32) {
	t.Helper()
	wantNaN := math.IsNaN(float64(want))
	gotNaN := math.IsNaN(float64(got))
	if wantNaN {
		if !gotNaN {
			t.Errorf("%s: want NaN, got %v (0x%08x)", label, got, f32bits(got))
		}
		return
	}
	if gotNaN {
		t.Errorf("%s: got NaN, want %v (0x%08x)", label, want, f32bits(want))
		return
	}
	d := ulpDiff(got, want)
	if d > maxULP {
		t.Errorf("%s: got %v (0x%08x), want %v (0x%08x), diff %d ULP",
			label, got, f32bits(got), want, f32bits(want), d)
	}
}

var nan32 = float32(math.NaN())

// TestLLAcos: no domain clamping; |x| > 1 returns NaN from acosf.
func TestLLAcos(t *testing.T) {
	cases := []struct{ in, want float32 }{
		{-1.0, 3.1415928},
		{-1.0000002, nan32}, // NOT clamped
		{0, 1.5707964},
		{1.0, 0},
		{1.0000002, nan32}, // NOT clamped
	}
	for _, c := range cases {
		checkF32(t, "LLAcos", LLAcos(c.in), c.want, 0)
	}
}

// TestLLAsin: neither bound is clamped; |x| > 1 returns NaN from asinf.
func TestLLAsin(t *testing.T) {
	cases := []struct{ in, want float32 }{
		{-1.0, -1.5707964},
		{-1.0000002, nan32}, // NOT clamped
		{0, 0},
		{1.0, 1.5707964},
		{1.0000002, nan32}, // NOT clamped
	}
	for _, c := range cases {
		checkF32(t, "LLAsin", LLAsin(c.in), c.want, 0)
	}
}

// TestLLCos allows 1 ULP for platform trig differences.
func TestLLCos(t *testing.T) {
	cases := []struct {
		in, want float32
		ulp      uint32
	}{
		{0, 1.0, 0},
		{1.0, 0.54030228, 0},
		// cos(HALF_PI): LSL gives -4.3711388e-8; Go may differ by 1 ULP.
		{1.5707964, -0.000000043711388, 1},
		{3.1415928, -1.0, 0},
		// 3*PI/2: 1 ULP platform difference observed.
		{4.7123888, 0.00000001192488, 1},
		{6.2831856, 1.0, 0},
		{1000.0, 0.56237908, 0},
	}
	for _, c := range cases {
		checkF32(t, "LLCos", LLCos(c.in), c.want, c.ulp)
	}
}

func TestLLSin(t *testing.T) {
	cases := []struct {
		in, want float32
		ulp      uint32
	}{
		{0, 0, 0},
		{1.0, 0.84147096, 0},
		{1.5707964, 1.0, 0},
		{3.1415928, -0.000000087422776, 0},
		{4.7123888, -1.0, 0},
		// TWO_PI and 1000: 1 ULP platform difference observed.
		{6.2831856, 0.00000017484554, 1},
		{1000.0, 0.8268796, 1},
	}
	for _, c := range cases {
		checkF32(t, "LLSin", LLSin(c.in), c.want, c.ulp)
	}
}

func TestLLTan(t *testing.T) {
	cases := []struct {
		in, want float32
		ulp      uint32
	}{
		{0, 0, 0},
		// tan(1.0): 1 ULP platform difference observed.
		{1.0, 1.5574078, 1},
		{1.5707964, -22877332.0, 0},
		{4.7123888, -83858280.0, 0},
		{3.1415928, 0.000000087422776, 0},
		// TWO_PI: 1 ULP platform difference (same root as sin).
		{6.2831856, 0.00000017484554, 1},
		{1000.0, 1.4703242, 0},
	}
	for _, c := range cases {
		checkF32(t, "LLTan", LLTan(c.in), c.want, c.ulp)
	}
}

func TestLLLog(t *testing.T) {
	cases := []struct{ in, want float32 }{
		{0, 0},
		{-1.0, 0},
		{1.0, 0},
		{float32(math.NaN()), 0}, // NaN -> 0: SL treats NaN as non-positive (D30)
		{2.7182818, 0.99999992},
		{1000.0, 6.9077552},
	}
	for _, c := range cases {
		checkF32(t, "LLLog", LLLog(c.in), c.want, 0)
	}
}

func TestLLLog10(t *testing.T) {
	cases := []struct {
		in, want float32
		ulp      uint32
	}{
		{0, 0, 0},
		{-1.0, 0, 0},
		{1.0, 0, 0},
		{float32(math.NaN()), 0, 0}, // NaN -> 0 (D30)
		{1000.0, 3.0, 0},
		// log10(e).  The want used to be 0.43429448 (0x3ede5bd9) with ulp: 1,
		// described as "1 ULP platform difference observed".  It was not a
		// platform difference: measured in-world 2026-07-28, SL returns
		// 0x3ede5bd8, which is what this implementation already computes.  The
		// tolerance was hiding a wrong EXPECTATION -- exactly the failure mode
		// where both machines pass and neither is checked against the grid.
		// Checked on arm64 as well: it also produces 0x3ede5bd8, so nothing
		// contracts inside the Log polynomial and no tolerance is needed.
		// Exact on both architectures and equal to the grid.
		{2.7182818, 0.43429446, 0},
	}
	for _, c := range cases {
		checkF32(t, "LLLog10", LLLog10(c.in), c.want, c.ulp)
	}
}

// TestLLRound pins llRound's float32 addition (B-F1, measured in SL
// 2026-12-13) and its halves-toward-+infinity rule.
func TestLLRound(t *testing.T) {
	for _, c := range []struct{ in, want float32 }{
		{0.49999997, 1},
		{8388609, 8388610},
		{16777215, 16777216},
		{-8388609, -8388608},
		{16777213, 16777214},
		{2.5, 3},
		{-2.5, -2},
		{-0.5, 0},
		{1.4, 1},
	} {
		if got := LLRound(c.in); got != c.want {
			t.Errorf("LLRound(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

// TestFloatLEGE pins SL's <= and >= with a NaN operand (A-F4, measured in SL
// 2026-12-13): TRUE, where IEEE says false.
func TestFloatLEGE(t *testing.T) {
	nan := math.NaN()
	for _, c := range []struct {
		a, b   float64
		le, ge bool
	}{
		{nan, 1, true, true},
		{nan, nan, true, true},
		{1, 2, true, false},
		{2, 1, false, true},
		{1, 1, true, true},
	} {
		if got := FloatLE(c.a, c.b); got != c.le {
			t.Errorf("FloatLE(%v, %v) = %v, want %v", c.a, c.b, got, c.le)
		}
		if got := FloatGE(c.a, c.b); got != c.ge {
			t.Errorf("FloatGE(%v, %v) = %v, want %v", c.a, c.b, got, c.ge)
		}
	}
}
