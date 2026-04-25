package script

func (s *Script) ExpandAlias() {
	defer s.TraceIn()()
	reparent(s)
	aliases := map[string]string{}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		a, ok := n.(*Alias)
		if !ok {
			return true
		}
		if _, exists := aliases[a.From]; exists {
			a.yy.Errorf("%s already aliased", a.From)
			return true
		}
		aliases[a.From] = a.To
		Replace(a, &EmptyStatement{yy: a.yy})
		return true
	})
	if len(aliases) == 0 {
		return
	}
	substitute := func(name string) string {
		if to, ok := aliases[name]; ok {
			return to
		}
		return name
	}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			t.Name = substitute(t.Name)
		case *LValue:
			t.Name = substitute(t.Name)
		case *Variable:
			t.Name = substitute(t.Name)
		case *VariableDecl:
			t.Name = substitute(t.Name)
		case *Function:
			t.Name = substitute(t.Name)
		}
		return true
	})
	reparent(s)
}

func (s *Script) ExpandPragmas() {
	defer s.TraceIn()()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *NoSideEffectDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.NoSideEffect = true
			} else {
				t.yy.Errorf("$noSideEffect: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		case *ReferenceDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.Referenced = true
			} else {
				t.yy.Errorf("$reference: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		}
		return true
	})
	reparent(s)
}

func (s *Script) ExpandForSimple() {
	defer s.TraceIn()()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*For)
		if !ok || t.Expr1 != nil || t.Expr3 != nil {
			return true
		}
		w := &While{
			yy:   t.yy,
			Expr: t.Expr2,
			Body: t.Body,
		}
		Replace(t, w)
		s.changed = true
		return true
	})
	reparent(s)
}

func (s *Script) ExpandLen() {
	defer s.TraceIn()()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, m int) bool {
		switch t := n.(type) {
		case *Call:
			if t.Name == "$char" {
				if len(t.Parameters) != 1 {
					t.yy.Errorf("$char requires 1 parameter")
					return false
				}
				ic, ok := t.Parameters[0].(*IntConstant)
				if !ok {
					t.yy.Errorf("$char requires an integer constant")
					return false
				}
				var sc string
				if ic.Val == 0 {
					sc = string([]byte{0})
				} else {
					var buf [64]byte
					i := len(buf)
					n := ic.Val
					for n != 0 {
						i--
						buf[i] = byte(n & 0xff)
						n >>= 8
					}
					sc = string(buf[i:])
				}
				Replace(t, &StringConstant{yy: t.yy, Val: sc})
				s.changed = true
				return true
			}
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
				// If this ever fires with a Binop argument, see git 2be5880
				// for removed code that attempted to handle that case.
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
	defer s.TraceIn()()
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

func (s *Script) ExpandRange() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Range:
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
