package simulator_test

// Tests for operators and vector/rotation builtins that exercise the
// previously uncovered paths in eval.go and builtins.go.

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// -- Float arithmetic ---------------------------------------------------------

func TestFloatArithmetic(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"add",
			`default { state_entry() { float x = 2.5; float y = 1.5; float r = x + y; llOwnerSay((string)r); } }`,
			"4.000000",
		},
		{
			"sub",
			`default { state_entry() { float x = 5.0; float y = 1.5; float r = x - y; llOwnerSay((string)r); } }`,
			"3.500000",
		},
		{
			"mul",
			`default { state_entry() { float x = 2.5; float y = 2.0; float r = x * y; llOwnerSay((string)r); } }`,
			"5.000000",
		},
		{
			"div",
			`default { state_entry() { float x = 7.0; float y = 2.5; float r = x / y; llOwnerSay((string)r); } }`,
			"2.800000",
		},
		{
			"int_plus_float",
			`default { state_entry() { integer x = 2; float y = 0.5; float r = x + y; llOwnerSay((string)r); } }`,
			"2.500000",
		},
		{
			"float_compare_less",
			`default { state_entry() { float x = 1.0; float y = 2.0; llOwnerSay((string)(x < y)); } }`,
			"1",
		},
		{
			"float_compare_geq",
			`default { state_entry() { float x = 2.0; float y = 2.0; llOwnerSay((string)(x >= y)); } }`,
			"1",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- Single-precision (float32) semantics -------------------------------------

// LSL floats are 32-bit in Second Life.  Each of these computes a result that
// differs between single and double precision, so the `want` values (what SL
// actually prints, verified in-world) would all fail if the simulator evaluated
// in float64.  See value.go (f32 storage + the 7-significant-digit (string)
// formatter) and the float32 arithmetic in eval.go.  These run with
// "no-optimize" so the simulator does the arithmetic and formatting itself
// rather than the elslc optimizer constant-folding it away.
func TestFloatSinglePrecision(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string // what SL prints; float64 would give the value in the comment
	}{
		{
			// (float)16777217's float32 value is 16777216 (2^24+1 is not
			// representable), and (string) renders that at 7 significant digits
			// as "16777220.000000".  float64 would keep 16777217.000000.
			"int_to_float_loses_precision",
			`default { state_entry() { float r = (float)16777217; llOwnerSay((string)r); } }`,
			"16777220.000000",
		},
		{
			// 1e8's float32 ulp is 8, so +1 is absorbed; float64 -> 100000001.
			"add_absorbed_by_magnitude",
			`default { state_entry() { float a = 100000000.0; float b = 1.0; float r = a + b; llOwnerSay((string)r); } }`,
			"100000000.000000",
		},
		{
			// Vector component addition is single precision too.
			"vector_add_single_precision",
			`default { state_entry() { vector a = <100000000.0, 0, 0>; vector b = <1.0, 0, 0>; llOwnerSay((string)(a + b)); } }`,
			"<100000000.00000, 0.00000, 0.00000>",
		},
		{
			// Dot product: 1e8*1 + 1*1 + 0; the +1 is absorbed at float32.
			"dot_product_single_precision",
			`default { state_entry() { vector a = <100000000.0, 1.0, 0>; vector b = <1.0, 1.0, 0>; llOwnerSay((string)(a * b)); } }`,
			"100000000.000000",
		},
		{
			// Vector * integer: the int is converted to float32 (16777216)
			// before the multiply; (string) then renders the component at 7
			// significant digits as 16777220.  float64 would scale by 16777217.
			"vector_times_big_int",
			`default { state_entry() { vector a = <1.0, 0, 0>; llOwnerSay((string)(a * 16777217)); } }`,
			"<16777220.00000, 0.00000, 0.00000>",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScriptOpts(t, tc.src, []string{"no-optimize"})
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- The value of an assignment expression ----------------------------------

// A store rounds the variable to float32, but the VALUE of the assignment
// expression depends on the target.  Measured in SL (V15 v15a cases 37-39 and
// S31 s31a, 100 of 100 readings in 3 of 3 runs each; task S31):
//
//   - a local variable or a parameter: the value is the unrounded double.
//     `(a = big + one) - 16777216.0` is 1.0 while a reads 0.0.
//   - a global variable, or a vector or rotation component: the value is the
//     float32 the target holds, 0.0.
//
// Every value is made at run time (llGetUnixTime, llList2String) so that no
// fold can decide it; each line prints the expression's reading, then the
// variable's.  These run with "no-optimize", so the simulator alone decides.
func TestAssignmentValueWidth(t *testing.T) {
	const pre = `integer one; integer n; float big; float onef; float G; vector GV; rotation GQ; float Gr; float Gv;
Pa(float p) { Gr = (p = big + one) - 16777216.0; Gv = p - 16777216.0; }
Pc(float p) { Gr = (p += onef) - 16777216.0; Gv = p - 16777216.0; }
Pi(float p) { Gr = (++p) - 16777216.0; Gv = p - 16777216.0; }
default { state_entry() {
one = llGetUnixTime() > 0; n = (integer)llList2String(["16777217"], 0);
big = (float)llList2String(["16777216"], 0); onef = (float)llList2String(["1"], 0);
float r; float a; float c; vector v; rotation q;
`
	tests := []struct {
		name string
		body string
		want string
	}{
		// V15 v15a cases 37-39: a local.
		{"local_assign", `r = (a = big + one) - 16777216.0; llOwnerSay((string)r + " " + (string)(a - 16777216.0));`, "1.000000 0.000000"},
		{"local_compound", `c = big; r = (c += onef) - 16777216.0; llOwnerSay((string)r + " " + (string)(c - 16777216.0));`, "1.000000 0.000000"},
		{"local_preinc", `c = big; r = (++c) - 16777216.0; llOwnerSay((string)r + " " + (string)(c - 16777216.0));`, "1.000000 0.000000"},
		// S31 s31a: the other local shapes.
		{"local_int", `r = (a = n) - 16777216.0; llOwnerSay((string)r + " " + (string)(a - 16777216.0));`, "1.000000 0.000000"},
		{"local_sub", `c = big + 2 * onef; r = (c -= onef) - 16777216.0; llOwnerSay((string)r + " " + (string)(c - 16777216.0));`, "1.000000 0.000000"},
		{"local_predec", `c = big + 2 * onef; r = (--c) - 16777216.0; llOwnerSay((string)r + " " + (string)(c - 16777216.0));`, "1.000000 0.000000"},
		{"local_postinc_old_value", `c = big; r = (c++) - 16777216.0; llOwnerSay((string)r + " " + (string)(c - 16777216.0));`, "0.000000 0.000000"},
		// S31 s31a: a parameter is like a local.
		{"param_assign", `Pa(0.0); llOwnerSay((string)Gr + " " + (string)Gv);`, "1.000000 0.000000"},
		{"param_compound", `Pc(big); llOwnerSay((string)Gr + " " + (string)Gv);`, "1.000000 0.000000"},
		{"param_preinc", `Pi(big); llOwnerSay((string)Gr + " " + (string)Gv);`, "1.000000 0.000000"},
		// S31 s31a: a global or a component gives the float32 it holds.
		{"global_assign", `r = (G = big + one) - 16777216.0; llOwnerSay((string)r + " " + (string)(G - 16777216.0));`, "0.000000 0.000000"},
		{"global_int", `r = (G = n) - 16777216.0; llOwnerSay((string)r + " " + (string)(G - 16777216.0));`, "0.000000 0.000000"},
		{"global_compound", `G = big; r = (G += onef) - 16777216.0; llOwnerSay((string)r + " " + (string)(G - 16777216.0));`, "0.000000 0.000000"},
		{"global_preinc", `G = big; r = (++G) - 16777216.0; llOwnerSay((string)r + " " + (string)(G - 16777216.0));`, "0.000000 0.000000"},
		{"vector_component", `r = (v.x = big + one) - 16777216.0; llOwnerSay((string)r + " " + (string)(v.x - 16777216.0));`, "0.000000 0.000000"},
		{"vector_component_int", `r = (v.x = n) - 16777216.0; llOwnerSay((string)r + " " + (string)(v.x - 16777216.0));`, "0.000000 0.000000"},
		{"vector_component_compound", `v.y = big; r = (v.y += onef) - 16777216.0; llOwnerSay((string)r + " " + (string)(v.y - 16777216.0));`, "0.000000 0.000000"},
		{"global_vector_preinc", `GV.z = big; r = (++GV.z) - 16777216.0; llOwnerSay((string)r + " " + (string)(GV.z - 16777216.0));`, "0.000000 0.000000"},
		{"rotation_component", `r = (q.s = big + one) - 16777216.0; llOwnerSay((string)r + " " + (string)(q.s - 16777216.0));`, "0.000000 0.000000"},
		{"global_rotation_compound", `GQ.x = big; r = (GQ.x += onef) - 16777216.0; llOwnerSay((string)r + " " + (string)(GQ.x - 16777216.0));`, "0.000000 0.000000"},
		// The value of an integer stored into a float is a float.
		{"local_int_is_float", `llOwnerSay((string)(a = 5));`, "5.000000"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScriptOpts(t, pre+tc.body+"\n} }", []string{"no-optimize"})
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- Bitwise and shift operators ----------------------------------------------

func TestBitwiseOps(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"bitwise_or",
			`default { state_entry() { integer r = 5 | 2; llOwnerSay((string)r); } }`,
			"7",
		},
		{
			"bitwise_and",
			`default { state_entry() { integer r = 6 & 3; llOwnerSay((string)r); } }`,
			"2",
		},
		{
			"bitwise_xor",
			`default { state_entry() { integer r = 5 ^ 3; llOwnerSay((string)r); } }`,
			"6",
		},
		{
			"shift_left",
			`default { state_entry() { integer r = 1 << 3; llOwnerSay((string)r); } }`,
			"8",
		},
		{
			"shift_right",
			`default { state_entry() { integer r = 16 >> 2; llOwnerSay((string)r); } }`,
			"4",
		},
		{
			"bitwise_not",
			`default { state_entry() { integer r = ~0; llOwnerSay((string)r); } }`,
			"-1",
		},
		{
			"logical_not_false",
			`default { state_entry() { llOwnerSay((string)(!0)); } }`,
			"1",
		},
		{
			"logical_not_true",
			`default { state_entry() { llOwnerSay((string)(!1)); } }`,
			"0",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- Compound assignment operators --------------------------------------------

func TestCompoundAssignment(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"add_assign",
			`default { state_entry() { integer x = 3; x += 2; llOwnerSay((string)x); } }`,
			"5",
		},
		{
			"sub_assign",
			`default { state_entry() { integer x = 5; x -= 3; llOwnerSay((string)x); } }`,
			"2",
		},
		{
			"mul_assign",
			`default { state_entry() { integer x = 4; x *= 3; llOwnerSay((string)x); } }`,
			"12",
		},
		{
			"div_assign",
			`default { state_entry() { integer x = 10; x /= 2; llOwnerSay((string)x); } }`,
			"5",
		},
		{
			"mod_assign",
			`default { state_entry() { integer x = 7; x %= 3; llOwnerSay((string)x); } }`,
			"1",
		},
		{
			"or_assign",
			`default { state_entry() { integer x = 4; x |= 3; llOwnerSay((string)x); } }`,
			"7",
		},
		{
			"and_assign",
			`default { state_entry() { integer x = 7; x &= 5; llOwnerSay((string)x); } }`,
			"5",
		},
		{
			"xor_assign",
			`default { state_entry() { integer x = 6; x ^= 3; llOwnerSay((string)x); } }`,
			"5",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- Prefix operators ---------------------------------------------------------

func TestPrefixOperators(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"neg_float",
			`default { state_entry() { float x = 3.5; float r = -x; llOwnerSay((string)r); } }`,
			"-3.500000",
		},
		{
			"preinc_int",
			`default { state_entry() { integer x = 4; integer r = ++x; llOwnerSay((string)r); llOwnerSay((string)x); } }`,
			"5\n5",
		},
		{
			"predec_int",
			`default { state_entry() { integer x = 4; integer r = --x; llOwnerSay((string)r); llOwnerSay((string)x); } }`,
			"3\n3",
		},
		{
			"postinc_int",
			`default { state_entry() { integer x = 4; integer r = x++; llOwnerSay((string)r); llOwnerSay((string)x); } }`,
			"4\n5",
		},
		{
			"neg_vector",
			`default { state_entry() { vector v = <1.0, 2.0, 3.0>; vector r = -v; llOwnerSay((string)r.x); } }`,
			"-1.000000",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- Vector arithmetic --------------------------------------------------------

func TestVectorArithmetic(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"add",
			`default { state_entry() { vector a = <1,2,3>; vector b = <4,5,6>; vector r = a + b; llOwnerSay((string)r.x); } }`,
			"5.000000",
		},
		{
			"sub",
			`default { state_entry() { vector a = <4,5,6>; vector b = <1,2,3>; vector r = a - b; llOwnerSay((string)r.z); } }`,
			"3.000000",
		},
		{
			"scale_float",
			`default { state_entry() { vector v = <2.0, 4.0, 6.0>; float s = 0.5; vector r = v * s; llOwnerSay((string)r.x); } }`,
			"1.000000",
		},
		{
			"scale_int",
			`default { state_entry() { vector v = <1.0, 2.0, 3.0>; vector r = v * 3; llOwnerSay((string)r.y); } }`,
			"6.000000",
		},
		{
			"div_float",
			`default { state_entry() { vector v = <4.0, 6.0, 8.0>; float s = 2.0; vector r = v / s; llOwnerSay((string)r.x); } }`,
			"2.000000",
		},
		{
			// vector * vector is a dot product; the parser types it as vector
			// but the simulator returns float, so cast inline.
			"dot_product",
			`default { state_entry() { vector a = <1.0, 0.0, 0.0>; vector b = <1.0, 0.0, 0.0>; llOwnerSay((string)(a * b)); } }`,
			"1.000000",
		},
		{
			"equal",
			`default { state_entry() { vector a = <1,2,3>; vector b = <1,2,3>; llOwnerSay((string)(a == b)); } }`,
			"1",
		},
		{
			"not_equal",
			`default { state_entry() { vector a = <1,2,3>; vector b = <1,2,4>; llOwnerSay((string)(a != b)); } }`,
			"1",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- Rotation arithmetic ------------------------------------------------------

func TestRotationArithmetic(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"identity_mul",
			`default { state_entry() {
				rotation a = <0,0,0,1>;
				rotation b = <0,0,0,1>;
				rotation r = a * b;
				llOwnerSay((string)r.s);
			} }`,
			"1.000000",
		},
		{
			"equal",
			`default { state_entry() {
				rotation a = <0,0,0,1>;
				rotation b = <0,0,0,1>;
				llOwnerSay((string)(a == b));
			} }`,
			"1",
		},
		{
			"not_equal",
			`default { state_entry() {
				rotation a = <0,0,0,1>;
				rotation b = <0,0,0,0>;
				llOwnerSay((string)(a != b));
			} }`,
			"1",
		},
		{
			// Probed in-world (Fix-Plan.md item 2.7):
			// <1.0,2.0,3.0,4.0> + <0.5,0.5,0.5,0.5> = <1.5,2.5,3.5,4.5>
			"add",
			`default { state_entry() {
				rotation a = <1.0,2.0,3.0,4.0>;
				rotation b = <0.5,0.5,0.5,0.5>;
				rotation r = a + b;
				llOwnerSay((string)r);
			} }`,
			"<1.50000, 2.50000, 3.50000, 4.50000>",
		},
		{
			"subtract",
			`default { state_entry() {
				rotation a = <1.0,2.0,3.0,4.0>;
				rotation b = <0.5,0.5,0.5,0.5>;
				rotation r = a - b;
				llOwnerSay((string)r);
			} }`,
			"<0.50000, 1.50000, 2.50000, 3.50000>",
		},
		{
			// vector * rotation applies the rotation (NOT its inverse):
			// +X rotated +90 about Z -> +Y. In-world ground truth (D22,
			// explore Round 127); the old code returned <0,-1,0>.
			"vec_mul_rot_z90",
			`default { state_entry() {
				rotation q = <0,0,0.70710678,0.70710678>;
				llOwnerSay((string)(<1,0,0> * q));
			} }`,
			"<0.00000, 1.00000, 0.00000>",
		},
		{
			// vector / rotation applies the INVERSE rotation: +X -> -Y.
			"vec_div_rot_z90",
			`default { state_entry() {
				rotation q = <0,0,0.70710678,0.70710678>;
				llOwnerSay((string)(<1,0,0> / q));
			} }`,
			"<0.00000, -1.00000, 0.00000>",
		},
		{
			// rotation COMPOSITION order: a*b means "apply a then b", so
			// v*(qx*qz) == (v*qx)*qz. +X is on the X axis (qx leaves it), then
			// qz takes +X -> +Y. In-world ground truth (D23, explore Round 130);
			// the old code computed qz*qx and returned <0,0,1>.
			"rot_compose_xz",
			`default { state_entry() {
				rotation qx = <0.70710678,0,0,0.70710678>;
				rotation qz = <0,0,0.70710678,0.70710678>;
				llOwnerSay((string)(<1,0,0> * (qx * qz)));
			} }`,
			"<0.00000, 1.00000, 0.00000>",
		},
		{
			// opposite order qz*qx -> +X by qz first (+Y) then qx (+Y->+Z).
			"rot_compose_zx",
			`default { state_entry() {
				rotation qx = <0.70710678,0,0,0.70710678>;
				rotation qz = <0,0,0.70710678,0.70710678>;
				llOwnerSay((string)(<1,0,0> * (qz * qx)));
			} }`,
			"<0.00000, 0.00000, 1.00000>",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- List operations (listOp) -------------------------------------------------

func TestListConcat(t *testing.T) {
	src := `default { state_entry() {
		list a = [1, 2];
		list b = [3, 4];
		list r = a + b;
		llOwnerSay((string)llGetListLength(r));
		llOwnerSay(llList2String(r, 2));
	} }`
	got := runScript(t, src)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 || lines[0] != "4" || lines[1] != "3" {
		t.Errorf("got %q, want \"4\\n3\"", got)
	}
}

func TestListConcatScalar(t *testing.T) {
	// list + scalar appends a single element.
	src := `default { state_entry() {
		list l = [1, 2];
		list r = l + 3;
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	if got != "3" {
		t.Errorf("got %q, want %q", got, "3")
	}
}

// -- Vector builtins (exercise varg) ------------------------------------------

func TestVectorBuiltins(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"llVecMag",
			`default { state_entry() { float x = 3.0; float y = 4.0; vector v = <x, y, 0.0>; float r = llVecMag(v); llOwnerSay((string)r); } }`,
			"5.000000",
		},
		{
			"llVecDist",
			`default { state_entry() {
				vector a = <0.0, 0.0, 0.0>;
				vector b = <3.0, 4.0, 0.0>;
				float r = llVecDist(a, b);
				llOwnerSay((string)r);
			} }`,
			"5.000000",
		},
		{
			"llVecNorm_x",
			`default { state_entry() {
				vector v = <5.0, 0.0, 0.0>;
				vector n = llVecNorm(v);
				llOwnerSay((string)n.x);
			} }`,
			"1.000000",
		},
		{
			"llVecNorm_zero",
			`default { state_entry() {
				float z = 0.0;
				vector v = <z, z, z>;
				vector n = llVecNorm(v);
				llOwnerSay((string)n.x);
			} }`,
			"0.000000",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- Rotation builtins (exercise rarg) ----------------------------------------

func TestRotationBuiltins(t *testing.T) {
	t.Run("llRot2Angle_identity", func(t *testing.T) {
		// Identity rotation has angle 0.
		src := `default { state_entry() {
			rotation r = <0.0, 0.0, 0.0, 1.0>;
			float a = llRot2Angle(r);
			llOwnerSay((string)a);
		} }`
		got := runScript(t, src)
		if got != "0.000000" {
			t.Errorf("got %q, want %q", got, "0.000000")
		}
	})

	t.Run("llNormalizeRot_identity", func(t *testing.T) {
		// Normalizing an already-unit rotation returns itself.
		src := `default { state_entry() {
			rotation r = <0.0, 0.0, 0.0, 1.0>;
			rotation n = llNormalizeRot(r);
			llOwnerSay((string)n.s);
		} }`
		got := runScript(t, src)
		if got != "1.000000" {
			t.Errorf("got %q, want %q", got, "1.000000")
		}
	})

	t.Run("llEuler2Rot_zero", func(t *testing.T) {
		// Zero Euler angles -> identity rotation (s component = 1).
		src := `default { state_entry() {
			vector e = <0.0, 0.0, 0.0>;
			rotation r = llEuler2Rot(e);
			llOwnerSay((string)r.s);
		} }`
		got := runScript(t, src)
		if got != "1.000000" {
			t.Errorf("got %q, want %q", got, "1.000000")
		}
	})

	t.Run("llRot2Euler_identity", func(t *testing.T) {
		// Identity rotation -> zero Euler angles.
		src := `default { state_entry() {
			rotation r = <0.0, 0.0, 0.0, 1.0>;
			vector e = llRot2Euler(r);
			llOwnerSay((string)e.x);
		} }`
		got := runScript(t, src)
		if got != "0.000000" {
			t.Errorf("got %q, want %q", got, "0.000000")
		}
	})
}

// -- llGetPrimitiveParams / llSetPrimitiveParams ------------------------------

func TestGetSetPrimParams(t *testing.T) {
	t.Run("PRIM_NAME", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([27, "TestPrim"]);
			list r = llGetPrimitiveParams([27]);
			llOwnerSay(llList2String(r, 0));
		} }`
		got := runScript(t, src)
		if got != "TestPrim" {
			t.Errorf("got %q, want %q", got, "TestPrim")
		}
	})

	t.Run("PRIM_DESC", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([28, "A description"]);
			list r = llGetPrimitiveParams([28]);
			llOwnerSay(llList2String(r, 0));
		} }`
		got := runScript(t, src)
		if got != "A description" {
			t.Errorf("got %q, want %q", got, "A description")
		}
	})

	t.Run("PRIM_POSITION_roundtrip", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([6, <5.0, 6.0, 5.0>]);
			list r = llGetPrimitiveParams([6]);
			vector p = llList2Vector(r, 0);
			llOwnerSay((string)p.x);
		} }`
		got := runScript(t, src)
		if got != "5.000000" {
			t.Errorf("got %q, want %q", got, "5.000000")
		}
	})

	t.Run("PRIM_SIZE_roundtrip", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([7, <2.0, 3.0, 4.0>]);
			list r = llGetPrimitiveParams([7]);
			vector s = llList2Vector(r, 0);
			llOwnerSay((string)s.y);
		} }`
		got := runScript(t, src)
		if got != "3.000000" {
			t.Errorf("got %q, want %q", got, "3.000000")
		}
	})

	t.Run("PRIM_TYPE_box", func(t *testing.T) {
		// Default object is a box (type 0).
		src := `default { state_entry() {
			list r = llGetPrimitiveParams([9]);
			llOwnerSay((string)llList2Integer(r, 0));
		} }`
		got := runScript(t, src)
		if got != "0" {
			t.Errorf("got %q, want box type 0", got)
		}
	})
}

// -- primForLink / llGetLinkKey -----------------------------------------------

func TestGetLinkKey(t *testing.T) {
	// Build a two-prim object and verify llGetLinkKey returns the right UUIDs.
	root := &simulator.Box{PrimBase: &simulator.PrimBase{
		UUID:  simulator.NewUUID(),
		Owner: simulator.NullKey,
		Name:  "Root",
	}}
	child := &simulator.Box{PrimBase: &simulator.PrimBase{
		UUID:  simulator.NewUUID(),
		Owner: simulator.NullKey,
		Name:  "Child",
	}}
	obj := &simulator.Object{Prims: []simulator.Prim{root, child}}
	root.Object = obj
	child.Object = obj

	result := lslParse("test", []byte(`default { state_entry() {
		key k = llGetLinkKey(1);
		llOwnerSay((string)k);
	} }`))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, root, &buf)
	sim.Drain("default")
	got := strings.TrimSpace(buf.String())
	if got != root.UUID {
		t.Errorf("llGetLinkKey(1) = %q, want root UUID %q", got, root.UUID)
	}
}

// -- valEqual cross-type paths ------------------------------------------------

func TestValEqualCrossTypes(t *testing.T) {
	// int == float comparison.
	src := `default { state_entry() {
		integer i = 2;
		float f = 2.0;
		llOwnerSay((string)(i == f));
	} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("int==float: got %q, want %q", got, "1")
	}
}

// -- string comparison operators (string < string etc. is not valid LSL) ------
// The simulator implements stringStringOp with <, >, <=, >= but the parser
// rejects these type combinations, so they cannot be tested via LSL scripts.

// -- rotation / rotation (rotConjugate) ---------------------------------------

func TestRotationDivision(t *testing.T) {
	// identity / identity = identity; s component should be 1.
	src := `default { state_entry() {
		rotation a = <0.0, 0.0, 0.0, 1.0>;
		rotation b = <0.0, 0.0, 0.0, 1.0>;
		rotation r = a / b;
		llOwnerSay((string)r.s);
	} }`
	got := runScript(t, src)
	if got != "1.000000" {
		t.Errorf("got %q, want %q", got, "1.000000")
	}
}

// -- vector * rotation (vectorRotate) -----------------------------------------

func TestVectorRotate(t *testing.T) {
	// Rotating <1,0,0> by the identity rotation returns <1,0,0>.
	src := `default { state_entry() {
		vector v = <1.0, 0.0, 0.0>;
		rotation r = <0.0, 0.0, 0.0, 1.0>;
		vector res = v * r;
		llOwnerSay((string)res.x);
	} }`
	got := runScript(t, src)
	if got != "1.000000" {
		t.Errorf("got %q, want %q", got, "1.000000")
	}
}

// -- field ++ / -- (modifyLValue Binop branch) --------------------------------

func TestFieldPostfixIncrement(t *testing.T) {
	// v.x++ returns the old value; v.x is updated.
	src := `default { state_entry() {
		vector v = <1.0, 0.0, 0.0>;
		float old = v.x++;
		llOwnerSay((string)old);
		llOwnerSay((string)v.x);
	} }`
	got := runScript(t, src)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 || lines[0] != "1.000000" || lines[1] != "2.000000" {
		t.Errorf("got %q, want \"1.000000\\n2.000000\"", got)
	}
}

func TestFieldPostfixDecrement(t *testing.T) {
	src := `default { state_entry() {
		vector v = <3.0, 0.0, 0.0>;
		v.x--;
		llOwnerSay((string)v.x);
	} }`
	got := runScript(t, src)
	if got != "2.000000" {
		t.Errorf("got %q, want %q", got, "2.000000")
	}
}

// -- field compound assign (evalLValue Binop + compoundOp) --------------------

func TestFieldCompoundAssign(t *testing.T) {
	src := `default { state_entry() {
		vector v = <2.0, 0.0, 0.0>;
		v.x += 3.0;
		llOwnerSay((string)v.x);
	} }`
	got := runScript(t, src)
	if got != "5.000000" {
		t.Errorf("got %q, want %q", got, "5.000000")
	}
}

func TestRotFieldCompoundAssign(t *testing.T) {
	src := `default { state_entry() {
		rotation r = <0.0, 0.0, 0.0, 1.0>;
		r.s -= 0.5;
		llOwnerSay((string)r.s);
	} }`
	got := runScript(t, src)
	if got != "0.500000" {
		t.Errorf("got %q, want %q", got, "0.500000")
	}
}

// -- additional float comparisons (floatFloatOp >, <=) ------------------------

func TestFloatCompareExtra(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"greater",
			`default { state_entry() { float x = 2.0; float y = 1.0; llOwnerSay((string)(x > y)); } }`,
			"1",
		},
		{
			"leq",
			`default { state_entry() { float x = 1.0; float y = 2.0; llOwnerSay((string)(x <= y)); } }`,
			"1",
		},
		{
			"leq_equal",
			`default { state_entry() { float x = 2.0; float y = 2.0; llOwnerSay((string)(x <= y)); } }`,
			"1",
		},
		{
			"not_greater",
			`default { state_entry() { float x = 1.0; float y = 2.0; llOwnerSay((string)(x > y)); } }`,
			"0",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- list operations (listOp EQ / NEQ / subtraction) --------------------------

func TestListOpsEqNEQ(t *testing.T) {
	t.Run("empty_eq_empty", func(t *testing.T) {
		src := `default { state_entry() {
			list l = [];
			integer b = (l == []);
			llOwnerSay((string)b);
		} }`
		got := runScript(t, src)
		if got != "1" {
			t.Errorf("got %q, want %q", got, "1")
		}
	})

	t.Run("nonempty_neq_empty_returns_length", func(t *testing.T) {
		// (list != []) returns the length of the list.
		src := `default { state_entry() {
			list l = [10, 20];
			integer n = (l != []);
			llOwnerSay((string)n);
		} }`
		got := runScript(t, src)
		if got != "2" {
			t.Errorf("got %q, want %q", got, "2")
		}
	})

	t.Run("nonempty_eq_nonempty_by_length", func(t *testing.T) {
		// Two lists of the same length are equal.
		src := `default { state_entry() {
			list a = [1, 2];
			list b = [3, 4];
			llOwnerSay((string)(a == b));
		} }`
		got := runScript(t, src)
		if got != "1" {
			t.Errorf("got %q, want %q", got, "1")
		}
	})
}

// -- valEqual for more types --------------------------------------------------

func TestValEqualMoreTypes(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"key_eq_key",
			`default { state_entry() {
				key a = "00000000-0000-0000-0000-000000000000";
				key b = "00000000-0000-0000-0000-000000000000";
				llOwnerSay((string)(a == b));
			} }`,
			"1",
		},
		{
			"vector_eq_vector",
			`default { state_entry() {
				vector a = <1.0, 2.0, 3.0>;
				vector b = <1.0, 2.0, 3.0>;
				llOwnerSay((string)(a == b));
			} }`,
			"1",
		},
		{
			"rotation_eq_rotation",
			`default { state_entry() {
				rotation a = <0.0, 0.0, 0.0, 1.0>;
				rotation b = <0.0, 0.0, 0.0, 1.0>;
				llOwnerSay((string)(a == b));
			} }`,
			"1",
		},
		{
			"list_eq_by_length",
			`default { state_entry() {
				list a = [1, 2];
				list b = [3, 4];
				llOwnerSay((string)(a == b));
			} }`,
			"1",
		},
		{
			"string_eq_key",
			`default { state_entry() {
				string s = "hello";
				key k = "hello";
				llOwnerSay((string)(s == k));
			} }`,
			"1",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- getPrimParams extra cases ------------------------------------------------

func TestGetPrimParamsExtra(t *testing.T) {
	t.Run("PRIM_ROTATION_roundtrip", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([8, <0.0, 0.0, 0.0, 1.0>]);
			list r = llGetPrimitiveParams([8]);
			rotation rot = llList2Rot(r, 0);
			llOwnerSay((string)rot.s);
		} }`
		got := runScript(t, src)
		if got != "1.000000" {
			t.Errorf("got %q, want %q", got, "1.000000")
		}
	})

	t.Run("PRIM_MATERIAL_returns_3", func(t *testing.T) {
		// A fresh cube's default material is PRIM_MATERIAL_WOOD (3), not stone (D16).
		src := `default { state_entry() {
			list r = llGetPrimitiveParams([2]);
			llOwnerSay((string)llList2Integer(r, 0));
		} }`
		got := runScript(t, src)
		if got != "3" {
			t.Errorf("got %q, want %q", got, "3")
		}
	})

	t.Run("PRIM_PHYSICS_returns_0", func(t *testing.T) {
		src := `default { state_entry() {
			list r = llGetPrimitiveParams([3]);
			llOwnerSay((string)llList2Integer(r, 0));
		} }`
		got := runScript(t, src)
		if got != "0" {
			t.Errorf("got %q, want %q", got, "0")
		}
	})

	t.Run("PRIM_PHANTOM_returns_0", func(t *testing.T) {
		src := `default { state_entry() {
			list r = llGetPrimitiveParams([5]);
			llOwnerSay((string)llList2Integer(r, 0));
		} }`
		got := runScript(t, src)
		if got != "0" {
			t.Errorf("got %q, want %q", got, "0")
		}
	})

	t.Run("PRIM_TEXTURE_returns_4_values", func(t *testing.T) {
		src := `default { state_entry() {
			list r = llGetPrimitiveParams([17, 0]);
			llOwnerSay((string)llGetListLength(r));
		} }`
		got := runScript(t, src)
		if got != "4" {
			t.Errorf("got %q, want %q", got, "4")
		}
	})

	t.Run("PRIM_COLOR_returns_2_values", func(t *testing.T) {
		src := `default { state_entry() {
			list r = llGetPrimitiveParams([18, 0]);
			llOwnerSay((string)llGetListLength(r));
		} }`
		got := runScript(t, src)
		if got != "2" {
			t.Errorf("got %q, want %q", got, "2")
		}
	})

	t.Run("PRIM_FLEXIBLE_returns_7_values", func(t *testing.T) {
		src := `default { state_entry() {
			list r = llGetPrimitiveParams([21]);
			llOwnerSay((string)llGetListLength(r));
		} }`
		got := runScript(t, src)
		if got != "7" {
			t.Errorf("got %q, want %q", got, "7")
		}
	})

	t.Run("PRIM_POINT_LIGHT_returns_5_values", func(t *testing.T) {
		src := `default { state_entry() {
			list r = llGetPrimitiveParams([23]);
			llOwnerSay((string)llGetListLength(r));
		} }`
		got := runScript(t, src)
		if got != "5" {
			t.Errorf("got %q, want %q", got, "5")
		}
	})

	t.Run("PRIM_ROT_LOCAL", func(t *testing.T) {
		src := `default { state_entry() {
			list r = llGetPrimitiveParams([29]);
			rotation rot = llList2Rot(r, 0);
			llOwnerSay((string)rot.s);
		} }`
		got := runScript(t, src)
		if got != "1.000000" {
			t.Errorf("got %q, want %q", got, "1.000000")
		}
	})

	t.Run("PRIM_POS_LOCAL", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([6, <1.0, 2.0, 3.0>]);
			list r = llGetPrimitiveParams([33]);
			vector p = llList2Vector(r, 0);
			llOwnerSay((string)p.y);
		} }`
		got := runScript(t, src)
		if got != "2.000000" {
			t.Errorf("got %q, want %q", got, "2.000000")
		}
	})
}

// -- setPrimParams extra cases ------------------------------------------------

func TestSetPrimParamsExtra(t *testing.T) {
	t.Run("PRIM_PHYSICS_roundtrip", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([3, 1]);
			list r = llGetPrimitiveParams([3]);
			llOwnerSay((string)llList2Integer(r, 0));
		} }`
		got := runScript(t, src)
		// physics is now stored and retrieved
		if got != "1" {
			t.Errorf("got %q, want %q", got, "1")
		}
	})

	t.Run("PRIM_TEMP_ON_REZ_roundtrip", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([4, 1]);
			list r = llGetPrimitiveParams([4]);
			llOwnerSay((string)llList2Integer(r, 0));
		} }`
		got := runScript(t, src)
		if got != "1" {
			t.Errorf("got %q, want %q", got, "1")
		}
	})

	t.Run("PRIM_PHANTOM_roundtrip", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([5, 1]);
			list r = llGetPrimitiveParams([5]);
			llOwnerSay((string)llList2Integer(r, 0));
		} }`
		got := runScript(t, src)
		if got != "1" {
			t.Errorf("got %q, want %q", got, "1")
		}
	})

	t.Run("PRIM_TYPE_set_type_field", func(t *testing.T) {
		// Set PRIM_TYPE to sphere (type 3).
		src := `default { state_entry() {
			llSetPrimitiveParams([9, 3, 0, <0.0, 1.0, 0.0>, 0.0, <0.0, 0.0, 0.0>, <0.0, 1.0, 0.0>]);
			list r = llGetPrimitiveParams([9]);
			llOwnerSay((string)llList2Integer(r, 0));
		} }`
		got := runScript(t, src)
		if got != "3" {
			t.Errorf("got %q, want %q", got, "3")
		}
	})

	t.Run("PRIM_TEXTURE_consumed", func(t *testing.T) {
		// PRIM_TEXTURE consumes 5 args; verify no panic.
		src := `default { state_entry() {
			llSetPrimitiveParams([17, 0, "tex-uuid", <1,1,0>, <0,0,0>, 0.0]);
			llOwnerSay("ok");
		} }`
		got := runScript(t, src)
		if got != "ok" {
			t.Errorf("got %q, want %q", got, "ok")
		}
	})

	t.Run("PRIM_COLOR_consumed", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([18, 0, <1,1,1>, 1.0]);
			llOwnerSay("ok");
		} }`
		got := runScript(t, src)
		if got != "ok" {
			t.Errorf("got %q, want %q", got, "ok")
		}
	})

	t.Run("PRIM_FLEXIBLE_consumed", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([21, 0, 2, 0.1, 0.1, 0.0, 0.0, <0,0,0>]);
			llOwnerSay("ok");
		} }`
		got := runScript(t, src)
		if got != "ok" {
			t.Errorf("got %q, want %q", got, "ok")
		}
	})

	t.Run("PRIM_POINT_LIGHT_consumed", func(t *testing.T) {
		src := `default { state_entry() {
			llSetPrimitiveParams([23, 1, <1,1,1>, 1.0, 10.0, 0.75]);
			llOwnerSay("ok");
		} }`
		got := runScript(t, src)
		if got != "ok" {
			t.Errorf("got %q, want %q", got, "ok")
		}
	})
}

// -- primForLink: LINK_THIS (-4) and single-prim link=0 -----------------------

func TestPrimLinkThis(t *testing.T) {
	// LINK_THIS = -4; should return the script's own prim UUID.
	src := `default { state_entry() {
		key k = llGetLinkKey(-4);
		llOwnerSay((string)k);
	} }`
	box := simulator.DefaultObject()
	ownKey := box.Base().UUID

	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, box, &buf)
	sim.Drain("default")
	got := strings.TrimSpace(buf.String())
	if got != ownKey {
		t.Errorf("LINK_THIS: got %q, want own UUID %q", got, ownKey)
	}
}

func TestPrimLinkRoot_single(t *testing.T) {
	// A prim that is not linked is link 0, so link 1 (LINK_ROOT) is not there.
	src := `default { state_entry() {
		key k = llGetLinkKey(1);
		llOwnerSay((string)k);
	} }`
	box := &simulator.Box{PrimBase: &simulator.PrimBase{
		UUID:  simulator.NewUUID(),
		Owner: simulator.NullKey,
	}}
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, box, &buf)
	sim.Drain("default")
	got := strings.TrimSpace(buf.String())
	if got != simulator.NullKey {
		t.Errorf("LINK_ROOT single-prim: got %q, want NULL_KEY", got)
	}
}

// -- execStmt: do-while / jump+label / state switch / return -----------------

// -- jump to a label in an outer block (execBlock propagation) ----------------

func TestJumpToOuterBlock(t *testing.T) {
	// @done is in the outer state_entry block; the jump fires inside a for-loop
	// body block. execBlock for the for body cannot find @done and propagates
	// the jumpSignal outward, where the outer execBlock resolves it.
	src := `default { state_entry() {
		integer x = 0;
		integer i;
		for (i = 0; i < 1; i++) {
			x = 1;
			jump done;
			x = 99;
		}
		x = 99;
		@done;
		llOwnerSay((string)x);
	} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("got %q, want %q", got, "1")
	}
}

