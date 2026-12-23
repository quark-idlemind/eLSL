package script

// A local variable is a slot of the CALL, not of the scope it is declared in.
// SL zeroes every slot when a function or event handler starts; after that a
// declaration is an ordinary store, and a jump that passes over it leaves the
// slot as it was:
//
//	f(integer n) {
//	    if (n & 1) jump skip;
//	    integer q = n + 10;
//	    @skip;
//	    llOwnerSay((string)q);     // 0 for an odd n
//	}
//
// "As it was" is zero (NULL for a string, key or list) for as long as the code
// before the declaration runs once per call.  Make the same body run twice in
// ONE call -- splice it into a loop, or turn its tail call into a jump to the
// top -- and the second pass finds the first pass's value there.  So a pass
// that does either has to ask skippedLocalRead about the body first.
// OptimizerSafety.md, "A skipped declaration reads the slot".

// skippedLocalRead returns a local of body whose declaration a jump can pass
// over and whose value can be read after that, or nil when there is none.  It
// is conservative: it matches labels and variables by name, and it does not
// look for a store between the label and the read.
func skippedLocalRead(body *Block) *VariableDecl {
	if body == nil || !hasJump(body) {
		return nil
	}
	var found *VariableDecl
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found != nil {
			return false
		}
		if sealed, ok := n.(*Sealed); ok {
			found = skippedLocalRead(sealed.body)
			return found == nil
		}
		b, ok := n.(*Block)
		if !ok {
			return true
		}
		for i, st := range b.Statements {
			as, ok := st.(*AStatement)
			if !ok {
				continue
			}
			if d, ok := as.Node.(*VariableDecl); ok && declSkippedAndRead(body, d, b.Statements[i+1:]) {
				found = d
				return false
			}
		}
		return true
	})
	return found
}

// declSkippedAndRead reports whether a jump elsewhere in body lands in rest,
// the statements that follow d in d's block, at a point from which d is read.
func declSkippedAndRead(body *Block, d *VariableDecl, rest []Statement) bool {
	// Number the nodes of rest in the order they are written.  A loop is the
	// numbers from its own to the last one inside it.
	type span struct{ first, last int }
	var (
		pos    int
		labels = map[string]int{}
		jumps  = map[*Jump]int{}
		loops  []span
		reads  []int
	)
	open := map[Node]int{}
	for _, st := range rest {
		st.Walk(WalkBoth, nil, func(n Node, chain []Node, when int) bool {
			if when == DepthFirst {
				if first, ok := open[n]; ok {
					loops = append(loops, span{first, pos})
				}
				return true
			}
			pos++
			switch t := n.(type) {
			case *Label:
				if _, ok := labels[t.Name]; !ok {
					labels[t.Name] = pos
				}
			case *Jump:
				jumps[t] = pos
			case *While, *Do, *For:
				open[n] = pos
			case *LValue:
				if t.Name == d.Name && !(len(chain) > 0 && onlyWritten(t, chain[len(chain)-1])) {
					reads = append(reads, pos)
				}
			}
			return true
		})
	}
	if len(labels) == 0 || len(reads) == 0 {
		return false
	}

	// The earliest point of rest that a jump from outside it reaches.
	from := pos + 1
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if j, ok := n.(*Jump); ok {
			if _, inside := jumps[j]; !inside {
				if at, ok := labels[j.Name]; ok && at < from {
					from = at
				}
			}
		}
		return true
	})
	// Control goes on from there to the end, and backwards by a loop that
	// holds the point or by a jump that follows it.
	for moved := true; moved; {
		moved = false
		for _, l := range loops {
			if l.first < from && from <= l.last {
				from, moved = l.first, true
			}
		}
		for j, at := range jumps {
			if to, ok := labels[j.Name]; ok && at >= from && to < from {
				from, moved = to, true
			}
		}
	}
	for _, at := range reads {
		if at >= from {
			return true
		}
	}
	return false
}

// onlyWritten reports whether lv, a child of parent, does not read the variable
// it names: it is the whole left side of an `=`, or it is not a variable at all
// but the component name in `v.x`.
func onlyWritten(lv *LValue, parent Node) bool {
	b, ok := parent.(*Binop)
	return ok && (b.Op == '=' && b.Left == Expression(lv) ||
		b.Op == '.' && b.Right == Expression(lv))
}

// runsAgainInCall reports whether n can run more than once in one call of the
// function or event handler that holds it: it is in a loop, or between a label
// and a later jump back to it.
func runsAgainInCall(n Node) bool {
	var top *Block
	var child Node
	for cur := n; cur != nil; child, cur = cur, cur.Parent() {
		switch t := cur.(type) {
		case *While, *Do:
			return true
		case *For:
			if t.Expr1 == nil || Node(t.Expr1) != child {
				return true
			}
		case *Block:
			top = t
		}
	}
	if top == nil {
		return false
	}
	before := map[string]bool{}
	seen, again := false, false
	top.Walk(SelfFirst, nil, func(x Node, _ []Node, _ int) bool {
		if x == n {
			seen = true
		}
		switch t := x.(type) {
		case *Label:
			if !seen {
				before[t.Name] = true
			}
		case *Jump:
			if seen && before[t.Name] {
				again = true
			}
		}
		return !again
	})
	return again
}
