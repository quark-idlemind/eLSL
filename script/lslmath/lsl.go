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

// Negative zero.  Where IEEE 754 passes a -0 argument through to a -0 result,
// SL mostly does not, and the sign is observable: (string) prints "-0.000000".
// Measured in SL 2026-12-13 (LOCAL/explore/euler-dataset/probe2):
//
//	llSin(-0.0), llTan(-0.0)            0.0     (IEEE: -0.0)
//	llAtan2(-0.0, x), x > 0 or +0.0     0.0     (IEEE: -0.0)
//	llAtan2(-0.0, -0.0)                 -PI     (as IEEE)
//	llPow(-0.0, y), y > 0, odd y too    0.0     (IEEE: -0.0 for odd integer y)
//	llFabs(-0.0)                        -0.0    (IEEE: 0.0)
//	llAsin(-0.0), llSqrt(-0.0)          -0.0    (as IEEE)
//
// A result that is -0.0 because a tiny negative value underflowed keeps its
// sign, as IEEE says: llAtan2(-1e-38, 1e30) and llPow(-1e-30, 3.0) are -0.0.
// The rule is about a -0 ARGUMENT only.

// LLSin is llSin for arguments below 2^63 in size.  Beyond that SL, which
// behaves like the x87 fsin instruction, returns the argument itself, and
// from about 1e9 on its argument reduction is no longer exact; this does not
// model either.
func LLSin(x float32) float32 {
	if x == 0 {
		return 0 // +0 for -0, see above
	}
	return float32(math.Sin(float64(x)))
}

// LLCos is llCos, with the same limits as LLSin.
func LLCos(x float32) float32 { return float32(math.Cos(float64(x))) }

// LLTan is llTan, with the same limits as LLSin.
func LLTan(x float32) float32 {
	if x == 0 {
		return 0 // +0 for -0, see above
	}
	return float32(math.Tan(float64(x)))
}

// LLRound is llRound before the conversion to integer: floor(x + 0.5), with
// the addition done in FLOAT32, so that it rounds -- measured in SL
// 2026-12-13 (B-F1, C98):
//
//	llRound(0.49999997)  1          0.49999997 + 0.5 is a tie, rounds to 1.0
//	llRound(8388609.0)   8388610    8388609.5 has no float32; ties to even
//	llRound(-8388609.0)  -8388608
//	llRound(16777213.0)  16777214
//
// Halves go toward +infinity (llRound(-2.5) is -2).  The caller converts the
// result to an integer with SL's out-of-range rule.
func LLRound(x float32) float32 {
	return float32(math.Floor(float64(x + 0.5)))
}

// FloatLE and FloatGE are SL's float `<=` and `>=`.  SL computes `a <= b` as
// !(a > b) and `a >= b` as !(a < b), so with a NaN operand both are TRUE,
// where IEEE 754 makes every ordered comparison with a NaN false; `<` and `>`
// are IEEE's (false with a NaN).  Measured in SL 2026-12-13 (A-F4, C97), with
// NaN on the left and on both sides:
//
//	NaN >= 1.0  1     NaN <= 1.0  1     NaN >= NaN  1     NaN <= NaN  1
//	NaN <  1.0  0     NaN >  1.0  0
//
// For non-NaN operands the two definitions agree.  Every consequence for the
// optimizer follows from the two identities, which hold for every value:
// !(a < b) is exactly a >= b, and !(a > b) is exactly a <= b.
func FloatLE(a, b float64) bool { return !(a > b) }

// FloatGE is SL's float `>=`; see FloatLE.
func FloatGE(a, b float64) bool { return !(a < b) }

// VectorDivisor is what SL multiplies a vector by to divide it by f: SL
// computes `v / f` as `v * (1/f)`, with the reciprocal rounded to FLOAT32
// (A-F3, C96, measured in SL 2026-12-13).  So `<49,0,0> / 7.0` has an x of
// 7.0000005, not 7.0: 1/7 rounds to 0.14285715, and 49 times that rounds up.
// The float32 rounding is what the denormal case shows --
// `<3, 1e-30, 1e30> / 7.346840e-40` is infinite in EVERY component in SL,
// because 1/7.3e-40 overflows float32 before 1e-30 multiplies it, where a
// double reciprocal would leave the middle component finite.
//
// f is the divisor as SL holds it, already narrowed to float32; a divisor of
// zero is a Math Error in SL (D65), which is the caller's to raise.
func VectorDivisor(f float32) float32 { return 1 / f }

// LLFabs is llFabs, which keeps the sign of a zero.
func LLFabs(x float64) float64 {
	if x == 0 {
		return x
	}
	return math.Abs(x)
}

// LLAtan2 is llAtan2, in double precision; the caller narrows the result.
func LLAtan2(y, x float64) float64 {
	if y == 0 && (x > 0 || (x == 0 && !math.Signbit(x))) {
		return 0 // +0 for y = -0, see above
	}
	if math.IsInf(y, 0) && math.IsInf(x, 0) {
		return math.NaN() // SL: NaN for every sign combination (B-F3)
	}
	return math.Atan2(y, x)
}

// LLPow is llPow, in double precision; the caller narrows the result.  SL
// does not implement IEEE 754's "x^0 = 1" or "1^y = 1" for non-finite
// arguments: NaN in either argument gives NaN, and so does |base| = 1 with an
// infinite exponent (measured 2026-06-29, D28/D29).
func LLPow(base, exp float64) float64 {
	if math.IsNaN(base) || math.IsNaN(exp) || (math.IsInf(exp, 0) && math.Abs(base) == 1) {
		return math.NaN()
	}
	if base == 0 && exp > 0 {
		return 0 // +0 for base -0, see above
	}
	if math.IsInf(base, -1) && exp < 0 {
		return 0 // +0, not IEEE's -0 for an odd integer exp (B-F4)
	}
	return math.Pow(base, exp)
}
