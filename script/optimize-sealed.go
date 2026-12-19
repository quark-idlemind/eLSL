package script

import "fmt"

// A `${ ... }$` block is a block the optimizer leaves alone.  This file is the
// whole of the mechanism: SealBlocks hides each such block from Optimize behind
// a *Sealed node (see its doc comment in types.go for why hiding it is the
// design), and UnsealBlocks puts it back and checks that nothing broke the
// barrier while it was down.
//
// WHAT TRANSLATE DOES INSIDE.  Translate runs on the whole tree before the block
// is sealed, in every mode, so the block gets exactly what --noopt gives it: its
// eLSL constructs are lowered ($switch, $struct, stencils, $const, $len, ...), a
// call to a forced `$inline` function is expanded (the author asked for that at
// the function, and --noopt expands it too), and nothing is folded or
// propagated, because Translate does neither inside a function body.  The one
// fold Translate makes outside --noopt, FoldNegatedLiterals, skips the block
// (-3 folded prints as 4294967293).
// What --noopt does AFTER Translate that the optimized path leaves to Optimize
// -- the lowerings SL needs (`!` and `&&`/`||` on a non-integer, `string +
// anything`, llChar(0)) and resolving `$used` to TRUE -- lowerSealedBody does
// here, so the block's code is --noopt's code.

// sealedRecord is what SealBlocks remembers about one block, for CheckSealed.
type sealedRecord struct {
	body     *Block
	text     string    // the body as printed when it was sealed
	pinSig   []string  // each pin's pinSignature when it was sealed
	pinSrc   []*Source // the variable each variable pin names, nil for others
	wrapper  *Block    // the block SealBlocks put the Sealed in, if it made one
	restored bool
}

// isSealedFunction reports whether f was written `f(...) ${ ... }$`: before
// SealBlocks its body is the sealed block itself, and from then until
// UnsealBlocks it is a block holding the *Sealed that hides it.  Such a function
// is never inlined and its calls are never cached; see shouldInline and
// CSEPureCalls.
func isSealedFunction(f *Function) bool {
	if f == nil || f.Body == nil {
		return false
	}
	if f.Body.sealed {
		return true
	}
	for _, st := range f.Body.Statements {
		if sn, ok := st.(*Sealed); ok && sn.whole {
			return true
		}
	}
	return false
}

// containsSealed reports whether a sealed block is hidden anywhere under n.
// The inliner refuses such a callee: it renames the callee's locals and
// parameters as it copies the body, and it cannot reach the ones inside.
func containsSealed(n Node) bool {
	found := false
	if n == nil {
		return false
	}
	n.Walk(SelfFirst, nil, func(m Node, _ []Node, _ int) bool {
		if _, ok := m.(*Sealed); ok {
			found = true
		}
		return !found
	})
	return found
}

// inSealedBlock reports whether a walk chain passes through a `${ }$` block.
// It is for the passes that run in Translate, before SealBlocks has hidden the
// block, and that --noopt does not run: FoldNegatedLiterals is the one.
func inSealedBlock(chain []Node) bool {
	for _, c := range chain {
		if b, ok := c.(*Block); ok && b.sealed {
			return true
		}
	}
	return false
}

// isPin reports whether n is part of a *Sealed node's pins: the stand-ins for
// the block's effects, which no pass may rewrite.  A pass that acts on CALL
// SITES (inlining, caching, dropping an argument) asks this of the call.
func isPin(n Node) bool {
	for p := n; p != nil; p = p.Parent() {
		if _, ok := p.(*Sealed); ok {
			return true
		}
		switch p.(type) {
		case *Block, *Function, *Event, *State:
			return false
		}
	}
	return false
}

// SealBlocks replaces every outermost `${ ... }$` block with a *Sealed node.
// It runs first in Optimize, after Translate has lowered everything inside.
func (s *Script) SealBlocks() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()
	type found struct {
		b     *Block
		chain []Node
	}
	var blocks []found
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if b, ok := n.(*Block); ok && b.sealed {
			blocks = append(blocks, found{b, append([]Node(nil), chain...)})
			return false // a nested `${ }$` is sealed with its outermost one
		}
		return true
	})
	for _, f := range blocks {
		s.sealBlock(f.b, f.chain)
	}
	s.needsReparent = true
}

