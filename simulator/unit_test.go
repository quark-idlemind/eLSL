package simulator_test

// Unit tests for primjson.go, env.go, and value.go that do not require
// running a full LSL script.

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

// -- primjson -----------------------------------------------------------------

func TestParseObjects_box(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"box","name":"MyBox","pos":[1,2,3],"size":[0.5,0.5,0.5],"rot":[0,0,0,1]}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(objects) != 1 {
		t.Fatalf("expected 1 object, got %d", len(objects))
	}
	obj := objects[0]
	if len(obj.Prims) != 1 {
		t.Fatalf("expected 1 prim, got %d", len(obj.Prims))
	}
	p := obj.Prims[0].Base()
	if p.Name != "MyBox" {
		t.Errorf("Name = %q, want %q", p.Name, "MyBox")
	}
	if p.Pos != (simulator.Vector{1, 2, 3}) {
		t.Errorf("Pos = %v, want {1 2 3}", p.Pos)
	}
	if p.Object != obj {
		t.Error("prim.Object not linked to parent object")
	}
}

func TestParseObjects_cylinder(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"cylinder"}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p := objects[0].Prims[0].Base()
	if p.Type != simulator.PrimTypeCylinder {
		t.Errorf("Type = %d, want %d", p.Type, simulator.PrimTypeCylinder)
	}
}

func TestParseObjects_prism(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"prism"}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if objects[0].Prims[0].Base().Type != simulator.PrimTypePrism {
		t.Errorf("want PrimTypePrism")
	}
}

func TestParseObjects_sphere(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"sphere","hollow":0.5}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p := objects[0].Prims[0].Base()
	if p.Type != simulator.PrimTypeSphere {
		t.Errorf("Type = %d, want %d", p.Type, simulator.PrimTypeSphere)
	}
}

func TestParseObjects_torus(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"torus","revolutions":1.5}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if objects[0].Prims[0].Base().Type != simulator.PrimTypeTorus {
		t.Errorf("want PrimTypeTorus")
	}
}

func TestParseObjects_tube(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"tube"}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if objects[0].Prims[0].Base().Type != simulator.PrimTypeTube {
		t.Errorf("want PrimTypeTube")
	}
}

func TestParseObjects_ring(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"ring"}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if objects[0].Prims[0].Base().Type != simulator.PrimTypeRing {
		t.Errorf("want PrimTypeRing")
	}
}

func TestParseObjects_sculpt(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"sculpt","sculptmap":"abc-123","sculpttype":2}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if objects[0].Prims[0].Base().Type != simulator.PrimTypeSculpt {
		t.Errorf("want PrimTypeSculpt")
	}
}

func TestParseObjects_defaults(t *testing.T) {
	// UUID, owner, group should get defaults when absent.
	data := []byte(`[{"prims":[{"type":"box"}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p := objects[0].Prims[0].Base()
	if p.UUID == "" {
		t.Error("UUID should be auto-generated when absent")
	}
	if p.Owner != simulator.NullKey {
		t.Errorf("Owner = %q, want NullKey", p.Owner)
	}
	if p.Group != simulator.NullKey {
		t.Errorf("Group = %q, want NullKey", p.Group)
	}
	// Default size when not specified.
	if p.Size != (simulator.Vector{0.5, 0.5, 0.5}) {
		t.Errorf("Size = %v, want {0.5 0.5 0.5}", p.Size)
	}
	// Default rotation when not specified.
	if p.Rot != (simulator.Rotation{0, 0, 0, 1}) {
		t.Errorf("Rot = %v, want {0 0 0 1}", p.Rot)
	}
}

func TestParseObjects_multi_prim(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"box","name":"Root"},{"type":"sphere","name":"Child"}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	obj := objects[0]
	if len(obj.Prims) != 2 {
		t.Fatalf("expected 2 prims, got %d", len(obj.Prims))
	}
	if obj.Prims[0].Base().Name != "Root" {
		t.Errorf("root name = %q, want %q", obj.Prims[0].Base().Name, "Root")
	}
	if obj.Prims[1].Base().Name != "Child" {
		t.Errorf("child name = %q, want %q", obj.Prims[1].Base().Name, "Child")
	}
	// Both prims should reference the same Object.
	if obj.Prims[0].Base().Object != obj || obj.Prims[1].Base().Object != obj {
		t.Error("prims not linked to parent object")
	}
}

func TestParseObjects_multi_object(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"box","name":"A"}]},{"prims":[{"type":"sphere","name":"B"}]}]`)
	objects, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(objects) != 2 {
		t.Fatalf("expected 2 objects, got %d", len(objects))
	}
}

func TestParseObjects_error_bad_json(t *testing.T) {
	_, err := simulator.ParseObjects([]byte(`not json`))
	if err == nil {
		t.Error("expected error for bad JSON")
	}
}

func TestParseObjects_error_empty_prims(t *testing.T) {
	_, err := simulator.ParseObjects([]byte(`[{"prims":[]}]`))
	if err == nil {
		t.Error("expected error for empty prims list")
	}
}

