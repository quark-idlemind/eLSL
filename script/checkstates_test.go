package script

import (
	"bytes"
	"strings"
	"testing"
)

// TestUndefinedStateWithoutAnyState is T31's repro.  `f() { state two; }` names
// a state that does not exist, and CheckStates used to return early on
// `s.States == nil` and say nothing about it -- so whether E1025 was reported
// depended on whether the file happened to also declare a `default` state.  A
// library consumer got a clean Result and a populated Script for a program SL
// will not load.
func TestUndefinedStateWithoutAnyState(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"no states at all", `f() { state two; }`},
		{"no states, no-optimize", "#pragma no-optimize\nf() { state two; }"},
		// The control: with a default state present this always worked, and it
		// is the asymmetry that made the case above a defect rather than a
		// policy.
		{"with a default state", `f() { state two; }
			default { state_entry() { f(); } }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			r := New(nil).Parse(&out, "st.lsl", []byte(tc.src))
			if !r.Fatal {
				t.Fatalf("Result came back clean for a script that changes to an "+
					"undefined state; errors: %v", r.Errors)
			}
			found := false
			for _, e := range r.Errors {
				if e.Code == E1025 {
					found = true
				}
			}
			if !found {
				t.Errorf("no E1025 among %v", r.Errors)
			}
		})
	}
}

// TestStateLessFragmentStillParses is the other half.  386 of this suite's own
// INPUT blocks are state-less fragments, and `script/` has no basis for refusing
// one: it cannot tell a whole script from an include file.  Removing the early
// return must not have turned "no states" into an error of its own.
func TestStateLessFragmentStillParses(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"globals and functions", "integer g = 1;\nadd() { g = g + 1; }"},
		{"comment only", "// nothing here\n"},
		{"empty", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			r := New(nil).Parse(&out, "frag.lsl", []byte(tc.src))
			if r.Fatal {
				t.Errorf("a state-less fragment was refused by the library: %v", r.Errors)
			}
		})
	}
}

// TestRequireStatesIsTheCallersToSay drives the other half of T31, which is
// T33: "an LSL script must have at least a default state" is a claim about the
// file being a whole SCRIPT, and the source cannot answer it -- a header, an
// include file and 386 of this suite's own INPUT blocks all declare no state and
// all are perfectly good.  Only whoever supplied the input knows, so the
// question is asked by LSLParse.RequireStates and the answer is E3038.
//
// Until it existed the claim could only be made by cmd/elslc's driver, where a
// library consumer could not hear it at all: Parse handed back a clean Result
// and a Script that renders as the empty string.  So both directions are pinned
// here, on both pipeline paths -- CheckStates runs once at the end of Optimize
// and once in Translate's no-optimize branch, and a check wired into only one of
// them is a check --noopt does not have.
func TestRequireStatesIsTheCallersToSay(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"globals and functions", "integer g = 1;\nadd() { g = g + 1; }"},
		{"comment only", "// nothing here\n"},
		{"empty", ""},
		{"no-optimize", "#pragma no-optimize\ninteger g = 1;\nadd() { g = g + 1; }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			p := New(nil)
			p.RequireStates = true
			r := p.Parse(&out, "frag.lsl", []byte(tc.src))
			if !r.Fatal {
				t.Fatalf("RequireStates: a state-less source came back clean; "+
					"errors: %v", r.Errors)
			}
			found := false
			for _, e := range r.Errors {
				if e.Code == E3038 {
					found = true
				}
			}
			if !found {
				t.Errorf("RequireStates: no E3038 among %v", r.Errors)
			}

			// And with it unset -- the default every other consumer of this
			// package gets -- the same source is a fragment and is silent.
			out.Reset()
			if r := New(nil).Parse(&out, "frag.lsl", []byte(tc.src)); r.Fatal || len(r.Errors) > 0 {
				t.Errorf("without RequireStates a fragment was refused: %v", r.Errors)
			}
		})
	}

	// The control: a whole script satisfies the requirement, so setting the
	// flag must not disturb a compile that has states.
	t.Run("whole script", func(t *testing.T) {
		var out bytes.Buffer
		p := New(nil)
		p.RequireStates = true
		r := p.Parse(&out, "s.lsl", []byte(`default { state_entry() { llOwnerSay("hi"); } }`))
		if r.Fatal || len(r.Errors) > 0 {
			t.Errorf("RequireStates refused a script that has a default state: %v", r.Errors)
		}
	})
}

// TestCheckStatesUnshieldedIsInternal drives E4041.  Source cannot reach it:
// ShieldStateChanges runs immediately before CheckStates on both paths and wraps
// every unshielded state change in a function, and an instrumented build saw
// zero firings over the whole suite and the corpus.  So the wrapper is removed
// by hand here, which is the only remaining way in, and what is asserted is that
// the arm is still there and now describes a COMPILER fault rather than telling
// the author to do something the compiler already did for them.
func TestCheckStatesUnshieldedIsInternal(t *testing.T) {
	var out bytes.Buffer
	r := New(nil).Parse(&out, "sh.lsl", []byte(
		`f() { state two; }
		 default { state_entry() { f(); } }
		 state two { state_entry() { llOwnerSay("two"); } }`))
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture parse failed: %v", r.Errors)
	}
	s := r.Script

	// Find the `if (1) { state two; }` ShieldStateChanges built and splice the
	// state change back out of it.
	var wrapper *If
	var sw *SwitchState
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		iff, ok := n.(*If)
		if !ok || iff.Else != nil {
			return true
		}
		b, ok := iff.Body.(*Block)
		if !ok || len(b.Statements) != 1 {
			return true
		}
		if t, ok := b.Statements[0].(*SwitchState); ok && wrapper == nil {
			wrapper, sw = iff, t
		}
		return true
	})
	if wrapper == nil {
		t.Fatal("ShieldStateChanges did not wrap the state change, so there is " +
			"nothing to unshield; the fixture no longer sets up the test")
	}
	if !Replace(wrapper, sw) {
		t.Fatal("could not unshield the state change")
	}
	reparent(s)

	before := len(s.lexer.errors)
	s.lexer.bailGuard++ // CheckStates bails through panic(bail) when it reports
	func() {
		defer func() { _ = recover() }()
		s.CheckStates()
	}()
	s.lexer.bailGuard--

	var got *Error
	for i := before; i < len(s.lexer.errors); i++ {
		if s.lexer.errors[i].Code == E4041 {
			got = &s.lexer.errors[i]
		}
	}
	if got == nil {
		t.Fatalf("CheckStates said nothing about an unshielded state change in a "+
			"function; SL refuses that script.  Errors: %v", s.lexer.errors[before:])
	}
	// The category is the point of the change: this can only be reached by a
	// compiler fault, so it must not read as advice to the author.
	for _, want := range []string{"internal error", "ShieldStateChanges", "compiler bug"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("message %q does not mention %q", got.Message, want)
		}
	}
	if strings.Contains(got.Message, "$inline") {
		t.Errorf("message %q still names a remedy for the author; no author can "+
			"reach this arm", got.Message)
	}
}
