package script

// $used(F) -- the weak-reference predicate (see the Used node in types.go).
//
// Life cycle:
//
//  1. Parse: $used(F) becomes a Used node, an opaque pure integer
//     expression.  It is NOT a call, so the reachability sweep
//     (WalkStates) never marks F reached through it -- the reference is
//     weak.  Code guarded by `if $used(F) && ...` is walked normally, so
//     the functions it calls stay alive while the predicate is
//     unresolved.
//
//  2. CheckUsed (Translate): every $used must name a user-defined
//     function; a typo or a builtin is a compile error.
//
//  3. Resolution (Optimize, after the main loops have converged and
//     elision has run): usedLiveness computes the least fixpoint of "in
//     use" -- reachability from the states where a branch guarded by
//     $used(F) conjuncts is entered only once F is live through some
//     other path.  This is what makes the reference weak: a function
//     whose only calls sit inside its own guard resolves FALSE, and one
//     guard resolving FALSE starves the functions only its block called
//     (the cascade converges inside the fixpoint).  Every $used is then
//     substituted TRUE/FALSE at once, the guards fold, and a final
//     elision sweep removes what they were keeping alive.
//
//  4. Under #pragma no-optimize nothing is elided, so Translate resolves
//     every $used to TRUE.
//
// "In use" means called from reachable code OR inlined into it: the
// inliner records every function it expands (lexer.usedInlined), because
// an inlined function's definition disappears even though its feature is
// very much in use.  An inlined-then-orphaned caller can therefore leave a
// $used at TRUE that one more round would have killed; that costs bytes,
// never correctness.
//
// SAFETY: $used is an unchecked author assertion.  `if $used(F) && cond`
// is semantics-preserving only if cond cannot be true in a program that
// never calls F; the compiler does not verify this.  See
// Documentation/OptimizerSafety.md.

// CheckUsed reports an error for every $used whose argument is not a
// user-defined function.  Called from Translate, when all user functions
// are still present.
func (s *Script) CheckUsed() {
	if !s.lexer.hasUsed {
		return
	}
	defer s.TraceIn()()
	funcs := s.userFuncs()
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if u, ok := n.(*Used); ok && !funcs[u.Name] {
			u.yy.Errorf(E4061, "$used(%s): no such user function", u.Name)
		}
		return true
	})
}

// userFuncs returns the names of the user-defined functions currently in
// the script's globals.
func (s *Script) userFuncs() map[string]bool {
	funcs := map[string]bool{}
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if f, ok := g.(*Function); ok {
				funcs[f.Name] = true
			}
		}
	}
	return funcs
}

// usedGuardNames returns the names of the $used(F) conjuncts of an if
// condition: the Used operands found by flattening the (left-associative)
// && chain.  A branch so guarded can only execute if every named function
// is in use.  Anything other than a && conjunct (e.g. under || or !) does
// not guard.
func usedGuardNames(e Expression) []string {
	var names []string
	var flatten func(e Expression)
	flatten = func(e Expression) {
		switch t := e.(type) {
		case *CompoundExpression:
			flatten(t.Expr)
		case *Binop:
			if t.Op == BOOLEAN_AND {
				flatten(t.Left)
				flatten(t.Right)
			}
		case *Used:
			names = append(names, t.Name)
		}
	}
	flatten(e)
	return names
}

