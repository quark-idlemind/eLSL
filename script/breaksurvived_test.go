package script

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// The two *Break arms of WalkStates' sweep (optimize-elide.go) raise a panic
// nothing in this package recovers, so it comes out of Optimize's `default:`
// arm as a crash.  T15 asked two questions about them: is either reachable, and
// is a raw string the right value to raise.
//
// The answer to the first is no, and this file pins the INVARIANT that makes it
// no, rather than the arms themselves -- which cannot be reached from source and
// so cannot be tested from a case file.  The invariant is FixBreaks': after
// Translate, no *Break remains anywhere in the tree.  Everything else in the
// argument is structural (see breakSurvived), but this half is the half a
// future change can break -- a new Walk that declines to descend, a new pass
// between FixBreaks and Optimize that clones a body, a construct whose lowering
// forgets its breaks.  All three have happened to the neighbouring code.
//
// The answer to the second is no as well, and TestBreakSurvivedIsTyped pins it.

// breakInputs are programs whose $breaks reach FixBreaks by every route the
// front end has: a bare loop, a braceless body, a switch case, a switch that is
// nothing but its default, a loop nested in a case (whose break is the LOOP's,
// not the switch's), a $inline body that is spliced after FixBreaks runs, and a
// $init block, which lives in Script.Inits rather than in Globals or States.
//
// The two switch routes carry a loop of their own, because a $switch does not
// capture $break (Switch.Expand) -- one written in a case with no loop around it
// is E4040 and would never reach FixBreaks at all.  What they exercise is the
// break travelling OUT of a lowered switch to the loop outside it, which is the
// route with a construct in the middle.
var breakInputs = []struct{ name, src string }{
	{"for", `default { state_entry() { integer i; for (i = 0; i < 3; ++i) { $break; } } }`},
	{"while", `default { state_entry() { while (1) { $break; } } }`},
	{"do", `default { state_entry() { do { $break; } while (1); } }`},
	{"braceless body", `default { state_entry() { while (1) $break; } }`},
	{"switch case", `#pragma enhanced $switch $case
		check(integer x) { while (1) { $switch (x) { $case 1: llOwnerSay("a"); $break; } } }
		default { state_entry() { check(1); } }`},
	{"default-only switch", `#pragma enhanced $switch $case
		check(integer x) { while (1) { $switch (x) { $default: llOwnerSay("a"); if (x) $break; llOwnerSay("b"); } } }
		default { state_entry() { check(1); } }`},
	{"loop inside a case", `#pragma enhanced $switch $case
		check(integer x) { $switch (x) { $case 1: { integer j; for (j = 0; j < 3; ++j) { $break; } } } }
		default { state_entry() { check(1); } }`},
	{"inline body", `#pragma enhanced
		$inline g() { integer j; for (j = 0; j < 3; ++j) { $break; } }
		default { state_entry() { g(); } }`},
	{"$init block", `#pragma enhanced
		$init { integer j; for (j = 0; j < 3; ++j) { $break; } }
		default { state_entry() { llOwnerSay("a"); } }`},
}

// TestNoBreakSurvivesTranslate is the invariant the unreachability of both arms
// rests on.  It walks the tree Translate produced -- not the emitted text, which
// cannot contain a $break at all -- and counts *Break nodes.
func TestNoBreakSurvivesTranslate(t *testing.T) {
	for _, in := range breakInputs {
		t.Run(in.name, func(t *testing.T) {
			var out bytes.Buffer
			r := New(nil).Parse(&out, "break.lsl", []byte(in.src))
			if r.Fatal || r.Script == nil {
				t.Fatalf("compile failed, so the invariant was not tested: %v", r.Errors)
			}
			var left []Node
			r.Script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
				if _, ok := n.(*Break); ok {
					left = append(left, n)
				}
				return true
			})
			if len(left) != 0 {
				t.Fatalf("%d *Break node(s) survived Translate; WalkStates' sweep "+
					"panics on one, and nothing recovers it", len(left))
			}
		})
	}
}

// TestSweepBreakArmsPanicTyped drives BOTH arms directly.  Source cannot reach
// them -- that is the previous test's whole point -- so the *Break is handed to
// sweep by hand, on a real lexer, which is everything the arms touch.
//
// What is asserted is the panic VALUE: a distinguishable type carrying a
// position, not the bare string "break" these arms used to raise, which a
// recover() cannot tell from any other panic that happens to carry the same
// text.  That confusion is the one T6 was about.
func TestSweepBreakArmsPanicTyped(t *testing.T) {
	fixture := func(t *testing.T) *yyLex {
		t.Helper()
		var out bytes.Buffer
		r := New(nil).Parse(&out, "b.lsl", []byte(`default { state_entry() { llOwnerSay("a"); } }`))
		if r.Script == nil {
			t.Fatalf("fixture parse failed: %v", r.Errors)
		}
		return r.Script.lexer
	}

	for _, tc := range []struct {
		name string
		make func(*yyLex) Node // the node handed to sweep
	}{
		{"a bare *Break", func(lex *yyLex) Node {
			return &Break{yy: yySymType{lex: lex, file: "b.lsl", line: 7, column: 3}}
		}},
		{"a *Break in a *Block", func(lex *yyLex) Node {
			yy := yySymType{lex: lex, file: "b.lsl", line: 7, column: 3}
			b := &Block{yy: yy, Statements: []Statement{&Break{yy: yy}}}
			reparent(b)
			return b
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lex := fixture(t)
			n := tc.make(lex)
			raised := func() (got any) {
				defer func() { got = recover() }()
				(&walker{funcs: map[string]*Function{}, states: map[string]*State{}}).sweep(n, nil, 0)
				return nil
			}()
			if raised == nil {
				t.Fatal("sweep returned normally on a *Break; the arm no longer reports it")
			}
			if _, isString := raised.(string); isString {
				t.Fatalf("the panic value is a string (%q): an unrelated panic carrying "+
					"the same text would be indistinguishable from it", raised)
			}
			err, ok := raised.(error)
			if !ok {
				t.Fatalf("recover() = %#v, which does not implement error, so Go prints "+
					"the bare value rather than a message", raised)
			}
			var bs breakSurvived
			if !errors.As(err, &bs) {
				t.Fatalf("recover() = %#v, want a breakSurvived", raised)
			}
			for _, want := range []string{"b.lsl:7:3", "$break", "compiler bug"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("panic message %q does not mention %q", err.Error(), want)
				}
			}
		})
	}
}
