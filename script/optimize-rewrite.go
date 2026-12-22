package script

import (
	"math"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/quark-idlemind/elsl/script/lslmath"
)

// Rewrite is the unified per-node bottom-up rewrite pass.  It applies in
// one DepthFirst walk every local rewrite that previously lived in
// OptimizeMath, OptimizeCalls, OptimizeConstSlice, FixNot, FixBool, and
// the expression-level cases of Optimize1.  Order within a single node
// visit goes constant-folding -> identity-call removal -> strength
// reduction -> bool/not coercion -> shape cleanups.
//
// The outer fixed-point loop in Optimize handles cross-node convergence
// (e.g. when one rule produces a node shape another rule could simplify
// further) -- this pass only guarantees that every applicable rule has
// been considered once per node per iteration.
func (s *Script) Rewrite() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	s.reparentIfNeeded()

	noElide := s.lexer.pragmas["no-elide"]
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *AStatement:
			if mathStmt(t, noElide) {
				changed = true
			}
		case *For:
			if mathForClause(t.Expr1, noElide) {
				changed = true
			}
			if mathForClause(t.Expr3, noElide) {
				changed = true
			}
		case *FloatConstant:
			if mathFloat(t) {
				changed = true
			}
		case *Call:
			// A call argument is stored into the callee's parameter slot, so
			// a float32-typed argument is a narrowing boundary (D46): fold a
			// constant float argument tree at double precision and narrow.
			for i, p := range t.Parameters {
				if fc := foldFloatBoundary(p); fc != nil {
					t.Parameters[i] = fc
					reparent(t)
					changed = true
				}
			}
			// Constant-fold first (compile-time evaluation of pure ll calls):
			// it removes the call entirely and the rest of the chain has
			// nothing left to do.
			if foldConstCall(t) {
				changed = true
				return true
			}
			if foldConstSlice(t) {
				changed = true
				return true
			}
			if foldChainListOp(t) {
				changed = true
				return true
			}
			if mathCall(t) {
				changed = true
			}
			if t.Name == "llListReplaceList" && len(t.Parameters) >= 4 {
				// llListReplaceList(L, [], start, end) is exactly
				// llDeleteSubList(L, start, end) for ALL index values --
				// in-world-confirmed across n=0/1/5 and every in/out-of-bounds
				// and inverted-range case (sl_bench/verify-listreplace-delete*).
				// Both index args are kept in the same order, so even
				// side-effecting indices (i++) are preserved.  No index guard
				// is needed; elslsim's llListReplaceList edge model is wrong here
				// (do not trust a --sim divergence on this rewrite).
				srcElems := flattenListChain(t.Parameters[1])
				if srcElems != nil && len(srcElems) == 0 {
					renameCall(t, "llDeleteSubList")
					t.Parameters[1] = t.Parameters[2]
					t.Parameters[2] = t.Parameters[3]
					t.Parameters = t.Parameters[:3]
					changed = true
				}
			}
		case *Binop:
			if roundLiveFloatOperands(t) {
				changed = true
			}
			if mathBinop(t) {
				changed = true
				return true
			}
			if t.Op == BOOLEAN_AND || t.Op == BOOLEAN_OR {
				if fixBoolBinop(t) {
					changed = true
				}
			}
			// Plain assignment into a float lvalue is a narrowing boundary:
			// a constant float RHS folds at double precision and narrows
			// (D46).  Compound assignments are NOT: their RHS is a live
			// operand of the implied arithmetic.
			//
			// The boundary narrows the VARIABLE.  The assignment's own value
			// is rounded too for a global or a component, but for a local or
			// a parameter it is the unrounded double: `(a = big + one) -
			// 16777216.0` is 1.0 in SL while a reads 0.0 (measured, V15 and
			// S31).  Where that value is discarded or goes into another
			// store the fold is exact (assignValueNarrows).  Where it is
			// used live (`(a = 1.0 / 3) * 3.0`) the fold rounds it, a
			// last-bits change S29 allows by default and keep-precision
			// does not (foldFloatAssign).
			if t.Op == '=' && t.Left != nil && t.Left.GetType() == FLOAT {
				if fc := foldFloatAssign(s.lexer, t); fc != nil {
					t.Right = fc
					reparent(t)
					changed = true
				}
			}
		case *Prefix:
			if t.Op == '-' {
				// -<1,2,3> folds componentwise (C77).  FoldNegatedLiterals
				// folds `-` onto a SCALAR constant once at the top of
				// Translate (it is where grammar.y used to do it), which is
				// why no pass has ever needed a scalar unary fold, but it
				// cannot do that for a container: `-<1,2,3>` is a Prefix over
				// a Vector.  Without
				// this the same expression folded under a $const, a global
				// initializer and a stencil formal -- all of which ask
				// constEval -- and stayed in source form when it was nested
				// in a larger expression, which is the one place no evaluator
				// is consulted.
				//
				// Deliberately narrower than `constEval(t)`: a FLOAT scalar
				// operand is left exactly as it is.  The unfolded float
				// shapes that reach here are the ones T26/C71 spell by hand
				// -- an infinity, and `-(float)"nan"`, whose sign bit is
				// observable through llList2CSV -- and this is not the change
				// that re-decides how those print.
				if c := negateContainer(t.yy, unwrapExpr(t.Right)); c != nil {
					Replace(t, c)
					changed = true
					return true
				}
				// -<integer constant> folds to one IntConstant (C69).
				// FoldNegatedLiterals already does exactly this for a literal
				// written under the minus, so this is that same rewrite
				// applied to the shape that pass cannot see, because it runs
				// before propagation does: a NAME that constant propagation
				// turned into a literal only later
				// (`integer c = 12345; ... llListen(-c, ...)`).  Without it
				// the first compile emitted `-12345` and a second compile of
				// that output emitted `4294967295`-style unsigned -- a
				// non-idempotence, and the dearer of the two spellings: a
				// literal under a unary minus costs one more Mono byte than a
				// plain positive literal, whose cost does not depend on its
				// magnitude (sl_bench/Raw Results.md, Operators table,
				// `g = g + 1` 5 bytes against `g = g + -1` 6).
				//
				// INTEGERS ONLY.  The float side is a settled and OPPOSITE
				// rule -- a negative float is emitted as `((float)-x)` -- and
				// the negative-zero spelling (C77) depends on the sign bit
				// surviving, so no FloatConstant arm belongs here.  P1/U1 tried
				// one and it moved four goldens: a written `-2.5` and a
				// propagated `-scale` are the same node HERE, and the settled
				// spellings for them differ, which is exactly why the scalar
				// fold has to run before propagation instead (OptimizerSafety
				// section 24).
				//
				// Negating in wrapped int32 is the value SL computes: Mono's
				// integer arithmetic is unchecked, so -INT_MIN is INT_MIN
				// there as it is here, and FoldNegatedLiterals folds the
				// written form the same way.
				if ic, ok := unwrapExpr(t.Right).(*IntConstant); ok {
					Replace(t, &IntConstant{yy: t.yy, Val: -ic.Val})
					changed = true
					return true
				}
			}
			if t.Op == '~' {
				if inner, ok := unwrapExpr(t.Right).(*Prefix); ok && inner.Op == '~' {
					// ~~x  ->  x
					Replace(t, inner.Right)
					changed = true
					return true
				}
			}
			if t.Op == '-' {
				if inner, ok := unwrapExpr(t.Right).(*Prefix); ok && inner.Op == '-' {
					// -(-x)  ->  x
					Replace(t, inner.Right)
					changed = true
					return true
				}
			}
			if t.Op == '!' {
				// !<integer constant> folds to a constant.  This is the exact
				// residue $used leaves behind: README documents the
				// `!$used(F)` guard form, and once $used resolves to TRUE the
				// condition is `!1`, which was emitted verbatim -- so the
				// guarded feature shipped as dead code (a dead
				// `if (!1) llOwnerSay("...")` costs ~70 bytes plus the branch).
				// Pure constant -> constant, so no boolean-context subtlety:
				// unlike `0 || x -> x`, the value cannot change.
				if ic, ok := unwrapExpr(t.Right).(*IntConstant); ok {
					v := int32(0)
					if ic.Val == 0 {
						v = 1
					}
					Replace(t, &IntConstant{yy: t.yy, Val: v})
					changed = true
					return true
				}
				if fixNotPrefix(t) {
					changed = true
				}
			}
		case *If:
			if cleanupIf(t) {
				changed = true
			}
		case *Typecast:
			if optimizeTypecast(t) {
				changed = true
			}
		case *CompoundExpression:
			if unwrapCompound(t) {
				changed = true
			}
		case *LValue:
			if foldConstLValue(t) {
				changed = true
			}
		case *Block:
			// Drop nested bare blocks whose every statement has been elided
			// (tryFoldChain folding a write chain through an inlined body's
			// block leaves `{ }` behind).  Only a Block inside a Statements
			// list is a candidate -- an if/while body Block is a field, not
			// a list entry, and is left alone.
			if removeEmptyBlockStmts(t) {
				changed = true
			}
		// The remaining cases are the float32 narrowing boundaries (D46):
		// a constant float expression whose double value is not float32-
		// exact cannot fold in a live position, but at these stores SL
		// itself narrows, so the whole tree folds at double precision and
		// narrows here.
		case *VariableDecl:
			if t.Type == FLOAT {
				if fc := foldFloatBoundary(t.Value); fc != nil {
					t.Value = fc
					reparent(t)
					changed = true
				}
			}
		case *Return:
			// Not a narrowing boundary (E-F5): under keep-precision only a
			// float32-exact value folds; by default it rounds (S29).
			if fc := foldFloatReturn(s.lexer, t.Expr); fc != nil {
				t.Expr = fc
				reparent(t)
				changed = true
			}
		case *List:
			for i, e := range t.Exprs {
				if fc := foldFloatBoundary(e); fc != nil {
					t.Exprs[i] = fc
					reparent(t)
					changed = true
				}
			}
		case *Vector:
			for _, p := range []*Expression{&t.X, &t.Y, &t.Z} {
				if fc := foldFloatBoundary(*p); fc != nil {
					*p = fc
					reparent(t)
					changed = true
				}
			}
		case *Quaternion:
			for _, p := range []*Expression{&t.X, &t.Y, &t.Z, &t.S} {
				if fc := foldFloatBoundary(*p); fc != nil {
					*p = fc
					reparent(t)
					changed = true
				}
			}
		}
		return true
	})
}

