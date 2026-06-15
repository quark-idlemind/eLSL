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
