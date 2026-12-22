package script

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/quark-idlemind/elsl/script/lslmath"
)

// These are used
var (
	NodeInterface            Node
	NumericConstantInterface NumericConstant
	ExpressionInterface      Expression
	StatementInterface       Statement
)

// formatMu serializes whole-script renders.  It once covered the layout
// vars too; those are per-compile values now (see emitLayout) and this lock
// is down to its one remaining job, emitGlobalInit -- the last piece of
// render state that is still package-level and still TOGGLED mid-render.
// Its comment says why that flag cannot simply be read from the tree.
var formatMu sync.Mutex

// Inherit copies standard values from t to n if they are not already set in n.
func Inherit(t, n Node) {
	if n.Parent() == nil {
		n.SetParent(t.Parent())
	}
	tyy := t.YY()
	yy := n.YYp()
	if yy.line == 0 && yy.column == 0 && yy.file == "" {
		yy.line = tyy.line
		yy.column = tyy.column
		yy.file = tyy.file
	}
	if yy.scope == nil {
		yy.scope = tyy.scope
	}
	if yy.lex == nil {
		yy.lex = tyy.lex
	}
}

func Replace(t, n Node) bool {
	Inherit(t, n)
	parent := t.Parent()
	if parent.Replace(t, n) {
		// n's own parent is set by Inherit; walk only n's subtree to fix
		// any descendant pointers that came in pointing somewhere stale.
		n.SetParent(parent)
		reparent(n)
		return true
	}
	t.YYp().Errorf(E7035, "Replace %T, %T (%v) failed\n%v", t, n, t.Parent(), callStack())
	return false
}

func reparent(n Node) {
	n.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		if len(chain) > 0 {
			n.SetParent(chain[len(chain)-1])
		}
		return true
	})
}

func nilClone(n Node) Node {
	if n == nil {
		return nil
	}
	return n.Clone()
}

// dupForSlot returns a fresh copy of an expression a lowering is about to store
// into a SECOND slot of the tree it builds.
//
// A slice lowers to a call that mentions the sliced variable more than once --
// `L[i] = v` becomes `L = llListReplaceList(L, [v], i, i)` -- and the obvious
// way to write that puts ONE node into two (or three) slots.  A Node carries a
// single .parent, so the pass that rewrites or reparents it through one use
// silently changes the other, and the damage surfaces far from the cause
// ("One node, one parent", Documentation/OptimizerSafety.md).  The string
// replace arm hit exactly that: an index temp was patched into one slot and
// the original expression stayed in the other, emitting a name SL rejects.
//
// Copying is free -- these are compile-time nodes and the emitted TEXT is
// identical either way -- and it is only ever applied to a slot that would
// otherwise re-use a node, never to one that introduces a new evaluation.  The
// double EVALUATION a duplicated index causes is a separate question, settled
// before this point by HoistSliceAssignIndices and the E2017/E2020 refusals.
func dupForSlot(e Expression) Expression {
	if e == nil {
		return nil
	}
	return e.Clone().(Expression)
}

type nodeComparer interface {
	compareNode(o Node) []string
}

func nilCompareNodes(n, o Node) []string {
	switch {
	case n == nil && o == nil:
		return nil
	case n == nil || o == nil:
		return []string{"nil vs non-nil"}
	}
	if nc, ok := n.(nodeComparer); ok {
		return nc.compareNode(o)
	}
	if n.String() != o.String() {
		return []string{fmt.Sprintf("(line %d): %q != %q", n.YY().line, n.String(), o.String())}
	}
	return nil
}

// isConstExpr reports whether e is a compile-time CONSTANT EXPRESSION: built
// from literals, operators, casts and compile-time-foldable builtins, with
// nothing in it that has to wait for the script to run.
//
// This is a different question from isConstant, which asks whether e IS a
// constant value -- a literal, or an aggregate of them.  isConstant is the
// right question wherever a literal has to be emitted (a global initializer,
// an element of a list SL will build at load time).  isConstExpr is the right
// question for `$const`, whose value is emitted nowhere: the name is replaced
// by the expression at each use, so anything the author could have written at
// the use site is a legal const.
//
// The two differ on exactly the expressions that ARE constant but have no
// literal spelling, which is what `$const` was refusing:
//
//	$const A = 512.0 / 303.0;    no float32 literal denotes the double (D46)
//	$const K = (key)"...";       folding to a string would drop the key type
//	$const B = <210.0/255.0, 1.0, 1.0>;   the same, per component
//
// constEval is still asked first everywhere, and still folds everything it
// can; this only decides what happens to what it hands back unfolded.  Leaving
// such a const in source form is not a missed fold: the expression reaches
// each use site as if the author had typed it there, where the ordinary D46
// boundary folds (foldFloatBoundary, constTypecast) narrow it if and only if
// SL would.  Folding it HERE would narrow at a boundary SL does not have --
// a $const is not a slot, nothing is stored, and floatSubstSafe already
// records that substituting arithmetic where a narrowing is expected is the
// unsafe direction.
//
// What it must keep refusing is anything reaching a variable, a runtime value
// or a call that is not folded at compile time -- `$const A = llGetTime();`
// stays E0008.
// isConstNumExpr is isConstExpr for a vector or rotation COMPONENT, which must
// also be a number: isConstant carries the same rule through isNumber, and
// without it `$const V = <"a", 1, 2>;` would become a legal const.  The test is
// on the TYPE rather than on the node kind, since a component may now be an
// unfolded arithmetic expression.
func isConstNumExpr(e Expression) bool {
	if !isConstExpr(e) {
		return false
	}
	switch e.GetType() {
	case FLOAT, INTEGER:
		return true
	}
	return false
}

func isConstExpr(e Expression) bool {
	switch t := e.(type) {
	case nil:
		return false
	case *IntConstant, *FloatConstant, *StringConstant:
		return true
	case *LineConstant:
		// __LINE__ is a compile-time integer, so it is a constant EXPRESSION even
		// though isConstant refuses it as a literal: `$const L = __LINE__;` and
		// `$enum (A = __LINE__ ...)` both worked before P1/U5 because the parser
		// handed them an *IntConstant, and this is what keeps them working.
		return true
	case *CompoundExpression:
		return isConstExpr(t.Expr)
	case *Vector:
		return isConstNumExpr(t.X) && isConstNumExpr(t.Y) && isConstNumExpr(t.Z)
	case *Quaternion:
		return isConstNumExpr(t.X) && isConstNumExpr(t.Y) &&
			isConstNumExpr(t.Z) && isConstNumExpr(t.S)
	case *List:
		for _, x := range t.Exprs {
			// isConstant's rule, and LSL's: a list cannot hold a list.  The
			// grammar reports that (E0016); refusing it here as well keeps
			// E3022 saying what it says today about the same input.
			if x.GetType() == LIST || !isConstExpr(x) {
				return false
			}
		}
		return true
	case *Typecast:
		return isConstExpr(t.Value)
	case *Prefix:
		switch t.Op {
		case '-', '~', '!':
			return isConstExpr(t.Right)
		}
		return false
	case *Binop:
		// The operator whitelist is what keeps an assignment out: `$const A =
		// (b = 1);` is a write to a variable however constant its right side
		// looks.  '.' is excluded because a component of a constant vector is
		// already folded by the parser (a $const is not an lvalue, so an
		// unfolded one would emit `<1,2,3>.x`, which SL rejects).
		switch t.Op {
		case '+', '-', '*', '/', '%',
			'&', '|', '^',
			SHIFT_LEFT, SHIFT_RIGHT,
			EQ, NEQ, '<', '>', LEQ, GEQ,
			BOOLEAN_AND, BOOLEAN_OR:
			return isConstExpr(t.Left) && isConstExpr(t.Right)
		}
		return false
	case *Call:
		// Only the builtins constEvalCall folds at parse time.  Anything else
		// is a runtime value -- and if it did fold, constEval would already
		// have returned the folded constant and this would not be asked.
		return constEvalCall(t) != nil
	case *Const:
		return true
	case *LValue:
		// A reference to a $const IS a constant expression, and since P1/U3 it
		// is what a const reference looks like: the parser no longer
		// substitutes the value, so `$const B = A;` asks about the name.
		// Follow it, rather than answering yes on the strength of the source
		// kind alone -- a const whose own initializer was refused must not
		// launder that refusal into a second const.  Any other kind of name
		// (a variable, a parameter) is not constant and falls through.
		if c := constSource(t); c != nil {
			return isConstExpr(c.Value)
		}
		return false
	}
	return false
}