// RewriteListAppends rewrites `list_var += [e1..en]` (1 <= n <= 3) into
// separate `list_var += e1; ...; list_var += en` statements.  Adding a
// single element to a list is cheaper than adding a list to a list; the
// per-element form beats the combined list form up to 3 elements.  At 4+
// elements RewriteListLiterals produces (list)e1+e2+... which is already
// optimal.  This runs before RewriteListLiterals so that those small list
// literals are never passed to the Mono compiler in bracket form.
func (s *Script) RewriteListAppends() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	s.reparentIfNeeded()
	globalSrcs := cilBuildGlobalSrcs(s)
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		b, ok := n.(*Block)
		if !ok {
			return true
		}
		i := 0
		for i < len(b.Statements) {
			stmts := expandListAppend(b.Statements[i], globalSrcs)
			if stmts == nil {
				i++
				continue
			}
			tail := append([]Statement{}, b.Statements[i+1:]...)
			b.Statements = append(b.Statements[:i], stmts...)
			b.Statements = append(b.Statements, tail...)
			// The new statements are built here and the list's
			// elements and target move into them, so every one of
			// those nodes still names its old parent (the discarded
			// List or Binop) or none.  Nothing marks the tree dirty
			// for a later reader, so set them now (I17).
			for _, st := range stmts {
				st.SetParent(b)
				reparent(st)
			}
			i += len(stmts)
		}
		return true
	})
}

// containsCall reports whether e contains a function call anywhere.
func containsCall(e Expression) bool {
	found := false
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if _, ok := n.(*Call); ok {
			found = true
			return false
		}
		return true
	})
	return found
}

// expandListAppend checks whether stmt is `list_var += [e1..en]` with
// 1 <= n <= 3 and returns n replacement statements; otherwise nil.
func expandListAppend(stmt Statement, globalSrcs map[*Source]bool) []Statement {
	as, ok := stmt.(*AStatement)
	if !ok {
		return nil
	}
	bin, ok := as.Node.(*Binop)
	if !ok || bin.Op != ADD_ASSIGN {
		return nil
	}
	lv, ok := bin.Left.(*LValue)
	if !ok || lv.GetType() != LIST {
		return nil
	}
	lst, ok := bin.Right.(*List)
	if !ok || len(lst.Exprs) == 0 || len(lst.Exprs) >= 4 {
		return nil
	}
	// `lst += [e1..en]` evaluates every element against the pre-append lst and
	// only then appends.  Rewriting to sequential `lst += ei` appends e1..e(i-1)
	// before ei is evaluated, so any element after the first that observes lst
	// would see a longer list.  An element observes lst by naming it directly,
	// or -- when lst is global -- by calling a function that reads it.  Bail in
	// either case.  The first element is always safe: it runs before any append
	// in both forms.
	lstGlobal := lv.Source == nil || globalSrcs[lv.Source]
	for _, e := range lst.Exprs[1:] {
		if exprNameSet(e)[lv.Name] {
			return nil
		}
		if lstGlobal && containsCall(e) {
			return nil
		}
	}
	stmts := make([]Statement, len(lst.Exprs))
	for j, e := range lst.Exprs {
		var lvNode Expression
		if j == 0 {
			lvNode = lv
		} else {
			lvNode = lv.Clone().(*LValue)
		}
		stmts[j] = &AStatement{
			yy: as.yy,
			Node: &Binop{
				yy:    bin.yy,
				Op:    ADD_ASSIGN,
				Left:  lvNode,
				Right: e,
			},
		}
	}
	return stmts
}

// RewriteListLiterals converts all remaining non-empty list literals in
// executable code to the (list)a + b + ... form, which the LSL Mono
// compiler encodes more compactly.  This runs after the main optimization
// loop so that constant folding (foldConstSlice) can first eliminate
// lists that are fully computable at compile time.
func (s *Script) RewriteListLiterals() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*List)
		if !ok {
			return true
		}
		rewriteListLiteral(t, chain)
		return true
	})
	s.reparentIfNeeded()
	s.tightenListChains()
}

// tightenListChains removes the redundant (list) cast that the rewrite above
// leaves at the head of a chain APPENDED to another list.
//
//	notes + [name]        ->  notes + (list)name        ->  notes + name
//	items + [a, b]        ->  items + ((list)a + b)     ->  items + a + b
//
// Both cleanups already exist: optimizeTypecast drops `list_expr + (list)T`
// and OptimizeMath left-rotates `A + (B + C)` so that the cast reaches that
// rule as a right operand.  Neither ever sees these casts, because
// RewriteListLiterals is the pass that CREATES them and it runs after the
// optimize loops have finished -- which is why compiling elslc's own output a
// second time used to shrink it by six bytes per appended literal (26 corpus
// files, ~210 bytes).  Re-applying the two rules here closes that gap at the
// point the casts appear.
//
// The rotation is evaluation-order neutral: LSL evaluates binary operands
// right-to-left, so `A + (B + C)` evaluates C, B, A and `(A + B) + C`
// evaluates C, B, A as well.  rewriteListLiteral has already refused to build
// a chain whose elements could not be reordered at all, so nothing here needs
// a second side-effect guard.
func (s *Script) tightenListChains() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	// A rotation exposes a fresh cast one level down, so iterate; the bound is
	// the same defensive one the optimize loops use.
	for i := 0; i < 50; i++ {
		changed := false
		s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
			t, ok := n.(*Binop)
			if !ok || t.Op != '+' || t.GetType() != LIST {
				return true
			}
			// A + (B + C)  ->  (A + B) + C  (only when A or B is LIST; see mathBinop)
			if inner, ok := t.Right.(*Binop); ok && inner.Op == '+' && inner.GetType() == LIST &&
				(t.Left.GetType() == LIST || inner.Left.GetType() == LIST) {
				left := &Binop{yy: t.yy, Op: '+', Left: t.Left, Right: inner.Left}
				changed = Replace(t, &Binop{yy: t.yy, Op: '+', Left: left, Right: inner.Right}) || changed
				return true
			}
			// list_expr + (list)T  ->  list_expr + T
			if tc, ok := t.Right.(*Typecast); ok && tc.Type == LIST &&
				tc.Value.GetType() != LIST && t.Left.GetType() == LIST {
				changed = Replace(tc, tc.Value) || changed
			}
			return true
		})
		if !changed {
			break
		}
	}
}

// foldConstLValue replaces an LValue whose Expr is a literal constant
// with that constant.  Inlining non-numeric/non-string values is left
// alone; bigger constants only pay off when each use is folded into
// further simplifications.
func foldConstLValue(t *LValue) bool {
	switch t.Expr.(type) {
	case *FloatConstant, *IntConstant, *StringConstant:
		val := constEval(t.Expr)
		if val == nil {
			return false
		}
		return replaceKeyAware(t, val)
	}
	return false
}

// unwrapCompound removes redundant CompoundExpression wrappers:
// ((expr)) -> (expr); (constant) -> constant; (lvalue) -> lvalue;
// (call) -> call.
func unwrapCompound(t *CompoundExpression) bool {
	changed := false
	if ce, ok := t.Expr.(*CompoundExpression); ok {
		t.Expr = ce.Expr
		reparent(t)
		changed = true
	}
	if isConstant(t.Expr) {
		if Replace(t, constEval(t.Expr)) {
			return true
		}
	}
	switch et := t.Expr.(type) {
	case *LValue:
		if Replace(t, et) {
			return true
		}
	case *Call:
		if Replace(t, et) {
			return true
		}
	}
	return changed
}

// optimizeTypecast applies the two cleanups previously in Optimize1's
// second walk: constant-folding the cast value, and removing the cast
// when source and target types match.
func optimizeTypecast(t *Typecast) bool {
	if e := constTypecast(t); e != nil {
		if t.Type != FLOAT || e.GetType() != INTEGER {
			return Replace(t, e)
		}
		return false
	}
	if t.Type == t.Value.GetType() {
		return Replace(t, t.Value)
	}
	// list_expr + (list)T  ->  list_expr + T  when T is a non-list scalar.
	// In a list-append context the cast is redundant: both list+(list)T and
	// list+T append T as a single element.
	if t.Type == LIST && t.Value.GetType() != LIST {
		if p, ok := t.Parent().(*Binop); ok && p.Op == '+' &&
			p.Right == Expression(t) && p.Left.GetType() == LIST {
			return Replace(t, t.Value)
		}
	}
	return false
}

// negateComparison returns the logical complement of b's operator, such that
// `!(A op B)` and `(A neg B)` are the same VALUE -- not merely the same truth --
// for every A and B the operand types admit.  Returns ok=false for operators
// without such a complement (&&, ||, arithmetic, etc.) and for the one operand
// shape where the identity does not hold.
//
// The four ORDERED comparisons complement exactly for FLOAT operands too, NaN
// included, because SL's `>=` and `<=` are defined as `!(A < B)` and
// `!(A > B)` (measured, A-F4; lslmath.FloatGE).  `!(A < B)` is then `A >= B`
// by definition, `!(A <= B)` is `!!(A > B)`, which is `A > B` as a 0/1 value,
// and likewise for the other two.  Under IEEE-754, where every ordered
// comparison with a NaN is false, none of the four would hold, and C70
// restricted them to INTEGER operands on that reasoning; SL is not IEEE here.
//
//   - `==` on LIST operands.  List `==` is true-iff-equal-length (0 or 1) but
//     list `!=` is the length DIFFERENCE, so `!(A == B)` is 1 where `A != B` is
//     3.  Equally true in a condition, different as a value.  The reverse
//     direction is sound and is kept: `!(A != B)` is 1 exactly when the length
//     difference is 0, which is what `A == B` returns.  Same list-comparison
//     asymmetry isBoolBinop records.
func negateComparison(b *Binop) (KeyWord, bool) {
	switch b.Op {
	case EQ:
		if b.Left.GetType() == LIST || b.Right.GetType() == LIST {
			return 0, false
		}
		return NEQ, true
	case NEQ:
		return EQ, true
	case '<':
		return GEQ, true
	case '>':
		return LEQ, true
	case LEQ:
		return '>', true
	case GEQ:
		return '<', true
	}
	return 0, false
}

