package script

import (
	"io"
	"testing"
)

// P1/U6: `StringConstant.Binop` used to carry a second arm that did not
// evaluate -- it REWROTE ITS OPERAND IN PLACE.  Given `"a"` and a right operand
// that was a bare `*Binop{'+', "b", x}` it did
//
//	es := constEval(bo.Left).(*StringConstant)
//	es.Val = s.Val + es.Val   // write THROUGH a node constEval handed back
//	bo.Left = es              // re-parent by field assignment, no Replace
//	return bo                 // and hand the operand back as the result
//
// inside a method named for evaluation, whose other two arms return fresh
// nodes.  Plan section 3.8 argued it was unreachable; U4's DONE block argued
// that storing an expression in a `$const` had made it reachable.  It was
// MEASURED, and section 3.8 is right: see TestStringPlusNeverSeesABareBinop for
// the structural half and the U6 report for the instrumented half (a probe at
// each of the four gates, over `go test ./script/...` and all 341 corpus files
// in both modes: 6224 entries reached the `op == '+'` gate, none reached the
// `*Binop` gate).  It was deleted rather than ported.
//
// These tests are the standing guard on the deletion.  The invariant they
// protect is not the fold -- there was none, the shape emits unchanged with the
// optimizer on -- it is "one node, one parent" (Documentation/OptimizerSafety.md,
// and `dupForSlot` in types_util.go for what breaks).  Since U3 and U4 a
// `$const` stores the expression the author wrote and `constEval` returns the
// tree's own node when it is already constant, so an in-place write here would
// land in a `$const`'s stored value and be seen by every other use of that
// const.

// TestStringConstantBinopDoesNotMutateItsOperand hands the method exactly the
// shape the deleted arm matched, which is the only way to reach it -- no source
// text can present it (see TestStringPlusNeverSeesABareBinop).  Two things are
// asserted: the fold declines (so binop()'s deferred fallback builds the
// unfolded `*Binop`, which is what makes the deletion behaviour-preserving by
// construction), and NOTHING in the operand moved.
//
// This is the non-vacuous row.  Measured with the old arm restored: it fails on
// the first two assertions -- `Binop` returns `"ab" + x` rather than nil, and
// lit.Val is rewritten to "ab".  The `rhs.Left` assertion passes even then, and
// that is the finding rather than a weak check: `bo.Left = es` was a
// SELF-assignment, because `constEval(bo.Left)` had handed back the tree's own
// node.  The damage was never a re-parent, it was always the write through a
// node somebody else owns.
func TestStringConstantBinopDoesNotMutateItsOperand(t *testing.T) {
	lit := &StringConstant{Val: "b"}
	rhs := &Binop{
		Op:    '+',
		Left:  lit,
		Right: &LValue{Type: STRING, Name: "x"},
	}
	s := &StringConstant{Val: "a"}

	if got := s.Binop('+', rhs); got != nil {
		t.Errorf(`("a").Binop('+', Binop{'+', "b", x}) = %v (%T), want nil`, got, got)
	}
	if lit.Val != "b" {
		t.Errorf("the operand's literal was rewritten in place to %q, want %q", lit.Val, "b")
	}
	if rhs.Left != Expression(lit) {
		t.Errorf("the operand's Left was reassigned to %T, want the node it arrived with", rhs.Left)
	}
	if s.Val != "a" {
		t.Errorf("the receiver was mutated to %q, want %q", s.Val, "a")
	}
}

// TestStringConstantBinopStillEvaluates is the control for the test above: the
// two arms the method is named for must be untouched by the deletion, and they
// must keep returning FRESH nodes rather than either operand.  Passes in both
// worlds -- the old arm sat before these and could not affect them.
func TestStringConstantBinopStillEvaluates(t *testing.T) {
	a := &StringConstant{Val: "a"}
	b := &StringConstant{Val: "b"}

	sum, ok := a.Binop('+', b).(*StringConstant)
	if !ok {
		t.Fatalf(`("a").Binop('+', "b") did not yield a *StringConstant`)
	}
	if sum.Val != "ab" {
		t.Errorf("concatenation gave %q, want %q", sum.Val, "ab")
	}
	if sum == a || sum == b {
		t.Error("concatenation returned an operand instead of a fresh node")
	}
	if a.Val != "a" || b.Val != "b" {
		t.Errorf("concatenation mutated an operand: %q, %q", a.Val, b.Val)
	}

	// The EQ arm and its decodeLSLString comparison: the two operands hold
	// SOURCE spellings, so they are compared by what SL reads them as.  A `\n`
	// escape and a raw newline are the same string; a `\t` escape is FOUR
	// SPACES to SL and a raw tab is one byte, so those two are NOT
	// (reference_lsl_tab_is_four_spaces).
	for _, row := range []struct {
		l, r string
		want int32
	}{
		{"a", "a", 1},
		{"a", "b", 0},
		{`a\nb`, "a\nb", 1},
		{`\t`, "    ", 1},
		{`\t`, "\t", 0},
	} {
		got, ok := (&StringConstant{Val: row.l}).Binop(EQ, &StringConstant{Val: row.r}).(*IntConstant)
		if !ok {
			t.Fatalf("%q EQ %q did not yield an *IntConstant", row.l, row.r)
		}
		if got.Val != row.want {
			t.Errorf("%q EQ %q = %d, want %d", row.l, row.r, got.Val, row.want)
		}
	}

	// Anything that is not a string constant declines, in every operator.
	for _, op := range []KeyWord{'+', EQ, NEQ, '<', '*'} {
		if got := a.Binop(op, &LValue{Type: STRING, Name: "x"}); got != nil {
			t.Errorf("op %v against an lvalue returned %T, want nil", op, got)
		}
	}
}

