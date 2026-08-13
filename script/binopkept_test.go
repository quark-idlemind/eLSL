package script

import (
	"io"
	"testing"
)

// P1/U7: doBinop -- the constructor every `a OP b` production in grammar.y
// builds its node through -- folded constant operands as the tree was built, so
// `"hello " + "world"` never existed as a *Binop in the DEFAULT mode and no
// printer could recover the operator.  It now never folds, and mathBinop folds
// from inside Rewrite's fixpoint loop instead.
//
// THE DELIVERABLE IS THE TREE, and it has to be asserted here rather than as
// text, because in the default mode the optimizer folds the operator back --
// that is the whole point of the unit, and it is why the emitted bytes are
// unchanged.  So there is no emitted text in which a default-mode *Binop over
// two literals can be seen.  test_cases/test-noopt-faithful carries the text
// side: the optimized bytes that must not move, and the --noopt spellings.
//
// parseBinopExprs drives the lexer directly, as parenkept_test.go and
// constexprkept_test.go do, because LSLParse.Parse runs optimize() before it
// returns a Result.

// parseBinopExprs parses src and returns the initializer expression of every
// VariableDecl in it, keyed by name -- the tree as the PARSER left it.  noopt
// prefixes `#pragma no-optimize`, which is what used to be the only way to see
// an unfolded operator.
func parseBinopExprs(t *testing.T, noopt bool, src string) map[string]Expression {
	t.Helper()
	if noopt {
		src = "#pragma no-optimize\n" + src
	}
	lex := newLexer(io.Discard, "binopkept.lsl", []byte(src), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	if len(lex.errors) != 0 {
		t.Fatalf("fixture reported %d diagnostic(s): %v", len(lex.errors), lex.errors)
	}
	vals := map[string]Expression{}
	lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if d, ok := n.(*VariableDecl); ok && d.Name != "" && d.Value != nil {
			vals[d.Name] = d.Value
		}
		return true
	})
	return vals
}

const binopFixture = `default { state_entry() {
    integer a = 1 + 2;
    string  b = "hello " + "world";
    integer c = 1 + 2 + 3 + 4;
    integer d = 60 * 60 * 24;
    integer e = 1 << 9;
    integer f = 1 == 1;
    float   g = 512.0 / 303.0;
    float   h = 1.5 * 2.0;
    integer i = 7 / 0;
    integer j = 5;
    string  k = "lit";
    float   m = 1.5;
    llOwnerSay((string)a + b + (string)c + (string)d + (string)e + (string)f +
        (string)g + (string)h + (string)i + (string)j + k + (string)m);
} }
`

// TestBinaryOperatorsSurviveTheParse is the U7 deliverable.  Every row whose
// want is "binop" arrived as a folded literal in the default mode before the
// unit: a was int 3, b was the single string "hello world", d was 86400, e was
// 512, f was 1.  g and i already arrived as *Binops in both modes -- g because
// its double value has no float32 literal (D46) and i because `c / 0` is a
// runtime Math Error rather than a value -- and they are the non-vacuity control
// from the other side: a fold that was ALREADY declined must still be declined,
// so the unit cannot have passed by making everything a *Binop.
//
// j, k and m are the plain-literal controls: an operand the author wrote as a
// single literal must still arrive as one, in both modes.  Without them "binop
// everywhere" would satisfy the table.
func TestBinaryOperatorsSurviveTheParse(t *testing.T) {
	for _, mode := range []struct {
		name  string
		noopt bool
	}{
		{"default", false},
		{"no-optimize", true},
	} {
		vals := parseBinopExprs(t, mode.noopt, binopFixture)
		for _, tt := range []struct {
			name string
			want string
		}{
			{"a", "binop"}, // 1 + 2               was int
			{"b", "binop"}, // "hello " + "world"  was string
			{"c", "binop"}, // a four-term chain   was int
			{"d", "binop"}, // 60 * 60 * 24        was int
			{"e", "binop"}, // 1 << 9              was int
			{"f", "binop"}, // 1 == 1              was int
			{"g", "binop"}, // 512.0 / 303.0       already a binop (D46)
			{"h", "binop"}, // 1.5 * 2.0           was float
			{"i", "binop"}, // 7 / 0               already a binop
			{"j", "int"},   // controls: a written literal is still a literal
			{"k", "string"},
			{"m", "float"},
		} {
			v, ok := vals[tt.name]
			if !ok {
				t.Errorf("%s: no declaration for %s", mode.name, tt.name)
				continue
			}
			if got := shape(v); got != tt.want {
				t.Errorf("%s: %s parsed as %s, want %s", mode.name, tt.name, got, tt.want)
			}
		}
	}
}