// fixNotPrefix replaces `!x` with the explicit equality form when x is
// not an integer (LSL's `!` is only defined on integers).  Originally
// FixNot in optimize-check.go.
//
// The two arms here are OPTIMIZATIONS -- their input was already legal LSL and
// they just spend fewer instructions.  The type arms are not, and live in
// lowerNotPrefix so the no-optimize path can perform them too.
func fixNotPrefix(t *Prefix) bool {
	right := unwrapExpr(t.Right)
	// !(!x)  ->  x != 0  (double NOT normalises to boolean)
	// Depth-first guarantees the inner ! has already been processed; if the
	// inner was a comparison it has been negated to a Binop by now and this
	// check will simply not match, letting the Binop path below handle it.
	if inner, ok := right.(*Prefix); ok && inner.Op == '!' && doubleNotNormalises(inner.Right.GetType()) {
		Replace(t, &Binop{yy: t.yy, Op: NEQ, Left: inner.Right, Right: &IntConstant{yy: t.yy, Val: 0}})
		return true
	}
	if b, ok := right.(*Binop); ok {
		if neg, ok := negateComparison(b); ok {
			b.Op = neg
			return Replace(t, b)
		}
	}
	return lowerNotPrefix(t)
}

// doubleNotNormalises reports whether `!(!x)` may be rewritten as `x != 0` for
// an inner operand of type t.  Only where that comparison is itself legal LSL:
// integer and float.  It is NOT legal for a key -- `k != 0` has no allowedOps
// row, and a key's truth is not "differs from zero" anyway -- and the unguarded
// rewrite used to turn `!(!k)` into a confusing
// "key != integer: invalid type combination" instead of the message that names
// what is actually wrong with it.  The other four types never reach here: the
// depth-first walk has already lowered the inner `!` to a comparison.
func doubleNotNormalises(t KeyWord) bool { return t == INTEGER || t == FLOAT }

// lowerNotPrefix performs the REQUIRED half of the `!` rewrite: the part
// without which the emitted expression is not legal LSL.  Second Life's `!` is
// integer-only -- measured, 2026-08-03, C17/C19 -- and eLSL extends it by
// comparing the operand against its type's zero value, so that comparison has
// to appear in the OUTPUT.  Same obligation as the implicit string-concat cast,
// and for the same reason: an optimizer-resident lowering vanishes under
// --noopt and leaves a script Second Life refuses.
//
// The zero values are SL's own conditional truth, type by type, measured on the
// cell that could have been wrong: a rotation's zero is ZERO_ROTATION
// `<0,0,0,1>`, while all-zeros `<0,0,0,0>` is TRUE.
//
// float and key are absent on purpose and are refused by checkUnaryOperand
// instead; see notPrefixLowered for why.
func lowerNotPrefix(t *Prefix) bool {
	// !(!f)  ->  f != 0.  Restricted to a float operand -- the required half of
	// doubleNotNormalises.  `!!i` is already legal LSL, so normalising it is an
	// optimization and does not belong on the no-optimize path.
	if inner, ok := unwrapExpr(t.Right).(*Prefix); ok && inner.Op == '!' && inner.Right.GetType() == FLOAT {
		return Replace(t, &Binop{yy: t.yy, Op: NEQ, Left: inner.Right, Right: &IntConstant{yy: t.yy, Val: 0}})
	}
	switch t.Right.GetType() {
	case STRING:
		return Replace(t, &CompoundExpression{
			yy: t.yy,
			Expr: &Binop{
				yy:    t.yy,
				Op:    EQ,
				Left:  t.Right,
				Right: &StringConstant{yy: t.yy},
			},
		})
	case LIST:
		return Replace(t, &CompoundExpression{
			yy: t.yy,
			Expr: &Binop{
				yy:    t.yy,
				Op:    EQ,
				Left:  t.Right,
				Right: &List{yy: t.yy},
			},
		})
	case VECTOR:
		return Replace(t, &CompoundExpression{
			yy: t.yy,
			Expr: &Binop{
				yy:   t.yy,
				Op:   EQ,
				Left: t.Right,
				Right: &Vector{
					yy: t.yy,
					X:  zeroFloat(t.yy),
					Y:  zeroFloat(t.yy),
					Z:  zeroFloat(t.yy),
				},
			},
		})
	case QUATERNION:
		return Replace(t, &CompoundExpression{
			yy: t.yy,
			Expr: &Binop{
				yy:   t.yy,
				Op:   EQ,
				Left: t.Right,
				Right: &Quaternion{
					yy: t.yy,
					X:  zeroFloat(t.yy),
					Y:  zeroFloat(t.yy),
					Z:  zeroFloat(t.yy),
					S:  oneFloat(t.yy),
				},
			},
		})
	}
	return false
}

// LowerNotPrefixes runs the required `!` lowering over the whole script.
// Translate calls it on the no-optimize path, where the Rewrite walk that
// normally performs it never runs -- without this, --noopt printed `!s`
// verbatim and Second Life answered "ERROR : Type mismatch", the same hazard
// the CheckUndefined call in that same block closes for the implicit string
// cast (coerceStringConcat).  (--pp still prints it verbatim: it returns before
// Translate and is documented as a formatter that does not type-check.)
//
// It also has to run BEFORE CheckUndefined, which refuses a `!` operand SL will
// not take: the four types below have a lowering and must not be refused, and
// they only look like integers to that check once this walk has rewritten them.
func (s *Script) LowerNotPrefixes() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if t, ok := n.(*Prefix); ok && t.Op == '!' {
			lowerNotPrefix(t)
		}
		return true
	})
}

// branchElided reports whether an if branch has been reduced to a no-op: an
// empty statement, an elided statement, or a block with nothing executable
// left in it.  A Label counts as executable and keeps the branch (it may
// still be a jump target).
func branchElided(n Node) bool {
	switch b := n.(type) {
	case *EmptyStatement, *NoStatement:
		return true
	case *Block:
		for _, st := range b.Statements {
			if isExecutable(st) {
				return false
			}
		}
		return true
	}
	return false
}

// cleanupIf applies EVERY If-level simplification that applies to t and reports
// whether anything changed.  It is the one place the four rules live, shared by
// the optimize loop's Rewrite walk and by ElideEmptyWarnBranches after it
// (C72), so the pass that runs LAST does not have the smaller repertoire.  That
// is what makes the output second-compile stable: the after-the-loop caller
// runs the same rules as the in-loop one, leaving compile two nothing to find.
//
// "Every rule that applies", not "the first rule that applies".  Emptying one
// arm is what MAKES the next rule apply -- an elided else clears to nil, which
// is what lets the drop rule see a one-armed `if` -- so a rule that returned
// early shipped a dead `if (!g) { }` that a second compile deleted (C72).
//
// The order is not arbitrary, and clearing an elided else appears twice on
// purpose.  It runs BEFORE the flip so `if (!c) X else ;` keeps its one arm
// instead of being swapped into `if (c) ; else X` and negated straight back,
// and AGAIN after it because a flip moves an elided THEN into the else slot.
// The two runs cannot both fire: the flip needs a non-nil else, so the first
// run firing disables it.
func cleanupIf(t *If) bool {
	changed := clearElidedElse(t)
	if flipIfNot(t) {
		changed = true
	}
	if clearElidedElse(t) {
		changed = true
	}
	if invertEmptyThen(t) {
		changed = true
	}
	if dropElidedIf(t) {
		changed = true
	}
	return changed
}

// clearElidedElse drops an else branch that has been reduced to a no-op.
func clearElidedElse(t *If) bool {
	if t.Else == nil || !branchElided(t.Else) {
		return false
	}
	t.Else = nil
	return true
}

// dropElidedIf removes an `if` that has no else and whose then-branch has been
// reduced to a no-op, so nothing is left but the test.
//
// This one DOES need a side-effect guard, in contrast to the inversion below:
// there is no branch left to evaluate the condition for, so removing the `if`
// removes the only evaluation of it.  A condition that calls something
// therefore becomes a bare expression statement rather than disappearing --
// `if (f()) { }` is `f();`, which is also what a second compile of the former
// produces (Optimize1's own rule for an `if` no part of which has an effect).
//
// The replacement for a condition with no effect follows the printability rule
// the other elisions use: NoStatement inside a block, but EmptyStatement in a
// branch position, where printing nothing would let the enclosing header
// capture the statement that follows.
func dropElidedIf(t *If) bool {
	if t.Else != nil || !branchElided(t.Body) {
		return false
	}
	var empty Statement
	switch t.Parent().(type) {
	case *Block:
		empty = &NoStatement{yy: t.yy}
	case *If, *While, *For, *Do:
		empty = &EmptyStatement{yy: t.yy}
	default:
		return false
	}
	if hasSideEffect(t.Expr) {
		return Replace(t, exprStatement(t.yy, t.Expr))
	}
	return Replace(t, empty)
}

// invertEmptyThen rewrites `if (c) ; else X` to `if (!c) X`, where the
// then-branch has been reduced to a no-op -- by ElideTailReturns in the loop,
// or by CheckWarns after it (C47).
//
// No side-effect guard is needed here, unlike dropping the `if` outright: the
// condition is still evaluated exactly once, and only its VALUE is negated.
//
// The complement is built rather than folded out of a synthesized `!` so that
// what it emits is legal LSL for every type it accepts (complementCondition),
// and the integer form is put through fixNotPrefix here rather than left for
// the loop's own walk, so that a caller running AFTER the loop gets the same
// `a != b` a caller inside it does.  Two spellings of one condition would
// otherwise differ only by which pass produced them, and the second compile of
// the output would print the other one.  For the same reason the paren
// wrapExpr adds is unwrapped again when the operand did not need it: the loop's
// unwrapCompound would have removed it, so leaving it makes `!(f())` a
// statement a second compile rewrites to `!f()`.
func invertEmptyThen(t *If) bool {
	if t.Else == nil || !branchElided(t.Body) {
		return false
	}
	// A constant condition belongs to the constant-if folder, not here.
	// Complementing one just builds a second constant expression for that
	// folder to reduce -- and the caller after the loop is running when the
	// folder no longer is, so `if (<1,2,3>) ; else X` became
	// `if (<1,2,3> == <0,0,0>) X`, which the folder deletes outright on the
	// next compile.  Bailing leaves the empty arm the loop itself leaves.
	if isConstant(unwrapExpr(t.Expr)) {
		return false
	}
	neg := complementCondition(t.yy, t.Expr)
	if neg == nil {
		return false
	}
	t.Expr = neg
	t.Body = t.Else
	t.Else = nil
	reparent(t)
	narrowConstFloats(neg)
	if not, ok := neg.(*Prefix); ok && !fixNotPrefix(not) {
		if ce, ok := not.Right.(*CompoundExpression); ok {
			unwrapCompound(ce)
		}
	}
	return true
}

