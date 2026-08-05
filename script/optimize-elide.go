package script

type walker struct {
	funcs  map[string]*Function
	states map[string]*State
	fn     func(Node)
}

func (s *Script) WalkStates(fn func(Node)) {
	defer s.TraceIn()()
	if s.States == nil {
		return
	}
	// New epoch -- everything's reached field still holds the previous
	// epoch's value, so isReached() is automatically false on entry.
	s.lexer.reachEpoch++

	w := &walker{
		funcs:  map[string]*Function{},
		states: map[string]*State{},
	}

	if globals := s.Globals; globals != nil {
		for _, global := range globals.Globals {
			if f, ok := global.(*Function); ok {
				w.funcs[f.Name] = f
			}
		}
	}
	if states := s.States; states != nil {
		for _, state := range states.States {
			w.states[state.Name] = state
		}
	}

	n, ok := w.states["default"]
	if !ok {
		return
	}
	markReached(n)
	n.Walk(DepthFirst, nil, w.sweep)

	// The unnamed $init blocks.  They always run, so anything they call is
	// reached.  A NAMED $init is not here -- it hangs off the function it
	// names and is reached through a call to that function, in the *Call arm
	// of sweep below, which is what makes `$init f` live exactly when f is.
	for _, init := range s.Inits {
		init.Walk(DepthFirst, nil, w.sweep)
	}

	// A global variable's initializer is a call site, and it is one that
	// survives into the emitted script: HoistNonConstGlobalInits turns every
	// non-constant global initializer into an assignment in state_entry, but it
	// runs long after this sweep.  Without this walk a function called only from
	// a global initializer is unreached here and elided, while the hoisted call
	// to it is emitted anyway -- a script that calls a function it does not
	// define, with exit status 0.  An initializer that is already constant has
	// no call in it, so walking every one costs nothing; a global that has been
	// elided is skipped, because its initializer is dropped rather than hoisted
	// (the same test HoistNonConstGlobalInits makes).
	if globals := s.Globals; globals != nil {
		for _, global := range globals.Globals {
			decl, ok := global.(*VariableDecl)
			if !ok || decl.Value == nil || decl.IsElided() {
				continue
			}
			decl.Value.Walk(DepthFirst, nil, w.sweep)
		}
	}

	if globals := s.Globals; globals != nil {
		var nodes []Node
		for _, global := range globals.Globals {
			if f, ok := global.(*Function); ok {
				if isReached(f) {
					nodes = append(nodes, f)
				} else if f.Name == "_getPrimNames" {
					// The synthesized $getPrimNames helper is kept even when
					// the reachability sweep did not mark it -- e.g. when
					// re-compiling already-lowered output where the generating
					// "$init { _getPrimNames(); }" call is gone.  Preserve its
					// body as-is: because the function is unreached, the
					// dead-statement sweep below would otherwise try to Replace
					// the whole body Block with a NoStatement, which a Function
					// cannot accept (an internal "Replace ... failed" error).
					nodes = append(nodes, f)
					delete(w.funcs, f.Name) // preserve body as-is
				} else if f.Source != nil && f.Source.Referenced {
					nodes = append(nodes, f)
					delete(w.funcs, f.Name) // preserve body as-is
				} else {
					f.yy.lex.Trace("Elide function %s", f.Name)
					delete(w.funcs, f.Name)
				}
			} else {
				nodes = append(nodes, global)
			}
		}
		globals.Globals = nodes
	}
	if states := s.States; states != nil {
		var nodes []*State
		for _, state := range states.States {
			if isReached(state) {
				nodes = append(nodes, state)
			} else {
				state.yy.lex.Trace("Elide statement")
				delete(w.states, state.Name)
			}
		}
		states.States = nodes
	}
	for _, n := range w.funcs {
		n.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if st, ok := n.(Statement); ok && !isReached(st) {
				st.YYp().lex.Trace("Elide statement")
				Replace(n, &NoStatement{yy: n.YY()})
			}
			return true
		})
	}
	for _, n := range w.states {
		n.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if st, ok := n.(Statement); ok && !isReached(st) {
				st.YYp().lex.Trace("Elide statement")
				Replace(n, &NoStatement{yy: n.YY()})
			}
			return true
		})
	}
}

func isLabel(n Node, name string) bool {
	if label, ok := n.(*Label); ok && label.Name == name {
		return true
	}
	return false
}

