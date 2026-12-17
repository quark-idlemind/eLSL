package simulator

// Internal tests (package simulator) for unexported symbols.

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

func parseScript(t *testing.T, src string) *script.Script {
	t.Helper()
	p := script.New(nil)
	result := p.Parse(os.Stdout, "test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	return result.Script
}

// TestPrimForLink_outOfRangeMultiPrim covers primForLink's multi-prim
// out-of-range return nil branch.
func TestPrimForLink_outOfRangeMultiPrim(t *testing.T) {
	scr := parseScript(t, `default { state_entry() {} }`)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)
	// Give the object two prims so n==2.
	s.Object.Prims = append(s.Object.Prims, s.Object.Prims[0])
	// link=5 > n=2 -> hits "if link < 1 || link > n { return nil }" branch
	if got := s.primForLink(5); got != nil {
		t.Errorf("primForLink oob: expected nil, got %v", got)
	}
}

// TestEnqueueEvent_stopped covers the EnqueueEvent early return when stopped.
func TestEnqueueEvent_stopped(t *testing.T) {
	scr := parseScript(t, `default { state_entry() {} }`)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)
	// Mark the sim as stopped
	s.enqueueStop()
	// Drain the stop event so the channel is empty
	<-s.ch
	// Now EnqueueEvent should return early (stopped == true)
	s.EnqueueEvent("state_entry")
	// Channel should still be empty
	select {
	case <-s.ch:
		t.Error("EnqueueEvent: expected no event enqueued after stop")
	default:
	}
}

// TestEnqueueEvent_channelFull covers the select default branch when the
// channel is already at capacity (64 events).
func TestEnqueueEvent_channelFull(t *testing.T) {
	scr := parseScript(t, `default { state_entry() {} }`)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)
	// Fill the channel to capacity (64)
	for i := 0; i < 64; i++ {
		s.ch <- Event{Name: "noop"}
	}
	// This enqueue should hit the default (drop) branch
	s.EnqueueEvent("state_entry")
	// Drain to avoid leaking goroutines
	for i := 0; i < 64; i++ {
		<-s.ch
	}
}

// TestDrainPending_stopEvent covers the stopEvent case in DrainPending.
// enqueueStop() sends a stopEvent to the channel; DrainPending receives it
// and returns early via the stopEvent case.
func TestDrainPending_stopEvent(t *testing.T) {
	scr := parseScript(t, `default { state_entry() { llOwnerSay("hi"); } }`)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)
	// Put a stop event in the channel
	s.enqueueStop()
	// DrainPending should consume the stopEvent and return (stopEvent case)
	s.DrainPending()
	// No output expected -- state was never set, stop event just exits
	if buf.Len() != 0 {
		t.Errorf("DrainPending stopEvent: unexpected output %q", buf.String())
	}
}

// TestArgHelpers_outOfBounds covers the i >= len(args) early-return branches
// in iarg, farg, sarg, larg, varg, and rarg.
func TestArgHelpers_outOfBounds(t *testing.T) {
	empty := []Value{}

	if got := iarg(empty, 0); got != 0 {
		t.Errorf("iarg oob: got %v", got)
	}
	if got := farg(empty, 0); got != 0 {
		t.Errorf("farg oob: got %v", got)
	}
	if got := sarg(empty, 0); got != "" {
		t.Errorf("sarg oob: got %v", got)
	}
	if got := larg(empty, 0); got != nil {
		t.Errorf("larg oob: got %v", got)
	}
	if got := varg(empty, 0); got != ([3]float64{}) {
		t.Errorf("varg oob: got %v", got)
	}
	if got := rarg(empty, 0); got != ([4]float64{0, 0, 0, 1}) {
		t.Errorf("rarg oob: got %v", got)
	}
}

// -- primLinkNum --------------------------------------------------------------

func TestPrimLinkNum(t *testing.T) {
	makeBox := func(name string) *Box {
		return &Box{PrimBase: PrimBase{UUID: NewUUID(), Name: name}}
	}

	// Single-prim object -> link number 0.
	single := makeBox("Solo")
	obj1 := &Object{Prims: []Prim{single}}
	if got := primLinkNum(&single.PrimBase, obj1); got != 0 {
		t.Errorf("single-prim: got %d, want 0", got)
	}

	// Multi-prim object: root=1, child=2.
	root := makeBox("Root")
	child := makeBox("Child")
	obj2 := &Object{Prims: []Prim{root, child}}
	if got := primLinkNum(&root.PrimBase, obj2); got != 1 {
		t.Errorf("root: got %d, want 1", got)
	}
	if got := primLinkNum(&child.PrimBase, obj2); got != 2 {
		t.Errorf("child: got %d, want 2", got)
	}

	// nil object -> 0.
	orphan := makeBox("Orphan")
	if got := primLinkNum(&orphan.PrimBase, nil); got != 0 {
		t.Errorf("nil obj: got %d, want 0", got)
	}

	// Prim not found in object -> 0.
	stranger := makeBox("Stranger")
	if got := primLinkNum(&stranger.PrimBase, obj2); got != 0 {
		t.Errorf("not-in-obj: got %d, want 0", got)
	}
}

