package lslmath

import "math"

// llEuler2Rot and llRot2Euler, bit for bit as Second Life computes them.
//
// Neither is the textbook formula, and neither is the code Linden Lab has
// published.  What follows was worked out from measurements taken in Second
// Life (LOCAL/explore/euler-dataset): every float32 operation, every place a
// value is held in double precision instead, and the order of the operations
// are part of the result, and are as measured.  Do not simplify them.
//
// The model reproduces exactly every result measured, over 2900 distinct ones
// for llEuler2Rot and over 2500 for llRot2Euler (testdata/), including the
// signs of zeros and the results for huge, infinite and NaN inputs.  The last
// 827 of them were measured after the model was finished, on inputs chosen
// without it.
//
// What Second Life does:
//
//   - Each angle is first normalized, see normalizeAngle: turned into degrees,
//     reduced to [-180, 180], rounded to a ten-millionth of a degree, and
//     turned back into float32 radians.  llEuler2Rot does this to its three
//     inputs and llRot2Euler to its three outputs.
//   - llEuler2Rot takes sines and cosines in double precision, builds Linden
//     Lab's rotation matrix from them in double precision and stores it as
//     float32.  It then snaps a row that is an axis to within 1.4e-5, see
//     snapAxes, orthogonalizes the matrix in float32 and extracts the
//     quaternion.  The result is not normalized.
//   - llRot2Euler normalizes the quaternion, turns it into a matrix,
//     orthogonalizes that, all in float32, and reads the angles off with asin
//     and atan2 in double precision.
//
// The simulator runs on x86-64, and two of its habits there have to be spelled
// out, because Go on arm64 does neither.  A float converted to an integer that
// cannot hold it, or a NaN, gives the most negative integer.  And a product is
// rounded before it is added to anything: every product below is wrapped in a
// conversion, which is what stops Go fusing it with the addition that follows.

const (
	radToDeg = 0x1.ca5dc1a63c1f8p+5 // 180/pi, the nearest float64
	degToRad = 0x1.1df46a2529d39p-6 // pi/180, the nearest float64

	fpMagThreshold    float32 = 1e-7 // a length at or below this is zero
	onePartInAMillion float32 = 1e-6

	// A matrix row whose two smaller entries have squares summing to less than
	// this is taken to be an axis: it is within 1.41421e-5 radians of one.
	snapSquared = 2e-10

	// llRot2Euler takes the pitch to be +-90 degrees when its cosine is no
	// more than this.
	gimbalCos = 0.005
)

// truncInt32 converts as x86-64 does: toward zero, and to the most negative
// value for a NaN or a value out of range.
func truncInt32(x float64) int32 {
	if x != x || x >= 1<<31 || x <= -(1<<31)-1 {
		return math.MinInt32
	}
	return int32(x)
}

func truncInt64(x float32) int64 {
	if x != x || x >= 1<<63 || x < -(1<<63) {
		return math.MinInt64
	}
	return int64(x)
}

// normalizeDegrees turns an angle in radians into the same angle in degrees,
// in [-180, 180] and a multiple of 1e-7 as far as a float32 can hold one.
//
// The steps and their precisions are as measured.  The whole turns are taken
// off in double precision, but the count of turns is a 32-bit integer and its
// product with 360 a float32, so an angle of more than about 4e6 radians comes
// out wrong by a multiple of 8 degrees, and one whose count of turns overflows
// is not reduced at all.  The rounding adds a half in float32 and truncates,
// which rounds an odd count between 2^23 and 2^24 up to the next even one.
// The count is a 64-bit integer; when it overflows, or the angle is infinite
// or a NaN, the count is the most negative integer and the result is the same
// -922337214464 degrees every time, which is 25.0711 degrees once its radians
// have been rounded to float32.
func normalizeDegrees(a float32) float32 {
	deg := float64(float64(a) * radToDeg) // rounded before the subtraction below
	turns := truncInt32(deg / 360)
	whole := float32(float32(turns) * 360)
	r := deg - float64(whole)
	if r > 180 {
		r -= 360
	} else if r < -180 {
		r += 360
	}
	u := float32(float32(r) * 1e7)
	if u >= 0 {
		u = float32(u + 0.5)
	} else {
		u = float32(u - 0.5)
	}
	return float32(float32(truncInt64(u)) / 1e7)
}

// normalizeAngle is the angle in radians that Second Life works with in place
// of a: normalizeDegrees, turned back into float32 radians.
func normalizeAngle(a float32) float32 {
	return float32(float64(normalizeDegrees(a)) * degToRad)
}

