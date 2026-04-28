package script

func appendLabel(statement, label string, n Node) bool {
	if label == "" {
		return true
	}
	b, ok := n.Parent().(*Block)
	if !ok {
		n.YYp().Errorf("%T not in a *Block", n)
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
	reparent(s)
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
		if ie, ok := n.(Elider); ok && ie.IsElided() {
			a := &AStatement{}
			Replace(n, a)
			n = a
		}
		switch t := n.(type) {
		case *Event:
			return true
			if len(t.Body.Statements) == 0 {
				pt := t.parent.(*Events)
				for i, e := range pt.Events {
					if e == t {
						pt.Events = append(pt.Events[:i], pt.Events[i+1:]...)
						break
					}
				}
			}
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
				// me - the only statement i the block
				// pt - my parent
				me := t.Statements[0]
				switch pt := n.Parent().(type) {
				case *If:
					// This block is part of an If.
					switch {
					case pt.Else == t:
						Replace(t, me)
					case pt.Body == t:
						if _, ok := me.(*If); !ok || pt.Else == nil {
							Replace(t, me)
						}
					default:
						panic("I am not in there")
					}
				case *Function, *State, *Event:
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
		case *If:
			//    if (expr1)
			//        if (expr2)
			//            body
			//    -> if (expr2 && expr1) body
			//
			// There must be no else clause in either statement.
			// expr2 can have no side effects.  LSL evaluates right
			// to left so we place expr2 on the left hand side so
			// expr1 is evaluated first.
			if ci, ok := t.Body.(*If); ok && t.Else == nil && ci.Else == nil && !hasSideEffect(ci.Expr) {
				t.Expr = &Binop{
					parent: n.Parent(),
					yy:     n.YY(),
					Op:     BOOLEAN_AND,
					Right: &CompoundExpression{
						parent: n.Parent(),
						yy:     n.YY(),
						Expr:   t.Expr,
					},
					Left: &CompoundExpression{
						parent: n.Parent(),
						yy:     n.YY(),
						Expr:   ci.Expr,
					},
				}
				t.Body = ci.Body
			}
		}
		return true
	})
}