// -- linkedPrims --------------------------------------------------------------

// buildThreePrimSim returns a Sim attached to child1 inside a 3-prim object
// (root, child1, child2).
func buildThreePrimSim(t *testing.T) (s *Sim, root, child1, child2 *Box) {
	t.Helper()
	makeBox := func(name string) *Box {
		return &Box{PrimBase: PrimBase{UUID: NewUUID(), Name: name}}
	}
	root = makeBox("Root")
	child1 = makeBox("Child1")
	child2 = makeBox("Child2")
	obj := &Object{Prims: []Prim{root, child1, child2}}
	root.Object = obj
	child1.Object = obj
	child2.Object = obj

	scr := parseScript(t, `default { state_entry() {} }`)
	var buf bytes.Buffer
	s = New(scr, child1, &buf)
	return s, root, child1, child2
}

func TestLinkedPrims(t *testing.T) {
	s, root, child1, child2 := buildThreePrimSim(t)

	tests := []struct {
		name    string
		linknum int32
		want    []Prim
	}{
		{"LINK_SET", -1, []Prim{root, child1, child2}},
		{"LINK_ALL_OTHERS", -2, []Prim{root, child2}}, // sender is child1
		{"LINK_ALL_CHILDREN", -3, []Prim{child1, child2}},
		{"LINK_THIS", -4, []Prim{child1}},
		{"link 1 (root)", 1, []Prim{root}},
		{"link 2 (child1)", 2, []Prim{child1}},
		{"link 3 (child2)", 3, []Prim{child2}},
		{"invalid link", 99, nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := s.linkedPrims(tc.linknum)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d prims, want %d", len(got), len(tc.want))
			}
			for i, p := range got {
				if p != tc.want[i] {
					t.Errorf("[%d]: got %v, want %v", i, p, tc.want[i])
				}
			}
		})
	}
}

func TestLinkedPrims_singlePrimAllChildren(t *testing.T) {
	// LINK_ALL_CHILDREN on a single-prim object should return nil.
	scr := parseScript(t, `default { state_entry() {} }`)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)
	// s.Object has exactly one prim (created by New via DefaultObject).
	got := s.linkedPrims(-3) // LINK_ALL_CHILDREN
	if len(got) != 0 {
		t.Errorf("single-prim LINK_ALL_CHILDREN: got %d prims, want 0", len(got))
	}
}

func TestLinkedPrims_nilObject(t *testing.T) {
	scr := parseScript(t, `default { state_entry() {} }`)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)
	s.Object = nil
	if got := s.linkedPrims(-1); got != nil {
		t.Errorf("nil object: expected nil, got %v", got)
	}
}

// -- drainChannel / switchState -----------------------------------------------

func TestDrainChannel(t *testing.T) {
	scr := parseScript(t, `default { state_entry() {} }`)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)

	s.EnqueueEvent("touch_start", IntVal(1))
	s.EnqueueEvent("touch_end", IntVal(1))
	s.EnqueueEvent("listen", IntVal(0), StringVal(""), KeyVal(""), StringVal("hi"))

	s.queueMu.Lock()
	s.drainChannel()
	s.queueMu.Unlock()

	select {
	case <-s.ch:
		t.Error("channel should be empty after drainChannel")
	default:
	}
}

// A stop is not an event a state change may discard: a script stopped while
// its handler runs on into `state` still stops (found by D81's take tests).
func TestDrainChannelKeepsStop(t *testing.T) {
	scr := parseScript(t, `default { state_entry() {} }`)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)
	s.EnqueueEvent("touch_start", IntVal(1))
	s.Stop()
	s.queueMu.Lock()
	s.drainChannel()
	s.queueMu.Unlock()
	select {
	case m := <-s.ch:
		if _, ok := m.(stopEvent); !ok {
			t.Errorf("drainChannel left %v", m)
		}
	default:
		t.Error("drainChannel discarded the stop")
	}
}

