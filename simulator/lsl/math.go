package lsl

import (
	"fmt"
	"math"
	"math/big"
	"math/rand"

	"github.com/quark-idlemind/elsl/script/lslmath"
)

func LLAbs(i Integer) Integer {
	if i < 0 {
		return -i
	}
	return i
}

func LLFabs(f Float) Float {
	return Float(lslmath.LLFabs(float64(f)))
}

func LLSqrt(f Float) Float {
	// A domain error (f < 0) yields a sign-bit-SET NaN, matching glibc sqrt and
	// live SL (llSqrt(-1) prints "-nan" through llList2CSV; verified live
	// 2026-06-20, explore/exp-d3-verify2.lsl).  Go's math.Sqrt(-1) returns a
	// sign-clear NaN, so set the sign explicitly.  The word-form output stays
	// "NaN" regardless; only the CSV glibc path observes the sign.
	if f < 0 {
		return Float(math.Copysign(math.NaN(), -1))
	}
	return Float(math.Sqrt(float64(f)))
}

func LLPow(base, exp Float) Float {
	return Float(lslmath.LLPow(float64(base), float64(exp)))
}

func LLFloor(f Float) Integer {
	return SLFloatToInt(Float(math.Floor(float64(f))))
}

func LLCeil(f Float) Integer {
	return SLFloatToInt(Float(math.Ceil(float64(f))))
}

func LLRound(f Float) Integer {
	// floor(f + 0.5) with the addition in float32; see lslmath.LLRound.
	return SLFloatToInt(Float(lslmath.LLRound(float32(f))))
}

// LLLog matches SL: llLog(x) returns 0 for x <= 0 instead of -Inf/NaN.
func LLLog(f Float) Float {
	return Float(lslmath.LLLog(float32(f)))
}

// LLLog10 matches SL: llLog10(x) returns 0 for x <= 0 instead of -Inf/NaN.
func LLLog10(f Float) Float {
	return Float(lslmath.LLLog10(float32(f)))
}

// x87Pi is pi as the x87 trigonometric instructions have it: 66 bits, a third
// of them a double cannot hold.  SL computes llSin, llCos and llTan with those
// instructions, whose reduction of the argument by this pi is what makes a large
// argument drift (measured 2026-12-22, seven arguments from 4e13 to 4e18 of
// fuzz.py math 5001 to 5400 bit for bit; 65 bits fit none of them).
var x87Pi = func() *big.Float {
	m, _ := new(big.Int).SetString("3243f6a8885a308d3", 16) // pi * 2^64
	return new(big.Float).SetPrec(256).SetMantExp(new(big.Float).SetInt(m), -64)
}()

// x87Limit is 2^63: an argument of this size or more is returned untouched.
const x87Limit = 1 << 63

// x87Exact is the size below which 66 bits of pi or more make no difference to a
// float32 result.
const x87Exact = 1e8

// sinCosX87 is the sine and cosine of x, x87Exact <= |x| < x87Limit.
func sinCosX87(x float32) (sin, cos float64) {
	half := new(big.Float).Quo(x87Pi, big.NewFloat(2))
	r := new(big.Float).SetPrec(256).SetFloat64(float64(x))
	q, _ := new(big.Float).SetPrec(256).Quo(r, half).Float64()
	k := new(big.Int)
	big.NewFloat(math.RoundToEven(q)).Int(k)
	r.Sub(r, new(big.Float).SetPrec(256).Mul(half, new(big.Float).SetInt(k)))
	f, _ := r.Float64()
	sin, cos = math.Sincos(f)
	switch new(big.Int).And(k, big.NewInt(3)).Int64() {
	case 1:
		sin, cos = cos, -sin
	case 2:
		sin, cos = -sin, -cos
	case 3:
		sin, cos = -cos, sin
	}
	return sin, cos
}

// x87Trig is exact below x87Exact, x itself from x87Limit on, and large(sin, cos)
// of the x87 reduction in between.
func x87Trig(f Float, exact func(float32) float32, large func(sin, cos float64) float64) Float {
	x := float32(f)
	switch a := math.Abs(float64(x)); {
	case a >= x87Limit && !math.IsInf(a, 0):
		return f
	case a >= x87Exact && a < x87Limit:
		return Float(large(sinCosX87(x)))
	}
	return Float(exact(x))
}

func LLSin(f Float) Float {
	return x87Trig(f, lslmath.LLSin, func(sin, _ float64) float64 { return sin })
}

func LLCos(f Float) Float {
	return x87Trig(f, lslmath.LLCos, func(_, cos float64) float64 { return cos })
}

func LLTan(f Float) Float {
	return x87Trig(f, lslmath.LLTan, func(sin, cos float64) float64 { return sin / cos })
}

func LLAsin(f Float) Float {
	return Float(lslmath.LLAsin(float32(f)))
}

func LLAcos(f Float) Float {
	return Float(lslmath.LLAcos(float32(f)))
}

func LLAtan2(y, x Float) Float {
	return Float(lslmath.LLAtan2(float64(y), float64(x)))
}

func LLFrand(mag Float) Float {
	return Float(rand.Float64() * float64(mag))
}

// LLModPow matches Second Life's behavior: all three arguments are
// reinterpreted as uint32 (no signed reduction, no modular inverse for
// negative exponents -- they become huge positive exponents mod 2^32),
// and the uint32 result is reinterpreted as int32.
func LLModPow(base, exp, mod Integer) Integer {
	b := uint64(uint32(base))
	e := uint64(uint32(exp))
	m := uint64(uint32(mod))
	if m == 0 {
		return 0
	}
	if b == 0 {
		return 0 // SL gives 0, not 1, for 0^0 (B-F2)
	}
	r := uint64(1)
	b %= m
	for e > 0 {
		if e&1 == 1 {
			r = r * b % m
		}
		e >>= 1
		b = b * b % m
	}
	return Integer(uint32(r % m))
}

// LLGenerateKey returns a fully random 128-bit UUID.  Live SL fills ALL four
// groups randomly with NO RFC-4122 version/variant encoding (D13, verified live
// 2026-06-20: the version nibble took values 0/1/8/9/b/f and the variant nibble
// 2/3/4/6/b/d across a batch -- not v4's fixed 4 + 8/9/a/b).  So do NOT reuse the
// simulator's prim.NewUUID, which sets the v4 version/variant bits.
func LLGenerateKey() Key {
	var b [16]byte
	rand.Read(b[:]) //nolint:errcheck
	return Key(fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]))
}
