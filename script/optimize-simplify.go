package script

func appendLabel(statement, label string, n Node) bool {
	if label == "" {
		return true
	}
	b, ok := n.Parent().(*Block)
	if !ok {
		n.YYp().Errorf(E7022, "%T not in a *Block", n)
		return false
	}
	ls := &Label{
		parent: n.Parent(),
		yy:     n.YY(),
		Name:   label,
	}

	for i, sn := range b.Statements {
		if sn == n {
			b.Statements = append(append(append([]Statement{}, b.Statements[:i+1]...), ls), b.Statements[i+1:]...)
			break
		}
	}
	return true
}

func (s *Script) Simplify() {
	defer s.TraceIn()()
	s.reparentIfNeeded()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
		if ie, ok := n.(Elider); ok && ie.IsElided() {
			a := &AStatement{}
			Replace(n, a)
			n = a
		}
		switch t := n.(type) {
		case *Do:
			if appendLabel("do", t.Label, t) {
				t.Label = ""
				t.ContinueLabel = ""
			}
		case *For:
			if appendLabel("for", t.Label, t) {
				t.Label = ""
				t.ContinueLabel = ""
			}
			// Drop side-effect-free init/increment expressions from for-loops.
			// A for-init reduced to a constant (e.g. "0" left when
			// elide-assignments strips a redundant "i=0") contributes nothing;
			// replace it with an empty ExprList so we emit
			// "for (; cond; incr)" rather than "for (0; cond; incr)".
			// Same logic applies to the for-increment.
			if t.Expr1 != nil && !hasSideEffect(t.Expr1) {
				el, ok := t.Expr1.(*ExprList)
				if !ok || len(el.Exprs) > 0 {
					empty := &ExprList{yy: t.yy}
					empty.SetParent(t)
					t.Expr1 = empty
				}
			}
			if t.Expr3 != nil && !hasSideEffect(t.Expr3) {
				el, ok := t.Expr3.(*ExprList)
				if !ok || len(el.Exprs) > 0 {
					empty := &ExprList{yy: t.yy}
					empty.SetParent(t)
					t.Expr3 = empty
				}
			}
		case *While:
			if appendLabel("while", t.Label, t) {
				t.Label = ""
				t.ContinueLabel = ""
			}
		case *GlobalList:
			var i int
			for i < len(t.Globals) {
				if ie, ok := t.Globals[i].(Elider); ok && ie.IsElided() {
					t.Globals = append(t.Globals[:i], t.Globals[i+1:]...)
				} else {
					i++
				}
			}
		case *Block:
			var i int
			for i < len(t.Statements) {
				switch nt := t.Statements[i].(type) {
				case *AStatement:
					if nt.Node == nil {
						t.Statements = append(t.Statements[:i], t.Statements[i+1:]...)
					} else {
						i++
					}
				case *EmptyStatement:
					t.Statements = append(t.Statements[:i], t.Statements[i+1:]...)
				default:
					i++
				}
			}
			switch len(t.Statements) {
			case 0:
				// Replace(n, &EmptyStatement{})
			case 1:
				// t - the Block statement
				switch n.Parent().(type) {
				case *Function, *State, *Event, *If, *For, *While, *Do:
					// A structural body.  Unwrapping it gains nothing: the
					// printer braces every compound-statement body anyway
					// (bracedBody in types.go), so the emitted text is
					// identical, and braces were never bytecode.  What it
					// costs is real -- a bare body is not a *Block, so a later
					// pass that needs to declare a temp inside the construct
					// has no statement list to put it in and must synthesize
					// one (see sliceEnclosingStmt in optimize-expand.go).
				default:
					Replace(t, t.Statements[0])
				}
			default:
				Replace(n, getBlock(t))
			}
			reparent(n)
		case *Call:
			if t.Return == 0 {
				t.Return = t.GetType()
			}
		case *FloatConstant:
			// LSL only supports float32 so make sure our floats don't have
			// extra precision.
			t.Val = float64(float32(t.Val))
		}
		return true
	})
}