// constSource returns the *Const an expression names, or nil when it is not a
// reference to one.
//
// Every caller that asks "does this name a $const" goes through it, so the nil
// Source that a field accessor and a not-yet-resolved forward reference carry is
// answered in one place (ExpandConst's own arm documents both).
// The nil *LValue is real and must be answered rather than dereferenced: the
// `$_` discard marker is a typed nil handed to plainTarget, which asks this.
func constSource(e Expression) *Const {
	lv, ok := e.(*LValue)
	if !ok || lv == nil || lv.Source == nil {
		return nil
	}
	c, _ := lv.Source.Node.(*Const)
	return c
}

// constDeref returns the VALUE a $const reference names, cloned, or e itself
// when e is not one.
//
// It is for a consumer that runs before ExpandConst and needs the value's SHAPE
// rather than its constancy -- a stencil formal materialized at its declared
// slot is the case (stencilSlotFold): constEval answers "is this a constant"
// and declines a component that has no float32 literal, which is precisely the
// case the slot fold exists to handle.  Before P1/U3 the parser had already
// substituted, so these consumers were handed the shape; this hands it to them.
//
// The result is CLONED for the reason lookupConst cloned and ExpandConst still
// does: the caller stores it in the tree, and the *Const's own Value node must
// not acquire a second parent.  The loop follows a chain of consts, which is
// finite because a $const can only name one declared before it.
func constDeref(e Expression) Expression {
	for c := constSource(e); c != nil; c = constSource(e) {
		e = cloneExpr(c.Value)
	}
	return e
}

// constShape returns what a $const holds in the form a consumer that switches
// on the value's KIND needs: the evaluated value when it evaluates, and the
// stored expression when it does not.
//
// P1/U4 made a $const store the expression the author wrote rather than the
// value constEval derived from it, so a consumer asking "is this const a list"
// or "which component is .x" now meets a *Binop, a *Typecast, a *Prefix or an
// *LValue where the parser used to hand it a literal.  This is the
// evaluate-on-demand half of that storage, and asking it is not optional for a
// consumer whose answer is a KIND: `$const T = "ab" + "cd"; ... T[0]` resolves
// its slice type from the value's node TYPE, and a *Binop is neither a *List nor
// a *StringConstant however constant it is.  Measured: with the three call sites
// reading .Value again, that slice, `$const L1 = L0; ... L1[1]` and
// `$const V1 = V0; ... V1.y` are all E1052 "not a variable", in both modes.
//
// The fallback to the stored expression is what keeps a constant expression with
// no VALUE usable, and it is the case the fallback at grammar.y's $const
// productions was originally built for: a vector component with no float32
// literal (D46) is still a component, and lookupConstComponent evaluates it at
// double precision itself.
//
// It does not clone.  Every caller INSPECTS -- a type switch, a component read,
// a GetType -- and none stores the result in the tree.  A caller that stores
// must clone, which is what cloneExpr in ExpandConst and constDeref do.
func constShape(c *Const) Expression {
	if c == nil {
		return nil
	}
	if v := constEval(c.Value); v != nil {
		return v
	}
	if l := constListValue(c.Value); l != nil {
		return l
	}
	return c.Value
}

// constListValue evaluates a list-valued constant EXPRESSION to the *List
// literal it denotes.  It returns nil for anything that is not one, including a
// bare literal -- constEval already answers for that, through foldContainer.
//
// constEval will NOT do this, and the asymmetry is deliberate rather than an
// oversight.  Its *Binop arm keeps the *IntConstant / *FloatConstant /
// *StringConstant / *Vector / *Quaternion that foldBinop returns and drops the
// *List foldBinop has just built, because mathBinop and ExpandConst store what
// constEval returns INTO the tree: materialising a list there would route a
// folded list to the PRINTER by a new path, changing what an ordinary constant
// list expression emits as.  That is the question C79 declined to answer --
// `llList2CSV((list)1 + 2 + 3)` is what ships -- and RewriteListLiterals, S19
// and C62 all have opinions on it.  C84 is the same gap seen from the other
// side, in const evaluation, where nothing prints.
//
// So the materialisation lives here, reached only from constShape, whose
// contract is that every caller INSPECTS the shape and none stores it.  It is
// required from P1/U7 on: doBinop no longer folds, so `$const L = [1,2] + [3];`
// stores a *Binop in EVERY mode, and the three consumers that switch on the
// value's kind -- newLValue's *Const arm, checkSlice's, lookupConstComponent --
// answered E1052 "not a variable list" for it.  Before U7 only --noopt reached
// that; U7 would otherwise have shipped it as the default.
//
// The evaluation itself is constListChain's, which already recognizes exactly
// this shape for HoistNonConstGlobalInits and answers nil for an opaque operand,
// a non-constant element or a nested list.  What is added here are the two
// wrappers it does not see through, since a $const stores what the author wrote:
// the parenthesis of `([1,2] + [3])` and the name of `$const L2 = L1;`.
func constListValue(e Expression) *List {
	switch t := e.(type) {
	case *List:
		// constEval's foldContainer owns the literal; answering here as well
		// would only duplicate it, and constListChain refuses it too.
		return nil
	case *CompoundExpression:
		return constListValue(t.Expr)
	case *LValue:
		if c := constSource(t); c != nil {
			return constListValue(c.Value)
		}
		return nil
	case *Binop:
		// The concatenation itself, done here rather than by constListChain
		// because flattenListChain answers nil for an opaque operand and a
		// $const REFERENCE is opaque to it: `$const L1 = L0 + [3];` stores a
		// *Binop whose left operand is an *LValue.  Recursing through
		// constListOperand follows the name; the concatenation is still
		// foldBinop's, so the nested-list refusal and the element rules are the
		// ones every other caller gets.
		if t.Op != '+' {
			return nil
		}
		left := constListOperand(t.Left)
		right := constListOperand(t.Right)
		if left == nil || right == nil {
			return nil
		}
		if l, isList := foldBinop(t.yy, '+', left, right).(*List); isList && isConstant(l) {
			return l
		}
		return nil
	}
	return constListChain(e)
}

// constListOperand returns the constant value of one operand of a list
// concatenation, which may be a list or the scalar being appended to one, or nil
// when the operand is not constant.
func constListOperand(e Expression) Expression {
	if l := constListValue(e); l != nil {
		return l
	}
	if v := constEval(e); v != nil && isConstant(v) {
		return v
	}
	if isConstant(e) {
		return e
	}
	return nil
}

func isConstant(v interface{}) bool {
	switch t := v.(type) {
	case *FloatConstant:
	case *IntConstant:
	case *StringConstant:
		//	case *Typecast:
		//		return isConstant(t.Value)
	case *Vector:
		switch {
		case !isConstant(t.X):
		case !isConstant(t.Y):
		case !isConstant(t.Z):
		case !isNumber(t.X):
		case !isNumber(t.Y):
		case !isNumber(t.Z):
		default:
			return true
		}
		return false
	case *Quaternion:
		switch {
		case !isConstant(t.X):
		case !isConstant(t.Y):
		case !isConstant(t.Z):
		case !isConstant(t.S):
		case !isNumber(t.X):
		case !isNumber(t.Y):
		case !isNumber(t.Z):
		case !isNumber(t.S):
		default:
			return true
		}
		return false
	case *List:
		for _, e := range t.Exprs {
			if e.GetType() == LIST {
				return false
			}
			if !isConstant(e) {
				return false
			}
		}
		return true
	case *Const:
	default:
		return false
	}
	return true
}

func isNumeric(v interface{}) KeyWord {
	switch v.(type) {
	case *FloatConstant:
		return FLOAT
	case *IntConstant:
		return INTEGER
	default:
		return 0
	}
}

// nullUUID is the LSL NULL_KEY value; a key equal to it is falsy.
const nullUUID = "00000000-0000-0000-0000-000000000000"

