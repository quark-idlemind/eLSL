package script

import (
	"math"
	"strings"
	"testing"
)

// TestNonFiniteLSLString covers Report2 E2: Mono's float.ToString() spells
// non-finite values "NaN"/"Infinity"/"-Infinity", not Go's "NaN"/"+Inf"/"-Inf".
// After the E1 fix, no constant fold can reach floatToLSLString with a
// non-finite value, so this is exercised directly rather than through the
// optimizer pipeline.
func TestNonFiniteLSLString(t *testing.T) {
	cases := []struct {
		name string
		f    float64
		want string
	}{
		{"NaN", math.NaN(), "NaN"},
		{"+Inf", math.Inf(1), "Infinity"},
		{"-Inf", math.Inf(-1), "-Infinity"},
		{"float32 overflow +", 6.0e38, "Infinity"},
		{"float32 overflow -", -6.0e38, "-Infinity"},
		{"finite", 1.5, ""},
	}
	for _, c := range cases {
		if got := nonFiniteLSLString(c.f); got != c.want {
			t.Errorf("nonFiniteLSLString(%v) = %q, want %q", c.f, got, c.want)
		}
	}
}

// TestFloatToLSLStringNonFinite checks the lex==nil path of floatToLSLString
// (used for synthesized nodes) renders non-finite values the SL way.
func TestFloatToLSLStringNonFinite(t *testing.T) {
	cases := []struct {
		name string
		f    float64
		want string
	}{
		{"NaN", math.NaN(), "NaN"},
		{"+Inf", math.Inf(1), "Infinity"},
		{"-Inf", math.Inf(-1), "-Infinity"},
	}
	for _, c := range cases {
		if got := floatToLSLString(nil, c.f, 6); got != c.want {
			t.Errorf("floatToLSLString(nil, %v, 6) = %q, want %q", c.f, got, c.want)
		}
	}
}

// TestNonFiniteAsFloat32 covers the E1 bail guard, including the
// float64-finite-but-float32-overflow case (3.0e38 + 3.0e38 = 6.0e38).
func TestNonFiniteAsFloat32(t *testing.T) {
	cases := []struct {
		name string
		f    float64
		want bool
	}{
		{"NaN", math.NaN(), true},
		{"+Inf", math.Inf(1), true},
		{"-Inf", math.Inf(-1), true},
		{"float32 overflow", 3.0e38 + 3.0e38, true},
		{"finite", 1.5, false},
		{"zero", 0.0, false},
	}
	for _, c := range cases {
		if got := nonFiniteAsFloat32(c.f); got != c.want {
			t.Errorf("nonFiniteAsFloat32(%v) = %v, want %v", c.f, got, c.want)
		}
	}
}

// TestSlFloatToInt covers Report2 E9: out-of-range and NaN floats must
// saturate to INT_MIN (-2147483648), matching SL's Mono VM, not Go's
// arch-dependent out-of-range float->int conversion.
func TestSlFloatToInt(t *testing.T) {
	cases := []struct {
		name string
		f    float64
		want int32
	}{
		{"NaN", math.NaN(), -2147483648},
		{"+Inf", math.Inf(1), -2147483648},
		{"-Inf", math.Inf(-1), -2147483648},
		{"1e10", 1.0e10, -2147483648},
		{"-1e10", -1.0e10, -2147483648},
		{"in range", 42.7, 42},
		{"in range negative", -42.7, -42},
		// 2147483647.0 is not exactly representable in float32 (LSL's
		// FLOAT precision); it rounds up to 2^31 = 2147483648.0, one past
		// INT_MAX, so SL saturates to INT_MIN here (Report3,
		// sl_bench/verify-int32max-float.lsl).
		{"int32 max float64-exact rounds to 2^31", 2147483647.0, -2147483648},
		{"int32 min", -2147483648.0, -2147483648},
		// 2^31 - 256 = 2147483392 IS exactly representable in float32
		// (a multiple of 256, the ULP near 2^31) and stays in range.
		{"largest exact float32 below 2^31", 2147483392.0, 2147483392},
	}
	for _, c := range cases {
		if got := slFloatToInt(c.f); got != c.want {
			t.Errorf("slFloatToInt(%v) = %d, want %d", c.f, got, c.want)
		}
	}
}

// TestEmitName covers the output-time respelling of dotted (stencil-member)
// identifiers.  The dotted form is the declared identifier throughout the
// compiler; only emission spells it with "__".
func TestEmitName(t *testing.T) {
	cases := []struct {
		name string
		want string
	}{
		{"foo", "foo"},
		{"llOwnerSay", "llOwnerSay"},
		{"Magic.Chan", "Magic__Chan"},
		{"Magic.NewChan", "Magic__NewChan"},
		{"already__under", "already__under"},
	}
	for _, c := range cases {
		if got := emitName(c.name); got != c.want {
			t.Errorf("emitName(%q) = %q, want %q", c.name, got, c.want)
		}
	}

	// The respelling is applied by the name-emitting String methods.
	lv := &LValue{Name: "Magic.Chan"}
	if got := lv.String(); got != "Magic__Chan" {
		t.Errorf("LValue.String() = %q, want %q", got, "Magic__Chan")
	}
	vd := &VariableDecl{Type: INTEGER, Name: "Magic.Handle"}
	if got := strings.TrimSpace(vd.String()); got != "integer Magic__Handle;" {
		t.Errorf("VariableDecl.String() = %q, want %q", got, "integer Magic__Handle;")
	}
	call := &Call{Name: "Magic.NewChan"}
	if got := call.String(); got != "Magic__NewChan()" {
		t.Errorf("Call.String() = %q, want %q", got, "Magic__NewChan()")
	}
}
