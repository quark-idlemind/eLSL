package script

// ReorderForSpills reorders binary expressions to minimize evaluation-stack
// spill slots at call sites in Second Life Mono.
//
// LSL evaluates binary operators RIGHT-TO-LEFT: in `L op R`, R is evaluated
// first and its result sits live on the CIL evaluation stack while L runs.
// Whenever L contains a function call, Mono must allocate a migratable spill
// slot (~40-46 bytes per live stack depth level) to save R across the call.
//
// This pass performs two complementary rewrites:
//
// 1. Right-associate strictly associative chains containing calls:
//
//		((A + B) + C) + D   ->   A + (B + (C + D))
//
//	   Applies to STRING `+` and INTEGER `+`, `*`, `&`, `|`, `^` when at least
//	   one operand in positions 0..k-3 contains a call (otherwise peak call
//	   liveDepth is already <= 1 and re-associating saves nothing).
//	   Evaluation order (D, C, B, A) is 100% IDENTICAL even with arbitrary
//	   side effects, while peak liveDepth drops from up to k-1 to 1.
//	   Measured live via slbench: 4-call string concat drops 860 -> 768 (-92B).
//
// 2. Commute `call op pure` -> `pure op call`:
//
//		llGetSubString(s, 0, 0) == "+"   ->   "+" == llGetSubString(s, 0, 0)
//		llGetUnixTime() > deadline       ->   deadline < llGetUnixTime()
//
//	   Applies to commutative/flippable operators (==, non-LIST !=, < <-> >,
//	   <= <-> >=, INTEGER +/*/&/|^, FLOAT +/*, VECTOR +, &&, ||) when Left
//	   contains a call, Right contains no call, and evaluating Left before Right
//	   is provably unobservable (Right has no side effects, cannot fault, and
//	   cannot be modified by Left).
//	   Moves the call from liveDepth+1 to liveDepth, eliminating a spill slot.
//	   Measured live via slbench: `if (llGetSubString(s, 0, 0) == "+")` drops
//	   608 -> 556 (-52B).
//
// Runs late in Optimize (after Rewrite, SubstituteSingleUseTemps, and
// RewriteListLiterals) so it never interferes with left-heavy constant folding
// or list-chain construction, and is idempotent on re-compilation.
func (s *Script) ReorderForSpills() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	s.reparentIfNeeded()

	globalSrcs := cilBuildGlobalSrcs(s)
	changed := false

	// Phase 1: right-associate strictly associative chains with early calls.
	// Walk SelfFirst so each maximal chain is handled once from its root.
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		b, ok := n.(*Binop)
		if !ok {
			return true
		}
		if rightAssociateCallChain(b) {
			changed = true
		}
		return true
	})

	if changed {
		s.needsReparent = true
		s.reparentIfNeeded()
	}

	// Phase 2: commute `call op pure` -> `pure op call` bottom-up so inner
	// subexpressions settle before their enclosing binary ops check
	// containsCall.
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		b, ok := n.(*Binop)
		if !ok {
			return true
		}
		if commuteCallToRight(b, globalSrcs) {
			changed = true
		}
		return true
	})

	if changed {
		s.changed = true
		s.needsReparent = true
	}
}

// isStrictlyAssocForSpill reports whether (op, typ) is strictly associative
// and non-faulting in LSL, so re-parenthesizing preserves both value and
// evaluation order identically.
func isStrictlyAssocForSpill(op, typ KeyWord) bool {
	if op == '+' && typ == STRING {
		return true
	}
	if typ == INTEGER {
		switch op {
		case '+', '*', '&', '|', '^':
			return true
		}
	}
	return false
}

// matchesAssocBinop reports whether e (looking through parens) is a Binop
// with operator op whose result and both operands all have type typ.
func matchesAssocBinop(e Expression, op, typ KeyWord) *Binop {
	b, ok := unwrapExpr(e).(*Binop)
	if !ok || b.Op != op || b.Left == nil || b.Right == nil {
		return nil
	}
	if b.GetType() != typ || b.Left.GetType() != typ || b.Right.GetType() != typ {
		return nil
	}
	return b
}

// parentIsSameAssoc reports whether b sits directly inside (through parens)
// another Binop of the same associative (op, typ), meaning b is not the chain
// root.
func parentIsSameAssoc(b *Binop, op, typ KeyWord) bool {
	for p := b.Parent(); p != nil; p = p.Parent() {
		switch pn := p.(type) {
		case *CompoundExpression:
			continue
		case *Binop:
			return pn.Op == op && pn.GetType() == typ &&
				pn.Left != nil && pn.Right != nil &&
				pn.Left.GetType() == typ && pn.Right.GetType() == typ
		default:
			return false
		}
	}
	return false
}

// flattenAssocChain collects the left-to-right operands of a same-(op, typ)
// associative tree.
func flattenAssocChain(e Expression, op, typ KeyWord, out *[]Expression) {
	if b := matchesAssocBinop(e, op, typ); b != nil {
		flattenAssocChain(b.Left, op, typ, out)
		flattenAssocChain(b.Right, op, typ, out)
		return
	}
	*out = append(*out, e)
}

// isAlreadyRightAssoc reports whether b is already structured as
// E0 op (E1 op (... op E(k-1))) with no left-nested same-(op, typ) Binops.
func isAlreadyRightAssoc(b *Binop, op, typ KeyWord) bool {
	cur := b
	for cur != nil {
		if matchesAssocBinop(cur.Left, op, typ) != nil {
			return false
		}
		cur = matchesAssocBinop(cur.Right, op, typ)
	}
	return true
}

