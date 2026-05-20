package script

import "fmt"

var _ = fmt.Printf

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

	for _, init := range s.Inits[""] {
		init.Walk(DepthFirst, nil, w.sweep)
	}

	if globals := s.Globals; globals != nil {
		var nodes []Node
		for _, global := range globals.Globals {
			if f, ok := global.(*Function); ok {
				if isReached(f) || f.Name == "_getPrimNames" {
					nodes = append(nodes, f)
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
				Replace(n, &NoStatement{})
			}
			return true
		})
	}
	for _, n := range w.states {
		n.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if st, ok := n.(Statement); ok && !isReached(st) {
				st.YYp().lex.Trace("Elide statement")
				Replace(n, &NoStatement{})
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
			t.yy.Errorf("Label %s not not in a block", t.Name)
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
				t.Statements[i] = &NoStatement{}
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
				elide = true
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
		t.Expr.Walk(DepthFirst, nil, w.sweep)
		exprPure := !hasSideEffect(t.Expr)
		if !isFalse(t.Expr) {
			t.Body.Walk(DepthFirst, nil, w.sweep)
		} else if exprPure {
			// Condition is constant-false and side-effect-free; eliminate.
			// If the condition has side effects (e.g. `0 && bump()` — LSL has
			// no short-circuit, both operands run), keep the if statement so
			// downstream codegen still evaluates the condition.
			if t.Else != nil {
				t.YYp().lex.Trace("Elide if, keep else")
				Replace(t, t.Else)
			} else {
				t.YYp().lex.Trace("Elide if")
				Replace(t, &Block{})
			}
		}
		if !isTrue(t.Expr) {
			if t.Else != nil {
				t.Else.Walk(DepthFirst, nil, w.sweep)
			}
		} else if exprPure {
			Replace(t, t.Body)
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
