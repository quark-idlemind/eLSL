package lslmath

import "math"

const LLPI float32 = 3.1415927 // 0x40490fdb

type Quaternion struct {
	X, Y, Z, S float32
}

func LLAcos(x float32) float32 {
	// LSL has no domain clamping; calls acosf directly → NaN for |x| > 1.
	return float32(math.Acos(float64(x)))
}

func LLAsin(x float32) float32 {
	// LSL does not clamp either bound; |x| > 1 returns NaN from asinf.
	return float32(math.Asin(float64(x)))
}

func LLLog(x float32) float32 {
	// SL returns 0 for any non-positive-real input, including NaN.
	// !(x > 0) catches negative, zero, AND NaN (NaN comparisons are false).
	if !(x > 0.0) {
		return 0.0
	}
	return float32(math.Log(float64(x)))
}

func LLLog10(x float32) float32 {
	if !(x > 0.0) {
		return 0.0
	}
	return float32(math.Log10(float64(x)))
}

func LLSin(x float32) float32 { return float32(math.Sin(float64(x))) }
func LLCos(x float32) float32 { return float32(math.Cos(float64(x))) }
func LLTan(x float32) float32 { return float32(math.Tan(float64(x))) }

// snapUnit clamps a sin/cos result to an exact {-1, 0, 1} when it is within
// eps of one of those values.  This corrects platform trig noise at multiples
// of PI/2 (e.g. cos(PI/2) = -4.37e-8 instead of 0 in Go's math library),
// so that Euler2Rot returns canonical results for exact-multiple-of-PI inputs.
// The threshold 1e-7 catches the observed noise floor without affecting any
// real rotation: a full angle of 2e-7 rad is below float32 resolution.
func snapUnit(x float32) float32 {
	const eps float32 = 1e-7
	if x > 1-eps {
		return 1
	}
	if x < -(1 - eps) {
		return -1
	}
	if x > -eps && x < eps {
		return 0
	}
	return x
}

func LLEuler2Rot(v [3]float32) Quaternion {
	ax := v[0] * 0.5
	ay := v[1] * 0.5
	az := v[2] * 0.5

	s1 := snapUnit(float32(math.Sin(float64(ax))))
	c1 := snapUnit(float32(math.Cos(float64(ax))))
	s2 := snapUnit(float32(math.Sin(float64(ay))))
	c2 := snapUnit(float32(math.Cos(float64(ay))))
	s3 := snapUnit(float32(math.Sin(float64(az))))
	c3 := snapUnit(float32(math.Cos(float64(az))))

	// ZYX: R = Rx*Ry*Rz, so Q = Qx * Qy * Qz
	q := Quaternion{
		X: s1*c2*c3 + c1*s2*s3,
		Y: c1*s2*c3 - s1*c2*s3,
		Z: c1*c2*s3 + s1*s2*c3,
		S: c1*c2*c3 - s1*s2*s3,
	}
	// LSL convention: S (scalar/W) must be non-negative.
	if q.S < 0 {
		q.X = -q.X
		q.Y = -q.Y
		q.Z = -q.Z
		q.S = -q.S
	}
	return q
}
