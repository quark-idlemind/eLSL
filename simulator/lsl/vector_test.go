package lsl

import (
	"math"
	"strconv"
	"testing"
)

// TestAxes2Rot checks the matrix-to-quaternion conversion for the
// orientation-preserving case (Fix-Plan.md item 2.18).
func TestAxes2Rot(t *testing.T) {
	got := LLAxes2Rot(Vector{X: 1}, Vector{Y: 1}, Vector{Z: 1})
	want := Quaternion{S: 1}
	if got != want {
		t.Errorf("LLAxes2Rot(<1,0,0>,<0,1,0>,<0,0,1>) = %v, want %v", got, want)
	}

	// 90 degree rotation about Z: fwd -> <0,1,0>, left -> <-1,0,0>, up unchanged.
	got = LLAxes2Rot(Vector{Y: 1}, Vector{X: -1}, Vector{Z: 1})
	want = Quaternion{Z: Float(math.Sqrt(0.5)), S: Float(math.Sqrt(0.5))}
	const eps = 1e-9
	if math.Abs(float64(got.X-want.X)) > eps || math.Abs(float64(got.Y-want.Y)) > eps ||
		math.Abs(float64(got.Z-want.Z)) > eps || math.Abs(float64(got.S-want.S)) > eps {
		t.Errorf("LLAxes2Rot(90deg about Z) = %v, want %v", got, want)
	}
}

// approxV / approxQ compare against the 5-decimal values captured from live SL.
func approxV(t *testing.T, label string, got Vector, x, y, z float64) {
	t.Helper()
	const tol = 1e-3
	if math.Abs(float64(got.X)-x) > tol || math.Abs(float64(got.Y)-y) > tol || math.Abs(float64(got.Z)-z) > tol {
		t.Errorf("%s = <%v, %v, %v>, want <%v, %v, %v>", label, got.X, got.Y, got.Z, x, y, z)
	}
}

func approxQ(t *testing.T, label string, got Quaternion, x, y, z, s float64) {
	t.Helper()
	const tol = 1e-3
	if math.Abs(float64(got.X)-x) > tol || math.Abs(float64(got.Y)-y) > tol ||
		math.Abs(float64(got.Z)-z) > tol || math.Abs(float64(got.S)-s) > tol {
		t.Errorf("%s = <%v, %v, %v, %v>, want <%v, %v, %v, %v>", label, got.X, got.Y, got.Z, got.S, x, y, z, s)
	}
}

// In-world confirmed (sl_bench/verify-pureB-rot.lsl, 2026-06-15).
func TestAxisAngle2Rot(t *testing.T) {
	approxQ(t, "z90", LLAxisAngle2Rot(Vector{Z: 1}, Float(math.Pi/2)), 0, 0, 0.70711, 0.70711)
	approxQ(t, "x180", LLAxisAngle2Rot(Vector{X: 1}, Float(math.Pi)), 1, 0, 0, 0)
}

func TestRot2FwdLeftUp(t *testing.T) {
	q := LLEuler2Rot(Vector{X: 0.3, Y: 0.5, Z: 0.7})
	approxV(t, "fwd", LLRot2Fwd(q), 0.67121, 0.72381, -0.15993)
	approxV(t, "left", LLRot2Left(q), -0.56535, 0.63941, 0.52109)
	approxV(t, "up", LLRot2Up(q), 0.47943, -0.25934, 0.83839)
}

func TestRotBetween(t *testing.T) {
	approxQ(t, "xy", LLRotBetween(Vector{X: 1}, Vector{Y: 1}), 0, 0, 0.70711, 0.70711)
	approxQ(t, "xz", LLRotBetween(Vector{X: 1}, Vector{Z: 1}), 0, -0.70711, 0, 0.70711)
	approxQ(t, "antiparallel", LLRotBetween(Vector{X: 1}, Vector{X: -1}), 0, 0, 1, 0)
	approxQ(t, "same", LLRotBetween(Vector{X: 1}, Vector{X: 1}), 0, 0, 0, 1)
}

// TestVecNormNaN verifies D31: llVecNorm of a vector with NaN component returns
// <0,0,0>, not <NaN,NaN,NaN>. Live SL confirmed 2026-06-29.
func TestVecNormNaN(t *testing.T) {
	nan := Float(math.NaN())
	got := LLVecNorm(Vector{X: nan, Y: 0, Z: 0})
	if got != (Vector{}) {
		t.Errorf("LLVecNorm(<NaN,0,0>) = %v, want <0,0,0>", got)
	}
	// Zero vector still returns zero vector.
	if got := LLVecNorm(Vector{}); got != (Vector{}) {
		t.Errorf("LLVecNorm(<0,0,0>) = %v, want <0,0,0>", got)
	}
}

