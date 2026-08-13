package script

// cloneExpr returns a shallow copy of a constant expression node so that
// each use-site gets its own distinct node.  This prevents the hoist pass
// from treating a shared node (still reachable through the *Const parent
// chain) as already-visited-and-skipped.
func cloneExpr(e Expression) Expression {
	switch v := e.(type) {
	case *IntConstant:
		c := *v
		return &c
	case *FloatConstant:
		c := *v
		return &c
	case *StringConstant:
		c := *v
		return &c
	case *Vector:
		return &Vector{yy: v.yy, X: cloneExpr(v.X), Y: cloneExpr(v.Y), Z: cloneExpr(v.Z)}
	case *Quaternion:
		return &Quaternion{yy: v.yy, X: cloneExpr(v.X), Y: cloneExpr(v.Y), Z: cloneExpr(v.Z), S: cloneExpr(v.S)}
	case *List:
		exprs := make([]Expression, len(v.Exprs))
		for i, e := range v.Exprs {
			exprs[i] = cloneExpr(e)
		}
		return &List{yy: v.yy, Exprs: exprs}
	case nil:
		return nil
	}
	// Anything else -- a `$const` bound to a call, a cast, an arithmetic
	// expression -- gets the generated deep copy.  Returning e itself here
	// left the Const's OWN value node standing in the use site, so the node
	// had two parents (the Const and the use) and, with the const used twice,
	// two use sites shared one node.  A Node carries a single .parent, so the
	// pass that rewrites it through one of them silently changes the others
	// ("One node, one parent", Documentation/OptimizerSafety.md).
	return e.Clone().(Expression)
}

// ExpandConst replaces every reference to a $const with the const's value.
//
// It is the lowering of $const, so it runs from Translate in EVERY mode,
// --noopt included: a const name is eLSL and `integer x = A;` with no
// declaration of A is not a program SL will accept.  Since P1/U3 it is also the
// ONLY substitution -- the parser used to do the same job as it parsed
// (lookupConst, now constRef), which is why this pass predates the unit and
// needed no new code to absorb it.
//
// The walk repeats while it substituted anything, because a const's value may
// itself hold a const reference.  `$const D = 512.0/303.0; $const E = D + 1.0;`
// is the reachable shape: D has no float32 literal, so constEval declines and
// the *expression* is stored (C52), and after U3 that expression holds an
// *LValue naming D.  Substituting E's use inserts a clone of `D + 1.0` into the
// tree -- and a node Replace()d into a slot the walk has already dispatched
// from is never visited, so one pass leaves the inner name standing and the
// emitted text names a $const.  Iterating is enough: a $const can only
// reference one declared earlier, so the chain is finite and acyclic; the cap
// is there so a future shape that is not cannot hang the compiler.
func (s *Script) ExpandConst() {
	defer s.TraceIn()()
	for pass := 0; ; pass++ {
		changed := false
		s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
			switch t := n.(type) {
			case *LValue:
				if t.Source == nil {
					// Source can legitimately be nil here for two reasons:
					// 1. Field accessors (r.x, v.y, etc.) are not scope entries.
					// 2. Forward references to globals not yet seen in this pass.
					// BasicChecks runs after ExpandConst and will catch any
					// genuinely undefined LValues.
					return true
				}
				switch v := t.Source.Node.(type) {
				case *Const:
					Replace(t, cloneExpr(v.Value))
					changed = true
				}
			}
			return true
		})
		if !changed {
			return
		}
		if pass >= s.loopLimit() {
			s.loopDidNotConverge("the $const substitution")
		}
	}
}

func getConstValue(e Expression) Expression {
	switch p0 := e.(type) {
	case *LValue:
		if p0.Source == nil {
			// See ExpandConst: an *LValue's Source is legitimately nil for a
			// field accessor and for a forward reference.  Since P1/U3 more
			// const-sourced LValues exist before ExpandConst runs, and both
			// callers (optimize-rewrite.go's foldConstSlice and
			// foldConstString) reach here from Rewrite with any expression at
			// all in hand.
			return nil
		}
		switch v := p0.Source.Node.(type) {
		case *Const:
			return v.Value
		// Why is this here?
		case *VariableDecl:
			return nil
		}
	case *List:
		return p0
	case *StringConstant:
		return p0
	}
	return nil
}

