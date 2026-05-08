package script

func (s *Script) CheckInit() {
	defer s.TraceIn()()
	if s.Globals == nil {
		return
	}
	defer func() {
		s.Inits = nil
	}()
	var blocks []Statement
	globals := s.Globals.Globals
	for _, init := range s.Inits[""] {
		blocks = append(blocks, init.Block)
	}
	for _, g := range globals {
		if el, ok := g.(Elider); ok && el.IsElided() {
			continue
		}
		if f, ok := g.(*Function); ok {
			if f.Inits != nil {
				blocks = append(blocks, f.Inits.Statements...)
				// Init blocks are now owned by state_entry; clearing
				// keeps each subtree single-parent so reparent stays
				// localized.
				f.Inits = nil
			}
		}
	}

	// If we can reenter the default state then we have to make sure the
	// init functions are only called once.
	if len(blocks) > 0 && s.defaultReentry() {
		v := &VariableDecl{
			yy:   s.yy,
			Type: INTEGER,
			Name: "__init_called",
		}
		s.yy.addIdentifier(v.Type, v.Name, v)
		globals = append(globals, v)
		i := &If{
			yy: s.yy,
			Expr: &Binop{
				yy:   s.yy,
				Op:   EQ,
				Left: s.yy.newLValue("__init_called"),
				Right: &IntConstant{
					yy:  s.yy,
					Val: 0,
				},
			},
			Body: &Block{
				yy: s.yy,
				Statements: append([]Statement{
					&AStatement{
						yy: s.yy,
						Node: &Binop{
							yy:   s.yy,
							Op:   '=',
							Left: s.yy.newLValue("__init_called"),
							Right: &IntConstant{
								yy:  s.yy,
								Val: 1,
							},
						},
					}}, blocks...),
			},
		}
		reparent(i)
		blocks = []Statement{i}
	}
	s.Globals.Globals = globals
	if len(blocks) == 0 || s.States == nil {
		return
	}
	s.changed = true
	var def *State
	for _, s := range s.States.States {
		if s.Name == "default" {
			def = s
			break
		}
	}
	if def == nil || def.Events == nil {
		return
	}
	var se *Event
	for _, e := range def.Events.Events {
		if e.Name == "state_entry" {
			se = e
			break
		}
	}
	if se == nil {
		se = &Event{
			yy:   s.States.yy,
			Name: "state_entry",
			Body: &Block{
				yy: s.States.yy,
			},
		}
		def.Events.Events = append(def.Events.Events, se)
	}
	se.Body.Statements = append(blocks, se.Body.Statements...)
	reparent(se)
}

// CollectInits moves Init blocks out of Globals and into s.Inits
func (s *Script) CollectInits() {
	defer s.TraceIn()()
	s.Inits = map[string][]*Init{}
	if s.Globals == nil {
		return
	}
	var globals []Node
	for _, node := range s.Globals.Globals {
		switch t := node.(type) {
		case *Init:
			s.Inits[t.Name] = append(s.Inits[t.Name], t)
			if t.Name == "" {
				break
			}
			src := t.yy.Lookup(t.Name)
			if src == nil {
				t.yy.Errorf("$init for unknown function %s", t.Name)
				break
			}
			f, ok := src.Node.(*Function)
			if !ok {
				t.yy.Errorf("$init for non-function function %s", t.Name)
				break
			}
			if f.Inits == nil {
				f.Inits = &StatementList{
					yy:     t.yy,
					parent: t.parent,
				}
			}
			f.Inits.Statements = append(f.Inits.Statements, t.Block)
		default:
			globals = append(globals, node)
		}
	}
	s.Globals.Globals = globals
}
