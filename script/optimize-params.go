package script

// UnusedParams removes parameters from user-defined functions when no call
// site reads that parameter's value.  Enabled by #pragma unused-params.
//
// The conservative v1 approach: if any call site passes a side-effect
// argument at a candidate index, the parameter is left in place.
//
// # Where the liveness comes from
//
// This pass derives its own liveness, over the one function body it is about
// to edit, rather than reading Source.Read/Source.Write -- counters that
// CheckVars/CountVars maintain several passes upstream (C58).  A count cannot
// distinguish "nobody reads this parameter" from "nobody has counted yet", and
// the second reading is fatal here: with the counters at their zero value every
// parameter in the file looks dead, and the pass deletes each one AND rewrites
// its call sites to match, so the result re-parses cleanly and the emitted-code
// guard has nothing to object to.  Measured, with CheckVars gated off: 348,877
// bytes "saved" by silently breaking 519 corpus scripts.
//
// Deriving it here needs no whole-program information and no bookkeeping any
// other pass has to remember to keep: a parameter's scope is exactly the body
// below it, so one walk of that body answers the question completely.  See
// collectBodyUses, and OptimizerSafety.md section 21.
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

	// Collect parameters that the body never mentions.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		f, ok := n.(*Function)
		// A `f() ${ }$` function is left as written, signature included.
		if !ok || f.Body == nil || len(f.Parameters) == 0 || isSealedFunction(f) {
			return true
		}
		uses := collectBodyUses(f.Body)
		for i, param := range f.Parameters {
			if !uses.unused(param) {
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
			// A call inside a `${ }$` block keeps every argument it passes,
			// and its stand-in here is the only call this pass can see.
			if idx < len(c.Parameters) && hasSideEffect(c.Parameters[idx]) || isPin(c) {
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
			// compiling scripts in src.lsl -- about 1.4 per affected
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

// bodyUses is what one function body can refer to a parameter BY: the Source
// that name resolution bound the reference to, and the spelling of the name.
//
// Both, rather than either alone, and the redundancy is deliberate.  The Source
// pointer is the exact answer -- it is what ShrinkNames renames by and what
// CountVars counts by -- but it is set by a pass upstream too (CheckSources, in
// Translate), so keying only on it would trade one silent dependency for
// another.  The name is the coarse answer: it can only ever over-report a use,
// which costs an optimization and never a correct program.  A parameter is
// dropped only when NEITHER says the body mentions it.
type bodyUses struct {
	srcs  map[*Source]bool
	names map[string]bool
}

// collectBodyUses walks body once and records every variable reference in it.
//
// It reads no counter and follows no parent pointer, so its answer does not
// depend on which passes have run: it is a property of the tree in front of it.
// That is the whole point -- see UnusedParams.
//
// Names are collected from the variable-shaped nodes only (*LValue, *Variable,
// *VariableDecl).  A *Call, *Label or *Function of the same name is a different
// namespace and would keep parameters alive for no reason; those nodes still
// contribute their Source, which cannot collide with a parameter's.
func collectBodyUses(body *Block) bodyUses {
	u := bodyUses{srcs: map[*Source]bool{}, names: map[string]bool{}}
	body.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if g, ok := n.(getSource); ok {
			if src := g.getSource(); src != nil {
				u.srcs[src] = true
			}
		}
		switch t := n.(type) {
		case *LValue:
			u.names[t.Name] = true
		case *Variable:
			u.names[t.Name] = true
		case *VariableDecl:
			u.names[t.Name] = true
		}
		return true
	})
	return u
}

// unused reports whether nothing in the body these uses were collected from can
// refer to param, so that dropping the parameter changes no behaviour.
//
// A body that WRITES the parameter without reading it (a dead store, a scratch
// use) counts as a use: removing the parameter would leave an undefined
// variable behind -- `b = a + 1` with no declaration of b.
//
// A local that shadows the parameter counts as a use too, and by the name half
// of the test.  SL binds the initializer of `string msg = f(msg)` to the
// ENCLOSING parameter, not to the not-yet-live local, so such a body really does
// read the parameter; resolution attributes the read to the local, so the
// Source half alone would call the parameter dead and removing it would rebind
// the initializer to the uninitialized local -- a miscompile.  The idiom is
// common in shared header libraries.
//
// A parameter with no Source at all, or one explicitly pinned with $reference,
// is kept.
func (u bodyUses) unused(param *Variable) bool {
	if param == nil || param.Source == nil || param.Source.Referenced {
		return false
	}
	return !u.srcs[param.Source] && !u.names[param.Name]
}

func indexSet(indices []int) map[int]bool {
	m := make(map[int]bool, len(indices))
	for _, i := range indices {
		m[i] = true
	}
	return m
}
