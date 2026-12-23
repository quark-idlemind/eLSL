package script

import (
	"math"

	"github.com/quark-idlemind/elsl/script/lslmath"
)

// OptimizeMath performs arithmetic and comparison expression reductions in a
// single depth-first pass.  This consolidates all numeric-strength-reduction
// rules into one place; the intention is to remove duplicates from the other
// optimization passes once this pass is integrated into the pipeline.
//
// Byte counts are from Omei Qunhua's Second Life wiki page on Mono bytecode
// sizes for local integer variables.
//
// Statement-context reductions:
//
//	x++      ->  ++x        (8 -> 6 bytes)
//	x--      ->  --x        (8 -> 6 bytes)
//	x += 0   ->  no-op
//	x -= 0   ->  no-op
//	x *= 1   ->  no-op
//	x /= 1   ->  no-op
//	x /= -1  ->  x = -x
//	x = x+1  ->  ++x
//	x = x-1  ->  --x
//	x += 1   ->  ++x        (10 -> 6 bytes)
//	x -= 1   ->  --x        (10 -> 6 bytes)
//	x *= -1  ->  x = -x         (11 -> 5 bytes)
//	x *= 2   ->  x += x         (10 -> 6 bytes, integer local LValue only)
//	x *= 3   ->  x = (x+x)+x   (integer local LValue only)
//	(x *= 4 is left as multiply: the add chain ties for fast-slot locals
//	 and regresses slot-5+; globals keep all mul forms -- see isGlobalVar)
//	(x <<= n is grammar-expanded to x = x<<n at parse time; optimized via
//	 the SHIFT_LEFT expression rule below)
//
// Expression-context reductions:
//
//	N.0        ->  N              (whole-valued float -> integer constant)
//	a == a     ->  1              (same lvalue, INTEGER/STRING/KEY/LIST only)
//	a != a     ->  0              (same lvalue, INTEGER/STRING/KEY/LIST only)
//	a = a      ->  a              (no-op self-assignment)
//	1 == cmp   ->  cmp            (cmp is a comparison/boolean binop)
//	cmp == 1   ->  cmp            (cmp is a comparison/boolean binop)
//	n == 0     ->  !n             (integer)
//	n != 0     ->  n              (integer, boolean context only)
//	n != m     ->  n ^ m          (integer, boolean context, 8 -> 4 bytes)
//	x * 2      ->  x + x            (integer local LValue, 10 -> 6 bytes)
//	2 * x      ->  x + x            (integer local LValue)
//	x * 3      ->  (x+x)+x          (integer local LValue)
//	(x * 4 left as-is: add chain ties for fast slots, regresses slot-5+)
//	x + 0      ->  x              (integer; FLOAT/LIST excluded -- see E4)
//	0 + x      ->  x              (integer; FLOAT/LIST excluded -- see E4)
//	x - 0      ->  x
//	x >> 0     ->  x                (any side-effect-free integer)
//	x << 0     ->  x                (any side-effect-free integer)
//	x << 1     ->  x+x              (local LValue) or x*2 (expression)
//	x << 2     ->  x*4              (side-effect-free integer)
//	x << n     ->  x*(2^n)          (n >= 3, side-effect-free integer)
//	x * 0      ->  0              (no side effects on x)
//	0 * x      ->  0              (no side effects on x)
//	x * 1      ->  x
//	1 * x      ->  x
//	x / c      ->  x * (1/c)      (float/vector, power-of-two divisor)
//	x / 1      ->  x              (integer)
//	x / -1     ->  -x             (integer)
//	llGetListLength(l)       ->  (l != [])
//	llStringLength(s) == 0  ->  s == ""
//	llStringLength(s) != 0  ->  s != ""
//	llStringLength(s) > 0   ->  s != ""

// selfCompareSafe reports whether `a == a` / `a != a` can be folded to a
// constant for an LValue of type t.  This holds for INTEGER, STRING, KEY,
// and LIST, but NOT for FLOAT, VECTOR, or QUATERNION: a FLOAT (or a
// vector/quaternion holding one) can be NaN at runtime, and IEEE NaN
// compares unequal to itself -- `if (x != x)` is the standard LSL NaN test
// and folding it away breaks it (Report2 E3).
func selfCompareSafe(t KeyWord) bool {
	switch t {
	case INTEGER, STRING, LLKEY, LIST:
		return true
	}
	return false
}

// isBoolBinop reports whether e (after stripping any CompoundExpression
// wrappers) is a Binop whose operator always produces 0 or 1.  Returns the
// unwrapped Binop so the caller can replace with it directly.
func isBoolBinop(e Expression) *Binop {
	b, ok := unwrapExpr(e).(*Binop)
	if !ok {
		return nil
	}
	switch b.Op {
	case EQ, NEQ:
		// List == / != are NOT 0/1-valued: `==` is true-iff-equal-length and
		// `!=` yields the length difference, so `L != []` is the list length.
		// Reporting them as boolean lets `(L != []) == 1` collapse to
		// `(L != [])`, miscompiling `llGetListLength(L) == 1` (which the
		// llGetListLength -> (l != []) rewrite produces).
		if b.Left.GetType() == LIST || b.Right.GetType() == LIST {
			return nil
		}
		return b
	case '<', '>', LEQ, GEQ, BOOLEAN_AND, BOOLEAN_OR:
		return b
	}
	return nil
}

// reduceIncDecAssign rewrites the compound-assignment Binop `lv += 1` to `++lv`
// and `lv -= 1` to `--lv` -- the one strength reduction shared by mathStmt
// (statement context) and mathBinop (sub-expression context).  The rewrite
// turns a write-only assignment into a read-modify-write, adding a read of lv
// that would stop CheckVars from eliding a never-read variable, so it is
// deferred until lv has a confirmed read; allowReadZero (the no-elide pragma)
// lifts that guard since elision is disabled in that mode.  Returns true if it
// replaced n.
func reduceIncDecAssign(n *Binop, allowReadZero bool) bool {
	if n.Op != ADD_ASSIGN && n.Op != SUB_ASSIGN {
		return false
	}
	lv, ok := n.Left.(*LValue)
	if !ok {
		return false
	}
	// `list += k` appends k; it is not an arithmetic increment.
	if lv.GetType() == LIST {
		return false
	}
	if !(allowReadZero || (lv.Source != nil && lv.Source.Read > 0)) {
		return false
	}
	ic, ok := n.Right.(*IntConstant)
	if !ok || ic.Val != 1 {
		return false
	}
	var op KeyWord = INC_OP
	if n.Op == SUB_ASSIGN {
		op = DEC_OP
	}
	Replace(n, &Prefix{parent: n.parent, yy: n.yy, Op: op, Right: lv})
	return true
}

