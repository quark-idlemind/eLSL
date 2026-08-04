package lslmath

import "math"

const LLPI float32 = 3.1415927 // 0x40490fdb

type Quaternion struct {
	X, Y, Z, S float32
}

func LLAcos(x float32) float32 {
	// LSL has no domain clamping; calls acosf directly → NaN for |x| > 1.
	return float32(math.Acos(float64(x)))
}

func LLAsin(x float32) float32 {
	// LSL does not clamp either bound; |x| > 1 returns NaN from asinf.
	return float32(math.Asin(float64(x)))
}

func LLLog(x float32) float32 {
	// SL returns 0 for any non-positive-real input, including NaN.
	// !(x > 0) catches negative, zero, AND NaN (NaN comparisons are false).
	if !(x > 0.0) {
		return 0.0
	}
	return float32(math.Log(float64(x)))
}

func LLLog10(x float32) float32 {
	if !(x > 0.0) {
		return 0.0
	}
	return float32(math.Log10(float64(x)))
}

func LLSin(x float32) float32 { return float32(math.Sin(float64(x))) }
func LLCos(x float32) float32 { return float32(math.Cos(float64(x))) }
func LLTan(x float32) float32 { return float32(math.Tan(float64(x))) }

// snapUnit clamps a sin/cos result to an exact {-1, 0, 1} when it is within
// eps of one of those values.  This corrects platform trig noise at multiples
// of PI/2 (e.g. cos(PI/2) = -4.37e-8 instead of 0 in Go's math library),
// so that Euler2Rot returns canonical results for exact-multiple-of-PI inputs.
// The threshold 1e-7 catches the observed noise floor without affecting any
// real rotation: a full angle of 2e-7 rad is below float32 resolution.
func snapUnit(x float32) float32 {
	const eps float32 = 1e-7
	if x > 1-eps {
		return 1
	}
	if x < -(1 - eps) {
		return -1
	}
	if x > -eps && x < eps {
		return 0
	}
	return x
}

// LLEuler2Rot converts Euler angles to a rotation the way Second Life does:
// build a 3x3 rotation matrix, convert it with a branch-selecting
// matrix-to-quaternion step, and conditionally normalize.
//
// This mirrors Linden Lab's published implementation (indra/llmath, m3math.cpp
// LLMatrix3::setRot + LLMatrix3::quaternion, llquaternion.h
// LLQuaternion::normalize), transcribed operation by operation.  The older
// half-angle closed form here computed a DIFFERENT rotation -- it forced
// S >= 0, and SL does not, because SL stores its matrices transposed so the
// matrix-to-quaternion step yields the inverse quaternion (a comment in
// m3math.cpp says so).  That produced a sign-flipped quaternion on roughly one
// input in three; see divergence D53/D53c/D53d in the LOCAL notes.
//
// Accuracy against the live grid, measured over 128 components from 32 Euler
// vectors (2026-07-28): every component sign correct, worst absolute error
// 2.09e-07 -- 1.75 ULP at unit magnitude -- and exactly one component of 128
// prints differently at LSL's five decimals (a negative zero).  It is not yet
// bit-exact; the residual is tracked as R7.
//
// NOTE ON FMA: every product is wrapped in an explicit float32 conversion so
// the compiler cannot contract `a*b + c*d` into a fused multiply-add.  Go
// contracts on arm64 and not on amd64, and an uncontracted result is what the
// grid measurements were taken against -- without these conversions the two
// architectures would disagree, which is exactly the trap I10 documents.
func LLEuler2Rot(v [3]float32) Quaternion {
	m := eulerMatrix(v[0], v[1], v[2])
	return normalizeQuat(matrixToQuat(m))
}

// eulerMatrix is LLMatrix3::setRot(roll, pitch, yaw).  The two shared
// sub-products cxsy and sxsy are computed once and reused, exactly as the
// original does -- that shared rounding is part of the result.
func eulerMatrix(roll, pitch, yaw float32) [3][3]float32 {
	cx := float32(math.Cos(float64(roll)))
	sx := float32(math.Sin(float64(roll)))
	cy := float32(math.Cos(float64(pitch)))
	sy := float32(math.Sin(float64(pitch)))
	cz := float32(math.Cos(float64(yaw)))
	sz := float32(math.Sin(float64(yaw)))

	cxsy := float32(cx * sy)
	sxsy := float32(sx * sy)

	var m [3][3]float32
	m[0][0] = float32(cy * cz)
	m[1][0] = -float32(cy * sz)
	m[2][0] = sy
	m[0][1] = float32(sxsy*cz) + float32(cx*sz)
	m[1][1] = -float32(sxsy*sz) + float32(cx*cz)
	m[2][1] = -float32(sx * cy)
	m[0][2] = -float32(cxsy*cz) + float32(sx*sz)
	m[1][2] = float32(cxsy*sz) + float32(sx*cz)
	m[2][2] = float32(cx * cy)
	return m
}

