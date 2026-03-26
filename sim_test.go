package simulator_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

func runScript(t *testing.T, src string, events ...string) string {
	t.Helper()
	return runScriptOpts(t, src, nil, events...)
}

func runScriptOpts(t *testing.T, src string, pragmas []string, events ...string) string {
	t.Helper()
	result := script.Parse("test", []byte(src), pragmas, nil)
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	for _, ev := range events {
		sim.EnqueueEvent(ev)
	}
	sim.Drain("default")
	return strings.TrimSpace(buf.String())
}

func TestHello(t *testing.T) {
	src := `default { state_entry() { llOwnerSay("hello"); } }`
	got := runScript(t, src)
	if got != "hello" {
		t.Errorf("got %q, want %q", got, "hello")
	}
}

func TestArithmetic(t *testing.T) {
	src := `default { state_entry() {
		integer x = 3 + 4;
		llOwnerSay((string)x);
	} }`
	got := runScript(t, src)
	if got != "7" {
		t.Errorf("got %q, want %q", got, "7")
	}
}

func TestIfElse(t *testing.T) {
	src := `default { state_entry() {
		integer x = 5;
		if (x > 3) { llOwnerSay("big"); } else { llOwnerSay("small"); }
	} }`
	got := runScript(t, src)
	if got != "big" {
		t.Errorf("got %q, want %q", got, "big")
	}
}

func TestWhileLoop(t *testing.T) {
	src := `default { state_entry() {
		integer i = 0;
		integer s = 0;
		while (i < 5) { s += i; i++; }
		llOwnerSay((string)s);
	} }`
	got := runScript(t, src)
	if got != "10" {
		t.Errorf("got %q, want %q", got, "10")
	}
}

func TestForLoop(t *testing.T) {
	src := `default { state_entry() {
		integer s = 0;
		integer i;
		for (i = 0; i < 4; i++) { s += i; }
		llOwnerSay((string)s);
	} }`
	got := runScript(t, src)
	if got != "6" {
		t.Errorf("got %q, want %q", got, "6")
	}
}

func TestFunctionCall(t *testing.T) {
	src := `integer add(integer a, integer b) { return a + b; }
	default { state_entry() { llOwnerSay((string)add(3,4)); } }`
	got := runScript(t, src)
	if got != "7" {
		t.Errorf("got %q, want %q", got, "7")
	}
}

func TestList(t *testing.T) {
	// lslparse optimizes llGetListLength(x) -> (x != []).
	// The simulator recognizes (x != []) and returns the actual length.
	src := `default { state_entry() {
		list l = [1, 2, 3];
		integer n = llGetListLength(l);
		llOwnerSay((string)n);
	} }`
	got := runScript(t, src)
	if got != "3" {
		t.Errorf("got %q, want %q", got, "3")
	}
}

func TestStringConcat(t *testing.T) {
	src := `default { state_entry() {
		string s = "foo" + "bar";
		llOwnerSay(s);
	} }`
	got := runScript(t, src)
	if got != "foobar" {
		t.Errorf("got %q, want %q", got, "foobar")
	}
}

func TestVector(t *testing.T) {
	src := `default { state_entry() {
		vector v = <1, 2, 3>;
		llOwnerSay((string)v.x);
	} }`
	got := runScript(t, src)
	if got != "1.0" {
		t.Errorf("got %q, want %q", got, "1.0")
	}
}

func TestStateSwitch(t *testing.T) {
	src := `default {
		state_entry() { state active; }
	}
	state active {
		state_entry() { llOwnerSay("active"); }
	}`
	got := runScript(t, src)
	if got != "active" {
		t.Errorf("got %q, want %q", got, "active")
	}
}

func TestJump(t *testing.T) {
	src := `default { state_entry() {
		jump end;
		llOwnerSay("skipped");
		@end;
		llOwnerSay("done");
	} }`
	got := runScript(t, src)
	if got != "done" {
		t.Errorf("got %q, want %q", got, "done")
	}
}

