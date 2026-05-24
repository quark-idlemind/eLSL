package script

import "fmt"

func (x *yyLex) nextLabel() string {
	x.labelIndex++
	return fmt.Sprintf("L_%05d", x.labelIndex)
}

func (s *Script) FixBreaks() {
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

	// Fix up break
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		b, ok := n.(*Break)
		if !ok {
			return true
		}
		for p := b.Parent(); p != nil; p = p.Parent() {
			switch t := p.(type) {
			case *For:
				if t.Label == "" {
					t.Label = s.yy.lex.nextLabel()
					changed = true
				}
				Replace(b, &Jump{Name: t.Label})
				return true
			case *Do:
				if t.Label == "" {
					t.Label = s.yy.lex.nextLabel()
					changed = true
				}
				Replace(b, &Jump{Name: t.Label})
				return true
			case *While:
				if t.Label == "" {
					t.Label = s.yy.lex.nextLabel()
					changed = true
				}
				Replace(b, &Jump{Name: t.Label})
				return true
			case *Switch:
				panic("There should be no switches")
			}
		}
		b.yy.Errorf("$break not in for, do, while, or $switch")
		return true
	})
}