func getIndicies(name string, e1, e2 Expression, limit int) (int, int, bool) {
	start, ok := getIndex(name, e1, limit)
	if !ok {
		return 0, 0, false
	}
	stop, ok := getIndex(name, e2, limit)
	if !ok {
		return 0, 0, false
	}
	if start > stop {
		return 0, 0, false
	}
	return start, stop, true
}
func getIndex(name string, e Expression, limit int) (int, bool) {
	index, ok := getConstInt(e)
	if !ok {
		return 0, false
	}
	if index < 0 {
		index = limit + index
	}
	if index < 0 || index >= limit {
		// Out-of-range constant indices are valid LSL: SL clamps or
		// returns an empty result at runtime (e.g. llGetSubString,
		// llList2String). Don't fold; leave the call for the runtime
		// to evaluate with the correct semantics.
		return 0, false
	}
	return index, true
}

func getConstInt(e Expression) (int, bool) {
	c, ok := e.(*IntConstant)
	if !ok {
		return 0, false
	}
	return int(c.Val), true
}

// isBoolContext reports whether n is used directly as a boolean condition
// (i.e., it is the test expression of an if/while/do-while or the middle
// expression of a for statement).
// consumerIsNot reports whether n's consumer, ignoring parentheses, is a
// logical NOT.  A `!` is a boolean context, but not every boolean rewrite is
// welcome underneath one: fixNotPrefix rewrites `!(a != b)` to `a == b` by
// negating the comparison, and `^` has no negation for it to use, so turning
// the inner `!=` into `^` first strands it as the larger `!(a ^ b)`.
func consumerIsNot(n Node) bool {
	for {
		p := n.Parent()
		if _, ok := p.(*CompoundExpression); !ok {
			pf, ok := p.(*Prefix)
			return ok && pf.Op == '!'
		}
		n = p
	}
}

func isBoolContext(n Node) bool {
	// Parentheses do not change whether the consumer reads the value or only
	// the truthiness, but they are real CompoundExpression nodes in the tree,
	// so `!(0 || x)` would otherwise report false where `if (0 || x)` reports
	// true -- the `if` parens are part of the statement syntax, not a node.
	// Climb past them to reach the node that actually consumes the value.
	for {
		p := n.Parent()
		if _, ok := p.(*CompoundExpression); !ok {
			break
		}
		n = p
	}
	p := n.Parent()
	switch t := p.(type) {
	case *If:
		return Expression(t.Expr) == n.(Expression)
	case *While:
		return Expression(t.Expr) == n.(Expression)
	case *Do:
		return Expression(t.Expr) == n.(Expression)
	case *For:
		return Expression(t.Expr2) == n.(Expression)
	case *Binop:
		return t.Op == BOOLEAN_AND || t.Op == BOOLEAN_OR
	case *Prefix:
		return t.Op == '!'
	}
	return false
}