// narrowConstFloats applies the loop's own whole-float narrowing (mathFloat) to
// a subtree that was just built, with all of that function's guards.  Same
// reason invertEmptyThen calls fixNotPrefix: a condition synthesized AFTER the
// optimize loop has to print what the loop's output would have printed, and a
// vector zero left as `<0.0, 0.0, 0.0>` is `<0, 0, 0>` on the second compile.
func narrowConstFloats(e Expression) {
	e.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if fc, ok := n.(*FloatConstant); ok {
			mathFloat(fc)
		}
		return true
	})
}

// complementCondition builds an expression that is TRUE exactly when c is
// FALSE, for use as an inverted `if` condition.  It returns nil for the one
// type whose truth has no complement expressible in LSL.
//
// The zero values are lowerNotPrefix's -- SL's own conditional truth, type by
// type, including the cell that could have been wrong (a rotation's zero is
// ZERO_ROTATION `<0,0,0,1>`; all-zeros is TRUE).  The comparison is built here
// instead of by lowering a synthesized `!` because two of the six types cannot
// travel that road:
//
//   - FLOAT has no `!` at all.  checkUnaryOperand refuses `!f` and names the
//     replacement in the message ("write (f == 0.0)"), because `&&`, `||` and
//     `!` agree on which types they extend to and float is out of that set on
//     purpose (toBoolCoerces).  That is a rule about what an AUTHOR may write;
//     `f == 0` in the compiler's OUTPUT is plain LSL and always was.
//
//   - Every lowerNotPrefix arm wraps its comparison in a CompoundExpression,
//     which is right in the middle of a larger expression and wrong here: an
//     `if` condition is already parenthesised, so the wrapper ships as a second
//     pair of parens that a second compile removes.
//
// KEY is the type with no complement.  SL's truth for a key is "a valid
// non-null UUID" -- measured -- and neither `k == NULL_KEY` nor `k == ""`
// expresses it, so `if (k) { } else X` keeps its empty branch.  That is a size
// cost, not a correctness one.
func complementCondition(yy yySymType, c Expression) Expression {
	switch c.GetType() {
	case INTEGER:
		return &Prefix{yy: yy, Op: '!', Right: wrapExpr(c)}
	case FLOAT:
		// NaN is truthy and `NaN == 0` is false, so this complement holds for
		// it.
		return &Binop{yy: yy, Op: EQ, Left: c, Right: &IntConstant{yy: yy}}
	case STRING:
		return &Binop{yy: yy, Op: EQ, Left: c, Right: &StringConstant{yy: yy}}
	case LIST:
		// List `==` is true-iff-equal-LENGTH, so `L == []` is true exactly
		// when L is empty, which is what is wanted.  (The asymmetric `!=`,
		// which returns the length difference, is not used here.)
		return &Binop{yy: yy, Op: EQ, Left: c, Right: &List{yy: yy}}
	case VECTOR:
		return &Binop{yy: yy, Op: EQ, Left: c, Right: &Vector{
			yy: yy,
			X:  zeroFloat(yy),
			Y:  zeroFloat(yy),
			Z:  zeroFloat(yy),
		}}
	case QUATERNION:
		return &Binop{yy: yy, Op: EQ, Left: c, Right: &Quaternion{
			yy: yy,
			X:  zeroFloat(yy),
			Y:  zeroFloat(yy),
			Z:  zeroFloat(yy),
			S:  oneFloat(yy),
		}}
	}
	return nil
}

// flipIfNot rewrites `if (!a) { T } else { F }` to `if (a) { F } else { T }`.
// Swapping the branches eliminates the NOT instruction, saving one bytecode op.
// Only fires when an else branch exists; without one there is nothing to swap.
func flipIfNot(t *If) bool {
	if t.Else == nil {
		return false
	}
	p, ok := unwrapExpr(t.Expr).(*Prefix)
	if !ok || p.Op != '!' {
		return false
	}
	t.Expr = p.Right
	t.Body, t.Else = t.Else, t.Body
	reparent(t)
	return true
}

// fixBoolBinop coerces non-integer operands of && and || into integer
// boolean expressions via ToBool.  Originally FixBool in
// optimize-check.go.
//
// The standard-mode refusal here is a FALLBACK.  CheckStandardCoercions refuses
// the same combinations from Translate, on the tree as parsed, and that is the
// refusal a --std user actually gets (C13): a check that runs from inside the
// optimize loop can only see what the folds and the elision passes have left
// behind.  This arm still stands because a Binop synthesized after Translate --
// AutoInline clones a callee body into the loop -- has never been past that
// check, and refusing it here is better than lowering it silently.
func fixBoolBinop(t *Binop) bool {
	if t.yy.lex != nil && t.yy.lex.standard() {
		if bad := boolBinopExtension(t); bad != nil {
			refuseBoolExtension(&t.yy, t.Op, bad)
		}
		// Either way nothing is lowered: with no coercion to make there is
		// nothing to do, and with one it is the extension just refused.
		return false
	}
	return lowerBoolBinop(t)
}

// lowerBoolBinop performs the REQUIRED half of the && / || rewrite: eLSL's
// coercion of a non-integer operand to a boolean, `s != ""` and friends.
// Second Life's && and || are integer-only -- measured, 2026-08-02, C13,
// all 78 non-integer cells are "Type mismatch" -- so the comparison has to
// appear in the OUTPUT or SL refuses elslc's own work.  That makes this a
// lowering and not an optimization, and it is why LowerBoolBinops exists: with
// the optimizer off Rewrite never runs and --noopt refused ordinary eLSL that
// compiles by default (C12).  Same obligation, and same history, as the
// implicit string-concat cast and the `!` lowering above.
func lowerBoolBinop(t *Binop) bool {
	left := ToBool(t.Left)
	right := ToBool(t.Right)
	if left == nil && right == nil {
		return false
	}
	if left != nil {
		t.Left = left
	}
	if right != nil {
		t.Right = right
	}
	reparent(t)
	return true
}

// LowerBoolBinops runs the required && / || coercion over the whole script.
// Translate calls it on the no-optimize path, where the Rewrite walk that
// normally performs it never runs -- without this, `if (s && 1)` was REFUSED
// under --noopt ("string && integer: invalid type combination") while
// compiling by default, so --noopt rejected valid eLSL rather than merely
// leaving it unoptimized (C12).
//
// Like LowerNotPrefixes it has to run BEFORE CheckUndefined, which is the pass
// that reports the invalid combination: the operands only look like integers to
// that check once this walk has rewritten them.  (--pp still prints the
// operand verbatim: it returns before Translate and is documented as a
// formatter that does not type-check.)
func (s *Script) LowerBoolBinops() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if t, ok := n.(*Binop); ok && (t.Op == BOOLEAN_AND || t.Op == BOOLEAN_OR) {
			lowerBoolBinop(t)
		}
		return true
	})
}

// boolBinopExtension returns the operand of a && or || that eLSL coerces and
// standard LSL refuses, or nil if there is none.  The left operand wins when
// both are non-integer: one message per operator names the first thing to fix.
func boolBinopExtension(t *Binop) Expression {
	if t.Op != BOOLEAN_AND && t.Op != BOOLEAN_OR {
		return nil
	}
	if t.Left != nil && toBoolCoerces(t.Left.GetType()) {
		return t.Left
	}
	if t.Right != nil && toBoolCoerces(t.Right.GetType()) {
		return t.Right
	}
	return nil
}

// refuseBoolExtension reports an eLSL boolean coercion under #pragma standard.
// The one E3018 origin: &&, || and ! all reach it, so that a --std user gets
// the same sentence whichever operator they wrote.
//
// The remedy is the lowering elslc would have applied, spelled out for the
// author to paste -- `s != ""` for the binary operators, `s == ""` for `!`,
// which is exactly the sense difference between them.
func refuseBoolExtension(yy *yySymType, op KeyWord, operand Expression) {
	rule, cmp := "standard LSL's && and || are integer-only", "!="
	if op == '!' {
		rule, cmp = "standard LSL's ! is integer-only", "=="
	}
	yy.Errorf(E3018, "%v with a %v operand is an eLSL extension: %s; write (%v %s %s) instead",
		op, operand.GetType(), rule, operand, cmp, zeroValueSpelling(operand.GetType()))
}

// zeroValueSpelling is the LSL literal each coercible type is compared against
// -- SL's own conditional truth for that type, measured (C13-results.md).  The
// rotation cell is the one that could have been wrong: ZERO_ROTATION is
// `<0,0,0,1>` and all-zeros `<0,0,0,0>` is TRUE.  Kept beside ToBool's arms and
// lowerNotPrefix's; the three have to agree.
func zeroValueSpelling(t KeyWord) string {
	switch t {
	case STRING:
		return `""`
	case LIST:
		return "[]"
	case VECTOR:
		return "<0.0, 0.0, 0.0>"
	case QUATERNION:
		return "<0.0, 0.0, 0.0, 1.0>"
	}
	return ""
}

// CheckStandardCoercions refuses eLSL's IMPLICIT COERCIONS under
// #pragma standard: a non-integer operand of `&&`, `||` or `!`, and the
// conversion to string in a concatenation.  Those two are the whole set --
// `standard()` has 42 call sites, and the 37 in lex.go and grammar.y all fire
// during the read and the parse, where nothing can have transformed anything
// yet.  These are the only refusals that were left to a later phase.  The
// remaining five are this pass's own: the mode gate and the per-node Binop and
// Prefix tests below, plus the two fallback arms in fixBoolBinop and
// coerceStringConcat that this pass took the real refusal away from.
//
// Second Life's three boolean operators are integer-only with no exception
// whatever: 78 non-integer cells measured in world 2026-08-02, every one of them
// "Type mismatch", in both operand positions and whether or not the other
// operand is a constant that decides the result
// (LOCAL/inworld-tasks/C13-results.md).
//
// It runs from TRANSLATE, over the tree as parsed, and that placement is the
// whole fix (C13).  The refusals used to live in fixBoolBinop and
// coerceStringConcat, inside the optimize loop, where they could only refuse a
// violation that had survived everything upstream of them:
//
//	if (l || 1)			the fold decided the operator away
//	if (0) { if (l || n) ... }	dead-code elision carried it off
//	f() { if (l || n) ... }		an uncalled function was never compiled
//
// SL type-checks all three and refuses all three.  A conformance check whose
// verdict depends on what an unrelated pass did first is not a conformance
// check, and no reordering WITHIN Rewrite fixes that -- by the time any part of
// Rewrite runs, the dead branch and the uncalled function are already gone.
// Only running before any transform does it.
//
// That the answer is right is not a new judgement about the language: this pass
// runs at exactly the point where Translate's no-optimize block already ran
// CheckUndefined, so what --std now says is what --std --noopt has always said.
//
// `!` had no standard() arm at all until now: --std lowered `!l` to `l == []`
// and emitted it, an eLSL extension applied silently in the mode that exists to
// refuse them.
//
// float and key are deliberately not mentioned here.  Neither has a coercion to
// refuse -- ToBool has no arm for either -- and they are already refused in
// every mode, by the operator type table for `&&`/`||` and by checkUnaryOperand
// for `!`, with messages that name their own remedies.  Widening this check to
// them would only replace those with a worse one.
func (s *Script) CheckStandardCoercions() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	// One whole-tree walk, and only in standard mode: enhanced mode has
	// nothing to refuse and does not pay for the walk.
	if !s.lexer.standard() {
		return
	}
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Binop:
			// The per-node lexer, not the script's: an included source whose
			// path starts with `$` is an internal definition file and is exempt
			// from standard mode, exactly as fixBoolBinop has it.
			if t.yy.lex == nil || !t.yy.lex.standard() {
				return true
			}
			if bad := boolBinopExtension(t); bad != nil {
				refuseBoolExtension(&t.yy, t.Op, bad)
			}
			if other := stringConcatExtension(t); other != nil {
				refuseStringConcatExtension(&t.yy, other)
			}
		case *Prefix:
			if t.Op != '!' || t.Right == nil {
				return true
			}
			if t.yy.lex == nil || !t.yy.lex.standard() {
				return true
			}
			if toBoolCoerces(t.Right.GetType()) {
				refuseBoolExtension(&t.yy, t.Op, t.Right)
			}
		}
		return true
	})
}

