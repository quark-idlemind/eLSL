package script

import (
	"io"
	"testing"
)

// P1/U5: `__LINE__` used to be folded into an *IntConstant by the parser -- it
// was a second production of `integer_constant`, whose action was
// `&IntConstant{Val: int32(yyDollar[1].line)}` -- so the one construct in the
// language whose entire meaning is WHERE it was written lost that fact at the
// moment the tree was built, and no printer could recover it.  It now builds a
// *LineConstant carrying the line, and ExpandLen lowers it, exactly as $char
// (already faithful, and the template for this unit) carries its code point and
// is lowered there.
//
// These tests assert the tree, which is the deliverable.  Unlike U2 and U3 the
// TEXT is also asserted -- in test_cases/test-noopt-faithful -- because --pp
// prints `__LINE__` back for free once the node exists, and because --noopt must
// still emit the NUMBER: --noopt runs Translate, and lowering __LINE__ is
// translation, not optimization.
//
// parseDeclValues and shape are in parenkept_test.go; they drive newLexer +
// lex.parse() and read lex.script, because LSLParse.Parse runs optimize() before
// returning and by then every one of these is a number again.

// TestLineNumberSurvivesTheParse is the U5 deliverable.  Before the unit every
// row below was a bare `int` in the tree.
func TestLineNumberSurvivesTheParse(t *testing.T) {
	// The fixture's line numbers are load-bearing; the comment on each row says
	// which line it is written on.
	vals := parseDeclValues(t, `#pragma enhanced
integer g = __LINE__;
default { state_entry() {
    integer a = __LINE__;
    integer b = -__LINE__;
    integer c = __LINE__ + 1;
    integer d = (integer)__LINE__;
    integer e = 4;
    integer f = 8;
} }
`)
	for _, tt := range []struct {
		name  string // the declaration whose initializer is examined
		want  string // the node shape the parse must produce
		line  int32  // the line the __LINE__ token is written on
		bare  bool   // true when the initializer IS the LineConstant
		vacuo bool   // true for a control row: no __LINE__ in it at all
	}{
		{name: "g", want: "line", line: 2, bare: true},
		{name: "a", want: "line", line: 4, bare: true},
		{name: "b", want: "-line", line: 5},
		{name: "c", want: "binop", line: 6},
		{name: "d", want: "cast[line]", line: 7},
		{name: "e", want: "int", vacuo: true},
		{name: "f", want: "int", vacuo: true},
	} {
		v, ok := vals[tt.name]
		if !ok {
			t.Errorf("%s: no declaration found", tt.name)
			continue
		}
		if got := shape(v); got != tt.want {
			t.Errorf("%s: initializer parsed as %s, want %s", tt.name, got, tt.want)
			continue
		}
		if tt.vacuo {
			continue
		}
		// Every row must hold exactly one *LineConstant, and it must carry the
		// line of its own token.  That is the whole design point: the value is
		// captured at parse time, so nothing downstream has to recover a
		// position from a node that ExpandStencils, ExpandAlias or ExpandConst
		// may have cloned.
		lcs := lineConstants(v)
		if len(lcs) != 1 {
			t.Errorf("%s: %d *LineConstant(s) under the initializer, want 1", tt.name, len(lcs))
			continue
		}
		if lcs[0].Val != tt.line {
			t.Errorf("%s: __LINE__ carries line %d, want %d", tt.name, lcs[0].Val, tt.line)
		}
		if got := lcs[0].GetType(); got != INTEGER {
			t.Errorf("%s: __LINE__ reports type %v, want INTEGER", tt.name, got)
		}
		if got := lcs[0].String(); got != "__LINE__" {
			t.Errorf("%s: __LINE__ prints as %q, want \"__LINE__\"", tt.name, got)
		}
		if tt.bare {
			if _, ok := v.(*LineConstant); !ok {
				t.Errorf("%s: initializer is %T, want the *LineConstant itself", tt.name, v)
			}
		}
	}
	// The controls make the rows above non-vacuous in the one way that matters
	// here: `integer e = 4;` is written on line 8 and `integer f = 8;` on line 9,
	// so a bare literal whose value happens to equal a nearby line number must
	// still arrive as an *IntConstant of the value the author wrote.  A test that
	// only looked for "an integer 4 somewhere" would pass in a world where the
	// parser had started numbering every literal.
	for name, want := range map[string]int32{"e": 4, "f": 8} {
		ic, ok := vals[name].(*IntConstant)
		if !ok {
			t.Errorf("%s: literal parsed as %s, want a bare *IntConstant", name, shape(vals[name]))
			continue
		}
		if ic.Val != want {
			t.Errorf("%s: literal is %d, want %d", name, ic.Val, want)
		}
	}
}

// lineConstants collects every *LineConstant in the tree rooted at n.
func lineConstants(n Node) []*LineConstant {
	var out []*LineConstant
	n.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if lc, ok := n.(*LineConstant); ok {
			out = append(out, lc)
		}
		return true
	})
	return out
}