func TestDoWhile(t *testing.T) {
	src := `default { state_entry() {
		integer i = 0;
		do {
			i++;
		} while (i < 3);
		llOwnerSay((string)i);
	} }`
	got := runScript(t, src)
	if got != "3" {
		t.Errorf("got %q, want %q", got, "3")
	}
}

func TestUserFunctionReturn(t *testing.T) {
	src := `
	integer add(integer a, integer b) { return a + b; }
	default { state_entry() {
		llOwnerSay((string)add(3, 4));
	} }`
	got := runScript(t, src)
	if got != "7" {
		t.Errorf("got %q, want %q", got, "7")
	}
}

// TestStateSwitch and TestJump are already covered in sim_test.go.

// -- evalPrefix: rotation negation -------------------------------------------

func TestNegateRotation(t *testing.T) {
	src := `default { state_entry() {
		rotation r = <0.0, 0.0, 0.0, 1.0>;
		rotation n = -r;
		llOwnerSay((string)n.s);
	} }`
	got := runScript(t, src)
	if got != "-1.000000" {
		t.Errorf("got %q, want %q", got, "-1.000000")
	}
}

// -- evalPostfix: integer x-- ------------------------------------------------

func TestIntPostfixDecrement(t *testing.T) {
	src := `default { state_entry() {
		integer x = 5;
		integer old = x--;
		llOwnerSay((string)old);
		llOwnerSay((string)x);
	} }`
	got := runScript(t, src)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 || lines[0] != "5" || lines[1] != "4" {
		t.Errorf("got %q, want \"5\\n4\"", got)
	}
}

