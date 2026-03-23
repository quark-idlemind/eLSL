package script

import (
	"fmt"
	"sort"
)

func (s *Script) CountVars() map[*Source]struct{} {
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if s, ok := n.(getSource); ok {
			src := s.getSource()
			if src != nil {
				src.Read = 0
				src.Write = 0
				src.Refs = nil
			}
		}
		return true
	})
	srcs := map[*Source]struct{}{}
	if true {
		s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
			if s, ok := n.(getSource); ok {
				src := s.getSource()
				if src == nil {
					return false
				}
				loc := n.YY()
				lval := isLValue(n)
				src.Refs = append(src.Refs, Ref{
					File:   loc.file,
					Line:   loc.line,
					Column: loc.column,
					LValue: lval,
				})
				if v, ok := n.(*VariableDecl); ok {
					if v.Value != nil {
						src.Write++
					}
				} else if lval {
					src.Write++
				} else {
					src.Read++
				}
				srcs[src] = struct{}{}
			}
			return true
		})
	} else {
		// This mechanism does not elide unused variables.
		s.WalkStates(func(n Node) {
			if s, ok := n.(getSource); ok {
				src := s.getSource()
				if src == nil {
					return
				}
				loc := n.YY()
				lval := isLValue(n)
				src.Refs = append(src.Refs, Ref{
					File:   loc.file,
					Line:   loc.line,
					Column: loc.column,
					LValue: lval,
				})
				if v, ok := n.(*VariableDecl); ok {
					if v.Value != nil {
						src.Write++
					}
				} else if lval {
					src.Write++
				} else {
					src.Read++
				}
				srcs[src] = struct{}{}
			}
		})
	}
	return srcs
}

func DisplayCounts(srcs map[*Source]struct{}) {
	var srcList []*Source
	for src := range srcs {
		srcList = append(srcList, src)
	}
	sort.Slice(srcList, func(i, j int) bool {
		si, sj := srcList[i], srcList[j]
		var yi, yj yySymType
		if si.Node == nil {
			return false
		}
		if sj.Node == nil {
			return true
		}
		yi = si.Node.YY()
		yj = sj.Node.YY()
		if yi.file != yj.file {
			return yi.file < yj.file
		}
		if si.Name != sj.Name {
			return si.Name < sj.Name
		}
		return yi.line < yj.line
	})

	lastfile := "\000"
	for _, src := range srcList {
		var ref yySymType
		ref.file = "nil"
		var annotate string

		// No name means we are most likely a parameter to
		// a call.  Probably should look at all the locations
		// that assing a new source.
		if src.Name == "" {
			continue
		}
		if src.Node != nil {
			ref = src.Node.YY()
			switch src.Node.(type) {
			case *Function:
				annotate = "()"
			}
		}
		if ref.file != lastfile {
			if lastfile != "\000" {
				fmt.Println("//")
			}
			lastfile = ref.file
			if ref.file != "~" {
				fmt.Printf("// File %s:\n", ref.file)
			} else {
				fmt.Printf("// Builtins:\n")
			}
		}
		if ref.line < 0 {
			fmt.Printf("//     %-8v %s%s [%d,%d]", src.Type, src.Name, annotate, src.Write, src.Read)
		} else {
			fmt.Printf("// %3d %-8v %s%s [%d,%d]", ref.line, src.Type, src.Name, annotate, src.Write, src.Read)
		}
		for _, r := range src.Refs {
			var file string
			if r.File != lastfile {
				file = r.File + ":"
			}
			if r.LValue {
				fmt.Printf(" &%s%d", file, r.Line)
			} else {
				fmt.Printf(" %s%d", file, r.Line)
			}
		}
		fmt.Println()
	}
}

func removeIdentifier(n Node, s *Source) {
	for p := n.Parent(); p != nil; p = p.Parent() {
		b, ok := p.(*Block)
		if !ok {
			continue
		}
		if b.yy.scope.Identifiers[s.Name] == s {
			delete(b.yy.scope.Identifiers, s.Name)
		}
	}
}