func isFalse(v Node) (b bool) {
	switch t := v.(type) {
	case *FloatConstant:
		return t.Val == 0
	case *IntConstant:
		return t.Val == 0
	case *StringConstant:
		return t.Val == ""
	case *Typecast:
		// (key)string is falsy when the decoded value is empty or NULL_KEY.
		// Any other key value requires UUID validation; be conservative (unknown).
		if t.Type == LLKEY {
			if sc, ok := t.Value.(*StringConstant); ok {
				val := decodeLSLString(sc.Val)
				return val == "" || val == nullUUID
			}
		}
		return false
	case *List:
		return len(t.Exprs) == 0
	case *CompoundExpression:
		return isFalse(t.Expr)
	case *Binop:
		switch t.Op {
		case BOOLEAN_AND:
			return isFalse(t.Left) || isFalse(t.Right)
		case BOOLEAN_OR:
			return isFalse(t.Left) && isFalse(t.Right)
		}
		return false
	default:
		return false
	}
}

func isTrue(v Node) (b bool) {
	switch t := v.(type) {
	case *FloatConstant:
		return t.Val != 0
	case *IntConstant:
		return t.Val != 0
	case *StringConstant:
		return t.Val != ""
	case *Typecast:
		// (key)string: never claim truthy -- we'd need UUID validation to be sure.
		// The isFalse case handles the NULL_KEY / empty cases explicitly.
		return false
	case *List:
		return len(t.Exprs) != 0
	case *CompoundExpression:
		return isTrue(t.Expr)
	case *Binop:
		switch t.Op {
		case BOOLEAN_AND:
			return isTrue(t.Left) && isTrue(t.Right)
		case BOOLEAN_OR:
			return isTrue(t.Left) || isTrue(t.Right)
		}
		return false
	default:
		return false
	}
}

// isListContext reports whether n is converted directly into a list element
// (`[n]`, `(list)n`, `L + n`, `n + L`, `L += n`), where LSL preserves the
// runtime type tag (TYPE_KEY vs TYPE_STRING).
func isListContext(n Node) bool {
	switch t := sameValueRoot(n).Parent().(type) {
	case *List:
		return true
	case *Typecast:
		return t.Type == LIST
	case *Binop:
		return (t.Op == '+' || t.Op == ADD_ASSIGN) && t.GetType() == LIST
	}
	return false
}

// replaceKeyAware replaces lv with val. When lv has LLKEY type and val is a
// StringConstant, wraps val in a (key) cast in contexts where LLKEY and STRING
// behave differently: boolean conditions (key truthiness treats NULL_KEY as
// falsy) and list construction (elements carry TYPE_KEY vs TYPE_STRING).  A
// constant still inside an inlined parameter's LValue is one too: it prints bare.
func replaceKeyAware(lv *LValue, val Expression) bool {
	if lv.Type == LLKEY {
		if c, ok := unwrapInlineExpr(val).(*StringConstant); ok && (isBoolContext(lv) || isListContext(lv)) {
			return Replace(lv, &Typecast{yy: lv.yy, Type: LLKEY, Value: c})
		}
	}
	return Replace(lv, val)
}

func isNumber(e Expression) bool {
	return isNumeric(e) != 0
}

// toFloat gives float type to a vector or rotation component written as an
// integer constant (`<16777217, 0, 0>`).  A component is a float32 slot, so
// the value the runtime holds there is the NARROWED one -- see floatSlotConst.
// IntConstant.Float() is the un-narrowed widening used by mixed-type
// arithmetic, which is not a store and must stay exact.
func toFloat(e Expression) Expression {
	if !isNumber(e) {
		return e
	}
	if ic, ok := e.(*IntConstant); ok {
		return floatSlotConst(ic)
	}
	return e.(NumericConstant).Float()
}

func globalEval(e Expression) Expression {
	switch t := e.(type) {
	case *List:
		// Evaluate every element before writing any back: a list that fails
		// part way must be left as it was, not with its earlier elements
		// already rewritten (G2.7.2).
		exprs := make([]Expression, len(t.Exprs))
		for i, v := range t.Exprs {
			ne := globalEval(v)
			if ne == nil {
				return nil
			}
			if _, ok := ne.(*List); ok {
				return nil
			}
			exprs[i] = ne
		}
		t.Exprs = exprs
		return t
	case *Vector:
		v := &Vector{
			yy: t.YY(),
			X:  globalEval(t.X),
			Y:  globalEval(t.Y),
			Z:  globalEval(t.Z),
		}
		if isNumber(v.X) && isNumber(v.Y) && isNumber(v.Z) {
			return v
		}
	case *Quaternion:
		q := &Quaternion{
			yy: t.YY(),
			X:  globalEval(t.X),
			Y:  globalEval(t.Y),
			Z:  globalEval(t.Z),
			S:  globalEval(t.S),
		}
		if isNumber(q.X) && isNumber(q.Y) && isNumber(q.Z) && isNumber(q.S) {
			return q
		}
	case *IntConstant, *FloatConstant, *StringConstant:
		return t
	case *Slice:
		if t.Type != STRING {
			return nil
		}
		sc, ok1 := t.LHS.(*StringConstant)
		if !ok1 {
			return nil
		}
		startEval := globalEval(t.Start)
		if startEval == nil {
			return nil
		}
		si, ok2 := startEval.(*IntConstant)
		if !ok2 {
			t.Start.YYp().Errorf(E2023, "indicies must be integers: %v", t.Start)
			return nil
		}
		stopEval := globalEval(t.Stop)
		if stopEval == nil {
			return nil
		}
		ei, ok3 := stopEval.(*IntConstant)
		if !ok3 {
			t.Stop.YYp().Errorf(E2024, "indicies must be integers: %v", t.Stop)
			return nil
		}
		s, e := si.Val, ei.Val
		runes := []rune(decodeLSLString(sc.Val))
		n := int32(len(runes))
		if s < 0 {
			s += n
		}
		if e < 0 {
			e += n
		}
		if s < 0 || s >= n || e < 0 || e >= n {
			t.yy.Errorf(E2025, "index out of range")
			return nil
		}
		if s > e {
			t.yy.Errorf(E2026, "index out of order")
			return nil
		}
		return &StringConstant{yy: t.yy, Val: encodeLSLString(string(runes[s : e+1]))}
	case *CompoundExpression:
		return globalEval(t.Expr)
	case *Prefix:
		e := globalEval(t.Right)
		if e == nil {
			return e
		}
		switch t.Op {
		case '-':
			switch tt := e.(type) {
			case *IntConstant:
				return &IntConstant{yy: t.yy, Val: -tt.Val}
			case *FloatConstant:
				return &FloatConstant{yy: t.yy, Val: -tt.Val}
			}
			return negateContainer(t.yy, e)
		case '~':
			switch tt := e.(type) {
			case *IntConstant:
				return &IntConstant{yy: t.yy, Val: ^tt.Val}
			}
			return nil
		}
		return nil
	case *VariableDecl:
		// A copy: the caller places the result in the tree, and one node may
		// have only one parent (G2.7.1).  Not evaluated, which is what keeps
		// a cyclic pair of globals from recursing (G2.7.3).
		if t.Value == nil {
			return nil
		}
		return t.Value.Clone().(Expression)
	case *Binop:
		left := globalEval(t.Left)
		right := globalEval(t.Right)
		if right == nil || left == nil {
			return nil
		}
		switch tt := foldBinop(t.yy, t.Op, left, right).(type) {
		case *IntConstant, *FloatConstant, *StringConstant:
			return tt
		case *Vector, *Quaternion, *List:
			if isConstant(tt) {
				return tt
			}
		}
	case *LValue:
		src := t.yy.Lookup(t.Name)
		if src == nil {
			return nil
		}
		return globalEval(src.Node)
	}
	return nil
}

// unwrapInlineExpr follows the .Expr overlay that the inliner sets on a
// substituted parameter LValue -- possibly a chain of them from nested
// inlining -- plus any CompoundExpression wrappers, returning the underlying
// substituted expression.  A bare variable (Expr == nil) is returned as-is.
func unwrapInlineExpr(e Expression) Expression {
	for {
		switch t := e.(type) {
		case *LValue:
			if t.Expr == nil {
				return e
			}
			e = t.Expr
		case *CompoundExpression:
			e = t.Expr
		default:
			return e
		}
	}
}

// sameValueRoot returns the outermost node that stands for the same value as n.
// It looks through what unwrapInlineExpr does, from the inside out: parentheses,
// and the LValue of an inlined parameter whose argument is n.  Its parent is
// what consumes the value, so a test of how n is used must start there and not
// at n.Parent().
func sameValueRoot(n Node) Node {
	for {
		switch p := n.Parent().(type) {
		case *LValue, *CompoundExpression:
			n = p
		default:
			return n
		}
	}
}

