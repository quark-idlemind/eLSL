package script

// FoldNegatedLiterals folds a unary minus written over a numeric LITERAL into
// that literal: `Prefix{'-', IntConstant{3}}` becomes `IntConstant{-3}`.
//
// This is where grammar.y used to do it, and the whole of P1/U1 is the move.
// The parser folded as it built the tree, in `unaryexpression : '-' expression`
// and in both `'(' typename ')' '-' <CONSTANT>` typecast productions, and it
// did so unconditionally -- so `--noopt` could not show the author `-3`, only
// the `4294967293` that IntConstant.String gives a negative value.  The parser
// now builds the Prefix and this pass folds it, which means the fold is gated
// on a pragma (below) rather than being unconditional, and the tree between the
// parse and this pass matches what was written.
//
// WHY A ONCE-ONLY PASS IN Translate, AND NOT AN ARM IN Rewrite.  Rewrite's
// *Prefix arm is the obvious home and it is the wrong one for the SCALAR fold.
// Rewrite runs inside the optimize loops, which is AFTER constant propagation,
// and there two different source shapes have become the same node:
//
//	written literal    `height < -2.5`   the parser folded it   -> ((float)-2.5)
//	propagated name    `0.0 + -scale`    the parser never saw it -> -0.5
//
// Both are `Prefix{'-', FloatConstant}` by the time Rewrite looks, and the
// settled spelling for them differs -- the first pays a Mono byte for the cast
// form, the second is a live negation the printer is entitled to leave alone
// (C71).  An arm in Rewrite has to pick one and moves four goldens either way;
// measured, folding every float there also changed 76 lines across 29 corpus
// files.  A pass that runs where the parser ran sees only the first shape,
// because the second does not exist yet.  Rewrite keeps its INTEGER arm (C69)
// for the propagated shape, where the two spellings agree.
//
// It runs at the very top of Translate, before ExpandStencils and every other
// expansion, for the same reason: that is where the parser's fold had already
// happened, so every later pass and check sees the tree it has always seen.  In
// particular the int->float coercion for a vector component still finds an
// IntConstant to promote, so `<0, 0, -1>` keeps emitting `((float)-1.0)`.
//
// It is SKIPPED under #pragma no-optimize.  That is the unit: a pass may read a
// pragma, and what was wrong was the PARSER reading one.
func (s *Script) FoldNegatedLiterals() {
	defer s.TraceIn()()
	if s.lexer.pragmas["no-optimize"] {
		return
	}
	// Replace needs Parent(), and the parser leaves parent pointers unset.
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*Prefix)
		if !ok || t.Op != '-' || inSealedBlock(chain) {
			// Not inside a `${ }$` block, which gets --noopt's code: the
			// folded literal prints differently (-3 as 4294967293).
			return true
		}
		// t.Right, NOT unwrapExpr(t.Right).  grammar.y switched on the bare
		// operand type, so `-(5)` folded only because the paren production
		// strips parentheses around a numeric literal before the minus sees
		// it.  Looking through a *CompoundExpression here would DISCARD it,
		// which is U2's decision to make and not this pass's.  A *NoFold
		// operand is likewise not a constant, so `$no_fold` still blocks the
		// fold exactly as it blocked the parser's.
		switch v := t.Right.(type) {
		case *IntConstant:
			// Wrapped int32, which is the value SL computes: Mono's integer
			// arithmetic is unchecked, so -INT_MIN is INT_MIN there as here.
			Replace(t, &IntConstant{yy: t.yy, Val: -v.Val})
		case *FloatConstant:
			// Every float, finite or not.  An infinity has to fold or the
			// tree keeps `Prefix{-, FloatConstant{+Inf}}` and prints
			// `-1e3000` where the folded node prints `((float)-1e3000)` --
			// fewer bytes, but C71 chose the parenthesised form because a
			// bare leading minus re-lexes as a decrement when another minus
			// meets it.  A negative zero folds too: math.Signbit survives the
			// negation and FloatConstant.String has an arm for it (C77).  A
			// NaN cannot be written as a literal, so none reaches here.
			Replace(t, &FloatConstant{yy: t.yy, Val: -v.Val})
		default:
			return true
		}
		s.changed = true
		return true
	})
}
