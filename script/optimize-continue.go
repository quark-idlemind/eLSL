package script

func (s *Script) FixContinues() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil && s.Globals == nil {
		return
	}
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		c, ok := n.(*Continue)
		if !ok {
			return true
		}
		for p := c.Parent(); p != nil; p = p.Parent() {
			switch t := p.(type) {
			case *For:
				if t.ContinueLabel == "" {
					t.ContinueLabel = s.yy.lex.nextLabel()
					insertContinueLabel(t, &t.Body, t.ContinueLabel)
					changed = true
				}
				Replace(c, &Jump{yy: c.yy, Name: t.ContinueLabel})
				return true
			case *Do:
				if t.ContinueLabel == "" {
					t.ContinueLabel = s.yy.lex.nextLabel()
					insertContinueLabel(t, &t.Body, t.ContinueLabel)
					changed = true
				}
				Replace(c, &Jump{yy: c.yy, Name: t.ContinueLabel})
				return true
			case *While:
				if t.ContinueLabel == "" {
					t.ContinueLabel = s.yy.lex.nextLabel()
					insertContinueLabel(t, &t.Body, t.ContinueLabel)
					changed = true
				}
				Replace(c, &Jump{yy: c.yy, Name: t.ContinueLabel})
				return true
			}
		}
		c.yy.Errorf("$continue not in for, do, or while")
		return true
	})
}

// insertContinueLabel appends a label node to the end of the loop body.
// Handles *AStatement (scope wrapper), *Block, and single-statement bodies.
func insertContinueLabel(loop Node, bodyPtr *Node, label string) {
	// Unwrap AStatement scope wrapper to get at the inner block.
	if as, ok := (*bodyPtr).(*AStatement); ok {
		if block, ok := as.Node.(*Block); ok {
			lbl := &Label{Name: label, parent: block, yy: as.yy}
			block.Statements = append(block.Statements, lbl)
			return
		}
		// AStatement wrapping a non-block: wrap inner node in a block.
		inner := as.Node.(Statement)
		lbl := &Label{Name: label, yy: as.yy}
		block := &Block{
			parent:     as,
			Statements: []Statement{inner, lbl},
		}
		lbl.parent = block
		inner.SetParent(block)
		as.Node = block
		return
	}
	yy := (*bodyPtr).YY()
	lbl := &Label{Name: label, yy: yy}
	switch b := (*bodyPtr).(type) {
	case *Block:
		lbl.parent = b
		b.Statements = append(b.Statements, lbl)
	default:
		block := &Block{
			parent:     loop,
			yy:         yy,
			Statements: []Statement{(*bodyPtr).(Statement), lbl},
		}
		lbl.parent = block
		(*bodyPtr).(Statement).SetParent(block)
		*bodyPtr = block
	}
}
