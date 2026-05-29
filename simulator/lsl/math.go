package lsl

import (
	"fmt"
	"math"
	"math/rand"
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
	return Integer(math.Floor(float64(f)))
}

func LLCeil(f Float) Integer {
	return Integer(math.Ceil(float64(f)))
}

func LLRound(f Float) Integer {
	// LSL rounds halves toward +infinity (floor(f+0.5)), not away from zero:
	// llRound(2.5)==3 but llRound(-2.5)==-2.
	return Integer(math.Floor(float64(f) + 0.5))
}

func LLLog(f Float) Float {
	return Float(math.Log(float64(f)))
}

func LLLog10(f Float) Float {
	return Float(math.Log10(float64(f)))
}

func LLSin(f Float) Float {
	return Float(math.Sin(float64(f)))
}

func LLCos(f Float) Float {
	return Float(math.Cos(float64(f)))
}

func LLTan(f Float) Float {
	return Float(math.Tan(float64(f)))
}

func LLAsin(f Float) Float {
	return Float(math.Asin(float64(f)))
}

func LLAcos(f Float) Float {
	return Float(math.Acos(float64(f)))
}

func LLAtan2(y, x Float) Float {
	return Float(math.Atan2(float64(y), float64(x)))
}

func LLFrand(mag Float) Float {
	return Float(rand.Float64() * float64(mag))
}

func LLModPow(base, exp, mod Integer) Integer {
	b, e, m := int64(base), int64(exp), int64(mod)
	if m == 0 {
		return 0
	}
	result := int64(1)
	b = b % m
	for e > 0 {
		if e%2 == 1 {
			result = (result * b) % m
		}
		e /= 2
		b = (b * b) % m
	}
	return Integer(result)
}

func LLGenerateKey() Key {
	return Key(fmt.Sprintf("00000000-0000-0000-%04x-%012x",
		rand.Intn(0xFFFF), rand.Int63n(0xFFFFFFFFFFFF)))
}
