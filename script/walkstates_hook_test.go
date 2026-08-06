package script

import (
	"bytes"
	"testing"
)

// WalkStates takes a `fn func(Node)` and, until C63, never assigned it: the
// consumer end was written (sweep calls w.fn when it is non-nil) and the
// producer end was not, so the parameter read as a working callback and was
// dropped on the floor.  All three call sites in Optimize pass nil, so nothing
// was visibly broken -- which is exactly why nothing caught it, and why
// instrumenting the sweep needed a patched compiler twice in one batch.
//
// This test is the producer end.  It cannot ride on a case file: the callback is
// a Go-level hook with no source syntax, and a case file could only observe it
// indirectly, which is what let it go unnoticed in the first place.

// TestWalkStatesCallsHook asserts the hook fires and receives the nodes the
// sweep reached -- specifically the *Call to the live function, which is what
// makes the callback useful for the "which nodes did the sweep reach" question
// it exists to answer.
func TestWalkStatesCallsHook(t *testing.T) {
	var out bytes.Buffer
	r := New(nil).Parse(&out, "hook.lsl", []byte(
		`live() { llOwnerSay("live"); }
		 default { state_entry() { live(); } }`))
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture parse failed: %v", r.Errors)
	}

	var seen []Node
	calls := map[string]bool{}
	r.Script.WalkStates(func(n Node) {
		seen = append(seen, n)
		if c, ok := n.(*Call); ok {
			calls[c.Name] = true
		}
	})

	if len(seen) == 0 {
		t.Fatal("WalkStates never called the callback, so the fn parameter is " +
			"still being dropped")
	}
	if !calls["live"] {
		t.Errorf("the callback did not see the call to live(); it saw %d node(s) "+
			"and calls %v", len(seen), calls)
	}
}

// TestWalkStatesNilHook pins the other half: nil is still the normal argument,
// and the three call sites in Optimize pass it.  Wiring fn must not have made
// nil a crash.
func TestWalkStatesNilHook(t *testing.T) {
	var out bytes.Buffer
	r := New(nil).Parse(&out, "hook.lsl", []byte(
		`default { state_entry() { llOwnerSay("a"); } }`))
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture parse failed: %v", r.Errors)
	}
	r.Script.WalkStates(nil)
}
