package script

import (
	"fmt"
	"io"
	"testing"
)

// P1/U2: the parser used to STRIP parentheses around a numeric literal --
// `'(' expression ')'` returned $2 unwrapped when isNumeric($2) was non-zero --
// so `(5)` never existed in the tree and no printer could recover it.  It now
// always builds a *CompoundExpression, and these tests assert exactly that: the
// node shape after a parse, for the four operand classes the old rule
// discriminated between.
//
// THE TEXT IS DELIBERATELY NOT PINNED HERE.  The emitted program is a
// pretty-print, so whether `(5)` reappears in it is the printer's decision and
// the optimizer's -- unwrapCompound removes a redundant wrapper, and at global
// scope HoistNonConstGlobalInits must remove it, because SL's grammar for a
// global initializer admits no parenthesis anywhere (plan section 1.3).  The
// text side is pinned where it belongs, in test_cases/test-noopt-faithful.
// What is asserted here is the deliverable: the tree matches what was written.

// parseDeclValues parses src and returns the initializer expression of every
// VariableDecl in it, keyed by name -- the tree as the PARSER left it.
//
// It drives the lexer directly, as lslparse_verify_test.go does, because
// LSLParse.Parse runs optimize() before it returns a Result: by then the
// declarations in these fixtures have been folded and elided and there is no
// initializer left to look at.  What U2 is about is the tree between the parse
// and the first pass, so that is the tree this reads.
func parseDeclValues(t *testing.T, src string) map[string]Expression {
	t.Helper()
	lex := newLexer(io.Discard, "parenkept.lsl", []byte(src), nil)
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
	return vals
}

// shape renders a node's type chain compactly, so a failure says what arrived
// instead of merely that something did.
func shape(e Expression) string {
	switch t := e.(type) {
	case *CompoundExpression:
		return fmt.Sprintf("(%s)", shape(t.Expr))
	case *IntConstant:
		return "int"
	case *FloatConstant:
		return "float"
	case *StringConstant:
		return "string"
	case *LineConstant:
		return "line"
	case *LValue:
		return "lvalue"
	case *List:
		return "list"
	case *Vector:
		return "vector"
	case *Prefix:
		return fmt.Sprintf("%c%s", t.Op, shape(t.Right))
	case *Typecast:
		return fmt.Sprintf("cast[%s]", shape(t.Value))
	case *Binop:
		return "binop"
	default:
		return fmt.Sprintf("%T", e)
	}
}

// TestParensAroundALiteralSurviveTheParse is the U2 deliverable.  Before the
// unit the first three rows were `int`, `int` and `float`: the parenthesis the
// author wrote was gone by the time the tree existed.
func TestParensAroundALiteralSurviveTheParse(t *testing.T) {
	vals := parseDeclValues(t, `default { state_entry() {
    integer a = (5);
    integer b = ((7));
    float   c = (1.5);
    string  d = ("x");
    integer e = (a);
    list    f = ([1, 2]);
    vector  g = (<1, 2, 3>);
    integer h = 5;
    float   i = 1.5;
} }
`)
	// a, b and c are the shapes the old isNumeric test stripped; d, e, f and g
	// are the ones it already kept and which must be unaffected; h and i prove
	// the test is not vacuous -- an UNparenthesised literal must still arrive
	// bare, so a *CompoundExpression here would mean the parser had started
	// wrapping everything rather than preserving what was written.
	want := map[string]string{
		"a": "(int)",
		"b": "((int))",
		"c": "(float)",
		"d": "(string)",
		"e": "(lvalue)",
		"f": "(list)",
		"g": "(vector)",
		"h": "int",
		"i": "float",
	}
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"} {
		v, ok := vals[name]
		if !ok {
			t.Errorf("%s: no declaration found", name)
			continue
		}
		if got := shape(v); got != want[name] {
			t.Errorf("%s: initializer parsed as %s, want %s", name, got, want[name])
		}
	}
}

// TestCompoundExpressionWrapsTheLiteralItself checks the wrapper's payload by
// value, not only by type: `(5)` must be one CompoundExpression whose Expr is
// the *IntConstant 5, with no node interposed and no second wrapper.
func TestCompoundExpressionWrapsTheLiteralItself(t *testing.T) {
	vals := parseDeclValues(t, `default { state_entry() { integer a = (5); } }`)
	v, ok := vals["a"]
	if !ok {
		t.Fatal("no declaration for a")
	}
	ce, ok := v.(*CompoundExpression)
	if !ok {
		t.Fatalf("initializer is %T, want *CompoundExpression", v)
	}
	ic, ok := ce.Expr.(*IntConstant)
	if !ok {
		t.Fatalf("wrapped node is %T, want *IntConstant", ce.Expr)
	}
	if ic.Val != 5 {
		t.Errorf("wrapped literal is %d, want 5", ic.Val)
	}
	if ce.GetType() != INTEGER {
		t.Errorf("wrapper reports type %v, want INTEGER", ce.GetType())
	}
}

// TestParenthesisedLiteralUnderAMinusIsNotFolded pins the interaction with
// P1/U1.  FoldNegatedLiterals switches on t.Right and NOT on
// unwrapExpr(t.Right), deliberately, so `-(5)` reaches that pass as a minus
// over a wrapper and is left for unwrapCompound plus Rewrite's integer arm.
// Before U2 the parser had already stripped the wrapper, so the same source
// arrived as Prefix{'-', IntConstant}; that is the shape this asserts is gone.
func TestParenthesisedLiteralUnderAMinusIsNotFolded(t *testing.T) {
	vals := parseDeclValues(t, `default { state_entry() {
    integer a = -(5);
    integer b = -5;
    integer c = (integer)((5));
} }
`)
	want := map[string]string{
		"a": "-(int)",
		"b": "-int",
		"c": "cast[(int)]",
	}
	for _, name := range []string{"a", "b", "c"} {
		v, ok := vals[name]
		if !ok {
			t.Errorf("%s: no declaration found", name)
			continue
		}
		if got := shape(v); got != want[name] {
			t.Errorf("%s: initializer parsed as %s, want %s", name, got, want[name])
		}
	}
}

// TestGlobalParenthesisedInitializerKeepsItsWrapper is the tree half of the
// global-scope rule.  The PARSED tree keeps the wrapper at file scope too --
// nothing about the paren production is scope-dependent -- and it is
// HoistNonConstGlobalInits, later, that must take it off again so the emitted
// initializer stays inside SL's grammar (section 1.3).  The emitted side is
// pinned in test_cases/test-noopt-faithful; asserting it here would only
// re-test the printer.
func TestGlobalParenthesisedInitializerKeepsItsWrapper(t *testing.T) {
	vals := parseDeclValues(t, `integer a = (5);
default { state_entry() { llOwnerSay((string)a); } }
`)
	v, ok := vals["a"]
	if !ok {
		t.Fatal("no declaration for a")
	}
	if got := shape(v); got != "(int)" {
		t.Errorf("global initializer parsed as %s, want (int)", got)
	}
}
