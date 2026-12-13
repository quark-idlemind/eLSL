package lsl

import (
	"fmt"
	"math"
	"math/rand"

	"github.com/quark-idlemind/elsl/script/lslmath"
)

func LLAbs(i Integer) Integer {
	if i < 0 {
		return -i
	}
	return i
}

// LLFabs keeps the sign of a zero: in world llFabs(-0.0) prints "-0.000000"
// (measured 2026-12-12, for a literal and for a variable), so SL's fabs is
// not IEEE fabs at zero.  Every other value is the absolute value.
func LLFabs(f Float) Float {
	if f == 0 {
		return f
	}
	return Float(math.Abs(float64(f)))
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
	b, e := float64(base), float64(exp)
	// SL does not implement the IEEE 754 special cases "x^0=1" or "1^y=1".
	// NaN in either argument propagates, and |base|==1 with infinite exp -> NaN.
	// Verified live 2026-06-29: pow(nan,0)=NaN, pow(1,inf)=NaN (D28/D29).
	if math.IsNaN(b) || math.IsNaN(e) {
		return Float(math.NaN())
	}
	if math.IsInf(e, 0) && math.Abs(b) == 1.0 {
		return Float(math.NaN())
	}
	return Float(math.Pow(b, e))
}

func LLFloor(f Float) Integer {
	return SLFloatToInt(Float(math.Floor(float64(f))))
}

func LLCeil(f Float) Integer {
	return SLFloatToInt(Float(math.Ceil(float64(f))))
}

func LLRound(f Float) Integer {
	// LSL rounds halves toward +infinity (floor(f+0.5)), not away from zero:
	// llRound(2.5)==3 but llRound(-2.5)==-2.
	return SLFloatToInt(Float(math.Floor(float64(f) + 0.5)))
}

// LLLog matches SL: llLog(x) returns 0 for x <= 0 instead of -Inf/NaN.
func LLLog(f Float) Float {
	return Float(lslmath.LLLog(float32(f)))
}

// LLLog10 matches SL: llLog10(x) returns 0 for x <= 0 instead of -Inf/NaN.
func LLLog10(f Float) Float {
	return Float(lslmath.LLLog10(float32(f)))
}

func LLSin(f Float) Float {
	return Float(lslmath.LLSin(float32(f)))
}

func LLCos(f Float) Float {
	return Float(lslmath.LLCos(float32(f)))
}

func LLTan(f Float) Float {
	return Float(lslmath.LLTan(float32(f)))
}

func LLAsin(f Float) Float {
	return Float(lslmath.LLAsin(float32(f)))
}

func LLAcos(f Float) Float {
	return Float(lslmath.LLAcos(float32(f)))
}

func LLAtan2(y, x Float) Float {
	return Float(math.Atan2(float64(y), float64(x)))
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