// isGlobalVar reports whether lv refers to a global variable.  The integer
// strength reductions that expand into repeated reads of the operand
// (x*2 -> x+x, x*3 -> x+x+x, x*4 and x<<n add chains) are wins for locals
// but regressions for globals: each extra read of a global costs ~7 bytes
// (a global_read plus the add) where the original multiply reads it once.
// Measured in-world (autobench): on a global integer x*2 -> x+x is +1 byte,
// x*3 -> x+x+x is +8, x<<2 -> x+x+x+x is +11.  See OPTIMIZER_FINDINGS.md.
// Parents are current here because Rewrite reparents before walking.
func isGlobalVar(lv *LValue) bool {
	if lv == nil || lv.Source == nil || lv.Source.IsParameter {
		return false
	}
	vd, ok := lv.Source.Node.(*VariableDecl)
	if !ok {
		return false
	}
	_, ok = vd.Parent().(*GlobalList)
	return ok
}

// mathStmt applies statement-context strength reductions to the inner
// expression of an AStatement.  Returns true if a replacement was made.
// noElide mirrors the no-elide pragma; when set, the Read > 0 guard on
// compound-assignment rewrites is lifted because CheckVars will not elide
// variables in that mode anyway.
// sameVariable reports whether two LValues name the same variable.  By
// Source, not by name: a global and a local or parameter can share a name, and
// `a = a` or `a == a` between them is not a no-op (G6.9.2).  An LValue with no
// Source cannot be shown to be the same as anything, and the old Uid test
// dereferenced it (G6.9.1).
func sameVariable(a, b *LValue) bool {
	// An inlined parameter carries the argument in Expr, and its Source is the
	// parameter's in every copy, so compare what it stands for.
	ua, ok1 := unwrapInlineExpr(a).(*LValue)
	ub, ok2 := unwrapInlineExpr(b).(*LValue)
	return ok1 && ok2 && ua.Source != nil && ub.Source != nil && ua.Source.Uid == ub.Source.Uid
}

func mathStmt(t *AStatement, noElide bool) bool {
	return mathStmtExpr(t.Node, noElide)
}

// mathForClause applies statement-context strength reductions to a for-loop's
// init (Expr1) or step (Expr3) clause, whose expression values are discarded
// just like an AStatement.  Both single expressions and comma-separated
// ExprLists are handled (e.g. `for (i = 0; i < n; i++)` -> `++i`, saving
// 7-8 bytes per loop in SL Mono).
func mathForClause(expr Expression, noElide bool) bool {
	if expr == nil {
		return false
	}
	if el, ok := expr.(*ExprList); ok {
		changed := false
		for _, e := range el.Exprs {
			if mathStmtExpr(unwrapExpr(e), noElide) {
				changed = true
			}
		}
		return changed
	}
	return mathStmtExpr(unwrapExpr(expr), noElide)
}

func mathStmtExpr(node Node, noElide bool) bool {
	switch n := node.(type) {
	case *Postfix:
		// x++  ->  ++x  (8 -> 6 bytes)
		// x--  ->  --x
		switch n.Op {
		case INC_OP, DEC_OP:
			Replace(n, &Prefix{parent: n.parent, yy: n.yy, Op: n.Op, Right: n.Left})
			return true
		}
	case *Binop:
		lv, ok := n.Left.(*LValue)
		if !ok {
			return false
		}
		// Compound-assignment rewrites introduce a read of the variable
		// (e.g. x -= 1 -> --x changes Read count 0->1) which would
		// prevent CheckVars from eliding never-read variables.  Guard
		// with Read > 0: the rewrite is deferred until CheckVars has
		// confirmed the variable is actually used somewhere.
		// The guard is lifted under no-elide because elision is disabled.
		if !(noElide || (lv.Source != nil && lv.Source.Read > 0)) {
			return false
		}
		// x += 1 -> ++x and x -= 1 -> --x (shared with mathBinop).
		if reduceIncDecAssign(n, noElide) {
			return true
		}
		switch n.Op {
		case '=':
			// x = x + 1  ->  ++x  (13 -> 6 bytes)
			// x = x - 1  ->  --x
			// Not safe on lists: `L = L + 1` appends 1 (LIST + INTEGER),
			// which is not the same as ++L (which is undefined for lists).
			if lv.GetType() == LIST {
				return false
			}
			if rhs, ok := unwrapExpr(n.Right).(*Binop); ok {
				if rhslv, ok2 := rhs.Left.(*LValue); ok2 && sameVariable(rhslv, lv) {
					if ic, ok3 := rhs.Right.(*IntConstant); ok3 && ic.Val == 1 {
						switch rhs.Op {
						case '+':
							Replace(n, &Prefix{parent: n.parent, yy: n.yy, Op: INC_OP, Right: lv})
							return true
						case '-':
							Replace(n, &Prefix{parent: n.parent, yy: n.yy, Op: DEC_OP, Right: lv})
							return true
						}
					}
				}
			}
		case ADD_ASSIGN:
			// For lists, `list += k` appends k; for floats, `-0.0 += 0`
			// normalizes -0.0 to +0.0 (IEEE-754).  Only integer `+= 0` is a
			// true no-op.  (+= 1 -> ++x is handled by reduceIncDecAssign above.)
			if lv.GetType() != INTEGER {
				return false
			}
			if ic, ok2 := n.Right.(*IntConstant); ok2 && ic.Val == 0 {
				// x += 0  ->  no-op
				Replace(n, lv)
				return true
			}
		case SUB_ASSIGN:
			// (-= 1 -> --x is handled by reduceIncDecAssign above.)
			if ic, ok2 := n.Right.(*IntConstant); ok2 && ic.Val == 0 {
				// x -= 0  ->  no-op
				Replace(n, lv)
				return true
			}
		case MUL_ASSIGN:
			if ic, ok2 := n.Right.(*IntConstant); ok2 {
				switch ic.Val {
				case 1:
					// x *= 1  ->  no-op
					Replace(n, lv)
					return true
				case -1:
					// x *= -1  ->  x = -x  (11 -> 5 bytes)
					lv2 := lv.Clone().(*LValue)
					Replace(n, &Binop{
						parent: n.parent, yy: n.yy, Op: '=',
						Left:  lv,
						Right: &Prefix{parent: n.parent, yy: n.yy, Op: '-', Right: lv2},
					})
					return true
				case 2:
					// x *= 2  ->  x += x  (10 -> 6 bytes, integer local only)
					if lv.GetType() == INTEGER && !isGlobalVar(lv) {
						lv2 := lv.Clone().(*LValue)
						Replace(n, &Binop{
							parent: n.parent, yy: n.yy, Op: ADD_ASSIGN,
							Left: lv, Right: lv2,
						})
						return true
					}
				case 3:
					// x *= 3  ->  x = (x+x)+x  (integer local only)
					if lv.GetType() == INTEGER && !isGlobalVar(lv) {
						lv2 := lv.Clone().(*LValue)
						lv3 := lv.Clone().(*LValue)
						xx := &Binop{parent: n.parent, yy: n.yy, Op: '+', Left: lv2, Right: lv3}
						Replace(n, &Binop{
							parent: n.parent, yy: n.yy, Op: '=',
							Left:  lv,
							Right: &Binop{parent: n.parent, yy: n.yy, Op: '+', Left: xx, Right: lv.Clone().(Expression)},
						})
						return true
					}
					// x *= 4 is left as-is: x = (x+x)+(x+x) is a tie for fast-slot
					// locals and a regression for slot-5+ (measured), so the
					// add-chain reduction is not worth it.  (x <<= 2 becomes
					// x = x * 4 via the SHIFT_LEFT rule.)
				}
			}
		case DIV_ASSIGN:
			if ic, ok2 := n.Right.(*IntConstant); ok2 {
				switch ic.Val {
				case 1:
					// x /= 1  ->  no-op
					Replace(n, lv)
					return true
				case -1:
					// x /= -1  ->  x = -x
					lv2 := lv.Clone().(*LValue)
					Replace(n, &Binop{
						parent: n.parent, yy: n.yy, Op: '=',
						Left:  lv,
						Right: &Prefix{parent: n.parent, yy: n.yy, Op: '-', Right: lv2},
					})
					return true
				}
			}
		}
	}
	return false
}

