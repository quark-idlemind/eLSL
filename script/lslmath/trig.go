package lslmath

import (
	"math"
	"math/big"
)

// Correctly rounded sin, cos, asin and atan2 on float64.
//
// llEuler2Rot and llRot2Euler round double-precision trig results to float32,
// so a last-bit difference in a double can change a float32 result.  Go's math
// package is not correctly rounded, and its pure-Go kernels may be compiled
// with fused multiply-adds on arm64 and without on amd64, so the two
// architectures can disagree in the last bit.  These functions evaluate in
// math/big, which is integer arithmetic and identical everywhere, and round
// once to float64.  That is also the closest available match for the glibc
// functions the simulator calls, which are correctly rounded or within a
// fraction of an ulp of it.
//
// They are slow next to math.Sin, tens of microseconds a call.  The callers are
// constant folding and a simulator, not an inner loop.

// trigPrec is the working precision in bits.  A float64 has 53; the hardest
// cases for these functions need about 120 to round correctly.
const trigPrec = 256

// reducePrec is the precision of the argument reduction.  An argument up to
// 2^62 loses that many bits against pi, and trigPrec must be left over.
const reducePrec = 384

var (
	bigPi     = parseBig("3.1415926535897932384626433832795028841971693993751058209749445923078164062862089986280348253421170679821480865132823066470938")
	bigHalfPi = new(big.Float).SetPrec(reducePrec).Quo(bigPi, big.NewFloat(2))
	bigOne    = big.NewFloat(1)
)

func parseBig(s string) *big.Float {
	f, _, err := big.ParseFloat(s, 10, reducePrec, big.ToNearestEven)
	if err != nil {
		panic(err)
	}
	return f
}

func newBig() *big.Float { return new(big.Float).SetPrec(trigPrec) }

// sincos returns the correctly rounded sine and cosine of x.
func sincos(x float64) (sin, cos float64) {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return math.NaN(), math.NaN()
	}
	if x == 0 {
		return x, 1 // sin keeps the sign of a zero
	}

	// r = x - k*pi/2 with k the nearest integer, so |r| <= pi/4.
	bx := new(big.Float).SetPrec(reducePrec).SetFloat64(x)
	q := new(big.Float).SetPrec(reducePrec).Quo(bx, bigHalfPi)
	half := big.NewFloat(0.5)
	if q.Sign() < 0 {
		half.Neg(half)
	}
	q.Add(q, half)
	k, _ := q.Int(nil) // truncates toward zero: round half away
	r := new(big.Float).SetPrec(reducePrec).SetInt(k)
	r.Mul(r, bigHalfPi)
	r.Sub(bx, r)
	r.SetPrec(trigPrec)

	s, c := bigSinCos(r)
	switch new(big.Int).And(k, big.NewInt(3)).Int64() {
	case 1:
		s, c = c, s.Neg(s)
	case 2:
		s, c = s.Neg(s), c.Neg(c)
	case 3:
		s, c = c.Neg(c), s
	}
	sin, _ = s.Float64()
	cos, _ = c.Float64()
	return sin, cos
}

// bigSinCos sums the Taylor series of sin and cos for |r| <= pi/4.
func bigSinCos(r *big.Float) (s, c *big.Float) {
	r2 := newBig().Mul(r, r)
	s = newBig().Set(r)
	c = newBig().SetInt64(1)
	if r.Sign() == 0 {
		return s, c
	}
	ts := newBig().Set(r)      // term of the sine series
	tc := newBig().SetInt64(1) // term of the cosine series
	div := newBig()
	for n := int64(1); ; n++ {
		// cos: tc *= -r^2 / ((2n-1)(2n)); sin: ts *= -r^2 / ((2n)(2n+1))
		tc.Mul(tc, r2)
		tc.Quo(tc, div.SetInt64((2*n-1)*(2*n)))
		tc.Neg(tc)
		c.Add(c, tc)
		ts.Mul(ts, r2)
		ts.Quo(ts, div.SetInt64((2*n)*(2*n+1)))
		ts.Neg(ts)
		s.Add(s, ts)
		// c is at least 0.7, so tc is also the absolute size of what is left
		// of it; ts is smaller than tc by about the factor r, as s is.
		if tc.MantExp(nil) < -trigPrec-8 {
			return s, c
		}
	}
}