func (s *Script) sealBlock(b *Block, chain []Node) {
	if len(chain) == 0 {
		return
	}
	parent := chain[len(chain)-1]
	s.checkSealedJumps(b)
	s.lowerSealedBody(b)

	lex := s.lexer
	sn := &Sealed{yy: b.yy, body: b, id: len(lex.sealed)}
	if f, ok := parent.(*Function); ok && f.Body == b {
		sn.whole = true
	}
	sn.Pins = sealedPins(b)
	rec := &sealedRecord{body: b, text: sealedText(b)}
	for _, p := range sn.Pins {
		rec.pinSig = append(rec.pinSig, pinSignature(p))
		rec.pinSrc = append(rec.pinSrc, pinSource(p))
	}
	lex.sealed = append(lex.sealed, rec)

	b.SetParent(parent)
	if _, ok := parent.(*Block); ok {
		Replace(b, sn)
		return
	}
	// A body slot (a function's, a handler's, an if's) holds a *Block, so the
	// Sealed goes in one; UnsealBlocks takes it out again.
	rec.wrapper = &Block{yy: b.yy, Statements: []Statement{sn}}
	Replace(b, rec.wrapper)
}

// sealedText prints a body the same way whatever slot it is in: Block.String
// spaces its closing brace by what the block is the body OF, and that changes
// when the block is sealed and again when it is put back.
func sealedText(b *Block) string {
	p := b.parent
	b.parent = nil
	t := b.String()
	b.parent = p
	return t
}

// pinSignature is what CheckSealed compares a pin by: what it says about the
// block, and nothing a harmless respelling changes.  Rewrite prints a pin call's
// zero `0.0` argument as `0`, which says the same; a pin whose variable read was
// replaced by a constant, or whose call was inlined, cached or lost an argument,
// says something else.
func pinSignature(p Statement) string {
	switch t := p.(type) {
	case *AStatement:
		switch n := t.Node.(type) {
		case *Binop:
			l, lok := n.Left.(*LValue)
			nf, nok := n.Right.(*NoFold)
			if lok && nok && n.Op == '=' {
				if r, ok := nf.Expr.(*LValue); ok && r.Source == l.Source && l.Expr == nil && r.Expr == nil {
					return fmt.Sprintf("var %s %p", l.Name, l.Source)
				}
			}
		case *Call:
			if n.Expr == nil {
				return fmt.Sprintf("call %s/%d %p", n.Name, len(n.Parameters), n.Source)
			}
		}
	case *SwitchState:
		return "state " + t.Name
	}
	return "unrecognized " + p.String()
}

// pinSource returns the variable a variable pin names, or nil.
func pinSource(p Statement) *Source {
	if as, ok := p.(*AStatement); ok {
		if bo, ok := as.Node.(*Binop); ok {
			if lv, ok := bo.Left.(*LValue); ok {
				return lv.Source
			}
		}
	}
	return nil
}

