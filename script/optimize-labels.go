package script

import "fmt"

// nextLabel returns a label name that no label in this parse has used.
//
// The generated form is not reserved -- a script may itself declare `@L_00001`
// -- and the minting passes run AFTER CheckLabels, so nothing downstream caught
// a collision with one.  Two labels of one name in a body is a compile error in
// SL (see CheckLabels), so the result was a script that would not upload:
//
//   - in the same block, the emitted text is also a redeclaration, which the
//     output re-parse caught as "internal error: generated code failed to
//     re-parse" -- a valid program refused with a baffling message;
//   - in sibling blocks, `--noopt` emitted the duplicate with exit 0 and no
//     diagnostic at all, and SL refused it on save.
//
// Both reproduce at v0.10.0 with a script that writes `@L_00001` and uses
// `$break`.  So skip every name already spoken for; labelNames records each one
// as it is declared (Scope.addIdentifier) or minted here.
func (x *yyLex) nextLabel() string {
	for {
		x.labelIndex++
		name := fmt.Sprintf("L_%05d", x.labelIndex)
		if !x.labelNames[name] {
			x.addLabelName(name)
			return name
		}
	}
}

// addLabelName records name as taken by a label in this parse.
func (x *yyLex) addLabelName(name string) {
	if x == nil {
		return
	}
	if x.labelNames == nil {
		x.labelNames = map[string]bool{}
	}
	x.labelNames[name] = true
}

// CheckLabels validates user-written labels and jumps against Second Life's
// label-scoping rules (https://wiki.secondlife.com/wiki/Jump) before any
// optimization runs:
//
//   - A jump may only target a label in the same or an ENCLOSING scope.
//     Jumping to a label that does not exist, or that lives only in a
//     sibling/nested block, is a compile error in SL.  elslc must diagnose
//     it rather than silently emit garbage: the Sweep pass resolves a jump
//     target with a parent-ward scope lookup and silently gives up when the
//     lookup fails, which both emits the unresolved jump verbatim and marks the
//     code after it -- including, for a nested target, the very block holding
//     the target label -- as unreachable.
//
//   - Label names are scoped to the whole event or function: two labels with
//     the same name anywhere in one body are a compile error in SL, even in
//     disjoint blocks.  The parser only rejects a redeclaration within a single
//     block scope, so duplicates in sibling blocks otherwise slip through and
//     are emitted verbatim.
//
//     VERIFIED IN-WORLD 2026-07-27.  A script with `@L` in a nested block and
//     `@L` after it fails to save in SL; the identical script with the second
//     label renamed saves and runs, as does the same name reused in a DIFFERENT
//     body (a function and an event).  So the rule is per body, exactly as
//     implemented.  lslcomp accepts the duplicate and is WRONG here -- an audit
//     lead (P1) that rested on it proposed narrowing this check to the block,
//     which would have shipped scripts SL refuses to compile.  Do not narrow it
//     again without an in-world probe (verify-labelscope1/2.lsl).
//
// A jump's parent-ward scope lookup (t.yy.Lookup) mirrors SL's "same or
// enclosing scope" rule exactly: it succeeds for every legal jump and fails for
// every illegal one.  A name that resolves to a non-label source (e.g. a global
// variable that shares the jump's name) is likewise not a valid jump target.
//
// Runs in Translate, after BasicChecks and before FixBreaks/FixContinues
// introduce their compiler-generated jumps and labels (correct by construction,
// and not yet present here, so no false positives).
func (s *Script) CheckLabels() {
	defer s.TraceIn()()
	defer s.bailOnFailure()

	check := func(body *Block) {
		if body == nil {
			return
		}
		seen := map[string]bool{}
		body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			switch t := n.(type) {
			case *Label:
				if seen[t.Name] {
					t.yy.Errorf(E1024, "duplicate label %s in one event or function", t.Name)
				}
				seen[t.Name] = true
			case *Jump:
				src := t.yy.Lookup(t.Name)
				if src == nil {
					t.yy.Errorf(E3016, "jump target %s not found in this or an enclosing scope", t.Name)
					return true
				}
				if _, ok := src.Node.(*Label); !ok {
					t.yy.Errorf(E3017, "jump target %s is not a label", t.yy.nanName(t.Name, src))
				}
			}
			return true
		})
	}

	// Jumps and labels only live inside function and event bodies; process each
	// body on its own and do not descend into it from the outer walk.
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			check(t.Body)
			return false
		case *Event:
			check(t.Body)
			return false
		}
		return true
	})
}

