package script

func (s *Script) SetTypes() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	reparent(s)
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			src := t.yy.Lookup(t.Name)
			if src == nil {
				t.yy.Errorf("%s: undefined", t.Name)
				return true
			}
			f, ok := src.Node.(*Function)
			if !ok {
				t.yy.Errorf("call of non-function %s", t.Name)
				return true
			}
			if len(t.Parameters) != len(f.Parameters) {
				t.yy.Errorf("%s takes %d parameters, passed %d", t.Name, len(f.Parameters), len(t.Parameters))
				return true
			}
		case *Event:
			e := t.yy.Lookup(t.Name)
			if e == nil {
				t.yy.Errorf("unknown event %s", t.Name)
				break
			}
			ed, ok := e.Node.(*EventDecl)
			if !ok {
				t.yy.Errorf("invalid event %s", t.Name)
				break
			}
			gotparams, wantparams := t.Parameters, ed.Parameters
			if len(gotparams) != len(wantparams) {
				t.yy.Errorf("event %s requires %d parameters, got %d", t.Name, len(wantparams), len(gotparams))
				break
			}
			for i, g := range gotparams {
				w := wantparams[i]
				if !checkTypes(w.Type, g.GetType()) {
					t.yy.Errorf("%s parameter `%v %s' passed %v", t.Name, w.Type, w.Name, g.GetType())
				}
			}
		}
		return true
	})
}

func (s *Script) ResolveMaps() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	reparent(s)
	// Step 1: convert everything into function calls
	// Step 2: Relable the maps as lists (or maybe do that at the end).
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Typecast:
			if t.Type == STRING && t.Value.GetType() == MAP {
				call := &Call{
					parent: t.parent,
					yy:     t.yy,
					Return: STRING,
					Name:   "__mapString",
					Parameters: []Expression{
						t.Value,
					},
				}
				Replace(t, call)
				reparent(t)
			}
		case *Map:
			for _, me := range t.Map {
				me := me.(*MapEntry)
				if me.Key.GetType() != STRING {
					t.yy.Errorf("map keys must be strings, not %v", me.Key.GetType())
					return true
				}
			}
		case *Binop:
			lt := t.Left.GetType()
			rt := t.Right.GetType()
			if lt != MAP && rt != MAP {
				return true
			}
			ot := lt
			if ot == MAP {
				ot = rt
			}
			switch t.Op {
			case '-', SUB_ASSIGN:
				if lt != MAP {
					t.yy.Errorf("cannot subtract maps from maps")
					return true
				}
				if rt != STRING {
					t.yy.Errorf("map keys must be strings, not %v", t.Right.GetType())
					return true
				}
				call := &Call{
					parent: t.parent,
					yy:     t.yy,
					Return: LIST,
					Name:   "__mapDelete",
					Parameters: []Expression{
						t.Left, t.Right,
					},
				}
				if t.Op == '-' {
					Replace(t, call)
				} else {
					Replace(t, &Binop{
						parent: s.parent,
						yy:     s.yy,
						Left:   t.Left,
						Op:     '=',
						Right:  call,
					})
				}
				reparent(t)
			case '+', ADD_ASSIGN:
				if lt != MAP {
					// Left side is not a map (e.g. string += m["key"]).
					// The map subscript will be expanded by ExpandSwitchAndSlice.
					return true
				}
				if rt != MAP && rt != LIST {
					t.yy.Errorf("RHS is not a map %v", t)
					return true
				}
				/*
					// BUG: This should be caught in the
					// Walk below but it isn't.
					if m, ok := t.Right.(*Map); ok {
						t.Right = m.toList()
					}
				*/
				call := &Call{
					parent: t.parent,
					yy:     t.yy,
					Return: LIST,
					Name:   "__mapAdd",
					Parameters: []Expression{
						t.Left, t.Right,
					},
				}
				if t.Op == '+' {
					Replace(t, call)
				} else {
					Replace(t, &Binop{
						parent: s.parent,
						yy:     s.yy,
						Left:   t.Left,
						Op:     '=',
						Right:  call,
					})
				}
			}
		}
		return true
	})
	for _, scope := range s.yy.lex.allScopes {
		for _, id := range scope.Identifiers {
			if id.Type == MAP {
				id.Type = LIST
			}
		}
	}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *VariableDecl:
			if t.Type == MAP {
				t.Type = LIST
			}
		case *Variable:
			if t.Type == MAP {
				t.Type = LIST
			}
		case *LValue:
			if t.Type == MAP {
				t.Type = LIST
			}
		case *Map:
			Replace(t, t.toList())
		case *Typecast:
			if t.Type == MAP {
				t.Type = LIST
			}
		}
		return true
	})
}