// Sweep the script looking for any statements that can never be called.
// Only do this if we have states.
func (s *Script) Sweep() {
	return
	defer s.bailOnFailure()
	// Clear out any previous results.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		n.YYp().reached = false
		return true
	})

	// Sweep each event handler
	if s.States != nil {
		for _, n := range s.States.States {
			if n.Events != nil {
				for _, n := range n.Events.Events {
					Sweep(n.Body)
				}
			}
		}
	}
	// Sweep default inits
	for _, n := range s.Inits[""] {
		Sweep(n.Block)
	}
	if s.Globals != nil {
		for _, n := range s.Globals.Globals {
			Sweep(n)
		}
	}

	// Now walk through looking for any statement in a block that has not
	// been reached.  If we find a statemet then we substitute in a
	// NoStatement.  This will be cleaned on the next optimization pass.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if f, ok := n.(*Function); ok {
			if f.Inlined {
				return false
			}
		}
		b, ok := n.(*Block)
		if !ok {
			return true
		}
		for i, st := range b.Statements {
			yy := st.YY()
			if !yy.reached {
				s.elide(st, "unreachable code")
				b.Statements[i] = &NoStatement{}
			}
		}
		return true
	})
}

func Sweep(n Node) {
	//
	if n == nil {
		return
	}
	// Blocks can soometime be nil, I assume when they are being
	// elided from a cannot reach zone.  Don't panic on them.
	switch t := n.(type) {
	case *Call:
		if t == nil {
			return
		}
	case *Block:
		if t == nil {
			return
		}
	case Statement:
	default:
		// Only *Call and statements can be swept normally.
		return
	}
	// Don't loop from Jumps!
	if n.YYp().reached {
		return
	}
	if c, ok := n.(*Call); ok {
		n.YYp().reached = true
		for _, p := range c.Parameters {
			Sweep(p)
		}
		if c.Source != nil {
			Sweep(c.Source.Node)
		}
		return
	}
	n.YYp().reached = true

	switch t := n.(type) {
	case *Init:
		Sweep(t.Block)
	case *AStatement:
		SweepExpr(t.Node)
	case *VariableDecl:
		SweepExpr(t.Value)
	case *Function:
		if !t.Inlined {
			Sweep(t.Body)
		}
		if t.Inits != nil {
			for _, init := range t.Inits.Statements {
				Sweep(init)
			}
		}
	case *Block:
		SweepBlock(t, 0)
	case *Do:
		SweepExpr(t.Expr)
		Sweep(t.Body)
	case *For:
		SweepExpr(t.Expr1)
		SweepExpr(t.Expr2)
		SweepExpr(t.Expr3)
		Sweep(t.Body)
	case *If:
		SweepExpr(t.Expr)
		Sweep(t.Body)
		Sweep(t.Else)
	case *LStatement:
		SweepExpr(t.Node)
	case *While:
		SweepExpr(t.Expr)
		Sweep(t.Body)
	case *Jump:
		src := t.yy.Lookup(t.Name)
		if src == nil {
			return
		}
		src.Node.YYp().reached = true
		b, ok := src.Node.Parent().(*Block)
		if ok {
			for i, s := range b.Statements {
				if lbl, ok := s.(*Label); ok && lbl.Name == t.Name {
					SweepBlock(b, i)
					return
				}
			}
		}
		t.yy.Errorf("Unable to find jump target %s", t.Name)
	}
}

func SweepBlock(b *Block, start int) {
	for _, s := range b.Statements[start:] {
		Sweep(s)
		switch s.(type) {
		case *Break, *Jump, *SwitchState, *Return:
			return
		}
	}
}

func SweepExpr(n Node) {
	if _, ok := n.(Expression); !ok {
		return
	}
	if n.YYp().reached {
		return
	}
	n.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if c, ok := n.(*Call); ok {
			Sweep(c)
		}
		n.YYp().reached = true
		return true
	})
}