// fieldAccessOf returns the component access (v.x) whose base is lv, or nil.
// When v is the argument of an inlined parameter p, the base of `p.x` is p's
// LValue.  A pass about to put a literal in place of v must ask this, not
// lv.Parent(), or it emits "<1,2,3>.x", which LSL rejects.
func fieldAccessOf(lv *LValue) *Binop {
	n := sameValueRoot(lv)
	if p, ok := n.Parent().(*Binop); ok && p.Op == '.' && Node(p.Left) == n {
		return p
	}
	return nil
}

// constEvalCall folds calls to pure builtins whose compile-time value is
// certain, so $const initializers -- resolved at parse time, before the
// optimizer's foldConstCall machinery -- can use them:
//
//	const SEP = llChar(1);
//	const BEL = llOrd("\a"...) ...
//
// llChar follows the optimizer's fold exactly (llChar(0) is "", and
// llCharString yields U+FFFD for the code points SL will not make).  A result
// elslc will not put in a string literal (tab, CR -- see stringLiteralSafe)
// does not fold; use a computed global instead, which lowers to a runtime
// llChar via the $init hoist.
func constEvalCall(c *Call) Expression {
	switch c.Name {
	case "llChar":
		if len(c.Parameters) != 1 {
			return nil
		}
		n, ok := getIntConstant(c.Parameters[0])
		if !ok {
			return nil
		}
		var v string
		if n != 0 {
			v = llCharString(n)
		}
		if !stringLiteralSafe(v) {
			return nil
		}
		return &StringConstant{yy: c.yy, Val: encodeLSLString(v)}
	case "$len", "llStringLength", "llGetListLength":
		// The length of a constant string (in code points, as SL counts
		// them, and as the ExpandLen and llStringLength folds do) or of a
		// constant list.  Only the matching operand type folds: $len of an
		// integer is E4037 later, and a non-constant operand is not a
		// constant.
		if len(c.Parameters) != 1 {
			return nil
		}
		v := constEval(c.Parameters[0])
		switch x := v.(type) {
		case *StringConstant:
			if c.Name == "llGetListLength" {
				return nil
			}
			return &IntConstant{yy: c.yy, Val: int32(utf8.RuneCountInString(decodeLSLString(x.Val)))}
		case *List:
			if c.Name == "llStringLength" {
				return nil
			}
			return &IntConstant{yy: c.yy, Val: int32(len(x.Exprs))}
		}
		return nil
	case "llOrd":
		if len(c.Parameters) != 2 {
			return nil
		}
		str, ok1 := getConstString(c.Parameters[0])
		pos, ok2 := getIntConstant(c.Parameters[1])
		if !ok1 || !ok2 {
			return nil
		}
		runes := []rune(str)
		p := int(pos)
		if p < 0 {
			p += len(runes) // SL indexes negatives from the end
		}
		if p < 0 || p >= len(runes) {
			return &IntConstant{yy: c.yy, Val: 0}
		}
		return &IntConstant{yy: c.yy, Val: int32(runes[p])}
	}
	return nil
}

// negateContainer folds unary minus over a constant vector or rotation by
// negating each component, returning nil for anything else -- including a
// container with one component that does not reduce to a number, since a
// PARTLY negated container is a wrong value, not a missed optimization.
//
// The fold exists because `-<1,2,3>` is a *Prefix over a container and the
// evaluators only ever negated a scalar, so it folded nowhere: a `$const` kept
// the minus in source form, a global initializer was hoisted into state_entry
// as non-constant, and a stencil formal was refused outright although 3.3
// promises it the constant rules of a `$const` (C77).
//
// e may be UNFOLDED: each component is put through constEval here rather than
// assumed constant, so the Rewrite caller can hand over the raw operand and
// the constancy test lives in one place.  constEval's and globalEval's own
// callers pass an operand they have already reduced, where that step is the
// isConstant fast path and costs nothing.
//
// Safety rests on three points.
//
//   - Componentwise IS what SL does.  Measured in world: `-<0.0,1.0,2.0>` and
//     `<-0.0,-1.0,-2.0>` print the same bytes through `(string)` and through
//     llList2CSV, and so do the four-component forms.  A rotation negates all
//     four components; SL's compiler accepts it.
//   - The SIGN OF ZERO is preserved, and must be.  It is observable two ways,
//     both measured in world: `(string)` prints "-0.00000" for a negative-zero
//     component, and llAtan2 follows IEEE -- llAtan2(-0.0, -1) is -3.141593
//     where llAtan2(0.0, -1) is 3.141593 -- so the sign reaches a computed
//     VALUE and not only a printed one.  `==` and llListFindList are blind to
//     it, so equality is not the test.  The negation is applied to the float
//     VALUE (toFloat first), never to an integer spelling, because negating
//     the integer 0 of `<0,1,2>` would give +0.0 and lose the sign.
//     FloatConstant.String spells the result "-0.0", and mathFloat's narrowing
//     back to an integer spelling already refuses a negative zero.
//   - No new rounding.  IEEE negation only flips the sign bit, so a
//     float32-exact component stays float32-exact and there is no store to
//     narrow at -- the components of the operand are already the values their
//     slots hold.  It also cannot conflate -0.0 with a nonzero negative that
//     merely rounds to zero: -1e-7 stays -1e-7, which `(string)` prints
//     "0.00000" where a genuine -0.0 prints "-0.00000" (D6).
//
// Every component is a FRESH node, so nothing is shared between the operand
// and the result (T34).
func negateContainer(yy yySymType, e Expression) Expression {
	neg := func(c Expression) Expression {
		v := constEval(c)
		if v == nil {
			return nil
		}
		f, ok := toFloat(v).(*FloatConstant)
		if !ok {
			return nil
		}
		return &FloatConstant{yy: yy, Val: -f.Val}
	}
	var n Expression
	switch t := e.(type) {
	case *Vector:
		x, y, z := neg(t.X), neg(t.Y), neg(t.Z)
		if x == nil || y == nil || z == nil {
			return nil
		}
		n = &Vector{yy: yy, X: x, Y: y, Z: z}
	case *Quaternion:
		x, y, z, s := neg(t.X), neg(t.Y), neg(t.Z), neg(t.S)
		if x == nil || y == nil || z == nil || s == nil {
			return nil
		}
		n = &Quaternion{yy: yy, X: x, Y: y, Z: z, S: s}
	default:
		return nil
	}
	reparent(n)
	return n
}

// foldContainer evaluates the elements of a vector, rotation or list literal
// and rebuilds it, returning nil when any element does not reduce to a
// constant.  kind selects which container to rebuild.
//
// It is needed because the parser no longer folds as it builds under
// #pragma no-optimize (see doBinop): `<1, 3 - 1, 3>` now reaches the constant
// evaluators as a Vector holding a *Binop, where it used to arrive already
// folded.  constEval's callers do not treat "did not reduce" as a missed
// optimization -- newConst reports E0008 "consts must be constants", and
// HoistNonConstGlobalInits moves the initializer into state_entry -- so
// without this a no-optimize compile rejects a $const that an optimized one
// accepts.
//
// A container whose elements are ALREADY constant never gets here: constEval
// returns it unchanged from its isConstant fast path.
func foldContainer(yy yySymType, elems []Expression, kind KeyWord) Expression {
	folded := make([]Expression, len(elems))
	for i, e := range elems {
		v := constEval(e)
		if v == nil {
			return nil
		}
		folded[i] = v
	}
	var n Expression
	switch kind {
	case VECTOR, QUATERNION:
		// A component is a float32 slot, so an integer result is narrowed to
		// the value the slot holds -- the same toFloat the grammar applies
		// when it builds the literal, so a folded component is spelled exactly
		// as an unfolded one would have been.
		for i, v := range folded {
			folded[i] = toFloat(v)
		}
		if kind == VECTOR {
			n = &Vector{yy: yy, X: folded[0], Y: folded[1], Z: folded[2]}
		} else {
			n = &Quaternion{yy: yy, X: folded[0], Y: folded[1], Z: folded[2], S: folded[3]}
		}
	default:
		n = &List{yy: yy, Exprs: folded}
	}
	// isConstant carries the per-kind element rules -- vector and rotation
	// components must be numbers, a list must not contain a list -- so the
	// rebuilt container is offered to it rather than re-deriving them here.
	if !isConstant(n) {
		return nil
	}
	reparent(n)
	return n
}