// matrixToQuat is LLMatrix3::quaternion(): trace branch when the diagonal sums
// positive, otherwise the largest-diagonal branch.  Note the asymmetry between
// the two branches -- `s / 2` in one and `s * 0.5` in the other -- which is in
// the original and is preserved deliberately.
//
// orthogonalize() is NOT applied.  setEulerAngles calls it, but measurement says
// SL's llEuler2Rot does not: skipping it agrees with the grid on all three
// independent data sets, moving 100 to 107 of 128 components inside 2 ULP.  The
// LLQuaternion(LLMatrix3) constructor is the code path that skips it.
//
// # Closed: the residual disagreement with Second Life is not pursued
//
// This function does not match the grid bit for bit and will not be made to.
// The decision is the maintainer's, 2026-08-04, and the measurements behind it
// are worth keeping because the temptation to "improve" this recurs.
//
// What is left, over a 1076-point corpus run through the grid and through
// elslsim as the same scripts (LOCAL/inworld-tasks/R7-results.md, D55):
//
//   - 45 points return the NEGATED quaternion.  A tie in the branch above --
//     `tr > 0`, and which diagonal entry is largest -- decides the sign of all
//     four components at once, and 8 ULP of difference in one matrix entry is
//     enough to switch branches.  Median argmax margin at the flips: 0.63 ULP.
//   - near-zero components differ in sign between engines below 5e-07.
//
// Three reasons it stops here.
//
// SL IS NOT RUNNING THIS ALGORITHM.  Below 1.41415294e-05 rad llEuler2Rot
// returns exactly the identity, where the published formula -- evaluated by SL
// itself -- returns sin(a)/2.  So bit-exactness is not reachable from the code
// we have; the flip rate can be lowered and cannot be zeroed.
//
// A SIGN FLIP DOES NOT CHANGE WHAT THE ROTATION DOES.  q and -q are the same
// rotation in algebra, and measured in floating point too: 729 Euler angles by
// three test vectors, each rotated by llEuler2Rot(e) and by its negation, is
// 2187 comparisons with 0 differing -- in live SL and in elslsim alike.  So the
// exposure is only a script that reads a component, prints the rotation, or
// compares it against a literal, and never one that rotates something.
//
// AND DO NOT NORMALISE THE SIGN.  The obvious fix -- force s >= 0 so the flips
// cannot happen -- is wrong, because SL returns a negative s freely: 185 of 729
// points on a plain -PI..PI grid, minimum -0.5.  Forcing it positive would
// create far more disagreements than it removed.  The -0.5 floor is itself a
// consequence of the branch structure below (|s| > 0.5 implies tr > 0, which
// takes the positive branch), and SL obeying that bound is the evidence that it
// uses this same branch structure -- the divergence is which branch a tie lands
// in, not a different convention.
//
// Probes: LOCAL/inworld-tasks/D55-probe/{negs,negrot,d55case}.lsl.
func matrixToQuat(m [3][3]float32) Quaternion {
	nxt := [3]int{1, 2, 0}
	tr := float32(m[0][0]+m[1][1]) + m[2][2]
	if tr > 0 {
		s := float32(math.Sqrt(float64(tr + 1)))
		w := s / 2
		s = 0.5 / s
		return Quaternion{
			X: float32(m[1][2]-m[2][1]) * s,
			Y: float32(m[2][0]-m[0][2]) * s,
			Z: float32(m[0][1]-m[1][0]) * s,
			S: w,
		}
	}
	i := 0
	if m[1][1] > m[0][0] {
		i = 1
	}
	if m[2][2] > m[i][i] {
		i = 2
	}
	j := nxt[i]
	k := nxt[j]
	s := float32(math.Sqrt(float64(float32(m[i][i]-float32(m[j][j]+m[k][k])) + 1)))
	var q [4]float32
	q[i] = s * 0.5
	if s != 0 {
		s = 0.5 / s
	}
	q[3] = float32(m[j][k]-m[k][j]) * s
	q[j] = float32(m[i][j]+m[j][i]) * s
	q[k] = float32(m[i][k]+m[k][i]) * s
	return Quaternion{X: q[0], Y: q[1], Z: q[2], S: q[3]}
}

// normalizeQuat is LLQuaternion::normalize().  The renormalization is
// CONDITIONAL: the original only rescales when the magnitude is further than
// one part in a million from unity, to stop repeated normalizations oscillating
// between quantized states.  Applying it unconditionally changes the result.
func normalizeQuat(q Quaternion) Quaternion {
	sum := float32(q.X*q.X) + float32(q.Y*q.Y)
	sum += float32(q.Z * q.Z)
	sum += float32(q.S * q.S)
	mag := float32(math.Sqrt(float64(sum)))
	if mag > fpMagThreshold {
		if d := float32(math.Abs(float64(1 - mag))); d > onePartInAMillion {
			oomag := 1 / mag
			return Quaternion{
				X: q.X * oomag, Y: q.Y * oomag,
				Z: q.Z * oomag, S: q.S * oomag,
			}
		}
		return q
	}
	return Quaternion{S: 1}
}

const (
	fpMagThreshold    = 1e-7
	onePartInAMillion = 1e-6
)