// mathFloat converts a whole-valued FloatConstant to an IntConstant, except
// where the float type would be observable at runtime.  Float-to-int
// conversion is unsafe if the value is eventually used as a list element, in
// a (string) or (list) cast, or in _new_float (which preserves its argument's
// runtime type).  The check walks up through Binop and Prefix ancestors
// because the float-ness propagates: e.g. `[x + 0.0]` has 0.0 inside a Binop
// inside a List, and `[x * 1.0]` would otherwise let `x * 1 -> x` drop the
// float promotion.
//
// It also requires t.Val to be exactly representable in float32, the
// precision of an LSL FLOAT.  2147483647.0 is exact in float64 but rounds up
// to 2147483648.0 (2^31) as a float32 -- one past INT_MAX -- so SL's
// (integer)2147483647.0 actually yields INT_MIN (slFloatToInt narrows to
// float32 first).  Converting the FloatConstant straight to IntConstant
// 2147483647 here would skip that narrowing and fold the cast to the wrong
// value (Report3, sl_bench/verify-int32max-float.lsl).
func mathFloat(t *FloatConstant) bool {
	if floatTypeObserved(t.Parent()) {
		return false
	}
	// Negative zero has no integer representation -- int32(-0.0) is 0, which
	// promotes back to +0.0 and loses the sign.  The sign of zero is
	// observable through the (string) cast and llList2CSV (SL prints
	// "-0.00000" for a negative-zero vector component), so this narrowing is
	// not value-preserving.  floatTypeObserved does not catch it because a
	// vector/rotation component's parent is the Vector node, not the outer
	// (string) cast.
	//
	// A POSITIVE zero under a unary minus is the same hazard one node up, and
	// the test above cannot see it: the sign is in the PARENT.  Narrowing the
	// operand to integer 0 lets C69's integer arm fold `-0` to integer 0, and
	// there is no arm left to notice.  Refuse, and let the *Prefix arm fold
	// first; the narrowing question is then asked again of the resulting
	// FloatConstant{-0.0}, where the test above answers it.
	//
	// The shape that reaches this is a PROPAGATED name -- `float z = 0.0; ...
	// <0, 0, -z>` -- not a written literal, because FoldNegatedLiterals folds
	// every written negation at the top of Translate.  So this is a bug that
	// predates P1/U1 and reproduces on main; it was found by P1/U1's corpus
	// byte-identity gate, when an intermediate version of the unit folded the
	// scalar minus in Rewrite instead and the WRITTEN form started arriving
	// here too.  Ten corpus globals lost the sign of a rotation component then
	// (`<0, 0.70711, -0.70711, -0.0>` became `<..., 0>`), which is what a
	// propagated `-z` still did before this guard.  Pinned by
	// test-noopt-faithful, "a negated zero under a minus is not narrowed to an
	// integer".
	if t.Val == 0 && (math.Signbit(t.Val) || negatedOperand(t)) {
		return false
	}
	// UNREACHABLE as the compiler stands, and kept deliberately (T17).  The M6
	// fix closed the last producer of a non-float32-exact *FloatConstant --
	// FloatConstant.Binop materialises only float32-exact results, and
	// foldFloatBoundary narrows everything else at the storage boundary
	// (optimize-floatwide.go) -- so a constant arriving here is already
	// float32-exact and this test cannot fail.  Measured rather than assumed:
	// instrumented, zero arrivals over the whole ./script suite and over all
	// 1844 files of src.lsl.
	//
	// It stays because this is where that invariant is ENFORCED.  Nothing else
	// asserts that no pass reintroduces a wide constant, and the paragraph above
	// says what breaks the moment one does.  Do not "simplify" it away, and do
	// not report it as dead code without reading this.
	if float64(float32(t.Val)) != t.Val {
		return false
	}
	n := int32(t.Val)
	// -MinInt32 overflows an integer: a negation around it would wrap.
	if float64(n) != t.Val || n == math.MinInt32 {
		return false
	}
	Replace(t, &IntConstant{yy: t.yy, Val: n})
	return true
}

// floatTypeObserved reports whether converting a FloatConstant somewhere
// under `p` to an equivalent IntConstant would change observable runtime
// behaviour.  Walks up through Binop/Prefix/CompoundExpression chains
// because the float type-ness propagates through arithmetic and parens
// until it hits a type-observing boundary (List, Typecast to STRING or
// LIST, _new_float argument) or a type-isolating one (any other Typecast,
// any other Call, assignment).
// negatedOperand reports whether e sits directly under a unary minus, looking
// through parentheses.  Only the sign of a ZERO needs this (see mathFloat); for
// every other value the negation is carried by the value itself.
func negatedOperand(e Expression) bool {
	for p := e.Parent(); p != nil; p = p.Parent() {
		switch n := p.(type) {
		case *CompoundExpression:
			// `-(0.0)`: the parens do not change what the minus applies to.
		case *Prefix:
			return n.Op == '-'
		default:
			return false
		}
	}
	return false
}

