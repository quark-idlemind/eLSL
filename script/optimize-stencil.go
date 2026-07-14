package script

// ExpandStencils will lower $stencil declarations and instantiations by
// stamping one clone of the stencil body per instance (see
// Documentation/Stencil-Design.md).  The stamping pass is not implemented
// yet; until it is, any use of the syntax is rejected here so a stencil can
// never silently vanish from the output.
func (s *Script) ExpandStencils() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.Globals == nil {
		return
	}
	for _, g := range s.Globals.Globals {
		switch t := g.(type) {
		case *Stencil:
			t.yy.Errorf("$stencil is not yet implemented")
		case *StencilInstantiation:
			t.yy.Errorf("stencil instantiation is not yet implemented")
		}
	}
}