// TestRot2AngleZeroQuat verifies D32: llRot2Angle(<0,0,0,0>) = 0 in live SL,
// not pi (as the acos formula gives). Fixed to use atan2(|xyz|, s) 2026-06-29.
func TestRot2AngleZeroQuat(t *testing.T) {
	if got := LLRot2Angle(Quaternion{}); got != 0 {
		t.Errorf("LLRot2Angle(<0,0,0,0>) = %v, want 0", got)
	}
	// Identity rotation <0,0,0,1> still gives 0.
	if got := LLRot2Angle(Quaternion{S: 1}); math.Abs(float64(got)) > 1e-6 {
		t.Errorf("LLRot2Angle(identity) = %v, want 0", got)
	}
}

func TestSRGB(t *testing.T) {
	approxV(t, "l2s", LLLinear2sRGB(Vector{X: 0.1, Y: 0.5, Z: 1.0}), 0.34919, 0.73536, 1.0)
	approxV(t, "s2l", LLsRGB2Linear(Vector{X: 0.1, Y: 0.5, Z: 1.0}), 0.01002, 0.21404, 1.0)
	approxV(t, "l2s-low", LLLinear2sRGB(Vector{X: 0.001, Y: 0.002, Z: 0.003}), 0.01292, 0.02584, 0.03876)
}

// TestRotBetweenAntiparallel pins llRotBetween(a, -a) against Second Life
// (measured 2026-12-13, D72): a 180 degree turn about the part of the x axis
// perpendicular to a, and about z for a on the x axis.
func TestRotBetweenAntiparallel(t *testing.T) {
	cases := []struct {
		a          Vector
		x, y, z, s float64
	}{
		{Vector{X: 1}, 0, 0, 1, 0},
		{Vector{X: -1}, 0, 0, 1, 0},
		{Vector{Y: 1}, 1, 0, 0, 0},
		{Vector{Y: -1}, 1, 0, 0, 0},
		{Vector{Z: 1}, 1, 0, 0, 0},
		{Vector{Z: -1}, 1, 0, 0, 0},
		{Vector{X: 1, Y: 1}, 0.70711, -0.70711, 0, 0},
		{Vector{X: 1, Z: 1}, 0.70711, 0, -0.70711, 0},
		{Vector{Y: 1, Z: 1}, 1, 0, 0, 0},
		{Vector{X: 1, Y: 1, Z: 1}, 0.81650, -0.40825, -0.40825, 0},
		{Vector{X: -1, Y: 1}, 0.70711, 0.70711, 0, 0},
		{Vector{Y: -1, Z: 1}, 1, 0, 0, 0},
		{Vector{X: 2}, 0, 0, 1, 0},
		{Vector{Z: 3}, 1, 0, 0, 0},
		{Vector{X: 1, Y: 2, Z: 3}, 0.96362, -0.14825, -0.22237, 0},
		{Vector{X: -1, Y: -2, Z: 3}, 0.96362, -0.14825, 0.22237, 0},
		{Vector{X: 0.001, Z: 1}, 1, 0, -0.00100, 0},
	}
	for _, c := range cases {
		neg := Vector{X: -c.a.X, Y: -c.a.Y, Z: -c.a.Z}
		got := LLRotBetween(c.a, neg)
		approxQ(t, "a="+formatVec(c.a), got, c.x, c.y, c.z, c.s)
		for _, f := range []Float{got.X, got.Y, got.Z, got.S} {
			if f == 0 && math.Signbit(float64(f)) {
				t.Errorf("a=%v: %v has a negative zero, which prints as -0.00000", c.a, got)
				break
			}
		}
	}
	// Nearly antiparallel (dot below -0.99999) is the antiparallel answer
	// too, with no negative zero (D74).
	near := []struct {
		a, b       Vector
		x, y, z, s float64
	}{
		{Vector{X: 1}, Vector{X: -1, Y: 0.0001}, 0, 0, 1, 0},
		{Vector{X: 1}, Vector{X: -1, Y: -0.0001}, 0, 0, 1, 0},
		{Vector{X: 1}, Vector{X: -1, Z: 0.0001}, 0, 0, 1, 0},
		{Vector{X: 1}, Vector{X: -1, Z: -0.0001}, 0, 0, 1, 0},
		{Vector{X: 1}, Vector{X: -1, Y: 0.0044}, 0, 0, 1, 0},
		{Vector{X: 1}, Vector{X: -1, Y: -0.0044}, 0, 0, 1, 0},
		{Vector{Y: 1}, Vector{X: 0.0001, Y: -1}, 1, 0, 0, 0},
		{Vector{Y: 1}, Vector{X: -0.0001, Y: -1}, 1, 0, 0, 0},
		{Vector{Z: 1}, Vector{Y: 0.0001, Z: -1}, 1, 0, 0, 0},
		{Vector{Z: 1}, Vector{X: -0.0001, Z: -1}, 1, 0, 0, 0},
		{Vector{X: -1}, Vector{X: 1, Y: 0.0001}, 0, 0, 1, 0},
		{Vector{X: -1}, Vector{X: 1, Z: -0.0001}, 0, 0, 1, 0},
		{Vector{X: 1, Y: 1}, Vector{X: -1, Y: -1, Z: 0.0001}, 0.70711, -0.70711, 0, 0},
		{Vector{X: 1, Z: 1}, Vector{X: -1, Y: 0.0001, Z: -1}, 0.70711, 0, -0.70711, 0},
	}
	for _, c := range near {
		got := LLRotBetween(c.a, c.b)
		approxQ(t, "near "+formatVec(c.a)+" "+formatVec(c.b), got, c.x, c.y, c.z, c.s)
		for _, f := range []Float{got.X, got.Y, got.Z, got.S} {
			if f == 0 && math.Signbit(float64(f)) {
				t.Errorf("a=%v b=%v: %v has a negative zero, which prints as -0.00000", c.a, c.b, got)
				break
			}
		}
	}
	// Nearly parallel is the identity, likewise.
	approxQ(t, "near-parallel", LLRotBetween(Vector{X: 1}, Vector{X: 1, Y: 0.0001}), 0, 0, 0, 1)
	approxQ(t, "near-parallel-neg", LLRotBetween(Vector{X: 1}, Vector{X: 1, Y: -0.004}), 0, 0, 0, 1)
	// Just outside the cut-off the general construction applies.
	approxQ(t, "edge-out", LLRotBetween(Vector{X: 1}, Vector{X: -1, Y: 0.0046}), 0, 0, 1, 0.0023032)
	// A zero vector agrees with the identity.
	approxQ(t, "zero", LLRotBetween(Vector{}, Vector{X: 1}), 0, 0, 0, 1)
}