// rightAssociateCallChain rewrites a maximal associative chain rooted at b
// into right-associated form when at least one operand in positions 0..k-3
// contains a call.
func rightAssociateCallChain(b *Binop) bool {
	if b.Left == nil || b.Right == nil {
		return false
	}
	typ := b.GetType()
	if !isStrictlyAssocForSpill(b.Op, typ) {
		return false
	}
	if b.Left.GetType() != typ || b.Right.GetType() != typ {
		return false
	}
	if parentIsSameAssoc(b, b.Op, typ) {
		return false
	}
	if isAlreadyRightAssoc(b, b.Op, typ) {
		return false
	}

	var elems []Expression
	flattenAssocChain(b, b.Op, typ, &elems)
	k := len(elems)
	if k < 3 {
		return false
	}

	// Only right-associate when an operand at index <= k-3 contains a call;
	// calls in elems[k-1] (depth 0) or elems[k-2] (depth 1) have identical
	// stack depth in left- and right-associated forms.
	hasEarlyCall := false
	for i := 0; i <= k-3; i++ {
		if containsCall(elems[i]) {
			hasEarlyCall = true
			break
		}
	}
	if !hasEarlyCall {
		return false
	}

	// Build right-associated tree: elems[0] op (elems[1] op (... op elems[k-1])).
	// Binop.String's operandString automatically adds parentheses around
	// equal-precedence right children so the emitted LSL reparses identically.
	res := &Binop{yy: b.yy, Op: b.Op, Left: elems[k-2], Right: elems[k-1]}
	for i := k - 3; i >= 0; i-- {
		res = &Binop{yy: b.yy, Op: b.Op, Left: elems[i], Right: res}
	}
	return Replace(b, res)
}

// commutedOp returns the equivalent operator when Left and Right of b are
// swapped, or (0, false) if swapping is not value-preserving for this operator
// and operand types.
func commutedOp(b *Binop) (KeyWord, bool) {
	if b.Left == nil || b.Right == nil {
		return 0, false
	}
	lt, rt := b.Left.GetType(), b.Right.GetType()
	var swapped KeyWord
	switch b.Op {
	case EQ:
		swapped = EQ
	case NEQ:
		// List != returns len(L) - len(R), which is anti-symmetric!
		if lt == LIST || rt == LIST {
			return 0, false
		}
		swapped = NEQ
	case '<':
		swapped = '>'
	case '>':
		swapped = '<'
	case LEQ:
		swapped = GEQ
	case GEQ:
		swapped = LEQ
	case '+':
		switch b.GetType() {
		case INTEGER, FLOAT, VECTOR:
			swapped = '+'
		default:
			return 0, false
		}
	case '*':
		switch b.GetType() {
		case INTEGER, FLOAT:
			swapped = '*'
		default:
			return 0, false
		}
	case '&', '|', '^':
		if b.GetType() != INTEGER {
			return 0, false
		}
		swapped = b.Op
	case BOOLEAN_AND, BOOLEAN_OR:
		// LSL && and || do not short-circuit.
		swapped = b.Op
	default:
		return 0, false
	}
	// Defensive: verify swapped operand types produce the exact same result type.
	if allowedOps[[3]KeyWord{swapped, rt, lt}] != b.GetType() {
		return 0, false
	}
	return swapped, true
}

// canSwapRightPastLeft reports whether evaluating left before right produces
// the exact same result and observable behavior as LSL's default right-before-left
// order.  Assumes !containsCall(right).
func canSwapRightPastLeft(left, right Expression, globalSrcs map[*Source]bool) bool {
	if isConstant(right) {
		return true
	}
	if hasSideEffect(right) || mayFault(right) {
		return false
	}

	// Collect all variables read by right.  If any LValue is unresolved, bail
	// conservatively.  Follow inline-expansion overlays (lv.Expr != nil) via Walk.
	readsGlobal := false
	unresolved := false
	var readSrcs []*Source
	seen := map[UniqueID]bool{}
	right.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if unresolved {
			return false
		}
		lv, ok := n.(*LValue)
		if !ok {
			return true
		}
		if lv.Expr != nil {
			// Inline overlay: Walk descends into lv.Expr; ignore stale lv.Source.
			return true
		}
		if lv.isField() {
			return true
		}
		if lv.Source == nil {
			unresolved = true
			return false
		}
		if !seen[lv.Source.Uid] {
			seen[lv.Source.Uid] = true
			readSrcs = append(readSrcs, lv.Source)
			if globalSrcs[lv.Source] {
				readsGlobal = true
			}
		}
		return true
	})
	if unresolved {
		return false
	}
	if len(readSrcs) == 0 {
		return true
	}
	// If right reads any global and left contains a side-effecting user call
	// (or unresolved call), left could mutate that global before right reads it.
	if readsGlobal && stmtHasGlobalWritingCall(left) {
		return false
	}
	// If left directly writes any variable that right reads, swapping would let
	// right see the post-write value instead of the pre-write value.
	for _, src := range readSrcs {
		if foldStmtWritesUID(left, src.Uid) {
			return false
		}
	}
	return true
}

// commuteCallToRight swaps `call op pure` into `pure op call` when safe,
// moving the call to the right operand (evaluated first in LSL, at liveDepth 0
// relative to this Binop).
func commuteCallToRight(b *Binop, globalSrcs map[*Source]bool) bool {
	swapped, ok := commutedOp(b)
	if !ok {
		return false
	}
	if !containsCall(b.Left) || containsCall(b.Right) {
		return false
	}
	if !canSwapRightPastLeft(b.Left, b.Right, globalSrcs) {
		return false
	}
	b.Op = swapped
	b.Left, b.Right = b.Right, b.Left
	return true
}