func (w *walker) sweep(n Node, chain []Node, _ int) bool {
	if isReached(n) {
		return false
	}
	if w.fn != nil {
		w.fn(n)
	}
	markReached(n)
	switch t := n.(type) {
	default:
		return true
	case *Break:
		panic("break")
	case *Jump:
		target := t.yy.Lookup(t.Name)
		if target == nil {
			// Labels created by FixBreaks/FixContinues are inserted
			// after CheckSources and are not registered in scope.
			// Their targets are always reachable via normal loop
			// execution, so not following these jumps is correct.
			break
		}
		b, ok := target.Node.Parent().(*Block)
		if !ok {
			t.yy.Errorf(E7015, "Label %s not in a block", t.Name)
			break
		}
		found := false
		// Now walk all the statements after us.
		for _, s := range b.Statements {
			if found {
				s.Walk(DepthFirst, nil, w.sweep)
			} else if isLabel(s, t.Name) {
				found = true
			}
		}
	case *Block:
		elide := false
		for i, sn := range t.Statements {
			markReached(sn)
			if _, ok := sn.(*Label); ok {
				elide = false
			}
			if elide {
				t.yy.lex.Trace("Elide statement")
				t.Statements[i] = &NoStatement{yy: sn.YY()}
				continue
			}
			switch st := sn.(type) {
			case *Break:
				panic("break")
			case *Jump:
				elide = true
			case *Return:
				elide = true
				if st.Expr != nil {
					st.Expr.Walk(DepthFirst, nil, w.sweep)
				}
			case *SwitchState:
				// Deliberately NOT terminating: see SweepBlock.  Treating it as
				// terminating elides the `return` after a state change, and SL's
				// syntactic all-paths-return check then rejects the function.
			case *Block:
				st.Walk(DepthFirst, nil, w.sweep)
				elide = st.returns
			case *AStatement:
				// A block is normally found inside of an AStatement
				sn.Walk(DepthFirst, nil, w.sweep)
				if sb, ok := st.Node.(*Block); ok {
					elide = sb.returns
				}
			default:
				sn.Walk(DepthFirst, nil, w.sweep)
			}
		}
		t.returns = elide
		return false
	case *Return:
		if t.Expr != nil {
			t.Expr.Walk(DepthFirst, nil, w.sweep)
		}
	case *Call:
		if f, ok := w.funcs[t.Name]; ok {
			f.Walk(DepthFirst, nil, w.sweep)
			if f.Inits != nil {
				f.Inits.Walk(DepthFirst, nil, w.sweep)
			}
		}
	case *SwitchState:
		if state, ok := w.states[t.Name]; ok {
			state.Walk(DepthFirst, nil, w.sweep)
		}
	case *If:
		// Reachability marking only: walk the branch(es) that can execute.
		// Constant-if folding -- pure and side-effecting alike -- is owned by
		// Optimize1, which runs after this pass (in the optimize loop); folding
		// here too just duplicated a subset of that logic.  The walk conditions
		// below are unchanged, so which branches are marked reachable (and thus
		// which functions/states survive elision) is identical to before.
		t.Expr.Walk(DepthFirst, nil, w.sweep)
		if !isFalse(t.Expr) {
			t.Body.Walk(DepthFirst, nil, w.sweep)
		}
		if !isTrue(t.Expr) {
			if t.Else != nil {
				t.Else.Walk(DepthFirst, nil, w.sweep)
			}
		}
	case *Do:
		t.Expr.Walk(DepthFirst, nil, w.sweep)
		if !isFalse(t.Expr) {
			t.Body.Walk(DepthFirst, nil, w.sweep)
		}
	case *For:
		if t.Expr1 != nil {
			t.Expr1.Walk(DepthFirst, nil, w.sweep)
		}
		if t.Expr2 != nil {
			t.Expr2.Walk(DepthFirst, nil, w.sweep)
			if isFalse(t.Expr2) {
				break
			}
		}
		if t.Expr3 != nil {
			t.Expr3.Walk(DepthFirst, nil, w.sweep)
		}
		t.Body.Walk(DepthFirst, nil, w.sweep)
	case *While:
		t.Body.Walk(DepthFirst, nil, w.sweep)
		t.Expr.Walk(DepthFirst, nil, w.sweep)
	}
	return false
}
