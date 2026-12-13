package lslmath

import (
	"math"
	"testing"
)

func TestParseHexFloatPrefix(t *testing.T) {
	for _, c := range []struct {
		in string
		v  float64
		n  int
		ok bool
	}{
		{"0x1p3", 8, 5, true},
		{"0x1.8p1", 3, 7, true},
		{"0x.8", 0.5, 4, true},
		{"0x10", 16, 4, true},
		{"0X1P-1", 0.5, 6, true},
		{"0x1p0", 1, 5, true},
		{"0x1.", 1, 4, true},
		{"0x1p", 1, 3, true},  // no exponent digit: the 'p' is not consumed
		{"0x1p+", 1, 3, true}, // nor is a sign without a digit
		{"0x1g", 1, 3, true},  // stops at the first non-hex character
		{"0x", 0, 0, false},   // no digit: the caller reads the "0"
		{"0x.", 0, 0, false},  // likewise
		{"0xp3", 0, 0, false}, // likewise
		{"1p3", 0, 0, false},  // not hex at all
		{"0x1p999", math.Inf(1), 7, true},
		{"0x1p-999", 0, 8, true},
	} {
		v, n, ok := ParseHexFloatPrefix(c.in, 32)
		if v != c.v || n != c.n || ok != c.ok {
			t.Errorf("ParseHexFloatPrefix(%q) = %v, %d, %v; want %v, %d, %v", c.in, v, n, ok, c.v, c.n, c.ok)
		}
	}
}