// isExecutable reports whether s is a real statement for fall-through scanning.
// Empty and no-op statements are skipped when looking for the statement that a
// fall-through reaches; everything else counts -- including a Label, which is
// exactly what a redundant jump may fall through to.
func isExecutable(s Statement) bool {
	switch s.(type) {
	case *EmptyStatement, *NoStatement:
		return false
	}
	return true
}

// fallThrough returns the statement that execution reaches when stmt -- assumed
// to be the last executable statement of its block -- falls through instead of
// transferring control elsewhere.  It walks outward through the parent chain:
// leaving a block lands on that block's next executable statement; leaving an
// if's then- or else-branch lands after the whole if (the sibling branch is
// never the fall-through successor).  It returns nil when fall-through does not
// reach a sibling statement -- i.e. it would loop back through an enclosing
// for/while/do or return from the enclosing function or event body.
//
// This is what lets Optimize1 drop a jump whose target label is its true
// fall-through successor even when the jump is buried several blocks deep -- for
// example the last statement of each arm of an if/else cascade whose successor
// is that label (see test/jump.lsl).
func fallThrough(stmt Statement) Statement {
	var n Node = stmt
	for {
		switch p := n.Parent().(type) {
		case *Block:
			i := 0
			for ; i < len(p.Statements) && Node(p.Statements[i]) != n; i++ {
			}
			for i++; i < len(p.Statements); i++ {
				if isExecutable(p.Statements[i]) {
					return p.Statements[i]
				}
			}
			n = p // stmt was the block's last statement; leave the block.
		case *If:
			n = p // leaving either branch leaves the whole if.
		default:
			// A loop body (control loops back), a function/event body
			// (control returns), or a detached node: no sibling label.
			return nil
		}
	}
}

// atBodyTail reports whether stmt sits at the tail of its enclosing function
// or event body -- i.e. nothing executable runs between it and the body's end,
// so control reaching (or falling past) stmt is equivalent to returning.  It
// walks outward like fallThrough but, rather than seeking a sibling successor,
// it succeeds only on reaching a *Function or *Event body (control falls off
// the end, which returns).  Any executable statement after stmt, or a loop
// ancestor (control loops back), means stmt is not at the body tail.
func atBodyTail(stmt Node) bool {
	n := stmt
	for {
		switch p := n.Parent().(type) {
		case *Block:
			i := 0
			for ; i < len(p.Statements) && Node(p.Statements[i]) != n; i++ {
			}
			for i++; i < len(p.Statements); i++ {
				if isExecutable(p.Statements[i]) {
					return false // executable code follows stmt
				}
			}
			n = p // stmt was the block's last statement; leave the block.
		case *If:
			n = p // leaving either branch leaves the whole if.
		case *Function, *Event:
			return true // fell off the body end -- a return
		default:
			return false // loop body (loops back) or detached node
		}
	}
}

