package simulator_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

func runScript(t *testing.T, src string, events ...string) string {
	t.Helper()
	return runScriptOpts(t, src, nil, events...)
}

// parseRejects compiles src and returns the joined compile-error text, or ""
// if it compiled cleanly.  Used by tests that assert eLSL refuses an operation
// real SL also refuses (e.g. string ordering, list subtraction, float modulo)
// -- those simulator eval paths are unreachable through valid LSL, so the
// tests verify the rejection rather than a runtime value.
func parseRejects(t *testing.T, src string, pragmas ...string) string {
	t.Helper()
	p := script.New(nil)
	p.Pragmas = pragmas
	var buf bytes.Buffer
	result := p.Parse(&buf, "test", []byte(src))
	if !result.Fatal && result.Script != nil && !result.Script.Failed {
		return ""
	}
	var msgs []string
	for _, e := range result.Errors {
		msgs = append(msgs, e.Message)
	}
	return strings.Join(msgs, "; ")
}

func runScriptOpts(t *testing.T, src string, pragmas []string, events ...string) string {
	t.Helper()
	p := script.New(nil)
	p.Pragmas = pragmas
	result := p.Parse(os.Stdout, "test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	sim.Prim.Scripts = []*simulator.Sim{sim}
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
	// elslc optimizes llGetListLength(x) -> (x != []).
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
	if got != "1.000000" {
		t.Errorf("got %q, want %q", got, "1.000000")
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
	if got != "10.000000" {
		t.Errorf("got %q, want %q", got, "10.000000")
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
	result := lslParse("test", []byte(src))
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
		return &simulator.Box{PrimBase: &simulator.PrimBase{UUID: uuid, Name: name}}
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

func TestPassTouches(t *testing.T) {
	// Build a two-prim object: root and one child.
	root := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Root"}}
	child := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Child"}}
	obj := &simulator.Object{Prims: []simulator.Prim{root, child}}
	root.Object = obj
	child.Object = obj

	parse := func(src string) *script.Script {
		t.Helper()
		result := lslParse("test", []byte(src))
		if result.Fatal || result.Script == nil || result.Script.Failed {
			t.Fatal("parse failed")
		}
		return result.Script
	}
	run := func(scr *script.Script, prim simulator.Prim) {
		t.Helper()
		var buf bytes.Buffer
		simulator.New(scr, prim, &buf).Drain("default")
	}

	// Called from the root prim: no effect regardless of argument.
	scr := parse(`default { state_entry() { llPassTouches(PASS_ALWAYS); } }`)
	run(scr, root)
	if root.PassTouches != simulator.PassIfNotHandled {
		t.Errorf("root prim PassTouches = %d after llPassTouches, want %d (no effect from root)",
			root.PassTouches, simulator.PassIfNotHandled)
	}

	// Called from a child prim: each constant should be stored.
	tests := []struct {
		src  string
		want int
	}{
		{`default { state_entry() { llPassTouches(PASS_ALWAYS); } }`, simulator.PassAlways},
		{`default { state_entry() { llPassTouches(PASS_NEVER); } }`, simulator.PassNever},
		{`default { state_entry() { llPassTouches(PASS_IF_NOT_HANDLED); } }`, simulator.PassIfNotHandled},
	}
	for _, tc := range tests {
		child.PassTouches = simulator.PassIfNotHandled // reset
		run(parse(tc.src), child)
		if child.PassTouches != tc.want {
			t.Errorf("child prim PassTouches = %d, want %d", child.PassTouches, tc.want)
		}
	}
}

func TestDeliverTouch(t *testing.T) {
	// Build a two-prim object.  Each prim gets a script whose touch_start
	// handler records that it was called via llOwnerSay.
	const touchSrc = `default {
		state_entry() {}
		touch_start(integer n) { llOwnerSay("touched"); }
	}`
	const noTouchSrc = `default { state_entry() {} }`

	parseAndSim := func(src string, prim simulator.Prim, buf *bytes.Buffer) *simulator.Sim {
		t.Helper()
		result := lslParse("test", []byte(src))
		if result.Fatal || result.Script == nil || result.Script.Failed {
			t.Fatal("parse failed")
		}
		sim := simulator.New(result.Script, prim, buf)
		// Prime the sim: run state_entry so s.state is set and handlers are registered.
		sim.Drain("default")
		return sim
	}

	type world struct {
		root, child       *simulator.Box
		rootSim, childSim *simulator.Sim
		rootBuf, childBuf *bytes.Buffer
	}

	setup := func(rootSrc, childSrc string) world {
		root := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Root"}}
		child := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Name: "Child"}}
		obj := &simulator.Object{Prims: []simulator.Prim{root, child}}
		root.Object = obj
		child.Object = obj

		rootBuf := &bytes.Buffer{}
		childBuf := &bytes.Buffer{}

		rootSim := parseAndSim(rootSrc, root, rootBuf)
		root.Scripts = []*simulator.Sim{rootSim}

		childSim := parseAndSim(childSrc, child, childBuf)
		child.Scripts = []*simulator.Sim{childSim}

		return world{root, child, rootSim, childSim, rootBuf, childBuf}
	}

	// drain processes any events enqueued by DeliverTouch.
	drain := func(w world) {
		w.rootSim.DrainPending()
		w.childSim.DrainPending()
	}

	touched := func(buf *bytes.Buffer) bool {
		return strings.Contains(buf.String(), "touched")
	}

	// PASS_ALWAYS: event always goes to root, regardless of child handler.
	t.Run("PassAlways_childHasHandler", func(t *testing.T) {
		w := setup(touchSrc, touchSrc)
		w.child.PassTouches = simulator.PassAlways
		w.child.DeliverTouch("touch_start")
		drain(w)
		if !touched(w.rootBuf) {
			t.Error("root should have received touch_start")
		}
		if touched(w.childBuf) {
			t.Error("child should not have received touch_start")
		}
	})

	t.Run("PassAlways_childNoHandler", func(t *testing.T) {
		w := setup(touchSrc, noTouchSrc)
		w.child.PassTouches = simulator.PassAlways
		w.child.DeliverTouch("touch_start")
		drain(w)
		if !touched(w.rootBuf) {
			t.Error("root should have received touch_start")
		}
		if touched(w.childBuf) {
			t.Error("child should not have received touch_start")
		}
	})

	// PASS_NEVER: event always stays in child, regardless of child handler.
	t.Run("PassNever_childHasHandler", func(t *testing.T) {
		w := setup(touchSrc, touchSrc)
		w.child.PassTouches = simulator.PassNever
		w.child.DeliverTouch("touch_start")
		drain(w)
		if touched(w.rootBuf) {
			t.Error("root should not have received touch_start")
		}
		if !touched(w.childBuf) {
			t.Error("child should have received touch_start")
		}
	})

	t.Run("PassNever_childNoHandler", func(t *testing.T) {
		w := setup(touchSrc, noTouchSrc)
		w.child.PassTouches = simulator.PassNever
		w.child.DeliverTouch("touch_start")
		drain(w)
		if touched(w.rootBuf) {
			t.Error("root should not have received touch_start")
		}
		if touched(w.childBuf) {
			t.Error("child should not have received touch_start (no handler)")
		}
	})

	// PASS_IF_NOT_HANDLED: child handles if it has a handler, else root handles.
	t.Run("PassIfNotHandled_childHasHandler", func(t *testing.T) {
		w := setup(touchSrc, touchSrc)
		w.child.PassTouches = simulator.PassIfNotHandled
		w.child.DeliverTouch("touch_start")
		drain(w)
		if touched(w.rootBuf) {
			t.Error("root should not have received touch_start (child handles it)")
		}
		if !touched(w.childBuf) {
			t.Error("child should have received touch_start")
		}
	})

	t.Run("PassIfNotHandled_childNoHandler", func(t *testing.T) {
		w := setup(touchSrc, noTouchSrc)
		w.child.PassTouches = simulator.PassIfNotHandled
		w.child.DeliverTouch("touch_start")
		drain(w)
		if !touched(w.rootBuf) {
			t.Error("root should have received touch_start (child has no handler)")
		}
		if touched(w.childBuf) {
			t.Error("child should not have received touch_start")
		}
	})
}
