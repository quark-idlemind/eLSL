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

func LLFabs(f Float) Float {
	return Float(math.Abs(float64(f)))
}

func LLSqrt(f Float) Float {
	return Float(math.Sqrt(float64(f)))
}

func LLPow(base, exp Float) Float {
	return Float(math.Pow(float64(base), float64(exp)))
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
	return Integer(uint32(r))
}

func LLGenerateKey() Key {
	return Key(fmt.Sprintf("00000000-0000-0000-%04x-%012x",
		rand.Intn(0xFFFF), rand.Int63n(0xFFFFFFFFFFFF)))
}
