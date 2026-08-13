package script

import (
	"io"
	"testing"
)

// P1/U4: the `$const` and `$enum` productions ran constEval as they parsed and
// stored only the VALUE, so the expression the author wrote was gone before the
// tree existed.  They now store the expression and evaluate on demand
// (constShape, and constEval where a value is what is wanted), and these tests
// assert that tree.
//
// THE EMITTED TEXT IS NOT THE DELIVERABLE, and for the same reason it was not
// U3's: $const is eLSL, so a const cannot reach emitted standard LSL as
// anything but its value, and ExpandConst substitutes from Translate in every
// mode.  What U4 buys is that the expression is in the TREE, where --pp (which
// returns before Translate) and P2's eLSL printer can find it.  The text side is
// pinned as text in test_cases/test-noopt-faithful.
//
// EACH FIXTURE BELOW IS PARSED TWICE, once in each mode, because the parser's
// two folds are not the same fold and U4 only removes one of them.  doBinop
// still folds a binary operator as it builds the tree unless no-optimize is set
// (P1 item 2, unit U7), so in the default mode `1 + 2` arrives at the $const
// production already folded and no storage decision can recover it.  Everything
// constEval folded ON TOP of that -- a *Prefix, a *CompoundExpression, a
// *Typecast, a container, a const reference, a foldable *Call -- is U4's, and is
// visible in BOTH modes.  Running both is what separates the two.
//
// parseDeclValues (parenkept_test.go) reads the tree between the parse and the
// first pass; LSLParse.Parse runs optimize() before returning, so by then every
// one of these has been substituted and folded.

// parseConsts parses src and returns every *Const in the tree by name.  noopt
// prefixes `#pragma no-optimize`, which is what stops doBinop folding.
func parseConsts(t *testing.T, noopt bool, src string) map[string]*Const {
	t.Helper()
	if noopt {
		src = "#pragma no-optimize\n" + src
	}
	lex := newLexer(io.Discard, "constexprkept.lsl", []byte(src), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	// A grammar action's Errorf does not make lex.parse() non-zero, so a
	// fixture that quietly reports E0008 would otherwise look like a pass.
	if len(lex.errors) != 0 {
		t.Fatalf("fixture reported %d diagnostic(s): %v", len(lex.errors), lex.errors)
	}
	consts := map[string]*Const{}
	lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Const); ok {
			consts[c.Name] = c
		}
		return true
	})
	return consts
}

const constExprFixture = `#pragma enhanced
$const A = 1 + 2;
$const N = -3;
$const P = (5);
$const T = (integer)"7";
$const K = (key)"abc";
$const D = 512.0 / 303.0;
$const V = <1, 3 - 1, 3>;
$const L = [1 + 1, 2];
$const C = <A, 2, 3>;
$const R = A;
$const S = "lit";
$const F = llChar(65);
default { state_entry() { llOwnerSay((string)A + (string)N + (string)P +
    (string)T + (string)K + (string)D + (string)V + (string)L +
    (string)C + (string)R + S + (string)F); } }
`

