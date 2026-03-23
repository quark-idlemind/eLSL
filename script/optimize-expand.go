package script

func (s *Script) ExpandLen() {
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Call:
			if t.Name != "$len" {
				return true
			}
			if len(t.Parameters) != 1 {
				// This is an internal error as the parser
				// already verifies there is one argument to
				// len.
				t.yy.Errorf("$len requires 1 parameter")
				return false
			}
			p := t.Parameters[0]
			switch p.GetType() {
			/*
				// This is not possible as GetType never returns CONST
				case CONST:
					switch c := p.(type) {
					case *StringConstant:
						s.changed = true
						Replace(t, &IntConstant{
							parent: c.parent,
							yy:     c.yy,
							Val:    int32(len(c.Val)),
						})
						return true
					case *LValue:
						if t.Source == nil {
							t.Source = t.yy.Lookup(c.Name)
							if t.Source == nil {
								t.yy.Errorf("Constant %v is missing", c.Name)
								return false
							}
						}
						e := t.Source.Node
						cn, ok := e.(*Const)
						if !ok {
							t.yy.Errorf("Constant %v is a %T", c.Name, e)
							return false
						}
						switch v := cn.Value.(type) {
						case *StringConstant:
							s.changed = true
							Replace(t, &IntConstant{
								parent: c.parent,
								yy:     c.yy,
								Val:    int32(len(v.Val)),
							})
							return true
						case *List:
							s.changed = true
							Replace(t, &IntConstant{
								parent: c.parent,
								yy:     c.yy,
								Val:    int32(len(v.Exprs)),
							})
							return true
						}
					default:
						t.yy.Errorf("$len does not support %T", c)
					}
			*/
			case STRING:
				switch c := p.(type) {
				case *StringConstant:
					s.changed = true
					Replace(t, &IntConstant{
						parent: c.parent,
						yy:     c.yy,
						Val:    int32(len(c.Val)),
					})
				default:
					t.Name = "llStringLength"
				}
			case LIST:
				switch c := p.(type) {
				case *List:
					s.changed = true
					Replace(t, &IntConstant{
						parent: c.parent,
						yy:     c.yy,
						Val:    int32(len(c.Exprs)),
					})
				default:
					t.Name = "llGetListLength"
				}
			case MAP:
				t.Name = "llGetListLength"
				lex := p.YY()
				switch c := p.(type) {
				case *Map:
					s.changed = true
					Replace(t, &IntConstant{
						parent: t,
						yy:     lex,
						Val:    int32(len(c.Map)),
					})
				default:
					s.changed = true
					binop := &Binop{
						parent: t,
						yy:     lex,
						Op:     '/',
					}
					call := &Call{
						parent: binop,
						yy:     lex,
						Name:   "llGetListLength",
						Return: INTEGER,
						Parameters: []Expression{
							p,
						},
					}
					two := &IntConstant{
						parent: binop,
						yy:     lex,
						Val:    2,
					}
					binop.Left = call
					binop.Right = two
					Replace(t, binop)
					reparent(t)
				}
			default:
				// This is always going to fall through to the
				// last error statement. If we do happend to have
				//
				// done elsewhere.
				if b, ok := p.(*Binop); ok {
					b.Left = getLvalue(b.Left)
					b.Right = getLvalue(b.Right)
					sc, ok := b.Left.(*StringConstant)
					if ok {
						if c := sc.Binop(b.Op, b.Right); c != nil {
							Replace(t, &IntConstant{
								parent: b.parent,
								yy:     b.yy,
								Val:    int32(len(c.(*StringConstant).Val)),
							})
							return true
						}
					}
					switch b.GetType() {
					case STRING:
						if isConstant(b.Left) && isConstant(b.Right) {
							if c := sc.Binop(b.Op, b.Right); c != nil {
								Replace(t, &IntConstant{
									parent: b.parent,
									yy:     b.yy,
									Val:    int32(len(c.(*StringConstant).Val)),
								})
								return true
							}
						}
						t.Name = "llStringLength"
						return true
					case LIST:
						t.Name = "llGetListLength"
						return true
					}
				}
				t.yy.Errorf("$len %T does not support type %d", p, p.GetType())
				return false
			}
			return true
		}
		return true
	})
	reparent(s)
}

func (s *Script) ExpandSwitchAndSlice() {
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Switch:
			b, ok := t.Parent().(*Block)
			if !ok {
				t.yy.Errorf("switch parent is of type %T", t.Parent())
				break
			}
			b.Replace(t, t.Expand())
			s.changed = true
			reparent(t.Parent())
		case *Slice:
			ex := t.Expand()
			if ex != nil {
				s.changed = true
				if !Replace(t, ex) {
					t.yy.Errorf("failed to replace slice")
				}
			}
			reparent(t.parent)
		}
		return true
	})
}
