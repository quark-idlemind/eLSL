package script

import (
	"math"
	"math/rand"
	"testing"
)

// TestFloatMagSound checks floatMag's arithmetic (S32) against float64 itself:
// for operands drawn from what each fmag describes, every computed double must
// lie inside the bounds magBinop gives, and where those bounds pass
// storeInRange a float32 store must change the double only in its last bits.
// The draws favour the edges: values near float32's largest and least, and
// pairs that nearly cancel.
func TestFloatMagSound(t *testing.T) {
	rng := rand.New(rand.NewSource(32))
	f32 := func() float64 {
		switch rng.Intn(6) {
		case 0:
			return float64(math.Float32frombits(rng.Uint32() & 0x807fffff)) // denormal or 0
		case 1:
			return float64(math.Float32frombits(rng.Uint32()&0x80ffffff | 0x7e800000)) // near the top
		default:
			for {
				v := float64(math.Float32frombits(rng.Uint32()))
				if !math.IsInf(v, 0) && !math.IsNaN(v) {
					return v
				}
			}
		}
	}
	i32 := func() float64 {
		if rng.Intn(3) == 0 {
			return float64(rng.Intn(21) - 10)
		}
		return float64(int32(rng.Uint32()))
	}
	consts := []float64{1, -1, 0.5, 0.1, 3, 48, 6.704, 1e-30, 1e30, 16777216, 0.003}
	type kind struct {
		name string
		m    fmag
		draw func(peer float64) float64
	}
	kinds := []kind{
		{"f32", f32Leaf, func(peer float64) float64 {
			if rng.Intn(3) == 0 && peer != 0 {
				// near -peer, to cancel, or near peer, to cancel in a difference
				v := float32(-peer)
				if rng.Intn(2) == 0 {
					v = -v
				}
				for k := rng.Intn(4); k > 0; k-- {
					v = math.Nextafter32(v, float32(math.Inf(1)))
				}
				return float64(v)
			}
			return f32()
		}},
		{"int", intLeaf, func(peer float64) float64 {
			if rng.Intn(3) == 0 && math.Abs(peer) < 0x1p31 {
				return -math.Round(peer)
			}
			return i32()
		}},
	}
	for _, c := range consts {
		c := float64(float32(c))
		kinds = append(kinds, kind{"const", constMag(c), func(float64) float64 { return c }})
	}
	ops := []KeyWord{'+', '-', '*', '/'}
	for _, ka := range kinds {
		for _, kb := range kinds {
			for _, op := range ops {
				m, ok := magBinop(op, ka.m, kb.m)
				if !ok {
					continue
				}
				for n := 0; n < 4000; n++ {
					b := kb.draw(0)
					a := ka.draw(b)
					if op == '/' && b == 0 {
						continue
					}
					var r float64
					switch op {
					case '+':
						r = a + b
					case '-':
						r = a - b
					case '*':
						r = a * b
					case '/':
						r = a / b
					}
					where := func() string {
						return ka.name + " " + string(rune(op)) + " " + kb.name
					}
					if math.Abs(r) > m.hi {
						t.Fatalf("%s: %g %c %g = %g, above hi %g", where(), a, op, b, r, m.hi)
					}
					if r != 0 && math.Abs(r) < m.lo {
						t.Fatalf("%s: %g %c %g = %g, below lo %g", where(), a, op, b, r, m.lo)
					}
					if r == 0 && m.nz {
						t.Fatalf("%s: %g %c %g = 0, but nz", where(), a, op, b)
					}
					if m.grid > 0 && !math.IsInf(m.grid, 1) && math.Mod(r, m.grid) != 0 {
						t.Fatalf("%s: %g %c %g = %g, off grid %g", where(), a, op, b, r, m.grid)
					}
					if !m.storeInRange() {
						continue
					}
					s := f32Store(r)
					if math.IsInf(s, 0) {
						t.Fatalf("%s: %g %c %g = %g overflows a store, but in range", where(), a, op, b, r)
					}
					if math.Abs(s) < 0x1p-126 && s != r {
						t.Fatalf("%s: %g %c %g = %g underflows a store to %g, but in range", where(), a, op, b, r, s)
					}
				}
			}
		}
	}
}

// TestFloatMagLines pins where the default's line falls for a few shapes (S32).
func TestFloatMagLines(t *testing.T) {
	c := constMag
	sum := func(a, b fmag) fmag { m, _ := magBinop('+', a, b); return m }
	mul := func(a, b fmag) fmag { m, _ := magBinop('*', a, b); return m }
	div := func(a, b fmag) fmag { m, _ := magBinop('/', a, b); return m }
	for _, tc := range []struct {
		name string
		m    fmag
		want bool
	}{
		{"x + 1.0", sum(f32Leaf, c(1)), true},
		{"x + 48.0, then / 6.704", div(sum(f32Leaf, c(48)), c(float64(float32(6.704)))), true},
		{"x + y", sum(f32Leaf, f32Leaf), false},  // can overflow
		{"x * 2.0", mul(f32Leaf, c(2)), false},   // can overflow
		{"x * 0.5", mul(f32Leaf, c(0.5)), false}, // a denormal x halves off the grid
		{"x / 3.0", div(f32Leaf, c(3)), false},   // a denormal x loses bits
		{"n * 0.1", mul(intLeaf, c(float64(float32(0.1)))), true},
		{"n / 3.0", div(intLeaf, c(3)), true},
		{"a * 1e30", mul(f32Leaf, c(float64(float32(1e30)))), false},
	} {
		if got := tc.m.storeInRange(); got != tc.want {
			t.Errorf("%s: storeInRange = %v, want %v (%+v)", tc.name, got, tc.want, tc.m)
		}
	}
}