func TestParseObjects_error_unknown_type(t *testing.T) {
	_, err := simulator.ParseObjects([]byte(`[{"prims":[{"type":"banana"}]}]`))
	if err == nil {
		t.Error("expected error for unknown prim type")
	}
}

func TestScriptDataIsPath(t *testing.T) {
	cases := []struct {
		data string
		want bool
	}{
		{"/path/to/script.lsl", true}, // absolute path
		{"./script.lsl", true},        // relative path with ./
		{"../script.lsl", true},       // relative path with ../
		{".hidden", true},             // starts with dot
		{"//not-a-path", false},       // double-slash is not a path
		{"default { }", false},        // inline script text
		{"", false},                   // empty string
		{"/", false},                  // bare slash only (length < 2)
	}
	for _, c := range cases {
		got := simulator.ScriptDataIsPath(c.data)
		if got != c.want {
			t.Errorf("ScriptDataIsPath(%q) = %v, want %v", c.data, got, c.want)
		}
	}
}

func TestParseObjectsFull_invalid_inventory_type(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"box","inventory":[{"name":"x","type":"bogus"}]}]}]`)
	_, _, err := simulator.ParseObjectsFull(data)
	if err == nil {
		t.Error("expected error for unknown inventory type")
	}
}

func TestParseObjectsFull_empty_inventory_name(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"box","inventory":[{"name":"","type":"script"}]}]}]`)
	_, _, err := simulator.ParseObjectsFull(data)
	if err == nil {
		t.Error("expected error for empty inventory item name")
	}
}