// TestConstKeepsItsExpression is the U4 deliverable.  Before the unit every row
// whose want is not a bare literal held the folded value instead: N was an
// *IntConstant -3 (and printed 4294967293), P was an *IntConstant 5, T was 7, F
// was 9, V held three *FloatConstants, C held three folded components and R was
// a copy of A's value with A's name nowhere in it.
func TestConstKeepsItsExpression(t *testing.T) {
	for _, mode := range []struct {
		name  string
		noopt bool
		// The two rows doBinop decides rather than U4: `1 + 2` and the `3 - 1`
		// inside the vector.  They were `int` and `float` in the DEFAULT mode
		// until P1/U7, which stopped doBinop folding in every mode -- so the
		// two columns now agree, and their being equal is the U7 deliverable
		// this test carries.  The `float` the default mode used to show for the
		// component is the grammar's toFloat narrowing an *IntConstant that
		// doBinop had just produced; with a *Binop there is no literal to
		// narrow, and Rewrite folds and promotes it later instead.
		binop string
		comp  string
	}{
		{"default", false, "binop", "binop"},
		{"no-optimize", true, "binop", "binop"},
	} {
		consts := parseConsts(t, mode.noopt, constExprFixture)
		for _, tt := range []struct {
			name string // the $const
			want string // shape() of the value it must hold
			typ  KeyWord
		}{
			// doBinop's, not U4's: see the mode table above.
			{"A", mode.binop, INTEGER},
			// From here down, all U4's own work, in BOTH modes.
			{"N", "-int", INTEGER},         // was int, and printed 4294967293
			{"P", "(int)", INTEGER},        // U2's wrapper, previously unwrapped
			{"T", "cast[string]", INTEGER}, // was int 7
			{"K", "cast[string]", LLKEY},   // already kept before U4 (886f4d3)
			{"D", "binop", FLOAT},          // already kept before U4 (886f4d3, D46)
			{"V", "vector", VECTOR},        // components asserted separately below
			{"L", "list", LIST},
			{"C", "vector", VECTOR},       // <A, 2, 3>, a const reference in a component
			{"R", "lvalue", INTEGER},      // a $const naming a $const (U3)
			{"S", "string", STRING},       // a literal is its own expression
			{"F", "*script.Call", STRING}, // llChar(65): constEvalCall used to fold it away
		} {
			c, ok := consts[tt.name]
			if !ok {
				t.Errorf("%s: $const %s not in the parsed tree", mode.name, tt.name)
				continue
			}
			if got := shape(c.Value); got != tt.want {
				t.Errorf("%s: $const %s holds %s, want %s", mode.name, tt.name, got, tt.want)
			}
			// The const's TYPE is derived from the stored value, and constRef
			// types every reference from it, so a stored expression that
			// mistypes the const would silently retype every use of it.
			if got := c.GetType(); got != tt.typ {
				t.Errorf("%s: $const %s has type %v, want %v", mode.name, tt.name, got, tt.typ)
			}
		}

		// A container keeps its components unfolded, which is the shape that
		// made foldContainer necessary and is where an over-eager fold hides.
		if c, ok := consts["V"]; ok {
			if v, isVec := c.Value.(*Vector); !isVec {
				t.Errorf("%s: $const V holds %T, want a *Vector", mode.name, c.Value)
			} else if got := shape(v.Y); got != mode.comp {
				t.Errorf("%s: $const V's y component is %s, want %s", mode.name, got, mode.comp)
			}
		}
		if c, ok := consts["C"]; ok {
			if v, isVec := c.Value.(*Vector); !isVec {
				t.Errorf("%s: $const C holds %T, want a *Vector", mode.name, c.Value)
			} else if _, cc := constRefOf(t, mode.name+": $const C's x component", v.X); cc != nil && cc.Name != "A" {
				t.Errorf("%s: $const C's x component names %q, want A", mode.name, cc.Name)
			}
		}

		// The value is still EVALUABLE on demand, which is the other half of
		// the storage: every consumer that wants a number must still get one,
		// and constShape is what the shape-sensitive ones ask.
		for _, tt := range []struct {
			name string
			want int32
		}{{"A", 3}, {"N", -3}, {"P", 5}, {"T", 7}, {"R", 3}} {
			c, ok := consts[tt.name]
			if !ok {
				continue
			}
			iv, isInt := constShape(c).(*IntConstant)
			if !isInt {
				t.Errorf("%s: constShape($const %s) is %s, want an *IntConstant",
					mode.name, tt.name, shape(constShape(c)))
				continue
			}
			if iv.Val != tt.want {
				t.Errorf("%s: constShape($const %s) = %d, want %d", mode.name, tt.name, iv.Val, tt.want)
			}
		}
		// A foldable builtin call keeps the CALL, and constShape is what turns
		// it back into the string it evaluates to.  This is the shape that
		// changes --noopt output visibly: `const noMatch = llChar(1);` in the
		// corpus used to reach the output as a string literal holding a raw 0x01
		// byte and now reaches it as llChar(1).
		if c, ok := consts["F"]; ok {
			if sc, isStr := constShape(c).(*StringConstant); !isStr {
				t.Errorf("%s: constShape($const F) is %s, want a *StringConstant",
					mode.name, shape(constShape(c)))
			} else if sc.Val != "A" {
				t.Errorf("%s: constShape($const F) = %q, want \"A\"", mode.name, sc.Val)
			}
		}
		// A const list must still answer LIST as a KIND and not merely as a
		// type: newLValue and the slice-type resolution both switch on the node.
		if c, ok := consts["L"]; ok {
			if _, isList := constShape(c).(*List); !isList {
				t.Errorf("%s: constShape($const L) is %s, want a *List", mode.name, shape(constShape(c)))
			}
		}
		// And the two with no value at all: constShape hands back the stored
		// expression rather than nil, which is what keeps a D46 const usable.
		for _, name := range []string{"D", "K"} {
			c, ok := consts[name]
			if !ok {
				continue
			}
			if got := constShape(c); got != c.Value {
				t.Errorf("%s: constShape($const %s) = %s, want the stored expression itself",
					mode.name, name, shape(got))
			}
		}
	}
}