// TestBinopChainNestsLeftAssociatively checks the payload rather than the type:
// `1 + 2 + 3 + 4` must be three nested *Binops in source order, with the
// literals at the leaves, because that is the shape mathBinop then has to fold
// top-down to the same value the parser reached bottom-up.  A right-nested or
// pre-flattened tree would still be "binop" and would still fold, so the type
// assertion above cannot see the difference.
func TestBinopChainNestsLeftAssociatively(t *testing.T) {
	vals := parseBinopExprs(t, false, `default { state_entry() {
    integer c = 1 + 2 + 3 + 4;
    llOwnerSay((string)c);
} }
`)
	v, ok := vals["c"]
	if !ok {
		t.Fatal("no declaration for c")
	}
	// Walk down the left spine, collecting the right operand at each level.
	want := []int32{4, 3, 2}
	for i, w := range want {
		bo, isBinop := v.(*Binop)
		if !isBinop {
			t.Fatalf("level %d is %s, want a *Binop", i, shape(v))
		}
		if bo.Op != '+' {
			t.Fatalf("level %d has Op %v, want '+'", i, bo.Op)
		}
		ic, isInt := bo.Right.(*IntConstant)
		if !isInt {
			t.Fatalf("level %d right operand is %s, want an *IntConstant", i, shape(bo.Right))
		}
		if ic.Val != w {
			t.Errorf("level %d right operand is %d, want %d", i, ic.Val, w)
		}
		v = bo.Left
	}
	ic, isInt := v.(*IntConstant)
	if !isInt || ic.Val != 1 {
		t.Errorf("innermost left operand is %s, want *IntConstant 1", shape(v))
	}
}

// TestKeyCastIsNotFoldedUnderAComparison pins the one operand class U7.3 named
// that must stay visibly a cast.  constTypecast leaves `(key)"literal"`
// unfolded on purpose -- folding it to a bare string drops the key type tag
// that llListFindList and friends are strict about -- and constEval's == / !=
// arm compares the underlying text without touching the operands.  So the
// comparison folds while the casts inside it do not, and after U7 the whole
// comparison is a *Binop at parse time in both modes.
func TestKeyCastIsNotFoldedUnderAComparison(t *testing.T) {
	for _, mode := range []struct {
		name  string
		noopt bool
	}{{"default", false}, {"no-optimize", true}} {
		vals := parseBinopExprs(t, mode.noopt, `default { state_entry() {
    integer eq = (key)"abc" == (key)"abc";
    key k = (key)"abc";
    llOwnerSay((string)eq + (string)k);
} }
`)
		if v, ok := vals["eq"]; !ok {
			t.Errorf("%s: no declaration for eq", mode.name)
		} else if bo, isBinop := v.(*Binop); !isBinop {
			t.Errorf("%s: eq parsed as %s, want a *Binop", mode.name, shape(v))
		} else {
			if got := shape(bo.Left); got != "cast[string]" {
				t.Errorf("%s: eq's left operand is %s, want cast[string]", mode.name, got)
			}
			if got := shape(bo.Right); got != "cast[string]" {
				t.Errorf("%s: eq's right operand is %s, want cast[string]", mode.name, got)
			}
		}
		if v, ok := vals["k"]; !ok {
			t.Errorf("%s: no declaration for k", mode.name)
		} else if got := shape(v); got != "cast[string]" {
			t.Errorf("%s: k parsed as %s, want cast[string]", mode.name, got)
		}
	}
}

// TestGlobalInitializerIsAnUnfoldedBinop is the tree half of the global rule.
// SL's grammar admits no arithmetic in a global initializer -- `integer a = 1 +
// 2;` is a syntax error at upload, measured in live SL (plan section 1.3) -- so
// the literal that reaches the emitted text is entirely the optimizer's work
// from here on.  The PARSED tree keeps the operator; Rewrite folds it and
// HoistNonConstGlobalInits is the backstop.  Asserting the emitted text is
// test_cases/test-noopt-faithful's job.
func TestGlobalInitializerIsAnUnfoldedBinop(t *testing.T) {
	vals := parseBinopExprs(t, false, `integer a = 1 + 2;
string s = "a" + "b";
default { state_entry() { llOwnerSay((string)a + s); } }
`)
	for _, name := range []string{"a", "s"} {
		v, ok := vals[name]
		if !ok {
			t.Errorf("no declaration for %s", name)
			continue
		}
		if got := shape(v); got != "binop" {
			t.Errorf("global %s parsed as %s, want binop", name, got)
		}
	}
}

