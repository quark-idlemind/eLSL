package lsl

import (
	"math"

	"github.com/quark-idlemind/elsl/script/lslmath"
)

func LLVecNorm(v Vector) Vector {
	mag := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if mag == 0 {
		return Vector{}
	}
	return Vector{
		X: Float(float64(v.X) / mag),
		Y: Float(float64(v.Y) / mag),
		Z: Float(float64(v.Z) / mag),
	}
}

func LLVecMag(v Vector) Float {
	return Float(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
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
	x, y, z, s := float64(r.X), float64(r.Y), float64(r.Z), float64(r.S)
	roll := math.Atan2(2*(s*x+y*z), 1-2*(x*x+y*y))
	pitch := math.Asin(2 * (s*y - z*x))
	yaw := math.Atan2(2*(s*z+x*y), 1-2*(y*y+z*z))
	return Vector{X: Float(roll), Y: Float(pitch), Z: Float(yaw)}
}

func LLRot2Angle(r Quaternion) Float {
	s := float64(r.S)
	if s > 1 {
		s = 1
	} else if s < -1 {
		s = -1
	}
	return Float(2 * math.Acos(s))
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
