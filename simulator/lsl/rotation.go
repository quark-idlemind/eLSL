package lsl

import "math"

// Rotation helpers computed the way Second Life computes them: in float32,
// with the same branches.  The audit (finding K2, D72) measured each of these
// in the grid against non-unit, zero and antiparallel inputs and down to the
// last printed digit; where a rule below is not covered by a measurement it
// says so.
//
// Every operation is rounded to float32 on its own (the float32(...) around a
// product stops the compiler fusing it into a multiply-add), because a
// last-digit difference is exactly what the measurements showed.

// fpMagThreshold is Second Life's cut-off below which a quaternion has no
// direction (FP_MAG_THRESHOLD, 0.0000001f).
const fpMagThreshold = float32(0.0000001)

func mul32(a, b float32) float32 { return float32(a * b) }
func add32(a, b float32) float32 { return float32(a + b) }
func sub32(a, b float32) float32 { return float32(a - b) }
func sqrt32(a float32) float32   { return float32(math.Sqrt(float64(a))) }

// normQuat scales r to unit length; a rotation too short to have a direction
// (zero included) becomes the identity.  SL normalises the rotation handed to
// llRot2Fwd, llRot2Left, llRot2Up, llRot2Axis, llRot2Angle and llAxes2Rot
// first (measured: llRot2Axis(<1,2,3,4>) is <0.26726, 0.53452, 0.80178>).
func normQuat(r Quaternion) (x, y, z, w float32) {
	x, y, z, w = float32(r.X), float32(r.Y), float32(r.Z), float32(r.S)
	sum := add32(add32(add32(mul32(x, x), mul32(y, y)), mul32(z, z)), mul32(w, w))
	mag := sqrt32(sum)
	if mag > fpMagThreshold {
		oo := float32(1) / mag
		return mul32(x, oo), mul32(y, oo), mul32(z, oo), mul32(w, oo)
	}
	return 0, 0, 0, 1
}

// angleAxis is SL's angle/axis split of a unit quaternion: the sine of the
// half angle is sqrt(1 - w*w) -- not the length of the vector part, which
// differs in the last digit (measured 2026-12-13: llEuler2Rot(<0.3,0.5,0.7>)
// has axis z 0.787513 and angle 0.9587984 in SL, 0.7875129 and 0.9587985 by
// the vector length).  The angle is kept in [0, pi]: past pi it is
// 2*pi - angle and the axis is negated, so llRot2Angle(<0,0,0,-1>) is 0.
// inv is 1/sin, or 0 when the rotation is too small to have an axis.
func angleAxis(w float32) (angle, inv float32) {
	cosA := w
	if cosA > 1 {
		cosA = 1
	}
	if cosA < -1 {
		cosA = -1
	}
	sinA := sqrt32(sub32(1, mul32(cosA, cosA)))
	if float32(math.Abs(float64(sinA))) < 0.0005 {
		inv = 0
	} else {
		inv = float32(1) / sinA
	}
	angle = 2 * float32(math.Acos(float64(cosA)))
	if pi := float32(math.Pi); angle > pi {
		angle = sub32(2*pi, angle)
		inv = -inv
	}
	return angle, inv
}

func LLRot2Angle(r Quaternion) Float {
	_, _, _, w := normQuat(r)
	angle, _ := angleAxis(w)
	return Float(angle)
}

// LLRot2Axis returns the unit axis of r.  A rotation with no axis (the
// identity, or anything under 0.0005 of it) gives <0,0,1>; that value is the
// simulator's earlier choice and has not been measured.
func LLRot2Axis(r Quaternion) Vector {
	x, y, z, w := normQuat(r)
	_, inv := angleAxis(w)
	if inv == 0 {
		return Vector{Z: 1}
	}
	return Vector{X: Float(mul32(x, inv)), Y: Float(mul32(y, inv)), Z: Float(mul32(z, inv))}
}

// LLAngleBetween is the angle of the rotation taking a to b.  A rotation with
// no length (<0,0,0,0>) has no angle to it: 0, where 2*acos(0) gave pi
// (measured 2026-12-13).  Non-unit rotations are not covered by a
// measurement and keep the earlier formula.
func LLAngleBetween(a, b Quaternion) Float {
	if (a == Quaternion{}) || (b == Quaternion{}) {
		return 0
	}
	dot := float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) +
		float64(a.Z)*float64(b.Z) + float64(a.S)*float64(b.S)
	if dot > 1 {
		dot = 1
	} else if dot < -1 {
		dot = -1
	}
	return Float(2 * math.Acos(math.Abs(dot)))
}

// LLRot2Fwd / LLRot2Left / LLRot2Up return the local x/y/z axis rotated by q --
// the three columns of q's rotation matrix (in-world confirmed 2026-06-15),
// of q normalised first (a non-unit rotation measured 2026-12-13).
func LLRot2Fwd(q Quaternion) Vector {
	fx, fy, fz, fw := normQuat(q)
	x, y, z, w := float64(fx), float64(fy), float64(fz), float64(fw)
	return Vector{X: Float(1 - 2*(y*y+z*z)), Y: Float(2 * (x*y + w*z)), Z: Float(2 * (x*z - w*y))}
}

func LLRot2Left(q Quaternion) Vector {
	fx, fy, fz, fw := normQuat(q)
	x, y, z, w := float64(fx), float64(fy), float64(fz), float64(fw)
	return Vector{X: Float(2 * (x*y - w*z)), Y: Float(1 - 2*(x*x+z*z)), Z: Float(2 * (y*z + w*x))}
}

