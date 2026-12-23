package simulator_test

import "testing"

// These tests exercise the generically-stored PRIM_* parameters added to
// getPrimParams / setPrimParams.  Scripts use raw PRIM_* integer codes (the
// minimal parser does not define the named constants) and reconstruct the
// returned list with explicit (string) casts so the expected strings use the
// simulator's own value formatting (vectors 5 dp, lone floats 6 dp).

// primCase is a set-then-get round-trip: run `set`, then build a "|"-joined
// string from the list returned by `get` using `expr`, and compare to want.
type primCase struct {
	name string
	src  string
	want string
}

func runPrimCases(t *testing.T, cases []primCase) {
	t.Helper()
	for _, c := range cases {
		if got := runScript(t, c.src); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestWholePrimParamRoundTrips checks store/retrieve for the whole-prim
// parameters that have no dedicated prim field.
func TestWholePrimParamRoundTrips(t *testing.T) {
	runPrimCases(t, []primCase{
		{"material", `default{state_entry(){
			llSetPrimitiveParams([2, 3]);
			list r = llGetPrimitiveParams([2]);
			llOwnerSay((string)llList2Integer(r,0));
		}}`, "3"},
		{"physics_shape_type", `default{state_entry(){
			llSetPrimitiveParams([30, 2]);
			llOwnerSay((string)llList2Integer(llGetPrimitiveParams([30]),0));
		}}`, "2"},
		{"click_action", `default{state_entry(){
			llSetPrimitiveParams([43, 2]);
			llOwnerSay((string)llList2Integer(llGetPrimitiveParams([43]),0));
		}}`, "2"},
		{"slice", `default{state_entry(){
			llSetPrimitiveParams([35, <0.1, 0.9, 0.0>]);
			llOwnerSay((string)llList2Vector(llGetPrimitiveParams([35]),0));
		}}`, "<0.10000, 0.90000, 0.00000>"},
		{"flexible", `default{state_entry(){
			llSetPrimitiveParams([21, 1, 2, 0.5, 0.25, 0.0, 1.0, <0.0, 0.0, -1.0>]);
			list r = llGetPrimitiveParams([21]);
			llOwnerSay((string)llList2Integer(r,0) + "|" + (string)llList2Integer(r,1) + "|" +
				(string)llList2Float(r,2) + "|" + (string)llList2Float(r,3) + "|" +
				(string)llList2Float(r,4) + "|" + (string)llList2Float(r,5) + "|" +
				(string)llList2Vector(r,6));
		}}`, "1|2|0.500000|0.200000|0.000000|1.000000|<0.00000, 0.00000, -1.00000>"},
		{"point_light", `default{state_entry(){
			llSetPrimitiveParams([23, 1, <1.0, 0.5, 0.25>, 0.5, 5.0, 0.5]);
			list r = llGetPrimitiveParams([23]);
			llOwnerSay((string)llList2Integer(r,0) + "|" + (string)llList2Vector(r,1) + "|" +
				(string)llList2Float(r,2) + "|" + (string)llList2Float(r,3) + "|" +
				(string)llList2Float(r,4));
		}}`, "1|<1.00000, 0.50196, 0.25098>|0.501961|5.000000|0.500000"},
		{"omega", `default{state_entry(){
			llSetPrimitiveParams([32, <0.0, 0.0, 1.0>, 2.0, 0.5]);
			list r = llGetPrimitiveParams([32]);
			llOwnerSay((string)llList2Vector(r,0) + "|" + (string)llList2Float(r,1) + "|" +
				(string)llList2Float(r,2));
		}}`, "<0.00000, 0.00000, 1.00000>|2.000000|0.500000"},
		{"reflection_probe", `default{state_entry(){
			llSetPrimitiveParams([44, 1, 0.5, 10.0, 2]);
			list r = llGetPrimitiveParams([44]);
			llOwnerSay((string)llList2Integer(r,0) + "|" + (string)llList2Float(r,1) + "|" +
				(string)llList2Float(r,2) + "|" + (string)llList2Integer(r,3));
		}}`, "1|0.500000|10.000000|2"},
		{"sit_target", `default{state_entry(){
			llSetPrimitiveParams([41, 1, <0.0, 0.0, 1.0>, <0.0, 0.0, 0.0, 1.0>]);
			list r = llGetPrimitiveParams([41]);
			llOwnerSay((string)llList2Integer(r,0) + "|" + (string)llList2Vector(r,1) + "|" +
				(string)llList2Rot(r,2));
		}}`, "1|<0.00000, 0.00000, 1.00000>|<0.00000, 0.00000, 0.00000, 1.00000>"},
		{"damage", `default{state_entry(){
			llSetPrimitiveParams([51, 25.0, 1]);
			list r = llGetPrimitiveParams([51]);
			llOwnerSay((string)llList2Float(r,0) + "|" + (string)llList2Integer(r,1));
		}}`, "25.000000|1"},
	})
}

// TestFaceParamRoundTrips checks store/retrieve for the per-face parameters.
func TestFaceParamRoundTrips(t *testing.T) {
	runPrimCases(t, []primCase{
		{"glow", `default{state_entry(){
			llSetPrimitiveParams([25, 0, 0.5]);
			llOwnerSay((string)llList2Float(llGetPrimitiveParams([25, 0]),0));
		}}`, "0.500000"},
		{"bump_shiny", `default{state_entry(){
			llSetPrimitiveParams([19, 0, 2, 1]);
			list r = llGetPrimitiveParams([19, 0]);
			llOwnerSay((string)llList2Integer(r,0) + "|" + (string)llList2Integer(r,1));
		}}`, "2|1"},
		{"fullbright", `default{state_entry(){
			llSetPrimitiveParams([20, 0, 1]);
			llOwnerSay((string)llList2Integer(llGetPrimitiveParams([20, 0]),0));
		}}`, "1"},
		{"texgen", `default{state_entry(){
			llSetPrimitiveParams([22, 0, 1]);
			llOwnerSay((string)llList2Integer(llGetPrimitiveParams([22, 0]),0));
		}}`, "1"},
		{"alpha_mode", `default{state_entry(){
			llSetPrimitiveParams([38, 0, 2, 128]);
			list r = llGetPrimitiveParams([38, 0]);
			llOwnerSay((string)llList2Integer(r,0) + "|" + (string)llList2Integer(r,1));
		}}`, "2|128"},
		{"render_material", `default{state_entry(){
			llSetPrimitiveParams([49, 0, "5748decc-f629-461c-9a36-a35a221fe21f"]);
			llOwnerSay(llList2String(llGetPrimitiveParams([49, 0]),0));
		}}`, "5748decc-f629-461c-9a36-a35a221fe21f"},
		{"normal", `default{state_entry(){
			llSetPrimitiveParams([37, 0, "5748decc-f629-461c-9a36-a35a221fe21f", <2.0,2.0,0.0>, <0.1,0.2,0.0>, 0.0]);
			list r = llGetPrimitiveParams([37, 0]);
			llOwnerSay(llList2String(r,0) + "|" + (string)llList2Vector(r,1) + "|" +
				(string)llList2Vector(r,2) + "|" + (string)llList2Float(r,3));
		}}`, "5748decc-f629-461c-9a36-a35a221fe21f|<2.00000, 2.00000, 0.00000>|<0.10000, 0.20000, 0.00000>|0.000000"},
		{"specular", `default{state_entry(){
			llSetPrimitiveParams([36, 0, "5748decc-f629-461c-9a36-a35a221fe21f", <1.0,1.0,0.0>, <0.0,0.0,0.0>, 0.0, <1.0,0.0,0.0>, 51, 1]);
			list r = llGetPrimitiveParams([36, 0]);
			llOwnerSay(llList2String(r,0) + "|" + (string)llList2Vector(r,1) + "|" +
				(string)llList2Vector(r,2) + "|" + (string)llList2Float(r,3) + "|" +
				(string)llList2Vector(r,4) + "|" + (string)llList2Integer(r,5) + "|" +
				(string)llList2Integer(r,6));
		}}`, "5748decc-f629-461c-9a36-a35a221fe21f|<1.00000, 1.00000, 0.00000>|<0.00000, 0.00000, 0.00000>|0.000000|<1.00000, 0.00000, 0.00000>|51|1"},
		{"gltf_base_color", `default{state_entry(){
			llSetPrimitiveParams([48, 0, "g-tex", <1.0,1.0,0.0>, <0.0,0.0,0.0>, 0.0, <0.5,0.5,0.5>, 1.0, 1, 0.5, 1]);
			list r = llGetPrimitiveParams([48, 0]);
			llOwnerSay(llList2String(r,0) + "|" + (string)llList2Vector(r,1) + "|" +
				(string)llList2Vector(r,2) + "|" + (string)llList2Float(r,3) + "|" +
				(string)llList2Vector(r,4) + "|" + (string)llList2Float(r,5) + "|" +
				(string)llList2Integer(r,6) + "|" + (string)llList2Float(r,7) + "|" +
				(string)llList2Integer(r,8));
		}}`, "g-tex|<1.00000, 1.00000, 0.00000>|<0.00000, 0.00000, 0.00000>|0.000000|<0.50000, 0.50000, 0.50000>|1.000000|1|0.500000|1"},
	})
}

// TestPrimParamDefaults checks that querying an unset parameter returns the SL
// default for that code (not a zero value where SL differs).
func TestPrimParamDefaults(t *testing.T) {
	runPrimCases(t, []primCase{
		{"glow default", `default{state_entry(){
			llOwnerSay((string)llList2Float(llGetPrimitiveParams([25, 0]),0));
		}}`, "0.000000"},
		{"bump_shiny default", `default{state_entry(){
			list r = llGetPrimitiveParams([19, 0]);
			llOwnerSay((string)llList2Integer(r,0) + "|" + (string)llList2Integer(r,1));
		}}`, "0|0"},
		{"alpha_mode default", `default{state_entry(){
			list r = llGetPrimitiveParams([38, 0]);
			llOwnerSay((string)llList2Integer(r,0) + "|" + (string)llList2Integer(r,1));
		}}`, "1|0"},
		{"slice default", `default{state_entry(){
			llOwnerSay((string)llList2Vector(llGetPrimitiveParams([35]),0));
		}}`, "<0.00000, 1.00000, 0.00000>"},
		{"point_light default", `default{state_entry(){
			list r = llGetPrimitiveParams([23]);
			llOwnerSay((string)llList2Integer(r,0) + "|" + (string)llList2Vector(r,1) + "|" +
				(string)llList2Float(r,2) + "|" + (string)llList2Float(r,3) + "|" +
				(string)llList2Float(r,4));
		}}`, "0|<0.00000, 0.00000, 0.00000>|0.000000|0.000000|0.000000"}, // off = all zero (D16)
		{"normal default", `default{state_entry(){
			list r = llGetPrimitiveParams([37, 0]);
			llOwnerSay(llList2String(r,0) + "|" + (string)llList2Vector(r,1) + "|" +
				(string)llList2Vector(r,2) + "|" + (string)llList2Float(r,3));
		}}`, "00000000-0000-0000-0000-000000000000|<1.00000, 1.00000, 0.00000>|<0.00000, 0.00000, 0.00000>|0.000000"},
	})
}

// TestPrimProjectorWriteOnly checks PRIM_PROJECTOR is settable but returns
// nothing from llGetPrimitiveParams (write-only).
func TestPrimProjectorWriteOnly(t *testing.T) {
	src := `default{state_entry(){
		llSetPrimitiveParams([42, "proj-tex", 1.5, 3.0, 0.5]);
		llOwnerSay((string)llGetListLength(llGetPrimitiveParams([42])));
	}}`
	if got := runScript(t, src); got != "0" {
		t.Errorf("projector get length = %q, want 0 (write-only)", got)
	}
}

// TestPrimParamBatchAndAllSides checks several params in one set/get call and a
// face param written on ALL_SIDES then read from an individual face.
func TestPrimParamBatchAndAllSides(t *testing.T) {
	src := `default{state_entry(){
		llSetPrimitiveParams([25, -1, 0.5, 2, 5]);   // glow on ALL_SIDES, then PRIM_MATERIAL 5
		llOwnerSay((string)llList2Float(llGetPrimitiveParams([25, 3]),0) + "|" +
			(string)llList2Integer(llGetPrimitiveParams([2]),0));
	}}`
	if got := runScript(t, src); got != "0.500000|5" {
		t.Errorf("batch/ALL_SIDES: got %q, want %q", got, "0.500000|5")
	}
}

// TestPrimUnknownParamSkips checks an unrecognized PRIM code does not crash the
// parameter loop.
func TestPrimUnknownParamSkips(t *testing.T) {
	src := `default{state_entry(){
		llSetPrimitiveParams([9999, 1]);
		llGetPrimitiveParams([9999]);
		llOwnerSay("ok");
	}}`
	if got := runScript(t, src); got != "ok" {
		t.Errorf("unknown param: got %q, want %q", got, "ok")
	}
}