// TestLineNumberIsTheTokensOwnLine is the position half of the design, asserted
// where it can actually go wrong: two __LINE__ tokens in ONE statement, on
// different physical lines, and one on a continuation line of a declaration that
// starts elsewhere.  A lowering that read the position of the enclosing
// statement, or of the node it is nested inside, would give both the same
// number.
func TestLineNumberIsTheTokensOwnLine(t *testing.T) {
	lex := newLexer(io.Discard, "linekept.lsl", []byte(`#pragma enhanced
default { state_entry() {
    integer a = 1 +
        __LINE__;
    llOwnerSay((string)__LINE__ +
        (string)__LINE__);
} }
`), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	var got []int32
	for _, lc := range lineConstants(lex.script) {
		got = append(got, lc.Val)
	}
	want := []int32{4, 5, 6}
	if len(got) != len(want) {
		t.Fatalf("%d *LineConstant(s) in the tree, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("__LINE__ #%d carries line %d, want %d", i+1, got[i], want[i])
		}
	}
}

// TestExpandLenLowersTheLineNumber is the other end: the node exists only
// between the parse and ExpandLen, so the pass must leave a tree with no
// *LineConstant in it and the same numbers the parser used to fold in directly.
// ExpandLen is called on its own here, which is exactly its contract -- it is a
// Translate pass with no prerequisites beyond a parsed tree.
func TestExpandLenLowersTheLineNumber(t *testing.T) {
	lex := newLexer(io.Discard, "linekept.lsl", []byte(`#pragma enhanced
integer g = __LINE__;
default { state_entry() {
    integer a = __LINE__;
    integer b = -__LINE__;
} }
`), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	if n := len(lineConstants(lex.script)); n != 3 {
		t.Fatalf("%d *LineConstant(s) after the parse, want 3", n)
	}
	// The parser leaves parent pointers unset and Replace needs them, so a pass
	// that rewrites nodes runs after something has reparented.  In the pipeline
	// that is Translate setting needsReparent and ExpandAlias acting on it, both
	// ahead of ExpandLen in every mode; here it is done by hand (reparentIfNeeded
	// is a no-op on a tree that has never been marked dirty).
	reparent(lex.script)
	lex.script.ExpandLen()
	if n := len(lineConstants(lex.script)); n != 0 {
		t.Errorf("%d *LineConstant(s) survived ExpandLen, want 0", n)
	}
	vals := map[string]Expression{}
	lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if d, ok := n.(*VariableDecl); ok && d.Name != "" && d.Value != nil {
			vals[d.Name] = d.Value
		}
		return true
	})
	for _, tt := range []struct {
		name string
		want int32
	}{{"g", 2}, {"a", 4}} {
		ic, ok := vals[tt.name].(*IntConstant)
		if !ok {
			t.Errorf("%s: lowered to %s (%T), want an *IntConstant", tt.name, shape(vals[tt.name]), vals[tt.name])
			continue
		}
		if ic.Val != tt.want {
			t.Errorf("%s: lowered to %d, want %d", tt.name, ic.Val, tt.want)
		}
	}
	// The minus is still the author's: U1 left it in the tree, and ExpandLen
	// lowers what is UNDER it without touching it.  FoldNegatedLiterals runs
	// before ExpandLen, so this is the shape the optimizer's *Prefix arm folds
	// later -- which is why `-__LINE__` still emits one integer literal.
	pf, ok := vals["b"].(*Prefix)
	if !ok {
		t.Fatalf("b: lowered to %s (%T), want a *Prefix", shape(vals["b"]), vals["b"])
	}
	if ic, ok := pf.Right.(*IntConstant); !ok || ic.Val != 5 {
		t.Errorf("b: minus applies to %s, want the *IntConstant 5", shape(pf.Right))
	}
}

// TestLineNumberInAConstKeepsItsSpelling covers the U4 interaction: a $const
// stores the expression the author wrote, so `$const L = __LINE__;` must store
// the *LineConstant and not a number.  isConstExpr answers for it (which is what
// keeps E0008 from firing) and constEval evaluates it on demand (which is what
// keeps an $enum start value working); both are asserted here rather than
// inferred from the const not being refused.
func TestLineNumberInAConstKeepsItsSpelling(t *testing.T) {
	lex := newLexer(io.Discard, "linekept.lsl", []byte(`#pragma enhanced
$const L = __LINE__;
$const M = __LINE__ + 1;
default { state_entry() { llOwnerSay((string)L + (string)M); } }
`), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	consts := map[string]*Const{}
	lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Const); ok {
			consts[c.Name] = c
		}
		return true
	})
	l, ok := consts["L"]
	if !ok {
		t.Fatal("no $const L in the parsed tree")
	}
	lc, ok := l.Value.(*LineConstant)
	if !ok {
		t.Fatalf("$const L holds %s (%T), want the *LineConstant", shape(l.Value), l.Value)
	}
	if lc.Val != 2 {
		t.Errorf("$const L carries line %d, want 2", lc.Val)
	}
	if !isConstExpr(lc) {
		t.Error("isConstExpr(__LINE__) is false, so a $const initializer would be refused (E0008)")
	}
	if isConstant(lc) {
		t.Error("isConstant(__LINE__) is true; it must be false until ExpandLen lowers it")
	}
	// constEval is the value-on-demand half, and it must hand back a FRESH node:
	// its callers store the result in the tree, and the LineConstant is still in
	// the tree ("one node, one parent").
	ev, ok := constEval(lc).(*IntConstant)
	if !ok {
		t.Fatalf("constEval(__LINE__) returned %T, want an *IntConstant", constEval(lc))
	}
	if ev.Val != 2 {
		t.Errorf("constEval(__LINE__) is %d, want 2", ev.Val)
	}
	if Node(ev) == Node(lc) || ev.Parent() != nil {
		t.Error("constEval(__LINE__) returned a node already in the tree")
	}
	// M's stored expression keeps the spelling under an operator, which is the
	// shape doBinop would have folded if constEval had been asked first.
	m, ok := consts["M"]
	if !ok {
		t.Fatal("no $const M in the parsed tree")
	}
	if got := shape(m.Value); got != "binop" {
		t.Fatalf("$const M holds %s, want the unfolded binop", got)
	}
	if lcs := lineConstants(m.Value); len(lcs) != 1 || lcs[0].Val != 3 {
		t.Errorf("$const M's __LINE__ is %v, want one carrying line 3", lcs)
	}
}