// -- execNode Statement path (single-statement body without braces) -----------

func TestExecNodeStatement(t *testing.T) {
	// Single-statement while body is a Statement node, not a Block.
	src := `default { state_entry() {
		integer x = 0;
		while (x < 3) x++;
		llOwnerSay((string)x);
	} }`
	got := runScript(t, src)
	if got != "3" {
		t.Errorf("got %q, want %q", got, "3")
	}
}

// -- lslIndex negative index --------------------------------------------------

func TestNegativeListIndex(t *testing.T) {
	// Negative index -1 accesses the last element.
	src := `default { state_entry() {
		list l = ["a", "b", "c"];
		llOwnerSay(llList2String(l, -1));
	} }`
	got := runScript(t, src)
	if got != "c" {
		t.Errorf("got %q, want %q", got, "c")
	}
}

func TestNegativeSubStringIndex(t *testing.T) {
	// llGetSubString with negative indices exercises lslIndex negative path.
	// Use llGetObjectName() to prevent optimizer from constant-folding.
	src := `default { state_entry() {
		string name = llGetObjectName();
		llOwnerSay(llGetSubString(name, -2, -1));
	} }`
	got := runScript(t, src)
	// Default object name is "Object"; last 2 chars are "ct".
	if got != "ct" {
		t.Errorf("got %q, want %q", got, "ct")
	}
}

// -- floatFloatOp: > and <= with fractional values (bypass optimizer) ---------