type mat3 [3][3]float32

// eulerMatrix is LLMatrix3::setRot(roll, pitch, yaw), with the sines, the
// cosines and all the arithmetic in double precision, rounded to float32 only
// when stored.
func eulerMatrix(roll, pitch, yaw float32) mat3 {
	sx, cx := sincos(float64(roll))
	sy, cy := sincos(float64(pitch))
	sz, cz := sincos(float64(yaw))

	cxsy := float64(cx * sy)
	sxsy := float64(sx * sy)

	var m mat3
	m[0][0] = float32(cy * cz)
	m[1][0] = float32(-cy * sz)
	m[2][0] = float32(sy)
	m[0][1] = float32(float64(sxsy*cz) + float64(cx*sz))
	m[1][1] = float32(float64(-sxsy*sz) + float64(cx*cz))
	m[2][1] = float32(-sx * cy)
	m[0][2] = float32(float64(-cxsy*cz) + float64(sx*sz))
	m[1][2] = float32(float64(cxsy*sz) + float64(sx*cz))
	m[2][2] = float32(cx * cy)
	return m
}

// snapAxes makes exact any row of a rotation matrix that is an axis to within
// 1.41421e-5 radians: the entry near +-1 becomes +-1 and the rest of its row
// and of its column become zero.  This is why llEuler2Rot of a small enough
// angle is exactly the identity, and of PI exactly a half turn.
func snapAxes(m *mat3) {
	type entry struct{ i, j int }
	var hits [9]entry
	n := 0
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if !(m[i][j] > 0.5 || m[i][j] < -0.5) {
				continue
			}
			var off float64
			for k := 0; k < 3; k++ {
				if k != j {
					e := float64(m[i][k])
					off += float64(e * e)
				}
			}
			if off < snapSquared {
				hits[n] = entry{i, j}
				n++
			}
		}
	}
	for _, h := range hits[:n] {
		var one float32 = 1
		if !(m[h.i][h.j] > 0) {
			one = -1
		}
		for k := 0; k < 3; k++ {
			m[h.i][k] = 0
			m[k][h.j] = 0
		}
		m[h.i][h.j] = one
	}
}

// normVec is LLVector3::normalize() in float32.
func normVec(v [3]float32) [3]float32 {
	sum := float32(v[0]*v[0]) + float32(v[1]*v[1])
	sum += float32(v[2] * v[2])
	mag := float32(math.Sqrt(float64(sum)))
	if !(mag > fpMagThreshold) {
		return [3]float32{}
	}
	oomag := 1 / mag
	return [3]float32{float32(v[0] * oomag), float32(v[1] * oomag), float32(v[2] * oomag)}
}

// orthogonalize is LLMatrix3::orthogonalize() in float32: the first row is
// normalized, the second made perpendicular to it and normalized, and the
// third replaced by their cross product.
func orthogonalize(m mat3) mat3 {
	x := normVec(m[0])
	y := m[1]
	dot := float32(x[0]*y[0]) + float32(x[1]*y[1])
	dot += float32(x[2] * y[2])
	for i := range y {
		y[i] -= float32(x[i] * dot)
	}
	y = normVec(y)
	z := [3]float32{
		float32(x[1]*y[2]) - float32(y[1]*x[2]),
		float32(x[2]*y[0]) - float32(y[2]*x[0]),
		float32(x[0]*y[1]) - float32(y[0]*x[1]),
	}
	return mat3{x, y, z}
}

// matrixToQuat is LLMatrix3::quaternion() as the simulator has it: float32
// throughout, except that the square root is kept in double precision and each
// component divided by it there.  In the first branch the 1 is added to the
// trace in double precision, in the second in float32.  When the trace is
// positive S comes out positive; otherwise the largest of X, Y and Z does, and
// S may be negative.  The result is not normalized.
func matrixToQuat(m mat3) Quaternion {
	tr := float32(m[0][0]+m[1][1]) + m[2][2]
	if tr > 0 {
		s := math.Sqrt(float64(tr) + 1)
		return Quaternion{
			X: quatPart(m[1][2]-m[2][1], s),
			Y: quatPart(m[2][0]-m[0][2], s),
			Z: quatPart(m[0][1]-m[1][0], s),
			S: float32(s / 2),
		}
	}
	i := 0
	if m[1][1] > m[0][0] {
		i = 1
	}
	if m[2][2] > m[i][i] {
		i = 2
	}
	j := (i + 1) % 3
	k := (j + 1) % 3
	s := math.Sqrt(float64(float32(m[i][i]-float32(m[j][j]+m[k][k])) + 1))
	var q [4]float32
	q[i] = float32(s * 0.5)
	if s != 0 {
		q[3] = quatPart(m[j][k]-m[k][j], s)
		q[j] = quatPart(m[i][j]+m[j][i], s)
		q[k] = quatPart(m[i][k]+m[k][i], s)
	}
	return Quaternion{X: q[0], Y: q[1], Z: q[2], S: q[3]}
}

