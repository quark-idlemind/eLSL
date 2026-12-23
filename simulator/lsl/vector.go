package lsl

import (
	"math"

	"github.com/quark-idlemind/elsl/script/lslmath"
)

// vecMag is the magnitude in double precision.  SL does not overflow where a
// float32 sum of squares would: llVecMag(<1e30,1e30,0>) is 1.414214e30 and
// llVecNorm(<1e20,0,0>) is <1,0,0> (measured 2026-12-13, audit finding K2,
// D71).
func vecMag(v Vector) float64 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	return math.Sqrt(x*x + y*y + z*z)
}

// LLVecNorm is v times the float32 reciprocal of its float32 length, or
// <0,0,0> when that length is no more than fpMagThreshold or is NaN (D31).
// Bit for bit in 483 random calls (measured 2026-12-22, fuzz.py math 5001 to
// 5400).  An INFINITE length is not special: llVecNorm of <inf,1,0> is
// <NaN,0,0> (measured 2026-12-13).
func LLVecNorm(v Vector) Vector {
	mag := float32(vecMag(v))
	if !(mag > fpMagThreshold) {
		return Vector{}
	}
	oo := float32(1) / mag
	return Vector{
		X: Float(mul32(float32(v.X), oo)),
		Y: Float(mul32(float32(v.Y), oo)),
		Z: Float(mul32(float32(v.Z), oo)),
	}
}

func LLVecMag(v Vector) Float {
	return Float(vecMag(v))
}

func LLVecDist(a, b Vector) Float {
	dx := float64(a.X - b.X)
	dy := float64(a.Y - b.Y)
	dz := float64(a.Z - b.Z)
	return Float(math.Sqrt(dx*dx + dy*dy + dz*dz))
}

func LLEuler2Rot(v Vector) Quaternion {
	q := lslmath.LLEuler2Rot([3]float32{float32(v.X), float32(v.Y), float32(v.Z)})
	return Quaternion{X: Float(q.X), Y: Float(q.Y), Z: Float(q.Z), S: Float(q.S)}
}

func LLRot2Euler(r Quaternion) Vector {
	v := lslmath.LLRot2Euler(lslmath.Quaternion{X: float32(r.X), Y: float32(r.Y), Z: float32(r.Z), S: float32(r.S)})
	return Vector{X: Float(v[0]), Y: Float(v[1]), Z: Float(v[2])}
}

func LLNormalizeRot(r Quaternion) Quaternion {
	mag := math.Sqrt(float64(r.X*r.X + r.Y*r.Y + r.Z*r.Z + r.S*r.S))
	if mag == 0 {
		return Quaternion{S: 1}
	}
	return Quaternion{
		X: Float(float64(r.X) / mag),
		Y: Float(float64(r.Y) / mag),
		Z: Float(float64(r.Z) / mag),
		S: Float(float64(r.S) / mag),
	}
}

// LLAxisAngle2Rot returns the quaternion for a rotation of angle radians about
// axis: the axis is normalised, multiplied by the sine of half the angle, and the
// whole normalised again, in float32 throughout.  An axis with no direction yields
// the identity.  Bit for bit in 563 random calls (measured 2026-12-22, fuzz.py rot
// 5001 to 5400).
func LLAxisAngle2Rot(axis Vector, angle Float) Quaternion {
	x, y, z, _ := normVec32(float32(axis.X), float32(axis.Y), float32(axis.Z))
	half := mul32(float32(angle), 0.5)
	s := float32(math.Sin(float64(half)))
	c := float32(math.Cos(float64(half)))
	x, y, z, w := normQuat(Quaternion{X: Float(mul32(x, s)), Y: Float(mul32(y, s)), Z: Float(mul32(z, s)), S: Float(c)})
	return Quaternion{X: Float(x), Y: Float(y), Z: Float(z), S: Float(w)}
}

// LLLinear2sRGB / LLsRGB2Linear apply the standard sRGB transfer function and
// its inverse per vector component, in float32 at every step, the exponent
// 1/2.4 and 2.4 included; only the power is taken in double.  Bit for bit in
// 2000 random components each (measured 2026-12-22, fuzz.py math 5001 to 5400).
func LLLinear2sRGB(v Vector) Vector {
	return Vector{X: linear2sRGB(v.X), Y: linear2sRGB(v.Y), Z: linear2sRGB(v.Z)}
}

func LLsRGB2Linear(v Vector) Vector {
	return Vector{X: sRGB2Linear(v.X), Y: sRGB2Linear(v.Y), Z: sRGB2Linear(v.Z)}
}

// sRGBGamma is the exponent of the sRGB transfer function.
const sRGBGamma = float32(2.4)

func pow32(x, y float32) float32 {
	return float32(math.Pow(float64(x), float64(y)))
}

func linear2sRGB(f Float) Float {
	c := float32(f)
	if c <= 0.0031308 {
		return Float(mul32(c, 12.92))
	}
	return Float(sub32(mul32(1.055, pow32(c, 1/sRGBGamma)), 0.055))
}

func sRGB2Linear(f Float) Float {
	c := float32(f)
	if c <= 0.04045 {
		return Float(c / 12.92)
	}
	return Float(pow32(add32(c, 0.055)/1.055, sRGBGamma))
}
