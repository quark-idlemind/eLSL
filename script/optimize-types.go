package script

func (s *Script) SetTypes() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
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
			tooFew := len(t.Parameters) < len(f.Parameters) && len(t.Parameters) == 0
			if len(t.Parameters) > len(f.Parameters) || tooFew {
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