func TestParseObjectsFull_inventory_disabled(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"box","inventory":[{"name":"gift.lsl","type":"script","disabled":true}]}]}]`)
	objects, _, err := simulator.ParseObjectsFull(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	item := objects[0].Prims[0].Base().Inventory[0]
	if !item.Disabled {
		t.Error("expected Disabled = true")
	}
}

func TestParseObjectsFull_inventory_inline_script(t *testing.T) {
	// Data that does not start with / or . is treated as inline text.
	data := []byte(`[{"prims":[{"type":"box","inventory":[{"name":"hello","type":"script","data":"default{}"}]}]}]`)
	objects, _, err := simulator.ParseObjectsFull(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	item := objects[0].Prims[0].Base().Inventory[0]
	if simulator.ScriptDataIsPath(item.Data) {
		t.Error("expected inline script data, not a path")
	}
	if item.Data != "default{}" {
		t.Errorf("Data = %q, want %q", item.Data, "default{}")
	}
}

func TestParseObjectsFull_inventory_defaults(t *testing.T) {
	// UUID, Time, Creator, Perms should be filled in with defaults.
	data := []byte(`[{"prims":[{"type":"box","inventory":[{"name":"n","type":"notecard"}]}]}]`)
	objects, _, err := simulator.ParseObjectsFull(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	item := objects[0].Prims[0].Base().Inventory[0]
	if item.UUID == "" || item.UUID == simulator.NullKey {
		t.Error("UUID should be auto-generated")
	}
	if item.Time == "" {
		t.Error("Time should be auto-generated")
	}
	if item.Perms[simulator.MaskOwner] != simulator.PermAll {
		t.Errorf("MASK_OWNER perms = %d, want PERM_ALL", item.Perms[simulator.MaskOwner])
	}
}

func TestParseObjectsFull_inventory_custom_perms(t *testing.T) {
	// Explicit perms array should override defaults.
	data := []byte(`[{"prims":[{"type":"box","inventory":[{"name":"n","type":"script","perms":[0,32768,0,0,0]}]}]}]`)
	objects, _, err := simulator.ParseObjectsFull(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	item := objects[0].Prims[0].Base().Inventory[0]
	if item.Perms[simulator.MaskBase] != 0 {
		t.Errorf("MASK_BASE = %d, want 0", item.Perms[simulator.MaskBase])
	}
	if item.Perms[simulator.MaskOwner] != simulator.PermCopy {
		t.Errorf("MASK_OWNER = %d, want PERM_COPY (%d)", item.Perms[simulator.MaskOwner], simulator.PermCopy)
	}
}

func TestParseObjectsFull_returns_raw(t *testing.T) {
	data := []byte(`[{"prims":[{"type":"box","inventory":[{"name":"foo.lsl","type":"script","data":"./foo.lsl"}]}]}]`)
	objects, raw, err := simulator.ParseObjectsFull(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(objects) != 1 || len(raw) != 1 {
		t.Fatalf("expected 1 object and 1 raw entry")
	}
	if len(raw[0].Prims[0].Inventory) != 1 {
		t.Fatalf("expected 1 inventory item in raw, got %d", len(raw[0].Prims[0].Inventory))
	}
	got := raw[0].Prims[0].Inventory[0]
	if got.Name != "foo.lsl" || got.Type != "script" || got.Data != "./foo.lsl" {
		t.Errorf("inventory item not preserved in raw: %+v", got)
	}
	// Prim inventory should also be populated at runtime.
	if len(objects[0].Prims[0].Base().Inventory) != 1 {
		t.Errorf("expected 1 runtime inventory item, got %d", len(objects[0].Prims[0].Base().Inventory))
	}
}

// -- env ----------------------------------------------------------------------

func TestEnv_define_and_get(t *testing.T) {
	e := simulator.NewEnv(nil)
	e.Define("x", simulator.IntVal(42))
	v, ok := e.Get("x")
	if !ok {
		t.Fatal("Get returned false for defined variable")
	}
	if v.IVal() != 42 {
		t.Errorf("IVal = %d, want 42", v.IVal())
	}
}

func TestEnv_get_missing(t *testing.T) {
	e := simulator.NewEnv(nil)
	_, ok := e.Get("missing")
	if ok {
		t.Error("Get should return false for undefined variable")
	}
}

func TestEnv_set_new_var(t *testing.T) {
	// Set on an undefined variable creates it in the current scope.
	e := simulator.NewEnv(nil)
	e.Set("x", simulator.IntVal(7))
	v, ok := e.Get("x")
	if !ok || v.IVal() != 7 {
		t.Errorf("Set did not create variable: ok=%v val=%v", ok, v.IVal())
	}
}

func TestEnv_set_parent_scope(t *testing.T) {
	parent := simulator.NewEnv(nil)
	parent.Define("x", simulator.IntVal(1))
	child := simulator.NewEnv(parent)
	child.Set("x", simulator.IntVal(99))
	// Should have updated in parent scope.
	v, _ := parent.Get("x")
	if v.IVal() != 99 {
		t.Errorf("Set did not update parent scope: got %d, want 99", v.IVal())
	}
}

func TestEnv_mustget_defined(t *testing.T) {
	e := simulator.NewEnv(nil)
	e.Define("y", simulator.FloatVal(3.14))
	v := e.MustGet("y")
	// LSL floats are single precision, so FloatVal stores the float32 value of
	// 3.14 (3.140000104904175 as a float64), matching Second Life.
	if v.FVal() != float64(float32(3.14)) {
		t.Errorf("MustGet returned wrong value: %v", v.FVal())
	}
}

func TestEnv_mustget_panics(t *testing.T) {
	e := simulator.NewEnv(nil)
	defer func() {
		if r := recover(); r == nil {
			t.Error("MustGet should panic for undefined variable")
		}
	}()
	e.MustGet("undefined")
}

func TestEnv_scope_chain(t *testing.T) {
	// Child scope can read parent variables.
	parent := simulator.NewEnv(nil)
	parent.Define("a", simulator.IntVal(10))
	child := simulator.NewEnv(parent)
	v, ok := child.Get("a")
	if !ok || v.IVal() != 10 {
		t.Errorf("child Get of parent var: ok=%v val=%d", ok, v.IVal())
	}
}

func TestEnv_shadow(t *testing.T) {
	// Child scope shadows parent variable.
	parent := simulator.NewEnv(nil)
	parent.Define("a", simulator.IntVal(1))
	child := simulator.NewEnv(parent)
	child.Define("a", simulator.IntVal(2))
	v, _ := child.Get("a")
	if v.IVal() != 2 {
		t.Errorf("shadow: got %d, want 2", v.IVal())
	}
	vp, _ := parent.Get("a")
	if vp.IVal() != 1 {
		t.Errorf("parent unchanged by shadow: got %d, want 1", vp.IVal())
	}
}

// -- value --------------------------------------------------------------------

func TestZeroValue(t *testing.T) {
	tests := []struct {
		kw   script.KeyWord
		kind simulator.Kind
	}{
		{script.INTEGER, simulator.KInt},
		{script.FLOAT, simulator.KFloat},
		{script.STRING, simulator.KString},
		{script.LLKEY, simulator.KKey},
		{script.LIST, simulator.KList},
		{script.VECTOR, simulator.KVector},
		{script.QUATERNION, simulator.KRotation},
	}
	for _, tc := range tests {
		v := simulator.ZeroValue(tc.kw)
		if v.Kind() != tc.kind {
			t.Errorf("ZeroValue(%v).Kind() = %v, want %v", tc.kw, v.Kind(), tc.kind)
		}
	}
	// Check specific zero values.
	if simulator.ZeroValue(script.INTEGER).IVal() != 0 {
		t.Error("zero integer should be 0")
	}
	if simulator.ZeroValue(script.FLOAT).FVal() != 0 {
		t.Error("zero float should be 0")
	}
	if simulator.ZeroValue(script.STRING).SVal() != "" {
		t.Error("zero string should be empty")
	}
	if simulator.ZeroValue(script.QUATERNION).RVal() != [4]float64{0, 0, 0, 1} {
		t.Error("zero rotation should be <0,0,0,1>")
	}
}

func TestValue_accessors(t *testing.T) {
	if simulator.IntVal(5).IVal() != 5 {
		t.Error("IVal")
	}
	if simulator.FloatVal(1.5).FVal() != 1.5 {
		t.Error("FVal")
	}
	if simulator.StringVal("hi").SVal() != "hi" {
		t.Error("SVal")
	}
	if simulator.KeyVal("k").SVal() != "k" {
		t.Error("KeyVal SVal")
	}
	l := []simulator.Value{simulator.IntVal(1)}
	lv := simulator.ListVal(l)
	if len(lv.LVal()) != 1 {
		t.Error("LVal length")
	}
	vv := simulator.VectorVal(1, 2, 3).VVal()
	if vv != [3]float64{1, 2, 3} {
		t.Errorf("VVal = %v", vv)
	}
	rv := simulator.RotationVal(0, 0, 0, 1).RVal()
	if rv != [4]float64{0, 0, 0, 1} {
		t.Errorf("RVal = %v", rv)
	}
	if simulator.IntVal(3).Kind() != simulator.KInt {
		t.Error("Kind")
	}
}

func TestValue_IsTrue(t *testing.T) {
	tests := []struct {
		v    simulator.Value
		want bool
	}{
		{simulator.IntVal(0), false},
		{simulator.IntVal(1), true},
		{simulator.FloatVal(0), false},
		{simulator.FloatVal(0.1), true},
		{simulator.StringVal(""), false},
		{simulator.StringVal("x"), true},
		{simulator.KeyVal(""), false},
		// Key truthiness requires a syntactically valid, non-NULL UUID
		// (probed in-world: see Fix-Plan.md item 2.6).
		{simulator.KeyVal("k"), false},
		{simulator.KeyVal("hello"), false},
		{simulator.KeyVal("00000000-0000-0000-0000-000000000000"), false},
		{simulator.KeyVal("12345678-1234-1234-1234-123456789abc"), true},
		{simulator.ListVal(nil), false},
		{simulator.ListVal([]simulator.Value{simulator.IntVal(1)}), true},
		{simulator.VectorVal(0, 0, 0), false},
		{simulator.VectorVal(1, 0, 0), true},
		{simulator.RotationVal(0, 0, 0, 1), false}, // identity is falsy
		{simulator.RotationVal(0, 0, 0, 0), true},
	}
	for _, tc := range tests {
		got := tc.v.IsTrue()
		if got != tc.want {
			t.Errorf("IsTrue(%v) = %v, want %v", tc.v.Kind(), got, tc.want)
		}
	}
}

func TestValue_ToInt(t *testing.T) {
	tests := []struct {
		v    simulator.Value
		want int32
	}{
		{simulator.IntVal(7), 7},
		{simulator.FloatVal(3.9), 3},   // truncate toward zero
		{simulator.FloatVal(-3.9), -3}, // truncate toward zero
		{simulator.StringVal("42"), 42},
		{simulator.StringVal("0xFF"), 255},
		{simulator.StringVal("3.7"), 3},
		{simulator.StringVal("nope"), 0},
		{simulator.KeyVal("5"), 5},
	}
	for _, tc := range tests {
		got := tc.v.ToInt().IVal()
		if got != tc.want {
			t.Errorf("ToInt(%v %v) = %d, want %d", tc.v.Kind(), tc.v.String(), got, tc.want)
		}
	}
}

func TestValue_ToFloat(t *testing.T) {
	tests := []struct {
		v    simulator.Value
		want float64
	}{
		{simulator.FloatVal(1.5), 1.5},
		{simulator.IntVal(3), 3.0},
		{simulator.StringVal("2.5"), 2.5},
		{simulator.StringVal("bad"), 0},
		// Probed in-world (Fix-Plan.md item 2.8): trailing junk and 0x-prefixed
		// hex both prefix-parse for (float)"...".
		{simulator.StringVal("3.5x"), 3.5},
		{simulator.StringVal("0x1A"), 26},
	}
	for _, tc := range tests {
		got := tc.v.ToFloat().FVal()
		if got != tc.want {
			t.Errorf("ToFloat(%v) = %v, want %v", tc.v.String(), got, tc.want)
		}
	}
}

func TestValue_ToVector_from_string(t *testing.T) {
	v := simulator.StringVal("<1, 2.5, 3>").ToVector()
	vv := v.VVal()
	if vv[0] != 1 || vv[1] != 2.5 || vv[2] != 3 {
		t.Errorf("ToVector from string = %v", vv)
	}
}

func TestValue_ToVector_invalid(t *testing.T) {
	v := simulator.StringVal("notavector").ToVector()
	if v.VVal() != [3]float64{} {
		t.Errorf("expected zero vector for invalid string, got %v", v.VVal())
	}
}

func TestValue_ToRotation_from_string(t *testing.T) {
	r := simulator.StringVal("<0, 0, 0, 1>").ToRotation()
	rr := r.RVal()
	if rr != [4]float64{0, 0, 0, 1} {
		t.Errorf("ToRotation from string = %v", rr)
	}
}

func TestValue_ToRotation_invalid(t *testing.T) {
	r := simulator.StringVal("bad").ToRotation()
	if r.RVal() != [4]float64{0, 0, 0, 1} {
		t.Errorf("expected identity for invalid string, got %v", r.RVal())
	}
}

func TestValue_String(t *testing.T) {
	tests := []struct {
		v    simulator.Value
		want string
	}{
		{simulator.IntVal(42), "42"},
		{simulator.IntVal(-1), "-1"},
		{simulator.FloatVal(1.5), "1.500000"},
		{simulator.FloatVal(0), "0.000000"},
		{simulator.StringVal("hello"), "hello"},
		{simulator.KeyVal("abc"), "abc"},
		{simulator.VectorVal(1, 2, 3), "<1.00000, 2.00000, 3.00000>"},
		{simulator.RotationVal(0, 0, 0, 1), "<0.00000, 0.00000, 0.00000, 1.00000>"},
		{simulator.ListVal([]simulator.Value{simulator.IntVal(1), simulator.StringVal("a")}), "1a"},
		{simulator.ListVal(nil), ""},
	}
	for _, tc := range tests {
		got := tc.v.String()
		if got != tc.want {
			t.Errorf("String(%v kind=%v) = %q, want %q", tc.v.Kind(), tc.v.Kind(), got, tc.want)
		}
	}
}

func TestValue_formatFloat_specials(t *testing.T) {
	// Infinity and NaN formatting.
	if s := simulator.FloatVal(math.Inf(1)).String(); s != "Infinity" {
		t.Errorf("Inf = %q, want %q", s, "Infinity")
	}
	if s := simulator.FloatVal(math.Inf(-1)).String(); s != "-Infinity" {
		t.Errorf("-Inf = %q, want %q", s, "-Infinity")
	}
	if s := simulator.FloatVal(math.NaN()).String(); s != "NaN" {
		t.Errorf("NaN = %q, want %q", s, "NaN")
	}
}

// TestValue_listCastVectorDecimals locks in D2: a vector/rotation rendered
// through a (string)list cast uses 6 decimals, while a bare (string)vector uses
// 5 (verified live 2026-06-20, explore/exp-d2-verify.lsl).
func TestValue_listCastVectorDecimals(t *testing.T) {
	v := simulator.VectorVal(1.0/3.0, 2.0/3.0, 0.0)
	r := simulator.RotationVal(0.0, 0.0, 0.0, 1.0/3.0)

	// Bare cast: 5 decimals.
	if s := v.String(); s != "<0.33333, 0.66667, 0.00000>" {
		t.Errorf("(string)vector = %q, want 5dp", s)
	}
	// Inside a (string)list cast: 6 decimals.
	if s := simulator.ListVal([]simulator.Value{v}).String(); s != "<0.333333, 0.666667, 0.000000>" {
		t.Errorf("(string)[vector] = %q, want 6dp", s)
	}
	if s := simulator.ListVal([]simulator.Value{r}).String(); s != "<0.000000, 0.000000, 0.000000, 0.333333>" {
		t.Errorf("(string)[rotation] = %q, want 6dp", s)
	}
	// Mixed list keeps the vector at 6dp next to other element types.
	mixed := simulator.ListVal([]simulator.Value{simulator.IntVal(1), simulator.FloatVal(2.5), v, simulator.StringVal("x")})
	if s := mixed.String(); s != "12.500000<0.333333, 0.666667, 0.000000>x" {
		t.Errorf("(string)[1,2.5,v,\"x\"] = %q", s)
	}
}

// TestValue_negativeZero locks in D6 for the simulator (string) casts: the bare
// (string)float and the (string)list cast keep a genuine -0.0 but strip a tiny
// negative that rounds to zero (verified live 2026-06-20, exp-d6-verify*.lsl).
func TestValue_negativeZero(t *testing.T) {
	negZero := math.Copysign(0, -1)
	negTiny := -1e-7

	// bare (string)float
	if s := simulator.FloatVal(negZero).String(); s != "-0.000000" {
		t.Errorf("(string)(-0.0) = %q, want -0.000000", s)
	}
	if s := simulator.FloatVal(negTiny).String(); s != "0.000000" {
		t.Errorf("(string)(-1e-7) = %q, want 0.000000", s)
	}
	// (string)list cast keeps a genuine -0.0
	if s := simulator.ListVal([]simulator.Value{simulator.FloatVal(negZero)}).String(); s != "-0.000000" {
		t.Errorf("(string)[-0.0] = %q, want -0.000000", s)
	}
	if s := simulator.ListVal([]simulator.Value{simulator.FloatVal(negTiny)}).String(); s != "0.000000" {
		t.Errorf("(string)[-1e-7] = %q, want 0.000000", s)
	}
	// bare (string)vector (5dp) keeps -0.0 in a component, strips tiny
	if s := simulator.VectorVal(negZero, 2, 0).String(); s != "<-0.00000, 2.00000, 0.00000>" {
		t.Errorf("(string)<-0.0,2,0> = %q", s)
	}
	if s := simulator.VectorVal(negTiny, 2, 0).String(); s != "<0.00000, 2.00000, 0.00000>" {
		t.Errorf("(string)<-1e-7,2,0> = %q", s)
	}
}

func TestValue_Cast(t *testing.T) {
	// Cast to key.
	k := simulator.StringVal("abc").Cast(script.LLKEY)
	if k.Kind() != simulator.KKey || k.SVal() != "abc" {
		t.Errorf("Cast to key: %v %v", k.Kind(), k.SVal())
	}

	// Cast non-list to list wraps it.
	l := simulator.IntVal(5).Cast(script.LIST)
	if l.Kind() != simulator.KList || len(l.LVal()) != 1 {
		t.Errorf("Cast int to list: kind=%v len=%d", l.Kind(), len(l.LVal()))
	}

	// Cast list to list is identity.
	orig := simulator.ListVal([]simulator.Value{simulator.IntVal(1)})
	same := orig.Cast(script.LIST)
	if same.Kind() != simulator.KList || len(same.LVal()) != 1 {
		t.Errorf("Cast list to list failed")
	}

	// Cast string to vector.
	vec := simulator.StringVal("<1,2,3>").Cast(script.VECTOR)
	if vec.Kind() != simulator.KVector {
		t.Errorf("Cast string to vector: kind=%v", vec.Kind())
	}

	// Cast string to rotation.
	rot := simulator.StringVal("<0,0,0,1>").Cast(script.QUATERNION)
	if rot.Kind() != simulator.KRotation {
		t.Errorf("Cast string to rotation: kind=%v", rot.Kind())
	}
}

// -- IsPrim -------------------------------------------------------------------

func TestIsPrim(t *testing.T) {
	box := &simulator.Box{}
	if !box.IsPrim() {
		t.Error("Box.IsPrim() should return true")
	}
}

// -- LoadObjects / LoadObjectsFull --------------------------------------------

func TestLoadObjects_from_file(t *testing.T) {
	f, err := os.CreateTemp("", "prims*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	_, _ = f.WriteString(`[{"prims":[{"type":"box","name":"FileBox"}]}]`)
	f.Close()

	objects, err := simulator.LoadObjects(f.Name())
	if err != nil {
		t.Fatalf("LoadObjects: %v", err)
	}
	if len(objects) != 1 {
		t.Fatalf("want 1 object, got %d", len(objects))
	}
	if objects[0].Prims[0].Base().Name != "FileBox" {
		t.Errorf("name: got %q, want %q", objects[0].Prims[0].Base().Name, "FileBox")
	}
}

func TestLoadObjects_file_not_found(t *testing.T) {
	_, err := simulator.LoadObjects("/nonexistent/path/prims.json")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func TestLoadObjectsFull_from_file(t *testing.T) {
	f, err := os.CreateTemp("", "prims*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	_, _ = f.WriteString(`[{"prims":[{"type":"sphere","name":"FullSphere","inventory":[{"name":"s.lsl","type":"script","data":"./s.lsl"}]}]}]`)
	f.Close()

	objects, raw, err := simulator.LoadObjectsFull(f.Name())
	if err != nil {
		t.Fatalf("LoadObjectsFull: %v", err)
	}
	if len(objects) != 1 {
		t.Fatalf("want 1 object, got %d", len(objects))
	}
	if len(raw) != 1 {
		t.Fatalf("want 1 raw entry, got %d", len(raw))
	}
	if raw[0].Prims[0].Inventory[0].Name != "s.lsl" {
		t.Errorf("inventory name: got %v, want s.lsl", raw[0].Prims[0].Inventory[0].Name)
	}
}

func TestLoadObjectsFull_file_not_found(t *testing.T) {
	_, _, err := simulator.LoadObjectsFull("/nonexistent/path/prims.json")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

// -- Elapsed ------------------------------------------------------------------

func TestElapsed(t *testing.T) {
	src := `default { state_entry() { } }`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	box := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Owner: simulator.NullKey}}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, box, &buf)
	elapsed := sim.Elapsed()
	if elapsed < 0 {
		t.Errorf("Elapsed() = %v, want >= 0", elapsed)
	}
}

// -- PrimRotToVal / ValToPrimRot ----------------------------------------------

func TestPrimRotToVal(t *testing.T) {
	r := simulator.Rotation{0, 0, 0, 1}
	v := simulator.PrimRotToVal(r)
	if v.Kind() != simulator.KRotation {
		t.Fatalf("expected KRotation, got %v", v.Kind())
	}
	rval := v.RVal()
	if rval[3] != 1.0 {
		t.Errorf("s component: got %v, want 1.0", rval[3])
	}
}

func TestValToPrimRot(t *testing.T) {
	v := simulator.RotationVal(0, 0, 0, 1)
	r := simulator.ValToPrimRot(v)
	if r[3] != 1.0 {
		t.Errorf("s component: got %v, want 1.0", r[3])
	}
	if r[0] != 0 || r[1] != 0 || r[2] != 0 {
		t.Errorf("xyz: got %v, want [0 0 0]", r[:3])
	}
}

// -- WithField on rotation ----------------------------------------------------

func TestWithField_rotation(t *testing.T) {
	r := simulator.RotationVal(0, 0, 0, 1)

	// Each WithField call modifies only the named component.
	tests := []struct {
		field string
		val   float64
		idx   int
	}{
		{"x", 0.5, 0},
		{"y", 0.25, 1},
		{"z", 0.125, 2},
		{"s", 0.875, 3},
	}
	for _, tc := range tests {
		r2 := r.WithField(tc.field, simulator.FloatVal(tc.val))
		if r2.RVal()[tc.idx] != tc.val {
			t.Errorf("WithField(%q, %v): got %v", tc.field, tc.val, r2.RVal()[tc.idx])
		}
		// Other components should be unchanged.
		for i, orig := range r.RVal() {
			if i == tc.idx {
				continue
			}
			if r2.RVal()[i] != orig {
				t.Errorf("WithField(%q): component %d changed from %v to %v", tc.field, i, orig, r2.RVal()[i])
			}
		}
	}
}

// -- GetField -----------------------------------------------------------------

func TestGetField_rotation(t *testing.T) {
	r := simulator.RotationVal(0.1, 0.2, 0.3, 0.9)
	tests := []struct {
		field string
		idx   int
	}{
		{"x", 0}, {"y", 1}, {"z", 2}, {"s", 3},
	}
	rval := r.RVal()
	for _, tc := range tests {
		got := r.GetField(tc.field).FVal()
		if got != rval[tc.idx] {
			t.Errorf("GetField(%q) = %v, want %v", tc.field, got, rval[tc.idx])
		}
	}
}

// -- valEqual via LSL scripts -------------------------------------------------

// -- fieldToValue: string case via Sculpt prim --------------------------------

func TestGetPrimType_sculpt_string_field(t *testing.T) {
	// Sculpt has Map(string) and Type(int) prim-tagged fields.
	// llGetPrimitiveParams([9]) exercises fieldToValue for string.
	sculpt := &simulator.Sculpt{PrimBase: &simulator.PrimBase{
		UUID:  simulator.NewUUID(),
		Owner: simulator.NullKey,
	}}
	sculpt.Map = "some-texture-uuid"

	src := `default { state_entry() {
		list r = llGetPrimitiveParams([9]);
		llOwnerSay((string)llGetListLength(r));
	} }`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, sculpt, &buf)
	sim.Drain("default")
	got := strings.TrimSpace(buf.String())
	// 1 (type) + 2 (Map string + Type int) = 3
	if got != "3" {
		t.Errorf("sculpt PRIM_TYPE list length: got %q, want %q", got, "3")
	}
}

// -- setFieldFromValue: string case via Sculpt prim ---------------------------

func TestSetPrimType_sculpt_string_field(t *testing.T) {
	sculpt := &simulator.Sculpt{PrimBase: &simulator.PrimBase{
		UUID:  simulator.NewUUID(),
		Owner: simulator.NullKey,
	}}

	src := `default { state_entry() {
		llSetPrimitiveParams([9, 7, "5748decc-f629-461c-9a36-a35a221fe21f", 1]);
		list r = llGetPrimitiveParams([9]);
		llOwnerSay(llList2String(r, 1));
	} }`
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, sculpt, &buf)
	sim.Drain("default")
	got := strings.TrimSpace(buf.String())
	if got != "5748decc-f629-461c-9a36-a35a221fe21f" {
		t.Errorf("sculpt map field: got %q, want %q", got, "5748decc-f629-461c-9a36-a35a221fe21f")
	}
}

// -- uncovered builtins -------------------------------------------------------

func TestRotationBuiltinsCoverage(t *testing.T) {
	// llRot2Axis: identity rotation -> zero vector
	got := runSimpleScript(t, `default { state_entry() {
		rotation r = <0.0, 0.0, 0.0, 1.0>;
		llOwnerSay((string)llRot2Axis(r));
	} }`)
	if !strings.Contains(got, "0.00000") {
		t.Errorf("llRot2Axis identity: got %q", got)
	}

	// llAngleBetween: same rotation -> 0
	got = runSimpleScript(t, `default { state_entry() {
		rotation r = <0.0, 0.0, 0.0, 1.0>;
		llOwnerSay((string)llAngleBetween(r, r));
	} }`)
	if got != "0.000000" {
		t.Errorf("llAngleBetween same: got %q", got)
	}

	// llAxes2Rot: identity axes -> identity-like rotation
	got = runSimpleScript(t, `default { state_entry() {
		rotation r = llAxes2Rot(<1.0,0.0,0.0>, <0.0,1.0,0.0>, <0.0,0.0,1.0>);
		llOwnerSay((string)llGetListLength([r]));
	} }`)
	if got != "1" {
		t.Errorf("llAxes2Rot: got %q", got)
	}
}

func TestLocalPosRot(t *testing.T) {
	// llGetLocalPos returns current local position (same as pos for root prim).
	got := runSimpleScript(t, `default { state_entry() {
		llOwnerSay((string)llGetLocalPos());
	} }`)
	if !strings.Contains(got, "<") {
		t.Errorf("llGetLocalPos: got %q", got)
	}

	// llGetLocalRot / llSetLocalRot
	got = runSimpleScript(t, `default { state_entry() {
		rotation r = <0.0, 0.0, 0.0, 1.0>;
		llSetLocalRot(r);
		llOwnerSay((string)llGetLocalRot());
	} }`)
	if !strings.Contains(got, "1.00000") {
		t.Errorf("llGetLocalRot: got %q", got)
	}
}

func TestRootPosRot(t *testing.T) {
	// llGetRootPosition and llGetRootRotation return the root prim's values.
	got := runSimpleScript(t, `default { state_entry() {
		llOwnerSay((string)llGetListLength([llGetRootPosition(), llGetRootRotation()]));
	} }`)
	if got != "2" {
		t.Errorf("llGetRootPosition/Rotation: got %q", got)
	}
}

func TestGenerateKey(t *testing.T) {
	// llGenerateKey produces a non-empty string.
	got := runSimpleScript(t, `default { state_entry() {
		key k = llGenerateKey();
		llOwnerSay((string)(llStringLength(k) > 0));
	} }`)
	if got != "1" {
		t.Errorf("llGenerateKey: got %q", got)
	}
}

func TestSetRot(t *testing.T) {
	// llSetRot then llGetRot
	got := runSimpleScript(t, `default { state_entry() {
		rotation r = <0.0, 0.0, 0.0, 1.0>;
		llSetRot(r);
		llOwnerSay((string)llGetListLength([llGetRot()]));
	} }`)
	if got != "1" {
		t.Errorf("llSetRot: got %q", got)
	}
}

func TestListStatisticsAndRandomize(t *testing.T) {
	// op 5 == LIST_STAT_STD_DEV; sample std dev of [1,2,3] = sqrt(2/2) = 1.0.
	got := runSimpleScript(t, `default { state_entry() {
		float s = llListStatistics(5, [1, 2, 3]);
		llOwnerSay((string)s);
	} }`)
	if got != "1.000000" {
		t.Errorf("llListStatistics: got %q", got)
	}

	// llListRandomize: just verify length is preserved
	got = runSimpleScript(t, `default { state_entry() {
		list l = [1, 2, 3];
		list r = llListRandomize(l, 1);
		llOwnerSay((string)llGetListLength(r));
	} }`)
	if got != "3" {
		t.Errorf("llListRandomize: got %q", got)
	}
}

func TestJsonBuiltins(t *testing.T) {
	// llJsonGetValue: extract a value from JSON
	got := runSimpleScript(t, `default { state_entry() {
		string j = llJsonGetValue("{}", ["key"]);
		llOwnerSay((string)llStringLength(j));
	} }`)
	// returns "" or error marker -- just verify no crash
	_ = got

	// llJsonSetValue: insert a value
	got = runSimpleScript(t, `default { state_entry() {
		string j = llJsonSetValue("{}", ["k"], "v");
		llOwnerSay((string)llStringLength(j));
	} }`)
	_ = got

	// llJsonValueType returns a string type indicator.
	got = runSimpleScript(t, `default { state_entry() {
		string t = llJsonValueType("{}", ["k"]);
		llOwnerSay((string)llStringLength(t));
	} }`)
	_ = got
}

func TestObjectDetails(t *testing.T) {
	// llGetObjectDetails returns a list; just check length > 0 for valid codes.
	got := runSimpleScript(t, `default { state_entry() {
		key k = llGetKey();
		list d = llGetObjectDetails(k, [1, 2]);
		llOwnerSay((string)llGetListLength(d));
	} }`)
	if got != "2" {
		t.Errorf("llGetObjectDetails: got %q, want 2", got)
	}
}

func TestHTTPRequest(t *testing.T) {
	// llHTTPRequest: just verify it does not crash (returns empty key in sim).
	got := runSimpleScript(t, `default { state_entry() {
		key req = llHTTPRequest("http://example.com", [], "body");
		llOwnerSay((string)llStringLength((string)req));
	} }`)
	_ = got // result varies, just checking no panic
}

func runSimpleScript(t *testing.T, src string) string {
	t.Helper()
	result := lslParse("test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			t.Logf("parse error: %s", e)
		}
		t.Fatal("parse failed")
	}
	box := simulator.DefaultObject()
	var buf bytes.Buffer
	sim := simulator.New(result.Script, box, &buf)
	sim.Drain("default")
	return strings.TrimSpace(buf.String())
}

func TestNewScriptInventoryItem(t *testing.T) {
	owner := "00000000-0000-0000-0000-000000000002"
	item := simulator.NewScriptInventoryItem("myscript.lsl", "/path/to/myscript.lsl", owner)

	if item.Name != "myscript.lsl" {
		t.Errorf("Name = %q, want %q", item.Name, "myscript.lsl")
	}
	if item.Type != simulator.InventoryScript {
		t.Errorf("Type = %d, want %d", item.Type, simulator.InventoryScript)
	}
	if item.UUID == "" || item.UUID == simulator.NullKey {
		t.Errorf("UUID should be a non-null generated UUID, got %q", item.UUID)
	}
	if item.Time == "" {
		t.Errorf("Time should not be empty")
	}
	if item.Creator != owner {
		t.Errorf("Creator = %q, want %q", item.Creator, owner)
	}
	if item.Data != "/path/to/myscript.lsl" {
		t.Errorf("Data = %q, want path", item.Data)
	}
	if item.Perms[simulator.MaskBase] != simulator.PermAll {
		t.Errorf("MASK_BASE perms = %d, want PERM_ALL", item.Perms[simulator.MaskBase])
	}
	if item.Perms[simulator.MaskOwner] != simulator.PermAll {
		t.Errorf("MASK_OWNER perms = %d, want PERM_ALL", item.Perms[simulator.MaskOwner])
	}
}
