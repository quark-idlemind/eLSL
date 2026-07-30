package script

import (
	"bytes"
	"strings"
	"testing"
)

// The $no_fold barrier is enforced by the ABSENCE of a case in six type
// switches, so nothing in the folding code refers to *NoFold and nothing would
// obviously break if someone added a case.  These tests exist because that
// mechanism is invisible: they pin it directly rather than through a program.
//
// If one of these fails after an apparently unrelated refactor, the refactor
// added *NoFold to a constant evaluator and every $no_fold test in the suite has
// silently become a constant-fold test.

func nofoldNode(e Expression) *NoFold {
	return &NoFold{Expr: e}
}

// TestNoFoldIsNotConstant pins the load-bearing property: a NoFold is not
// constant, even when what it wraps is.
func TestNoFoldIsNotConstant(t *testing.T) {
	five := &IntConstant{Val: 5}
	if !isConstant(five) {
		t.Fatalf("precondition failed: IntConstant should be constant")
	}
	if isConstant(nofoldNode(five)) {
		t.Errorf("isConstant($no_fold(5)) = true, want false -- the barrier is gone, " +
			"and every $no_fold test is now a constant-fold test")
	}
}

// TestNoFoldIsNotStaticallyTrueOrFalse pins isTrue/isFalse, which drive branch
// elimination.  A $no_fold condition must keep both arms of an if alive.
func TestNoFoldIsNotStaticallyTrueOrFalse(t *testing.T) {
	for _, tc := range []struct {
		name string
		e    Expression
	}{
		{"zero", &IntConstant{Val: 0}},
		{"one", &IntConstant{Val: 1}},
	} {
		nf := nofoldNode(tc.e)
		if isTrue(nf) {
			t.Errorf("isTrue($no_fold(%s)) = true, want false", tc.name)
		}
		if isFalse(nf) {
			t.Errorf("isFalse($no_fold(%s)) = false-positive, want false", tc.name)
		}
	}
}

// TestNoFoldDoesNotConstEval pins the evaluators that produce a folded value.
func TestNoFoldDoesNotConstEval(t *testing.T) {
	nf := nofoldNode(&IntConstant{Val: 7})
	if got := constEval(nf); got != nil {
		t.Errorf("constEval($no_fold(7)) = %v, want nil", got)
	}
	if got := globalEval(nf); got != nil {
		t.Errorf("globalEval($no_fold(7)) = %v, want nil", got)
	}
	if s, ok := keyOrStringConst(nofoldNode(&StringConstant{Val: "abc"})); ok {
		t.Errorf("keyOrStringConst($no_fold(\"abc\")) = (%q, true), want (_, false)", s)
	}
}

// TestNoFoldIsTypeTransparent pins the delegation that makes per-type variants
// ($no_fold_int and friends) unnecessary.
func TestNoFoldIsTypeTransparent(t *testing.T) {
	for _, tc := range []struct {
		want KeyWord
		e    Expression
	}{
		{INTEGER, &IntConstant{Val: 1}},
		{FLOAT, &FloatConstant{Val: 1.5}},
		{STRING, &StringConstant{Val: "s"}},
	} {
		if got := nofoldNode(tc.e).GetType(); got != tc.want {
			t.Errorf("$no_fold(%v).GetType() = %v, want %v", tc.e, got, tc.want)
		}
	}
}

// TestNoFoldIsSideEffectTransparent pins the other half of the contract.  A
// NoFold must NOT hide an effect: treating it as pure would let a pass hoist or
// duplicate a call that must run exactly once.
func TestNoFoldIsSideEffectTransparent(t *testing.T) {
	src := `integer g;
integer bump() { g = g + 1; return g; }
default { state_entry() { llOwnerSay((string)$no_fold(bump())); } }
`
	var out bytes.Buffer
	r := New(nil).Parse(&out, "test.lsl", []byte(src))
	if r.Script == nil {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	var nf *NoFold
	r.Script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if x, ok := n.(*NoFold); ok && nf == nil {
			nf = x
		}
		return true
	})
	if nf == nil {
		t.Skip("no NoFold survived to check -- CheckNoFold covers that case")
	}
	if !hasSideEffect(nf) {
		t.Errorf("hasSideEffect($no_fold(bump())) = false, want true -- the wrapper is " +
			"hiding an effect, which lets a pass move or duplicate the call")
	}
}

// TestCheckNoFoldFires is the guard on the guard, and it pins BOTH directions --
// the second one because getting it wrong made valid programs fail to compile.
//
//   - a barrier BYPASSED (child still in the tree, wrapper gone) must be reported;
//   - a barrier removed together with the code holding it must NOT be, because
//     dead-code elimination does that legitimately.
func TestCheckNoFoldFires(t *testing.T) {
	src := `default { state_entry() { llOwnerSay((string)($no_fold(2) + 3)); } }` + "\n"
	var out bytes.Buffer
	r := New(nil).Parse(&out, "test.lsl", []byte(src))
	if r.Script == nil {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	s := r.Script

	// The tree as it stands must satisfy its own census.
	c := s.censusNoFold()
	if !c.found {
		t.Skip("no NoFold survived optimization to check against")
	}
	s.lexer.fatal = false
	s.lexer.errors = nil
	s.CheckNoFold(c)
	if s.lexer.fatal {
		t.Errorf("CheckNoFold complained about an unchanged tree: %v", s.lexer.errors)
	}

	// BYPASS: unwrap one NoFold the way a careless pass would, leaving the child in
	// the tree.  That must be reported.
	var nf *NoFold
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if x, ok := n.(*NoFold); ok && nf == nil {
			nf = x
		}
		return true
	})
	if nf == nil {
		t.Fatalf("census found a NoFold but the walk did not")
	}
	s.lexer.fatal = false
	s.lexer.errors = nil
	Replace(nf, nf.Expr)
	s.CheckNoFold(c)
	if !s.lexer.fatal {
		t.Fatalf("CheckNoFold accepted a bypassed barrier -- the guard does not fire")
	}
	var found bool
	for _, e := range s.lexer.errors {
		if strings.Contains(e.Message, "$no_fold barrier(s) were bypassed") {
			found = true
		}
	}
	if !found {
		t.Errorf("CheckNoFold complained but not about a bypass: %v", s.lexer.errors)
	}
	s.lexer.fatal = false
	s.lexer.errors = nil
}

// TestCheckNoFoldAllowsDeadCodeRemoval is the false-positive regression.  An unused
// variable initialized from a $no_fold is deleted by dead-code elimination, taking
// the barrier with it.  A count-based check called that an internal error and
// refused to compile the program; the child-identity check must accept it.
func TestCheckNoFoldAllowsDeadCodeRemoval(t *testing.T) {
	src := `default { state_entry() { list l = $no_fold([1]); } }` + "\n"
	var out bytes.Buffer
	r := New(nil).Parse(&out, "test.lsl", []byte(src))
	for _, e := range r.Errors {
		if strings.Contains(e.Message, "$no_fold") {
			t.Errorf("compiling an unused $no_fold variable reported: %s", e.Message)
		}
	}
	if r.Script == nil {
		t.Fatalf("parse failed entirely: %v", r.Errors)
	}
}