func floatTypeObserved(p Node) bool {
	for p != nil {
		switch n := p.(type) {
		case *List:
			return true
		case *Typecast:
			return n.Type == STRING || n.Type == LIST
		case *Call:
			return n.Name == "_ListIndex" || n.Name == "_new_float"
		case *Binop:
			if n.GetType() == LIST {
				return true
			}
			// An INTEGER operand anywhere on the Binop chain means narrowing
			// the float constant changes the OPERATION, not just the type tag:
			// int/int division truncates (`f = i / 2.0` -> `f = i / 2`),
			// int*int and int+int wrap at int32 where float would not, and
			// comparisons become integer compares (observable near the float32
			// 2^24 precision boundary).  The constant's own side of the chain
			// is FLOAT-typed by construction, so this only fires for the
			// sibling operand.  Conservative: blocks some value-safe
			// narrowings (e.g. `f = i + 2.0` without overflow), which is a
			// missed optimization, never a miscompile.
			if (n.Left != nil && n.Left.GetType() == INTEGER) ||
				(n.Right != nil && n.Right.GetType() == INTEGER) {
				return true
			}
			// Arithmetic propagates the float type up; keep walking.
		case *Prefix:
			// Unary +/- preserve type; keep walking.
		case *CompoundExpression:
			// Parens preserve type; keep walking.
		case *VariableDecl:
			// Initializer of a `float` decl: globals get inlined as the
			// stored constant value, so converting 0.0 -> 0 here would
			// substitute integer 0 at every use of the constant, losing
			// the float-ness at any list/string-cast site that reads it.
			return n.Type == FLOAT
		case *Vector, *Quaternion:
			// Vector/quaternion components are stored as floats at
			// runtime; integer literals in component positions are
			// auto-promoted.  Safe to convert.
			return false
		case *AStatement, *If, *While, *Do, *For, *Return:
			// Statement / control-flow / return boundaries.  The value
			// either gets discarded, is used as a boolean condition, or
			// flows to a typed consumer (assignment LHS, return type)
			// that handles integer-to-float promotion.  Safe to convert.
			return false
		default:
			// Fail-safe: any wrapper node type not explicitly enumerated
			// is treated as type-observing.  Better to miss the
			// optimization than to silently corrupt a value's runtime type.
			return true
		}
		p = p.Parent()
	}
	return false
}

// mathCall replaces llGetListLength(l) with (l != []).
func mathCall(t *Call) bool {
	if t.Name == "llGetListLength" && len(t.Parameters) == 1 {
		Replace(t, makeSafe(&Binop{
			parent: t.parent,
			yy:     t.yy,
			Left:   t.Parameters[0],
			Right:  &List{parent: t.parent, yy: t.yy},
			Op:     NEQ,
		}))
		return true
	}
	return false
}

// mathInArith wraps an addition chain in CompoundExpression when it is
// produced inside an arithmetic context that would mis-parse without parens.
// Mirrors the same guard used by the division-to-shift conversion.
func mathInArith(chain *Binop, parent Node) Expression {
	if p, ok := parent.(*Binop); ok {
		switch p.Op {
		case '+', '-', '*', '/', '%':
			return &CompoundExpression{yy: chain.yy, Expr: chain}
		}
	}
	return chain
}

// splitIntConst returns the integer-constant operand of t and the other operand
// (in that order), or (nil, nil) when neither operand is an integer constant.
// Redundant parentheses are seen through (unwrapExpr) on each operand.
func splitIntConst(t *Binop) (*IntConstant, Expression) {
	if c, ok := unwrapExpr(t.Right).(*IntConstant); ok {
		return c, t.Left
	}
	if c, ok := unwrapExpr(t.Left).(*IntConstant); ok {
		return c, t.Right
	}
	return nil, nil
}

// foldAssocConst gathers the integer constant operands of an associative
// arithmetic chain.  LSL parses '+' and '*' left-associative, so `e OP c1 OP c2
// OP c3` is `((e OP c1) OP c2) OP c3` and the literals are never adjacent for the
// both-operands-constant folder.  When t is `inner OP C` (or `C OP inner`) with
// OP one of '+'/'*', C an integer constant, and inner -- seen through any
// redundant parentheses -- itself an integer OP carrying an integer constant D,
// this returns `<non-const operand> OP (C OP D)`.  Applied bottom-up by the
// DepthFirst Rewrite walk it collapses the whole chain to one operation; the
// result is the same op at the same spot, so no precedence re-wrap is needed.
//
// Integer only: '+' and '*' are both associative in Z/2^32 and LSL integer
// arithmetic wraps (never traps), so the folded constant -- computed with the
// same int32 wraparound -- is bit-identical including overflow.  Float is
// excluded (neither is associative under rounding).  Exactly one non-constant
// operand survives and keeps its place (with any parentheses it needs), so a
// side-effecting operand is evaluated once, in order.
func foldAssocConst(t *Binop) Expression {
	if (t.Op != '+' && t.Op != '*') || t.GetType() != INTEGER {
		return nil
	}
	outerC, other := splitIntConst(t)
	if outerC == nil {
		return nil
	}
	inner, ok := unwrapExpr(other).(*Binop)
	if !ok || inner.Op != t.Op || inner.GetType() != INTEGER {
		return nil
	}
	innerC, rest := splitIntConst(inner)
	if innerC == nil {
		return nil
	}
	folded := innerC.Val + outerC.Val
	if t.Op == '*' {
		folded = innerC.Val * outerC.Val
	}
	return &Binop{
		yy:    t.yy,
		Op:    t.Op,
		Left:  rest,
		Right: &IntConstant{yy: t.yy, Val: folded},
	}
}

