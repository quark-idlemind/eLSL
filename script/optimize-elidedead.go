package script

// ElideDeadInits removes dead initial values from body-level VariableDecl
// nodes when the initial value is overwritten before being read.
//
// Algorithm: for each body-level VariableDecl D with a side-effect-free
// initializer (or no initializer), scan forward through body.Statements
// for the first read or write of D's variable.  If the first occurrence is
// a write-only, body-level simple assignment W (i.e. VariableStatus returns
// VAssigned), and W's RHS is "transportable" to D's position, D's
// initializer is replaced with W's RHS and W is removed.
//
// "Transportable" means:
//   - W's RHS has no side effects
//   - Every variable referenced by W's RHS is either a parameter/global
//     (not in the body-level declIdx map) or is declared before D in the body
//   - None of those referenced variables have been written in
//     body.Statements[D+1 .. W-1]
//
// A successful fold is retried on the SAME declaration, because folding W into
// D leaves D holding an initializer that a THIRD statement may in turn
// overwrite before any read:
//
//	string b;  b = "\n ";  b = "";       // two dead stores in a row
//
// Folding the first store gives `string b = "\n "; b = "";`, which is the very
// shape this pass exists to collapse -- and used to be left for a second
// compile to find, one store per compile (C51).  Retrying costs nothing (each
// fold removes a statement, so the retry loop is bounded by the body length)
// and it is the same transform with the same guards, not a wider one: the
// initializer being discarded on the second round is one this pass itself just
// transported, so it is already known to be side-effect free.
//
// Bodies containing jump statements are skipped (as in MergeVars/ReorderDecls)
// because a goto can bypass a declaration, invalidating the analysis.
func (s *Script) ElideDeadInits() {
	defer s.TraceIn()()
	defer s.bailOnFailure()

	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		var body *Block
		switch fn := n.(type) {
		case *Function:
			if fn.Body == nil {
				return true
			}
			body = fn.Body
		case *Event:
			if fn.Body == nil {
				return true
			}
			body = fn.Body
		default:
			return true
		}

		if hasJump(body) {
			return true
		}

		// Every block, not just the top-level one.  The analysis is
		// block-local -- declIdx, the forward scan and writtenSinceD are all
		// built from one block's own statements -- so a nested block is the
		// same problem, and running only the outermost left `string __v;
		// __v = expr;` split in place wherever an inlined call landed inside
		// an if, a loop or a lowered switch (S23).
		//
		// An outer-block local read by W's RHS is not in the inner block's
		// declIdx, so isTransportable treats it like a parameter: in scope at
		// D, which is right, since D is inside the block the outer
		// declaration encloses.  Writes to it between D and W are still seen,
		// because absent a jump -- and hasJump above rules those out for the
		// whole function -- the statements between D and W in this block are
		// all the code that runs between them.
		for _, b := range blocksIn(body) {
			if elideDeadInitsBody(b) {
				changed = true
				s.needsReparent = true
			}
		}
		return true
	})
}

// blocksIn returns n's block subtree, outermost first: n itself when it is a
// *Block, then every *Block nested anywhere inside it.  Collected up front
// because the caller rewrites the Statements slices it hands back.
func blocksIn(n Node) []*Block {
	var blocks []*Block
	n.Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
		if b, ok := inner.(*Block); ok {
			blocks = append(blocks, b)
		}
		return true
	})
	return blocks
}

// elideDeadInitsBody applies dead-init elision to one function/event body.
// Returns true if any change was made.
func elideDeadInitsBody(body *Block) bool {
	// Build declIdx: UID -> statement index for body-level VariableDecls.
	// isTransportable uses this to confirm that variables referenced by
	// W's RHS are already in scope at D's position.
	declIdx := map[UniqueID]int{}
	for i, stmt := range body.Statements {
		as, ok := stmt.(*AStatement)
		if !ok {
			continue
		}
		vd, ok2 := as.Node.(*VariableDecl)
		if !ok2 {
			continue
		}
		if vd.Source != nil {
			declIdx[vd.Source.Uid] = i
		}
	}

	changed := false
	for i := 0; i < len(body.Statements); i++ {
		as, ok := body.Statements[i].(*AStatement)
		if !ok {
			continue
		}
		vd, ok2 := as.Node.(*VariableDecl)
		if !ok2 {
			continue
		}
		src := vd.Source
		if src == nil || src.IsParameter || src.Referenced || vd.StructName != "" {
			continue
		}
		// Keep folding into THIS declaration for as long as the statement
		// that follows it is another dead store (C51).  Every round is a
		// fresh, full analysis -- the forward scan, the writtenSinceD set and
		// the side-effect check are all recomputed against the rewritten body
		// -- so nothing is carried over from the previous fold.
		for elideOneDeadInit(body, i, vd, src, declIdx) {
			changed = true
		}
	}
	return changed
}

