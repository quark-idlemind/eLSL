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

// TestLLEuler2Rot checks LLEuler2Rot against Second Life itself.
//
// EVERY want value here was MEASURED on the live grid on 2026-07-28
// (LOCAL/explore/raw-euler-testtable-2026-07-28.txt, probe
// verify-euler-testtable.lsl, pasted raw so nothing folded it).  The previous
// table was partly derived from this implementation, which is how a wrong
// algorithm stayed green for so long -- three of its entries turned out to
// disagree with the grid, and its exact-zero entries were artifacts of a
// snapUnit call rather than anything Second Life does.  Re-derive from the grid
// if this ever needs extending; do not paste in what the code prints.
//
// The criterion is ABSOLUTE error, not ULP.  A rotation component is a number
// in [-1, 1], so what matters is its error relative to unit magnitude; ULP
// shrinks near zero and reports a component that is 1e-07 away from zero as
// hundreds of millions of ULP while it is in fact as close as a float32 can
// reasonably get.  Signs must match exactly -- getting those wrong is a
// different rotation, and was the actual bug (D53d).
func TestLLEuler2Rot(t *testing.T) {
	type vec3 = [3]float32

	// two ULP at unit magnitude
	const tol = 2 * (1.0 / (1 << 23))

	cases := []struct {
		in   vec3
		want Quaternion
	}{
		{in: vec3{0, 0, 0}, want: Quaternion{0.0, 0.0, 0.0, 1.0}},
		{in: vec3{3.1415928, 0, 0}, want: Quaternion{1.0, 0.0, 0.0, 0.0}},
		{in: vec3{6.2831856, 6.2831856, 6.2831856}, want: Quaternion{0.0, 0.0, 0.0, 1.0}},
		{in: vec3{1.5707964, 0, 0}, want: Quaternion{0.7071067690849304, 0.0, 0.0, 0.7071067690849304}},
		{in: vec3{0, 1.5707964, 0}, want: Quaternion{0.0, 0.7071067690849304, 0.0, 0.7071067690849304}},
		{in: vec3{0, 0, 1.5707964}, want: Quaternion{0.0, 0.0, 0.7071067690849304, 0.7071067690849304}},
		{in: vec3{0.1, 1.5707964, 0}, want: Quaternion{0.03534061089158058, 0.7062230706214905, 0.03534061089158058, 0.7062230706214905}},
		{in: vec3{0, -1.5707964, 0}, want: Quaternion{0.0, -0.7071067690849304, 0.0, 0.7071067690849304}},
		{in: vec3{0.5, 1.5707964, 0.5}, want: Quaternion{0.33900508284568787, 0.6205446124076843, 0.33900508284568787, 0.6205445528030396}},
		{in: vec3{-0.1, -0.2, -0.30000002}, want: Quaternion{-0.03427079692482948, -0.10602051019668579, -0.14357218146324158, 0.9833474159240723}},
		{in: vec3{1.0, -1.0, 1.0}, want: Quaternion{0.16751877963542938, -0.5709415078163147, 0.1675187647342682, 0.7860665917396545}},
		{in: vec3{4.5, 0, 0}, want: Quaternion{-0.7780731916427612, 0.0, 0.0, 0.6281736493110657}},
		{in: vec3{10.0, -20.0, 30.0}, want: Quaternion{-0.5108982920646667, -0.6404592394828796, 0.24153338372707367, 0.5200543999671936}},
		{in: vec3{-10.0, -0.5, 0.5}, want: Quaternion{0.882867157459259, -0.2978638708591461, -0.16186897456645966, 0.3249940574169159}},
		{in: vec3{0.785398, 0.52359904, 0.392699}, want: Quaternion{0.40919071435928345, 0.16240926086902618, 0.27124103903770447, 0.8559290170669556}},
	}
	for _, c := range cases {
		got := LLEuler2Rot(c.in)
		for _, p := range []struct {
			name      string
			got, want float32
		}{
			{"X", got.X, c.want.X},
			{"Y", got.Y, c.want.Y},
			{"Z", got.Z, c.want.Z},
			{"S", got.S, c.want.S},
		} {
			if d := p.got - p.want; d > tol || d < -tol {
				t.Errorf("LLEuler2Rot(%v) %s: got %g, want %g (grid), off by %g > %g",
					c.in, p.name, p.got, p.want, d, tol)
			}
			if p.got != 0 && p.want != 0 && (p.got < 0) != (p.want < 0) {
				t.Errorf("LLEuler2Rot(%v) %s: SIGN differs from the grid: got %g, want %g",
					c.in, p.name, p.got, p.want)
			}
		}
	}
}