// JumpToReturn converts `jump L` into `return;` when reaching label L is
// equivalent to returning -- L sits at the tail of the enclosing void function
// or event body (see atBodyTail).  ElideDeadLabels (next in the optimize loop)
// reaps L once its last jump is gone.
//
// The in-loop jump removal (Optimize1, via fallThrough) deliberately stops at a
// function/event body, so a jump whose target is the body's end-label -- with
// code between the jump and the label, or buried in an if branch -- is otherwise
// left in place.  This pass handles that case.  Restricted to void context: a
// bare `return;` is invalid in a value-returning function, and falling off the
// end of one yields a default value rather than an explicit return, so the
// rewrite would be unsound there.
func (s *Script) JumpToReturn() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	reparent(s) // labelReturns walks Parent(); make the pointers current

	convert := func(body *Block) {
		if body == nil {
			return
		}
		// Collect the names of labels that sit at the body tail.
		tail := map[string]bool{}
		body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if lbl, ok := n.(*Label); ok && atBodyTail(lbl) {
				tail[lbl.Name] = true
			}
			return true
		})
		if len(tail) == 0 {
			return
		}
		body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if j, ok := n.(*Jump); ok && tail[j.Name] {
				Replace(j, &Return{yy: j.yy})
				s.changed = true
			}
			return true
		})
	}

	// Jumps and labels only live inside function and event bodies; process each
	// body on its own and do not descend into it from the outer walk.
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			if t.Return == 0 { // void functions only
				convert(t.Body)
			}
			return false
		case *Event:
			convert(t.Body) // events are always void
			return false
		}
		return true
	})
}

// ElideTailReturns removes a bare `return;` that sits at the tail of a void
// function or event body (see atBodyTail): control falls off the body's end,
// which returns, so the explicit return is a no-op that wastes bytes.  Such
// returns arise from lowering -- e.g. a switch whose case body is just
// `return` lowers to an if/else cascade with `return;` in one arm -- and from
// JumpToReturn converting a jump whose site was already at the body tail.
//
// Restricted to void context like JumpToReturn: falling off the end of a
// value-returning function yields a default value rather than an explicit
// return, so only a void body's tail return is a pure no-op (a bare `return;`
// cannot appear in a value-returning function anyway).
//
// The elided slot must stay printable: inside a *Block the return becomes a
// NoStatement (prints as nothing, like other elisions), but a return that is
// itself an if branch becomes an EmptyStatement (prints as ";"), since a
// branch that prints as nothing would emit unparseable LSL.  Rewrite then
// drops an else branch reduced to an EmptyStatement or an all-elided block.
func (s *Script) ElideTailReturns() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	reparent(s) // atBodyTail walks Parent(); make the pointers current

	elide := func(body *Block) {
		if body == nil {
			return
		}
		body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			r, ok := n.(*Return)
			if !ok || r.Expr != nil || !atBodyTail(r) {
				return true
			}
			switch r.Parent().(type) {
			case *Block:
				Replace(r, &NoStatement{yy: r.yy})
				s.changed = true
			case *If:
				Replace(r, &EmptyStatement{yy: r.yy})
				s.changed = true
			}
			return true
		})
	}

	// Returns only live inside function and event bodies; process each body on
	// its own and do not descend into it from the outer walk.
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			if t.Return == 0 { // void functions only
				elide(t.Body)
			}
			return false
		case *Event:
			elide(t.Body)
			return false
		}
		return true
	})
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

// stmtMustTerminate reports whether execution of n unconditionally transfers
// control away (via return or jump) so control can never fall through to the
// statement immediately following n.  Unlike returns() in optimize-check.go,
// loops return false because they may execute zero times or break out; unlike
// stmtTerminates() in cilcost.go, Jump returns true because a jump never falls
// through at runtime.
func stmtMustTerminate(n Node) bool {
	if n == nil {
		return false
	}
	switch s := n.(type) {
	case *Return, *IReturn, *Jump:
		return true
	case *AStatement:
		return stmtMustTerminate(s.Node)
	case *Block:
		if tail := blockTail(s); tail != nil {
			return stmtMustTerminate(tail)
		}
		return false
	case *If:
		return s.Else != nil && stmtMustTerminate(s.Body) && stmtMustTerminate(s.Else)
	}
	return false
}

