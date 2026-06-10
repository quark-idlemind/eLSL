package script

import "unicode/utf8"

func (s *Script) ExpandAlias() {
	defer s.TraceIn()()
	s.reparentIfNeeded()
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
	s.reparentIfNeeded()
}

func (s *Script) ExpandPragmas() {
	defer s.TraceIn()()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *NoSideEffectDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.SideEffect = NoSideEffect
			} else {
				t.yy.Errorf("$noSideEffect: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		case *HasSideEffectDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.SideEffect = HasSideEffect
			} else {
				t.yy.Errorf("$hasSideEffect: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		case *ReferenceDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.Referenced = true
			} else {
				t.yy.Errorf("$reference: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		case *IdempotentDecl:
			if src := t.yy.Lookup(t.FuncName); src != nil {
				src.Idempotent = t.State
			} else {
				t.yy.Errorf("$idempotent: unknown identifier %s", t.FuncName)
			}
			Replace(t, &EmptyStatement{yy: t.yy})
		}
		return true
	})
	s.reparentIfNeeded()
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
	s.reparentIfNeeded()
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
					// Count code points of the DECODED literal, matching
					// the llStringLength lowering below: $len("héllo") is
					// 5, not the 6 encoded UTF-8 bytes, and an escape like
					// \n counts as 1 character, not 2.
					s.changed = true
					Replace(t, &IntConstant{
						parent: c.parent,
						yy:     c.yy,
						Val:    int32(utf8.RuneCountInString(decodeLSLString(c.Val))),
					})
				default:
					t.Name = "llStringLength"
				}
			case LIST:
				switch c := p.(type) {
				case *List:
					// $len([...]) folds to the literal count, but only
					// if every element is trivial.  ExpandLen runs before
					// CheckSideEfects so hasSideEffect is unreliable; use
					// the conservative whitelist (constants and LValues
					// only) used by struct array indexing.
					anySE := false
					for _, e := range c.Exprs {
						if structIndexNotTrivial(e) {
							anySE = true
							break
						}
					}
					if anySE {
						t.Name = "llGetListLength"
						return true
					}
					s.changed = true
					Replace(t, &IntConstant{
						parent: c.parent,
						yy:     c.yy,
						Val:    int32(len(c.Exprs)),
					})
				default:
					t.Name = "llGetListLength"
					if nFields := s.structArrayFieldCount(p); nFields > 1 {
						s.changed = true
						Replace(t, &Binop{
							yy:    t.yy,
							Op:    '/',
							Left:  t,
							Right: &IntConstant{yy: t.yy, Val: int32(nFields)},
						})
					}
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
	s.reparentIfNeeded()
}

func (s *Script) ExpandSwitchAndSlice() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Switch:
			if _, ok := t.Parent().(*Block); !ok {
				t.yy.Errorf("switch parent is of type %T", t.Parent())
				break
			}
			Replace(t, t.Expand())
			s.changed = true
		case *Slice:
			ex := t.Expand()
			if ex != nil {
				s.changed = true
				if !Replace(t, ex) {
					t.yy.Errorf("failed to replace slice")
				}
			}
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
		}
		return true
	})
}

func (s *Script) ExpandLeftToRight() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*If)
		if !ok || !t.LeftToRight {
			return true
		}
		ex := t.Expand()
		if ex != nil {
			s.changed = true
			if !Replace(t, ex) {
				t.yy.Errorf("failed to replace if l2r")
			}
		}
		return true
	})
	s.reparentIfNeeded()
}

// ExpandPureAndIf rewrites "if (a && b && c) { body }" into nested ifs when
// the condition is AND-only (no ||) and has no side effects. This is safe
// because with no side effects, short-circuiting the right side of && produces
// the same result but uses less bytecode. Regular (non-L2R) ifs only.
func (s *Script) ExpandPureAndIf() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*If)
		if !ok || t.LeftToRight || t.Else != nil {
			return true
		}
		// Condition must have && at the outermost level (after stripping parens).
		unwrapped := unwrapExpr(t.Expr)
		b, ok := unwrapped.(*Binop)
		if !ok || b.Op != BOOLEAN_AND {
			return true
		}
		// Condition must be AND-only: no || anywhere in the tree.
		if !isAndOnly(t.Expr) {
			return true
		}
		// Only safe when the condition has no side effects.
		if hasSideEffect(t.Expr) {
			return true
		}
		ex := expandL2RAnd(t.Expr, t.Body.(Statement), t.yy)
		s.changed = true
		if !Replace(t, ex) {
			t.yy.Errorf("failed to replace pure-and if")
		}
		return true
	})
	s.reparentIfNeeded()
}

// structArrayFieldCount returns the number of fields in the struct type backing
// a struct-array LValue, or 0 if p is not a struct array variable.
func (s *Script) structArrayFieldCount(p Expression) int {
	lv, ok := p.(*LValue)
	if !ok || lv.Source == nil {
		return 0
	}
	structName, isArray := structNodeInfo(lv.Source.Node)
	if !isArray || structName == "" {
		return 0
	}
	if s.Globals == nil {
		return 0
	}
	for _, g := range s.Globals.Globals {
		if st, ok := g.(*Struct); ok && st.Name == structName {
			return len(st.Fields)
		}
	}
	return 0
}