func constEval(e Expression) Expression {
	if isConstant(e) {
		return e
	}
	switch t := e.(type) {
	case *IntConstant, *FloatConstant, *StringConstant:
		return t
	case *LineConstant:
		// The value a __LINE__ stands for is known from the parse onward, so
		// every consumer that wants one gets it -- a $const initializer, an $enum
		// start value, a folded operand -- while the tree keeps the spelling
		// until ExpandLen.  A FRESH node, because callers store the result in the
		// tree and the LineConstant is still in it (one node, one parent).
		return &IntConstant{yy: t.yy, Val: t.Val}
	case *CompoundExpression:
		return constEval(t.Expr)
	case *Prefix:
		e := constEval(t.Right)
		if e == nil {
			return e
		}
		switch t.Op {
		case '-':
			switch tt := e.(type) {
			case *IntConstant:
				return &IntConstant{yy: t.yy, Val: -tt.Val}
			case *FloatConstant:
				return &FloatConstant{yy: t.yy, Val: -tt.Val}
			}
			return negateContainer(t.yy, e)
		case '~':
			switch tt := e.(type) {
			case *IntConstant:
				return &IntConstant{yy: t.yy, Val: ^tt.Val}
			}
			return nil
		}
		return nil
	case *Const:
		return constEval(t.Value)
	case *LValue:
		// A $const reference, which since P1/U3 is how one reaches any
		// consumer that runs before ExpandConst: the parser used to substitute
		// the value here, so `$const B = A + 1;`, an $enum start value, a
		// stencil argument and a global initializer all met a literal.  Now
		// they meet the name, and this is what evaluates it.
		//
		// The result is CLONED.  constEval returns its argument unchanged when
		// it is already constant, so without the clone this hands out the
		// *Const's own Value node, and a caller that stores it in the tree
		// (stencilFoldList, foldContainer, the $const productions) puts one
		// node in two places -- the shared-node class bbcef29 and C73 were
		// both filed for.  Cloning HERE rather than at each caller is the same
		// choice ExpandConst makes with cloneExpr.
		//
		// Only a *Const is followed.  A variable is not constant however
		// constant its initializer looks: the commented-out arm below records
		// what happens when that line is crossed.
		if c := constSource(t); c != nil {
			if v := constEval(c.Value); v != nil {
				return cloneExpr(v)
			}
		}
		return nil
	case *Call:
		return constEvalCall(t)
	case *Vector:
		return foldContainer(t.yy, []Expression{t.X, t.Y, t.Z}, VECTOR)
	case *Quaternion:
		return foldContainer(t.yy, []Expression{t.X, t.Y, t.Z, t.S}, QUATERNION)
	case *List:
		return foldContainer(t.yy, t.Exprs, LIST)
	case *VariableDecl:
		// A copy: the caller places the result in the tree, and one node may
		// have only one parent (G2.7.1).  Not evaluated, which is what keeps
		// a cyclic pair of globals from recursing (G2.7.3).
		if t.Value == nil {
			return nil
		}
		return t.Value.Clone().(Expression)
	case *Binop:
		// Special case: constant vector/quaternion field access, e.g. <1,2,3>.x
		// The right side is an *LValue field name, not a constant, so handle
		// before the generic constEval(right) path.
		if t.Op == '.' {
			if lv, ok := t.Right.(*LValue); ok {
				left := constEval(t.Left)
				if left == nil && isConstant(t.Left) {
					left = t.Left
				}
				if left == nil {
					// An inline-substituted parameter used as a field base is an
					// LValue whose .Expr overlay carries the argument.  See
					// through it (possibly a chain of overlays from nested
					// inlining) so a constant vector/rotation argument folds --
					// otherwise the substitution leaves invalid LSL like
					// "<1,2,3>.x" (the base of a component access must be an
					// addressable variable).
					if u := unwrapInlineExpr(t.Left); u != nil {
						if left = constEval(u); left == nil && isConstant(u) {
							left = u
						}
					}
				}
				var comp Expression
				switch vec := left.(type) {
				case *Vector:
					switch lv.Name {
					case "x":
						comp = vec.X
					case "y":
						comp = vec.Y
					case "z":
						comp = vec.Z
					}
				case *Quaternion:
					switch lv.Name {
					case "x":
						comp = vec.X
					case "y":
						comp = vec.Y
					case "z":
						comp = vec.Z
					case "s":
						comp = vec.S
					}
				}
				if comp != nil {
					c := constEval(comp)
					if c == nil {
						c = comp
					}
					// Vector/rotation components are always float in LSL.
					// Restore FloatConstant if Optimize1 narrowed to int.
					// A component is a float32 slot, so restore the value the
					// slot holds, not the exact int (floatSlotConst).
					switch ic := c.(type) {
					case *IntConstant:
						return floatSlotConst(ic)
					case *FloatConstant:
						return c
					}
				}
			}
		}
		// == / != between key and string constants compares the underlying text.
		// A `(key)"literal"` is deliberately left unfolded by constTypecast
		// (folding it to a bare string would drop the key type tag that
		// type-strict list ops like llListFindList rely on), so the generic
		// constEval below returns nil for it and a comparison such as
		// `(key)"..." == NULL_KEY` never folds -- shipping a dead branch for the
		// idiomatic `$inline key` helper.  For == / != only it is safe to unwrap
		// the cast and compare the text; this does NOT touch constTypecast, so
		// list/other contexts still see the tagged `(key)"..."`.
		if t.Op == EQ || t.Op == NEQ {
			if ls, lok := keyOrStringConst(t.Left); lok {
				if rs, rok := keyOrStringConst(t.Right); rok {
					val := int32(0)
					if (t.Op == EQ) == (ls == rs) {
						val = 1
					}
					return &IntConstant{yy: t.yy, Val: val}
				}
			}
		}
		right := constEval(t.Right)
		left := constEval(t.Left)
		if !isConstant(left) || !isConstant(right) {
			return nil
		}
		switch tt := foldBinop(t.yy, t.Op, left, right).(type) {
		case *IntConstant, *FloatConstant, *StringConstant:
			return tt
		case *Vector, *Quaternion:
			return tt
		default:
		}
	case *Typecast:
		return constTypecast(t)
		// This apparently isn't needed.  It causes a problem where:
		//	integer i = 1;
		//	llOwnerSay(string(i));
		// becomes:
		//	llOwnerSay("1")
		// because i's initial value is a constant.
		//
		// case *LValue:
		// 	src := t.yy.Lookup(t.Name)
		// 	if src == nil {
		// 		return nil
		// 	}
		// 	return globalEval(src.Node)
	case *Slice:
		if t.Type != STRING {
			return nil
		}
		sc, ok1 := t.LHS.(*StringConstant)
		if !ok1 {
			return nil
		}
		startEval := constEval(t.Start)
		si, ok2 := startEval.(*IntConstant)
		if !ok2 {
			return nil
		}
		stopEval := constEval(t.Stop)
		ei, ok3 := stopEval.(*IntConstant)
		if !ok3 {
			return nil
		}
		s, e := si.Val, ei.Val
		runes := []rune(decodeLSLString(sc.Val))
		n := int32(len(runes))
		if s < 0 {
			s += n
		}
		if e < 0 {
			e += n
		}
		if s < 0 || s >= n || e < 0 || e >= n {
			t.yy.Errorf(E2027, "index out of range")
			return nil
		}
		if s > e {
			t.yy.Errorf(E2028, "index out of order")
			return nil
		}
		return &StringConstant{yy: t.yy, Val: encodeLSLString(string(runes[s : e+1]))}
	}
	return nil
}

