package lsl

import "math"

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
	cx := math.Cos(float64(v.X) / 2)
	cy := math.Cos(float64(v.Y) / 2)
	cz := math.Cos(float64(v.Z) / 2)
	sx := math.Sin(float64(v.X) / 2)
	sy := math.Sin(float64(v.Y) / 2)
	sz := math.Sin(float64(v.Z) / 2)
	return Quaternion{
		X: Float(sx*cy*cz + cx*sy*sz),
		Y: Float(cx*sy*cz - sx*cy*sz),
		Z: Float(cx*cy*sz + sx*sy*cz),
		S: Float(cx*cy*cz - sx*sy*sz),
	}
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

func LLAxes2Rot(fwd, left, up Vector) Quaternion {
	return Quaternion{S: 1}
}