func (s *Script) Optimize1() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	s.reparentIfNeeded()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	// Turn  ``(a = 1);'' into ``a = 1;''
	//
	// The duplicate-handler refusal used to ride along on this walk, keeping a
	// per-state `saw' set as it passed each *State and *Event.  It is
	// CheckDuplicateEvents now, called from Translate: a check that only the
	// optimizing path reaches is not a check, and with `--noopt' this one never
	// ran -- elslc printed both handlers, at exit 0, and SL refused the file
	// (C22).  See optimize-states.go.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *AStatement:
			if e, ok := t.Node.(Expression); ok && !hasSideEffect(e) {
				if Replace(t, &EmptyStatement{yy: t.yy}) {
					changed = true
					return false
				}
			}
			switch e := t.Node.(type) {
			case *CompoundExpression:
				changed = true
				t.Node = e.Expr
				reparent(t)
			case *Block:
				if Replace(t, e) {
					changed = true
				}
			case *Call:
				// If we are calling a function that has no side
				// effects there is no reason to call the
				// function.
				src := e.yy.Lookup(e.Name)
				if src == nil {
					break
				}
				f, ok := src.Node.(*Function)
				if !ok || f.Body == nil {
					break
				}
				if hasSideEffect(f.Body) {
					break
				}

				// At this point the function has no side effects,
				// the expressions passed as parameters might.
				b := &Block{
					yy:     e.yy,
					parent: t,
				}
				// Unlike booleans, LSL goes left to write when
				// processing parameters.
				for _, p := range e.Parameters {
					if hasSideEffect(p) {
						b.Statements = append(b.Statements, &AStatement{
							yy:     e.yy,
							parent: b,
							Node:   p,
						})
					}
				}
				Replace(t, b)
				changed = true
				return false
			case *VariableDecl:
			case *Enum:
				Replace(t, &EmptyStatement{yy: t.yy})
				t.Node = nil
			case *Binop:
				var n Node
				n, replace := trimBinop(e)
				if replace {
					t.Node = n
					changed = true
					reparent(t)
				}

			case *StringConstant:
				Replace(t, &EmptyStatement{yy: t.yy})
				t.Node = nil
			case *LValue:
				Replace(t, &EmptyStatement{yy: t.yy})
				t.Node = nil
			default:
			}
		case *Block:
			var ss []Statement
			for _, s := range t.Statements {
				switch b := s.(type) {
				case *EmptyStatement, *NoStatement:
					// Do not keep empty statements.
					changed = true
				case *Block:
					// If a sublock declares no variables then we
					// can merge it into our block.
					// This will only go one level deep.
					//
					// Asked with blockDeclares (optimize-flatten.go), the same
					// helper FlattenBlocks and Simplify use, so the three sites
					// that discard a block's braces ask one question with one
					// implementation.
					//
					// This used to be a third implementation, `len(b.yy.scope
					// .Identifiers) == 0`, kept deliberately on the grounds that
					// the scope count was the more PRECISE test and that the
					// helper would refuse merges taken here.  That was backwards
					// in both halves, and measuring it is what showed it (T20):
					//
					//   - The two disagree in exactly two ways.  An ELIDED
					//     declaration leaves its scope entry behind but not its
					//     statement: the scope count then says "declares", the
					//     helper says "does not".  A declaration inserted without
					//     a scope.Add would be the reverse.  So the helper is the
					//     PERMISSIVE one and the scope count is the conservative
					//     one -- and the scope count's error direction is the
					//     UNSAFE one, since it is the one that can call a block
					//     holding a live VariableDecl statement empty.
					//
					//   - Instrumented over the 341 compiling corpus entries the
					//     two forms disagreed on 421 of 4149 blocks here (and 429
					//     of 4039 in FlattenBlocks), every single one of them in
					//     the elided-declaration direction and none in the unsafe
					//     one.  So adopting the helper ADDS merges rather than
					//     refusing them.
					//
					// Adopting it is free: byte-identical output on all 341
					// entries of both corpora.  FlattenBlocks runs immediately
					// after Optimize1 in both optimize loops and splices every
					// bare block the helper clears, so the 421 blocks this now
					// merges were being merged one pass later anyway -- which is
					// also why the change cannot widen a scope this pipeline did
					// not already widen.
					//
					// Going the other way was measured too, and is what the
					// argument for keeping two implementations would have cost:
					// teaching blockDeclares the scope test instead makes
					// FlattenBlocks refuse those 429 splices, for +10028 bytes
					// over the two corpora (80 files).
					if !blockDeclares(b) {
						changed = true
						ss = append(ss, b.Statements...)
					} else {
						ss = append(ss, s)
					}
				default:
					ss = append(ss, s)
				}
			}
			t.Statements = ss
			reparent(t)
			// Remove any jump whose fall-through successor is its own target
			// label: falling through reaches exactly where the jump went, so the
			// jump is redundant no matter how many other jumps target the label.
			// fallThrough finds that successor, looking past the end of nested
			// blocks and out through if then/else branches (the sibling branch is
			// never the successor) and stopping at a loop or function/event body.
			// This catches both `jump X; @X` and a jump buried as the last
			// statement of arbitrarily nested blocks or if/else arms whose
			// enclosing successor is @X (see test/jump.lsl).
			//
			// We reparent first so each direct child's parent chain is current,
			// then compact in place.  The label is left for ElideDeadLabels (run
			// in this loop), which drops it once nothing targets it.  These arise
			// from $continue in simple loop bodies and from lowering (e.g.
			// AutoInline's end label).
			w := 0
			for _, st := range t.Statements {
				if j, ok := st.(*Jump); ok {
					if lbl, ok := fallThrough(j).(*Label); ok && lbl.Name == j.Name {
						changed = true
						continue
					}
				}
				t.Statements[w] = st
				w++
			}
			t.Statements = t.Statements[:w]
			// Single-statement-block collapse is intentionally NOT done here;
			// Simplify owns it (once, at end of pipeline).  The old guard here
			// (`len(scope.Identifiers) >= 0`) was always true -- a map length is
			// never negative -- so the collapse that followed was dead code.
			// Enabling it in this loop was tried and rejected: (1) an Init body
			// is typed *Block and cannot hold a bare statement, and Init nodes
			// still exist mid-loop (Simplify runs after CheckInit lowers them);
			// (2) collapsing `{ @L }` into a bare `@L` loop body hides a soon-to-
			// be-dead continue label from ElideDeadLabels (which only scans Block
			// statements), so the label -- and its enclosing function -- survive.
		case *Call:
			callChanged := false
			for i, p := range t.Parameters {
				for {
					switch t := p.(type) {
					case *CompoundExpression:
						// Turn a (expr) parameter into just the expr.
						if t.Expr != nil {
							changed = true
							callChanged = true
							p = t.Expr
							continue
						}
					case *LValue:
						if t.Expr != nil {
							changed = true
							callChanged = true
							p = t.Expr
							continue
						}
					}
					break
				}
				t.Parameters[i] = p
			}
			if callChanged {
				reparent(t)
			}
			if t.Name == "llLinksetDataWrite" && len(t.Parameters) == 2 {
				if str, ok := t.Parameters[1].(*StringConstant); ok && str.Val == "" {
					t.Name = "llLinksetDataDelete"
					t.Parameters = t.Parameters[:1]
					s.changed = true
				}
			}
			if t.Name == "llLinksetDataWriteProtected" && len(t.Parameters) == 3 {
				if str, ok := t.Parameters[1].(*StringConstant); ok && str.Val == "" {
					t.Name = "llLinksetDataDeleteProtected"
					t.Parameters[1] = t.Parameters[2]
					t.Parameters = t.Parameters[:2]
					s.changed = true
				}
			}
		}
		return true
	})

	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *ExprList:
			if len(t.Exprs) == 1 {
				if Replace(t, t.Exprs[0]) {
					changed = true
				}

			}
		case *If:
			switch e := t.Expr.(type) {
			case *CompoundExpression:
				t.Expr = e.Expr
				changed = true
				reparent(t)
			case *LValue:
				if e.Expr != nil {
					if Replace(t.Expr, e.Expr) {
						changed = true
					}
				}
			}
			if isTrue(t.Expr) {
				// An always-taken if inside a FUNCTION may be the only thing
				// making a state change legal: SL's checker does not descend
				// into an if-without-else, so `if (1) { state two; }` compiles
				// where a bare `state two;` does not (see CheckStates).
				// Replacing the if with its body unshields the state change and
				// the emitted script stops compiling in SL -- a working program
				// turned into a rejected one.  Keep the if; it costs a few bytes
				// in the rare function that changes state.
				if shieldsStateChangeInFunction(t, chain) {
					break
				}
				t.Else = nil // The else will never be called.
				if hasSideEffect(t.Expr) {
					if Replace(t, &Block{
						yy: t.yy,
						Statements: []Statement{
							exprStatement(t.yy, t.Expr),
							t.Body.(Statement),
						},
					}) {
						changed = true
					}
				} else {
					if Replace(t, t.Body) {
						changed = true
					}
				}
				break
			}
			if isFalse(t.Expr) {
				switch {
				case t.Else != nil && hasSideEffect(t.Expr):
					if Replace(t, &Block{
						yy: t.yy,
						Statements: []Statement{
							exprStatement(t.yy, t.Expr),
							t.Else.(Statement),
						},
					}) {
						changed = true
					}
				case t.Else != nil:
					if Replace(t, t.Else) {
						changed = true
					}
				case hasSideEffect(t.Expr):
					Replace(t, exprStatement(t.yy, t.Expr))
					changed = true
				default:
					Replace(t, &EmptyStatement{yy: t.yy})
					changed = true
				}
				break
			}
			// If no aspect of the if statement has a side effect
			// then we can just remove it.
			if !hasSideEffect(t.Else) && !hasSideEffect(t.Body) {
				Replace(t, exprStatement(t.yy, t.Expr))
			}
		case *While:
			if isFalse(t.Expr) {
				if hasSideEffect(t.Expr) {
					Replace(t, exprStatement(t.yy, t.Expr))
				} else {
					Replace(t, &EmptyStatement{yy: t.yy})
				}
				changed = true
			}
		case *For:
			// The *While arm's counterpart, and the destination of an elision
			// grammar.y's `for` production still makes as it parses (its
			// `if isFalse($5)` arm): a constant-false condition means the body
			// and the increment never run.
			//
			// It is NOT the same rewrite as *While's.  Expr1 runs once before
			// the condition is first tested, so the `for` shell and Expr1 have
			// to stay -- which is exactly what the parser does, so the emitted
			// bytes are identical either way, and a side-effecting condition
			// keeps being evaluated because Expr2 stays too.
			//
			// It is here rather than in the parser because after P1/U7 doBinop
			// does not fold, so a written `for (; 0 * 5; )` reaches the parser's
			// arm as a *Binop and isFalse -- which has no arithmetic *Binop arm
			// -- says no.  Nothing downstream recovered it: Optimize1 had no
			// *For arm at all, and WalkStates' `case *For:` isFalse guard cannot
			// help, because the generated For.Walk descends into Body
			// unconditionally in DepthFirst mode, so the body and everything it
			// calls are already marked reached by the time the arm runs.  A
			// probe measured that directly: the body of `for (; 0 * 5; )`, and
			// the function it called, survived into the output where a written
			// `for (; 0; )` elided both.
			//
			// The guards are what keep it out of the fixpoint loop: with a
			// literal `0` the parser has already emptied both slots, and
			// re-Replacing an *EmptyStatement with a fresh one would set
			// s.changed on every iteration for ever.
			if t.Expr2 != nil && isFalse(t.Expr2) {
				// Expr3 is an *ExprList as the parser builds it, but the
				// *ExprList arm above collapses a one-element list into the
				// element itself, so both spellings have to be answered.  An
				// empty *ExprList is what the parser leaves behind and prints
				// as nothing, which is what keeps the bytes identical.
				switch el := t.Expr3.(type) {
				case nil:
				case *ExprList:
					if len(el.Exprs) != 0 {
						el.Exprs = nil
						changed = true
					}
				default:
					if Replace(t.Expr3, &ExprList{yy: t.Expr3.YY()}) {
						changed = true
					}
				}
				if t.Body != nil {
					if _, empty := t.Body.(*EmptyStatement); !empty {
						if Replace(t.Body, &EmptyStatement{yy: t.Body.YY()}) {
							changed = true
						}
					}
				}
			}
		}
		return true
	})
	s.Sweep()
}