// UnwrapTerminatingElse removes redundant `else` branches from `if` statements
// whose `then` branch unconditionally terminates (via return or jump):
//
//	if (c) { ...; return x; } else { B }  ->  if (c) { ...; return x; } B
//
// In Second Life Mono, an if/else whose branches both terminate triggers method
// migration (+269B base + per-slot migration state + 24B cilReturnElsePenalty),
// costing ~372-388B on non-migrating value-returning functions (including every
// value-returning $switch cascade) and ~18-24B on already-migrating functions.
// Even when the else branch does not return, dropping `else` removes the
// unconditional branch at the end of `then` and exposes the else statements to
// sibling-level passes.
//
// Scope safety: when Else is a *Block that declares local variables (or a bare
// VariableDecl), its braces are preserved so its declarations do not widen into
// the enclosing scope.  SL Mono accepts a block-wrapped tail statement without
// triggering migration.
//
// Runs after ElideTailReturns so a void function's `if (c) { a(); return; }
// else { b(); }` has its redundant tail `return;` elided first rather than
// pinning the `return;` by unwrapping `else`.
func (s *Script) UnwrapTerminatingElse() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()

	// Repeat until fixpoint so an `if ... else if ... else ...` cascade
	// flattens in a single pass call without needing N outer loop iterations.
	for {
		var targets []*If
		s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			ifNode, ok := n.(*If)
			if !ok || ifNode.Else == nil {
				return true
			}
			if stmtMustTerminate(ifNode.Body) {
				targets = append(targets, ifNode)
				// Do not descend into ifNode's children in this round:
				// unwrapping ifNode may move an `else if` into the parent
				// block so the next round unwraps it directly without a
				// wrapper block.
				return false
			}
			return true
		})
		if len(targets) == 0 {
			break
		}
		for _, ifNode := range targets {
			if ifNode.Else == nil {
				continue
			}
			elseStmt := ifNode.Else
			ifNode.Else = nil
			repl := []Statement{ifNode}
			switch eb := elseStmt.(type) {
			case *EmptyStatement, *NoStatement:
				// Empty else branch: simply drop it.
			case *Block:
				if !blockDeclares(eb) {
					repl = append(repl, eb.Statements...)
				} else {
					repl = append(repl, eb)
				}
			case *AStatement:
				if _, isDecl := eb.Node.(*VariableDecl); isDecl {
					repl = append(repl, &Block{yy: eb.yy, Statements: []Statement{eb}})
				} else {
					repl = append(repl, eb)
				}
			default:
				if st, ok := elseStmt.(Statement); ok {
					repl = append(repl, st)
				} else {
					repl = append(repl, &AStatement{yy: elseStmt.YY(), Node: elseStmt})
				}
			}
			spliceStatement(ifNode, repl)
			s.changed = true
		}
	}
}

// tailJumpOf extracts a trailing `*Jump` from an `if` then-branch.
// It returns:
//   - j: the trailing Jump node (nil if the branch does not end in a Jump)
//   - ownerBlock: the *Block containing j (nil if body itself is *Jump)
//   - jIdx: index of j in ownerBlock.Statements
//   - emptyWithoutJump: true if removing j leaves no executable statements
func tailJumpOf(body Node) (j *Jump, ownerBlock *Block, jIdx int, emptyWithoutJump bool) {
	switch b := body.(type) {
	case *Jump:
		return b, nil, -1, true
	case *Block:
		lastIdx := -1
		for idx := len(b.Statements) - 1; idx >= 0; idx-- {
			if isExecutable(b.Statements[idx]) {
				lastIdx = idx
				break
			}
		}
		if lastIdx < 0 {
			return nil, nil, -1, false
		}
		jmp, ok := b.Statements[lastIdx].(*Jump)
		if !ok {
			return nil, nil, -1, false
		}
		hasOtherExec := false
		for idx := 0; idx < lastIdx; idx++ {
			if isExecutable(b.Statements[idx]) {
				hasOtherExec = true
				break
			}
		}
		return jmp, b, lastIdx, !hasOtherExec
	}
	return nil, nil, -1, false
}