// trigFoldLimit is the size of argument from which llSin, llCos and llTan
// are not folded.  SL computes them as the x87 fsin, fcos and fptan
// instructions do, measured 2026-12-13 against the instructions themselves
// (LOCAL/explore/euler-dataset/probe2/t9.py): an argument of 2^63 or more
// comes back unchanged (llSin(1e20) is 1e20), and below that the
// instructions reduce the argument against a 66-bit pi, which stops giving
// the true sine at about 1e9.  Across 400,000 random arguments the folded
// value and the instructions' never differed below 1e9; the limit leaves a
// decade of margin.  lslmath does not model the instructions, so a larger
// argument is left for SL to evaluate.
const trigFoldLimit = 1e8

// foldConstCall implements the constant-folding rules previously in
// OptimizeCalls.  Returns true if the call site was replaced with its
// computed value.  Only fires when every relevant argument is a
// compile-time constant; the helper functions return ok=false when
// they aren't.
func foldConstCall(call *Call) bool {
	if len(call.Parameters) == 0 {
		return false
	}
	switch call.Name {
	case "llGetSubString", "llList2List":
		// llGetSubString(s, 0, -1) -> s
		// llList2List(a, 0, -1) -> a
		if len(call.Parameters) != 3 {
			return false
		}
		var stop int
		start, ok := getIntConstant(call.Parameters[1])
		if ok {
			stop, _ = getIntConstant(call.Parameters[2])
		}
		if start != 0 || stop != -1 {
			return false
		}
		if p := call.Parameters[0]; p.GetType() != call.GetType() {
			return Replace(call, &Typecast{yy: call.yy, Type: call.GetType(), Value: wrapExpr(p)})
		}
		return Replace(call, call.Parameters[0])

	case "llStringLength":
		s, ok := getConstString(call.Parameters[0])
		if !ok {
			return false
		}
		// getConstString returns the decoded value; count characters (runes),
		// matching the simulator's llStringLength.
		return Replace(call, mkInt(call, int32(utf8.RuneCountInString(s))))

	case "llAbs":
		n, ok := getIntConstant(call.Parameters[0])
		if !ok {
			return false
		}
		if n < 0 {
			n = -n
		}
		return Replace(call, mkInt(call, int32(n)))

	case "llFabs":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok {
			return false
		}
		return replaceFloatFold(call, lslmath.LLFabs(f))
	case "llSqrt":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok {
			return false
		}
		return replaceFloatFold(call, math.Sqrt(f))
	case "llSin":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok || math.Abs(f) >= trigFoldLimit {
			return false
		}
		return replaceFloat32Fold(call, lslmath.LLSin(float32(f)))
	case "llCos":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok || math.Abs(f) >= trigFoldLimit {
			return false
		}
		return replaceFloat32Fold(call, lslmath.LLCos(float32(f)))
	case "llTan":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok || math.Abs(f) >= trigFoldLimit {
			return false
		}
		return replaceFloat32Fold(call, lslmath.LLTan(float32(f)))
	case "llAsin":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok {
			return false
		}
		return replaceFloat32Fold(call, lslmath.LLAsin(float32(f)))
	case "llLog":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok {
			return false
		}
		return replaceFloat32Fold(call, lslmath.LLLog(float32(f)))
	case "llLog10":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok {
			return false
		}
		return replaceFloat32Fold(call, lslmath.LLLog10(float32(f)))

	case "llFloor":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok {
			return false
		}
		return Replace(call, mkInt(call, slFloatToInt(math.Floor(f))))
	case "llCeil":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok {
			return false
		}
		return Replace(call, mkInt(call, slFloatToInt(math.Ceil(f))))
	case "llRound":
		f, ok := getConstFloat(call.Parameters[0])
		if !ok {
			return false
		}
		// floor(f + 0.5) with the addition in float32 (B-F1); f is already
		// narrowed to the parameter's float32.
		return Replace(call, mkInt(call, slFloatToInt(float64(lslmath.LLRound(float32(f))))))

	case "llPow":
		if len(call.Parameters) != 2 {
			return false
		}
		base, ok1 := getConstFloat(call.Parameters[0])
		exp, ok2 := getConstFloat(call.Parameters[1])
		if !ok1 || !ok2 {
			return false
		}
		// lslmath.LLPow has SL's non-IEEE cases (D28/D29, and a -0 base);
		// a NaN or infinite result has no literal, and replaceFloatFold bails.
		return replaceFloatFold(call, lslmath.LLPow(base, exp))
	case "llAtan2":
		if len(call.Parameters) != 2 {
			return false
		}
		y, ok1 := getConstFloat(call.Parameters[0])
		x, ok2 := getConstFloat(call.Parameters[1])
		if !ok1 || !ok2 {
			return false
		}
		return replaceFloatFold(call, lslmath.LLAtan2(y, x))

	case "llEuler2Rot":
		// Folded again since 2026-12-13.  The fold was removed on 2026-07-28
		// because `lslmath.LLEuler2Rot` then did not compute what Second Life
		// computes, and folding emitted a WRONG rotation (D53/D53d):
		//
		//	llOwnerSay((string)llEuler2Rot(<2.0, 2.0, 2.0>));
		//	folded:   <-0.62822,  0.13693, -0.62822,  0.43809>
		//	in-world: < 0.62822, -0.13693,  0.62822, -0.43809>
		//
		// `lslmath.LLEuler2Rot` is now a bit-exact model of SL's algorithm
		// (script/lslmath/euler.go), checked against nearly 3000 results
		// measured in-world, on arm64 and amd64 alike.  Its result is always
		// finite, so it always has a literal.
		if len(call.Parameters) != 1 {
			return false
		}
		v, ok := getConstFloat32s(call.Parameters[0], 3)
		if !ok {
			return false
		}
		q := lslmath.LLEuler2Rot([3]float32{v[0], v[1], v[2]})
		return replaceRotationFold(call, q.X, q.Y, q.Z, q.S)

	case "llRot2Euler":
		// Same model, script/lslmath/euler.go, checked against some 2500
		// in-world results.  Its result is never NaN or infinite, whatever
		// the input.
		if len(call.Parameters) != 1 {
			return false
		}
		r, ok := getConstFloat32s(call.Parameters[0], 4)
		if !ok {
			return false
		}
		v := lslmath.LLRot2Euler(lslmath.Quaternion{X: r[0], Y: r[1], Z: r[2], S: r[3]})
		return replaceVectorFold(call, v[0], v[1], v[2])

	case "llModPow":
		if len(call.Parameters) != 3 {
			return false
		}
		base, ok1 := getIntConstant(call.Parameters[0])
		exp, ok2 := getIntConstant(call.Parameters[1])
		mod, ok3 := getIntConstant(call.Parameters[2])
		// SL treats all three arguments as uint32, including a negative
		// base (llModPow(-2,2,5) is 4 if computed signed, 1 in-world --
		// uint32(-2)^2 mod 5 == 1).  Negative modulus: SL does NOT reduce
		// (llModPow(2,3,-5) returned 8 in-world) while big.Int.Exp reduces
		// by |m|.  Negative exponent: big.Int.Exp returns nil when base is
		// not invertible mod m, and SL's behavior there is unverified.
		// Bail on both edges (mod==0 also bails -- unprobed).
		if !ok1 || !ok2 || !ok3 || exp < 0 || mod <= 0 {
			return false
		}
		b := new(big.Int).SetUint64(uint64(uint32(base)))
		e := new(big.Int).SetUint64(uint64(uint32(exp)))
		m := new(big.Int).SetUint64(uint64(uint32(mod)))
		if b.Sign() == 0 {
			// SL gives 0, not 1, for llModPow(0, 0, m) (B-F2).
			return Replace(call, mkInt(call, 0))
		}
		result := new(big.Int).Exp(b, e, m)
		return Replace(call, mkInt(call, int32(result.Int64())))

	case "llToLower":
		s, ok := getConstString(call.Parameters[0])
		if !ok || !isASCII(s) {
			// Mono's invariant-culture casing keeps several non-ASCII
			// code points unchanged where Go's unicode tables would map
			// them (e.g. U+0130 LATIN CAPITAL LETTER I WITH DOT ABOVE ->
			// "i", U+1E9E LATIN CAPITAL LETTER SHARP S -> "ss"). Folding
			// only pure-ASCII constants avoids this divergence
			// (Report2 E10).
			return false
		}
		return foldToString(call, strings.ToLower(s))
	case "llToUpper":
		s, ok := getConstString(call.Parameters[0])
		if !ok || !isASCII(s) {
			return false
		}
		return foldToString(call, strings.ToUpper(s))

	case "llInsertString":
		if len(call.Parameters) != 3 {
			return false
		}
		dst, ok1 := getConstString(call.Parameters[0])
		pos, ok2 := getIntConstant(call.Parameters[1])
		src, ok3 := getConstString(call.Parameters[2])
		if !ok1 || !ok2 || !ok3 {
			return false
		}
		// Index by code point (rune), not byte: LSL strings are not byte-indexed.
		dr := []rune(dst)
		if pos < 0 {
			// SL clamps ANY negative position to 0 (no end-relative
			// indexing here: llInsertString("abc", -1, "X") is "Xabc"
			// in-world, not "abcX").
			pos = 0
		}
		if pos > len(dr) {
			pos = len(dr)
		}
		return foldToString(call, string(dr[:pos])+src+string(dr[pos:]))
	case "llDeleteSubString":
		if len(call.Parameters) != 3 {
			return false
		}
		s, ok1 := getConstString(call.Parameters[0])
		start, ok2 := getIntConstant(call.Parameters[1])
		end, ok3 := getIntConstant(call.Parameters[2])
		if !ok1 || !ok2 || !ok3 {
			return false
		}
		// Index by code point (rune), not byte.
		rs := []rune(s)
		n := len(rs)
		if start < 0 {
			start += n
		}
		if end < 0 {
			end += n
		}
		if start < 0 {
			start = 0
		}
		if start <= end && int32(end)-int32(start)+1 <= 0 {
			// SL counts the range in 32 bits from the clamped start, so
			// [0, 0x7FFFFFFF] overflows and deletes nothing (probed
			// in-world; conformance edge.lsl del_ovf0).
			return foldToString(call, s)
		}
		if end >= n {
			end = n - 1
		}
		if start > end || start >= n || end < 0 {
			return false
		}
		return foldToString(call, string(rs[:start])+string(rs[end+1:]))

	case "llChar":
		n, ok := getIntConstant(call.Parameters[0])
		if !ok {
			return false
		}
		if n == 0 {
			// SL returns the empty string, not a 1-char NUL string.
			return foldToString(call, "")
		}
		return foldToString(call, llCharString(n))
	case "llOrd":
		if len(call.Parameters) != 2 {
			return false
		}
		s, ok1 := getConstString(call.Parameters[0])
		pos, ok2 := getIntConstant(call.Parameters[1])
		if !ok1 || !ok2 {
			return false
		}
		runes := []rune(s)
		if pos < 0 {
			pos += len(runes) // SL indexes negatives from the end
		}
		if pos < 0 || pos >= len(runes) {
			return Replace(call, mkInt(call, 0))
		}
		return Replace(call, mkInt(call, int32(runes[pos])))
	}
	return false
}

