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

func LLVecNorm(v Vector) Vector {
	mag := vecMag(v)
	// SL returns <0,0,0> when the magnitude is zero or NaN (D31).  !(mag > 0)
	// catches both.  An INFINITE magnitude is not special: llVecNorm of
	// <inf,1,0> is <NaN,0,0> -- inf/inf, 1/inf, 0/inf (measured 2026-12-13).
	if !(mag > 0) {
		return Vector{}
	}
	return Vector{
		X: Float(float64(v.X) / mag),
		Y: Float(float64(v.Y) / mag),
		Z: Float(float64(v.Z) / mag),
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
// axis (axis is normalized first).  A zero axis yields the identity.
func LLAxisAngle2Rot(axis Vector, angle Float) Quaternion {
	ax, ay, az := float64(axis.X), float64(axis.Y), float64(axis.Z)
	mag := math.Sqrt(ax*ax + ay*ay + az*az)
	if mag == 0 {
		return Quaternion{S: 1}
	}
	ax, ay, az = ax/mag, ay/mag, az/mag
	half := float64(angle) / 2
	s := math.Sin(half)
	return Quaternion{X: Float(ax * s), Y: Float(ay * s), Z: Float(az * s), S: Float(math.Cos(half))}
}

// LLLinear2sRGB / LLsRGB2Linear apply the standard sRGB transfer function and
// its inverse per vector component (in-world confirmed 2026-06-15).
func LLLinear2sRGB(v Vector) Vector {
	return Vector{X: Float(linear2sRGB(float64(v.X))), Y: Float(linear2sRGB(float64(v.Y))), Z: Float(linear2sRGB(float64(v.Z)))}
}

func LLsRGB2Linear(v Vector) Vector {
	return Vector{X: Float(sRGB2Linear(float64(v.X))), Y: Float(sRGB2Linear(float64(v.Y))), Z: Float(sRGB2Linear(float64(v.Z)))}
}

func linear2sRGB(c float64) float64 {
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func sRGB2Linear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}