const enumExprFixture = `#pragma enhanced
$enum (
F1 = 4 + 6
F2
F3
)
$enum (
G1
G2
)
integer afterEnum = 7;
default { state_entry() { llOwnerSay((string)F1 + (string)F2 + (string)F3 +
    (string)G1 + (string)G2 + (string)afterEnum); } }
`

// TestEnumKeepsItsStartExpression is the $enum half.  Before the unit the start
// value was constEval'd and only `IntConstant{start}` was stored, so `4 + 6` was
// gone; the DERIVED values are still synthesized literals, because the author
// wrote no expression for them and there is nothing to keep.
//
// The fixture also carries a declaration AFTER a start-value-less $enum, which
// is C82: without that fix this fixture does not parse at all in either mode.
func TestEnumKeepsItsStartExpression(t *testing.T) {
	for _, mode := range []struct {
		name  string
		noopt bool
		// `int` in the default mode until P1/U7 stopped doBinop folding there;
		// the two modes now agree, which is U7's deliverable at this node.
		binop string
	}{
		{"default", false, "binop"},
		{"no-optimize", true, "binop"},
	} {
		consts := parseConsts(t, mode.noopt, enumExprFixture)
		if c, ok := consts["F1"]; !ok {
			t.Errorf("%s: $enum F1 not in the parsed tree", mode.name)
		} else {
			if got := shape(c.Value); got != mode.binop {
				t.Errorf("%s: $enum F1 holds %s, want %s", mode.name, got, mode.binop)
			}
			if iv, isInt := constShape(c).(*IntConstant); !isInt || iv.Val != 10 {
				t.Errorf("%s: constShape($enum F1) = %s, want *IntConstant 10",
					mode.name, shape(constShape(c)))
			}
		}
		// The derived names, and the whole of the no-start-value form, are
		// literals and must stay literals: an enum's value has to be a number
		// by the time anything uses it, and `start + i` is not something the
		// author wrote.
		for name, want := range map[string]int32{"F2": 11, "F3": 12, "G1": 0, "G2": 1} {
			c, ok := consts[name]
			if !ok {
				t.Errorf("%s: $enum %s not in the parsed tree", mode.name, name)
				continue
			}
			iv, isInt := c.Value.(*IntConstant)
			if !isInt {
				t.Errorf("%s: $enum %s holds %s, want a bare *IntConstant", mode.name, name, shape(c.Value))
				continue
			}
			if iv.Val != want {
				t.Errorf("%s: $enum %s = %d, want %d", mode.name, name, iv.Val, want)
			}
		}
	}
}

// TestConstExpressionSharesNoNode is the shared-node half.  U4 widens exactly
// the exposure bbcef29 and C73 were filed for: a stored EXPRESSION is a subtree
// rather than a leaf, so every substitution of it copies more, and constEval's
// *LValue arm returns its argument unchanged when it is already constant.  The
// fixture uses a const twice in one expression and once inside a vector -- the
// shape bbcef29 was filed for -- with a chained const on top so one *Const's
// stored value holds a reference into another.
func TestConstExpressionSharesNoNode(t *testing.T) {
	for _, noopt := range []bool{false, true} {
		src := `#pragma enhanced
$const A = 512.0 / 303.0;
$const B = A + 1.0;
$const V = <A, B, 2>;
default { state_entry() {
    llOwnerSay((string)(B + B) + (string)<A, B, A> + (string)V);
} }
`
		if noopt {
			src = "#pragma no-optimize\n" + src
		}
		lex := newLexer(io.Discard, "constexprkept.lsl", []byte(src), nil)
		if code := lex.parse(); code != 0 {
			t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
		}
		seen := map[Node]int{}
		lex.script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
			seen[n]++
			return true
		})
		for n, c := range seen {
			if c != 1 {
				t.Errorf("noopt=%v: node %T appears %d times in the tree", noopt, n, c)
			}
		}
		if shared := lex.script.SharedNodes(); len(shared) != 0 {
			t.Errorf("noopt=%v: SharedNodes() reports %d shared node(s): %v", noopt, len(shared), shared)
		}
	}
}
