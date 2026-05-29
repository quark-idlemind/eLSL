package simulator

// Internal tests (package simulator) for unexported symbols.

import (
	"bytes"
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
		{"LINK_ALL_CHILDREN", -2, []Prim{child1, child2}},
		{"LINK_ALL_OTHERS", -3, []Prim{root, child2}}, // sender is child1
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
	got := s.linkedPrims(-2) // LINK_ALL_CHILDREN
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

	s.drainChannel()

	select {
	case <-s.ch:
		t.Error("channel should be empty after drainChannel")
	default:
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