// nonFiniteAsFloat32 reports whether f is NaN or +/-Infinity once narrowed
// to float32, the precision of an LSL FLOAT.  A float64 result that is
// itself finite but exceeds the float32 range (e.g. 3.0e38 + 3.0e38 =
// 6.0e38) becomes +/-Inf when stored as an LSL float constant.  A constant
// fold that would produce one -- directly or via this float32 overflow --
// bails and leaves the expression in source form (Report2 E1).
//
// The original reason was that LSL had no source token for either value.  That
// is now only half true: an infinity is emitted as `1e3000` / `((float)-1e3000)`
// in every position (T26, C46, C71), and only NaN still has no spelling
// outside a `(float)"nan"` cast.
//
// So this predicate is no longer the whole rule, and a caller must say which
// half it means.  foldFloatBoundary asks only about NaN (S21): it folds at a
// float32 STORE, where an infinity is what SL itself produces and the literal
// that denotes it round-trips through both compilers -- measured in world, the
// folded and unfolded forms print the same bytes through (string), llList2CSV
// and llDumpList2String, at both signs.  Every OTHER caller still bails on
// both, and none of them may be widened on the strength of S21: each has its
// own question to answer first.  FloatConstant.Binop materializes into a LIVE
// expression, where SL has NOT narrowed and a literal cannot denote the double
// on the stack.  replaceFloatFold (optimize-foldutil.go) folds a BUILTIN, and
// what a builtin returns for an infinite argument is a measurement about that
// builtin, not about the number -- llPow is the standing example (D28/D29,
// test-pow-nonfinite-fold), where Go and SL disagree.  Widen one of those only
// with its own evidence.
func nonFiniteAsFloat32(f float64) bool {
	g := float64(float32(f))
	return math.IsNaN(g) || math.IsInf(g, 0)
}

// slFloatToInt converts f to an int32 the way SL's Mono VM does for
// llFloor/llCeil/llRound and (integer) casts: NaN or any value outside the
// int32 range yields INT_MIN (-2147483648).  Go's out-of-range float->int
// conversion is implementation-defined (and arch-dependent), so it must not
// be used directly for these folds (Report2 E9).
//
// f is narrowed to float32 before the range check, the precision of an LSL
// FLOAT: 2147483647 (INT_MAX) is not exactly representable in float32 and
// rounds up to 2147483648.0 (2^31), one past INT_MAX, so SL's
// (integer)2147483647.0 actually yields INT_MIN, not 2147483647 (Report3,
// sl_bench/verify-int32max-float.lsl).
func slFloatToInt(f float64) int32 {
	g := float64(float32(f))
	if math.IsNaN(g) || g < -2147483648 || g >= 2147483648 {
		return -2147483648
	}
	return int32(g)
}

// slFloatToIntWide is slFloatToInt WITHOUT the float32 narrowing: the
// (integer) truncation applied directly to a double intermediate (the
// conv.i4 model).  Whether SL narrows to float32 before truncating an
// UNSTORED double is unverified; constTypecast folds (integer)(wide float
// tree) only when both models agree (D46 boundary-semantics addendum).
func slFloatToIntWide(f float64) int32 {
	if math.IsNaN(f) || f < -2147483648 || f >= 2147483648 {
		return -2147483648
	}
	return int32(f)
}

// nonFiniteFloatValue reports the value of s if it is one of the special
// forms SL's (float) string cast recognizes as Infinity/-Infinity/NaN.
// SL checks only the leading characters: any string starting with "inf"
// (after an optional leading sign), case-insensitive, becomes
// +/-Infinity regardless of what follows (e.g. "infinity", "infx",
// "infinit" all fold the same way); any string starting with "nan"
// becomes NaN, and a leading "-" does not negate it (Report3,
// sl_bench/verify-inf-nan.lsl, sl_bench/verify-inf-nan-prefix.lsl).
func nonFiniteFloatValue(s string) (float64, bool) {
	neg := false
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	ls := strings.ToLower(s)
	switch {
	case strings.HasPrefix(ls, "inf"):
		if neg {
			return math.Inf(-1), true
		}
		return math.Inf(1), true
	case strings.HasPrefix(ls, "nan"):
		// A leading "-" is not visible through (string) -- Mono's
		// float.ToString() spells every NaN "NaN" -- but it IS carried in the
		// sign bit, and llList2CSV (which formats through glibc) shows it:
		// in world, llList2CSV([(float)"-nan"]) is "-nan", not "nan"
		// (2026-07-25).  Preserve it so the constant round-trips.
		if neg {
			return math.Copysign(math.NaN(), -1), true
		}
		return math.NaN(), true
	}
	return 0, false
}

// nonFiniteLSLString renders the non-finite float values f the way Mono's
// float.ToString() does, or "" if f is finite as an LSL (float32) value.
// Go's strconv spells these "NaN"/"+Inf"/"-Inf"; Mono spells them
// "NaN"/"Infinity"/"-Infinity" (Report2 E2).  f is narrowed to float32
// first since that is the precision SL stores: a float64 value that
// overflows float32 (e.g. 6.0e38) prints as "Infinity" too.
func nonFiniteLSLString(f float64) string {
	g := float64(float32(f))
	switch {
	case math.IsNaN(g):
		return "NaN"
	case math.IsInf(g, 1):
		return "Infinity"
	case math.IsInf(g, -1):
		return "-Infinity"
	}
	return ""
}

// floatToLSLString renders f the way LSL's (string) cast does: 7 significant
// digits (Mono's float.ToString), then prec decimal places -- 6 for a lone
// float and 5 for a vector/rotation component.  It routes through the lexer's
// float2str so the "full-float" pragma can opt out of the lossy rounding and
// emit the full number instead.  lex may be nil for synthesized nodes, in which
// case full-float cannot apply but the default (SL-faithful) rounding still does.
func floatToLSLString(lex *yyLex, f float64, prec int) string {
	if lex != nil {
		return lex.float2str(f, prec)
	}
	if s := nonFiniteLSLString(f); s != "" {
		return s
	}
	// The same two steps as float2str's default, which this used to
	// approximate through a binary float (the D48 double rounding).
	return lexFixedFromG7(lslmath.FormatG7(float32(f)), prec)
}

// lslVecComp formats a numeric constant as a vector/rotation component string
// (5 decimal places; a lone (string)float cast uses 6 -- see constTypecast).
func lslVecComp(lex *yyLex, e Expression) (string, bool) {
	switch v := e.(type) {
	case *IntConstant:
		return floatToLSLString(lex, float64(v.Val), 5), true
	case *FloatConstant:
		return floatToLSLString(lex, v.Val, 5), true
	}
	return "", false
}

// keyOrStringConst returns the underlying text of a key/string CONSTANT: a
// *StringConstant, or a (key)/(string) typecast (or parenthesization) of one.
// It sees through a `(key)"literal"` WITHOUT folding the cast away, so a == / !=
// comparison can compare the text while list and other contexts still see the
// tagged `(key)"..."`.  It does not evaluate arbitrary expressions -- a
// non-literal operand returns (,false).
func keyOrStringConst(e Expression) (string, bool) {
	switch t := e.(type) {
	case *StringConstant:
		return decodeLSLString(t.Val), true
	case *Typecast:
		if t.Type == LLKEY || t.Type == STRING {
			return keyOrStringConst(t.Value)
		}
	case *CompoundExpression:
		return keyOrStringConst(t.Expr)
	}
	return "", false
}