// TestStringPlusNeverSeesABareBinop is the structural half of the
// unreachability argument, and the reason the deletion is safe rather than
// merely unmeasured.
//
// `StringConstant.Binop` has one caller, `binop()` (types_util.go), which
// reaches it only when asked to fold.  Three sites ask:
//
//   - `doBinop`, from the 19 `a OP b` grammar productions.  Only one of them
//     passes '+'.  '+' is %left and NO production in grammar.y builds a
//     `*Binop` with Op '+' by hand -- all 21 hand-built ones are '=', a
//     compound assignment, or '.' -- so the right operand of a source-level
//     `+` is a `*Binop{'+'}` only if the author parenthesised it, and the paren
//     production wraps it in a `*CompoundExpression` (P1/U2 widened that
//     wrapping; it never narrowed it).
//   - `constEval` and `mathBinop`, both of which gate on `isConstant(right)`,
//     and `isConstant` has no `*Binop` arm.
//   - `globalEval`, which no production calls (P1/U5).
//
// This test pins the first bullet, which is the one a grammar change could
// break: for every way to write a string `+` whose right-hand side contains
// another `+`, the parsed right operand is not a bare `*Binop`.  It walks the
// PARSE tree -- `LSLParse.Parse` runs optimize() before returning (U2) -- so it
// reads what `doBinop` was handed.
//
// It passes in both worlds, deliberately: it is the control that says the
// deleted arm was dead rather than that the deletion changed something.
func TestStringPlusNeverSeesABareBinop(t *testing.T) {
	src := `string g = "a" + ("b" + "c");
default { touch_start(integer n) {
    string x = llDetectedName(0);
    string a = "a" + ("b" + x);
    string b = "a" + ("b" + "c" + x);
    string c = "a" + (x + "b");
    string d = "a" + "b" + x;
    string e = ("a" + "b") + x;
    string f = "a" + ((x + "b"));
    string h = "a" + x + "b" + x;
    string i = "a" + (string)(1 + 2) + x;
    llOwnerSay(g + a + b + c + d + e + f + h + i);
} }
`
	lex := newLexer(io.Discard, "binopnomutate.lsl", []byte(src), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}

	// Enumerate, do not sample (P1/U1.7): every '+' Binop in the tree, not the
	// ones a hand-written list of declarations would have picked out.
	seen := 0
	lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		t2, ok := n.(*Binop)
		if !ok || t2.Op != '+' {
			return true
		}
		seen++
		if _, bad := t2.Right.(*Binop); bad {
			t.Errorf("a source-level `+` has a bare *Binop right operand (left %s, right %s); "+
				"the shape U6 deleted is reachable again and the deletion needs revisiting",
				shape(t2.Left), shape(t2.Right))
		}
		return true
	})
	if seen < 15 {
		t.Errorf("only %d '+' nodes walked; the fixture is not exercising the productions", seen)
	}
}

// TestStringPlusThroughAConstNeverSeesABareBinop closes U4's route by name.
// Since U4, `$const S = "a" + "b";` stores the *Binop rather than the folded
// value, and `constEval` hands a caller the const's own operand nodes -- which
// is what made U4 flag this arm as newly dangerous.  It is a real hazard for the
// MUTATION (an in-place write would land in the const's stored value, visible to
// every other use) but not a route to the arm: a `$const` reference parses to an
// `*LValue`, not to its value, and `ExpandConst`'s substitution happens in a
// pass, long after any `doBinop`.  The declarations here are the shapes that
// route through `constEval`'s `*Binop` arm and `scope.go`'s redefinition
// comparison; all of them gate on isConstant.
func TestStringPlusThroughAConstNeverSeesABareBinop(t *testing.T) {
	vals := parseDeclValues(t, `#pragma enhanced
$const S = "a" + "b";
$const T = S + "c";
default { touch_start(integer n) {
    string x = llDetectedName(0);
    string p = "z" + S;
    string q = S + x;
    string r = "z" + (S + x);
    string u = "z" + T + x;
} }
`)
	want := map[string]string{
		// The const reference is an lvalue in every position: U3's deliverable
		// and the reason U4's stored *Binop cannot reach doBinop.
		"p": "binop",
		"q": "binop",
		"r": "binop",
		"u": "binop",
	}
	for _, name := range []string{"p", "q", "r", "u"} {
		v, ok := vals[name]
		if !ok {
			t.Errorf("%s: no declaration found", name)
			continue
		}
		if got := shape(v); got != want[name] {
			t.Errorf("%s: parsed as %s, want %s", name, got, want[name])
		}
		bo, ok := v.(*Binop)
		if !ok {
			continue
		}
		if _, bad := bo.Right.(*Binop); bad {
			t.Errorf("%s: a bare *Binop reached the right of a '+' through a $const", name)
		}
	}
}
