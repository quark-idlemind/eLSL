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