func TestGlobalVar(t *testing.T) {
	src := `integer G = 42;
	default { state_entry() { llOwnerSay((string)G); } }`
	got := runScript(t, src)
	if got != "42" {
		t.Errorf("got %q, want %q", got, "42")
	}
}

func TestFieldAssign(t *testing.T) {
	src := `default { state_entry() {
		vector v = <1, 2, 3>;
		v.x = 10.0;
		llOwnerSay((string)v.x);
	} }`
	got := runScript(t, src)
	if got != "10.0" {
		t.Errorf("got %q, want %q", got, "10.0")
	}
}

func TestDoLoop(t *testing.T) {
	src := `default { state_entry() {
		integer i = 0;
		do { i++; } while (i < 3);
		llOwnerSay((string)i);
	} }`
	got := runScript(t, src)
	if got != "3" {
		t.Errorf("got %q, want %q", got, "3")
	}
}

func TestPrim(t *testing.T) {
	src := `default { state_entry() {
		llOwnerSay(llGetObjectName());
		llSetObjectName("MyPrim");
		llOwnerSay(llGetObjectName());
	} }`
	result := script.Parse("test", []byte(src), nil, nil)
	if result.Fatal {
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	p := simulator.DefaultObject()
	sim := simulator.New(result.Script, p, &buf)
	sim.Drain("default")
	got := strings.TrimSpace(buf.String())
	want := "Object\nMyPrim"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// Prim name should be mutated in place
	if p.Base().Name != "MyPrim" {
		t.Errorf("prim.Name = %q, want %q", p.Base().Name, "MyPrim")
	}
}

func TestListLengthIteration(t *testing.T) {
	// llGetListLength -> (x != []) optimization; simulator returns actual length.
	src := `default { state_entry() {
		list l = [10, 20, 30];
		integer i;
		string out;
		for (i = 0; i < llGetListLength(l); i++) {
			out = out + llList2String(l, i) + " ";
		}
		llOwnerSay(out);
	} }`
	got := runScript(t, src)
	if got != "10 20 30" {
		t.Errorf("got %q, want %q", got, "10 20 30")
	}
}

func TestListOps(t *testing.T) {
	src := `default { state_entry() {
		list l = [10, 20, 30];
		integer v = llList2Integer(l, 1);
		llOwnerSay((string)v);
	} }`
	got := runScript(t, src)
	if got != "20" {
		t.Errorf("got %q, want %q", got, "20")
	}
}

func TestFindPrim(t *testing.T) {
	// Build a small world: one single-prim object and one two-prim object.
	//
	//   objects[0]: root "Alpha"  (single prim)
	//   objects[1]: root "Beta", child "Gamma"
	makeBox := func(name, uuid string) *simulator.Box {
		return &simulator.Box{PrimBase: simulator.PrimBase{UUID: uuid, Name: name}}
	}

	alphaUUID := simulator.NewUUID()
	betaUUID := simulator.NewUUID()
	gammaUUID := simulator.NewUUID()

	alpha := makeBox("Alpha", alphaUUID)
	beta := makeBox("Beta", betaUUID)
	gamma := makeBox("Gamma", gammaUUID)

	obj1 := &simulator.Object{Prims: []simulator.Prim{alpha}}
	obj2 := &simulator.Object{Prims: []simulator.Prim{beta, gamma}}

	objects := []*simulator.Object{obj1, obj2}

	tests := []struct {
		name string
		want simulator.Prim
	}{
		// UUID lookups
		{alphaUUID, alpha},
		{betaUUID, beta},
		{gammaUUID, gamma},
		{"00000000-0000-0000-0000-000000000000", nil}, // UUID not present

		// Root-prim name lookups
		{"Alpha", alpha},
		{"Beta", beta},

		// NAME.CHILD lookups
		{"Beta.Gamma", gamma},

		// Not found
		{"Gamma", nil}, // child prim, not a root
		{"NoExist", nil},
		{"Beta.NoExist", nil},
		{"Alpha.Gamma", nil}, // Alpha has no children
	}

	for _, tc := range tests {
		got := simulator.FindPrim(tc.name, objects)
		if got != tc.want {
			t.Errorf("FindPrim(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