func trimBinop(b *Binop) (Expression, bool) {
	if !hasSideEffect(b) {
		return &IntConstant{yy: b.yy, Val: 0}, true
	}
	switch b.Op {
	case BOOLEAN_AND:
	case BOOLEAN_OR:
	default:
		return b, false
	}
	var changed bool
	if bb, ok := b.Right.(*Binop); ok {
		b.Right, ok = trimBinop(bb)
		changed = changed || ok
	}
	if bb, ok := b.Left.(*Binop); ok {
		b.Left, ok = trimBinop(bb)
		changed = changed || ok
	}
	if !hasSideEffect(b.Right) {
		return b.Left, true
	}
	if !hasSideEffect(b.Left) {
		return b.Right, true
	}
	return b, changed
}

// exprStatement wraps an expression that is being MOVED out of some other node
// (an if/while condition, a variable initializer) into a statement of its own,
// keeping the parent pointer in step.
//
// Building &AStatement{Node: e} alone leaves e claiming the node it came from
// as its parent, and Replace() only fixes the parent of the statement, not of
// its child.  Any later pass that edits the tree through Parent() then patches
// the DETACHED node and leaves the live one untouched.  That is precisely how
// auto-inline came to emit a callee body twice: it inlined the call, wrote the
// replacement into the discarded node, left the real statement still holding
// the call, and inlined it again on the next fixpoint iteration -- so a
// side-effecting callee ran twice (2026-07-25).
func exprStatement(yy yySymType, e Expression) *AStatement {
	a := &AStatement{yy: yy, Node: e}
	if e != nil {
		e.SetParent(a)
	}
	return a
}
