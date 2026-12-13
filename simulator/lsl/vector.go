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

func LLRot2Angle(r Quaternion) Float {
	x, y, z, s := float64(r.X), float64(r.Y), float64(r.Z), float64(r.S)
	// Use atan2(|xyz|, s) which handles the zero quaternion correctly:
	// <0,0,0,0> -> atan2(0,0) = 0 matching live SL (D32).  The acos formula
	// gave 2*acos(0) = pi for the zero quaternion.
	xyz := math.Sqrt(x*x + y*y + z*z)
	return Float(2 * math.Atan2(xyz, s))
}

func LLRot2Axis(r Quaternion) Vector {
	x, y, z, s := float64(r.X), float64(r.Y), float64(r.Z), float64(r.S)
	sinA := math.Sqrt(1 - s*s)
	if sinA < 0.0005 {
		return Vector{Z: 1}
	}
	return Vector{
		X: Float(x / sinA),
		Y: Float(y / sinA),
		Z: Float(z / sinA),
	}
}

func LLAngleBetween(a, b Quaternion) Float {
	dot := float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) +
		float64(a.Z)*float64(b.Z) + float64(a.S)*float64(b.S)
	if dot > 1 {
		dot = 1
	} else if dot < -1 {
		dot = -1
	}
	return Float(2 * math.Acos(math.Abs(dot)))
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

// LLRot2Fwd / LLRot2Left / LLRot2Up return the local x/y/z axis rotated by q --
// the three columns of q's rotation matrix (in-world confirmed 2026-06-15).
func LLRot2Fwd(q Quaternion) Vector {
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.S)
	return Vector{X: Float(1 - 2*(y*y+z*z)), Y: Float(2 * (x*y + w*z)), Z: Float(2 * (x*z - w*y))}
}

func LLRot2Left(q Quaternion) Vector {
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.S)
	return Vector{X: Float(2 * (x*y - w*z)), Y: Float(1 - 2*(x*x+z*z)), Z: Float(2 * (y*z + w*x))}
}

func LLRot2Up(q Quaternion) Vector {
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.S)
	return Vector{X: Float(2 * (x*z + w*y)), Y: Float(2 * (y*z - w*x)), Z: Float(1 - 2*(x*x+y*y))}
}

// LLRotBetween returns the shortest-arc rotation taking vector a onto vector b
// (both normalized).  Parallel vectors give the identity; antiparallel vectors
// give a 180-degree rotation about an axis perpendicular to a (cross with the X
// axis, falling back to Y), matching SL's choice (in-world confirmed:
// llRotBetween(<1,0,0>, <-1,0,0>) == <0,0,1,0>).
func LLRotBetween(a, b Vector) Quaternion {
	an, bn := LLVecNorm(a), LLVecNorm(b)
	ax, ay, az := float64(an.X), float64(an.Y), float64(an.Z)
	bx, by, bz := float64(bn.X), float64(bn.Y), float64(bn.Z)
	dot := ax*bx + ay*by + az*bz
	if dot >= 1 {
		return Quaternion{S: 1}
	}
	if dot <= -1 {
		// Antiparallel: any axis perpendicular to a.  Use cross(a, X), falling
		// back to cross(a, Y) when a is (anti)parallel to X.
		cx, cy, cz := 0.0, az, -ay // cross(a, <1,0,0>)
		if cx*cx+cy*cy+cz*cz < 1e-12 {
			cx, cy, cz = 0.0-az, 0.0, ax // cross(a, <0,1,0>): 0.0-az avoids -0
		}
		m := math.Sqrt(cx*cx + cy*cy + cz*cz)
		return Quaternion{X: Float(cx / m), Y: Float(cy / m), Z: Float(cz / m), S: 0}
	}
	cx := ay*bz - az*by
	cy := az*bx - ax*bz
	cz := ax*by - ay*bx
	w := 1 + dot
	return LLNormalizeRot(Quaternion{X: Float(cx), Y: Float(cy), Z: Float(cz), S: Float(w)})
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

// LLAxes2Rot converts the fwd/left/up basis vectors (the rows of the
// rotation matrix) to a quaternion using the standard matrix-to-quaternion
// conversion (Fix-Plan.md item 2.18; UNPROBED, low usage).
func LLAxes2Rot(fwd, left, up Vector) Quaternion {
	m00, m01, m02 := float64(fwd.X), float64(left.X), float64(up.X)
	m10, m11, m12 := float64(fwd.Y), float64(left.Y), float64(up.Y)
	m20, m21, m22 := float64(fwd.Z), float64(left.Z), float64(up.Z)

	trace := m00 + m11 + m22
	var x, y, z, w float64
	switch {
	case trace > 0:
		s := math.Sqrt(trace+1) * 2
		w = 0.25 * s
		x = (m21 - m12) / s
		y = (m02 - m20) / s
		z = (m10 - m01) / s
	case m00 > m11 && m00 > m22:
		s := math.Sqrt(1+m00-m11-m22) * 2
		w = (m21 - m12) / s
		x = 0.25 * s
		y = (m01 + m10) / s
		z = (m02 + m20) / s
	case m11 > m22:
		s := math.Sqrt(1+m11-m00-m22) * 2
		w = (m02 - m20) / s
		x = (m01 + m10) / s
		y = 0.25 * s
		z = (m12 + m21) / s
	default:
		s := math.Sqrt(1+m22-m00-m11) * 2
		w = (m10 - m01) / s
		x = (m02 + m20) / s
		y = (m12 + m21) / s
		z = 0.25 * s
	}
	return Quaternion{X: Float(x), Y: Float(y), Z: Float(z), S: Float(w)}
}
