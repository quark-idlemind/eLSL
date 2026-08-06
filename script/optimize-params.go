package script

// UnusedParams removes parameters from user-defined functions when no call
// site reads that parameter's value.  Enabled by #pragma unused-params.
//
// The conservative v1 approach: if any call site passes a side-effect
// argument at a candidate index, the parameter is left in place.
func (s *Script) UnusedParams() {
	defer s.TraceIn()()
	if !s.lexer.pragmas["unused-params"] {
		return
	}

	type funcEntry struct {
		candidates []int
		unsafe     map[int]bool
	}
	funcs := map[string]*funcEntry{}

	// Collect parameters with Read == 0 from user-defined functions.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		f, ok := n.(*Function)
		if !ok || f.Body == nil {
			return true
		}
		for i, param := range f.Parameters {
			// Read == 1 means only the Variable declaration node itself was
			// counted; no LValue references inside the body exist.  A param
			// that the body WRITES (a dead store / scratch use) but never
			// reads still has Read == 1, so also require Write == 0: the bare
			// *Variable decl node is not counted as a Write, so any body
			// assignment makes Write >= 1.  Removing such a param would leave
			// an undefined variable behind (b = a + 1 with no decl of b).
			if param.Source == nil || param.Source.Read > 1 || param.Source.Write > 0 {
				continue
			}
			// A local that shadows the parameter (same name in a nested
			// scope) can read the parameter in its own initializer: SL binds
			// `string msg = f(msg)` to the enclosing parameter, not the
			// not-yet-live local.  CountVars attributes that read to the local
			// (same name), so the parameter's Read count understates its true
			// uses and it looks droppable.  Removing it rebinds the
			// initializer to the uninitialized local -- a miscompile.  The
			// shadowing idiom is common in shared header libraries.  Keep any
			// parameter shadowed by a local decl.
			if paramShadowedByLocal(f.Body, param) {
				continue
			}
			fe := funcs[f.Name]
			if fe == nil {
				fe = &funcEntry{unsafe: map[int]bool{}}
				funcs[f.Name] = fe
			}
			fe.candidates = append(fe.candidates, i)
		}
		return true
	})

	if len(funcs) == 0 {
		return
	}

	// Mark a candidate index unsafe if any call site has a side-effect
	// argument at that position.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok {
			return true
		}
		fe := funcs[c.Name]
		if fe == nil {
			return true
		}
		for _, idx := range fe.candidates {
			if idx < len(c.Parameters) && hasSideEffect(c.Parameters[idx]) {
				fe.unsafe[idx] = true
			}
		}
		return true
	})

	// Build final per-function removal list (safe candidates only).
	toRemove := map[string][]int{}
	for name, fe := range funcs {
		var safe []int
		for _, idx := range fe.candidates {
			if !fe.unsafe[idx] {
				safe = append(safe, idx)
			}
		}
		if len(safe) > 0 {
			toRemove[name] = safe
		}
	}

	if len(toRemove) == 0 {
		return
	}

	// Remove parameters from function declarations.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		f, ok := n.(*Function)
		if !ok {
			return true
		}
		indices, exists := toRemove[f.Name]
		if !exists {
			return true
		}
		remove := indexSet(indices)
		params := make([]*Variable, 0, len(f.Parameters))
		for i, p := range f.Parameters {
			if !remove[i] {
				params = append(params, p)
				continue
			}
			// Say so.  A pass named for a user-visible condition that only ever
			// acted silently was a pass whose name oversold it (T18), and
			// BNF.md's pragma table has always described this one as "warn on
			// unused function parameters" -- so the documented behaviour and the
			// code disagreed, with the documentation making the better promise.
			//
			// The signature the author wrote is not the signature elslc emits,
			// and that is worth a line: a dropped parameter changes what a
			// SEPARATE script may call this one with (nothing here can see a
			// cross-script call), and an unread parameter is as often a bug in
			// the body as it is dead weight in the interface.
			//
			// Cheap to be honest about: the pass is opt-in (#pragma
			// unused-params, above), so nobody is warned who did not ask for
			// the transform, and it fires on 55 parameters across 38 of the 762
			// compiling scripts in /Users/prb/src.lsl -- about 1.4 per affected
			// script.  no-warn silences it like any other, which is what makes
			// "I meant that" expressible.
			if s.lexer.warnSuppressed(p.yy.file, p.yy.line) {
				continue
			}
			s.lexer.Warnf(W9207, "%s:%d: %s() never reads its parameter %s, so it is "+
				"not emitted; a caller in another script still passing it will not "+
				"compile against this one",
				p.yy.file, p.yy.line, f.Name, p.Name)
		}
		f.Parameters = params
		return true
	})

	// Remove corresponding arguments from all call sites.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok {
			return true
		}
		indices, exists := toRemove[c.Name]
		if !exists {
			return true
		}
		remove := indexSet(indices)
		args := make([]Expression, 0, len(c.Parameters))
		for i, arg := range c.Parameters {
			if !remove[i] {
				args = append(args, arg)
			}
		}
		c.Parameters = args
		return true
	})

	s.CountVars()
}

// paramShadowedByLocal reports whether body declares a local variable whose
// name matches param.  Parameters are *Variable; any *VariableDecl of the same
// name is a genuine shadowing local, whose initializer may read the parameter.
func paramShadowedByLocal(body *Block, param *Variable) bool {
	shadowed := false
	body.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if vd, ok := n.(*VariableDecl); ok && vd.Name == param.Name {
			shadowed = true
			return false
		}
		return !shadowed
	})
	return shadowed
}

func indexSet(indices []int) map[int]bool {
	m := make(map[int]bool, len(indices))
	for _, i := range indices {
		m[i] = true
	}
	return m
}