func formatVec(v Vector) string {
	return strconv.FormatFloat(float64(v.X), 'g', -1, 32) + "," +
		strconv.FormatFloat(float64(v.Y), 'g', -1, 32) + "," +
		strconv.FormatFloat(float64(v.Z), 'g', -1, 32)
}

// TestRot2AxisAngleLastDigit: SL's axis and angle of llEuler2Rot(<0.3,0.5,0.7>)
// differ from the vector-length formulas in the last digit (D72).
func TestRot2AxisAngleLastDigit(t *testing.T) {
	q := LLEuler2Rot(Vector{X: 0.3, Y: 0.5, Z: 0.7})
	ax := LLRot2Axis(q)
	// The printed values are float(z * 1e6) at seven digits: 787513.0 and 958798.4.
	if got := float32(float64(ax.Z) * 1e6); got < 787512.97 || got > 787513.03 {
		t.Errorf("llRot2Axis(q).z * 1e6 = %v, want 787513.0", got)
	}
	if got := float32(float64(LLRot2Angle(q)) * 1e6); got < 958798.35 || got > 958798.45 {
		t.Errorf("llRot2Angle(q) * 1e6 = %v, want 958798.4", got)
	}
}

// TestRot2NonUnit: the helpers normalise first (D72).
func TestRot2NonUnit(t *testing.T) {
	r := Quaternion{X: 1, Y: 2, Z: 3, S: 4}
	approxV(t, "fwd", LLRot2Fwd(r), 0.13333, 0.93333, -0.33333)
	approxV(t, "left", LLRot2Left(r), -0.66667, 0.33333, 0.66667)
	approxV(t, "up", LLRot2Up(r), 0.73333, 0.13333, 0.66667)
	approxV(t, "axis", LLRot2Axis(r), 0.26726, 0.53452, 0.80178)
	if got := LLRot2Angle(Quaternion{S: -1}); got != 0 {
		t.Errorf("llRot2Angle(<0,0,0,-1>) = %v, want 0", got)
	}
	if got := LLAngleBetween(Quaternion{}, Quaternion{S: 1}); got != 0 {
		t.Errorf("llAngleBetween(<0,0,0,0>, <0,0,0,1>) = %v, want 0", got)
	}
}

// TestAxes2RotZero: zero axes are <1,0,0,0>, not <0,0,0.5,0> (D72); and the
// axes of a rotation give that rotation back, up to sign, in every branch of
// the conversion.
func TestAxes2RotZeroAndRoundTrip(t *testing.T) {
	if got := LLAxes2Rot(Vector{}, Vector{}, Vector{}); got != (Quaternion{X: 1}) {
		t.Errorf("llAxes2Rot of zero axes = %v, want <1,0,0,0>", got)
	}
	for _, e := range []Vector{
		{X: 0.3, Y: 0.5, Z: 0.7}, {X: 3, Y: 0.2, Z: 0.1}, {X: 0.1, Y: 3, Z: 0.2},
		{X: 0.1, Y: 0.2, Z: 3}, {X: 3.1, Y: 0, Z: 0}, {X: 0, Y: 3.1, Z: 0},
		{X: 0, Y: 0, Z: 3.1}, {X: 2, Y: 2, Z: 2}, {X: -2, Y: 1, Z: 2.5},
	} {
		q := LLEuler2Rot(e)
		got := LLAxes2Rot(LLRot2Fwd(q), LLRot2Left(q), LLRot2Up(q))
		d := float64(got.X*q.X + got.Y*q.Y + got.Z*q.Z + got.S*q.S)
		if math.Abs(math.Abs(d)-1) > 1e-5 {
			t.Errorf("llAxes2Rot of the axes of %v = %v (dot %v)", q, got, d)
		}
	}
}
