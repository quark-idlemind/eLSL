package script

// String-concatenation folds are priced against the whole script's user-string
// heap (S25).
//
// Folding `"abc" + " 1"` into `"abc 1"` saves one `ldstr` and one
// concatenation call, ten bytes of code, but it can cost far more in the PE
// user-string heap, which stores each DISTINCT decoded literal once per script
// at 2 bytes per UTF-16 code unit plus 2 (cilStringHeapBytes, C61).  When
// "abc" is still used elsewhere -- typically a global string constant that has
// been propagated into a bare use and into several concatenations -- the fold
// keeps "abc" AND adds "abc 1": a 43-character prefix used four times turns
// into three new 46-character literals and the script grows by some 90 bytes.
// When "abc" and " 1" are used nowhere else they disappear with the fold, and
// the fold is the smaller program.
//
// No per-function measure can tell the two apart -- the per-function model
// leaves literal length out on purpose, because interning makes it a property
// of the script (C61) -- so the decision here takes a census of the literals
// the whole script emits and prices the heap delta of the rewrite together
// with its code delta.
//
// Only a rewrite inside a function or event body is gated.  A global
// initializer must be a literal to be legal LSL, so its fold is not optional.

// concatFoldGrows reports whether replacing the string expression old with
// repl -- a fold of some or all of its string literals into fewer, longer ones
// -- makes the script bigger.  The heap side counts every literal whose
// presence in the emitted script changes: one that the rewrite removes and no
// other emitted code uses, and one that it adds and the script does not already
// hold.  The code side is the cost model's own price of the two spellings.
//
// The rewrite is priced together with every other concatenation that joins
// the same two literals (concatPair), because the fold is offered at each of
// them in turn and does the same thing there.  Priced one at a time, two copies
// of `"len == " + "12"` would each keep the other's operands alive and both
// would be declined, though folding both drops the operands and is the
// smaller program.
//
// A rewrite that does not grow the script (delta <= 0) is allowed, so a fold
// whose operand literals vanish with it still happens.  Outside a function or
// event body, and for a node not attached to a script (a unit test's detached
// expression), it answers false: the fold goes ahead as it always has.
func concatFoldGrows(old, repl Expression) bool {
	s := scriptOfBodyExpr(old)
	if s == nil {
		return false
	}
	before := literalCensus(old)
	after := literalCensus(repl)
	census, copies := s.stringLiteralCensus(old)
	if copies < 1 {
		// Not a pair, or in an element the estimate does not charge.
		copies = 1
	}

	delta := 0
	price := func(k string) {
		was := census[k] > 0
		now := census[k]-copies*(before[k]-after[k]) > 0
		switch {
		case now && !was:
			delta += cilStringHeapBytes(k)
		case was && !now:
			delta -= cilStringHeapBytes(k)
		}
	}
	for k := range before {
		price(k)
	}
	for k := range after {
		if _, dup := before[k]; !dup {
			price(k)
		}
	}
	code := buildSlotMapParts(nil, nil).exprCost(repl) - buildSlotMapParts(nil, nil).exprCost(old)
	delta += copies * code
	return delta > 0
}

// scriptOfBodyExpr returns the script whose function or event body holds e, or
// nil when e is not in a body (a global initializer) or not attached to a
// script at all.
func scriptOfBodyExpr(e Expression) *Script {
	inBody := false
	for n := Node(e); n != nil; n = n.Parent() {
		switch t := n.(type) {
		case *Function, *Event:
			inBody = true
		case *Script:
			if inBody {
				return t
			}
			return nil
		}
	}
	return nil
}

// literalKey returns the interning key of a string literal node -- its DECODED
// value (see cilStringHeap.addValue) -- and whether n is one that costs heap.
// The empty string costs nothing (cilStringHeapBytes), so it is not one.
func literalKey(n Node) (string, bool) {
	var v string
	switch t := n.(type) {
	case *StringConstant:
		v = t.Val
	case *StringLiteral:
		v = t.Val
	default:
		return "", false
	}
	d := decodeLSLString(v)
	return d, d != ""
}

// literalCensus counts the string literals in the subtree rooted at n by
// interning key.
func literalCensus(n Node) map[string]int {
	census := map[string]int{}
	n.Walk(SelfFirst, nil, func(sub Node, _ []Node, _ int) bool {
		if k, ok := literalKey(sub); ok {
			census[k]++
		}
		return true
	})
	return census
}

// stringLiteralCensus counts the string literals of the parts of s that
// CILScriptCost charges to the user-string heap -- the initializer of every
// non-elided global, the body of every non-elided function, the body of every
// event that does not elide to nothing -- by decoded value.  Keep the two in
// step: a literal counted here and not there (or the reverse) would make the
// concatenation-fold gate price a heap entry the size estimate does not see.
//
// It also answers how many concatenations in those parts join the same pair
// of literals as like does (like itself included, when it is in them), or 0
// when like joins no pair.
func (s *Script) stringLiteralCensus(like Expression) (census map[string]int, copies int) {
	census = map[string]int{}
	likeL, likeR, likePair := concatPair(like)
	add := func(n Node) {
		n.Walk(SelfFirst, nil, func(sub Node, _ []Node, _ int) bool {
			if k, ok := literalKey(sub); ok {
				census[k]++
			} else if likePair {
				// The type test is last because it walks the operands: a
				// list append of the same two literals is not a concatenation.
				if l, r, ok := concatPair(sub); ok && l == likeL && r == likeR && sub.(*Binop).GetType() == STRING {
					copies++
				}
			}
			return true
		})
	}
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			switch n := g.(type) {
			case *VariableDecl:
				if !n.IsElided() && n.Name != "" && n.Value != nil {
					add(n.Value)
				}
			case *Function:
				if !n.IsElided() && n.Body != nil {
					add(n.Body)
				}
			}
		}
	}
	if s.States != nil {
		for _, state := range s.States.States {
			if state.Events == nil {
				continue
			}
			for _, e := range state.Events.Events {
				if e.Body != nil && !e.ElidesToNothing() {
					add(e.Body)
				}
			}
		}
	}
	return census, copies
}

// concatPair returns the interning keys of the two adjacent literals that a
// string concatenation n would merge when folded -- `"a" + "b"`, or the
// `"a"` and `"b"` of `(x + "a") + "b"` -- and whether n is such a
// concatenation shape.  Parentheses are seen through, as mathBinop sees
// through them.  The shape alone does not make n a STRING concatenation -- a
// list append has it too -- and the caller tests the type.
func concatPair(n Node) (l, r string, ok bool) {
	b, isBinop := n.(*Binop)
	if !isBinop || b.Op != '+' || b.Left == nil || b.Right == nil {
		return "", "", false
	}
	rc, isConst := unwrapExpr(b.Right).(*StringConstant)
	if !isConst {
		return "", "", false
	}
	left := unwrapExpr(b.Left)
	if inner, isInner := left.(*Binop); isInner && inner.Op == '+' && inner.Right != nil {
		left = unwrapExpr(inner.Right)
	}
	lc, isConst := left.(*StringConstant)
	if !isConst {
		return "", "", false
	}
	return decodeLSLString(lc.Val), decodeLSLString(rc.Val), true
}