// llCharString is what SL's llChar(n) returns for a nonzero n: the character
// with code point n, or U+FFFD for a surrogate, a value past U+10FFFF, a
// negative one, and for the noncharacters 0xFFFE and 0xFFFF.  Go's
// string(rune(n)) gives U+FFFD for the first three by itself but passes 0xFFFE
// and 0xFFFF through, which would make the fold a miscompile.  Only those two
// -- U+FDD0 and U+1FFFF come back unchanged (measured in-world 2026-08-12).
//
// llChar's fold and $char's both go through here, so the two cannot disagree
// (C117).  The caller handles 0, which SL answers with the empty string.
func llCharString(n int) string {
	if n == 0xFFFE || n == 0xFFFF {
		return "\uFFFD"
	}
	return string(rune(n))
}

// foldConstSlice implements the constant-list/string slicing folds
// previously in OptimizeConstSlice.  These overlap partially with
// foldConstCall (e.g. llList2List) but the logic differs: this pass
// folds llList2X/llGetSubString of a *constant collection* with any
// in-range index, while foldConstCall only handles the (0, -1) full-
// slice identity.
//
// Each case below re-asserts the constant's TYPE, because getConstValue only
// establishes that the first argument is CONSTANT.  A failed assertion DECLINES
// THE FOLD AND SAYS NOTHING (U16): the type checker has already refused the
// call, in house style, naming the parameter and what was passed --
//
//	llList2String("abc", 0)
//	-> llList2String parameter `list src' passed string "abc"
//
// -- where the fold's own message named none of those and read like an internal
// assertion.  Three of the four asserts used to report it themselves and, being
// reached from Rewrite, reported it INSTEAD of the parameter-type diagnostic.
//
// The asserts are now unreachable as well as silent, and that is a property of
// another pass rather than of this one: CheckAsWritten (C24/C25) runs the
// parameter-type check from Translate, over the tree as parsed, in every mode,
// and every Errorf is fatal -- so a call whose constant argument is of the wrong
// type never reaches Optimize.  Working from getConstValue outwards, that is
// airtight rather than merely untested: after ExpandConst nothing reaches here
// through getConstValue's *Const arm (verified empty over the suite and over the
// 415-script corpus), so `value` is the argument node itself, and it is a *List
// or a *StringConstant, whose GetType is unconditionally LIST or STRING.  An
// assert fails only when that type is the one checkTypes refuses for the
// parameter -- which is the call CheckAsWritten has already killed.
//
// They are kept, rather than deleted, because they guard a cast: `value` is an
// Expression, and declining the fold is the correct answer to a shape this code
// cannot slice, whereas a bare type assertion would panic.  Their unreachability
// rests on the `g.GetType() == 0` exemption in checkUndefinedNode staying as
// narrow as it is, which is a list that has grown before; if it ever delivers a
// wrong-typed constant here, silence and no fold is the safe outcome.
func foldConstSlice(call *Call) bool {
	if len(call.Parameters) == 0 {
		return false
	}
	value := getConstValue(call.Parameters[0])
	if value == nil {
		return false
	}
	yy := call.YYp()
	switch call.Name {
	case "llList2String", "llList2Key", "llList2Integer",
		"llList2Float", "llList2Vector", "llList2Quaternion", "llList2Rot":
		cList, ok := value.(*List)
		if !ok {
			return false
		}
		if len(call.Parameters) < 2 {
			return false
		}
		index, ok := getIndex(call.Name, call.Parameters[1], len(cList.Exprs))
		if !ok {
			return false
		}
		// Only fold when the dropped elements have no side effects; the
		// optimization replaces the whole call with one element, silently
		// removing any other elements' side effects (e.g. `bump()` calls).
		for i, e := range cList.Exprs {
			if i != index && hasSideEffect(e) {
				return false
			}
		}
		elem := cList.Exprs[index]
		if !listElemFoldOK(call.yy.lex, call.Name, elem) {
			// SL returns a fixed zero/empty value for a type
			// mismatch, or narrows via float32 for llList2Float; don't fold.
			return false
		}
		// Convert when the element type does not match what the function is
		// expected to return (e.g. llList2String on an integer).
		return Replace(call, listElemAsReturnType(elem, listFuncElemType(call.Name), *yy))
	case "llList2List":
		cList, ok := value.(*List)
		if !ok {
			return false
		}
		if len(call.Parameters) < 3 {
			return false
		}
		start, stop, ok := getIndicies(call.Name, call.Parameters[1], call.Parameters[2], len(cList.Exprs))
		if !ok {
			return false
		}
		// Only fold when the dropped elements have no side effects.
		for i, e := range cList.Exprs {
			if (i < start || i > stop) && hasSideEffect(e) {
				return false
			}
		}
		return Replace(call, &List{
			parent: call.parent,
			yy:     cList.yy,
			Exprs:  cList.Exprs[start : stop+1],
		})
	case "llGetSubString":
		sc, ok := value.(*StringConstant)
		if !ok {
			return false
		}
		if len(call.Parameters) < 3 {
			return false
		}
		// Operate on the decoded value, indexed by code point (rune).
		//
		// This is the one encodeLSLString call site with no stringLiteralSafe
		// guard in front of it, and that is deliberate rather than an
		// oversight -- it has been raised as a suspected miscompile more than
		// once, so the reasoning lives here as well as in the tests.  A raw TAB
		// cannot arrive: getString rewrites one to the \t escape, which decodes
		// to four spaces, which is what SL's own compiler makes of both
		// spellings.  A raw CR can arrive, since C56, and encodeLSLString
		// writes it back RAW -- the only spelling that survives, because LSL's
		// \r decodes to the letter r.  Guarding here would not fix anything; it
		// would decline a correct fold on a literal the author wrote with a CR
		// in it.  Pinned by test-getsubstring-literal-safety and by
		// TestCRInLiteralFoldsThroughEncodeLSLString, which carries the raw
		// byte a case file cannot.
		runes := []rune(decodeLSLString(sc.Val))
		start, stop, ok := getIndicies(call.Name, call.Parameters[1], call.Parameters[2], len(runes))
		if !ok {
			return false
		}
		return Replace(call, &StringConstant{
			parent: call.parent,
			yy:     sc.yy,
			Val:    encodeLSLString(string(runes[start : stop+1])),
		})
	case "llSubStringIndex":
		source, ok := value.(*StringConstant)
		if !ok {
			return false
		}
		if len(call.Parameters) < 2 {
			return false
		}
		pattern, ok := getConstValue(call.Parameters[1]).(*StringConstant)
		if !ok {
			return false
		}
		// Code-point index of the match, not byte offset; -1 if absent.
		hay := decodeLSLString(source.Val)
		b := strings.Index(hay, decodeLSLString(pattern.Val))
		idx := int32(-1)
		if b >= 0 {
			idx = int32(utf8.RuneCountInString(hay[:b]))
		}
		return Replace(call, &IntConstant{
			parent: call.parent,
			yy:     source.yy,
			Val:    idx,
		})
	}
	return false
}

// flattenListChain decomposes a list-building expression into its constituent
// elements.  It handles the three forms produced by the optimizer:
//
//	*List{Exprs: [...]}            -- literal list
//	Typecast(LIST, scalar)         -- (list)scalar: a 1-element list
//	Binop(+, chain, scalar_or_list) -- append or concatenate
//
// An LValue of LIST type is opaque; flattenListChain returns nil when one is
// encountered so that callers know the structure cannot be determined.
// The caller is responsible for cloning elements before mutating them.
func flattenListChain(expr Expression) []Expression {
	switch t := expr.(type) {
	case *List:
		return append([]Expression{}, t.Exprs...)
	case *Typecast:
		if t.Type != LIST {
			return nil
		}
		if t.Value.GetType() == LIST {
			// (list)list_expr -- identity cast; flatten the inner expression.
			return flattenListChain(t.Value)
		}
		return []Expression{t.Value}
	case *Binop:
		if t.Op != '+' || t.GetType() != LIST {
			return nil
		}
		left := flattenListChain(t.Left)
		if left == nil {
			return nil
		}
		if t.Right.GetType() == LIST {
			// Right side is a list being concatenated -- recurse.
			right := flattenListChain(t.Right)
			if right == nil {
				return nil
			}
			return append(left, right...)
		}
		// Right is a scalar being appended as a single element.
		return append(left, t.Right)
	}
	return nil // opaque (LValue, Call, etc.)
}