// stmtsHaveLabel reports whether any statement in stmts contains a *Label node
// anywhere in its subtree.
func stmtsHaveLabel(stmts []Statement) bool {
	found := false
	for _, st := range stmts {
		if found {
			break
		}
		st.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if found {
				return false
			}
			if _, ok := n.(*Label); ok {
				found = true
				return false
			}
			return true
		})
	}
	return found
}

// declsUsedIn reports whether any top-level VariableDecl directly in declStmts
// is referenced by an LValue anywhere in afterStmts.
func declsUsedIn(declStmts, afterStmts []Statement) bool {
	if len(afterStmts) == 0 {
		return false
	}
	declared := map[*Source]bool{}
	for _, st := range declStmts {
		if as, ok := st.(*AStatement); ok {
			if vd, ok2 := as.Node.(*VariableDecl); ok2 && vd.Source != nil {
				declared[vd.Source] = true
			}
		}
	}
	if len(declared) == 0 {
		return false
	}
	used := false
	for _, st := range afterStmts {
		if used {
			break
		}
		st.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if used {
				return false
			}
			if lv, ok := n.(*LValue); ok && lv.Source != nil && declared[lv.Source] {
				used = true
				return false
			}
			return true
		})
	}
	return used
}

// JumpToElse converts structured forward conditional jumps into `else` blocks:
//
//	if (c) { A; jump L; } B; @L;   ->   if (c) { A; } else { B; } @L;
//	if (c) { jump L; } B; @L;      ->   if (c) ; else { B; } @L;
//
// Rewrite immediately after this pass folds `if (c) ; else { B; }` into
// `if (!c) { B; }` (for all non-key conditions) and ElideDeadLabels reaps `@L`
// once no jumps remain.
//
// Also handles nested fall-through: when `@L` is not in the same block as the
// `if`, but `fallThrough(blk)` is `@L`, `B` is the remainder of `blk` after
// the `if`.
//
// In SL Mono, `if/else` has the exact same bytecode size as `if/jump` (0B diff,
// verified via slbench even when `B` ends in `return`), while eliminating jumps
// unlocks MergeVars, ElideDeadInits, SubstituteSingleUseTemps, and ReorderDecls
// (all of which bail on `hasJump(body)`).  This covers both `$continue` labels
// in loops and early-return jumps synthesized by `auto-inline`.
//
// Safety:
//   - Only fires when `ifNode.Else == nil` (guaranteed after
//     UnwrapTerminatingElse).
//   - `B` must contain at least one executable statement (empty `B` is handled
//     by Optimize1's fall-through jump drop).
//   - `B` must contain no `*Label` anywhere in its subtree (moving a label into
//     a nested `else` block would break any jump from outside `B`, as LSL
//     forbids jumping into nested blocks).
//   - No local variable declared directly in `B` may be referenced after `@L`
//     (moving `B` into `else` narrows its scope to `else`).
//   - Strictly monotone: every firing deletes a `*Jump` node, so it cannot
//     oscillate with UnwrapTerminatingElse.
func (s *Script) JumpToElse() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()

	processBody := func(body *Block) {
		if body == nil {
			return
		}
		// Walk DepthFirst so inner blocks convert and simplify first.
		body.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
			blk, ok := n.(*Block)
			if !ok {
				return true
			}
			// Scan backwards so a chain of `if (c1) { A1; jump L; } if (c2)
			// { A2; jump L; } E; @L;` folds cleanly into nested else-blocks.
			for i := len(blk.Statements) - 1; i >= 0; i-- {
				ifNode, ok := blk.Statements[i].(*If)
				if !ok || ifNode.Else != nil {
					continue
				}
				tailJump, ownerBlk, jIdx, emptyWithoutJump := tailJumpOf(ifNode.Body)
				if tailJump == nil {
					continue
				}
				targetName := tailJump.Name

				// Locate @targetName later in blk, or as fallThrough(blk).
				k := -1
				for j := i + 1; j < len(blk.Statements); j++ {
					if lbl, ok := blk.Statements[j].(*Label); ok && lbl.Name == targetName {
						k = j
						break
					}
				}
				if k < 0 {
					if ft, ok := fallThrough(blk).(*Label); ok && ft.Name == targetName {
						k = len(blk.Statements)
					} else {
						continue
					}
				}

				between := blk.Statements[i+1 : k]
				hasExec := false
				for _, st := range between {
					if isExecutable(st) {
						hasExec = true
						break
					}
				}
				if !hasExec {
					continue
				}
				if stmtsHaveLabel(between) {
					continue
				}
				if k < len(blk.Statements) && declsUsedIn(between, blk.Statements[k+1:]) {
					continue
				}

				// Perform rewrite: remove trailing jump and move `between` into else.
				elseStmts := append([]Statement(nil), between...)
				elseBlk := &Block{yy: ifNode.yy, Statements: elseStmts}
				if emptyWithoutJump {
					ifNode.Body = &EmptyStatement{yy: ifNode.yy}
				} else {
					ownerBlk.Statements[jIdx] = &NoStatement{yy: tailJump.yy}
				}
				ifNode.Else = elseBlk
				blk.Statements = append(blk.Statements[:i+1], blk.Statements[k:]...)
				reparent(blk)
				s.changed = true
				s.needsReparent = true
			}
			return true
		})
	}

	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			processBody(t.Body)
			return false
		case *Event:
			processBody(t.Body)
			return false
		}
		return true
	})
}

