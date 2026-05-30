package script

import "fmt"

func (x *yyLex) nextLabel() string {
	x.labelIndex++
	return fmt.Sprintf("L_%05d", x.labelIndex)
}

// ElideDeadLabels removes labels that no jump targets.  A label is purely a
// jump target, so one that nothing jumps to is a no-op marker: dropping it
// never changes behaviour, and it wastes bytes.
//
// Such labels arise from lowering -- most commonly the end-label of an inlined
// value-returning function whose only return was the tail return.  The tail
// return becomes "result = expr; jump end;", the trailing jump is then dropped
// (it would fall straight through), and the end-label is left behind with
// nothing jumping to it.  More generally, Optimize1 drops any jump whose target
// label is the immediately following statement; when that was the label's last
// jump this pass reaps the freed label.
//
// It runs both inside the optimization loop (so a label freed by the in-loop
// jump removal is reaped promptly, letting the emptied body reach the remaining
// passes) and once at the end (after Simplify lowers loop break labels from the
// loop node's string field into real Label nodes -- only that final run can see
// those).  Continue labels are already real Label nodes (inserted by
// FixContinues) and so are visible to the in-loop run.
//
// Labels are scoped to their enclosing event or function: a jump can only
// target a label in the same body.  The analysis is therefore per body --
// collect every name a Jump targets, then drop every Label statement whose name
// is not in that set.
func (s *Script) ElideDeadLabels() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()

	elideIn := func(body *Block) {
		if body == nil {
			return
		}
		targeted := map[string]bool{}
		body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if j, ok := n.(*Jump); ok {
				targeted[j.Name] = true
			}
			return true
		})
		body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			b, ok := n.(*Block)
			if !ok {
				return true
			}
			w := 0
			for _, st := range b.Statements {
				if lbl, ok := st.(*Label); ok && !targeted[lbl.Name] {
					s.changed = true
					continue
				}
				b.Statements[w] = st
				w++
			}
			b.Statements = b.Statements[:w]
			return true
		})
	}

	// Jumps and labels only live inside function and event bodies; process
	// each body on its own and do not descend into it from the outer walk.
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			elideIn(t.Body)
			return false
		case *Event:
			elideIn(t.Body)
			return false
		}
		return true
	})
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
