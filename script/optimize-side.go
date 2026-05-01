package script

func (s *Script) CheckSideEfects() {
	defer s.TraceIn()()
	if s.Globals == nil {
		return
	}

	for _, n := range s.Globals.Globals {
		f, ok := n.(*Function)
		if !ok || f.Source == nil || f.Body == nil || f.Source.SideEffect != SideEffectUnknown {
			continue
		}
		if hasSideEffect(f.Body) {
			f.Source.SideEffect = HasSideEffect
		} else {
			f.Source.SideEffect = NoSideEffect
		}
	}
}