// quatPart is d/2 divided by s: the halving in float32, the division in
// double precision.
func quatPart(d float32, s float64) float32 {
	return float32(float64(float32(d*0.5)) / s)
}

// LLEuler2Rot is llEuler2Rot: the rotation for Euler angles in radians,
// applied in the order Z, Y, X.
func LLEuler2Rot(v [3]float32) Quaternion {
	m := eulerMatrix(normalizeAngle(v[0]), normalizeAngle(v[1]), normalizeAngle(v[2]))
	snapAxes(&m)
	return matrixToQuat(orthogonalize(m))
}

// normalizeQuat is LLQuaternion::normalize() in float32.  It only rescales
// when the length is further than one part in a million from 1, and a
// quaternion with no length, or a NaN in it, becomes the identity.
func normalizeQuat(q Quaternion) Quaternion {
	sum := float32(q.X*q.X) + float32(q.Y*q.Y)
	sum += float32(q.Z * q.Z)
	sum += float32(q.S * q.S)
	mag := float32(math.Sqrt(float64(sum)))
	if !(mag > fpMagThreshold) {
		return Quaternion{S: 1}
	}
	if d := 1 - mag; d > onePartInAMillion || d < -onePartInAMillion {
		oomag := 1 / mag
		return Quaternion{
			X: float32(q.X * oomag), Y: float32(q.Y * oomag),
			Z: float32(q.Z * oomag), S: float32(q.S * oomag),
		}
	}
	return q
}

// quatMatrix is LLQuaternion::getMatrix3() in float32.
func quatMatrix(q Quaternion) mat3 {
	xx := float32(q.X * q.X)
	xy := float32(q.X * q.Y)
	xz := float32(q.X * q.Z)
	xw := float32(q.X * q.S)
	yy := float32(q.Y * q.Y)
	yz := float32(q.Y * q.Z)
	yw := float32(q.Y * q.S)
	zz := float32(q.Z * q.Z)
	zw := float32(q.Z * q.S)

	return mat3{
		{1 - float32(2*float32(yy+zz)), float32(2 * float32(xy+zw)), float32(2 * float32(xz-yw))},
		{float32(2 * float32(xy-zw)), 1 - float32(2*float32(xx+zz)), float32(2 * float32(yz+xw))},
		{float32(2 * float32(xz+yw)), float32(2 * float32(yz-xw)), 1 - float32(2*float32(xx+yy))},
	}
}

// matrixEuler is LLMatrix3::getEulerAngles(): the matrix is float32, the
// arithmetic and the inverse trig double precision.  Near gimbal lock the roll
// is taken to be zero and the yaw carries the whole of the rotation about the
// vertical.
func matrixEuler(m mat3) (roll, pitch, yaw float32) {
	sy := float64(m[2][0])
	if sy < -1 {
		sy = -1
	} else if sy > 1 {
		sy = 1
	}
	angleY := asin(sy)
	_, cy := sincos(angleY)

	if cy > gimbalCos || cy < -gimbalCos {
		cx := float64(m[2][2]) / cy
		sx := float64(-m[2][1]) / cy
		roll = float32(atan2(sx, cx))
		cz := float64(m[0][0]) / cy
		sz := float64(-m[1][0]) / cy
		yaw = float32(atan2(sz, cz))
	} else {
		yaw = float32(atan2(float64(m[0][1]), float64(m[1][1])))
	}
	return roll, float32(angleY), yaw
}

// LLRot2Euler is llRot2Euler: Euler angles in radians for a rotation, such
// that llEuler2Rot gives the rotation back, away from gimbal lock.  The
// quaternion need not be normalized.
func LLRot2Euler(q Quaternion) [3]float32 {
	m := orthogonalize(quatMatrix(normalizeQuat(q)))
	x, y, z := matrixEuler(m)
	return [3]float32{normalizeAngle(x), normalizeAngle(y), normalizeAngle(z)}
}
