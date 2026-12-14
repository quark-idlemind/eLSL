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

func TestFormatG7(t *testing.T) {
	for _, c := range []struct {
		in   float32
		want string
	}{
		{1234568.5, "1.234569e6"}, // a tie: up, not to even (B-F5)
		{123456.25, "1.234563e5"},
		{12345.625, "1.234563e4"},
		{998750.25, "9.987503e5"},
		{-1234568.5, "-1.234569e6"}, // a tie: away from zero
		{1234567.5, "1.234568e6"},   // a tie that half-even rounds up too
		{0.6096305251, "0.6096305"}, // not a tie (D48)
		{16777216, "1.677722e+07"},
		{1.5, "1.5"},
		{0, "0"},
	} {
		if got := FormatG7(c.in); got != c.want {
			t.Errorf("FormatG7(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestParseVectorComponents(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want [4]float32
		ok   bool
	}{
		{"<1,2,3>", 3, [4]float32{1, 2, 3}, true},
		{"<1,2,3,4>", 4, [4]float32{1, 2, 3, 4}, true},
		{"<1,2,3>", 4, [4]float32{}, false}, // a rotation needs a fourth
		{"<1,2>", 3, [4]float32{}, false},
		{" <1,2,3>", 3, [4]float32{}, false},
		{"<1 ,2,3>", 3, [4]float32{}, false},
		{"<1,2,3", 3, [4]float32{1, 2, 3}, true},
		{"<1e,2,3>", 3, [4]float32{1, 2, 3}, true}, // a dangling marker is part of it
		{"<1e+,2,3>", 3, [4]float32{1, 2, 3}, true},
		{"<1.5E-,2,3>", 3, [4]float32{1.5, 2, 3}, true},
		{"<0x1p,2,3>", 3, [4]float32{1, 2, 3}, true},
		{"<1e5,2,3>", 3, [4]float32{1e5, 2, 3}, true},
		{"<1e5e,2,3>", 3, [4]float32{}, false}, // a second marker is not
		{"<1.5ee,2,3>", 3, [4]float32{}, false},
		{"<1p,2,3>", 3, [4]float32{}, false}, // 'p' is a marker only after hex
		{"<infe,2,3>", 3, [4]float32{}, false},
	} {
		got, ok := ParseVectorComponents(c.in, c.n)
		if ok != c.ok || got != c.want {
			t.Errorf("ParseVectorComponents(%q, %d) = %v, %v; want %v, %v", c.in, c.n, got, ok, c.want, c.ok)
		}
	}
}