// switchSurvived is the panic value FixBreaks' *Switch arm raises.  It is a TYPE
// rather than the string "There should be no switches" it used to raise, for the
// reasons breakSurvived gives: nothing in this package recovers it, so it
// arrives at Translate's `default:` arm and is re-raised as a genuine crash, and
// a raw string cannot be told apart from an unrelated panic carrying the same
// text.  Reaching the arm is a COMPILER BUG.
//
// # Why the arm is an assert and not a fall-through
//
// Not because the climb would bind the $break wrongly: a $switch does not
// capture $break (Switch.Expand), so climbing past it to the enclosing loop is
// exactly what the language says should happen, and deleting the arm would give
// the right answer for the $break.  It would give it inside a tree that is
// already broken, though -- a *Switch this far down is one that
// ExpandSwitchAndSlice did not expand and CheckSwitchesAndSlices did not refuse,
// and it has no lowering left to reach, so whatever is emitted for it is wrong
// whatever the $break does.  The assert names that bug here, at the first pass
// that can see it, instead of letting it print as "Switch statement was found".
//
// # Why it cannot be reached
//
// Two independent fatal checks stand between the last *Switch and this pass, and
// Translate runs them in this order (Script.Translate):
//
//   - ExpandSwitchAndSlice replaces every *Switch with its expansion.  Its one
//     non-replacing path -- a *Switch whose parent is not a *Block -- reports
//     E7016 and leaves the node alone; E7016 sets lex.fatal, so that pass's own
//     deferred bailOnFailure raises bail at its end and Translate returns false.
//     Optimize never runs and neither does FixBreaks.
//   - CheckSwitchesAndSlices runs immediately before FixBreaks and reports E7008
//     "unexpanded switch" for any *Switch still in the tree, which bails the same
//     way.  So even a *Switch that ExpandSwitchAndSlice failed to replace
//     WITHOUT reporting (Replace's own failure reports E7035, but the return
//     value is dropped at that call site) is caught one line before this pass.
//
// Nothing mints a *Switch in between: the constructors are the grammar's
// `$switch` production, long past by then, and Clone, whose callers between the
// two are ExpandLeftToRight and the Check* passes -- none of which can clone a
// node that no longer exists.
//
// Nothing hides one from the walk either, and the argument is cheaper here than
// it was for breakSurvived: ExpandSwitchAndSlice, CheckSwitchesAndSlices and
// FixBreaks all walk with s.Walk from the Script root, so the three see exactly
// the same set of nodes.  A *Switch this pass can reach is one the other two
// could reach as well.
//
// Measured as well as argued, the same way breakSurvived was: an instrumented
// build that counts *Switch nodes in the tree at FixBreaks entry, and reports
// instead of panicking in the arm, saw zero of both over the whole ./script
// suite (13457 compiles) and over the 984 files of the src.lsl
// corpus (865 of which reach FixBreaks).
type switchSurvived struct{ at yySymType }