// TestListValuedConstantExpressionEvaluates is C84, which U7 had to decide
// before it could land.  constEval's *Binop arm keeps the scalar and
// vector/rotation results foldBinop returns and DROPS the *List it built, so the
// three consumers that switch on a $const's value KIND answered E1052 for a
// list-valued expression.  Before U7 only --noopt reached that, because doBinop
// had already folded; U7 makes the default mode reach it too.
//
// constListValue is the narrow fix: it materialises the *List for constShape,
// whose contract is that every caller inspects and none stores, so no folded
// list reaches the printer by a new route and constEval is untouched.  The test
// asserts BOTH halves -- that the stored expression is still the *Binop the
// author wrote (so nothing quietly started folding again) and that asking for
// its value yields the list.
func TestListValuedConstantExpressionEvaluates(t *testing.T) {
	for _, mode := range []struct {
		name  string
		noopt bool
	}{{"default", false}, {"no-optimize", true}} {
		consts := parseConsts(t, mode.noopt, `#pragma enhanced
$const L0 = [1, 2];
$const LB = [1, 2] + [3];
$const L1 = L0 + [3];
$const L2 = ([1, 2] + [3]) + [4];
$const S = [1, 2];
default { state_entry() { llOwnerSay(llList2CSV(LB) + llList2CSV(L1) + llList2CSV(L2) + llList2CSV(S)); } }
`)
		for _, tt := range []struct {
			name string
			want string // shape() of the stored expression
			n    int    // length of the list it evaluates to
		}{
			// LB is the doBinop-dependent row and the reason this test belongs to
			// U7: `[1, 2] + [3]` has a *List on the LEFT, which IS a HasBinop, so
			// the old doBinop folded it to a *List in the default mode and the
			// E1052 could not be reached there.  L1 and L2 lead with an *LValue
			// and a *CompoundExpression, neither of which is a HasBinop, so they
			// were *Binops even before U7 -- they exercise constListValue's own
			// recursion through a const reference and a parenthesis, which
			// constListChain answers nil for.
			{"LB", "binop", 3},
			{"L1", "binop", 3},
			{"L2", "binop", 4},
			// The literal control: constEval's foldContainer already answered
			// for it, so constListValue must not be what makes it work.
			{"S", "list", 2},
		} {
			c, ok := consts[tt.name]
			if !ok {
				t.Errorf("%s: $const %s not in the parsed tree", mode.name, tt.name)
				continue
			}
			if got := shape(c.Value); got != tt.want {
				t.Errorf("%s: $const %s holds %s, want %s", mode.name, tt.name, got, tt.want)
			}
			if c.GetType() != LIST {
				t.Errorf("%s: $const %s has type %v, want LIST", mode.name, tt.name, c.GetType())
			}
			l, isList := constShape(c).(*List)
			if !isList {
				t.Errorf("%s: constShape($const %s) is %s, want a *List",
					mode.name, tt.name, shape(constShape(c)))
				continue
			}
			if len(l.Exprs) != tt.n {
				t.Errorf("%s: constShape($const %s) has %d elements, want %d",
					mode.name, tt.name, len(l.Exprs), tt.n)
			}
		}
	}
}

// TestConstListValueRefusesWhatItMust is the other half of constListValue's
// contract, and the reason it is not simply "concatenate anything".  A list
// cannot hold a list in LSL, an opaque operand has no value, and a non-'+'
// operator is not a concatenation -- foldBinop and isConstant answer all three,
// and this asserts the answers arrive rather than being swallowed.
func TestConstListValueRefusesWhatItMust(t *testing.T) {
	lex := newLexer(io.Discard, "constlistrefuse.lsl", []byte(`#pragma enhanced
list g = [1, 2];
default { state_entry() {
    list opaque = g + [3];
    list neq = [1, 2];
    llOwnerSay(llList2CSV(opaque) + (string)neq);
} }
`), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	vals := map[string]Expression{}
	lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if d, ok := n.(*VariableDecl); ok && d.Name != "" && d.Value != nil {
			vals[d.Name] = d.Value
		}
		return true
	})
	// `g + [3]` names a mutable global, not a $const, so it has no compile-time
	// value however constant its initializer looks.  constSource declines it and
	// constListValue must too -- a *Const is the only thing followed.
	if l := constListValue(vals["opaque"]); l != nil {
		t.Errorf("constListValue(g + [3]) = %s, want nil (g is a variable)", shape(l))
	}
	// A bare literal is constEval's, not constListValue's; answering here too
	// would mean two evaluators for one shape.
	if l := constListValue(vals["neq"]); l != nil {
		t.Errorf("constListValue([1, 2]) = %s, want nil (constEval owns the literal)", shape(l))
	}
}
