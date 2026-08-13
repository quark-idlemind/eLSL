package script

import (
	"bytes"
	"testing"
)

// ExpandForSimple rebuilds a one-clause `for (cond)` as a `while (cond)`.  The
// *For it consumes carries two fields the *While it builds has to inherit: the
// synthesized $break target (.Label) and the synthesized $continue target
// (.ContinueLabel).  Both are the destinations of jumps already planted in the
// body, so a copy that drops them leaves the jumps naming a label that is no
// longer anywhere in the tree -- and Second Life refuses to load a script whose
// jump has no target.
//
// No compile can reach that state today.  ExpandForSimple has one call site, in
// Translate, and it is forty-five lines ahead of FixBreaks and FixContinues, the
// only two passes that ever write those fields; nothing else constructs a *For
// with a label, and a re-parse of emitted text starts from a label-free tree
// because Simplify has by then lowered the field into a real @label statement.
// That was measured as well as read: a build that panicked when ExpandForSimple
// met a non-empty field saw not one over the whole ./script suite, nor over the
// optimized and --noopt compiles of all 341 compiling corpus files.
//
// So the pass is correct because of WHERE IT IS CALLED, which is the weakest
// kind of correct -- a pass reordering, or a second call site, turns it into a
// silent miscompile with no test to say so.  The copy makes the pass correct on
// its own terms, and this test is what holds the copy in place.  It has to build
// the tree by hand, since no source can put the compiler in the state it checks;
// that is the same reason TestSweepBreakArmsPanicTyped hands its node to sweep
// directly.
func TestExpandForSimpleKeepsLoopLabels(t *testing.T) {
	// A real compile supplies the lexer, the scope and the Script the pass
	// walks; only the loop under test is synthetic.
	var out bytes.Buffer
	r := New(nil).Parse(&out, "forlabel.lsl",
		[]byte(`default { state_entry() { while (1) { llOwnerSay("a"); } } }`))
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture compile failed, so nothing was tested: %v", r.Errors)
	}
	s := r.Script

	// The `for (cond)` shape ExpandForSimple acts on: Expr1 and Expr3 nil.  A
	// three-clause for is left alone, so a test built on one would pass however
	// the pass is written.
	yy := s.yy
	body := &Block{yy: yy}
	f := &For{
		yy:            yy,
		Expr2:         &IntConstant{yy: yy, Val: 1},
		Body:          body,
		Label:         "L_00001",
		ContinueLabel: "L_00002",
	}
	holder := &Block{yy: yy, Statements: []Statement{f}}
	reparent(holder)

	// Walk() reaches the loop through the Script, so the synthetic block has to
	// hang off it.  state_entry's body is a Block; append there.
	var ev *Event
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if e, ok := n.(*Event); ok && ev == nil {
			ev = e
		}
		return true
	})
	if ev == nil {
		t.Fatal("the fixture has no event to hang the loop off")
	}
	ev.Body.Statements = append(ev.Body.Statements, holder)
	reparent(s)

	s.ExpandForSimple()

	var got *While
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if w, ok := n.(*While); ok && w.Expr != nil {
			if c, ok := w.Expr.(*IntConstant); ok && c.Val == 1 && w.Body == Node(body) {
				got = w
			}
		}
		return true
	})
	if got == nil {
		t.Fatal("ExpandForSimple did not rebuild the one-clause for as a while")
	}
	if got.Label != "L_00001" {
		t.Errorf("the $break target was lost: While.Label = %q, want %q; "+
			"every `jump L_00001` FixBreaks planted in the body now names a "+
			"label that is not in the tree, and SL will not load the script",
			got.Label, "L_00001")
	}
	if got.ContinueLabel != "L_00002" {
		t.Errorf("the $continue target was lost: While.ContinueLabel = %q, want %q",
			got.ContinueLabel, "L_00002")
	}
}