func LLRot2Up(q Quaternion) Vector {
	fx, fy, fz, fw := normQuat(q)
	x, y, z, w := float64(fx), float64(fy), float64(fz), float64(fw)
	return Vector{X: Float(2 * (x*z + w*y)), Y: Float(2 * (y*z - w*x)), Z: Float(1 - 2*(x*x+y*y))}
}

// LLRotBetween returns the shortest-arc rotation taking vector a onto vector b.
// Both are normalised first; a zero vector gives the identity (measured).
//
// It is SL's shortest-arc construction in float32: with c = a x b and
// s = sqrt((a.b)^2 + c.c) + a.b the rotation is (c, s) scaled to unit length.  Vectors
// that are exactly antiparallel (c is zero and a.b < 0) have no unique
// answer; SL turns by 180 degrees about the part of the x axis that is
// perpendicular to a, and about z when a is the x axis itself.  Measured
// 2026-12-13 on +-x, +-y, +-z, (1,1,0), (1,0,1), (0,1,1), (1,1,1), (-1,1,0),
// (0,-1,1), (1,2,3), (-1,-2,3) and (0.001,0,1); e.g. -x gives <0,0,1,0>,
// and every vector in the y-z plane gives <1,0,0,0>.  A vector nearly (but not
// exactly) antiparallel goes the general way, and float32 rounding can leave
// s at 0 there: <1,0,0> to <-1,0.0001,0> is <0,0,1,0>.
func LLRotBetween(a, b Vector) Quaternion {
	an, bn := LLVecNorm(a), LLVecNorm(b)
	ax, ay, az := float32(an.X), float32(an.Y), float32(an.Z)
	bx, by, bz := float32(bn.X), float32(bn.Y), float32(bn.Z)
	ab := add32(add32(mul32(ax, bx), mul32(ay, by)), mul32(az, bz))
	// The factors are ordered as SL orders them (a.y*b.z - b.y*a.z, ...),
	// which decides the sign of a zero: <1,0,0> against <-1,0.0001,0> has
	// y +0, not -0.
	cx := sub32(mul32(ay, bz), mul32(by, az))
	cy := sub32(mul32(az, bx), mul32(bz, ax))
	cz := sub32(mul32(ax, by), mul32(bx, ay))
	cc := add32(add32(mul32(cx, cx), mul32(cy, cy)), mul32(cz, cz))
	if add32(mul32(ab, ab), cc) == 0 {
		return Quaternion{S: 1} // a zero vector
	}
	if cc > 0 {
		s := add32(sqrt32(add32(mul32(ab, ab), cc)), ab)
		m := float32(1) / sqrt32(add32(cc, mul32(s, s)))
		return Quaternion{X: Float(mul32(cx, m)), Y: Float(mul32(cy, m)), Z: Float(mul32(cz, m)), S: Float(mul32(s, m))}
	}
	if ab > 0 {
		return Quaternion{S: 1} // parallel
	}
	// Antiparallel.  0 - p rather than -p, so no component is -0.
	px := sub32(1, mul32(ax, ax))
	py := sub32(0, mul32(ax, ay))
	pz := sub32(0, mul32(ax, az))
	pp := add32(add32(mul32(px, px), mul32(py, py)), mul32(pz, pz))
	if pp < 1e-12 {
		return Quaternion{Z: 1}
	}
	m := float32(1) / sqrt32(pp)
	return Quaternion{X: Float(mul32(px, m)), Y: Float(mul32(py, m)), Z: Float(mul32(pz, m))}
}

// LLAxes2Rot converts the fwd/left/up basis vectors (the rows of the
// rotation matrix) to a quaternion by the standard matrix-to-quaternion
// conversion, then normalises it.  Zero axes give <1,0,0,0> (measured
// 2026-12-13): with no positive trace the largest diagonal entry is picked,
// the first one on a tie, which for a zero matrix is x, and normalising
// <0.5,0,0,0> gives <1,0,0,0>.  The rest of the conversion is the textbook
// one, in double precision, and was not measured separately.
func LLAxes2Rot(fwd, left, up Vector) Quaternion {
	m := [3][3]float64{
		{float64(fwd.X), float64(fwd.Y), float64(fwd.Z)},
		{float64(left.X), float64(left.Y), float64(left.Z)},
		{float64(up.X), float64(up.Y), float64(up.Z)},
	}
	var q [4]float64
	tr := m[0][0] + m[1][1] + m[2][2]
	if tr > 0 {
		s := math.Sqrt(tr + 1)
		q[3] = s / 2
		s = 0.5 / s
		q[0] = (m[1][2] - m[2][1]) * s
		q[1] = (m[2][0] - m[0][2]) * s
		q[2] = (m[0][1] - m[1][0]) * s
	} else {
		nxt := [3]int{1, 2, 0}
		i := 0
		if m[1][1] > m[0][0] {
			i = 1
		}
		if m[2][2] > m[i][i] {
			i = 2
		}
		j := nxt[i]
		k := nxt[j]
		s := math.Sqrt(m[i][i] - (m[j][j] + m[k][k]) + 1)
		q[i] = s * 0.5
		if s != 0 {
			s = 0.5 / s
		}
		q[3] = (m[j][k] - m[k][j]) * s
		q[j] = (m[i][j] + m[j][i]) * s
		q[k] = (m[i][k] + m[k][i]) * s
	}
	mag := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if !(mag > float64(fpMagThreshold)) {
		return Quaternion{S: 1}
	}
	return Quaternion{X: Float(q[0] / mag), Y: Float(q[1] / mag), Z: Float(q[2] / mag), S: Float(q[3] / mag)}
}