// sealedPins computes the stand-ins for b's effects; see Sealed.
func sealedPins(b *Block) []Statement {
	inner := map[*Source]bool{}
	b.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if vd, ok := n.(*VariableDecl); ok && vd.Source != nil {
			inner[vd.Source] = true
		}
		return true
	})
	yy := b.yy
	var pins []Statement
	seenVar := map[*Source]bool{}
	seenCall := map[string]bool{}
	seenState := map[string]bool{}
	b.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *LValue:
			// An LValue carrying .Expr is a forced inline's substituted
			// argument: it prints as the expression, which the walk visits.
			if t.Expr != nil || t.Source == nil || inner[t.Source] || seenVar[t.Source] {
				return true
			}
			switch t.Source.Node.(type) {
			case *VariableDecl, *Variable:
			default:
				return true
			}
			seenVar[t.Source] = true
			mk := func() *LValue {
				return &LValue{yy: yy, Type: t.Type, Name: t.Name, Source: t.Source}
			}
			// `v = $no_fold(v)`: the wrapper is what keeps a simplifier from
			// collapsing a self-assignment (Rewrite turns `v = v` into `v`).
			pins = append(pins, &AStatement{yy: yy, Node: &Binop{yy: yy, Op: '=', Left: mk(),
				Right: &NoFold{yy: yy, Expr: mk()}}})
		case *Call:
			if t.Source == nil || seenCall[t.Name] {
				return true
			}
			f, ok := t.Source.Node.(*Function)
			if !ok || f.Body == nil {
				return true // a built-in: Sealed is impure by itself
			}
			seenCall[t.Name] = true
			c := &Call{yy: yy, Return: f.Return, Name: t.Name, Source: t.Source}
			for _, p := range f.Parameters {
				c.Parameters = append(c.Parameters, zeroExprForType(p.Type, yy))
			}
			pins = append(pins, &AStatement{yy: yy, Node: c})
		case *SwitchState:
			if seenState[t.Name] {
				return true
			}
			seenState[t.Name] = true
			pins = append(pins, &SwitchState{yy: yy, Name: t.Name})
		}
		return true
	})
	return pins
}

// checkSealedJumps refuses a jump out of the block.  A
// `$break` or `$continue` has become a jump by now (FixBreaks, FixContinues),
// so it is refused here too when its loop is outside the block.  Nothing may
// move in or out of the block, control included: the passes outside would have
// to see a label the block jumps to, and the ones that rewrite jumps
// (JumpToReturn, ElideDeadLabels, Simplify) would rewrite the half they can see.
func (s *Script) checkSealedJumps(b *Block) {
	labels := map[string]bool{}
	b.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Label:
			labels[t.Name] = true
		case *While:
			labels[t.Label], labels[t.ContinueLabel] = true, true
		case *For:
			labels[t.Label], labels[t.ContinueLabel] = true, true
		case *Do:
			labels[t.Label], labels[t.ContinueLabel] = true, true
		}
		return true
	})
	delete(labels, "")
	b.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if j, ok := n.(*Jump); ok && !labels[j.Name] {
			j.yy.Errorf(E4080, "a jump, $break or $continue cannot leave a `${ }$` block: "+
				"nothing crosses its boundary.  Move the loop or label inside the block, "+
				"or use an ordinary `{ }` block")
		}
		return true
	})
	// The other direction needs no check of its own: a label inside a braced
	// block is out of scope for a jump outside it, which CheckLabels refuses
	// (E3016) before anything gets here.
}

// lowerSealedBody does to b what Translate's no-optimize branch does to the
// whole tree and the optimized path leaves to Optimize -- the lowerings SL needs
// and the $used resolution --noopt makes -- in the same order.
func (s *Script) lowerSealedBody(b *Block) {
	b.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if t, ok := n.(*Prefix); ok && t.Op == '!' {
			lowerNotPrefix(t)
		}
		return true
	})
	b.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if t, ok := n.(*Binop); ok && (t.Op == BOOLEAN_AND || t.Op == BOOLEAN_OR) {
			lowerBoolBinop(t)
		}
		return true
	})
	reparent(b)
	b.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		lowerCharZero(n)
		return true
	})
	b.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		return s.checkUndefinedNode(n, true)
	})
	b.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if u, ok := n.(*Used); ok {
			Replace(n, &IntConstant{yy: u.yy, Val: 1})
		}
		return true
	})
	reparent(b)
}