// usedLiveness computes which user functions are in use, to the least
// fixpoint: reachability starts at the states (plus $reference-preserved
// functions), a call walks into its callee, and an if branch guarded by
// $used conjuncts is entered only once every guarding function is already
// live.  Iterates because making a function live can unlock guarded
// branches anywhere, including in code already walked.
func (s *Script) usedLiveness() map[string]bool {
	funcs := map[string]*Function{}
	var roots []Node
	live := map[string]bool{}
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if f, ok := g.(*Function); ok {
				funcs[f.Name] = f
				// Externally-referenced functions are in use by definition.
				if f.Name == "_getPrimNames" || (f.Source != nil && f.Source.Referenced) {
					roots = append(roots, f)
					live[f.Name] = true
				}
			}
		}
	}
	if s.States != nil {
		for _, st := range s.States.States {
			roots = append(roots, st)
		}
	}

	for {
		visited := map[string]bool{}
		var walk func(n Node)
		sweep := func(n Node, _ []Node, _ int) bool {
			switch t := n.(type) {
			case *Call:
				if f, ok := funcs[t.Name]; ok && !visited[t.Name] {
					visited[t.Name] = true
					walk(f)
				}
			case *If:
				for _, name := range usedGuardNames(t.Expr) {
					if !live[name] && !s.lexer.usedInlined[name] {
						// Guarded branch cannot run yet: skip the body but
						// still walk the condition and the else branch.
						walk(t.Expr)
						if t.Else != nil {
							walk(t.Else)
						}
						return false
					}
				}
			}
			return true
		}
		walk = func(n Node) { n.Walk(SelfFirst, nil, sweep) }
		for _, r := range roots {
			walk(r)
		}
		changed := false
		for name := range visited {
			if !live[name] {
				live[name] = true
				changed = true
			}
		}
		if !changed {
			return live
		}
	}
}

// ResolveUsed substitutes TRUE or FALSE for every $used according to the
// least-fixpoint liveness (a function inlined into a call site counts as
// live), reporting whether anything was substituted.
func (s *Script) ResolveUsed() bool {
	if !s.lexer.hasUsed {
		return false
	}
	defer s.TraceIn()()
	live := s.usedLiveness()
	resolved := false
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		u, ok := n.(*Used)
		if !ok {
			return true
		}
		val := int32(0)
		if live[u.Name] || s.lexer.usedInlined[u.Name] {
			val = 1
		}
		s.lexer.Trace("Resolve $used(%s) -> %d", u.Name, val)
		Replace(n, &IntConstant{yy: u.yy, Val: val})
		resolved = true
		return true
	})
	if resolved {
		s.needsReparent = true
	}
	return resolved
}

// resolveUsedRound re-optimizes after a ResolveUsed substitution so the
// guard constants fold and the code they guarded (with its callees) can be
// swept by the WalkStates that follows.  A trimmed copy of the second
// optimize loop in Optimize.
func (s *Script) resolveUsedRound() {
	defer s.TraceIn()()
	s.changed = true
	for cnt := 0; s.changed; cnt++ {
		// The THIRD fixpoint loop with this guard, and the one C63 did not know
		// about.  Same diagnostic as Optimize's two, named rather than numbered
		// because this one is not "loop 1" or "loop 2" to anyone reading the
		// message; it runs from Optimize, so panic(bail) reaches the same
		// recover.  It keeps no pass counter of its own -- passes1/passes2 in the
		// message are the enclosing compile's.
		if cnt > s.loopLimit() {
			s.loopDidNotConverge("the $used resolution round")
		}
		s.changed = false
		// Resolving $used(x) to 0 DELETES the code it guarded, and deleting the
		// last statement of a function is one of the ways a self-call becomes a
		// tail call.  C49 put TailRecursion inside Optimize's loops for exactly
		// that reason, but this loop runs after both of them, so a tail position
		// only $used could expose was still missed on the first compile and only
		// picked up by compiling the output again (S20).
		s.TailRecursion()
		s.Optimize1()
		s.ElideTailReturns()
		s.ElideDeadLabels()
		s.UnwrapTerminatingElse()
		s.JumpToElse()
		s.Rewrite()
		s.FoldStructInit()
	}
}

// ResolveUsedNoOpt resolves every $used to TRUE: with the optimizer off
// nothing is ever elided, so every function is "in use".  Called from
// Translate under #pragma no-optimize.
func (s *Script) ResolveUsedNoOpt() {
	if !s.lexer.hasUsed {
		return
	}
	defer s.TraceIn()()
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if u, ok := n.(*Used); ok {
			Replace(n, &IntConstant{yy: u.yy, Val: 1})
		}
		return true
	})
	s.needsReparent = true
}