// elideOneDeadInit performs at most one dead-init fold for the body-level
// VariableDecl at body.Statements[declI] (vd, declaring src).  It returns true
// if it folded a following store into vd and removed that store.
func elideOneDeadInit(body *Block, declI int, vd *VariableDecl, src *Source, declIdx map[UniqueID]int) bool {
	// Skip when D's initializer has side effects: removing it would drop
	// a required evaluation (e.g. integer a = foo(); a = 6; must still
	// call foo()).
	if vd.Value != nil && hasSideEffect(vd.Value) {
		return false
	}

	// Scan forward for the first read or write of src.Uid.
	writtenSinceD := map[UniqueID]bool{}
	callWroteGlobals := false
	interveningSideEffect := false
	for wi := declI + 1; wi < len(body.Statements); wi++ {
		stmt := body.Statements[wi]
		switch stmt.VariableStatus(src.Uid) {
		case VIgnored:
			// Accumulate writes made by this intermediate statement so
			// isTransportable can verify W's RHS hasn't been invalidated.
			// A call can write globals collectWriteTargets cannot see, so
			// track those separately.
			collectWriteTargets(stmt, writtenSinceD)
			if !callWroteGlobals && stmtHasGlobalWritingCall(stmt) {
				callWroteGlobals = true
			}
			if !interveningSideEffect && stmtHasObservableEffect(stmt) {
				interveningSideEffect = true
			}
			continue

		case VAssigned:
			// First occurrence is a write-only assignment.  Only proceed
			// when it is a direct body-level simple assignment:
			//   src = rhs
			was, ok3 := stmt.(*AStatement)
			if !ok3 {
				return false
			}
			bin, ok4 := was.Node.(*Binop)
			if !ok4 || bin.Op != '=' {
				return false
			}
			lv, ok5 := bin.Left.(*LValue)
			if !ok5 || lv.Source != src {
				return false
			}
			rhs := bin.Right
			// RHS with side effects cannot be moved to an earlier position
			// (reordering may change observable behaviour).
			if hasSideEffect(rhs) {
				return false
			}
			// A NoSideEffect call (such as llLinksetDataRead or llGetPos)
			// can still observe world or global state mutated by an
			// intervening statement; do not hoist it across one.
			if interveningSideEffect && containsCall(rhs) {
				return false
			}
			if !isTransportable(rhs, declI, declIdx, writtenSinceD, callWroteGlobals) {
				return false
			}
			// Replace D's initializer with rhs and remove W.
			vd.Value = rhs.Clone().(Expression)
			body.Statements = append(
				body.Statements[:wi],
				body.Statements[wi+1:]...,
			)
			// Shift declIdx for declarations that were after wi.
			for uid, idx := range declIdx {
				if idx > wi {
					declIdx[uid] = idx - 1
				}
			}
			return true

		default:
			// VReferenced or VPartial: variable is read before it is
			// unconditionally written; cannot elide the initializer.
			return false
		}
	}
	return false
}

// stmtHasObservableEffect reports whether stmt may modify state observable by
// a NoSideEffect call (world state via side-effecting builtins, globals, etc.).
// A local variable declaration whose initializer is side-effect-free only binds
// a fresh local and cannot alter state visible to any call.
func stmtHasObservableEffect(stmt Statement) bool {
	if as, ok := stmt.(*AStatement); ok {
		if vd, ok2 := as.Node.(*VariableDecl); ok2 {
			return vd.Value != nil && hasSideEffect(vd.Value)
		}
	}
	return hasSideEffect(stmt)
}

// writeTargetUID returns the UniqueID of the variable mutated by a write
// target expression: either a direct *LValue (`x`) or a vector/rotation
// component expression (`v.x`).  Used by both collectWriteTargets and
// foldStmtWritesUID so every write-tracking pass treats component assignments
// and component increments/decrements uniformly as writes to the base variable.
func writeTargetUID(expr Expression) (UniqueID, bool) {
	switch t := unwrapExpr(expr).(type) {
	case *LValue:
		if t.Source != nil {
			return t.Source.Uid, true
		}
	case *Binop:
		if t.Op == '.' {
			if lv, ok := unwrapExpr(t.Left).(*LValue); ok && lv.Source != nil {
				return lv.Source.Uid, true
			}
		}
	}
	return UniqueID{}, false
}

// collectWriteTargets records all variables written anywhere inside n into
// the written map.  This covers writes inside nested blocks, loops, etc.,
// including vector/rotation component writes (`v.x = ...`, `v.x += ...`,
// `v.x++`, `++v.x`).
func collectWriteTargets(n Node, written map[UniqueID]bool) {
	n.Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
		switch t := inner.(type) {
		case *Binop:
			if assignment[t.Op] {
				if uid, ok := writeTargetUID(t.Left); ok {
					written[uid] = true
				}
			}
		case *Postfix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				if uid, ok := writeTargetUID(t.Left); ok {
					written[uid] = true
				}
			}
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				if uid, ok := writeTargetUID(t.Right); ok {
					written[uid] = true
				}
			}
		}
		return true
	})
}

// isTransportable reports whether expr can safely be evaluated at the
// position of body.Statements[declI] (i.e. hoisted from its current
// location without changing program semantics).
//
// Conditions (caller must have already verified no side effects):
//   - Every LValue in expr is either not a body-level local (parameter or
//     global), or is declared at body-statement index < declI.
//   - None of those LValues appears in writtenSinceD (meaning they have not
//     been written between D and the write statement W).
//   - When callWroteGlobals is set (a statement between D and W contains a
//     call that may write globals), expr must not read any global -- the
//     syntactic writtenSinceD set cannot see writes made inside a callee.
func isTransportable(expr Expression, declI int, declIdx map[UniqueID]int, writtenSinceD map[UniqueID]bool, callWroteGlobals bool) bool {
	ok := true
	expr.Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
		if !ok {
			return false
		}
		lv, isLV := inner.(*LValue)
		if !isLV {
			return true
		}
		if lv.Source == nil {
			return true
		}
		// Modified between D and W?
		if writtenSinceD[lv.Source.Uid] {
			ok = false
			return false
		}
		// Possibly modified by an intervening call?
		if callWroteGlobals && isGlobalVar(lv) {
			ok = false
			return false
		}
		// Declared at or after D in the body (not yet in scope at D)?
		if idx, inBody := declIdx[lv.Source.Uid]; inBody && idx >= declI {
			ok = false
			return false
		}
		return true
	})
	return ok
}
