package script

import (
	"io"
	"testing"
)

// P1/U3: the `lvalue : identifier` production used to replace a $const
// reference with the const's VALUE as it parsed (lookupConst), so the name the
// author wrote never entered the AST and no printer could recover it.  It now
// builds an *LValue whose Source is the *Const, and ExpandConst -- which has
// always done the same substitution, from Translate, in every mode -- is the
// only thing that substitutes.  These tests assert that tree.
//
// THE EMITTED TEXT IS DELIBERATELY UNCHANGED, in both modes, and that is not a
// weakening of the unit.  A $const is eLSL: `integer x = A;` with no
// declaration of A is not a program SL will accept, so a const NAME must not
// survive into emitted standard LSL, and ExpandConst runs under --noopt too.
// What U3 buys is that the name is in the TREE, where --pp (which returns
// before Translate) and P2's eLSL printer can find it.  The text side is
// pinned, as text, in test_cases/test-noopt-faithful.
//
// parseDeclValues (parenkept_test.go) is what reads the tree between the parse
// and the first pass: LSLParse.Parse runs optimize() before it returns, and by
// then every one of these initializers has been substituted and folded.

// constRefOf returns the *Const that e names, failing the test with the shape
// that actually arrived when e is not a const reference at all.
func constRefOf(t *testing.T, what string, e Expression) (*LValue, *Const) {
	t.Helper()
	lv, ok := e.(*LValue)
	if !ok {
		t.Errorf("%s: parsed as %s (%T), want an *LValue naming the const", what, shape(e), e)
		return nil, nil
	}
	if lv.Source == nil {
		t.Errorf("%s: *LValue %q has no Source, so ExpandConst cannot resolve it", what, lv.Name)
		return lv, nil
	}
	c, ok := lv.Source.Node.(*Const)
	if !ok {
		t.Errorf("%s: *LValue %q resolves to %T, want a *Const", what, lv.Name, lv.Source.Node)
		return lv, nil
	}
	return lv, c
}

// TestConstNameSurvivesTheParse is the U3 deliverable.  Before the unit x's and
// y's initializers were both *IntConstant 5 and v's components were three
// *FloatConstants: the name was gone, and the count of surviving names was zero
// however many the author wrote.
func TestConstNameSurvivesTheParse(t *testing.T) {
	vals := parseDeclValues(t, `#pragma enhanced
$const A = 5;
$const S = "abc";
$const V = <1, 2, 3>;
integer glob = A;
default { state_entry() {
    integer x = A;
    integer y = A;
    string  s = S;
    vector  v = V;
    integer lit = 5;
    integer z = x;
} }
`)
	for _, tt := range []struct {
		name string  // the declaration whose initializer is examined
		cnst string  // the $const it must name
		typ  KeyWord // the type the reference must carry
	}{
		{"x", "A", INTEGER},
		{"y", "A", INTEGER},
		{"s", "S", STRING},
		{"v", "V", VECTOR},
		{"glob", "A", INTEGER}, // a GLOBAL initializer keeps the name too
	} {
		v, ok := vals[tt.name]
		if !ok {
			t.Errorf("%s: no declaration found", tt.name)
			continue
		}
		lv, c := constRefOf(t, tt.name, v)
		if lv == nil || c == nil {
			continue
		}
		if lv.Name != tt.cnst {
			t.Errorf("%s: initializer names %q, want %q", tt.name, lv.Name, tt.cnst)
		}
		if c.Name != tt.cnst {
			t.Errorf("%s: Source is the $const %q, want %q", tt.name, c.Name, tt.cnst)
		}
		// The reference is typed by the const's value, which is what keeps
		// every parse-time type rule (doBinop's result type, checkList, a
		// typecast) seeing what the substituted literal used to give it.
		if lv.Type != tt.typ {
			t.Errorf("%s: reference typed %v, want %v", tt.name, lv.Type, tt.typ)
		}
	}

	// The controls, which are what make the assertions above non-vacuous: a
	// LITERAL must still arrive as a literal (so the parser has not started
	// wrapping everything in an *LValue), and an ordinary VARIABLE reference
	// must still resolve to its declaration rather than to a *Const (so
	// constRefOf is recognising the const and not merely the shape).
	if v, ok := vals["lit"]; !ok {
		t.Error("lit: no declaration found")
	} else if _, isInt := v.(*IntConstant); !isInt {
		t.Errorf("lit: literal 5 parsed as %s, want a bare *IntConstant", shape(v))
	}
	if v, ok := vals["z"]; !ok {
		t.Error("z: no declaration found")
	} else if lv, isLV := v.(*LValue); !isLV {
		t.Errorf("z: variable reference parsed as %s, want an *LValue", shape(v))
	} else if lv.Source == nil {
		t.Error("z: variable reference has no Source")
	} else if _, isConst := lv.Source.Node.(*Const); isConst {
		t.Error("z: a plain variable reference resolved to a *Const")
	}
}