func constTypecast(t *Typecast) Expression {
	c := constEval(t.Value)
	if c == nil {
		// constEval returns nil for constant vectors/quaternions; try direct.
		if isConstant(t.Value) {
			c = t.Value
		}
	}
	lex := t.yy.lex
	if c == nil {
		// The operand may be a constant float TREE that the scalar folder
		// left in source form because its double value is not float32-exact
		// (D46).  The (string) conversion is itself a narrowing boundary (its
		// helper takes a float32 parameter -- bit-proven), so the whole tree
		// can be evaluated at double precision and narrowed here.  (integer)
		// is only folded when the wide and narrowed values truncate to the
		// same integer, since it is unverified which of the two SL applies.
		if t.Value != nil && t.Value.GetType() == FLOAT {
			switch t.Type {
			case STRING:
				if v, ok := evalFloatWide(t.Value); ok {
					return &StringConstant{
						yy:  t.yy,
						Val: floatToLSLString(lex, f32Store(v), 6),
					}
				}
			case INTEGER:
				if v, ok := evalFloatWide(t.Value); ok {
					wide := slFloatToIntWide(v)
					narrow := slFloatToInt(v)
					if wide == narrow {
						return &IntConstant{yy: t.yy, Val: narrow}
					}
				}
			}
		}
		return nil
	}
	switch e := c.(type) {
	case *FloatConstant:
		switch t.Type {
		case STRING:
			return &StringConstant{
				yy:  t.yy,
				Val: floatToLSLString(lex, e.Val, 6),
			}
		case INTEGER:
			return &IntConstant{yy: t.yy, Val: slFloatToInt(e.Val)}
		case FLOAT:
			return e
		}
	case *IntConstant:
		switch t.Type {
		case STRING:
			// do not call e.String() here because
			// that prints the the value as a uint.
			return &StringConstant{
				yy:  t.yy,
				Val: fmt.Sprintf("%v", e.Val),
			}
		case FLOAT:
			// (float)intConst mid-expression is an EXACT double in SL (no
			// float32 narrowing until a store -- the bit-proven reason
			// `16777217.0 == (float)16777217` is FALSE in-world).  A folded
			// FloatConstant would be narrowed when emitted as a literal, so
			// only fold when the value is float32-exact; otherwise keep the
			// cast and let evalFloatWide/foldFloatBoundary handle it.
			if !f32Exact(float64(e.Val)) {
				return nil
			}
			return &FloatConstant{yy: t.yy, Val: float64(e.Val)}
		case INTEGER:
			return e
		}
	case *StringConstant:
		switch t.Type {
		case INTEGER:
			return &IntConstant{
				yy:  t.yy,
				Val: castStringToInt(decodeLSLString(e.Val)),
			}
		case FLOAT:
			// The runtime (float) string cast yields a float32.
			return &FloatConstant{
				yy:  t.yy,
				Val: f32Store(convertFloat(decodeLSLString(e.Val))),
			}
		case STRING:
			return e
		case VECTOR, QUATERNION:
			return constStringToVector(t.yy, t.Type, decodeLSLString(e.Val))
		}
	case *Vector:
		if t.Type != STRING {
			return nil
		}
		xs, ok1 := lslVecComp(lex, constEval(e.X))
		ys, ok2 := lslVecComp(lex, constEval(e.Y))
		zs, ok3 := lslVecComp(lex, constEval(e.Z))
		if !ok1 || !ok2 || !ok3 {
			xs, ok1 = lslVecComp(lex, e.X)
			ys, ok2 = lslVecComp(lex, e.Y)
			zs, ok3 = lslVecComp(lex, e.Z)
		}
		if !ok1 || !ok2 || !ok3 {
			return nil
		}
		return &StringConstant{yy: t.yy, Val: fmt.Sprintf("<%s, %s, %s>", xs, ys, zs)}
	case *Quaternion:
		if t.Type != STRING {
			return nil
		}
		xs, ok1 := lslVecComp(lex, constEval(e.X))
		ys, ok2 := lslVecComp(lex, constEval(e.Y))
		zs, ok3 := lslVecComp(lex, constEval(e.Z))
		ss, ok4 := lslVecComp(lex, constEval(e.S))
		if !ok1 || !ok2 || !ok3 || !ok4 {
			xs, ok1 = lslVecComp(lex, e.X)
			ys, ok2 = lslVecComp(lex, e.Y)
			zs, ok3 = lslVecComp(lex, e.Z)
			ss, ok4 = lslVecComp(lex, e.S)
		}
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return nil
		}
		return &StringConstant{yy: t.yy, Val: fmt.Sprintf("<%s, %s, %s, %s>", xs, ys, zs, ss)}
	}
	return nil
}

// constStringToVector folds (vector)"..." and (rotation)"..." of a constant
// string to the literal SL's cast would produce at run time: the components
// the string parses to (lslmath.ParseVectorComponents, the rules measured in
// SL and shared with elslsim), or ZERO_VECTOR / the identity rotation <0,0,0,1>
// when the string is malformed.
//
// It declines (nil, so the cast stays and SL does the parse) when a component is
// NaN or an infinity, which has no literal spelling in a vector.
func constStringToVector(yy yySymType, kind KeyWord, s string) Expression {
	n := 3
	if kind == QUATERNION {
		n = 4
	}
	c, ok := lslmath.ParseVectorComponents(s, n)
	if !ok {
		c = [4]float32{}
		if kind == QUATERNION {
			c[3] = 1
		}
	}
	comps := make([]Expression, n)
	for i := range comps {
		f := float64(c[i])
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		comps[i] = &FloatConstant{yy: yy, Val: f}
	}
	var r Expression
	if kind == QUATERNION {
		r = &Quaternion{yy: yy, X: comps[0], Y: comps[1], Z: comps[2], S: comps[3]}
	} else {
		r = &Vector{yy: yy, X: comps[0], Y: comps[1], Z: comps[2]}
	}
	reparent(r)
	return r
}

type HasBinop interface {
	Binop(KeyWord, Expression) Expression
}

// doBinop is the parser's binary-expression constructor: every `a OP b` rule in
// grammar.y builds its node through here.  It NEVER folds: `"hello " + "world"`
// reaches the tree as the *Binop the author wrote, in every mode, and the fold
// is mathBinop's (optimize-math.go) -- which calls the same foldBinop from
// inside Rewrite's fixpoint loop.
//
// It used to fold as the tree was built, gated only on #pragma no-optimize, so
// the default-mode tree never held the operator and no printer could recover
// it.  P1/U7 removed the gate by removing the fold.  What is left here is the
// *Slice RType propagation in binop, which is type resolution rather than an
// optimization and always ran on both paths.
//
// Two things the relocation depends on, both measured (OptimizerSafety.md
// section 30): Rewrite walks DepthFirst, i.e. post-order, so mathBinop folds a
// chain bottom-up in one walk exactly as bottom-up parsing did; and every fold
// that must NOT happen -- a float result with no float32 literal (D46), a
// vector/rotation combination LSL does not have, `c / 0`, a (key)"..." -- is
// declined by the same HasBinop method from either caller.
//
// Constant EVALUATION does not go through here -- see foldBinop.
func doBinop(yy yySymType, op KeyWord, v1, v2 Expression) Expression {
	return binop(yy, op, v1, v2, false)
}

// foldBinop folds whatever the pragmas say.  The constant evaluators
// (constEval, globalEval, mathBinop) want the VALUE, not the source text, and
// several of their callers treat "did not reduce" as an error rather than as a
// missed optimization: `$const X = "a" + "b";` is E0008 if it does not fold,
// and a global initializer must be a literal to emit legal LSL.  Gating those
// on no-optimize would turn --pp into a compile error.
func foldBinop(yy yySymType, op KeyWord, v1, v2 Expression) Expression {
	return binop(yy, op, v1, v2, true)
}

// There used to be a `(yy *yySymType) noFold()` here, reading
// pragmas["no-optimize"], and doBinop was its only caller.  P1/U7 deleted it with
// the fold: the parser's behaviour is no longer mode-dependent, so a predicate
// that says "is folding off for this token" has nothing left to answer and
// keeping it would suggest the fold is still pragma-gated somewhere.  What the
// pragma still gates is the optimizer, from Optimize/Translate.

func binop(yy yySymType, op KeyWord, v1, v2 Expression, fold bool) (expr Expression) {
	defer func() {
		if expr == nil {
			expr = &Binop{
				yy:    yy,
				Op:    op,
				Left:  v1,
				Right: v2,
			}
		}
	}()
	bo, ok := v1.(HasBinop)
	if !ok {
		return nil
	}
	if fold {
		if e := bo.Binop(op, v2); e != nil {
			return e
		}
	}
	v1.Walk(DepthFirst, []Node{v1}, func(n Node, chain []Node, _ int) bool {
		if s, ok := n.(*Slice); ok {
			s.RType = v2.GetType()
		}
		return true
	})
	v2.Walk(DepthFirst, []Node{v2}, func(n Node, chain []Node, _ int) bool {
		if s, ok := n.(*Slice); ok {
			s.RType = v1.GetType()
		}
		return true
	})

	return nil
}