// UnsealBlocks puts every sealed block back where its *Sealed stands, then
// checks the barrier held (CheckSealed).  It runs at the end of Optimize, after
// the last transform and before the output is re-parsed, renamed (ShrinkNames
// renames inside the block too, consistently, because the names must match)
// and printed.
func (s *Script) UnsealBlocks() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if len(s.lexer.sealed) == 0 {
		return
	}
	s.reparentIfNeeded()
	type found struct {
		sn     *Sealed
		parent Node
	}
	var nodes []found
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if sn, ok := n.(*Sealed); ok {
			nodes = append(nodes, found{sn, chain[len(chain)-1]})
			return false
		}
		return true
	})
	for _, f := range nodes {
		s.unseal(f.sn, f.parent)
	}
	s.needsReparent = true
	s.reparentIfNeeded()
	// The $error and $warn directives inside: the block is reachable (it is
	// still here), and nothing inside it was elided, so every one fires --
	// exactly what --noopt does with them.
	for _, rec := range s.lexer.sealed {
		if rec.restored {
			s.checkErrorsIn(rec.body)
			s.checkWarnsIn(rec.body, map[string]bool{})
		}
	}
}

func (s *Script) unseal(sn *Sealed, parent Node) {
	rec := s.lexer.sealed[sn.id]
	b := sn.body
	sn.SetParent(parent)
	if !s.CheckSealed(sn, true) {
		return
	}
	rec.restored = true
	// Back into the body slot it came from, when the wrapper SealBlocks made is
	// still the whole of that slot; otherwise in place of the Sealed.
	if w, ok := parent.(*Block); ok && w == rec.wrapper && len(w.Statements) == 1 {
		switch gp := w.Parent().(type) {
		case *Function:
			if gp.Body == w {
				gp.Body = b
				b.SetParent(gp)
				reparent(b)
				return
			}
		case *Event:
			if gp.Body == w {
				gp.Body = b
				b.SetParent(gp)
				reparent(b)
				return
			}
		}
	}
	Replace(sn, b)
}

// CheckSealed is the barrier's own check, in the spirit of CheckNoFold: it
// turns a broken barrier into a compile error instead of a wrong script.  The
// barrier is the body's being out of reach, which no pass can undo by
// accident, so what this guards is everything around it:
//
//   - the body is the one that was sealed, printed the same.  A pass that
//     copied a Sealed (the inliner, were it allowed to) would put a second
//     copy of the body in the tree, one whose names were never renamed for
//     its new home;
//   - each pin is as it was sealed and still names the same variable.  A pass
//     that substituted a constant into one, dropped it as a dead store or
//     renamed its variable has decided something about the program that the
//     hidden code contradicts;
//   - each variable the block names is still declared.
//
// Deletion is allowed and is not reported: dead-code elimination removes an
// unreachable `${ }$` block whole, like any other statement, and takes its pins
// with it.
//
// CheckYY asks it about the pins (whole false) wherever the tree is checked --
// at the coarse points by default, after every pass under -P verify-tree, which
// then names the pass -- and UnsealBlocks asks it about everything (whole true)
// as each block goes back.
func (s *Script) CheckSealed(sn *Sealed, whole bool) bool {
	fail := func(why string, v ...any) bool {
		sn.yy.Errorf(E7047, "internal error: the optimizer broke the `${ }$` barrier: "+why+
			".  Compile with --noopt to get the unoptimized script, and please report this", v...)
		return false
	}
	if sn.id < 0 || sn.id >= len(s.lexer.sealed) {
		return fail("a sealed block has no record")
	}
	rec := s.lexer.sealed[sn.id]
	if whole && (rec.restored || sn.body != rec.body) {
		return fail("the block was copied")
	}
	if whole {
		if t := sealedText(sn.body); t != rec.text {
			return fail("the block changed from\n%s\nto\n%s", rec.text, t)
		}
	}
	if len(sn.Pins) != len(rec.pinSig) {
		return fail("its pins changed from %d to %d", len(rec.pinSig), len(sn.Pins))
	}
	for i, p := range sn.Pins {
		if sig := pinSignature(p); sig != rec.pinSig[i] {
			return fail("pin %d changed from %q to %q", i, rec.pinSig[i], sig)
		}
		if src := rec.pinSrc[i]; src != nil && src.IsElided() {
			return fail("%s is no longer declared", src.Name)
		}
	}
	return true
}