// TestConstReferenceSharesNoNode is the shared-node half, at the point where
// the hazard was created.  lookupConst returned cloneExpr(value) precisely
// because handing out the *Const's own Value node put one node in several
// places: it then had two parents, a Node carries one .parent, and reparent()
// left stale pointers that made Replace() fail (bbcef29, on a FloatConstant ->
// IntConstant fold inside <0.0, 0.0, 0.0>).  A reference is not a copy of
// anything, so there is nothing left here to share -- this asserts that rather
// than assuming it, over the shape bbcef29 was filed for: one const used twice
// in one expression, and once inside a vector.
func TestConstReferenceSharesNoNode(t *testing.T) {
	lex := newLexer(io.Discard, "constnamekept.lsl", []byte(`#pragma enhanced
$const A = 0.0;
default { state_entry() {
    llOwnerSay((string)(A + A) + (string)<A, A, A>);
} }
`), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	// The const's own value node, and every node reachable from it, must not
	// appear anywhere else in the tree.
	var value Node
	lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Const); ok && c.Name == "A" {
			value = c.Value
		}
		return true
	})
	if value == nil {
		t.Fatal("no $const A in the parsed tree")
	}
	seen := map[Node]int{}
	refs := 0
	lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		seen[n]++
		if lv, ok := n.(*LValue); ok && lv.Name == "A" && constSource(lv) != nil {
			refs++
		}
		return true
	})
	if refs != 5 {
		t.Errorf("%d const references in the tree, want 5 (two in the sum, three in the vector)", refs)
	}
	if n := seen[value]; n != 1 {
		t.Errorf("the $const's value node appears %d times in the tree, want 1", n)
	}
	for n, c := range seen {
		if c != 1 {
			t.Errorf("node %T appears %d times in the tree", n, c)
		}
	}
	// SharedNodes is the project's own instrument for this, asserted empty for
	// every test case in grammar_test.go; run it here on the PARSE tree, which
	// that assertion does not see.
	if shared := lex.script.SharedNodes(); len(shared) != 0 {
		t.Errorf("SharedNodes() reports %d shared node(s): %v", len(shared), shared)
	}
}

// TestChainedConstReferenceKeepsTheName covers the shape that made a fixpoint
// necessary in ExpandConst: D has no float32 literal, so constEval declines and
// the EXPRESSION is stored (C52), and after U3 that expression holds a reference
// to D.  One substitution pass would insert a clone of `D + 1.0` at E's use and
// never visit the D inside it, because a node Replace()d into a slot the walk
// has already dispatched from is not walked -- and the emitted text would name
// a $const.  The tree assertion here is the input to that; the OUTPUT side is
// pinned in test_cases/test-noopt-faithful.
func TestChainedConstReferenceKeepsTheName(t *testing.T) {
	lex := newLexer(io.Discard, "constnamekept.lsl", []byte(`#pragma enhanced
$const D = 512.0 / 303.0;
$const E = D + 1.0;
default { state_entry() { llOwnerSay((string)E); } }
`), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	var e *Const
	lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Const); ok && c.Name == "E" {
			e = c
		}
		return true
	})
	if e == nil {
		t.Fatal("no $const E in the parsed tree")
	}
	bo, ok := e.Value.(*Binop)
	if !ok {
		t.Fatalf("$const E holds %s (%T), want the unfolded *Binop", shape(e.Value), e.Value)
	}
	if _, c := constRefOf(t, "$const E's left operand", bo.Left); c != nil && c.Name != "D" {
		t.Errorf("$const E's left operand names %q, want D", c.Name)
	}
}