func (yy *yySymType) checkSlice(name interface{}) KeyWord {
	var kind KeyWord

	switch s := name.(type) {
	case string:
		src := yy.Lookup(s)
		if src == nil {
			// Don't throw an error, it might be a forward reference to a
			// global declared later in the file (not yet in scope here).
			// Returning 0 leaves Slice.Type unset; Slice.GetType() self-heals
			// from the resolved LHS before any checker reads it, so the slice
			// still works.  CheckUndefined reports a genuinely-undefined name.
			return 0
		}
		switch t := src.Node.(type) {
		case *Function:
			kind = t.Return
		case *Variable:
			kind = t.Type
		case *VariableDecl:
			kind = t.Type
		case *Const:
			// constShape, not t.Value: since P1/U4 a $const stores the
			// expression, so `$const L1 = L0;` holds an *LValue and
			// `$const T = "ab" + "cd";` a *Binop; only the evaluated value
			// says LIST or STRING.
			switch constShape(t).(type) {
			case *List:
				kind = LIST
			case *StringConstant:
				kind = STRING
			}
		default:
			yy.Errorf(E7036, "No type for %T", src.Node)
		}
	case Expression:
		kind = s.GetType()
	case Node:
		yy.Errorf(E7037, "X Cannot slice %T %v\n", name, name)
		return 0
	default:
		yy.Errorf(E7038, "internal error: cannot slice %T\n", name)
		return 0
	}

	switch kind {
	case 0:
		yy.Errorf(E7039, "No type for %s", name)
		return 0
	case LIST:
	case STRING:
	case STRING_CONSTANT:
	default:
		yy.Errorf(E2029, "slices must be of type string or list")
		return 0
	}
	return kind
}

func (yy *yySymType) checkList(name string) KeyWord {
	src := yy.Lookup(name)
	if src == nil {
		// Don't throw an error, it might be a forward reference to a global
		// declared later in the file (not yet in scope here).  Slice.GetType()
		// self-heals the type from the resolved LHS before any checker reads
		// it, so a forward-referenced slice still works.
		return 0
	}
	var kind KeyWord
	switch t := src.Node.(type) {
	case *Function:
		kind = t.Return
	case *Variable:
		kind = t.Type
	case *VariableDecl:
		kind = t.Type
	case *Const:
		yy.Errorf(E3039, "%s: cannot assign to a constant", name)
		return 0
	}
	switch kind {
	case 0:
		yy.Errorf(E7040, "No type for %T %s", src.Node, name)
		return 0
	case LIST:
	case STRING:
	default:
		yy.Errorf(E2030, "can only assign to list or string slice")
		yy.Errorf(E7041, "cannot slice %v", kind)
		return 0
	}
	return kind
}

func hasSideEffect(n Node) bool {
	return sideEffectOf(n, true)
}

// sideEffectOf is hasSideEffect with the treatment of a call to a function
// whose classification is still SideEffectUnknown made explicit.
// hasSideEffect counts such a call as an effect, the conservative answer.
// CheckSideEfects also asks with unknownIsEffect false, to tell a body whose
// only possible effect is a not-yet-classified callee from one that has an
// effect of its own.
func sideEffectOf(n Node, unknownIsEffect bool) bool {
	if n == nil {
		return false
	}
	found := false
	n.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			if found {
				return false
			}
			if t.Source == nil {
				// A call whose callee is not known cannot be shown to
				// be pure.  CheckSources refuses an unresolved call, so
				// this is the conservative answer for a node a pass
				// built without one, not a verdict on real code (G2.2.2).
				found = true
				return false
			}
			switch t.Source.SideEffect {
			case NoSideEffect:
			case SideEffectUnknown:
				found = unknownIsEffect
			default:
				found = true
			}
			return !found
		case *Return, *SwitchState, *Break, *Continue, *Jump, *IReturn, *Variable, *VariableDecl, *Label:
			found = true
			return false
		case *Sealed:
			// Opaque: whatever the block does is an effect, and nothing that
			// asks this may delete it, move it or move anything across it.
			found = true
			return false
		case *Binop:
			if assignment[t.Op] {
				found = true
				return false
			}
			if divMayFault(t) {
				found = true
				return false
			}
		case *Postfix:
			found = true
			return false
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				found = true
				return false
			}
			// Unary -, !, ~, + carry no effect themselves but their operand
			// can (e.g. -bump()): descend.
		case *While:
			if loopMaySpin(t.Expr) {
				found = true
				return false
			}
		case *Do:
			if loopMaySpin(t.Expr) {
				found = true
				return false
			}
		case *For:
			if loopMaySpin(t.Expr2) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// loopMaySpin reports whether a loop with this condition can be provably
// non-terminating once entered.  hasSideEffect only asks when the loop itself
// has not already shown an effect, and any effect in the body (an assignment,
// a declaration, a break, return or jump) is reported on its own, so the body
// cannot change what the condition reads.  A condition that is absent or a
// constant true never exits; a constant false never enters.  Any other
// condition that calls nothing reads only variables the body cannot write, so
// if it is true on entry it is true forever: `while (x) { }` either does
// nothing or spins, and deleting it can turn a hang into a script that runs on.
// A condition that calls something -- the busy-wait `llGetTime() < 5.0` -- may
// see a different value on the next test, so it is not provably infinite and
// stays droppable (see Documentation/OptimizerSafety.md section 16).
func loopMaySpin(cond Expression) bool {
	if cond == nil || isTrue(cond) {
		return true
	}
	if isFalse(cond) {
		return false
	}
	return !containsCall(cond)
}

// renameCall makes c a call to the builtin name, keeping Source in step with
// Name.  An optimizer rewrite that only set Name left Source describing the
// function the author called, so everything that reads Source -- its side-effect
// class, its signature, whether ShrinkNames may rename it -- answered for the
// old function (CodeReview G6.1.1, G6.13.1).  The lookup goes through the
// call's own scope, as CheckSources does; a builtin is always found there.
func renameCall(c *Call, name string) {
	c.Name = name
	if src := c.yy.Lookup(name); src != nil {
		c.Source = src
	}
}

// divMayFault reports whether evaluating this binop can itself stop the
// script.  `/` and `%` with a zero divisor is a runtime MATH ERROR in SL --
// for floats as well as integers -- and it is the STOPPING that has to be
// preserved: dropping the expression turns a script that halted into one that
// carries on, which is an observable change and the strongest reason not to
// treat such an expression as dead.  (An INFINITE result is fine; only a zero
// divisor faults.  See Documentation/OptimizerSafety.md section 16.)
//
// A vector or rotation divisor has no zero-divisor fault (`v % v` is the cross
// product, `v / r` the quaternion quotient), and a divisor that is a constant
// known to be non-zero cannot fault either -- both stay droppable.  Anything
// else is assumed to be able to fault, so this is conservative in the safe
// direction: at worst a statement survives that need not have.
//
// The compound forms `x /= z` and `x %= z` divide exactly as `x / z` does and
// fault the same way, so they answer the same (C104).  Most callers already
// treat any assignment as an effect; this matters to the ones that decide a
// store is dead and keep only its right operand, which would drop the
// division with the store.
//
// It is not exact -- a float division whose result is NaN also faults in SL,
// whatever the divisor -- and it need not be: optimization does not promise to
// keep a Math Error where it was (OptimizerSafety.md, "Keeping a fault is
// caution, not a contract").  It keeps the faults it can see as a courtesy.
func divMayFault(t *Binop) bool {
	if t.Op != '/' && t.Op != '%' && t.Op != DIV_ASSIGN && t.Op != MOD_ASSIGN {
		return false
	}
	if t.Right == nil {
		return false
	}
	switch t.Right.GetType() {
	case VECTOR, QUATERNION:
		return false
	}
	return !(isConstant(t.Right) && isTrue(t.Right))
}

// wrapExpr wraps e in a CompoundExpression if e is not simple
func wrapExpr(e Expression) Expression {
	if isConstant(e) {
		return e
	}
	switch e.(type) {
	case *CompoundExpression:
		return e
	case *LValue:
		return e
	}
	return &CompoundExpression{yy: e.YY(), Expr: e}
}

func callStack() string {
	return callStackN(1, 1024)
}

func callStackN(min, max int) string {
	var b strings.Builder
	for i := min; i <= max; i++ {
		pc, file, line, ok := runtime.Caller(i)
		if !ok {
			break
		}
		f := runtime.FuncForPC(pc)
		fmt.Fprintf(&b, "%s:%d %s()\n", filepath.Base(file), line, strings.TrimPrefix(f.Name(), "github.com/quark-idlemind/elsl/"))
	}
	return b.String()
}

func getIntConstant(e Expression) (int, bool) {
	if c := constEval(e); c != nil {
		if ic, ok := c.(*IntConstant); ok {
			return int(ic.Val), true
		}
	}
	return 0, false
}
