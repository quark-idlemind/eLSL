package script

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// FixBreaks' *Switch arm (optimize-labels.go) raises a panic nothing in this
// package recovers, so it comes out of Translate's `default:` arm as a crash.
// C63 part 1 asked the two questions T15 asked about panic("break"): is the arm
// reachable, and is a raw string the right value to raise.
//
// The answer to the first is no, and this file pins the INVARIANT that makes it
// no rather than the arm itself -- which cannot be reached from source, so it
// cannot be tested from a case file.  The invariant is ExpandSwitchAndSlice's:
// after Translate, no *Switch remains anywhere in the tree.  The rest of the
// argument in switchSurvived is structural, but this half is the half a future
// change can break -- a new switch MODE whose expansion returns the node, an
// early return from Expand, a lowering that rebuilds a switch.  The
// default-only shortcut in Switch.Expand is exactly such an early return, and
// has an input of its own below.
//
// The answer to the second is no as well, and TestFixBreaksSwitchArmPanicTyped
// pins it.

// switchInputs are programs whose $switch reaches ExpandSwitchAndSlice by every
// route the front end has: the three modes ($switch, $ifSwitch, $returnSwitch),
// a switch that is nothing but its default, a nested switch, a switch inside a
// loop, one whose subject has a side effect (so Expand builds the __sw__ temp),
// an $ifSwitch with a constant-true case (the one path in CheckSwitchesAndSlices
// that drops the Default and stops collecting cases), and one inside a $inline
// body, which is spliced into its call site after ExpandSwitchAndSlice has run.
//
// A switch with NO case at all is deliberately absent: the grammar's
// switch_cases requires at least one, so `$switch (x) { }` is a syntax error and
// Switch.Expand's `len(Cases) == 0 && Default == nil` arm cannot be reached.
//
// Only the "inside a loop" input writes a $break, and it has the loop the $break
// belongs to: a $switch does not capture $break (Switch.Expand), so one in a
// case with no loop around it is E4040 and the program would never get as far as
// the invariant this file is about.
var switchInputs = []struct{ name, src string }{
	{"switch", `#pragma enhanced $switch $case
		f(integer x) { $switch (x) { $case 1: llOwnerSay("a"); $case 2: llOwnerSay("b"); } }
		default { state_entry() { f(1); } }`},
	{"ifSwitch", `#pragma enhanced $ifSwitch $case
		f(integer x) { $ifSwitch { $case (x == 1): llOwnerSay("a"); $case (x == 2): llOwnerSay("b"); } }
		default { state_entry() { f(1); } }`},
	{"returnSwitch", `#pragma enhanced $returnSwitch $case
		f(integer x) { $returnSwitch (x) { $case 1: llOwnerSay("a"); $default: llOwnerSay("d"); } }
		default { state_entry() { f(1); } }`},
	{"default only", `#pragma enhanced $switch $case
		f(integer x) { $switch (x) { $default: llOwnerSay("d"); } }
		default { state_entry() { f(1); } }`},
	{"nested", `#pragma enhanced $switch $case
		f(integer x) { $switch (x) { $case 1: $switch (x + 1) { $case 2: llOwnerSay("a"); } } }
		default { state_entry() { f(1); } }`},
	{"inside a loop", `#pragma enhanced $switch $case
		f(integer x) { integer i; for (i = 0; i < 3; ++i) { $switch (i) { $case 1: $break; $default: llOwnerSay("d"); } } }
		default { state_entry() { f(1); } }`},
	{"side-effecting subject", `#pragma enhanced $switch $case
		f() { $switch (llGetUnixTime()) { $case 1: llOwnerSay("a"); $case 2: llOwnerSay("b"); } }
		default { state_entry() { f(); } }`},
	{"constant-true ifSwitch case", `#pragma enhanced $ifSwitch $case
		f(integer x) { $ifSwitch { $case (x == 1): llOwnerSay("a"); $case (1): llOwnerSay("b"); $default: llOwnerSay("d"); } }
		default { state_entry() { f(1); } }`},
	{"inline body", `#pragma enhanced $switch $case
		$inline g(integer x) { $switch (x) { $case 1: llOwnerSay("a"); $default: llOwnerSay("d"); } }
		default { state_entry() { g(1); } }`},
}

// TestNoSwitchSurvivesTranslate is the invariant the unreachability of the arm
// rests on.  It walks the tree Translate produced -- not the emitted text, which
// cannot contain a $switch at all -- and counts *Switch nodes.
func TestNoSwitchSurvivesTranslate(t *testing.T) {
	for _, in := range switchInputs {
		t.Run(in.name, func(t *testing.T) {
			var out bytes.Buffer
			r := New(nil).Parse(&out, "switch.lsl", []byte(in.src))
			if r.Fatal || r.Script == nil {
				t.Fatalf("compile failed, so the invariant was not tested: %v", r.Errors)
			}
			var left []Node
			r.Script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
				if _, ok := n.(*Switch); ok {
					left = append(left, n)
				}
				return true
			})
			if len(left) != 0 {
				t.Fatalf("%d *Switch node(s) survived Translate; FixBreaks panics "+
					"on a $break inside one, and nothing recovers it", len(left))
			}
		})
	}
}

// TestFixBreaksSwitchArmPanicTyped drives the arm directly.  Source cannot reach
// it -- that is the previous test's whole point -- so a *Switch holding a $break
// is spliced into a compiled script by hand and FixBreaks is run over it again.
//
// What is asserted is the panic VALUE: a distinguishable type carrying a
// position, not the bare string "There should be no switches" the arm used to
// raise, which a recover() cannot tell from any other panic carrying the same
// text.
func TestFixBreaksSwitchArmPanicTyped(t *testing.T) {
	var out bytes.Buffer
	r := New(nil).Parse(&out, "sw.lsl", []byte(
		`default { state_entry() { llOwnerSay("a"); } }`))
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture parse failed: %v", r.Errors)
	}
	s := r.Script

	// The state_entry body is the only block in the fixture.
	var body *Block
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if b, ok := n.(*Block); ok && body == nil {
			body = b
		}
		return true
	})
	if body == nil {
		t.Fatal("fixture has no *Block to splice into")
	}

	yy := body.yy
	yy.file, yy.line, yy.column = "sw.lsl", 7, 3
	brk := &Break{yy: yy}
	sw := &Switch{
		yy:      yy,
		Expr:    &IntConstant{yy: yy, Val: 1},
		Default: &Case{yy: yy, Statements: &StatementList{yy: yy, Statements: []Statement{brk}}},
	}
	body.Statements = append(body.Statements, sw)
	reparent(s)

	raised := func() (got any) {
		defer func() { got = recover() }()
		s.FixBreaks()
		return nil
	}()
	if raised == nil {
		t.Fatal("FixBreaks returned normally on a $break inside a *Switch; the arm " +
			"no longer reports it, so the break was silently retargeted")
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
	var ss switchSurvived
	if !errors.As(err, &ss) {
		t.Fatalf("recover() = %#v, want a switchSurvived", raised)
	}
	for _, want := range []string{"sw.lsl:7:3", "$switch", "compiler bug"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("panic message %q does not mention %q", err.Error(), want)
		}
	}
}