// constListChain recognizes a constant list written in the `(list)a + b + ...`
// spelling and returns the `[a, b, ...]` literal it is equivalent to, or nil
// when the chain is not one (an opaque operand, a non-constant element, a
// nested list).
//
// That spelling is the one elslc EMITS -- RewriteListLiterals lowers every
// literal to it because Mono encodes it more compactly -- but only the literal
// is recognized as a compile-time constant, so a global initializer written
// the way elslc prints it was demoted to a runtime assignment in state_entry
// while the identical `[a, b]` stayed a global.  Compiling elslc's own output
// therefore cost a global slot and an init statement that the first compile
// did not (S1c).
//
// Every element is a constant here, so the left-to-right literal and the
// right-to-left `+` chain evaluate to the same list with no side effects to
// reorder -- which is what makes this recognition safe where the general
// normalization of the two spellings is not.
func constListChain(e Expression) *List {
	if e == nil || e.GetType() != LIST {
		return nil
	}
	if _, isLiteral := e.(*List); isLiteral {
		return nil
	}
	elems := flattenListChain(e)
	if len(elems) == 0 {
		return nil
	}
	out := make([]Expression, len(elems))
	for i, el := range elems {
		v := constEval(el)
		if v == nil && isConstant(el) {
			v = el
		}
		// A list element that is itself a list has no LSL representation, so
		// a chain that flattened to one is not the literal it looks like.
		if v == nil || !isConstant(v) || v.GetType() == LIST {
			return nil
		}
		out[i] = v
	}
	return &List{yy: e.YY(), Exprs: out}
}

// listFuncElemType returns the type each llList2X function extracts from
// the list.  Returns 0 for functions that do not extract a typed element.
func listFuncElemType(name string) KeyWord {
	switch name {
	case "llList2String":
		return STRING
	case "llList2Key":
		return LLKEY
	case "llList2Integer":
		return INTEGER
	case "llList2Float":
		return FLOAT
	case "llList2Vector":
		return VECTOR
	case "llList2Rot", "llList2Quaternion":
		return QUATERNION
	}
	return 0
}

// listElemAsReturnType adapts a folded list ELEMENT to the type its llList2X
// accessor returns.  Returns elem unchanged when no conversion is needed.
//
// The accessor's return value passes through a slot of that type, and for
// llList2Float that slot is float32 -- so an integer element folds to the
// NARROWED float constant, not to a cast of itself.  A (float) cast is not a
// store and does not narrow: `(float)16777217` is an exact double, confirmed
// in live SL, while `llList2Float([16777217], 0)` returns 16777216.0.  Folding
// to the cast substitutes a non-store for a store and keeps a value the
// runtime never returns -- the same defect M6 found in the inliner, one slot
// over.  Every other conversion this function makes is exact, so a cast is the
// right lowering for those.
func listElemAsReturnType(elem Expression, target KeyWord, yy yySymType) Expression {
	if target == 0 || elem.GetType() == target {
		return elem
	}
	if target == FLOAT {
		if ic, ok := elem.(*IntConstant); ok {
			return floatSlotConst(ic)
		}
	}
	return &Typecast{yy: yy, Type: target, Value: elem}
}

// listFuncFoldOK reports whether extracting an element of type elemType via
// the list2X function name can be folded, given the function's runtime
// conversion behavior:
//
//   - llList2String/Integer/Float perform free numeric/string conversion
//     (matching a (string)/(integer)/(float) cast), so any elemType folds.
//   - llList2Key returns the element for STRING or LLKEY (key and string are
//     interchangeable in LSL) and "" for every other type.
//   - llList2Vector/Rot/Quaternion return the element ONLY when it is
//     already that exact type, and a fixed zero value (ZERO_VECTOR,
//     ZERO_ROTATION) otherwise -- they do NOT parse a string like "<1,2,3>".
//
// Confirmed in-world (sl_bench/verify-simsem.lsl): llList2Key([5],0) == ""
// (not "5") and llList2Vector(["<1,2,3>"],0) == ZERO_VECTOR (not <1,2,3>).
// When this returns false, the constant fold must bail (not insert a
// converting cast) rather than produce SL's fixed zero/empty value.
// listElemFoldOK extends listFuncFoldOK with the float32 narrowing guard for
// llList2Float: SL narrows the returned float through a float32 slot, so
// folding llList2Float([elem], 0) to elem or (float)elem is only sound when
// elem is already float32-narrow (floatSubstSafe), is a STRING (whose (float)
// cast parses float32), or is an *IntConstant (which listElemAsReturnType
// narrows via floatSlotConst).  By default (S29) the fold may skip the list
// store's rounding of the last bits, but not of an element that can leave
// float32's range (floatSubstOK, S32).
func listElemFoldOK(lex *yyLex, name string, elem Expression) bool {
	if !listFuncFoldOK(name, elem.GetType()) {
		return false
	}
	if name == "llList2Float" {
		if elem.GetType() == STRING {
			return true
		}
		if _, ok := elem.(*IntConstant); ok {
			return true
		}
		return floatSubstOK(lex, elem)
	}
	return true
}

func listFuncFoldOK(name string, elemType KeyWord) bool {
	switch name {
	case "llList2String":
		// llList2String renders a vector/rotation with the 6-decimal LIST
		// representation, e.g. "<1.000000, 2.000000, 3.000000>", NOT the
		// 5-decimal "(string)<1,2,3>" cast -- so folding to a (string)
		// typecast would change the output. Bail for those types; every
		// other element type's list representation matches its (string)
		// cast. (Round 116, in-world.)
		return elemType != VECTOR && elemType != QUATERNION
	case "llList2Key":
		return elemType == STRING || elemType == LLKEY
	case "llList2Integer", "llList2Float":
		// Returns 0 for vector/rotation/key elements; string/integer/float
		// inter-convert (parse-or-truncate). (integer)key and (float)key are
		// type errors in LSL, so bail for key elements rather than emitting
		// an invalid cast (in-world confirmed: llList2Float([(key)"1.5"],0)==0).
		return elemType != VECTOR && elemType != QUATERNION && elemType != LLKEY
	case "llList2Vector":
		return elemType == VECTOR
	case "llList2Rot", "llList2Quaternion":
		return elemType == QUATERNION
	}
	return true
}

// foldChainListOp folds calls to the listed LSL list functions when the list
// argument is a known-structure chain (a *Binop / *Typecast tree) whose
// element count and positions are statically known.  It complements
// foldConstSlice, which handles *List literals, and foldConstCall, which
// handles fully-constant arguments.
//
// For index-access functions (llList2String etc.) with a constant in-range
// index, it extracts the element and adds the required type cast.
// For structural functions (llList2List, llDeleteSubList, llListInsertList,
// llListReplaceList) it rebuilds the list from the known elements.
// For llGetListLength it returns the exact compile-time count.
func foldChainListOp(call *Call) bool {
	switch call.Name {
	case "llGetListLength",
		"llList2String", "llList2Key",
		"llList2Integer", "llList2Float",
		"llList2Vector", "llList2Rot",
		"llList2List", "llDeleteSubList",
		"llListInsertList", "llListReplaceList":
	default:
		return false
	}

	if len(call.Parameters) == 0 {
		return false
	}
	listArg := call.Parameters[0]
	if listArg.GetType() != LIST {
		return false
	}
	// *List literals are already handled by foldConstSlice.
	if _, isLiteral := listArg.(*List); isLiteral {
		return false
	}
	elems := flattenListChain(listArg)
	if elems == nil {
		return false
	}

	yy := call.YYp()

	switch call.Name {
	case "llGetListLength":
		// Folding to the literal count drops every element; only safe
		// when no element has side effects.
		for _, e := range elems {
			if hasSideEffect(e) {
				return false
			}
		}
		return Replace(call, &IntConstant{yy: *yy, Val: int32(len(elems))})

	case "llList2String", "llList2Key",
		"llList2Integer", "llList2Float",
		"llList2Vector", "llList2Rot":
		if len(call.Parameters) < 2 {
			return false
		}
		idx, ok := getIndex(call.Name, call.Parameters[1], len(elems))
		if !ok {
			return false
		}
		// Only fold when the dropped chain elements have no side effects;
		// the optimization replaces the whole call with one element,
		// silently removing any other elements' side effects.
		for i, e := range elems {
			if i != idx && hasSideEffect(e) {
				return false
			}
		}
		elem := elems[idx].Clone().(Expression)
		if !listElemFoldOK(call.yy.lex, call.Name, elem) {
			// SL returns a fixed zero/empty value for a type
			// mismatch, or narrows via float32 for llList2Float; don't fold.
			return false
		}
		// Convert when the element type does not already match what the
		// function is expected to return.
		return Replace(call, listElemAsReturnType(elem, listFuncElemType(call.Name), *yy))

	case "llList2List":
		if len(call.Parameters) < 3 {
			return false
		}
		start, stop, ok := getIndicies(call.Name, call.Parameters[1], call.Parameters[2], len(elems))
		if !ok {
			return false
		}
		// Only fold when the dropped chain elements have no side effects.
		for i, e := range elems {
			if (i < start || i > stop) && hasSideEffect(e) {
				return false
			}
		}
		sub := make([]Expression, stop-start+1)
		for i, e := range elems[start : stop+1] {
			sub[i] = e.Clone().(Expression)
		}
		return replaceCallWithList(call, yy, sub)

	case "llDeleteSubList":
		if len(call.Parameters) < 3 {
			return false
		}
		start, stop, ok := getIndicies(call.Name, call.Parameters[1], call.Parameters[2], len(elems))
		if !ok {
			return false
		}
		// Only fold when the removed chain elements have no side effects.
		for i, e := range elems {
			if i >= start && i <= stop && hasSideEffect(e) {
				return false
			}
		}
		result := make([]Expression, 0, len(elems)-(stop-start+1))
		for i, e := range elems {
			if i < start || i > stop {
				result = append(result, e.Clone().(Expression))
			}
		}
		return replaceCallWithList(call, yy, result)

	case "llListInsertList":
		// llListInsertList(dst, src, pos): insert src into dst before pos.
		if len(call.Parameters) < 3 {
			return false
		}
		srcElems := flattenListChain(call.Parameters[1])
		if srcElems == nil {
			return false
		}
		// Negative positions count back from the end of dst (-1 is the
		// last element, so insertion lands BEFORE it); getIndex's
		// limit+index normalization (limit = len+1, used by the other
		// structural folds) is off by one here -- it would map -1 to
		// len(elems), i.e. append.  Non-negative pos == len(elems) is
		// still a valid "append" position, so the upper bound stays
		// inclusive of len(elems).
		pos, ok := getConstInt(call.Parameters[2])
		if !ok {
			return false
		}
		if pos < 0 {
			pos += len(elems)
		}
		if pos < 0 || pos > len(elems) {
			return false
		}
		posIdx := pos
		result := make([]Expression, 0, len(elems)+len(srcElems))
		for i, e := range elems {
			if i == posIdx {
				for _, s := range srcElems {
					result = append(result, s.Clone().(Expression))
				}
			}
			result = append(result, e.Clone().(Expression))
		}
		if posIdx >= len(elems) {
			for _, s := range srcElems {
				result = append(result, s.Clone().(Expression))
			}
		}
		return replaceCallWithList(call, yy, result)

	case "llListReplaceList":
		// llListReplaceList(dst, src, start, end): replace dst[start:end] with src.
		if len(call.Parameters) < 4 {
			return false
		}
		srcElems := flattenListChain(call.Parameters[1])
		if srcElems == nil {
			return false
		}
		start, stop, ok := getIndicies(call.Name, call.Parameters[2], call.Parameters[3], len(elems))
		if !ok {
			return false
		}
		// Only fold when the replaced chain elements have no side effects.
		for i, e := range elems {
			if i >= start && i <= stop && hasSideEffect(e) {
				return false
			}
		}
		result := make([]Expression, 0, len(elems)-(stop-start+1)+len(srcElems))
		for i, e := range elems {
			if i == start {
				for _, s := range srcElems {
					result = append(result, s.Clone().(Expression))
				}
			}
			if i < start || i > stop {
				result = append(result, e.Clone().(Expression))
			}
		}
		return replaceCallWithList(call, yy, result)
	}
	return false
}

