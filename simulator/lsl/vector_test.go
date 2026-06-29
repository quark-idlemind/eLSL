package lsl

import (
	"math"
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