// TestStateSwitchDiscardsEvents verifies that events queued before a state
// change are discarded and not delivered in the new state.
func TestStateSwitchDiscardsEvents(t *testing.T) {
	src := `
	default {
		state_entry() { state active; }
	}
	state active {
		state_entry() { llOwnerSay("active"); }
		touch_start(integer n) { llOwnerSay("touched"); }
	}`
	scr := parseScript(t, src)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)

	// Load the channel manually: state_entry first so the state change fires,
	// then touch_start events that should be discarded by the state change.
	s.state = "default"
	s.EnqueueEvent("state_entry")
	s.EnqueueEvent("touch_start", IntVal(1))
	s.EnqueueEvent("touch_start", IntVal(1))
	s.DrainPending()

	got := buf.String()
	if !strings.Contains(got, "active") {
		t.Errorf("state_entry in active state should run; output: %q", got)
	}
	if strings.Contains(got, "touched") {
		t.Errorf("touch_start should have been discarded on state change; output: %q", got)
	}
}

// TestDispatch_nilEvents covers dispatch's st.Events == nil branch.
// We parse a valid script, then manually clear the Events field of a state,
// and dispatch an event into it.
func TestDispatch_nilEvents(t *testing.T) {
	src := `default { state_entry() { llOwnerSay("hi"); } }`
	scr := parseScript(t, src)
	var buf bytes.Buffer
	s := New(scr, nil, &buf)
	// Null out the Events on the "default" state so dispatch hits Events==nil.
	s.states["default"].Events = nil
	s.state = "default"
	s.dispatch(Event{Name: "state_entry"})
	// No output; dispatch returns early because Events == nil
	if buf.Len() != 0 {
		t.Errorf("dispatch nilEvents: unexpected output %q", buf.String())
	}
}

// TestJsonList2Json / TestJsonJson2List assert the exact behavior captured from
// live Second Life (sl_bench/verify-json-*.lsl, 2026-06-15).

func TestJsonList2Json(t *testing.T) {
	cases := []struct {
		typ  string
		vals []Value
		want string
	}{
		{jsonArray, []Value{IntVal(0), FloatVal(3.14), StringVal("[1,2,3]"), StringVal("{}")}, "[0,3.140000,[1,2,3],{}]"},
		{jsonObject, []Value{StringVal("pi"), FloatVal(3.14), StringVal("set"), StringVal("[1,2,3]"), StringVal("status"), StringVal("ok")}, `{"pi":3.140000,"set":[1,2,3],"status":"ok"}`},
		{jsonArray, []Value{StringVal("bacon"), StringVal("true"), StringVal("false"), StringVal("null")}, `["bacon",true,false,null]`},
		{jsonArray, []Value{StringVal(`"bacon"`), StringVal(`"true"`)}, `["bacon","true"]`},
		{jsonArray, []Value{StringVal("123"), StringVal("3.14")}, `["123","3.14"]`}, // string numbers stay quoted
		{jsonArray, []Value{StringVal(" x "), StringVal("  y")}, `["x","y"]`},       // whitespace trimmed
		{jsonObject, []Value{StringVal("a"), StringVal("b"), StringVal("c")}, jsonInvalid},
		{"bogus", []Value{IntVal(1), IntVal(2)}, jsonInvalid},
		{jsonArray, []Value{IntVal(-5), FloatVal(-2.5)}, "[-5,-2.500000]"},
		{jsonArray, []Value{VectorVal(1, 2, 3)}, `["<1.000000, 2.000000, 3.000000>"]`},
		{jsonArray, []Value{StringVal(jsonTrue), StringVal(jsonNull)}, "[true,null]"},
		{jsonArray, []Value{StringVal(`{"a":1}`)}, `[{"a":1}]`},
	}
	for i, c := range cases {
		if got := jsonList2Json(c.typ, c.vals); got != c.want {
			t.Errorf("case %d: jsonList2Json = %q, want %q", i, got, c.want)
		}
	}
}