func TestFloatCompareRuntime(t *testing.T) {
	// Use fractional values so the optimizer cannot constant-fold to integer.
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"greater_true",
			`default { state_entry() { float x = 2.5; float y = 1.5; llOwnerSay((string)(x > y)); } }`,
			"1",
		},
		{
			"greater_false",
			`default { state_entry() { float x = 1.5; float y = 2.5; llOwnerSay((string)(x > y)); } }`,
			"0",
		},
		{
			"leq_true",
			`default { state_entry() { float x = 1.5; float y = 2.5; llOwnerSay((string)(x <= y)); } }`,
			"1",
		},
		{
			"leq_equal",
			`default { state_entry() { float x = 1.5; float y = 1.5; llOwnerSay((string)(x <= y)); } }`,
			"1",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- compoundOp: use llAbs to prevent optimizer folding -----------------------

// rtInt returns a script fragment producing a runtime integer equal to n.
// llFrand(1) is always in [0,1) so (integer)llFrand(1) is always 0; adding n
// gives n, but the optimizer cannot determine the value at compile time.
func rtInt(n int) string {
	return fmt.Sprintf("%d + (integer)llFrand(1.0)", n)
}

func TestCompoundAssignRuntime(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"add_assign",
			`default { state_entry() { integer x = 5; $reference(x); x += 3; llOwnerSay((string)x); } }`,
			"8",
		},
		{
			"sub_assign",
			`default { state_entry() { integer x = 10; $reference(x); x -= 3; llOwnerSay((string)x); } }`,
			"7",
		},
		{
			"mul_assign",
			`default { state_entry() { integer x = 6; $reference(x); x *= 3; llOwnerSay((string)x); } }`,
			"18",
		},
		{
			"div_assign",
			`default { state_entry() { integer x = 12; $reference(x); x /= 4; llOwnerSay((string)x); } }`,
			"3",
		},
		{
			"mod_assign",
			`default { state_entry() { integer x = 10; $reference(x); x %= 3; llOwnerSay((string)x); } }`,
			"1",
		},
		{
			"or_assign",
			`default { state_entry() { integer x = 4; $reference(x); x |= 2; llOwnerSay((string)x); } }`,
			"6",
		},
		{
			"and_assign",
			`default { state_entry() { integer x = 7; $reference(x); x &= 5; llOwnerSay((string)x); } }`,
			"5",
		},
		{
			"xor_assign",
			`default { state_entry() { integer x = 6; $reference(x); x ^= 3; llOwnerSay((string)x); } }`,
			"5",
		},
		{
			"lshift_assign",
			`default { state_entry() { integer x = 1; $reference(x); x <<= 3; llOwnerSay((string)x); } }`,
			"8",
		},
		{
			"rshift_assign",
			`default { state_entry() { integer x = 16; $reference(x); x >>= 2; llOwnerSay((string)x); } }`,
			"4",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// -- getPrimParams: PRIM_TYPE returns Vector and float32 fields (fieldToValue) -

func TestGetPrimType_shape_fields(t *testing.T) {
	// Default box (type 0) has 6 shape fields: HoleShape(int), Cut(Vector),
	// Hollow(float32), Twist(Vector), TopSize(Vector), TopShear(Vector).
	// This exercises fieldToValue for int, Vector, and float32 cases.
	src := `default { state_entry() {
		list r = llGetPrimitiveParams([9]);
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	// 1 (type) + 6 (shape fields) = 7
	if got != "7" {
		t.Errorf("PRIM_TYPE list length: got %q, want %q", got, "7")
	}
}

// -- setPrimParams: PRIM_TYPE with shape fields (setFieldFromValue) -----------

func TestSetPrimType_shape_fields(t *testing.T) {
	// Set box shape fields including int, Vector, float32 to exercise
	// setFieldFromValue for all non-Rotation types.
	src := `default { state_entry() {
		llSetPrimitiveParams([9, 0, 16, <0.0, 1.0, 0.0>, 0.25, <0.0, 0.0, 0.0>, <1.0, 1.0, 0.0>, <0.0, 0.0, 0.0>]);
		list r = llGetPrimitiveParams([9]);
		integer holeShape = llList2Integer(r, 1);
		llOwnerSay((string)holeShape);
	} }`
	got := runScript(t, src)
	if got != "16" {
		t.Errorf("got %q, want %q", got, "16")
	}
}

// -- valEqual cross-type: int==float, float==float, key==string ---------------

func TestValEqualCrossType(t *testing.T) {
	// float == float hits valEqual KFloat case.
	// Use fractional literal so the value stays as FloatVal at runtime.
	src := `default { state_entry() {
		float a = 5.5;
		float b = 5.5;
		if (a == b) llOwnerSay("eq"); else llOwnerSay("ne");
	} }`
	if got := runScript(t, src); got != "eq" {
		t.Errorf("float==float: got %q, want %q", got, "eq")
	}

	// integer == float hits valEqual cross-type int/float.
	// Use a fractional float so it is stored as FloatVal at runtime.
	src = `default { state_entry() {
		integer a = 5;
		float b = 5.5;
		if (a == b) llOwnerSay("eq"); else llOwnerSay("ne");
	} }`
	if got := runScript(t, src); got != "ne" {
		t.Errorf("int==float cross-type: got %q, want %q", got, "ne")
	}

	// key == string hits valEqual cross-type string/key.
	// Compare the owner key with its own string representation.
	src = `default { state_entry() {
		key k = llGetOwner();
		string s = (string)k;
		if (k == s) llOwnerSay("eq"); else llOwnerSay("ne");
	} }`
	if got := runScript(t, src); got != "eq" {
		t.Errorf("key==string: got %q, want %q", got, "eq")
	}
}

// -- floatFloatOp: < and >= (% is dead - no parser support for float%float) --
// Use fractional literals so the optimizer keeps them as FloatConstant nodes,
// ensuring the values arrive in the simulator as FloatVal (not IntVal).

func TestFloatCompare(t *testing.T) {
	// float < float
	src := `default { state_entry() {
		float a = 3.5;
		float b = 5.5;
		if (a < b) llOwnerSay("lt"); else llOwnerSay("ge");
	} }`
	if got := runScript(t, src); got != "lt" {
		t.Errorf("float<float: got %q, want %q", got, "lt")
	}

	// float >= float
	src = `default { state_entry() {
		float a = 5.5;
		float b = 3.5;
		if (a >= b) llOwnerSay("ge"); else llOwnerSay("lt");
	} }`
	if got := runScript(t, src); got != "ge" {
		t.Errorf("float>=float: got %q, want %q", got, "ge")
	}
}

// -- applyArith BOOLEAN_AND / BOOLEAN_OR --------------------------------------

func TestBooleanOps(t *testing.T) {
	// && with both true
	src := `default { state_entry() {
		integer a = 1;
		integer b = 1;
		if (a && b) llOwnerSay("y"); else llOwnerSay("n");
	} }`
	if got := runScript(t, src); got != "y" {
		t.Errorf("&&: got %q, want %q", got, "y")
	}

	// || with first false, second true
	src = `default { state_entry() {
		integer a = 0;
		integer b = 1;
		if (a || b) llOwnerSay("y"); else llOwnerSay("n");
	} }`
	if got := runScript(t, src); got != "y" {
		t.Errorf("||: got %q, want %q", got, "y")
	}
}

// -- execStmt else branch -----------------------------------------------------

func TestIfElseBranch(t *testing.T) {
	// else branch of if-else with a runtime condition.
	src := `default { state_entry() {
		integer x = 0;
		if (x) llOwnerSay("then"); else llOwnerSay("else");
	} }`
	if got := runScript(t, src); got != "else" {
		t.Errorf("if-else: got %q, want %q", got, "else")
	}
}

// -- evalPrefix negate integer ------------------------------------------------

func TestNegateInt(t *testing.T) {
	// Negate an integer variable (hits evalPrefix KInt case).
	src := `default { state_entry() {
		integer a = 5;
		llOwnerSay((string)(-a));
	} }`
	if got := runScript(t, src); got != "-5" {
		t.Errorf("negate int: got %q, want %q", got, "-5")
	}
}

// -- vectorOp vector/float and vector/rotation --------------------------------

func TestVectorDivOps(t *testing.T) {
	// vector / float -- use fractional literal so f stays FloatVal at runtime.
	src := `default { state_entry() {
		vector a = <3.0, 1.5, 0.75>;
		float f = 1.5;
		llOwnerSay((string)(a / f));
	} }`
	if got := runScript(t, src); got != "<2.00000, 1.00000, 0.50000>" {
		t.Errorf("vector/float: got %q", got)
	}

	// vector / rotation: v / r = v * conjugate(r)
	// Using identity rotation so the result equals the original vector.
	src = `default { state_entry() {
		vector v = <1.0, 0.0, 0.0>;
		rotation r = <0.0, 0.0, 0.0, 1.0>;
		vector result = v / r;
		llOwnerSay((string)result);
	} }`
	if got := runScript(t, src); got != "<1.00000, 0.00000, 0.00000>" {
		t.Errorf("vector/rotation: got %q", got)
	}
}

// -- evalPrefix/evalPostfix float increment and decrement ---------------------
// Use fractional literals so the values remain FloatVal at runtime.

func TestFloatPrefixOps(t *testing.T) {
	// pre-increment float
	src := `default { state_entry() {
		float a = 2.5;
		++a;
		llOwnerSay((string)a);
	} }`
	if got := runScript(t, src); got != "3.500000" {
		t.Errorf("++float: got %q", got)
	}

	// pre-decrement float
	src = `default { state_entry() {
		float a = 2.5;
		--a;
		llOwnerSay((string)a);
	} }`
	if got := runScript(t, src); got != "1.500000" {
		t.Errorf("--float: got %q", got)
	}
}

func TestFloatPostfixOps(t *testing.T) {
	// post-increment float: returns old value, increments variable
	src := `default { state_entry() {
		float a = 2.5;
		float b = a++;
		llOwnerSay((string)b + " " + (string)a);
	} }`
	if got := runScript(t, src); got != "2.500000 3.500000" {
		t.Errorf("float++: got %q", got)
	}

	// post-decrement float
	src = `default { state_entry() {
		float a = 2.5;
		float b = a--;
		llOwnerSay((string)b + " " + (string)a);
	} }`
	if got := runScript(t, src); got != "2.500000 1.500000" {
		t.Errorf("float--: got %q", got)
	}
}

// -- negate float (evalPrefix '-' KFloat) -------------------------------------

func TestNegateFloat(t *testing.T) {
	src := `default { state_entry() {
		float a = 3.5;
		llOwnerSay((string)(-a));
	} }`
	if got := runScript(t, src); got != "-3.500000" {
		t.Errorf("negate float: got %q", got)
	}
}

// -- setPrimParams: uncovered PRIM_ codes ------------------------------------

// -- uncovered math / string / list builtins ----------------------------------
// These use variable args to prevent the optimizer from folding the call.

func TestUncoveredMathBuiltins(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"llAbs",
			`default { state_entry() { integer x = -5; llOwnerSay((string)llAbs(x)); } }`,
			"5",
		},
		{
			"llFabs",
			`default { state_entry() { float x = -3.5; llOwnerSay((string)llFabs(x)); } }`,
			"3.500000",
		},
		{
			"llFloor",
			`default { state_entry() { float x = 3.7; llOwnerSay((string)llFloor(x)); } }`,
			"3",
		},
		{
			"llCeil",
			`default { state_entry() { float x = 3.2; llOwnerSay((string)llCeil(x)); } }`,
			"4",
		},
		{
			"llRound",
			`default { state_entry() { float x = 3.5; llOwnerSay((string)llRound(x)); } }`,
			"4",
		},
		{
			"llLog10",
			`default { state_entry() { float x = 100.0; llOwnerSay((string)(llLog10(x) > 1.9)); } }`,
			"1",
		},
		{
			"llDeleteSubString",
			`default { state_entry() { string s = "hello world"; llOwnerSay(llDeleteSubString(s, 5, 10)); } }`,
			"hello",
		},
		{
			"llInsertString",
			`default { state_entry() { string s = "helo"; llOwnerSay(llInsertString(s, 3, "l")); } }`,
			"hello",
		},
		{
			"llToUpper",
			`default { state_entry() { string s = "hello"; llOwnerSay(llToUpper(s)); } }`,
			"HELLO",
		},
		{
			"llToLower",
			`default { state_entry() { string s = "HELLO"; llOwnerSay(llToLower(s)); } }`,
			"hello",
		},
		{
			"llParseStringKeepNulls",
			`default { state_entry() { list l = llParseStringKeepNulls("a,,b", [","], []); llOwnerSay((string)llGetListLength(l)); } }`,
			"3",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUncoveredTimeBuiltins(t *testing.T) {
	// llGetTime: returns elapsed time (>= 0)
	src := `default { state_entry() {
		float t = llGetTime();
		llOwnerSay((string)(t >= 0));
	} }`
	if got := runScript(t, src); got != "1" {
		t.Errorf("llGetTime: got %q", got)
	}

	// llGetAndResetTime: returns elapsed time then resets
	src = `default { state_entry() {
		float t = llGetAndResetTime();
		llOwnerSay((string)(t >= 0));
	} }`
	if got := runScript(t, src); got != "1" {
		t.Errorf("llGetAndResetTime: got %q", got)
	}

	// llResetTime: no return value, just verify no crash
	src = `default { state_entry() { llResetTime(); llOwnerSay("ok"); } }`
	if got := runScript(t, src); got != "ok" {
		t.Errorf("llResetTime: got %q", got)
	}

	// llGetWallclock, llGetDate, llGetTimestamp, llGetUnixTime
	src = `default { state_entry() {
		float w = llGetWallclock();
		string d = llGetDate();
		string ts = llGetTimestamp();
		integer u = llGetUnixTime();
		llOwnerSay((string)(w >= 0) + " " + (string)(llStringLength(d) > 0) +
		           " " + (string)(llStringLength(ts) > 0) + " " + (string)(u > 0));
	} }`
	if got := runScript(t, src); got != "1 1 1 1" {
		t.Errorf("time builtins: got %q", got)
	}
}

func TestUncoveredMiscBuiltins(t *testing.T) {
	// llSleep: just verify it doesn't crash (we don't actually sleep in tests)
	src := `default { state_entry() { llSleep(0); llOwnerSay("ok"); } }`
	if got := runScript(t, src); got != "ok" {
		t.Errorf("llSleep: got %q", got)
	}

	// llSetTimerEvent: verify no crash
	src = `default { state_entry() { llSetTimerEvent(0); llOwnerSay("ok"); } }`
	if got := runScript(t, src); got != "ok" {
		t.Errorf("llSetTimerEvent: got %q", got)
	}

	// llGetRegionName
	src = `default { state_entry() { llOwnerSay(llGetRegionName()); } }`
	_ = runScript(t, src) // just verify no crash

	// llInstantMessage, llDialog, llSetText: verify no crash.
	// These builtins output diagnostic lines, so just check no panic.
	src = `default { state_entry() {
		llInstantMessage(llGetOwner(), "test");
		llDialog(llGetOwner(), "test", ["ok"], 0);
		llSetText("label", <1.0, 1.0, 1.0>, 1.0);
		llOwnerSay("done");
	} }`
	got := runScript(t, src)
	if !strings.Contains(got, "done") {
		t.Errorf("llInstantMessage/Dialog/SetText: got %q", got)
	}
}

func TestLinkPrimParams(t *testing.T) {
	// llGetLinkPrimitiveParams / llSetLinkPrimitiveParams
	src := `default { state_entry() {
		list r = llGetLinkPrimitiveParams(0, [9]);
		llOwnerSay((string)(llGetListLength(r) > 0));
	} }`
	if got := runScript(t, src); got != "1" {
		t.Errorf("llGetLinkPrimitiveParams: got %q", got)
	}

	// llSetLinkPrimitiveParams and llSetLinkPrimitiveParamsFast
	src = `default { state_entry() {
		llSetLinkPrimitiveParams(1, [27, "LinkTest"]);
		llSetLinkPrimitiveParamsFast(1, [27, "LinkFast"]);
		llOwnerSay("ok");
	} }`
	if got := runScript(t, src); got != "ok" {
		t.Errorf("llSetLinkPrimitiveParams: got %q", got)
	}
}

// -- getPrimParams: uncovered codes -------------------------------------------

func TestGetPrimParams_miscCodes(t *testing.T) {
	// Exercise getPrimParams cases 19 (PRIM_BUMP_SHINY), 20 (PRIM_FULLBRIGHT),
	// 34 (PRIM_LINK_TARGET), and the default case.
	src := `default { state_entry() {
		list r = llGetPrimitiveParams([19, 0, 20, 0, 34, 1, 999]);
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	// 19,face=0 -> [shiny,bump] = 2 values
	// 20,face=0 -> [enable] = 1 value
	// 34,link=1 -> 0 values (link target does not append result)
	// 999 -> 0 values (unknown)
	if got != "3" {
		t.Errorf("getPrimParams misc codes: got %q, want %q", got, "3")
	}
}

// -- setPrimParams: uncovered PRIM_ codes ------------------------------------

func TestSetPrimParams_miscCodes(t *testing.T) {
	// Exercise setPrimParams cases 19, 20, 29, 33, 34, and the default case.
	src := `default { state_entry() {
		// PRIM_BUMP_SHINY (19): [face, shiny, bump]
		llSetPrimitiveParams([19, 0, 0, 0]);
		// PRIM_FULLBRIGHT (20): [face, enable]
		llSetPrimitiveParams([20, 0, 0]);
		// PRIM_ROT_LOCAL (29): [rotation]
		llSetPrimitiveParams([29, <0.0, 0.0, 0.0, 1.0>]);
		// PRIM_POS_LOCAL (33): [position]
		llSetPrimitiveParams([33, <1.0, 2.0, 3.0>]);
		// PRIM_LINK_TARGET (34): [link]
		llSetPrimitiveParams([34, 1]);
		// unknown code (999): default case
		llSetPrimitiveParams([999, 0]);
		llOwnerSay("done");
	} }`
	got := runScript(t, src)
	if got != "done" {
		t.Errorf("setPrimParams misc codes: got %q, want %q", got, "done")
	}
}

func TestSetPrimParams_truncated(t *testing.T) {
	// Test the 'end > len(params)' branch for codes that consume multiple args.
	// Pass fewer args than expected so the end-clamping logic is hit.
	src := `default { state_entry() {
		// PRIM_BUMP_SHINY expects 3 args after code; give only 1
		llSetPrimitiveParams([19, 0]);
		// PRIM_FULLBRIGHT expects 2 args; give 0
		llSetPrimitiveParams([20]);
		llOwnerSay("ok");
	} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("setPrimParams truncated: got %q, want %q", got, "ok")
	}
}

// -- switchState: unknown state prints error, does not panic ------------------

func TestSwitchState_unknown(t *testing.T) {
	// A state change to a state the script does not define is a compile error
	// in SL (verified in-world 2026-07-27), and CheckStates now reports it, so
	// this can no longer be reached at runtime through valid input.  The
	// simulator keeps its guard for an unknown state as defence in depth; what
	// is testable from here is the rejection.  See parseRejects.
	src := `default { state_entry() {
		state nonexistent;
		llOwnerSay("after");
	} }`
	if msg := parseRejects(t, src); !strings.Contains(msg, "state nonexistent is not defined") {
		t.Errorf("state change to an undefined state: got %q, want the not-defined error", msg)
	}
}

// -- llFrand: closure body covered via variable argument ----------------------

func TestFrand(t *testing.T) {
	// Use a variable magnitude to prevent the optimizer from constant-folding.
	src := `default { state_entry() {
		float mag = 1.5;
		float r = llFrand(mag);
		if (r >= 0.0) llOwnerSay("ok");
		else llOwnerSay("bad");
	} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("llFrand: got %q, want ok", got)
	}
}

// -- llModPow -----------------------------------------------------------------

func TestModPow(t *testing.T) {
	// 5^3 mod 7 = 125 mod 7 = 6
	src := `default { state_entry() {
		integer r = llModPow(5, 3, 7);
		llOwnerSay((string)r);
	} }`
	got := runScript(t, src)
	if got != "6" {
		t.Errorf("llModPow: got %q, want 6", got)
	}

	// Modulus zero -> 0
	src = `default { state_entry() {
		integer r = llModPow(5, 3, 0);
		llOwnerSay((string)r);
	} }`
	got = runScript(t, src)
	if got != "0" {
		t.Errorf("llModPow mod 0: got %q, want 0", got)
	}
}

// -- llGetSubString edge cases ------------------------------------------------

func TestGetSubString_edgeCases(t *testing.T) {
	// end >= n -> clamp to n-1
	src := `default { state_entry() {
		string s = "hello";
		string r = llGetSubString(s, 2, _new_integer(99));
		llOwnerSay(r);
	} }`
	got := runScript(t, src)
	if got != "llo" {
		t.Errorf("llGetSubString end clamp: got %q, want llo", got)
	}

	// start >= n -> ""
	src = `default { state_entry() {
		string s = "hi";
		string r = llGetSubString(s, _new_integer(99), _new_integer(99));
		llOwnerSay((string)llStringLength(r));
	} }`
	got = runScript(t, src)
	if got != "0" {
		t.Errorf("llGetSubString start OOB: got %q, want 0", got)
	}
}

// -- llDeleteSubString / llInsertString edge cases ----------------------------

func TestDeleteInsertString_edgeCases(t *testing.T) {
	// llDeleteSubString: end >= n -> clamp
	src := `default { state_entry() {
		string s = "hello world";
		string r = llDeleteSubString(s, 5, 99);
		llOwnerSay(r);
	} }`
	got := runScript(t, src)
	if got != "hello" {
		t.Errorf("llDeleteSubString end clamp: got %q, want hello", got)
	}

	// llInsertString: any negative pos clamps to 0 (SL behavior, probed
	// in-world: llInsertString("abc", -1, "X") == "Xabc").
	src = `default { state_entry() {
		string s = "hello";
		string r = llInsertString(s, -2, "X");
		llOwnerSay(r);
	} }`
	got = runScript(t, src)
	if got != "Xhello" {
		t.Errorf("llInsertString neg pos: got %q, want Xhello", got)
	}

	// llInsertString: very negative pos -> clamp to 0
	src = `default { state_entry() {
		string s = "hi";
		string r = llInsertString(s, -99, "X");
		llOwnerSay(r);
	} }`
	got = runScript(t, src)
	if got != "Xhi" {
		t.Errorf("llInsertString very neg: got %q, want Xhi", got)
	}

	// llInsertString: pos > n -> clamp to n
	src = `default { state_entry() {
		string s = "hi";
		string r = llInsertString(s, 99, "X");
		llOwnerSay(r);
	} }`
	got = runScript(t, src)
	if got != "hiX" {
		t.Errorf("llInsertString pos>n: got %q, want hiX", got)
	}
}

// -- llStringToBase64 padding branch ('=' WriteByte) --------------------------

func TestBase64Padding(t *testing.T) {
	// "hi" has length 2 (not a multiple of 3), so padding '=' is written.
	src := `default { state_entry() {
		string b = llStringToBase64("hi");
		llOwnerSay(b);
	} }`
	got := runScript(t, src)
	if got != "aGk=" {
		t.Errorf("llStringToBase64 padding: got %q, want aGk=", got)
	}
}

// -- llBase64ToString break branch (invalid base64) ---------------------------

func TestBase64ToStringInvalid(t *testing.T) {
	// "!!" are not valid base64 chars; decode should hit break
	src := `default { state_entry() {
		string s = llBase64ToString("!!");
		llOwnerSay((string)llStringLength(s));
	} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("llBase64ToString invalid: got %q, want 0", got)
	}
}

// -- llList2* out-of-bounds returns -------------------------------------------

func TestList2Funcs_outOfBounds(t *testing.T) {
	// All llList2* functions should return zero/empty when index is OOB.
	src := `default { state_entry() {
		list l = [42];
		string s = llList2String(l, _new_integer(99));
		integer i = llList2Integer(l, _new_integer(99));
		float f = llList2Float(l, _new_integer(99));
		llOwnerSay((string)llStringLength(s) + " " + (string)i + " " + (string)f);
	} }`
	got := runScript(t, src)
	if got != "0 0 0.000000" {
		t.Errorf("llList2* OOB: got %q", got)
	}
}

// TestCoerceStringKey checks that coerce converts string<->key at
// declaration init, so list elements built from the converted variable keep
// the converted type -- llListFindList is type-strict (probed in-world,
// Fix-Plan.md item 2.17).
func TestCoerceStringKey(t *testing.T) {
	src := `default { state_entry() {
		string s = llGetKey();
		llOwnerSay((string)llGetListEntryType([s], 0));
		llOwnerSay((string)llListFindList([llGetKey()], [s]));
	} }`
	got := runScript(t, src)
	want := "3\n-1"
	if got != want {
		t.Errorf("coerce string<->key: got %q, want %q", got, want)
	}
}

func TestList2VectorRotKey_outOfBounds(t *testing.T) {
	// Probed in-world (Fix-Plan.md item 2.10): out-of-range llList2Key
	// returns "" (length 0), NOT NULL_KEY.
	src := `default { state_entry() {
		list l = [];
		vector v = llList2Vector(l, _new_integer(0));
		rotation r = llList2Rot(l, _new_integer(0));
		key k = llList2Key(l, _new_integer(0));
		llOwnerSay((string)llStringLength((string)k));
	} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("llList2Vector/Rot/Key OOB: got %q, want 0", got)
	}
}

// -- llList2List out-of-bounds -------------------------------------------------

func TestList2List_outOfBounds(t *testing.T) {
	src := `default { state_entry() {
		list l = [1, 2, 3];
		// start >= n
		list r = llList2List(l, _new_integer(99), _new_integer(99));
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("llList2List OOB: got %q, want 0", got)
	}
}

// -- llListFindList with no match (inner break) --------------------------------

func TestListFindList_noMatch(t *testing.T) {
	src := `default { state_entry() {
		list hay = [1, 2, 3, 4];
		list needle = [2, 5];
		integer idx = llListFindList(hay, needle);
		llOwnerSay((string)idx);
	} }`
	got := runScript(t, src)
	if got != "-1" {
		t.Errorf("llListFindList no match: got %q, want -1", got)
	}
}

// -- llListSort float and string comparison branches --------------------------

func TestListSort_floatAndString(t *testing.T) {
	// Float sort: hits the KFloat branch in the sort comparator.
	src := `default { state_entry() {
		list l = [3.5, 1.5, 2.5];
		list r = llListSort(l, 1, TRUE);
		llOwnerSay(llList2String(r, 0));
	} }`
	got := runScript(t, src)
	if got != "1.500000" {
		t.Errorf("llListSort float: got %q, want 1.500000", got)
	}

	// String sort: hits the default (string) branch.
	src = `default { state_entry() {
		list l = ["banana", "apple", "cherry"];
		list r = llListSort(l, 1, TRUE);
		llOwnerSay(llList2String(r, 0));
	} }`
	got = runScript(t, src)
	if got != "apple" {
		t.Errorf("llListSort string: got %q, want apple", got)
	}

	// Stride < 1 -> clamp to 1
	src = `default { state_entry() {
		list l = [3, 1, 2];
		list r = llListSort(l, 0, TRUE);
		llOwnerSay(llList2String(r, 0));
	} }`
	got = runScript(t, src)
	if got != "1" {
		t.Errorf("llListSort stride 0: got %q, want 1", got)
	}
}

// -- llRot2Axis non-degenerate ------------------------------------------------

func TestRot2Axis_nonDegenerate(t *testing.T) {
	// A 90-degree rotation around Z produces sinA != 0 -> non-degenerate path.
	src := `default { state_entry() {
		// Z-axis 90-deg rotation: x=0, y=0, z=sin(45)~=0.7071, s=cos(45)~=0.7071
		rotation r = <0.0, 0.0, 0.70710678, 0.70710678>;
		vector axis = llRot2Axis(r);
		// z component should be close to 1
		if (axis.z > 0.9) llOwnerSay("ok");
		else llOwnerSay("|" + (string)axis + "|");
	} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("llRot2Axis non-degenerate: got %q", got)
	}
}

// -- llAngleBetween clamping --------------------------------------------------

func TestAngleBetween_clamped(t *testing.T) {
	// Two identical rotations -> dot = 1 -> clamped -> angle = 0.
	src := `default { state_entry() {
		rotation a = <0.0, 0.0, 0.0, 1.0>;
		rotation b = <0.0, 0.0, 0.0, 1.0>;
		float angle = llAngleBetween(a, b);
		llOwnerSay((string)angle);
	} }`
	got := runScript(t, src)
	if got != "0.000000" {
		t.Errorf("llAngleBetween identity: got %q, want 0.000000", got)
	}
}

// -- llNormalizeRot zero magnitude --------------------------------------------

func TestNormalizeRot_zero(t *testing.T) {
	// A zero-magnitude rotation returns identity.
	src := `default { state_entry() {
		rotation r = <0.0, 0.0, 0.0, 0.0>;
		rotation n = llNormalizeRot(r);
		llOwnerSay((string)n.s);
	} }`
	got := runScript(t, src)
	if got != "1.000000" {
		t.Errorf("llNormalizeRot zero: got %q, want 1.000000", got)
	}
}

// -- Region / simulator info stubs --------------------------------------------

func TestRegionInfoStubs(t *testing.T) {
	src := `default { state_entry() {
		string host = llGetSimulatorHostname();
		float dilation = llGetRegionTimeDilation();
		float fps = llGetRegionFPS();
		llOwnerSay(host + " " + (string)dilation + " " + (string)fps);
	} }`
	got := runScript(t, src)
	if !strings.HasPrefix(got, "localhost") {
		t.Errorf("region info stubs: got %q", got)
	}
}

// -- Inventory stubs ----------------------------------------------------------

func TestInventoryStubs(t *testing.T) {
	src := `default { state_entry() {
		integer n = llGetInventoryNumber(0);
		string name = llGetInventoryName(0, 0);
		integer typ = llGetInventoryType("notexist");
		llOwnerSay((string)n + "|" + (string)llStringLength(name) + "|" + (string)typ);
	} }`
	got := runScript(t, src)
	// n=0, name="" (len=0), typ=-1
	if got != "0|0|-1" {
		t.Errorf("inventory stubs: got %q, want 0|0|-1", got)
	}
}

// -- Script management stubs --------------------------------------------------

func TestScriptManagementStubs(t *testing.T) {
	// llGetScriptName, llSetScriptState, llGetScriptState, llScriptProfiler.
	// llGetScriptState now reflects the real run state of the named script (here
	// the running script itself), so query it by its own name.
	src := `default { state_entry() {
		string name = llGetScriptName();
		llSetScriptState(name, 1);
		integer running = llGetScriptState(name);
		llScriptProfiler(0);
		llOwnerSay((string)running);
	} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("script stubs: got %q, want 1", got)
	}
}

// -- llDetected* with no detection context ------------------------------------

func TestDetectedStubs(t *testing.T) {
	src := `default { state_entry() {
		vector pos = llDetectedPos(0);
		rotation rot = llDetectedRot(0);
		vector vel = llDetectedVel(0);
		// state_entry has no detection context, so these return defaults.
		llOwnerSay((string)pos + " " + (string)rot.s + " " + (string)vel);
	} }`
	got := runScript(t, src)
	// pos = <0,0,0>, rot.s = 1, vel = <0,0,0>
	if !strings.Contains(got, "0.00000") {
		t.Errorf("detected stubs: got %q", got)
	}
}

// -- llGetObjectDetails extended codes ----------------------------------------

func TestObjectDetails_extendedCodes(t *testing.T) {
	// Exercise a spread of real-SL OBJECT_* codes (ground-truthed 2026-06-17):
	// OBJECT_POS(3), OBJECT_ROT(4), OBJECT_VELOCITY(5), OBJECT_OWNER(6),
	// OBJECT_GROUP(7), OBJECT_CREATOR(8), OBJECT_RUNNING_SCRIPT_COUNT(9),
	// OBJECT_TOTAL_SCRIPT_COUNT(10), OBJECT_SCRIPT_MEMORY(11), OBJECT_PHYSICS(21),
	// OBJECT_PHANTOM(22), OBJECT_TEMP_ON_REZ(23), default(999).  The result is
	// one value per param regardless of code, so the length is the invariant.
	src := `default { state_entry() {
		key k = llGetKey();
		list d = llGetObjectDetails(k, [
			3, 4, 5, 6, 7, 8, 9, 10, 11, 21, 22, 23, 999
		]);
		llOwnerSay((string)llGetListLength(d));
	} }`
	got := runScript(t, src)
	if got != "13" {
		t.Errorf("llGetObjectDetails extended: got %q, want 13", got)
	}
}

// -- llGetLinkKey null case ---------------------------------------------------

func TestGetLinkKey_null(t *testing.T) {
	// Link number out of range -> NullKey
	src := `default { state_entry() {
		key k = llGetLinkKey(999);
		llOwnerSay((string)llStringLength((string)k));
	} }`
	got := runScript(t, src)
	// NullKey = "00000000-0000-0000-0000-000000000000" has length 36
	if got != "36" {
		t.Errorf("llGetLinkKey null: got %q, want 36", got)
	}
}

// -- llResetScript (conditional, avoids infinite loop) -------------------------

func TestResetScript(t *testing.T) {
	// This test used to guard the reset on a GLOBAL, with a comment asserting
	// that globals survive llResetScript.  Measured in-world 2026-07-28 (D52):
	// they do not -- a reset re-evaluates every global initializer -- so the
	// old form was pinning a divergence, and became an infinite reset loop the
	// moment the simulator was corrected.  The guard has to live somewhere the
	// reset cannot reach: linkset data belongs to the OBJECT, not the script.
	src := `integer called;
default { state_entry() {
	if (llLinksetDataRead("called") == "") {
		llLinksetDataWrite("called", "1");
		called = 1;
		llResetScript();
	}
	llOwnerSay("ok called=" + (string)called);
} }`
	got := runScript(t, src)
	if got != "ok called=0" {
		t.Errorf("llResetScript: got %q, want %q -- the global must NOT survive the reset", got, "ok called=0")
	}
}

// -- llRemoveInventory (name does not match -> no-op) -------------------------

func TestRemoveInventory_noMatch(t *testing.T) {
	// When the inventory name does not match the script name, nothing happens.
	src := `default { state_entry() {
		llRemoveInventory("not_this_script");
		llOwnerSay("ok");
	} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("llRemoveInventory no match: got %q, want ok", got)
	}
}

// -- llRot2Angle clamping branches (s > 1 and s < -1) ------------------------

func TestRot2Angle_clamped(t *testing.T) {
	// s > 1 gets clamped to 1 -> angle = 0.
	// We pass a rotation with s = 2.0 (unnormalized) via variable to avoid folding.
	src := `default { state_entry() {
		rotation r = <0.0, 0.0, 0.0, 2.0>;
		float a = llRot2Angle(r);
		// After clamping s=1 -> acos(1) = 0 -> angle = 0
		llOwnerSay((string)a);
	} }`
	got := runScript(t, src)
	if got != "0.000000" {
		t.Errorf("llRot2Angle s>1: got %q, want 0.000000", got)
	}
}

// -- for loop with multiple init expressions (ExprList eval) ------------------

func TestForLoop_multipleInitExprs(t *testing.T) {
	// for(i=0, j=10; i < 3; i++) -- expr1 is an ExprList, hitting eval's ExprList case.
	src := `default { state_entry() {
		integer i;
		integer j;
		for (i = 0, j = 10; i < 3; i++) {}
		llOwnerSay((string)j);
	} }`
	got := runScript(t, src)
	if got != "10" {
		t.Errorf("for multiexpr: got %q, want 10", got)
	}
}

// -- $return (IReturn) in an inlined void function ----------------------------

func TestIReturn(t *testing.T) {
	// $inline + $return: the inlined IReturn node fires returnSignal{} and exits.
	// Because voidFunc() is inlined into state_entry, $return exits state_entry.
	// So "ok" after the call is never reached; output is "before".
	src := `$inline voidFunc() { llOwnerSay("before"); $return; }
default { state_entry() {
	voidFunc();
	llOwnerSay("after");
} }`
	got := runScript(t, src)
	if got != "before" {
		t.Errorf("IReturn: got %q, want before", got)
	}
}

// -- $switch with $default case ----------------------------------------------

func TestSwitch_defaultCase(t *testing.T) {
	// Case.AsBlock lowers the $default body to a plain *Block, like any other
	// case; the simulator sees no wrapper node of its own for it.
	src := `default { state_entry() {
		integer x = 42;
		$switch (x) {
		$case 1: llOwnerSay("one");
		$default: llOwnerSay("other");
		}
	} }`
	got := runScript(t, src)
	if got != "other" {
		t.Errorf("switch default: got %q, want other", got)
	}
}

// -- $const in global scope (sim.go New initialization) -----------------------

func TestGlobalConst(t *testing.T) {
	// A global $const should be initialized by sim.go's New() loop.
	src := `$const MY_CONST = 7;
default { state_entry() {
	llOwnerSay((string)MY_CONST);
} }`
	got := runScript(t, src)
	if got != "7" {
		t.Errorf("global const: got %q, want 7", got)
	}
}

// -- EnqueueEvent after sim is stopped (dropped silently) ---------------------

func TestEnqueueEvent_afterStop(t *testing.T) {
	// After Drain completes, s.stopped is set; further EnqueueEvent calls are no-ops.
	src := `default { state_entry() { llOwnerSay("started"); } }`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	sim.Drain("default")
	// Drain is done; enqueue one more event -- should be silently dropped.
	sim.EnqueueEvent("state_entry")
	// No crash means the stopped-check branch was hit.
	got := strings.TrimSpace(buf.String())
	if got != "started" {
		t.Errorf("after stop: got %q, want started", got)
	}
}

// -- ShouldDeliver filtering branches -----------------------------------------

func TestShouldDeliver_filters(t *testing.T) {
	src := `default { state_entry() {
		llListen(42, "", "", "");
		llOwnerSay("ok");
	} }`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	sim.Drain("default")

	// Should deliver on matching channel.
	if !sim.ShouldDeliver(42, "someone", "key123", "hello") {
		t.Error("ShouldDeliver: expected true for matching channel")
	}
	// Should not deliver on wrong channel.
	if sim.ShouldDeliver(99, "someone", "key123", "hello") {
		t.Error("ShouldDeliver: expected false for wrong channel")
	}

	// Register a listener with name/id/msg filters, then test mismatches.
	src2 := `default { state_entry() {
		llListen(1, "Bob", "", "hello");
		llOwnerSay("ok");
	} }`
	result2 := lslParse("test", []byte(src2))
	if result2.Fatal || result2.Script == nil || result2.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf2 bytes.Buffer
	sim2 := simulator.New(result2.Script, nil, &buf2)
	sim2.Drain("default")

	// Name mismatch -> false
	if sim2.ShouldDeliver(1, "Alice", "", "hello") {
		t.Error("ShouldDeliver: expected false for name mismatch")
	}
	// Msg mismatch -> false
	if sim2.ShouldDeliver(1, "Bob", "", "bye") {
		t.Error("ShouldDeliver: expected false for msg mismatch")
	}
	// Match -> true
	if !sim2.ShouldDeliver(1, "Bob", "", "hello") {
		t.Error("ShouldDeliver: expected true for full match")
	}
}

// -- HasEventHandler ----------------------------------------------------------

// HasEventHandler is called from another script's goroutine (llMessageLinked
// asks whether the receiver would handle link_message) while the receiver
// changes state.  Meaningful under -race (D79).
func TestHasEventHandlerWhileStateChanges(t *testing.T) {
	src := `default {
		state_entry() { state two; }
		link_message(integer s, integer n, string m, key id) { }
	}
	state two {
		state_entry() { }
		link_message(integer s, integer n, string m, key id) { }
	}`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	sim := simulator.New(result.Script, nil, &bytes.Buffer{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			sim.Drain("default")
		}
	}()
	for {
		select {
		case <-done:
			return
		default:
			sim.HasEventHandler("link_message")
		}
	}
}

func TestHasEventHandler(t *testing.T) {
	src := `default {
		state_entry() { llOwnerSay("ok"); }
		touch_start(integer n) { llOwnerSay("touch"); }
	}`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	sim.Drain("default")

	if !sim.HasEventHandler("state_entry") {
		t.Error("HasEventHandler: expected true for state_entry")
	}
	if !sim.HasEventHandler("touch_start") {
		t.Error("HasEventHandler: expected true for touch_start")
	}
	if sim.HasEventHandler("timer") {
		t.Error("HasEventHandler: expected false for timer")
	}
}

// -- fmt import used in TestEnqueueEvent_afterStop ----------------------------
var _ = fmt.Sprintf

// -- #pragma no-optimize: llGetListLength closure body -----------------------
//
// With no-optimize, the optimizer does not rewrite llGetListLength(x) -> (x != []),
// so the actual builtin closure is invoked at runtime.

func TestLLGetListLength_noOptimize(t *testing.T) {
	src := `default { state_entry() {
		list l = [1, 2, 3];
		integer n = llGetListLength(l);
		llOwnerSay((string)n);
	} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "3" {
		t.Errorf("llGetListLength no-optimize: got %q, want 3", got)
	}
}

// -- #pragma no-optimize: compound assignments that the optimizer folds -------
//
// Without optimization, |=, &=, ^=, <<=, >>= remain as compound-assign AST nodes
// and reach compoundOp's OR_ASSIGN/AND_ASSIGN/XOR_ASSIGN/LSHIFT_ASSIGN/RSHIFT_ASSIGN
// cases.

func TestCompoundOps_noOptimize(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"or_assign",
			`default { state_entry() { integer x = 5; x |= 2; llOwnerSay((string)x); } }`,
			"7",
		},
		{
			"and_assign",
			`default { state_entry() { integer x = 7; x &= 5; llOwnerSay((string)x); } }`,
			"5",
		},
		{
			"xor_assign",
			`default { state_entry() { integer x = 6; x ^= 3; llOwnerSay((string)x); } }`,
			"5",
		},
		{
			"lshift_assign",
			`default { state_entry() { integer x = 1; x <<= 3; llOwnerSay((string)x); } }`,
			"8",
		},
		{
			"rshift_assign",
			`default { state_entry() { integer x = 8; x >>= 2; llOwnerSay((string)x); } }`,
			"2",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runScriptOpts(t, tc.src, []string{"no-optimize"})
			if got != tc.want {
				t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

// -- #pragma no-optimize: variable elision bypassed ---------------------------
//
// Without optimization, variables are not elided, so code paths that depend on
// runtime variable values (not constants) are exercised.

func TestNoOptimize_variableElision(t *testing.T) {
	// vector.y and vector.z field assignment (WithField y, z cases).
	src := `default { state_entry() {
		vector v = <1.0, 2.0, 3.0>;
		v.y = 9.5;
		v.z = 8.5;
		llOwnerSay((string)v.y + " " + (string)v.z);
	} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "9.500000 8.500000" {
		t.Errorf("WithField y/z: got %q", got)
	}
}

// -- #pragma no-optimize: Cast to vector and rotation -------------------------

func TestCast_vectorRotation_noOptimize(t *testing.T) {
	// (vector) cast from a string variable hits Cast's VECTOR branch.
	src := `default { state_entry() {
		string s = "<1.0, 2.0, 3.0>";
		vector v = (vector)s;
		llOwnerSay((string)v.x);
	} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "1.000000" {
		t.Errorf("Cast vector: got %q", got)
	}

	// (rotation) cast from a string variable hits Cast's QUATERNION branch.
	src = `default { state_entry() {
		string s = "<0.0, 0.0, 0.0, 1.0>";
		rotation r = (rotation)s;
		llOwnerSay((string)r.s);
	} }`
	got = runScriptOpts(t, src, []string{"no-optimize"})
	if got != "1.000000" {
		t.Errorf("Cast rotation: got %q", got)
	}
}

// -- #pragma no-optimize: IsTrue for float ------------------------------------

func TestIsTrue_float_noOptimize(t *testing.T) {
	// A float variable in an if condition hits IsTrue's KFloat branch.
	src := `default { state_entry() {
		float f = 1.5;
		if (f) llOwnerSay("true");
		else llOwnerSay("false");
	} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "true" {
		t.Errorf("IsTrue float: got %q", got)
	}
}

// -- #pragma no-optimize: ZeroValue for key type (VariableDecl no init) -------

func TestZeroValue_key_noOptimize(t *testing.T) {
	// `key k;` with no initializer calls ZeroValue(LLKEY).
	src := `default { state_entry() {
		key k;
		llOwnerSay((string)llStringLength((string)k));
	} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	// An uninitialized key is the EMPTY string, not NULL_KEY (verified live
	// 2026-07-01, sl_bench/verify-sim-review.lsl P1).
	if got != "0" {
		t.Errorf("ZeroValue key: got %q, want 0", got)
	}
}

// -- #pragma no-optimize: VariableDecl with no initializer (exec.go path) -----

func TestVariableDecl_noInit_noOptimize(t *testing.T) {
	// integer i; with no initializer goes through the else branch of
	// execStmt's VariableDecl case (n.Value == nil -> ZeroValue).
	src := `default { state_entry() {
		integer i;
		float f;
		string s;
		list l;
		vector v;
		rotation r;
		llOwnerSay((string)i + (string)f + s + (string)llGetListLength(l));
	} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "00.0000000" {
		t.Errorf("VariableDecl no-init: got %q, want 00.0000000", got)
	}
}

// -- int -> float promotion when stored into a float slot --------------------
//
// LSL implicitly promotes an integer to a float when it is stored into a float
// slot.  Run unoptimized so the simulator (not the optimizer's constant folder)
// performs the promotion at each boundary: local decl, reassignment, parameter
// binding, return value, and global decl.
func TestIntToFloatPromotion_noOptimize(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"local decl", `default { state_entry() {
			float c = 5;
			llOwnerSay((string)c);
		} }`, "5.000000"},
		{"reassignment", `default { state_entry() {
			float d = 1.0;
			d = 5;
			llOwnerSay((string)d);
		} }`, "5.000000"},
		{"param binding", `f(float x) { llOwnerSay((string)x); }
			default { state_entry() { f(5); } }`, "5.000000"},
		{"return value", `float g() { return 5; }
			default { state_entry() { llOwnerSay((string)g()); } }`, "5.000000"},
		{"global decl", `float G = 5;
			default { state_entry() { llOwnerSay((string)G); } }`, "5.000000"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := runScriptOpts(t, c.src, []string{"no-optimize"})
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// -- #pragma no-optimize: Consts/Enum global initialization ------------------

func TestGlobalConsts_noOptimize(t *testing.T) {
	// $const(...) with newline-separated assignments produces a Consts node
	// in globals, which is initialized by sim.go's New() loop.
	src := "$const(\nA = 1\nB = 2\n)\ndefault { state_entry() {\n\tllOwnerSay((string)(A + B));\n} }"
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "3" {
		t.Errorf("global consts: got %q, want 3", got)
	}
}

func TestGlobalEnum_noOptimize(t *testing.T) {
	// $enum(...) with an explicit start value produces an Enum node in globals,
	// covered by New()'s Enum initialization loop.
	// The second grammar form (with '= value') resets the newlines flag after ')',
	// so the parser handles the following 'default' correctly.
	src := "$enum(\nRED = 0\nGREEN\nBLUE\n)\ndefault { state_entry() {\n\tllOwnerSay((string)GREEN);\n} }"
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "1" {
		t.Errorf("global enum: got %q, want 1", got)
	}
}

// -- #pragma no-optimize: global VariableDecl with initializer (sim.go path) -

func TestGlobalVar_withInit_noOptimize(t *testing.T) {
	// A global variable with an initializer goes through the VariableDecl case
	// in New()'s globals initialization loop (n.Value != nil branch).
	src := `integer GVAR = 42;
default { state_entry() {
	llOwnerSay((string)GVAR);
} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "42" {
		t.Errorf("global var with init: got %q, want 42", got)
	}
}

// -- llModPow with variable arguments (prevents constant-folding) -------------

func TestModPow_variable(t *testing.T) {
	// Use variables so the optimizer cannot fold the call at compile time.
	src := `default { state_entry() {
		integer base = 5;
		integer exp = 3;
		integer mod = 7;
		integer r = llModPow(base, exp, mod);
		llOwnerSay((string)r);
	} }`
	got := runScript(t, src)
	// 5^3 mod 7 = 125 mod 7 = 6
	if got != "6" {
		t.Errorf("llModPow variable: got %q, want 6", got)
	}
}

// -- llGetSubString negative index -------------------------------------------

func TestGetSubString_negativeIndex(t *testing.T) {
	// start > end is an "exclusion" range: prefix[0..end] + suffix[start..]
	// (probed in-world, Fix-Plan.md item 2.11).  "hello"[0..1] + "hello"[3..4]
	// = "he" + "lo" = "helo".
	src := `default { state_entry() {
		string s = "hello";
		string r = llGetSubString(s, 3, 1);
		llOwnerSay(r);
	} }`
	got := runScript(t, src)
	if got != "helo" {
		t.Errorf("llGetSubString start>end: got %q, want helo", got)
	}
}

// -- llDeleteSubString with start < 0 ----------------------------------------

func TestDeleteSubString_negativeStart(t *testing.T) {
	// lslIndex with a negative index that stays < 0 -> start < 0 -> return original
	src := `default { state_entry() {
		string s = "hello";
		// -99 -> lslIndex -> still < 0 -> return original
		string r = llDeleteSubString(s, -99, -99);
		llOwnerSay(r);
	} }`
	got := runScript(t, src)
	if got != "hello" {
		t.Errorf("llDeleteSubString neg: got %q, want hello", got)
	}
}

// -- llStringToBase64 with 1-char string (both '=' padding branches) ----------

func TestBase64Padding_oneChar(t *testing.T) {
	// "h" has length 1 -> n=1 -> writes both '=' padding chars.
	src := `default { state_entry() {
		string b = llStringToBase64("h");
		llOwnerSay(b);
	} }`
	got := runScript(t, src)
	if got != "aA==" {
		t.Errorf("llStringToBase64 1-char: got %q, want aA==", got)
	}
}

// -- llBase64ToString with invalid chars (break branch) ----------------------

func TestBase64ToStringInvalid_fourChars(t *testing.T) {
	// "!!!!" has 4 chars but all are invalid -> a<0 -> break.
	src := `default { state_entry() {
		string s = llBase64ToString("!!!!");
		llOwnerSay((string)llStringLength(s));
	} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("llBase64ToString invalid 4: got %q, want 0", got)
	}
}

// -- llList2List with end clamping (end >= n) ---------------------------------

func TestList2List_endClamp(t *testing.T) {
	src := `default { state_entry() {
		list l = [1, 2, 3];
		// start=0, end=99 -> clamp end to n-1=2 -> [1,2,3]
		list r = llList2List(l, 0, _new_integer(99));
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	if got != "3" {
		t.Errorf("llList2List end clamp: got %q, want 3", got)
	}
}

// -- llListReplaceList edge cases ---------------------------------------------

func TestListReplaceList_edgeCases(t *testing.T) {
	// start normalizes < 0 (more negative than -len): in-world SL DISCARDS src
	// and just deletes the range -- see sl_bench/verify-listreplace-nonempty
	// ([-6,0], [-10,2] both drop src).
	src := `default { state_entry() {
		list dest = [1, 2, 3];
		list src = [9];
		// -99 -> 3 + (-99) = -96 < 0 -> src dropped; deletes [..0] -> [2, 3]
		list r = llListReplaceList(dest, src, -99, 0);
		llOwnerSay(llDumpList2String(r, ","));
	} }`
	got := runScript(t, src)
	if got != "2,3" {
		t.Errorf("llListReplaceList start<0: got %q, want %q", got, "2,3")
	}
}

// -- llListInsertList edge cases ----------------------------------------------

func TestListInsertList_edgeCases(t *testing.T) {
	// pos < 0 but n + pos >= 0 -> pos = n + pos
	src := `default { state_entry() {
		list dest = [1, 2, 3];
		list src = [9];
		list r = llListInsertList(dest, src, -1);
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	if got != "4" {
		t.Errorf("llListInsertList neg pos: got %q, want 4", got)
	}

	// pos very negative -> clamp to 0
	src = `default { state_entry() {
		list dest = [1, 2];
		list src = [9];
		list r = llListInsertList(dest, src, -99);
		llOwnerSay(llList2String(r, 0));
	} }`
	got = runScript(t, src)
	if got != "9" {
		t.Errorf("llListInsertList very neg pos: got %q, want 9", got)
	}

	// pos > n -> clamp to n
	src = `default { state_entry() {
		list dest = [1, 2];
		list src = [9];
		list r = llListInsertList(dest, src, 99);
		llOwnerSay(llList2String(r, 2));
	} }`
	got = runScript(t, src)
	if got != "9" {
		t.Errorf("llListInsertList pos>n: got %q, want 9", got)
	}
}

// -- llDeleteSubList edge cases -----------------------------------------------

func TestDeleteSubList_edgeCases(t *testing.T) {
	// start < 0 -> return copy of original list
	src := `default { state_entry() {
		list l = [1, 2, 3];
		list r = llDeleteSubList(l, -99, -99);
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	if got != "3" {
		t.Errorf("llDeleteSubList neg start: got %q, want 3", got)
	}

	// end >= n -> clamp end to n-1
	src = `default { state_entry() {
		list l = [1, 2, 3];
		list r = llDeleteSubList(l, 1, 99);
		llOwnerSay((string)llGetListLength(r));
	} }`
	got = runScript(t, src)
	// Deletes [1..n-1] -> keeps only [0] -> length 1
	if got != "1" {
		t.Errorf("llDeleteSubList end clamp: got %q, want 1", got)
	}
}

// -- llParseString2List with empty separator (continue branch) ----------------

func TestParseString2List_emptySep(t *testing.T) {
	// An empty string separator causes `continue` in the loop.
	src := `default { state_entry() {
		list r = llParseString2List("hello", ["", " "], []);
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("llParseString2List empty sep: got %q, want 1", got)
	}
}

// -- llParseStringKeepNulls with empty separator (continue branch) ------------

func TestParseStringKeepNulls_emptySep(t *testing.T) {
	src := `default { state_entry() {
		list r = llParseStringKeepNulls("hello world", ["", " "], []);
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	if got != "2" {
		t.Errorf("llParseStringKeepNulls empty sep: got %q, want 2", got)
	}
}

// -- llRot2Angle s < -1 branch ------------------------------------------------

func TestRot2Angle_negClamped(t *testing.T) {
	// s = -2.0 is normalised to <0,0,0,-1>, whose angle is 0 in SL (D72: the
	// angle is kept in [0, pi], so 2*acos(-1) = 2*pi becomes 2*pi - 2*pi).
	src := `default { state_entry() {
		rotation r = <0.0, 0.0, 0.0, -2.0>;
		float a = llRot2Angle(r);
		if (a == 0.0) llOwnerSay("ok");
		else llOwnerSay("bad:" + (string)a);
	} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("llRot2Angle s<-1: got %q", got)
	}
}

// -- llAngleBetween with dot > 1 (unnormalized rotations) --------------------

func TestAngleBetween_dotClamped(t *testing.T) {
	// Unnormalized rotations with large magnitudes force |dot| > 1 -> clamp.
	src := `default { state_entry() {
		rotation a = <0.0, 0.0, 0.0, 2.0>;
		rotation b = <0.0, 0.0, 0.0, 2.0>;
		// dot = 4 > 1 -> clamped to 1 -> angle = 0
		float angle = llAngleBetween(a, b);
		llOwnerSay((string)angle);
	} }`
	got := runScript(t, src)
	if got != "0.000000" {
		t.Errorf("llAngleBetween dot clamped: got %q, want 0.000000", got)
	}

	// dot < -1: <0,0,0,-2> * <0,0,0,-2> dot = 4, |4|=4 -> still > 1
	// To get dot < -1 use <0,0,0,2> * <0,0,0,-2> -> dot = -4
	src = `default { state_entry() {
		rotation a = <0.0, 0.0, 0.0, 2.0>;
		rotation b = <0.0, 0.0, 0.0, -2.0>;
		// dot = -4 -> abs = 4 > 1 -> clamped to 1 -> angle = 0
		float angle = llAngleBetween(a, b);
		llOwnerSay((string)angle);
	} }`
	got = runScript(t, src)
	if got != "0.000000" {
		t.Errorf("llAngleBetween dot<-1: got %q, want 0.000000", got)
	}
}

// -- llGetListEntryType for KKey type ----------------------------------------

func TestGetListEntryType_key(t *testing.T) {
	src := `default { state_entry() {
		key k = llGetOwner();
		list l = [k];
		// index 0: KKey -> 4
		integer kt = llGetListEntryType(l, 0);
		llOwnerSay((string)kt);
	} }`
	got := runScript(t, src)
	if got != "4" {
		t.Errorf("llGetListEntryType key: got %q, want 4", got)
	}
}

// -- llGetObjectDetails OBJECT_ROOT branches ----------------------------------

func TestObjectDetails_rootBranch(t *testing.T) {
	// OBJECT_ROOT is code 18 in real SL (ground-truthed 2026-06-17); for a
	// single-prim object the root key is the prim's own key.
	src := `default { state_entry() {
		key k = llGetKey();
		key root = llList2Key(llGetObjectDetails(k, [18]), 0);
		llOwnerSay((string)(root == k));
	} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("llGetObjectDetails OBJECT_ROOT(18) should be self for single prim: got %q, want 1", got)
	}
}

// TestObjectDetails_rezzedCodes exercises the OBJECT_* codes ground-truthed in
// the 2026-06-17 rezzed-object wave, via the NAMED constants (so the values
// folded from the official lsl_definitions match the simulator's switch).  A
// single-prim DefaultObject is a 0.5 m cube.
func TestObjectDetails_rezzedCodes(t *testing.T) {
	src := `default { state_entry() {
		key k = llGetKey();
		list d = llGetObjectDetails(k, [OBJECT_PRIM_COUNT, OBJECT_BODY_SHAPE_TYPE, OBJECT_SCALE]);
		llOwnerSay(llList2CSV(d));
	} }`
	got := runScript(t, src)
	want := "1, -1.000000, <0.500000, 0.500000, 0.500000>"
	if got != want {
		t.Errorf("llGetObjectDetails rezzed codes: got %q, want %q", got, want)
	}
}

// -- llGetLinkPrimitiveParams nil return (span 34) ----------------------------

func TestGetLinkPrimitiveParams_nil(t *testing.T) {
	// Link 999 is out of range -> primForLink returns nil -> returns empty list.
	src := `default { state_entry() {
		list r = llGetLinkPrimitiveParams(999, [2]);
		llOwnerSay((string)llGetListLength(r));
	} }`
	got := runScript(t, src)
	if got != "0" {
		t.Errorf("llGetLinkPrimitiveParams nil: got %q, want 0", got)
	}
}

// -- dispatch with no handler for event (and DrainPending stopEvent) ----------

func TestDispatch_noHandler(t *testing.T) {
	// Dispatching an event that has no handler should silently do nothing.
	// Use Drain first to establish state, then DrainPending for the extra event.
	src := `default { state_entry() { llOwnerSay("started"); } }`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	sim.Drain("default") // processes state_entry, prints "started"
	// Now enqueue a timer event (no handler) and drain it.
	sim.EnqueueEvent("timer")
	sim.DrainPending() // processes timer (no handler, silently dropped)
	got := strings.TrimSpace(buf.String())
	if got != "started" {
		t.Errorf("dispatch no handler: got %q, want started", got)
	}
}

// -- execStmt: void return (Return with no Expr) ------------------------------

func TestVoidReturn(t *testing.T) {
	src := `voidFunc() { return; }
default { state_entry() {
	voidFunc();
	llOwnerSay("ok");
} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("void return: got %q, want ok", got)
	}
}

// -- execStmt: execBlock (Block node in execStmt) -----------------------------

func TestExecBlock_inExecStmt(t *testing.T) {
	// A bare block inside a function goes through execStmt's Block case.
	// no-optimize prevents the optimizer from hoisting the block's contents.
	src := `default { state_entry() {
		{ llOwnerSay("block"); }
	} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "block" {
		t.Errorf("execStmt block: got %q, want block", got)
	}
}

// -- execNode non-block statement case ----------------------------------------

func TestExecNode_statement(t *testing.T) {
	// execNode with a statement that is not a *script.Block.
	// The While loop body is usually wrapped in AStatement, not Block.
	src := `default { state_entry() {
		integer i = 0;
		while (i < 1) i = i + 1;
		llOwnerSay((string)i);
	} }`
	got := runScript(t, src)
	if got != "1" {
		t.Errorf("execNode statement: got %q, want 1", got)
	}
}

// -- stringStringOp: <, >, <=, >= --------------------------------------------

func TestStringComparisons(t *testing.T) {
	// string ordering (<, >, <=, >=) is not valid LSL -- real SL rejects it
	// with a type mismatch (confirmed via lslcomp), so eLSL does too.  Assert
	// the rejection rather than a runtime value (the simulator's stringStringOp
	// ordering branch is unreachable through valid LSL).
	src := `
default {
    state_entry() {
        string a = "apple";
        string b = "banana";
        if (a < b) llOwnerSay("lt");
    }
}`
	if errs := parseRejects(t, src, "no-optimize"); !strings.Contains(errs, "string < string") {
		t.Errorf("expected string ordering to be rejected, got %q", errs)
	}
}

// -- listOp: non-list rhs and subtraction ------------------------------------

func TestListOp_nonListRhs(t *testing.T) {
	// Covers listOp '+' branch where rv.kind != KList (appends rv as element).
	src := `
#pragma no-optimize
default {
    state_entry() {
        list a = [1, 2];
        integer n = 3;
        list b = a + n;
        llOwnerSay((string)llGetListLength(b));
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "3" {
		t.Errorf("listOp nonListRhs: got %q, want 3", got)
	}
}

func TestListOp_subtract(t *testing.T) {
	// list - list is not valid LSL (real SL: type mismatch), so eLSL rejects
	// it.  Assert the rejection; the simulator's listOp '-' branch is
	// unreachable through valid LSL.
	src := `
default {
    state_entry() {
        list a = [1, 2, 3];
        list b = [1];
        list c = a - b;
        llOwnerSay((string)llGetListLength(c));
    }
}`
	if errs := parseRejects(t, src, "no-optimize"); !strings.Contains(errs, "list - list") {
		t.Errorf("expected list subtraction to be rejected, got %q", errs)
	}
}

// -- applyArith: non-list lhs + list rhs (D38) --------------------------------

func TestApplyArith_nonListPlusList(t *testing.T) {
	// Covers the "non-list + list" path: x + [a,b] = [x,a,b].
	// Was panicking with "applyArith: unhandled op + on KInt, KList".
	src := `
#pragma no-optimize
default {
    state_entry() {
        list a = 0 + [1, 2];
        list b = "x" + [1, 2];
        list c = 3.14 + [1, 2];
        llOwnerSay((string)llGetListLength(a) + " " + llList2String(a, 0));
        llOwnerSay((string)llGetListLength(b) + " " + llList2String(b, 0));
        llOwnerSay((string)llGetListLength(c) + " " + llList2String(c, 0));
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	want := "3 0\n3 x\n3 3.140000"
	if got != want {
		t.Errorf("nonListPlusList: got %q, want %q", got, want)
	}
}

// TestApplyArith_listPlusList_runtime guards the regression where the
// "non-list + list" prepend branch (D38) also intercepted a LIST left
// operand, turning list+list concatenation into a single nested element
// ([1,2]+[3,4] -> [[1,2],3,4], length 3 instead of [1,2,3,4], length 4).
// The optimizer folds constant list literals, so this must run with
// no-optimize to exercise applyArith's runtime concatenation path.
func TestApplyArith_listPlusList_runtime(t *testing.T) {
	src := `
#pragma no-optimize
default {
    state_entry() {
        list a = [1, 2];
        list b = [3, 4];
        list r = a + b;       // list + list -> concat (4 elements)
        list s = a + 5;       // list + scalar -> append (3 elements)
        llOwnerSay((string)llGetListLength(r) + " " + llList2String(r, 2));
        llOwnerSay((string)llGetListLength(s) + " " + llList2String(s, 2));
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	want := "4 3\n3 5"
	if got != want {
		t.Errorf("listPlusList runtime: got %q, want %q", got, want)
	}
}

// -- vectorOp: integer mult/div, rotation div, cross product -----------------

func TestVectorOp_intMult(t *testing.T) {
	// Covers vectorOp '*' KInt branch.
	src := `
#pragma no-optimize
default {
    state_entry() {
        vector v = <1.0, 2.0, 3.0>;
        integer i = 2;
        vector r = v * i;
        llOwnerSay((string)r.x);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if !strings.HasPrefix(got, "2.") {
		t.Errorf("vectorOp intMult: got %q, want 2.x", got)
	}
}

func TestVectorOp_intDiv(t *testing.T) {
	// Covers vectorOp '/' KInt branch.
	src := `
#pragma no-optimize
default {
    state_entry() {
        vector v = <4.0, 6.0, 8.0>;
        integer i = 2;
        vector r = v / i;
        llOwnerSay((string)r.x);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if !strings.HasPrefix(got, "2.") {
		t.Errorf("vectorOp intDiv: got %q, want 2.x", got)
	}
}

func TestVectorOp_rotDiv(t *testing.T) {
	// Covers vectorOp '/' KRotation branch (vector / rotation).
	src := `
#pragma no-optimize
default {
    state_entry() {
        vector v = <1.0, 0.0, 0.0>;
        rotation r = <0.0, 0.0, 0.0, 1.0>;
        vector res = v / r;
        llOwnerSay((string)res.x);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if !strings.HasPrefix(got, "1.") {
		t.Errorf("vectorOp rotDiv: got %q, want 1.x", got)
	}
}

func TestVectorOp_crossProduct(t *testing.T) {
	// Covers vectorOp '%' branch (cross product).
	src := `
#pragma no-optimize
default {
    state_entry() {
        vector a = <1.0, 0.0, 0.0>;
        vector b = <0.0, 1.0, 0.0>;
        vector c = a % b;
        llOwnerSay((string)c.z);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if !strings.HasPrefix(got, "1.") {
		t.Errorf("vectorOp cross product: got %q, want 1.x", got)
	}
}

// -- rotationOp: division ----------------------------------------------------

func TestRotationOp_divide(t *testing.T) {
	// Covers rotationOp '/' branch (rotation / rotation).
	src := `
#pragma no-optimize
default {
    state_entry() {
        rotation a = <0.0, 0.0, 0.0, 1.0>;
        rotation b = <0.0, 0.0, 0.0, 1.0>;
        rotation c = a / b;
        llOwnerSay((string)c.s);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if !strings.HasPrefix(got, "1.") {
		t.Errorf("rotationOp divide: got %q, want 1.x", got)
	}
}

// -- AStatement.Node == nil (optimizer elides expression statements) ----------

func TestAStatement_nilNode(t *testing.T) {
	// The optimizer sets AStatement.Node = nil for expression statements
	// that are pure constants (e.g. a string literal used as a statement).
	// unwrapStmt returns (nil, false) -> execStmt returns early.
	src := `default {
    state_entry() {
        "elided string statement";
        llOwnerSay("ok");
    }
}`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("AStatement nilNode: got %q, want ok", got)
	}
}

// -- HasEventHandler: state not found ----------------------------------------

func TestHasEventHandler_noState(t *testing.T) {
	// HasEventHandler returns false when s.state is not in s.states.
	// Before Drain() is called, s.state == "" which is not in states.
	src := `default { state_entry() { llOwnerSay("hi"); } }`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	// state is "" before any Drain -> HasEventHandler returns false
	if sim.HasEventHandler("state_entry") {
		t.Fatal("expected false when state not set")
	}
}

// -- dispatch: no state (DrainPending before Drain) --------------------------

func TestDispatch_beforeDrain(t *testing.T) {
	// dispatch returns early when s.state is not in s.states.
	// Calling DrainPending before Drain means state is "" -> !ok.
	src := `default { state_entry() { llOwnerSay("hi"); } }`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	// state is "" -> dispatch !ok branch
	sim.EnqueueEvent("state_entry")
	sim.DrainPending()
	if buf.Len() != 0 {
		t.Errorf("dispatch beforeDrain: unexpected output %q", buf.String())
	}
}

// -- ShouldDeliver: id filter (id != "" && id != NullKey) --------------------

func TestShouldDeliver_idFilter(t *testing.T) {
	// Register a listener with a specific non-null id, then call ShouldDeliver
	// with a non-matching sender id -> id filter branch -> continue.
	src := `
default {
    state_entry() {
        llListen(1, "", "aaaabbbb-cccc-dddd-eeee-111122223333", "hello");
        llOwnerSay("ready");
    }
}`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	sim.Drain("default")

	// Sender id doesn't match the registered id -> id filter -> continue -> false
	if sim.ShouldDeliver(1, "", "00000000-0000-0000-0000-000000000000", "hello") {
		t.Error("ShouldDeliver: expected false for non-matching id")
	}
	// Matching id -> should deliver
	if !sim.ShouldDeliver(1, "", "aaaabbbb-cccc-dddd-eeee-111122223333", "hello") {
		t.Error("ShouldDeliver: expected true for matching id")
	}
}

// -- valEqual: string/key cross-type comparison ------------------------------

func TestValEqual_stringKey(t *testing.T) {
	// string == key goes through valEqual's a.kind != b.kind string/key branch.
	src := `
#pragma no-optimize
default {
    state_entry() {
        string s = "abc";
        key k = "abc";
        if (s == k) llOwnerSay("eq");
        else llOwnerSay("ne");
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "eq" {
		t.Errorf("valEqual stringKey: got %q, want eq", got)
	}
}

// -- applyArith: KInt + KFloat (mixed numeric types) -------------------------

func TestApplyArith_intPlusFloat(t *testing.T) {
	// integer + float goes through floatFloatOp via the KInt/KFloat branch.
	src := `
#pragma no-optimize
default {
    state_entry() {
        integer i = 3;
        float f = 1.5;
        float r = i + f;
        llOwnerSay((string)r);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if !strings.HasPrefix(got, "4.5") {
		t.Errorf("applyArith intPlusFloat: got %q, want 4.5...", got)
	}
}

// -- floatFloatOp: modulo (float % float) ------------------------------------

func TestFloatModulo(t *testing.T) {
	// % is integer-only in LSL; float % float is not valid (real SL: type
	// mismatch), so eLSL rejects it.  Assert the rejection; the simulator's
	// floatFloatOp '%' branch is unreachable through valid LSL.
	src := `
default {
    state_entry() {
        float a = 7.0;
        float b = 3.0;
        float r = a % b;
        llOwnerSay((string)r);
    }
}`
	if errs := parseRejects(t, src, "no-optimize"); !strings.Contains(errs, "float % float") {
		t.Errorf("expected float modulo to be rejected, got %q", errs)
	}
}

// -- execStmt: Block case (no-optimize keeps the bare block) -----------------

func TestExecStmt_bareBlock_noOptimize(t *testing.T) {
	// With no-optimize the bare block is not hoisted; it reaches
	// execStmt's *script.Block case.
	src := `
default {
    state_entry() {
        { llOwnerSay("inner"); }
        llOwnerSay("outer");
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if !strings.Contains(got, "inner") || !strings.Contains(got, "outer") {
		t.Errorf("execStmt bareBlock: got %q", got)
	}
}

// -- execStmt: AStatement.Node == nil (void inline call to empty function) ---

func TestExecStmt_inlineEmpty(t *testing.T) {
	// Inlining a void function with empty body sets AStatement.Node = nil.
	// unwrapStmt returns (nil, false) -> execStmt returns early.
	src := `
$inline voidEmpty() {}
default {
    state_entry() {
        voidEmpty();
        llOwnerSay("ok");
    }
}`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("execStmt inlineEmpty: got %q, want ok", got)
	}
}

// -- execStmt: VariableDecl IsElided() branch --------------------------------

func TestExecStmt_elidedVar(t *testing.T) {
	// When the optimizer elides a variable its VariableDecl.IsElided() returns
	// true and execStmt returns early from the VariableDecl case.
	// A simple integer var that is only written is elided.
	src := `default { state_entry() {
		integer unused = 0;
		unused = 5;
		llOwnerSay("ok");
	} }`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("execStmt elidedVar: got %q, want ok", got)
	}
}

// -- primTypeSetParams: return 0 (empty params) ------------------------------

func TestPrimTypeSetParams_empty(t *testing.T) {
	// llSetPrimitiveParams([9]) passes PRIM_TYPE with no following sub-params.
	// Inside setPrimParams, primTypeSetParams is called with an empty slice ->
	// len(params)==0 -> return 0.
	src := `default {
    state_entry() {
        llSetPrimitiveParams([9]);
        llOwnerSay("ok");
    }
}`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("primTypeSetParams empty: got %q, want ok", got)
	}
}

// -- setPrimParams: truncated texture/color args -----------------------------

func TestSetPrimParams_truncatedMulti(t *testing.T) {
	// Cover the 'end = len(params)' clamp branch for PRIM_TEXTURE (17),
	// PRIM_COLOR (18), PRIM_FLEXIBLE (21), and PRIM_POINT_LIGHT (23) by
	// providing each code with no following arguments.
	src := `default {
    state_entry() {
        llSetPrimitiveParams([17]);
        llSetPrimitiveParams([18]);
        llSetPrimitiveParams([21]);
        llSetPrimitiveParams([23]);
        llOwnerSay("ok");
    }
}`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("setPrimParams truncatedMulti: got %q, want ok", got)
	}
}

// -- llAbs: non-negative value -----------------------------------------------

func TestLLAbs_positive(t *testing.T) {
	// Covers the llAbs 'return IntVal(v)' branch (v >= 0).
	// no-optimize prevents constant-folding of llAbs(5).
	src := `
#pragma no-optimize
default {
    state_entry() {
        integer x = 5;
        integer r = llAbs(x);
        llOwnerSay((string)r);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "5" {
		t.Errorf("llAbs positive: got %q, want 5", got)
	}
}

// -- llModPow mod=0 with no-optimize -----------------------------------------

func TestModPow_zeroMod_noOptimize(t *testing.T) {
	// Covers the llModPow 'if mod == 0 { return IntVal(0) }' branch.
	// no-optimize prevents constant-folding the call.
	src := `
#pragma no-optimize
default {
    state_entry() {
        integer base = 5;
        integer mod = 0;
        integer r = llModPow(base, 3, mod);
        llOwnerSay((string)r);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "0" {
		t.Errorf("llModPow zeroMod: got %q, want 0", got)
	}
}

// -- llGetSubString end clamp with no-optimize --------------------------------

func TestGetSubString_endClamp_noOptimize(t *testing.T) {
	// Covers the 'end >= n -> end = n-1' branch in llGetSubString.
	src := `
#pragma no-optimize
default {
    state_entry() {
        string s = "hello";
        integer endIdx = 99;
        string r = llGetSubString(s, 2, endIdx);
        llOwnerSay(r);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "llo" {
		t.Errorf("llGetSubString endClamp: got %q, want llo", got)
	}
}

// -- llGetLocalPos and llGetLocalRot -----------------------------------------

func TestGetLocalPosRot(t *testing.T) {
	// Covers llGetLocalPos and llGetLocalRot builtins.
	src := `default {
    state_entry() {
        vector p = llGetLocalPos();
        rotation r = llGetLocalRot();
        llOwnerSay("ok");
    }
}`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("getLocalPosRot: got %q, want ok", got)
	}
}

// -- intIntOp panic branches (divide/modulo by zero) -------------------------

func TestIntDivideByZero(t *testing.T) {
	// Covers intIntOp 'panic("Math Error")' branch
	// and execEvent 'panic(r)' re-panic branch.
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic for divide by zero")
		}
		if r != "Math Error" {
			t.Fatalf("expected divide-by-zero panic, got %v", r)
		}
	}()
	src := `
#pragma no-optimize
default {
    state_entry() {
        integer x = 5;
        integer y = 0;
        integer z = x / y;
    }
}`
	runScriptOpts(t, src, []string{"no-optimize"})
}

// D63: INT_MIN / -1 is NOT a Math Error in SL: it wraps to INT_MIN, and
// INT_MIN % -1 is 0 (measured 2026-12-13 with run-time operands).
func TestIntMinDividedByMinusOne(t *testing.T) {
	src := `
#pragma no-optimize
default {
    state_entry() {
        integer x = 0x80000000;
        integer y = -1;
        llOwnerSay((string)(x / y) + " " + (string)(x % y));
    }
}`
	if got := runScriptOpts(t, src, []string{"no-optimize"}); got != "-2147483648 0" {
		t.Errorf("got %q, want %q", got, "-2147483648 0")
	}
}

func TestIntModuloByZero(t *testing.T) {
	// Covers intIntOp 'panic("Math Error")' branch.
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic for modulo by zero")
		}
		if r != "Math Error" {
			t.Fatalf("expected modulo-by-zero panic, got %v", r)
		}
	}()
	src := `
#pragma no-optimize
default {
    state_entry() {
        integer x = 5;
        integer y = 0;
        integer z = x % y;
    }
}`
	runScriptOpts(t, src, []string{"no-optimize"})
}

// TestFloatDivideByZero covers floatFloatOp '/' divisor==0 -> Math Error.
// SL raises a runtime Math Error on a float divide-by-zero (it does NOT return
// Infinity), in-world ground truth (D24, explore Round 133).
func TestFloatDivideByZero(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for float divide by zero")
		} else if r != "Math Error" {
			t.Fatalf("expected Math Error panic, got %v", r)
		}
	}()
	src := `
#pragma no-optimize
default {
    state_entry() {
        float x = 5.0;
        float y = 0.0;
        float z = x / y;
    }
}`
	runScriptOpts(t, src, []string{"no-optimize"})
}

// TestFloatDivideNaN covers floatFloatOp '/' NaN-result -> Math Error.
// SL also errors when a float division yields NaN (here inf/inf); a result of
// Infinity (e.g. inf/2.0) does NOT error. (D24, explore Round 133.)
func TestFloatDivideNaN(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for NaN-result float divide")
		} else if r != "Math Error" {
			t.Fatalf("expected Math Error panic, got %v", r)
		}
	}()
	src := `
#pragma no-optimize
default {
    state_entry() {
        float inf = llPow(10.0, 40.0);
        float z = inf / inf;
        llOwnerSay((string)z);
    }
}`
	runScriptOpts(t, src, []string{"no-optimize"})
}

// TestVectorDivideByZero covers vectorOp '/' by a zero float or integer:
// a Math Error in SL, not <Infinity, ...> (D65, measured 2026-12-13,
// LOCAL/inworld-tasks/elslc-audit-2026-12-13/repro/A/z3.elsl and z4.elsl).
// The harness's RESULT cases cannot express a halt, so it is pinned here.
func TestVectorDivideByZero(t *testing.T) {
	for _, divisor := range []string{"0.0", "0", "-0.0"} {
		t.Run(divisor, func(t *testing.T) {
			defer func() {
				if r := recover(); r == nil {
					t.Fatal("expected a Math Error for a vector divided by zero")
				} else if r != "Math Error" {
					t.Fatalf("expected Math Error panic, got %v", r)
				}
			}()
			src := `
#pragma no-optimize
default {
    state_entry() {
        vector v = <1.0, 2.0, 3.0>;
        float d = ` + divisor + `;
        v = v / d;
        llOwnerSay((string)v);
    }
}`
			runScriptOpts(t, src, []string{"no-optimize"})
		})
	}
}

// TestVectorDivideByIntegerZero is TestVectorDivideByZero for an integer
// divisor.
func TestVectorDivideByIntegerZero(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected a Math Error for a vector divided by integer zero")
		} else if r != "Math Error" {
			t.Fatalf("expected Math Error panic, got %v", r)
		}
	}()
	src := `
#pragma no-optimize
default {
    state_entry() {
        vector v = <1.0, 2.0, 3.0>;
        integer i = 0;
        llOwnerSay((string)(v / i));
    }
}`
	runScriptOpts(t, src, []string{"no-optimize"})
}

// TestVectorDivideByZeroOptimized: the optimizer must not fold a vector
// divided by a zero it cannot see away; the Math Error still happens.
func TestVectorDivideByZeroOptimized(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected a Math Error for a vector divided by zero")
		} else if r != "Math Error" {
			t.Fatalf("expected Math Error panic, got %v", r)
		}
	}()
	src := `
default {
    state_entry() {
        vector v = <1.0, 2.0, 3.0>;
        v = v / $no_fold(0.0);
        llOwnerSay("not reached");
    }
}`
	runScriptOpts(t, src, nil)
}

// -- Cast(INTEGER) and Cast(FLOAT) via explicit typecast (no-optimize) -------

func TestCastIntegerFromFloat(t *testing.T) {
	// Covers value.go Cast case script.INTEGER -> v.ToInt()
	src := `
#pragma no-optimize
default {
    state_entry() {
        float f = 3.7;
        integer i = (integer)f;
        llOwnerSay((string)i);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "3" {
		t.Errorf("CastIntegerFromFloat: got %q, want 3", got)
	}
}

func TestCastFloatFromInteger(t *testing.T) {
	// Covers value.go Cast case script.FLOAT -> v.ToFloat()
	src := `
#pragma no-optimize
default {
    state_entry() {
        integer i = 5;
        float f = (float)i;
        llOwnerSay((string)f);
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "5.000000" {
		t.Errorf("CastFloatFromInteger: got %q, want 5.000000", got)
	}
}

func TestCastFloatFromInvalidString(t *testing.T) {
	// Covers ToFloat() string parse-error branch: strconv.ParseFloat("abc") fails
	// -> return FloatVal(0).
	src := `
#pragma no-optimize
default {
    state_entry() {
        string s = "abc";
        float f = (float)s;
        if (f == 0.0) {
            llOwnerSay("zero");
        }
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "zero" {
		t.Errorf("CastFloatFromInvalidString: got %q, want zero", got)
	}
}

func TestCastIntegerFromInvalidString(t *testing.T) {
	// Covers ToInt() string path where both ParseInt and ParseFloat fail
	// -> return IntVal(0).
	src := `
#pragma no-optimize
default {
    state_entry() {
        string s = "not_a_number";
        integer i = (integer)s;
        if (i == 0) {
            llOwnerSay("zero");
        }
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "zero" {
		t.Errorf("CastIntegerFromInvalidString: got %q, want zero", got)
	}
}

// -- applyArith KKey case (key + string) -------------------------------------

func TestKeyArithmetic_concat(t *testing.T) {
	// Covers applyArith KKey case -> switch rv.kind -> return stringStringOp.
	// key + string: lv must be KKey (from a builtin like llGetKey(), not a
	// literal, since literals evaluate to KString not KKey).
	src := `
#pragma no-optimize
default {
    state_entry() {
        key k = llGetKey();
        string s = k + "-suffix";
        if (llStringLength(s) > 0) {
            llOwnerSay("ok");
        }
    }
}`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "ok" {
		t.Errorf("KeyArithmetic_concat: got %q, want ok", got)
	}
}

// -- callFunction with fewer args than parameters ----------------------------

func TestCallFunction_missingArg(t *testing.T) {
	// Calling a function with too few arguments is a compile error in LSL, so
	// eLSL rejects it.  Assert the rejection; the simulator's
	// missing-arg -> ZeroValue branch is unreachable through valid LSL.
	src := `
integer add(integer a, integer b) { return a + b; }
default {
    state_entry() {
        integer r = add(10);
        llOwnerSay((string)r);
    }
}`
	if errs := parseRejects(t, src, "no-optimize"); !strings.Contains(errs, "add takes 2 parameters") {
		t.Errorf("expected missing-argument call to be rejected, got %q", errs)
	}
}

// -- callFunction re-panic (non-returnSignal panic inside user function) -----

func TestCallFunction_panicInUserFunc(t *testing.T) {
	// Covers callFunction's 'panic(r)' re-panic branch: a user function
	// performs integer divide-by-zero, which produces a non-returnSignal panic
	// that callFunction must propagate.
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic")
		}
		if r != "Math Error" {
			t.Fatalf("expected divide-by-zero, got %v", r)
		}
	}()
	src := `
#pragma no-optimize
integer badFunc(integer x) {
    integer z = 0;
    return x / z;
}
default {
    state_entry() {
        integer r = badFunc(5);
    }
}`
	runScriptOpts(t, src, []string{"no-optimize"})
}

// -- list element stringification uses the G7 rule ---------------------------

func TestList2String_G7(t *testing.T) {
	// Probed in-world (Fix-Plan.md item 2.9):
	// llDumpList2String([16777216.0], "") == "16777220.000000"
	src := `default { state_entry() {
		list l = [16777216.0];
		llOwnerSay(llDumpList2String(l, ""));
	} }`
	got := runScript(t, src)
	if got != "16777220.000000" {
		t.Errorf("llDumpList2String G7: got %q, want 16777220.000000", got)
	}
}

// -- shift counts are masked to 5 bits (Mono semantics) ----------------------

func TestShift_maskedCount(t *testing.T) {
	// no-optimize: elslc's constant folder doesn't mask shift counts to 31
	// bits and errors on negative shift counts, so it can't be used to probe
	// elslsim's runtime (Mono) semantics here.
	cases := []struct {
		name, expr, want string
	}{
		{"left_33", "a << b", "2"},             // 1 << 33 == 1 << 1 == 2
		{"left_neg1", "a << c", "-2147483648"}, // 1 << -1 == 1 << 31
		{"right_33", "d >> b", "512"},          // 1024 >> 33 == 1024 >> 1 == 512
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := `default { state_entry() {
				integer a = 1;
				integer b = 33;
				integer c = -1;
				integer d = 1024;
				integer r = ` + tc.expr + `;
				llOwnerSay((string)r);
			} }`
			got := runScriptOpts(t, src, []string{"no-optimize"})
			if got != tc.want {
				t.Errorf("%s: got %q, want %q", tc.expr, got, tc.want)
			}
		})
	}
}

// -- llRegionSayTo: target not found (FindPrim nil) --------------------------

func TestRegionSayTo_noTarget(t *testing.T) {
	// llRegionSayTo with a UUID not in World -> FindPrim returns nil ->
	// makeBuiltins llRegionSayTo returns Value{} early.
	// Use channel 1 (non-public) so sayToStdout does not print the message.
	src := `default {
    state_entry() {
        llRegionSayTo("aaaabbbb-cccc-dddd-eeee-111122223333", 1, "msg");
        llOwnerSay("ok");
    }
}`
	got := runScript(t, src)
	if got != "ok" {
		t.Errorf("regionSayTo noTarget: got %q, want ok", got)
	}
}

// TestListNeqLengthDifference locks in D43: list != list returns the
// DIFFERENCE in lengths (llGetListLength(a) - llGetListLength(b)), not a 0/1
// boolean; list == list stays a boolean length comparison (verified live
// 2026-07-01, sl_bench/verify-sim-review.lsl P2: [1,2,3] != [5] is 2,
// [5] != [1,2,3] is -2).  The optimizer's llGetListLength(x) -> (x != [])
// rewrite is the rv-empty special case of the same rule.
func TestListNeqLengthDifference(t *testing.T) {
	src := `default { state_entry() {
		list a = [1, 2, 3];
		list b = [5];
		llOwnerSay((string)(a != b) + " " + (string)(b != a) + " "
			+ (string)(a != a) + " " + (string)(a != []) + " "
			+ (string)(a == b) + " " + (string)(a == a));
	} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "2 -2 0 3 0 1" {
		t.Errorf("list ==/!=: got %q, want \"2 -2 0 3 0 1\"", got)
	}
}

// TestZeroValueKeyNotNullKey locks in D42: an uninitialized key is the EMPTY
// string, not NULL_KEY (verified live 2026-07-01,
// sl_bench/verify-sim-review.lsl P1: llStringLength((string)k) == 0 and
// (k == NULL_KEY) == 0).
func TestZeroValueKeyNotNullKey(t *testing.T) {
	src := `default { state_entry() {
		key k;
		llOwnerSay((string)(k == NULL_KEY) + " [" + (string)k + "]");
	} }`
	got := runScriptOpts(t, src, []string{"no-optimize"})
	if got != "0 []" {
		t.Errorf("default key: got %q, want \"0 []\"", got)
	}
}

// -- deferred state changes (D49) ---------------------------------------------

// A state change inside a FUNCTION does not abort the event handler.  SL lets
// the function return, runs the rest of the handler, and switches when the
// handler ends; a state change directly in an EVENT aborts on the spot.  All
// four cases below were measured in-world 2026-07-27 before being encoded here.
func TestSwitchState_deferredFromFunction(t *testing.T) {
	src := `f() { if (1) { state two; } }
default { state_entry() { llOwnerSay("start"); f(); llOwnerSay("after"); } }
state two { state_entry() { llOwnerSay("in two"); } }`
	if got, want := runScript(t, src), "start\nafter\nin two"; got != want {
		t.Errorf("got %q, want %q -- the handler must finish before the switch", got, want)
	}
}

func TestSwitchState_deferredFromNestedCall(t *testing.T) {
	src := `inner() { if (1) { state two; } }
outer() { inner(); llOwnerSay("after inner"); }
default { state_entry() { llOwnerSay("start"); outer(); llOwnerSay("end"); } }
state two { state_entry() { llOwnerSay("in two"); } }`
	if got, want := runScript(t, src), "start\nafter inner\nend\nin two"; got != want {
		t.Errorf("got %q, want %q -- depth does not matter", got, want)
	}
}

func TestSwitchState_lastDeferredWins(t *testing.T) {
	src := `f1() { if (1) { state two; } }
f2() { if (1) { state three; } }
default { state_entry() { llOwnerSay("start"); f1(); f2(); llOwnerSay("end"); } }
state two { state_entry() { llOwnerSay("in two"); } }
state three { state_entry() { llOwnerSay("in three"); } }`
	if got, want := runScript(t, src), "start\nend\nin three"; got != want {
		t.Errorf("got %q, want %q -- the last pending state change wins", got, want)
	}
}

func TestSwitchState_eventLevelBeatsPending(t *testing.T) {
	src := `f() { if (1) { state two; } }
default { state_entry() { llOwnerSay("start"); f(); llOwnerSay("mid"); state three; llOwnerSay("not reached"); } }
state two { state_entry() { llOwnerSay("in two"); } }
state three { state_entry() { llOwnerSay("in three"); } }`
	if got, want := runScript(t, src), "start\nmid\nin three"; got != want {
		t.Errorf("got %q, want %q -- an event-level change aborts now and overrides the pending one", got, want)
	}
}

// -- state-change rules measured in-world 2026-07-28 (D50, probes V8-V10) -----

// A change to the CURRENT state performs NO transition.  In an event the
// statement still ends the handler, so nothing after it runs -- but state_exit
// does not fire and state_entry does not re-run.  Before this was fixed the sim
// looped forever here.
func TestSwitchState_sameStateIsNoTransition(t *testing.T) {
	src := `integer n;
default { state_entry() { n++; llOwnerSay("entry " + (string)n);
    if (n < 4) { state default; llOwnerSay("CONTINUED"); } else llOwnerSay("stopped"); }
  state_exit() { llOwnerSay("exit"); } }`
	if got, want := runScript(t, src), "entry 1"; got != want {
		t.Errorf("got %q, want %q -- a same-state change must not transition", got, want)
	}
}

// Deferred from a function, a same-state change simply evaporates when the
// handler ends: the caller keeps running and no transition happens.
func TestSwitchState_sameStateDeferredEvaporates(t *testing.T) {
	src := `integer n;
f() { if (1) { state default; } }
default { state_entry() { n++; llOwnerSay("entry " + (string)n);
    if (n < 4) { f(); llOwnerSay("after call"); } else llOwnerSay("stopped"); }
  state_exit() { llOwnerSay("exit"); } }`
	if got, want := runScript(t, src), "entry 1\nafter call"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A state change made DURING state_exit is honoured and REPLACES the
// destination: state_exit re-runs for it, and the script lands in the LAST
// state requested.  The sim used to run the exits but land in the first target.
func TestSwitchState_changeDuringExitRedirects(t *testing.T) {
	src := `integer n;
default { state_entry() { llOwnerSay("entry"); if (n == 0) { n = 1; state two; } }
          state_exit()  { llOwnerSay("exit " + (string)n);
                          if (n < 3) { n++; state three; }
                          llOwnerSay("exit continued"); } }
state two   { state_entry() { llOwnerSay("in TWO"); } }
state three { state_entry() { llOwnerSay("in THREE"); } }`
	want := "entry\nexit 1\nexit 2\nexit 3\nexit continued\nin THREE"
	if got := runScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- the last state requested during state_exit wins", got, want)
	}
}

// llResetScript beats a state change a function left pending: the script
// restarts in the CURRENT state and never reaches the pending one.
func TestResetScriptBeatsPendingState(t *testing.T) {
	src := `f() { if (1) { state two; } }
default { state_entry() {
    integer n = (integer)llLinksetDataRead("k");
    llOwnerSay("start " + (string)n);
    if (n >= 2) { llOwnerSay("reset won"); return; }
    llLinksetDataWrite("k", (string)(n + 1));
    f();
    llResetScript();
    llOwnerSay("past reset"); } }
state two { state_entry() { llOwnerSay("IN TWO"); } }`
	want := "start 0\nstart 1\nstart 2\nreset won"
	if got := runScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- llResetScript discards the pending state change", got, want)
	}
}

// A state change inside a value-returning function ABORTS that function: the
// code after it never runs and the call yields the return type's ZERO value,
// while the CALLER carries on and the switch happens at handler end.  Measured
// in-world 2026-07-28 -- the sim used to run the rest of the function and
// return its real value.
func TestSwitchState_abortsFunctionWithZeroReturn(t *testing.T) {
	src := `string f() {
    if (1) { llOwnerSay("f1"); state two; }
    llOwnerSay("f2");
    return "rvalue";
}
default { state_entry() {
    llOwnerSay("Newly Entered");
    llOwnerSay("Calling F: " + f());
    llOwnerSay("After Call"); } }
state two { state_entry() { llOwnerSay("state two"); } }`
	want := "Newly Entered\nf1\nCalling F: \nAfter Call\nstate two"
	if got := runScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- f2 must not run and the call yields \"\"", got, want)
	}
}

// llResetScript takes effect IMMEDIATELY, even mid-expression inside a call:
// the rest of the function, the expression that called it, and the rest of the
// handler are all abandoned.  The sim used to unwind only to the function
// boundary, so the caller resumed with a value the call never produced and
// panicked in applyArith.
func TestResetScript_abortsWholeHandlerFromInsideCall(t *testing.T) {
	src := `string f() {
    llOwnerSay("f1");
    llResetScript();
    llOwnerSay("f2");
    return "rvalue";
}
default { state_entry() {
    llOwnerSay("Newly Entered");
    if (llLinksetDataRead("entered") == "") {
        llLinksetDataWrite("entered", "yes");
        llOwnerSay("Calling F: " + f());
        llOwnerSay("After Call");
    }
    llOwnerSay("After if"); } }`
	want := "Newly Entered\nf1\nNewly Entered\nAfter if"
	if got := runScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- the reset abandons the call, the expression and the handler", got, want)
	}
}

// llResetScript restarts in the DEFAULT state, not the current one, and
// re-evaluates global initializers.  Measured in-world 2026-07-28 (probe V13,
// divergence D52): the reset is called from `two`, and the script comes back in
// `default` with g back at 0.  Linkset data survives -- it belongs to the
// object, not the script -- which is what carries the phase counter across.
func TestResetScript_restartsInDefaultWithFreshGlobals(t *testing.T) {
	src := `integer g = 0;
default { state_entry() {
    if (llLinksetDataRead("ph") == "") {
        llLinksetDataWrite("ph", "1");
        llOwnerSay("default-entry g=" + (string)g);
        g = 99;
        state two;
    }
    llOwnerSay("landed=default g=" + (string)g); } }
state two { state_entry() {
    if (llLinksetDataRead("ph") == "1") {
        llLinksetDataWrite("ph", "2");
        llOwnerSay("two-entry g=" + (string)g);
        llResetScript();
    }
    llOwnerSay("landed=two g=" + (string)g); } }`
	want := "default-entry g=0\ntwo-entry g=99\nlanded=default g=0"
	if got := runScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- the reset returns to default and reinitializes g", got, want)
	}
}

// A reset during state_exit restarts rather than continuing into the state
// whose transition was in flight: the switch is abandoned and the destination's
// state_entry never fires.  Measured in-world 2026-07-28 with the same probe.
// Regression guard for switchState completing the transition on top of the
// freshly reset script and draining the state_entry the reset had queued.
func TestResetScript_duringStateExitAbandonsTheTransition(t *testing.T) {
	src := `integer g = 0;
default {
    state_entry() {
        if (llLinksetDataRead("ph") == "") {
            llLinksetDataWrite("ph", "1");
            llOwnerSay("default-entry g=" + (string)g);
            g = 77;
            state two;
        }
        llOwnerSay("landed=default g=" + (string)g);
    }
    state_exit() {
        if (llLinksetDataRead("ph") == "1") {
            llLinksetDataWrite("ph", "2");
            llOwnerSay("default-exit g=" + (string)g);
            llResetScript();
        }
    }
}
state two { state_entry() { llOwnerSay("landed=two g=" + (string)g); } }`
	want := "default-entry g=0\ndefault-exit g=77\nlanded=default g=0"
	if got := runScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- state two must never be entered", got, want)
	}
}

// A reset clears the script-local registrations too: a timer and a listen armed
// before it are both gone afterwards.  Measured in-world 2026-07-28 (probe
// V13c) -- a 1-second timer and a llListen were armed, the script reset, and
// over a 4-second quiet window neither fired.  The llSleep is what makes this
// test able to fail: it advances the virtual clock past four timer periods, so
// a timer that survived would print between "restarted" and "quiet".
func TestResetScript_clearsTimerAndListen(t *testing.T) {
	src := `default {
    state_entry() {
        if (llLinksetDataRead("ph") == "") {
            llLinksetDataWrite("ph", "1");
            llListen(-4217, "", "", "");
            llSetTimerEvent(1.0);
            llOwnerSay("armed");
            llResetScript();
        }
        llOwnerSay("restarted");
        llSay(-4217, "ping");
        llSleep(4.0);
        llOwnerSay("quiet");
    }
    listen(integer c, string n, key id, string m) { llOwnerSay("LISTEN-SURVIVED"); }
    timer() { llOwnerSay("TIMER-SURVIVED"); }
}`
	want := "armed\nrestarted\nquiet"
	if got := runSimScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- neither the timer nor the listen may survive the reset", got, want)
	}
}

// Only the function that CHANGES state ends early.  b() stops at the state
// change, but its caller f() runs to completion, the event handler finishes,
// and the switch happens at the end.  Measured in-world 2026-07-28.
func TestSwitchState_onlyTheChangingFunctionEndsEarly(t *testing.T) {
	src := `b() { llOwnerSay("b1"); if (1) { state two; } llOwnerSay("b2"); }
f() { llOwnerSay("f1"); b(); llOwnerSay("f2"); }
default { state_entry() {
    llOwnerSay("Newly Entered");
    if (llLinksetDataRead("entered") != "two") {
        llLinksetDataWrite("entered", "two");
        f();
        llOwnerSay("After state");
    }
    llOwnerSay("After if"); } }
state two { state_entry() { llOwnerSay("state two"); } }`
	want := "Newly Entered\nf1\nb1\nf2\nAfter state\nAfter if\nstate two"
	if got := runScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- b2 is skipped, but f2 and the handler continue", got, want)
	}
}

// A reset called from INSIDE a function must not corrupt callDepth.  resetScript
// used to zero it at the call site, but resetSignal has not finished unwinding
// there -- it still passes through one callFunction defer per active call, and
// each decrements.  The count went negative, and a negative count made the next
// `state` inside a function read as event-level: the handler aborted on the spot
// instead of deferring, silently undoing D49 for the rest of the run.
//
// Guards the deferral AFTER a reset, at two call depths.  Linkset data carries
// the phase across the reset, since globals do not survive it (D52).
//
// The expected output is MEASURED, not derived: both variants were run on the
// live grid 2026-07-28 (probe V14, explore/verify-v14-reset-then-defer*.lsl)
// and SL printed exactly `phase1 / phase2 / after call / in two` at depth 1 and
// at depth 2.  Worth pinning that way round -- the whole point of the bug is
// that the simulator's own bookkeeping had drifted from the grid, so a want
// string reasoned out from the simulator's rules would beg the question.
func TestResetScript_fromFunctionKeepsDeferralWorking(t *testing.T) {
	for _, tc := range []struct{ name, reset string }{
		{"depth1", `r() { llResetScript(); }`},
		{"depth2", `inner() { llResetScript(); }
r() { inner(); }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.reset + `
f() { if (1) { state two; } }
default { state_entry() {
    if (llLinksetDataRead("ph") == "") {
        llLinksetDataWrite("ph", "1");
        llOwnerSay("phase1");
        r();
        llOwnerSay("NOT REACHED");
    }
    llOwnerSay("phase2");
    f();
    llOwnerSay("after call"); } }
state two { state_entry() { llOwnerSay("in two"); } }`
			want := "phase1\nphase2\nafter call\nin two"
			if got := runScript(t, src); got != want {
				t.Errorf("got %q,\nwant %q -- the state change must still DEFER after a reset", got, want)
			}
		})
	}
}

// A state change left PENDING by one function, then llResetScript called from
// inside ANOTHER function.  The reset wins: the pending change is discarded and
// `two` is never entered.
//
// TestResetScriptBeatsPendingState already covers the pending-vs-reset race,
// but with the reset at EVENT level -- which is why it stayed green throughout
// the callDepth regression, since a reset at depth 0 unwinds through no
// callFunction defers and so cannot corrupt the count.  This is the same race
// with the reset one frame down, where the unwinding actually happens.
//
// Note what this test does and does not buy.  It does NOT detect the callDepth
// regression -- verified: it passes against the unfixed tip, because the
// handler ends at the reset either way and never reaches a later deferral.
// What it guards is the pending-clear itself: drop that line from resetScript
// and "IN TWO" appears.  Said plainly so nobody reads it as a second guard for
// the callDepth bug; TestResetScript_twiceFromFunctionThenDefer is that one.
//
// Measured in-world 2026-07-28 (probe V15a,
// explore/verify-v15-pending-then-function-reset.lsl): SL prints
// `start 0 / start 1 / reset won`, with neither "past reset" nor "IN TWO".
func TestResetScript_fromFunctionBeatsPendingState(t *testing.T) {
	src := `f() { if (1) { state two; } }
r() { llResetScript(); }
default { state_entry() {
    integer n = (integer)llLinksetDataRead("k");
    llOwnerSay("start " + (string)n);
    if (n >= 1) { llOwnerSay("reset won"); return; }
    llLinksetDataWrite("k", (string)(n + 1));
    f();
    r();
    llOwnerSay("past reset"); } }
state two { state_entry() { llOwnerSay("IN TWO"); } }`
	want := "start 0\nstart 1\nreset won"
	if got := runScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- the reset discards the pending change and aborts the handler", got, want)
	}
}

// TWO resets in one run, both called from inside a function, with a deferred
// state change after the last one.  Each reset unwinds through a callFunction
// defer, so a per-reset error in the callDepth bookkeeping ACCUMULATES across
// them -- this is the crossing that a single-reset test cannot reach, however
// carefully that test is mutation-verified.
//
// Measured in-world 2026-07-28 (probe V15b,
// explore/verify-v15-two-function-resets.lsl): SL prints
// `pass 0 / pass 1 / pass 2 / after call / in two`.
func TestResetScript_twiceFromFunctionThenDefer(t *testing.T) {
	src := `r() { llResetScript(); }
f() { if (1) { state two; } }
default { state_entry() {
    integer n = (integer)llLinksetDataRead("k");
    llOwnerSay("pass " + (string)n);
    if (n < 2) {
        llLinksetDataWrite("k", (string)(n + 1));
        r();
        llOwnerSay("NOT REACHED");
    }
    f();
    llOwnerSay("after call"); } }
state two { state_entry() { llOwnerSay("in two"); } }`
	want := "pass 0\npass 1\npass 2\nafter call\nin two"
	if got := runScript(t, src); got != want {
		t.Errorf("got %q,\nwant %q -- deferral must still work after two nested resets", got, want)
	}
}

// -- locals whose declaration a jump skipped (D61) ---------------------------

// A skipped string or list local is NULL in SL and the script dies when it is
// read (System.NullReferenceException: String must not be null; repro-4).  A
// RESULT case cannot assert a halt, so it is pinned here.
func TestJumpedOverStringOrListLocalHaltsOnRead(t *testing.T) {
	for _, decl := range []string{`string s = "init";`, `list s = [1];`} {
		t.Run(decl, func(t *testing.T) {
			defer func() {
				r := recover()
				if r == nil {
					t.Fatal("expected the read of a NULL local to halt the script")
				}
				if r != "System.NullReferenceException: String must not be null" {
					t.Fatalf("halted with %v", r)
				}
			}()
			src := `
#pragma no-optimize
default {
    state_entry() {
        jump skip;
        ` + decl + `
        @skip;
        llOwnerSay("len=" + (string)llStringLength((string)s));
    }
}`
			runScriptOpts(t, src, []string{"no-optimize"})
		})
	}
}

// Writing the NULL local first makes it an ordinary one, and a local the jump
// did not skip is untouched.
func TestJumpedOverStringLocalCanBeWritten(t *testing.T) {
	src := `
#pragma no-optimize
default {
    state_entry() {
        string t = "kept";
        jump skip;
        string s = "init";
        @skip;
        s = "late";
        llOwnerSay(s + " " + t);
    }
}`
	if got := runScriptOpts(t, src, []string{"no-optimize"}); got != "late kept" {
		t.Errorf("got %q, want %q", got, "late kept")
	}
}