// mathBinop applies strength-reduction rules to a Binop node.
// Returns true if a replacement or in-place modification was made.
func mathBinop(t *Binop) bool {
	// Constant folding: evaluate at compile time when both sides are constants.
	// A string result is a new literal, and it is declined when the script's
	// user-string heap grows by more than the fold saves in code: the operand
	// literals are still used elsewhere (concatFoldGrows, S25).
	if isConstant(t.Right) && isConstant(t.Left) {
		if e := foldBinop(t.yy, t.Op, t.Left, t.Right); isConstant(e) {
			if _, str := e.(*StringConstant); str && concatFoldGrows(t, e) {
				return false
			}
			Replace(t, e)
			return true
		}
	}
	// Partial constant folding through constEval.
	if e := constEval(t); e != nil && e != Expression(t) {
		if isConstant(e) {
			if _, str := e.(*StringConstant); str && concatFoldGrows(t, e) {
				return false
			}
			Replace(t, e)
			return true
		}
	}

	// Wide float comparison fold: SL compares floats at double precision on
	// the eval stack (D46), so a comparison whose operands are constant
	// float trees -- including ones the scalar folder left unfolded because
	// their double value is not float32-exact, and (float)intConst casts,
	// which are exact doubles -- folds by comparing the doubles.  The result
	// is an integer, exact in any position.  (This is also what makes
	// `16777217.0 == (float)16777217` fold to FALSE, matching in-world SL.)
	switch t.Op {
	case EQ, NEQ, '<', '>', LEQ, GEQ:
		if (t.Left.GetType() == FLOAT || t.Right.GetType() == FLOAT) &&
			!(isConstant(t.Left) && isConstant(t.Right)) {
			a, ok1 := evalFloatWide(t.Left)
			b, ok2 := evalFloatWide(t.Right)
			if ok1 && ok2 {
				var r bool
				switch t.Op {
				case EQ:
					r = a == b
				case NEQ:
					r = a != b
				case '<':
					r = a < b
				case '>':
					r = a > b
				case LEQ:
					r = lslmath.FloatLE(a, b) // TRUE with a NaN (A-F4)
				case GEQ:
					r = lslmath.FloatGE(a, b)
				}
				val := int32(0)
				if r {
					val = 1
				}
				Replace(t, &IntConstant{yy: t.yy, Val: val})
				return true
			}
		}
	}

	// Gather the constant operands of an associative integer +/* chain that
	// left-associative parsing (and explicit parentheses) keep apart.
	if e := foldAssocConst(t); e != nil {
		Replace(t, e)
		return true
	}

	switch t.Op {
	case '+':
		if t.GetType() == LIST {
			// [] + expr  ->  expr
			// Only safe when expr is already LIST type.  [] + scalar creates a
			// one-element list; replacing it with the scalar changes the type.
			if l, ok2 := t.Left.(*List); ok2 && len(l.Exprs) == 0 && t.Right.GetType() == LIST {
				Replace(t, t.Right)
				return true
			}
			// expr + []  ->  expr  (same type-safety guard)
			if r, ok2 := t.Right.(*List); ok2 && len(r.Exprs) == 0 && t.Left.GetType() == LIST {
				Replace(t, t.Left)
				return true
			}
			// A + (B + C)  ->  (A + B) + C
			// Left-rotate right-heavy chains so that any redundant (list)
			// cast at the start of a sub-chain ends up as the right operand
			// of an outer + and can be stripped by optimizeTypecast.
			// Only valid when A or B is already a LIST: if both are scalars,
			// (A + B) becomes scalar addition/concatenation (or a type error
			// such as vector + rotation) instead of prepending two elements.
			if inner, ok2 := t.Right.(*Binop); ok2 && inner.Op == '+' && inner.GetType() == LIST &&
				(t.Left.GetType() == LIST || inner.Left.GetType() == LIST) {
				newLeft := &Binop{yy: t.yy, Op: '+', Left: t.Left, Right: inner.Left}
				Replace(t, &Binop{yy: t.yy, Op: '+', Left: newLeft, Right: inner.Right})
				return true
			}
		}
		// (x + "a") + "b"  ->  x + "ab"
		// Left-associative parsing keeps string constants apart whenever a
		// non-foldable term interrupts a chain: in
		// `"lit" + llChar(13) + "a" + "b" + ...` every fold pairs the
		// accumulated non-constant left with ONE constant right, so without
		// this rule the whole tail stays as single-character literals (seen
		// in a real script after the tab/CR fold guard).  Concatenation is
		// associative, the merged constants are adjacent and effect-free,
		// and the non-constant prefix keeps its position, so evaluation
		// order is unchanged.  (StringConstant.Binop used to claim a mirror
		// rule for `"a" + ("b" + expr)`; it was unreachable and P1/U6 deleted
		// it, so that direction is simply not folded -- the LIST left-rotation
		// above has no STRING counterpart.)  Both merged pieces are existing
		// valid literals, so the merge is literal-safe (tab/CR can only come
		// from the pieces themselves; see stringLiteralSafe).
		if t.GetType() == STRING {
			if rc, ok := unwrapExpr(t.Right).(*StringConstant); ok {
				if inner, ok2 := unwrapExpr(t.Left).(*Binop); ok2 && inner.Op == '+' && inner.GetType() == STRING {
					if lc, ok3 := unwrapExpr(inner.Right).(*StringConstant); ok3 {
						merged := &StringConstant{yy: lc.yy, Val: lc.Val + rc.Val}
						repl := &Binop{yy: t.yy, Op: '+', Left: inner.Left, Right: merged}
						// Priced like the full fold above: "ab" is a new
						// literal, and "a" and "b" may outlive it.
						if !concatFoldGrows(t, repl) {
							Replace(t, repl)
							return true
						}
					}
				}
			}
		}
		// x + 0 -> x is restricted to INTEGER results.  For lists, `list +
		// 0` appends 0 to the list, so dropping the 0 would lose the
		// appended element.  For FLOAT, `-0.0 + 0` normalizes to +0.0
		// (IEEE), but dropping the add keeps -0.0 -- and atan2/division/
		// (string) all observe the sign of zero in SL (Report2 E4).
		if t.GetType() == INTEGER {
			// x + 0  ->  x
			if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
				Replace(t, t.Left)
				return true
			}
			// 0 + x  ->  x
			if ic, ok := t.Left.(*IntConstant); ok && ic.Val == 0 {
				Replace(t, t.Right)
				return true
			}
		}

	case '-':
		// x - 0  ->  x  (subtraction is not defined on lists in LSL, so
		// the LIST guard is defensive rather than required)
		if t.GetType() != LIST {
			if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
				Replace(t, t.Left)
				return true
			}
		}

	case '^', '|':
		// x ^ 0  ->  x   and   x | 0  ->  x   (and both with the operands
		// swapped).  Zero is the identity for both operators, so unlike the
		// || and != rules below this holds in EVERY context, not just a
		// boolean one -- the value is unchanged, not merely the truthiness.
		// Only the constant is dropped, so an operand with side effects is
		// still evaluated exactly once.
		//
		// `0 ^ x` is a shape elslc PRODUCES itself, from the `n != m ->
		// n ^ m` rewrite below, so without this it emitted a form it could
		// have simplified further.
		if t.GetType() == INTEGER {
			if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
				Replace(t, t.Left)
				return true
			}
			if ic, ok := t.Left.(*IntConstant); ok && ic.Val == 0 {
				Replace(t, t.Right)
				return true
			}
			// x ^ -1  ->  ~x   and   -1 ^ x  ->  ~x  (all contexts, -5B/site)
			// Exact bit-for-bit identity in 32-bit two's complement.
			if t.Op == '^' {
				if ic, ok := t.Right.(*IntConstant); ok && ic.Val == -1 {
					Replace(t, &Prefix{yy: t.yy, Op: '~', Right: t.Left})
					return true
				}
				if ic, ok := t.Left.(*IntConstant); ok && ic.Val == -1 {
					Replace(t, &Prefix{yy: t.yy, Op: '~', Right: t.Right})
					return true
				}
			}
		}

	case BOOLEAN_OR:
		// x || 0  ->  x  and  0 || x  ->  x, in a BOOLEAN context only.
		// `||` yields 0 or 1, so this changes the value whenever x is neither
		// (`0 || 5` is 1, not 5) -- but an if/while/for condition, an operand
		// of && or ||, and the operand of ! all read only the truthiness, and
		// `x || 0` is true exactly when x is.  LSL's || does not
		// short-circuit, so the surviving operand is evaluated either way.
		if t.GetType() == INTEGER && isBoolContext(t) {
			if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
				Replace(t, t.Left)
				return true
			}
			if ic, ok := t.Left.(*IntConstant); ok && ic.Val == 0 {
				Replace(t, t.Right)
				return true
			}
		}

	case BOOLEAN_AND:
		// x && c  ->  x  and  c && x  ->  x, c a non-zero integer constant,
		// in a BOOLEAN context only -- the mirror of `x || 0` above.  `&&`
		// yields 0 or 1, so `5 && 1` is 1, not 5, but a consumer that reads
		// only the truthiness sees x's.  LSL's && does not short-circuit, so
		// x is evaluated either way, and the constant has no effect to lose.
		//
		// ExpandPureAndIf already loses the constant in an `if` with no
		// `else` (it becomes an `if (1)` that is folded away), but not in an
		// `if` with an `else`, a loop condition, or under `!`.
		//
		// The surviving operand must already be an integer.  A string, list,
		// vector or rotation operand is lowered to a comparison first (and
		// this rule then fires on the next pass); a key or float operand is
		// an error that must not be laundered into a bare `if (k)`.
		if t.GetType() == INTEGER && isBoolContext(t) {
			if ic, ok := t.Right.(*IntConstant); ok && ic.Val != 0 && t.Left.GetType() == INTEGER {
				Replace(t, t.Left)
				return true
			}
			if ic, ok := t.Left.(*IntConstant); ok && ic.Val != 0 && t.Right.GetType() == INTEGER {
				Replace(t, t.Right)
				return true
			}
		}

	case '=':
		// a = a  ->  a  (no-op self-assignment)
		lr, rok := t.Right.(*LValue)
		ll, lok := t.Left.(*LValue)
		if rok && lok && sameVariable(lr, ll) {
			Replace(t, t.Left)
			return true
		}

	case EQ:
		lr, rok := t.Right.(*LValue)
		ll, lok := t.Left.(*LValue)
		if rok && lok && sameVariable(lr, ll) && selfCompareSafe(ll.GetType()) {
			// a == a  ->  1
			Replace(t, &IntConstant{parent: lr.parent, yy: lr.yy, Val: 1})
			return true
		}
		// 1 == cmp  ->  cmp  (and cmp == 1  ->  cmp)
		// Safe because comparison/boolean ops always return 0 or 1.
		if ic, ok := t.Left.(*IntConstant); ok && ic.Val == 1 {
			if inner := isBoolBinop(t.Right); inner != nil {
				Replace(t, inner)
				return true
			}
		}
		if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 1 {
			if inner := isBoolBinop(t.Left); inner != nil {
				Replace(t, inner)
				return true
			}
		}
		if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
			// llStringLength(s) == 0  ->  s == ""
			if c, ok := t.Left.(*Call); ok && c.Name == "llStringLength" && len(c.Parameters) == 1 {
				Replace(t, &Binop{yy: t.yy, Op: EQ, Left: c.Parameters[0], Right: &StringConstant{yy: t.yy}})
				return true
			}
			// n == 0  ->  !n  (integer operand)
			if t.Left.GetType() == INTEGER {
				Replace(t, &Prefix{yy: t.yy, Op: '!', Right: t.Left})
				return true
			}
		}
		if ic, ok := t.Left.(*IntConstant); ok && ic.Val == 0 {
			// 0 == llStringLength(s)  ->  s == ""
			if c, ok := t.Right.(*Call); ok && c.Name == "llStringLength" && len(c.Parameters) == 1 {
				Replace(t, &Binop{yy: t.yy, Op: EQ, Left: c.Parameters[0], Right: &StringConstant{yy: t.yy}})
				return true
			}
			// 0 == n  ->  !n  (integer operand)
			if t.Right.GetType() == INTEGER {
				Replace(t, &Prefix{yy: t.yy, Op: '!', Right: t.Right})
				return true
			}
		}
		// n == -1  ->  !(~n)  and  -1 == n  ->  !(~n)  (integer operand, all contexts)
		// Produces exact 0/1; saves 3B/site (39 -> 36) plus ~40B spill when n is a call.
		if ic, ok := t.Right.(*IntConstant); ok && ic.Val == -1 && t.Left.GetType() == INTEGER {
			Replace(t, &Prefix{yy: t.yy, Op: '!', Right: &Prefix{yy: t.yy, Op: '~', Right: t.Left}})
			return true
		}
		if ic, ok := t.Left.(*IntConstant); ok && ic.Val == -1 && t.Right.GetType() == INTEGER {
			Replace(t, &Prefix{yy: t.yy, Op: '!', Right: &Prefix{yy: t.yy, Op: '~', Right: t.Right}})
			return true
		}

	case NEQ:
		lr, rok := t.Right.(*LValue)
		ll, lok := t.Left.(*LValue)
		if rok && lok && sameVariable(lr, ll) && selfCompareSafe(ll.GetType()) {
			// a != a  ->  0
			Replace(t, &IntConstant{parent: lr.parent, yy: lr.yy, Val: 0})
			return true
		}
		if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
			// llStringLength(s) != 0  ->  s != ""
			if c, ok := t.Left.(*Call); ok && c.Name == "llStringLength" && len(c.Parameters) == 1 {
				Replace(t, &Binop{yy: t.yy, Op: NEQ, Left: c.Parameters[0], Right: &StringConstant{yy: t.yy}})
				return true
			}
			// n != 0  ->  n  (integer, boolean context only)
			if t.Left.GetType() == INTEGER && isBoolContext(t) {
				Replace(t, t.Left)
				return true
			}
		}
		// 0 != llStringLength(s)  ->  s != ""
		// 0 != n  ->  n  (the same rewrite with the operands swapped).
		// Without this the constant-on-the-left spelling fell through to the
		// n ^ m rewrite below and emitted `0 ^ n`, which then hit no identity
		// rule either: `if (0 != x)` cost 16 bytes and `if (0 ^ x)` 12, where
		// `if (x)` costs 6.
		if ic, ok := t.Left.(*IntConstant); ok && ic.Val == 0 {
			if c, ok := t.Right.(*Call); ok && c.Name == "llStringLength" && len(c.Parameters) == 1 {
				Replace(t, &Binop{yy: t.yy, Op: NEQ, Left: c.Parameters[0], Right: &StringConstant{yy: t.yy}})
				return true
			}
			if t.Right.GetType() == INTEGER && isBoolContext(t) {
				Replace(t, t.Right)
				return true
			}
		}
		// n != -1  ->  ~n  and  -1 != n  ->  ~n  (integer, boolean context only)
		// ~n is 0 iff n == -1, non-zero otherwise.  Saves 9B vs != -1, 5B vs ^ -1,
		// and eliminates the -1 live stack spill (~40B) when n is a call such as
		// llSubStringIndex or llListFindList.
		if isBoolContext(t) {
			if ic, ok := t.Right.(*IntConstant); ok && ic.Val == -1 && t.Left.GetType() == INTEGER {
				Replace(t, &Prefix{yy: t.yy, Op: '~', Right: t.Left})
				return true
			}
			if ic, ok := t.Left.(*IntConstant); ok && ic.Val == -1 && t.Right.GetType() == INTEGER {
				Replace(t, &Prefix{yy: t.yy, Op: '~', Right: t.Right})
				return true
			}
		}
		// n != m  ->  n ^ m  (integer, boolean context, 8 -> 4 bytes)
		// Only when both operands are side-effect-free; otherwise the
		// assignment inside (e.g. "(i=1) != j") must keep its != form
		// so that downstream passes can track the assignment correctly.
		if t.Left.GetType() == INTEGER && t.Right.GetType() == INTEGER &&
			isBoolContext(t) && !consumerIsNot(t) &&
			!hasSideEffect(t.Left) && !hasSideEffect(t.Right) {
			Replace(t, &Binop{yy: t.yy, Op: '^', Left: t.Left, Right: t.Right})
			return true
		}

	case '>':
		// llStringLength(s) > 0  ->  s != ""
		if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
			if c, ok := t.Left.(*Call); ok && c.Name == "llStringLength" && len(c.Parameters) == 1 {
				Replace(t, &Binop{yy: t.yy, Op: NEQ, Left: c.Parameters[0], Right: &StringConstant{yy: t.yy}})
				return true
			}
		}

	case '<':
		// 0 < llStringLength(s)  ->  s != ""
		if ic, ok := t.Left.(*IntConstant); ok && ic.Val == 0 {
			if c, ok := t.Right.(*Call); ok && c.Name == "llStringLength" && len(c.Parameters) == 1 {
				Replace(t, &Binop{yy: t.yy, Op: NEQ, Left: c.Parameters[0], Right: &StringConstant{yy: t.yy}})
				return true
			}
		}

	case '*':
		if right, ok := t.Right.(NumericConstant); ok {
			switch v := right.(type) {
			case *IntConstant:
				switch v.Val {
				case 0:
					// x * 0  ->  0  (integer only)
					// Replacing with IntConstant(0) would change the type for
					// vector/quaternion (zero vector vs integer 0, parse error)
					// or for float-in-list (element stringifies as "0" vs "0.000000").
					if !hasSideEffect(t.Left) && t.GetType() == INTEGER {
						Replace(t, t.Right)
						return true
					}
				case 1:
					// x * 1  ->  x
					Replace(t, t.Left)
					return true
				case 2:
					// x * 2  ->  x + x  (integer local variable, 10 -> 6 bytes)
					// Restricted to plain LValues (Expr==nil) because inlined parameters
					// carry the parameter's INTEGER type even when the argument is a float.
					// Excludes globals (see isGlobalVar): the extra read is a regression.
					if lv, ok2 := t.Left.(*LValue); ok2 && lv.Expr == nil && lv.GetType() == INTEGER && !isGlobalVar(lv) {
						chain := &Binop{yy: t.yy, Op: '+', Left: t.Left, Right: lv.Clone().(Expression)}
						Replace(t, mathInArith(chain, t.Parent()))
						return true
					}
				case 3:
					// x * 3  ->  (x+x)+x  (integer local variable, not globals)
					if lv, ok2 := t.Left.(*LValue); ok2 && lv.Expr == nil && lv.GetType() == INTEGER && !isGlobalVar(lv) {
						xx := &Binop{yy: t.yy, Op: '+', Left: t.Left, Right: lv.Clone().(Expression)}
						chain := &Binop{yy: t.yy, Op: '+', Left: xx, Right: lv.Clone().(Expression)}
						Replace(t, mathInArith(chain, t.Parent()))
						return true
					}
					// x * 4 is left as-is: the (x+x)+(x+x) add chain is a tie for
					// fast-slot locals and a regression for slot-5+ (measured).
				}
			case *FloatConstant:
				if v.Val == 1 {
					// x * 1.0  ->  x  (only when types match: int*1.0 is FLOAT,
					// dropping 1.0 would change the result to INTEGER which is
					// observable in list element / (string) / (list) contexts)
					if t.Left.GetType() == t.GetType() {
						Replace(t, t.Left)
						return true
					}
				}
			}
		} else if left, ok := t.Left.(NumericConstant); ok {
			switch v := left.(type) {
			case *IntConstant:
				switch v.Val {
				case 0:
					// 0 * x  ->  0  (integer only — see x * 0 case above)
					if !hasSideEffect(t.Right) && t.GetType() == INTEGER {
						Replace(t, t.Left)
						return true
					}
				case 1:
					// 1 * x  ->  x
					Replace(t, t.Right)
					return true
				case 2:
					// 2 * x  ->  x + x  (integer local variable, not globals)
					if lv, ok2 := t.Right.(*LValue); ok2 && lv.Expr == nil && lv.GetType() == INTEGER && !isGlobalVar(lv) {
						chain := &Binop{yy: t.yy, Op: '+', Left: t.Right, Right: lv.Clone().(Expression)}
						Replace(t, mathInArith(chain, t.Parent()))
						return true
					}
				case 3:
					if lv, ok2 := t.Right.(*LValue); ok2 && lv.Expr == nil && lv.GetType() == INTEGER && !isGlobalVar(lv) {
						xx := &Binop{yy: t.yy, Op: '+', Left: t.Right, Right: lv.Clone().(Expression)}
						chain := &Binop{yy: t.yy, Op: '+', Left: xx, Right: lv.Clone().(Expression)}
						Replace(t, mathInArith(chain, t.Parent()))
						return true
					}
					// 4 * x is left as-is (see x * 4 above).
				}
			case *FloatConstant:
				if v.Val == 1 {
					// 1.0 * x  ->  x  (only when types match — see x * 1.0)
					if t.Right.GetType() == t.GetType() {
						Replace(t, t.Right)
						return true
					}
				}
			}
		}

	case '/':
		if right, ok := t.Right.(NumericConstant); ok {
			switch t.Left.GetType() {
			case FLOAT, VECTOR:
				// x / c  ->  x * (1/c)  (float/vector divisor)
				v := *right.Float()
				if v.Val == 0 {
					t.yy.Errorf(E9101, "divide by 0")
					return false
				}
				if v.Val == 1 {
					Replace(t, t.Left)
					return true
				}
				// Only exact when c is a power of two whose reciprocal is
				// float32-representable.  For any other divisor 1/c rounds,
				// and x*(1/c) can differ from x/c by 1 ulp (e.g. 5.0/3.0 vs
				// 5.0*(1/3.0)).
				if frac, _ := math.Frexp(v.Val); frac != 0.5 && frac != -0.5 {
					return false
				}
				recip := 1 / v.Val
				if float64(float32(recip)) != recip {
					return false // overflows or loses bits in float32
				}
				v.Val = recip
				t.Op = '*'
				t.Right = &v
				return true
			case INTEGER:
				i, ok := right.(*IntConstant)
				if !ok {
					return false
				}
				if i.Val == 0 {
					// A divisor that is (or has been const-prop'd to) the
					// constant 0 -- whether `expr / 0` as written, or
					// `0 / 0` after `t.Left` resolves to a constant -- is a
					// division by zero the optimizer can see at compile
					// time.  The optimizer must not silently emit code it
					// knows will crash with a Math Error at runtime, so
					// this is a hard compile error, as it was before E5.
					t.yy.Errorf(E9102, "divide by 0")
					return false
				}
				if i.Val == 1 {
					Replace(t, t.Left)
					return true
				}
				if i.Val == -1 {
					// x / -1  ->  -x
					Replace(t, &Prefix{yy: t.yy, Op: '-', Right: t.Left})
					return true
				}
				// `x / 2^n -> x >> n` is unsafe for signed x: integer
				// division truncates toward zero, but arithmetic right
				// shift truncates toward negative infinity.  They differ
				// when x < 0 and the division has a non-zero remainder
				// (e.g. -1/2 = 0 but -1>>1 = -1).  Without static sign
				// information on x, the rewrite would silently corrupt
				// results, so leave the division alone.
				return false
			}
		}
		// `0 / x -> 0` was removed: when x is a non-constant divisor its
		// zero-ness can't be proven, and `0 / 0` is a runtime Math Error
		// that kills the script in SL -- folding to 0 would silently
		// remove that crash (Report2 E5).  A constant nonzero divisor is
		// already handled by the both-constant fold above this switch.

	case SHIFT_LEFT:
		// Left shift is compiled to a function call (~13 bytes); addition and
		// multiplication are cheaper.  For a plain LValue, small shifts use
		// addition chains; for non-LValue expressions or larger shifts, multiply
		// by the power of two (saves ~2-4 bytes vs the shift call).
		ic, ok := t.Right.(*IntConstant)
		if !ok || ic.Val < 0 {
			break
		}
		// Globals are excluded (isGlobalVar): the add-chain expansion below is
		// a regression for them.  A global instead falls through to the
		// expr<<n -> expr*(2^n) rules, which read it once and beat the shift
		// call without adding repeated reads.
		isIntLV := func(e Expression) (*LValue, bool) {
			lv, ok := e.(*LValue)
			return lv, ok && lv.Expr == nil && lv.GetType() == INTEGER && !isGlobalVar(lv)
		}
		switch ic.Val {
		case 0:
			// x << 0  ->  x
			if !hasSideEffect(t.Left) {
				Replace(t, t.Left)
				return true
			}
		case 1:
			// x << 1  ->  x + x  (plain LValue, 14 -> 4+ bytes)
			if lv, ok := isIntLV(t.Left); ok {
				chain := &Binop{yy: t.yy, Op: '+', Left: t.Left, Right: lv.Clone().(Expression)}
				Replace(t, mathInArith(chain, t.Parent()))
				return true
			}
			// expr << 1  ->  expr * 2  (saves ~2 bytes over shift call)
			if t.Left.GetType() == INTEGER && !hasSideEffect(t.Left) {
				// '*' binds tighter than '<<', so a looser left operand
				// (e.g. `a + b << 1`) has to keep its grouping.
				t.Left = parenOperand(t.Left, '*', false)
				t.Op = '*'
				t.Right = &IntConstant{yy: t.yy, Val: 2}
				// Rewritten in place, so nothing calls Replace to fix the
				// parents: the new constant has none, and a left operand
				// wrapped in parentheses still names t rather than the
				// wrapper (I17).
				reparent(t)
				return true
			}
		case 2:
			// x << 2  ->  x * 4  (the (x+x)+(x+x) add chain is a tie for
			// fast-slot locals and a regression for slot-5+, so prefer the
			// multiply, which reads x once and beats the shift call).
			if t.Left.GetType() == INTEGER && !hasSideEffect(t.Left) {
				t.Left = parenOperand(t.Left, '*', false)
				t.Op = '*'
				t.Right = &IntConstant{yy: t.yy, Val: 4}
				reparent(t) // as for << 1 (I17)
				return true
			}
		default:
			// x << n  ->  x * (2^n)  for n >= 3  (multiply cheaper than shift call)
			if ic.Val < 31 && t.Left.GetType() == INTEGER && !hasSideEffect(t.Left) {
				t.Left = parenOperand(t.Left, '*', false)
				t.Op = '*'
				t.Right = &IntConstant{yy: t.yy, Val: int32(1) << ic.Val}
				reparent(t) // as for << 1 (I17)
				return true
			}
		}
	case SHIFT_RIGHT:
		if ic, ok := t.Right.(*IntConstant); ok && ic.Val == 0 {
			// x >> 0  ->  x
			if !hasSideEffect(t.Left) {
				Replace(t, t.Left)
				return true
			}
		}
	case ADD_ASSIGN, SUB_ASSIGN:
		// x += 1 -> ++x and x -= 1 -> --x, shared with mathStmt.  A sub-
		// expression has no enclosing AStatement to re-check, so it cannot
		// honour no-elide here (allowReadZero=false); mathStmt handles the
		// no-elide case on the statement form.
		return reduceIncDecAssign(t, false)
	}

	return false
}