// bigAtan returns atan(z) for z >= 0.
func bigAtan(z *big.Float) *big.Float {
	if z.Sign() == 0 {
		return newBig()
	}
	if z.Cmp(bigOne) > 0 {
		// atan(z) = pi/2 - atan(1/z)
		inv := newBig().Quo(bigOne, z)
		t := bigAtan(inv)
		return t.Sub(newBig().Set(bigHalfPi), t)
	}
	// Halve the angle a few times, atan(z) = 2 atan(z / (1 + sqrt(1 + z^2))),
	// so the series below converges fast.
	const halvings = 6
	x := newBig().Set(z)
	t := newBig()
	for i := 0; i < halvings; i++ {
		t.Mul(x, x)
		t.Add(t, bigOne)
		t.Sqrt(t)
		t.Add(t, bigOne)
		x.Quo(x, t)
	}
	// atan(x) = x - x^3/3 + x^5/5 - ...
	x2 := newBig().Mul(x, x)
	sum := newBig().Set(x)
	pow := newBig().Set(x)
	term := newBig()
	div := newBig()
	xexp := x.MantExp(nil)
	for n := int64(1); ; n++ {
		pow.Mul(pow, x2)
		pow.Neg(pow)
		term.Quo(pow, div.SetInt64(2*n+1))
		sum.Add(sum, term)
		if term.MantExp(nil) < xexp-trigPrec-8 {
			break
		}
	}
	return sum.SetMantExp(sum, halvings)
}

// atan2 returns the correctly rounded arc tangent of y/x, in the quadrant the
// signs of y and x give, with the special cases of C's atan2.
func atan2(y, x float64) float64 {
	switch {
	case math.IsNaN(y) || math.IsNaN(x):
		return math.NaN()
	case y == 0:
		if x > 0 || (x == 0 && !math.Signbit(x)) {
			return y // +-0
		}
		return math.Copysign(math.Pi, y)
	case x == 0:
		return math.Copysign(math.Pi/2, y)
	case math.IsInf(x, 0):
		if math.IsInf(y, 0) {
			if x > 0 {
				return math.Copysign(math.Pi/4, y)
			}
			return math.Copysign(3*math.Pi/4, y)
		}
		if x > 0 {
			return math.Copysign(0, y)
		}
		return math.Copysign(math.Pi, y)
	case math.IsInf(y, 0):
		return math.Copysign(math.Pi/2, y)
	}
	by := newBig().SetFloat64(math.Abs(y))
	bx := newBig().SetFloat64(math.Abs(x))
	t := bigAtan(by.Quo(by, bx))
	if x < 0 {
		t.Sub(newBig().Set(bigPi), t)
	}
	r, _ := t.Float64()
	return math.Copysign(r, y)
}

// asin returns the correctly rounded arc sine of x, NaN outside [-1, 1].
func asin(x float64) float64 {
	if math.IsNaN(x) || x > 1 || x < -1 {
		return math.NaN()
	}
	if x == 0 {
		return x
	}
	// asin(x) = atan(x / sqrt((1-x)(1+x))); both factors are exact in big.
	bx := newBig().SetFloat64(math.Abs(x))
	a := newBig().Sub(bigOne, bx)
	b := newBig().Add(bigOne, bx)
	a.Mul(a, b)
	var t *big.Float
	if a.Sign() == 0 {
		t = newBig().Set(bigHalfPi)
	} else {
		a.Sqrt(a)
		t = bigAtan(bx.Quo(bx, a))
	}
	r, _ := t.Float64()
	return math.Copysign(r, x)
}