// inGlobalVarInit reports whether chain shows the current node is inside
// the initializer of a global VariableDecl.  In that context list literals
// must stay as-is because (list)a + b is not a compile-time constant and
// would cause CheckGlobalConstants to report an error.
func inGlobalVarInit(chain []Node) bool {
	for i, n := range chain {
		if _, ok := n.(*GlobalList); ok {
			if i+1 < len(chain) {
				_, ok := chain[i+1].(*VariableDecl)
				return ok
			}
		}
	}
	return false
}

// inConstNode reports whether any ancestor in chain is a *Const node.
// $const list values must not be transformed because they are used as
// compile-time constants by foldConstSlice and by the constant-propagation
// machinery.
func inConstNode(chain []Node) bool {
	for _, n := range chain {
		if _, ok := n.(*Const); ok {
			return true
		}
	}
	return false
}

// atLeastTwoSideEffects reports whether two or more expressions in es have a
// side effect.
func atLeastTwoSideEffects(es []Expression) bool {
	n := 0
	for _, e := range es {
		if hasSideEffect(e) {
			if n++; n >= 2 {
				return true
			}
		}
	}
	return false
}

// replaceCallWithList replaces call with the list literal [result...] unless
// doing so could reorder side effects.  foldChainListOp rebuilds a structural
// list call into a literal whose elements evaluate left-to-right, but the
// source list chain evaluated them right-to-left (LSL '+' is R2L).  With two
// or more side-effecting elements the order flip is observable, so the fold
// bails.  With exactly one, the later RewriteListLiterals pass usually turns
// the literal back into a chain, restoring the original order -- but that pass
// KEEPS the literal precisely when listElemReorderSafe fails (the element
// writes state a pure sibling reads), so the same predicate must hold here.
func replaceCallWithList(call *Call, yy *yySymType, result []Expression) bool {
	if atLeastTwoSideEffects(result) {
		return false
	}
	for i, e := range result {
		if hasSideEffect(e) {
			others := make([]Expression, 0, len(result)-1)
			others = append(others, result[:i]...)
			others = append(others, result[i+1:]...)
			if !listElemReorderSafe(e, others) {
				return false
			}
			break
		}
	}
	return Replace(call, &List{yy: *yy, Exprs: result})
}

// exprNameSet returns the set of variable names referenced anywhere in e.
func exprNameSet(e Expression) map[string]bool {
	names := map[string]bool{}
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if lv, ok := n.(*LValue); ok {
			names[lv.Name] = true
		}
		return true
	})
	return names
}

// exprWriteSet returns the set of variable names e may assign to, and whether
// e contains a side-effecting (or unresolved) function call whose write set is
// unknown -- such a call may touch any global.
func exprWriteSet(e Expression) (writes map[string]bool, seCall bool) {
	writes = map[string]bool{}
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			if t.Source == nil || t.Source.SideEffect != NoSideEffect {
				seCall = true
			}
		case *Binop:
			if assignment[t.Op] {
				for name := range exprNameSet(t.Left) {
					writes[name] = true
				}
			}
		case *Postfix:
			for name := range exprNameSet(t.Left) {
				writes[name] = true
			}
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				for name := range exprNameSet(t.Right) {
					writes[name] = true
				}
			}
		}
		return true
	})
	return writes, seCall
}

// listElemReorderSafe reports whether reversing the evaluation order of a list
// literal's elements is observationally safe when exactly one element, se, has
// a side effect and every other element (others) is pure.  The (list)a + b +
// ... form evaluates right-to-left, so se is moved past the pure elements;
// that is safe only when se writes no variable a pure element reads.  A
// side-effecting call may write any global, so in that case only constants are
// provably independent of it.
func listElemReorderSafe(se Expression, others []Expression) bool {
	writes, seCall := exprWriteSet(se)
	if seCall {
		for _, e := range others {
			if !isConstant(e) {
				return false
			}
		}
		return true
	}
	if len(writes) == 0 {
		return true
	}
	for _, e := range others {
		names := exprNameSet(e)
		for w := range writes {
			if names[w] {
				return false
			}
		}
	}
	return true
}

// groupIfBinop wraps e in parentheses when it would otherwise produce invalid
// syntax as the immediate operand of a (list) cast or a binary +:
//   - a *Binop needs parens to avoid precedence ambiguity, so that
//     [a, b+c] -> (list)a + (b+c) rather than (list)a + b + c;
//   - a *Typecast needs parens because SL's parser rejects "(list)(type)..." --
//     two consecutive cast tokens are not valid without an intervening paren.
func groupIfBinop(yy yySymType, e Expression) Expression {
	switch e.(type) {
	case *Binop, *Typecast:
		return &CompoundExpression{yy: yy, Expr: e}
	}
	return e
}

// listAppendTarget reports whether list literal t is the right operand of a
// list-typed `+` whose left operand is also list-typed -- `X + [e...]` -- and,
// if so, whether X contains a call.
//
// That shape has to be costed differently, because tightenListChains does not
// leave the rewrite's output alone there: it rotates and drops the redundant
// cast, turning `X + ((list)e0 + e1)` into `(X + e0) + e1`.  The rewrite is a
// much bigger win in that shape (the whole (list) cast disappears) unless X
// contains a call, in which case the extra links each spill.  See
// ListChainDelta.
func listAppendTarget(t *List, chain []Node) (leftIsList, leftHasCall bool) {
	if len(chain) == 0 {
		return false, false
	}
	b, ok := chain[len(chain)-1].(*Binop)
	if !ok || b.Op != '+' || b.Right != Expression(t) || b.GetType() != LIST {
		return false, false
	}
	if b.Left == nil || b.Left.GetType() != LIST {
		return false, false
	}
	return true, containsCall(b.Left)
}

// rewriteListLiteral converts a non-empty list literal [a, b, c, ...] to
// (list)a + b + c + ..., which the LSL Mono compiler encodes more compactly
// than the bracket form.  Empty lists, lists inside global variable
// initializers, and lists inside $const declarations are left unchanged.
func rewriteListLiteral(t *List, chain []Node) bool {
	if len(t.Exprs) == 0 || inGlobalVarInit(chain) || inConstNode(chain) {
		return false
	}
	// A list literal evaluates its elements left-to-right, but the
	// (list)a + b + ... form below evaluates right-to-left (binary + operands
	// are evaluated right-to-left in LSL).  Reversing the order of two or more
	// side-effecting elements is observable, so keep the literal in that case.
	sideEffects := 0
	seIndex := -1
	for i, e := range t.Exprs {
		if hasSideEffect(e) {
			sideEffects++
			seIndex = i
		}
	}
	if sideEffects >= 2 {
		return false
	}
	// With exactly one side-effecting element the reversal still changes a
	// value if that element writes state a pure sibling reads (e.g. [g, g++]
	// becomes (list)g + (g++): the ++ runs first and the read sees the new
	// value).  Keep the literal unless the reorder is provably safe.
	if sideEffects == 1 {
		others := make([]Expression, 0, len(t.Exprs)-1)
		for i, e := range t.Exprs {
			if i != seIndex {
				others = append(others, e)
			}
		}
		if !listElemReorderSafe(t.Exprs[seIndex], others) {
			return false
		}
	}
	// The chain is not unconditionally the smaller spelling.  It is smaller for
	// the common case -- a literal of constants, where every element sheds its
	// boxing overhead -- but the two forms evaluate their elements in OPPOSITE
	// orders, so a call in an element spills the elements BEFORE it in the
	// literal and the elements AFTER it in the chain.  On a 39-element
	// llParticleSystem list whose element 6 is a call the rewrite converts 6
	// spills into 32; measured in live SL at 657 bytes on a 20-element list
	// (S19).  Ask the cost model rather than guessing from "contains a call": a
	// call in the LAST element spills nothing in the chain form, and the rewrite
	// still wins there.
	leftIsList, leftHasCall := listAppendTarget(t, chain)
	if ListChainDelta(t.Exprs, leftIsList, leftHasCall) >= 0 {
		return false
	}
	var expr Expression = &Typecast{
		yy:    t.yy,
		Type:  LIST,
		Value: groupIfBinop(t.yy, t.Exprs[0]),
	}
	for _, e := range t.Exprs[1:] {
		expr = &Binop{
			yy:    t.yy,
			Op:    '+',
			Left:  expr,
			Right: groupIfBinop(t.yy, e),
		}
	}
	return Replace(t, expr)
}

// isASCII reports whether every byte of s is in the ASCII range.  Used to
// restrict llToUpper/llToLower constant folding to inputs where Go's
// unicode case-mapping tables agree with Mono's invariant-culture casing
// (Report2 E10).
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] > 0x7f {
			return false
		}
	}
	return true
}
