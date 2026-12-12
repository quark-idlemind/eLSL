package script

func appendLabel(statement, label string, n Node) bool {
	if label == "" {
		return true
	}
	b, ok := n.Parent().(*Block)
	if !ok {
		n.YYp().Errorf(E7022, "%T not in a *Block", n)
		return false
	}
	ls := &Label{
		parent: n.Parent(),
		yy:     n.YY(),
		Name:   label,
	}

	for i, sn := range b.Statements {
		if sn == n {
			b.Statements = append(append(append([]Statement{}, b.Statements[:i+1]...), ls), b.Statements[i+1:]...)
			break
		}
	}
	return true
}

func (s *Script) Simplify() {
	defer s.TraceIn()()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
		if ie, ok := n.(Elider); ok && ie.IsElided() {
			a := &AStatement{}
			Replace(n, a)
			n = a
		}
		switch t := n.(type) {
		case *Do:
			if appendLabel("do", t.Label, t) {
				t.Label = ""
				t.ContinueLabel = ""
			}
		case *For:
			if appendLabel("for", t.Label, t) {
				t.Label = ""
				t.ContinueLabel = ""
			}
			// Drop side-effect-free init/increment expressions from for-loops.
			// A for-init reduced to a constant (e.g. "0" left when
			// elide-assignments strips a redundant "i=0") contributes nothing;
			// replace it with an empty ExprList so we emit
			// "for (; cond; incr)" rather than "for (0; cond; incr)".
			// Same logic applies to the for-increment.
			if t.Expr1 != nil {
				if el, ok := t.Expr1.(*ExprList); ok {
					w := 0
					for _, e := range el.Exprs {
						if !hasSideEffect(e) && !mayFault(e) {
							continue
						}
						el.Exprs[w] = e
						w++
					}
					el.Exprs = el.Exprs[:w]
				} else if !hasSideEffect(t.Expr1) {
					empty := &ExprList{yy: t.yy}
					empty.SetParent(t)
					t.Expr1 = empty
				}
			}
			if t.Expr3 != nil {
				if el, ok := t.Expr3.(*ExprList); ok {
					w := 0
					for _, e := range el.Exprs {
						if !hasSideEffect(e) && !mayFault(e) {
							continue
						}
						el.Exprs[w] = e
						w++
					}
					el.Exprs = el.Exprs[:w]
				} else if !hasSideEffect(t.Expr3) {
					empty := &ExprList{yy: t.yy}
					empty.SetParent(t)
					t.Expr3 = empty
				}
			}
		case *While:
			if appendLabel("while", t.Label, t) {
				t.Label = ""
				t.ContinueLabel = ""
			}
		case *GlobalList:
			var i int
			for i < len(t.Globals) {
				if ie, ok := t.Globals[i].(Elider); ok && ie.IsElided() {
					t.Globals = append(t.Globals[:i], t.Globals[i+1:]...)
				} else {
					i++
				}
			}
		case *Block:
			var i int
			for i < len(t.Statements) {
				switch nt := t.Statements[i].(type) {
				case *AStatement:
					if nt.Node == nil {
						t.Statements = append(t.Statements[:i], t.Statements[i+1:]...)
					} else {
						i++
					}
				case *EmptyStatement:
					t.Statements = append(t.Statements[:i], t.Statements[i+1:]...)
				default:
					i++
				}
			}
			switch len(t.Statements) {
			case 0:
				// Replace(n, &EmptyStatement{})
			case 1:
				// t - the Block statement
				switch n.Parent().(type) {
				case *Function, *State, *Event, *If, *For, *While, *Do:
					// A structural body.  Unwrapping it gains nothing: the
					// printer braces every compound-statement body anyway
					// (bracedBody in types.go), so the emitted text is
					// identical, and braces were never bytecode.  What it
					// costs is real -- a bare body is not a *Block, so a later
					// pass that needs to declare a temp inside the construct
					// has no statement list to put it in and must synthesize
					// one (see sliceEnclosingStmt in optimize-expand.go).
				default:
					// Unwrapping discards the block's braces, and with them
					// its scope.  A block that DECLARES must keep them: its
					// name would merge into the enclosing scope and collide
					// with a later declaration of the same name there, so a
					// valid script emitted text that no longer re-parsed (M1,
					// "redeclaration of integer x").  This is the question
					// FlattenBlocks asks before its own splice, asked with the
					// same helper rather than a second copy of the condition.
					//
					// With the guard in place the unwrap below is currently
					// unreachable, and that is worth stating plainly rather
					// than leaving it to look load-bearing.  FlattenBlocks
					// runs in both optimize loops and splices EVERY bare block
					// that declares nothing, so the only one-statement blocks
					// still sitting in a statement list when Simplify runs are
					// the ones this guard refuses; every other parent that
					// reaches here is one of the seven structural bodies
					// above.  Measured, not assumed: an instrumented build
					// reaches this switch 12044 times over the two corpora
					// (419 + 663 scripts) with a structural parent EVERY time,
					// and 3120 times over the whole ./script suite, where the
					// only six *Block parents are the cases this guard
					// declines.  Before the guard, the arm's entire reachable
					// domain was the shape it got wrong.
					//
					// It is kept, not deleted, because Simplify is the last
					// pass that can clean up a bare block and several passes
					// run after the final FlattenBlocks; a block minted by one
					// of them would have nothing else to reach it.
					if !blockDeclares(t) {
						Replace(t, t.Statements[0])
					}
				}
			default:
				// Two or more statements, and there is nothing to do with
				// them.  This arm used to read `Replace(n, getBlock(t))`,
				// which looked load-bearing and decided nothing: getBlock
				// returns its argument unchanged when the statement count is
				// not 1 (types.go), and n IS t here, so the call was
				// Replace(t, t) -- a slot rewritten to the value it already
				// held.  Removing it changes no emitted byte; the reparent it
				// did as a side effect is the unconditional one below.
			}
			reparent(n)
		case *Call:
			if t.Return == 0 {
				t.Return = t.GetType()
			}
		case *FloatConstant:
			// LSL only supports float32 so make sure our floats don't have
			// extra precision.
			t.Val = float64(float32(t.Val))
		}
		return true
	})
}
