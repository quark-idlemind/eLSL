package script

import "fmt"

func (s *Script) ElideUnusedAssignments() {
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	type variable struct {
		Type  KeyWord
		Name  string
		Uid   UniqueID
		block *Block
		n     Node // The node the variable is in
	}

	var variables []variable

	// Look for multiple assignments to a variable prior to reference
	// and collapse down to the final assignment.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			for _, p := range t.Parameters {
				variables = append(variables, variable{
					Uid:   p.Source.Uid,
					Type:  p.Type,
					Name:  p.Name,
					n:     t,
					block: t.Body,
				})
			}
		case *Event:
			for _, p := range t.Parameters {
				variables = append(variables, variable{
					Uid:   p.Source.Uid,
					Type:  p.Type,
					Name:  p.Name,
					n:     t,
					block: t.Body,
				})
			}
		case *VariableDecl:
			if notGlobal(n) {
				b := t.Parent().Parent().(*Block)
				if t.Value != nil && b.VariableStatus(t.Source.Uid) != VReferenced {
					t.Value = nil
					changed = true
				}
				variables = append(variables, variable{
					Uid:   t.Source.Uid,
					Type:  t.Type,
					Name:  t.Name,
					n:     t,
					block: b,
				})
			}
		}
		return true
	})
	for _, v := range variables {
		s.elideAssignments(v.Uid, v.block, v.n)
	}
}

func (s *Script) elideAssignments(uid UniqueID, b *Block, d Node) {
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	b.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Binop:
			if lv, ok := t.Left.(*LValue); ok && t.Op == '=' && lv.Source.Uid == uid {
				p := Node(t)
				for p.Parent() != Node(b) {
					p = p.Parent()
					if p == nil {
						b.yy.Errorf("internal error: statement not in the block")
						return true
					}
					// Walk up to the block that is the scope of the variable.
					// As we walk up check to see if we are referenced and if
					// so we need to keep this assignment.
					if p.VariableStatus(uid) == VReferenced {
						return true
					}
				}
				// Once at the block find the statment our parent is in
				// and then check the following statements to see if they
				// will reassign our value.
				for i, s := range b.Statements {
					if Node(s) == p {
						fakeBlock := &Block{
							Statements: b.Statements[i+1:],
						}
						switch fakeBlock.VariableStatus(uid) {
						case VAssigned:
							Replace(t, t.Right)
							changed = true
						case VReferenced:
							return true
						}
						return true
					}
				}
			}
		}
		return true
	})
}

func (s *Script) elide(n Node, what string) {
	if _, ok := n.(*NoStatement); ok || n == nil {
		return
	}
	if what == "" {
		switch n.(type) {
		case *Function:
			what = "function"
		case *VariableDecl:
			what = "variable"
		case *State:
			what = "state"
		default:
			what = fmt.Sprintf("%T", n)
		}
	}
	s.changed = true
	yy := n.YY()
	msg := fmt.Sprintf("%s:%d: elided (%T) %s", yy.file, yy.line, n, what)
	if nm, ok := n.(Namer); ok {
		msg += " " + nm.GetName()
	}
	s.Elided = append(s.Elided, ElidedNode{
		Node:    n,
		Message: msg,
	})
	if e, ok := n.(Elider); ok {
		e.Elide(true)
	}
}

func (s *Script) CheckVars() {
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()
	// First step is to elide statements.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *AStatement:
			switch b := t.Node.(type) {
			case *Binop:
				if b.Left != nil && assignment[b.Op] {
					// Descend
					return true
				}
				le := hasSideEffect(b.Left)
				re := hasSideEffect(b.Right)
				switch {
				case le && re:
				case le:
					s.elide(b.Right, "useless rhs")
					t.Node = b.Left
				case re:
					s.elide(b.Left, "useless lhs")
					t.Node = b.Right
				default:
					s.elide(t, "unused expression")
					Replace(t, &EmptyStatement{yy: t.yy})
				}
			case *LValue:
				Replace(t, &EmptyStatement{yy: t.yy})
				changed = true
				// We should be able to elide any Expression
				// where hasSideEffect returns false.
			default:
			}
			return true
		case *GlobalList:
			ng := make([]Node, 0, len(t.Globals))
			for _, g := range t.Globals {
				// None of these actually change the
				// program so they do not need to force
				// us to re-evaluate.
				switch g.(type) {
				case nil:
				case *EmptyStatement:
				case *NoStatement:
				case *Enum:
				case *Const:
				default:
					ng = append(ng, g)
				}
			}
			t.Globals = ng
		}
		return true
	})
	if changed {
		reparent(s)
	}

	s.CountVars()

	if s.lexer.pragmas["no-elide"] {
		return
	}

	// Now elide any variable that either has no references or its only
	// reference is the initial assignment and the assignment makes no
	// call or does any other assignment.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Binop:
			if !assignment[t.Op] {
				return true
			}
			switch l := t.Left.(type) {
			case *LValue:
				if l.Source.Read > 0 {
					return true
				}
				t.Left = nil
			}
		case *VariableDecl:
			if t.Source.Read > 0 {
				break
			}
			if t.Source.Write > 1 {
				break
			}
			switch parent := chain[len(chain)-1].(type) {
			case *AStatement:
				switch {
				case t.Source.Write == 0:
					s.elide(t, "unused uninitialized variable")
					parent.Node = nil
					removeIdentifier(parent, t.Source)

					changed = true
				case t.Value != nil && hasSideEffect(t.Value):
					s.elide(t, "unused initialized variable")
					parent.Node = t.Value
					removeIdentifier(parent, t.Source)
					changed = true
				default:
					s.elide(t, "unused variable")
					parent.Node = nil
					removeIdentifier(parent, t.Source)
					changed = true
				}
				return false
			case *GlobalList:
				for _, g := range parent.Globals {
					if g != n {
						continue
					}
					if _, ok := g.(Elider); ok {
						s.elide(g, "")
					} else {
						t.YYp().Errorf("Eliding type %T", g)
					}
					changed = true
					break
				}
				return true
			default:
			}
		}
		return true
	})
}
