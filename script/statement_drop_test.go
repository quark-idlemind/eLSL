package script

import (
	"bytes"
	"strings"
	"testing"
)

// The statement-dropping rules in CheckVars and Optimize1 delete a bare
// expression statement whose value nothing consumes.  Whether that is legal is
// entirely hasSideEffect's answer, so every arm that drops has to ASK.  One did
// not: CheckVars had an *LValue arm that dropped unconditionally (C76).
//
// It is not reachable from source today.  The only thing that can put a side
// effect inside an *LValue is inline expansion, which overlays the caller's
// argument on the parameter's LValue (LValue.Expr), and the inliner captures
// every side-effecting argument in a temp before it gets that far -- so in the
// shipping compiler `hasSideEffect(*LValue)` is always false where the arm
// fired.  A test written in LSL therefore cannot tell the fixed compiler from
// the broken one: the corpus and the whole suite agree byte for byte.
//
// These two tests pin the mechanism instead of a program, the way nofold_test
// does.  The first is the fact the arm ignored; the second builds the shape the
// inliner will not currently build and runs it through the real pass list.

// TestHasSideEffectThroughLValueExpr pins the fact that made the arm wrong: an
// *LValue is not automatically pure.  LValue.Walk descends into Expr, so an
// LValue carrying a side-effecting expression answers yes.
func TestHasSideEffectThroughLValueExpr(t *testing.T) {
	plain := &LValue{Name: "a", Type: INTEGER}
	if hasSideEffect(plain) {
		t.Errorf("hasSideEffect(plain LValue) = true, want false")
	}
	impure := &LValue{
		Name: "a",
		Type: INTEGER,
		Expr: &Binop{Op: '=', Left: &LValue{Name: "g", Type: INTEGER}, Right: &IntConstant{Val: 1}},
	}
	if !hasSideEffect(impure) {
		t.Errorf("hasSideEffect(LValue with a writing Expr) = false, want true -- " +
			"LValue.Walk no longer descends into Expr, and every statement-drop " +
			"rule that trusts this predicate has become unsafe for inlined arguments")
	}
}

// c76Source is a program whose `g = h;` becomes a BARE `h;` statement: the
// $warn removes g's last read after the optimize loops, the write-removal rule
// in CheckVars then replaces the assignment with its right operand, and a
// later CheckVars judges what is left.  That right operand is the *LValue the
// deleted arm used to drop without asking.
const c76Source = `#pragma enhanced
integer g;
integer h;
default {
    state_entry() {
        h = llGetUnixTime();
        g = h;
        if (h > 0) llOwnerSay("positive");
        if (g) $warn("x");
        llOwnerSay("done");
    }
}
`

// c76Compile parses c76Source, hands the *LValue on the right of `g = h` to
// mutate, and then runs the ordinary optimize pipeline over the result.
// Mutating between parse and optimize is what lets the test build a node the
// inliner would not: an LValue whose Expr carries an effect.
func c76Compile(t *testing.T, mutate func(rhs *LValue)) string {
	t.Helper()
	var out bytes.Buffer
	lex := newLexer(&out, "c76.lsl", []byte(c76Source), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("parse failed (%d): %s", code, out.String())
	}
	var rhs *LValue
	lex.script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		b, ok := n.(*Binop)
		if !ok || b.Op != '=' {
			return true
		}
		l, ok := b.Left.(*LValue)
		if !ok || l.Name != "g" {
			return true
		}
		rhs, _ = b.Right.(*LValue)
		return false
	})
	if rhs == nil {
		t.Fatal("precondition failed: no `g = <lvalue>` in the parsed tree")
	}
	if mutate != nil {
		mutate(rhs)
	}
	lex.optimize()
	return lex.script.String()
}

// TestBareLValueWithEffectIsNotDropped is the pin.  Overlaying a write on the
// LValue is exactly what inline expansion does to a parameter use, and once it
// carries an effect the statement must survive.  With the unconditional
// *LValue arm restored this fails: the write disappears from the output and
// nothing says so.
func TestBareLValueWithEffectIsNotDropped(t *testing.T) {
	// Control: unmutated, the bare `h;` is pure and IS dropped.  Without this
	// the test would pass on a compiler that had simply stopped eliding.
	if got := c76Compile(t, nil); strings.Contains(got, "\n        h;\n") {
		t.Errorf("control: a pure bare LValue statement survived; got:\n%s", got)
	}

	got := c76Compile(t, func(rhs *LValue) {
		// `g = 7` -- an assignment to the global g, which hasSideEffect
		// answers yes to, standing in for the caller's argument expression.
		rhs.Expr = &Binop{
			yy:    rhs.yy,
			Op:    '=',
			Left:  &LValue{yy: rhs.yy, Name: "g", Type: INTEGER, Source: rhs.Source},
			Right: &IntConstant{yy: rhs.yy, Val: 7},
		}
		reparent(rhs)
	})
	if !strings.Contains(got, "= 7") {
		t.Errorf("the effect overlaid on the bare LValue statement was dropped; got:\n%s", got)
	}
}