// Error makes the crash say what happened; Go prints a panic value's Error()
// when it has one, rather than the bare value.
func (s switchSurvived) Error() string {
	return fmt.Sprintf("internal error: %s:%d:%d: a $break inside an unexpanded "+
		"$switch reached FixBreaks; ExpandSwitchAndSlice replaces every $switch "+
		"and CheckSwitchesAndSlices refuses any that is left, so this is a "+
		"compiler bug", s.at.file, s.at.line, s.at.column)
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
				s.warnCaseBreak(b)
				if t.Label == "" {
					t.Label = s.yy.lex.nextLabel()
					changed = true
				}
				Replace(b, &Jump{yy: b.yy, Name: t.Label})
				return true
			case *Do:
				s.warnCaseBreak(b)
				if t.Label == "" {
					t.Label = s.yy.lex.nextLabel()
					changed = true
				}
				Replace(b, &Jump{yy: b.yy, Name: t.Label})
				return true
			case *While:
				s.warnCaseBreak(b)
				if t.Label == "" {
					t.Label = s.yy.lex.nextLabel()
					changed = true
				}
				Replace(b, &Jump{yy: b.yy, Name: t.Label})
				return true
			case *Switch:
				// Unreachable; see switchSurvived for the proof, for why this
				// is a panic rather than a diagnostic, and for why the arm
				// cannot simply be deleted.
				panic(switchSurvived{at: b.yy})
			}
		}
		msg := "$break not in for, do, or while"
		if b.CaseOf != "" {
			// The climb found no loop and this $break ends a case, so it is the
			// C idiom, and the bare text sent its author looking for a
			// for/do/while they never wrote (C65).  Name the switch they DID
			// write, and the remedy: no switch mode has fall-through, so a case
			// ends by itself and the $break is not doing anything the code
			// needs.  One Errorf and not two: a diagnostic code names ONE
			// origin (TestDiagnosticCodes), and this is one refusal with two
			// spellings, not two refusals.
			msg += "; the " + b.CaseOf + " around it does not capture $break" +
				" -- a case ends by itself, so delete the $break"
		}
		b.yy.Errorf(E4040, "%s", msg)
		return true
	})
}

// warnCaseBreak reports W9208 for a $break that FixBreaks has just bound to a
// loop and that Switch.Expand marked as written in a case body (Break.CaseOf).
//
// That shape compiles, and what it does is not what a C programmer wrote it to
// do: it leaves the LOOP, skipping every statement between the end of the switch
// and the end of the loop body, where in C it would have left the switch alone
// and carried on.  It is the half of C65 that says nothing today, and the more
// dangerous half -- the other one is at least a compile error.
//
// Said here rather than in Switch.Expand because here is where the binding is
// actually made: the mark says "this is a case $break", the climb says "and it
// reaches a loop", and only the two together are worth a line.  A $break in a
// loop nested inside a case is never marked, so it never warns; nor does one
// with no loop at all, which is the E4040 above and needs no second opinion.
//
// #pragma no-warn silences it like any other, which is how "I meant to leave the
// loop" is written -- eLSL has no labelled break to say it in the code.
func (s *Script) warnCaseBreak(b *Break) {
	if b.CaseOf == "" || s.lexer.warnSuppressed(b.yy.file, b.yy.line) {
		return
	}
	s.lexer.Warnf(W9208, "%s:%d: this $break is in a case of the %s around it, "+
		"so it leaves the enclosing loop, not the %s -- a case ends by itself, "+
		"so delete the $break unless leaving the loop is what you meant",
		b.yy.file, b.yy.line, b.CaseOf, b.CaseOf)
}