// TestJsonClusterFixes locks in D7 (slash escape), D4 (llJsonSetValue recursive
// key sort), and D8 (float32-exact JSON numbers).  All verified live 2026-06-20
// (explore/exp-json-verify.lsl).
func TestJsonClusterFixes(t *testing.T) {
	// D7: forward slash escaped as \/
	if got := jsonList2Json(jsonObject, []Value{StringVal("k"), StringVal("a/b")}); got != `{"k":"a\/b"}` {
		t.Errorf("D7 slash: got %q", got)
	}

	// D4: llJsonSetValue sorts ALL object keys (recursive), case-sensitive ASCII;
	// build (llList2Json) and get (llJsonGetValue) PRESERVE order.
	key := func(k string) []Value { return []Value{StringVal(k)} }
	// recursive: setting z.c re-sorts the inner object AND the outer object.
	if got := jsonSetValue(`{"z":{"b":1,"a":2},"y":3}`, []Value{StringVal("z"), StringVal("c")}, "4"); got != `{"y":3,"z":{"a":2,"b":1,"c":4}}` {
		t.Errorf("D4 recursive sort: got %q", got)
	}
	// case-sensitive ASCII ascending: A,B,a,b,c
	if got := jsonSetValue(`{"b":1,"A":2,"a":3,"B":4}`, key("c"), "5"); got != `{"A":2,"B":4,"a":3,"b":1,"c":5}` {
		t.Errorf("D4 case sort: got %q", got)
	}
	// build preserves order (no sort)
	if got := jsonList2Json(jsonObject, []Value{StringVal("i"), IntVal(1), StringVal("a"), IntVal(2)}); got != `{"i":1,"a":2}` {
		t.Errorf("D4 build preserves order: got %q", got)
	}
	// get preserves order (no sort)
	if got := jsonGetValue(`{"z":{"b":1,"a":2},"y":3}`, key("z")); got != `{"b":1,"a":2}` {
		t.Errorf("D4 get preserves order: got %q", got)
	}

	// D8: JSON numbers are float32-exact %.6f (NOT the 7-sig-fig (string) cast),
	// and keep the sign of -0.0 and a tiny negative.
	d8 := []struct {
		f    float64
		want string
	}{
		{1.0e20, "100000002004087734272.000000"},
		{16777216.0, "16777216.000000"}, // not the G7 "16777220"
		{0.1, "0.100000"},
		{2.5, "2.500000"},
		{math.Copysign(0, -1), "-0.000000"}, // -0.0 keeps sign
		{-1e-7, "-0.000000"},                // tiny negative keeps sign (glibc-like)
	}
	for _, c := range d8 {
		if got := jsonFloatString(c.f); got != c.want {
			t.Errorf("D8 jsonFloatString(%v) = %q, want %q", c.f, got, c.want)
		}
	}
}

func TestJsonJson2List(t *testing.T) {
	// describe renders a list as "kind:value" tokens; the JSON_TRUE/FALSE/NULL
	// constants become readable markers.
	describe := func(vs []Value) string {
		parts := make([]string, len(vs))
		for i, v := range vs {
			s := v.String()
			switch s {
			case jsonTrue:
				s = "<TRUE>"
			case jsonFalse:
				s = "<FALSE>"
			case jsonNull:
				s = "<NULL>"
			}
			kind := map[Kind]string{KInt: "int", KFloat: "flt", KString: "str", KKey: "key", KVector: "vec"}[v.kind]
			parts[i] = kind + ":" + s
		}
		return strings.Join(parts, " | ")
	}
	cases := []struct{ src, want string }{
		{"[0, 3.14, [1,2,3], {}]", "int:0 | flt:3.140000 | str:[1,2,3] | str:{}"},
		{`{"pi":3.14,"set":[1,2,3],"status":"ok"}`, "str:pi | flt:3.140000 | str:set | str:[1,2,3] | str:status | str:ok"},
		{`"justastring"`, "str:justastring"},
		{"42", "int:42"},
		{"[true,false,null]", "str:<TRUE> | str:<FALSE> | str:<NULL>"},
		{"[1, 2.5, -3, 100]", "int:1 | flt:2.500000 | int:-3 | int:100"},
		{"[]", ""},
		{"not json", "str:not json"},
		{"[1e2, 1.5e-3]", "flt:100.000000 | flt:0.001500"},
	}
	for _, c := range cases {
		if got := describe(jsonJson2List(c.src)); got != c.want {
			t.Errorf("jsonJson2List(%q) = %q, want %q", c.src, got, c.want)
		}
	}
}

// TestPrimsForLink checks the multi-prim link selectors for a script in child1
// of a 3-prim object (root, child1, child2).
func TestPrimsForLink(t *testing.T) {
	s, root, child1, child2 := buildThreePrimSim(t)
	names := func(ps []Prim) string {
		out := make([]string, len(ps))
		for i, p := range ps {
			out[i] = p.Base().Name
		}
		return strings.Join(out, ",")
	}
	cases := []struct {
		link int32
		want string
	}{
		{LINK_SET, "Root,Child1,Child2"},
		{LINK_ALL_OTHERS, "Root,Child2"},
		{LINK_ALL_CHILDREN, "Child1,Child2"},
		{LINK_THIS, "Child1"},
		{LINK_ROOT, "Root"},
		{2, "Child1"},
		{3, "Child2"},
		{5, ""}, // out of range
	}
	for _, c := range cases {
		if got := names(s.primsForLink(c.link)); got != c.want {
			t.Errorf("primsForLink(%d) = %q, want %q", c.link, got, c.want)
		}
	}
	_ = root
	_ = child1
	_ = child2
}
