package script

// FoldWriteChains folds local variables whose value is fully determined by a
// constant initial value followed by a sequence of self-modifying statements
// (++/--, +=/-=/*=, field assignment, etc.) with constant operands.
//
// If the variable has exactly one block of "real" reads (uses where the value
// is actually consumed) and all preceding accesses are pure constant-computable
// writes, the final value is computed at compile time, substituted at every
// read site, and all write statements (including the declaration) are elided.
func (s *Script) FoldWriteChains() {
	defer s.TraceIn()()
	if s.lexer.pragmas["no-elide"] {
		return
	}
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()
	// FoldStructInit, which runs earlier in the loop, moves an expression and
	// leaves its parent stale.  Replace would then patch the statement it came
	// from, and the live read would outlast its declaration.
	s.reparentIfNeeded()

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		block, ok := n.(*Block)
		if !ok || !notGlobal(block) {
			return true
		}
		for i, stmt := range block.Statements {
			aStmt, ok := stmt.(*AStatement)
			if !ok {
				continue
			}
			decl, ok := aStmt.Node.(*VariableDecl)
			if !ok || decl.Source == nil {
				continue
			}
			var initVal Expression
			if decl.Value != nil {
				initVal = constEval(decl.Value)
			} else {
				initVal = foldDefaultVal(decl.yy, decl.Type)
			}
			if initVal == nil || !isConstant(initVal) {
				// Non-constant list variable: inline at the single read site
				// when the initializer is side-effect-free and all variables it
				// references are single-write (stable across the function).
				if decl.Type == LIST && decl.Value != nil && !hasSideEffect(decl.Value) {
					if s.tryFoldNonConstList(decl.Source, decl.Value, block.Statements[i+1:], aStmt) {
						changed = true
					}
				}
				continue
			}
			// An integer-valued initializer of a float variable (e.g.
			// `float f = 5;` or `float f = 1+1;`) is an IntConstant -- a genuine
			// integer in a float slot, NOT a mathFloat narrowing (floatTypeObserved
			// prevents narrowing float-decl inits).  Restore the float type before
			// folding so the value stays float and a later (string) cast yields
			// "N.NNNNNN" rather than "N".  The decl is a float32 SLOT, so what
			// is folded onward is the narrowed value (floatSlotConst): SL's
			// store rounds `float f = 16777217;` to 16777216.0 (D46/M6).
			if decl.Type == FLOAT {
				if ic, ok2 := initVal.(*IntConstant); ok2 {
					initVal = floatSlotConst(ic)
				}
			}
			if s.tryFoldChain(decl.Source, initVal, block.Statements[i+1:], aStmt) {
				changed = true
			}
		}
		return true
	})
}

// foldDefaultVal returns the LSL default value for a given type.
func foldDefaultVal(yy yySymType, typ KeyWord) Expression {
	// A fresh node per slot: one *FloatConstant shared by X, Y and Z would
	// have three parents and one .parent field ("One node, one parent",
	// OptimizerSafety.md).  DEFENSIVE here rather than a fixed bug -- this
	// value is a scratch value tryFoldChain evaluates against, and both places
	// that put it into the tree Clone() it first, so no shared node reaches an
	// AST today.  A future substitution that skipped the clone would inherit
	// one; building it unshared costs nothing and removes the question.
	zero := func() Expression { return &FloatConstant{yy: yy, Val: 0} }
	switch typ {
	case INTEGER:
		return &IntConstant{yy: yy, Val: 0}
	case FLOAT:
		return zero()
	case STRING:
		return &StringConstant{yy: yy, Val: ""}
	case VECTOR:
		return &Vector{yy: yy, X: zero(), Y: zero(), Z: zero()}
	case QUATERNION:
		one := &FloatConstant{yy: yy, Val: 1}
		return &Quaternion{yy: yy, X: zero(), Y: zero(), Z: zero(), S: one}
	case LIST:
		return &List{yy: yy}
	}
	return nil
}

// isLabelStmt reports whether stmt is (or wraps) a *Label.  Labels are
// constructed directly as Statements but the statement-list grammar rule
// wraps every statement in an *AStatement, so both forms can occur.
func isLabelStmt(stmt Statement) bool {
	if _, ok := stmt.(*Label); ok {
		return true
	}
	if aStmt, ok := stmt.(*AStatement); ok {
		_, ok := aStmt.Node.(*Label)
		return ok
	}
	return false
}

// foldFlattenBlocks expands (recursively) any bare nested Block statement
// that references uid into its statement sequence.  A bare block runs
// unconditionally, so its statements participate in the write chain exactly
// as if they were at the outer level; the auto-inliner's general strategy
// leaves `float __result; { ... __result = C; } use(__result)` shapes whose
// nested block otherwise makes tryFoldChain bail (blocks only merge into
// their parent late, in Simplify).  Any label inside an expanded block
// becomes visible to the label-join bail rule, so this can only make the
// analysis more conservative about control flow, never less.  Blocks that do
// not reference uid are left alone (the caller skips them, as before).
func foldFlattenBlocks(stmts []Statement, uid UniqueID) []Statement {
	var out []Statement
	for _, stmt := range stmts {
		b, ok := stmt.(*Block)
		if !ok {
			if aStmt, ok2 := stmt.(*AStatement); ok2 {
				b, ok = aStmt.Node.(*Block)
			}
		}
		if ok && b != nil && foldHasUID(b, uid) {
			out = append(out, foldFlattenBlocks(b.Statements, uid)...)
			continue
		}
		out = append(out, stmt)
	}
	return out
}

// tryFoldChain scans stmts after a VariableDecl to see if the variable can be
// fully constant-folded.  Returns true if it succeeds.
func (s *Script) tryFoldChain(src *Source, initVal Expression, stmts []Statement, declStmt *AStatement) bool {
	defer s.TraceIn()()
	uid := src.Uid
	stmts = foldFlattenBlocks(stmts, uid)
	currentVal := initVal

	// write statements to elide (includes the decl)
	var elimStmts []*AStatement

	// statement containing the read(s) -- may be nil if no read yet.
	// Node (not *AStatement) so that terminal statements like Return work.
	var readAStmt Node

	for _, stmt := range stmts {
		// A label is a join point with unknown predecessors: a jump may
		// reach it having bypassed the writes (or even the declaration)
		// tracked so far, so currentVal can no longer be trusted.  Bail
		// before any further write/read is folded against it.
		if readAStmt == nil && isLabelStmt(stmt) {
			return false
		}

		if !foldHasUID(stmt, uid) {
			continue
		}

		if readAStmt != nil {
			return false
		}

		aStmt, ok := stmt.(*AStatement)
		if !ok {
			// Only Return is a valid non-expression read terminal.
			// if/while/for and other control-flow nodes -- bail.
			if _, isReturn := stmt.(*Return); !isReturn {
				return false
			}
			if !foldHasReadUID(stmt, uid) {
				return false
			}
			// Bail if uid is also modified in the Return expression
			// (e.g. return a++ would produce return 0++ after substitution).
			if foldStmtWritesUID(stmt, uid) {
				return false
			}
			readAStmt = stmt
			continue
		}

		newVal, isWrite := foldEvalWrite(uid, currentVal, aStmt)
		if isWrite {
			if newVal == nil {
				return false // write is not constant-computable
			}
			currentVal = newVal
			elimStmts = append(elimStmts, aStmt)
			continue
		}

		// Not a recognized write pattern -- treat as the real-read statement.
		// Verify it contains at least one read of our variable.
		if !foldHasReadUID(aStmt, uid) {
			return false
		}
		// Bail if uid is also modified inside the read statement
		// (e.g. y = x + (x++)): substituting the reads and eliding the
		// decl would orphan the write, emitting y = 3 + (3++).
		if foldStmtWritesUID(aStmt, uid) {
			return false
		}
		readAStmt = aStmt
	}

	if readAStmt == nil {
		return false // never read -- let CheckVars handle it
	}

	// For list-typed variables, substituting [] is only safe when every
	// read is directly in a (lvalue != []) comparison.  Any other context
	// (indexing, function arguments, arithmetic) can produce errors or
	// unexpected results on an empty list.
	if _, ok := currentVal.(*List); ok {
		if !foldListSafe(readAStmt, uid) {
			return false
		}
	}

	// Replace every read-site LValue inside the read statement with the
	// computed constant.  When the LValue appears as the base of a field
	// access (v.x), replace the entire field-access Binop with the
	// specific component value so we do not produce un-reducible
	// expressions like <0,0,0>.x in the output.
	replaced := false
	readAStmt.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		lv, ok := n.(*LValue)
		if !ok || lv.Source == nil || lv.Source.Uid != uid || isLValue(lv) {
			return true
		}
		if parent := fieldAccessOf(lv); parent != nil && !isLValue(parent) {
			// Don't fold a field access that is itself being incremented/decremented.
			if pp, ok3 := parent.Parent().(*Postfix); ok3 && (pp.Op == INC_OP || pp.Op == DEC_OP) {
				return true
			}
			if pp, ok3 := parent.Parent().(*Prefix); ok3 && (pp.Op == INC_OP || pp.Op == DEC_OP) {
				return true
			}
			if fieldLV, ok3 := parent.Right.(*LValue); ok3 {
				if fieldVal := foldGetField(currentVal, fieldLV.Name); fieldVal != nil {
					Replace(parent, fieldVal.Clone().(Expression))
					replaced = true
					return true
				}
			}
		}
		replaceKeyAware(lv, currentVal.Clone().(Expression))
		replaced = true
		return true
	})
	if !replaced {
		return false
	}

	// Elide the declaration and all intermediate write statements.
	s.elide(declStmt, "folded write chain")
	declStmt.Node = nil
	for _, ws := range elimStmts {
		s.elide(ws, "folded write chain")
		ws.Node = nil
	}
	return true
}

// foldListSafe reports whether every read of uid within n is in a context
// where substituting the (possibly empty) list value is guaranteed safe --
// either directly in a (uid != []) comparison, or as the left operand of a
// list + expression.  The latter is safe because [] + expr == expr for any
// list expr (no element-index operation is performed on the substituted list).
func foldListSafe(n Node, uid UniqueID) bool {
	safe := true
	n.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if !safe {
			return false
		}
		lv, ok := n.(*LValue)
		if !ok || lv.Source == nil || lv.Source.Uid != uid || isLValue(lv) {
			return true
		}
		parent, ok2 := lv.Parent().(*Binop)
		if !ok2 {
			safe = false
			return false
		}
		// Safe context 1: uid != []
		if parent.Op == NEQ {
			rlist, ok3 := parent.Right.(*List)
			if !ok3 || len(rlist.Exprs) != 0 {
				safe = false
				return false
			}
			return true
		}
		// Safe context 2: uid is either operand of a list +.
		// [] + expr == expr and expr + [] == expr, so substituting any list
		// value here is safe -- no element-index operation is performed.
		if parent.Op == '+' && parent.GetType() == LIST {
			return true
		}
		safe = false
		return false
	})
	return safe
}

// tryFoldNonConstList inlines a local list variable whose initializer is a
// non-constant, side-effect-free expression.  It is safe when no variable
// referenced in the initializer is modified between the list declaration and
// its single read site.
//
// If the variable is read exactly once and the dependency check passes, the
// initializer is substituted at the read site and the declaration is elided.
func (s *Script) tryFoldNonConstList(src *Source, initVal Expression, stmts []Statement, declStmt *AStatement) bool {
	defer s.TraceIn()()
	uid := src.Uid

	// Collect UIDs of all variables referenced in initVal so we can watch
	// for modifications between the declaration and the read site.  A global
	// dependency can also be written by a CALL the syntactic dep check below
	// cannot see into, so remember whether any dep is a global.  A NoSideEffect
	// call (e.g. llLinksetDataRead, llGetPos) can observe world or global state
	// modified by any intervening side-effecting statement, so remember whether
	// initVal contains a call.
	var depUIDs []UniqueID
	depHasGlobal := false
	depHasCall := containsCall(initVal)
	initVal.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		lv, ok := n.(*LValue)
		if ok && lv.Source != nil {
			depUIDs = append(depUIDs, lv.Source.Uid)
			if isGlobalVar(lv) {
				depHasGlobal = true
			}
		}
		return true
	})

	// Scan stmts: find the single read of uid, bailing if any dep is
	// written before the read or if uid itself is written.
	var readAStmt Node
	for _, stmt := range stmts {
		// A label is a join point: a jump may reach it having bypassed the
		// declaration or a dep write tracked so far, so the dependency
		// analysis below can no longer be trusted.  See tryFoldChain.
		if readAStmt == nil && isLabelStmt(stmt) {
			return false
		}
		if !foldHasUID(stmt, uid) {
			// Stmt doesn't reference uid directly, but it might write a dep.
			// Only matters before we find the read.
			if readAStmt == nil {
				if depHasCall && stmtHasObservableEffect(stmt) {
					return false // call in initVal may observe state changed by stmt
				}
				if depHasGlobal && stmtHasGlobalWritingCall(stmt) {
					return false // a call may write a global dep
				}
				for _, depUID := range depUIDs {
					if foldStmtWritesUID(stmt, depUID) {
						return false // dep modified before p is read
					}
				}
			}
			continue
		}
		if readAStmt != nil {
			return false // uid appears in more than one statement
		}
		aStmt, ok := stmt.(*AStatement)
		if !ok {
			// Only Return is a valid non-expression read terminal.
			if _, isReturn := stmt.(*Return); !isReturn {
				return false // control-flow node -- bail
			}
			if !foldHasReadUID(stmt, uid) {
				return false
			}
			if foldStmtWritesUID(stmt, uid) {
				return false // uid also modified in Return (e.g. return p++)
			}
			readAStmt = stmt
			continue
		}
		// Reject any write to uid -- a whole-statement write (p += x
		// after the declaration) or one nested inside the read statement
		// (substituting the read would orphan or reorder the write).
		if foldStmtWritesUID(aStmt, uid) {
			return false
		}
		if !foldHasReadUID(aStmt, uid) {
			return false
		}
		readAStmt = aStmt
	}
	if readAStmt == nil {
		return false // never read -- let CheckVars handle it
	}

	// Substitution moves the initializer's evaluation from the declaration
	// into the read statement.  If that statement also writes a dependency
	// directly (e.g. LSL right-to-left evaluation of `L + (x = 99)`) or
	// contains a call that may write a global dep, the dep could be read
	// after the write where it was originally read before the whole statement.
	for _, depUID := range depUIDs {
		if foldStmtWritesUID(readAStmt, depUID) {
			return false
		}
	}
	if depHasGlobal && stmtHasGlobalWritingCall(readAStmt) {
		return false
	}

	// Only fold when the variable is read exactly once.  The initializer is
	// non-constant (a function call, a list construction, ...), so cloning it
	// into multiple read sites duplicates that work -- e.g. a single
	// llGetLinkPrimitiveParams call feeding both llList2String(dims, 0) and
	// llList2String(dims, 1) would become two calls.  Keep the temp instead.
	reads := 0
	var readLV *LValue
	readAStmt.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		lv, ok := n.(*LValue)
		if ok && lv.Source != nil && lv.Source.Uid == uid && !isLValue(lv) {
			reads++
			readLV = lv
		}
		return true
	})
	if reads != 1 {
		return false
	}
	// If initVal contains a call, also ensure readAStmt has no side effect in
	// any sibling subtree of the read site (which LSL right-to-left evaluation
	// could execute before the substituted call).
	if depHasCall && stmtHasNonAncestorSideEffect(readAStmt, readLV) {
		return false
	}

	// Substitute initVal at the read site within readAStmt.
	replaced := false
	readAStmt.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		lv, ok := n.(*LValue)
		if !ok || lv.Source == nil || lv.Source.Uid != uid || isLValue(lv) {
			return true
		}
		// A read that is the base of a component access (v.x) needs an
		// addressable variable base.  Substituting initVal there would emit
		// invalid LSL such as "<1,2,3>.x" or "llGetPos().y".  When initVal is a
		// constant vector/rotation literal, fold the access to the component
		// value; otherwise leave this read alone so the temp is kept (replaced
		// stays false and the caller bails out of the fold).
		if parent := fieldAccessOf(lv); parent != nil && !isLValue(parent) {
			if fieldLV, ok3 := parent.Right.(*LValue); ok3 {
				if fieldVal := foldGetField(initVal, fieldLV.Name); fieldVal != nil {
					Replace(parent, fieldVal.Clone().(Expression))
					replaced = true
				}
			}
			return true
		}
		replaceKeyAware(lv, initVal.Clone().(Expression))
		replaced = true
		return true
	})
	if !replaced {
		return false
	}

	s.elide(declStmt, "non-const list fold")
	declStmt.Node = nil
	return true
}

// stmtHasNonAncestorSideEffect reports whether stmt contains a side effect in
// any subtree that is not an ancestor of target.  Used when substituting a
// call-containing expression at target inside stmt: ancestors of target (such
// as an enclosing llOwnerSay call) run only after target is evaluated, whereas
// sibling subtrees may run BEFORE target under LSL's right-to-left evaluation
// order and mutate world/global state that the substituted call observes.
func stmtHasNonAncestorSideEffect(stmt Node, target *LValue) bool {
	if stmt == nil || target == nil {
		return false
	}
	ancestors := map[Node]bool{target: true}
	for p := target.Parent(); p != nil; p = p.Parent() {
		ancestors[p] = true
		if p == stmt {
			break
		}
	}
	found := false
	stmt.Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		if ancestors[inner] {
			return true
		}
		if hasSideEffect(inner) {
			found = true
			return false
		}
		return false
	})
	return found
}

// stmtHasGlobalWritingCall reports whether n contains a call that may write a
// script global: a side-effecting USER function, or a call whose Source is
// unresolved.  Builtins are excluded -- their side effects (chat, physics,
// ...) live outside script memory, so they can never modify a script global.
// Builtins resolve to a *Function with Body == nil.  Syntactic dependency
// checks (foldStmtWritesUID, collectWriteTargets) cannot see writes made
// inside a callee, so passes that move an expression past a statement must
// treat such a call as a write to every global the expression reads.
func stmtHasGlobalWritingCall(n Node) bool {
	found := false
	n.Walk(DepthFirst, nil, func(inner Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		c, ok := inner.(*Call)
		if !ok {
			return true
		}
		if c.Source == nil {
			found = true // unresolved: assume the worst
			return false
		}
		if f, ok2 := c.Source.Node.(*Function); ok2 && f.Body != nil &&
			c.Source.SideEffect != NoSideEffect {
			found = true
			return false
		}
		return true
	})
	return found
}

// foldStmtWritesUID reports whether stmt contains a write to uid,
// including vector/rotation component assignments and increments/decrements.
// Used to detect dep modifications between a declaration and its read.
func foldStmtWritesUID(stmt Node, uid UniqueID) bool {
	found := false
	stmt.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		switch t := n.(type) {
		case *Binop:
			if assignment[t.Op] {
				if wuid, ok := writeTargetUID(t.Left); ok && wuid == uid {
					found = true
					return false
				}
			}
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				if wuid, ok := writeTargetUID(t.Right); ok && wuid == uid {
					found = true
					return false
				}
			}
		case *Postfix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				if wuid, ok := writeTargetUID(t.Left); ok && wuid == uid {
					found = true
					return false
				}
			}
		}
		return true
	})
	return found
}

// foldHasUID reports whether any LValue in n references uid.
func foldHasUID(n Node, uid UniqueID) bool {
	found := false
	n.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		lv, ok := n.(*LValue)
		if ok && lv.Source != nil && lv.Source.Uid == uid {
			found = true
		}
		return !found
	})
	return found
}

// foldHasReadUID reports whether n contains a non-write LValue reference to uid.
func foldHasReadUID(n Node, uid UniqueID) bool {
	found := false
	n.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		lv, ok := n.(*LValue)
		if ok && lv.Source != nil && lv.Source.Uid == uid && !isLValue(lv) {
			found = true
		}
		return !found
	})
	return found
}

// foldEvalWrite tries to interpret aStmt as a constant write to uid.
// Returns (newVal, true) if it is a write (newVal is nil if not computable),
// or (nil, false) if it is not a write at all.
func foldEvalWrite(uid UniqueID, cur Expression, aStmt *AStatement) (Expression, bool) {
	yy := aStmt.yy
	switch t := aStmt.Node.(type) {
	case *Postfix:
		lv, ok := t.Left.(*LValue)
		if !ok || lv.Source == nil || lv.Source.Uid != uid {
			return nil, false
		}
		if t.Op != INC_OP && t.Op != DEC_OP {
			return nil, false
		}
		return foldApplyDelta(yy, cur, t.Op), true

	case *Prefix:
		lv, ok := t.Right.(*LValue)
		if !ok || lv.Source == nil || lv.Source.Uid != uid {
			return nil, false
		}
		if t.Op != INC_OP && t.Op != DEC_OP {
			return nil, false
		}
		return foldApplyDelta(yy, cur, t.Op), true

	case *Binop:
		if !assignment[t.Op] {
			return nil, false
		}
		switch lhs := t.Left.(type) {
		case *LValue:
			if lhs.Source == nil || lhs.Source.Uid != uid {
				return nil, false
			}
			rhs := constEval(t.Right)
			if rhs == nil && t.Op == '=' {
				// The RHS may still be computable if the only thing
				// stopping it is that it reads the variable being
				// written -- `x = x | 2`.  That is not an exotic shape:
				// it is what the five eLSL bitwise compound assignments
				// LOOK like by the time any pass sees them, because
				// grammar.y desugars `&= |= ^= <<= >>=` into it at parse
				// time while keeping `+= -= *= /= %=` as compound Binops.
				// See foldSubstSelf.
				rhs = foldSubstSelf(uid, cur, t.Right)
			}
			if rhs == nil {
				return nil, true // write but non-computable RHS
			}
			if t.Op == '=' {
				// If the variable holds a float but the RHS is an
				// integer, promote to float so (string)f yields the
				// correct "N.NNNNN" representation instead of "N".
				// The store narrows to float32 (D46).
				if _, curIsFloat := cur.(*FloatConstant); curIsFloat {
					if ic, ok := rhs.(*IntConstant); ok {
						return &FloatConstant{yy: ic.yy, Val: f32Store(float64(ic.Val))}, true
					}
				}
				return rhs, true
			}
			base := &Binop{yy: yy, Op: foldBaseOp(t.Op), Left: cur, Right: rhs}
			result := constEval(base)
			if result == nil {
				// A float compound assignment IS a store: the double-
				// precision result is narrowed into the variable (D46), so
				// a fold the scalar folder rejected as not float32-exact
				// still folds here, narrowed.
				if v, ok := evalFloatWide(base); ok {
					v = f32Store(v)
					if !nonFiniteAsFloat32(v) {
						result = &FloatConstant{yy: yy, Val: v}
					}
				}
			}
			// `integer i; i *= f;` -- the only integer/float compound assign SL
			// accepts -- stores (integer)(f * i), truncating toward zero (verified
			// in-world 2026-07-27: 7 *= 1.5 -> 10, -7 *= 1.5 -> -10, 5 *= 0.9 -> 4).
			// cur being an IntConstant means the target is an integer, so a float
			// base result must narrow back to int, matching the simulator's
			// coerce(->KInt).
			if _, curIsInt := cur.(*IntConstant); curIsInt {
				if fc, ok := result.(*FloatConstant); ok {
					result = &IntConstant{yy: yy, Val: slFloatToInt(fc.Val)}
				}
			}
			return result, true

		case *Binop:
			// Field write: v.field = expr  or  v.field op= expr
			if lhs.Op != '.' {
				return nil, false
			}
			outerLV, ok := lhs.Left.(*LValue)
			if !ok || outerLV.Source == nil || outerLV.Source.Uid != uid {
				return nil, false
			}
			fieldLV, ok := lhs.Right.(*LValue)
			if !ok {
				return nil, false
			}
			rhs := constEval(t.Right)
			if rhs == nil {
				return nil, true
			}
			if t.Op != '=' {
				fieldCur := foldGetField(cur, fieldLV.Name)
				if fieldCur == nil {
					return nil, true
				}
				rhs = constEval(&Binop{yy: yy, Op: foldBaseOp(t.Op), Left: fieldCur, Right: rhs})
				if rhs == nil {
					return nil, true
				}
			}
			return foldSetField(cur, fieldLV.Name, rhs), true
		}
	}
	return nil, false
}

// foldSubstSelf evaluates an assignment RHS that reads the variable being
// assigned, by substituting cur -- the value the chain says the variable holds
// on entry to the statement -- for every read of uid.  It returns the folded
// constant, or nil when the RHS is not reducible that way.
//
// This is what makes `s |= 2` fold.  grammar.y builds `s = s | 2` for the five
// eLSL-extension compound assignments (`&= |= ^= <<= >>=`) and keeps the five
// standard ones (`+= -= *= /= %=`) as compound Binop opcodes, so foldEvalWrite
// only ever meets the extension operators as a plain '=' over an RHS that names
// the target.  Substituting cur is the definition of that write, not an
// approximation: cur is a constant, so the substituted operands cannot observe
// the store, and LSL's right-to-left operand order cannot matter between them.
// It is written against the general shape rather than against those five
// operators, so `x = x + 1` written by hand folds by the same route.
//
// Everything not proven safe returns nil, which the caller reports as an
// uncomputable write -- the chain then bails exactly as it did before:
//
//   - an assignment or a ++/-- anywhere inside the RHS (`s = s | (s = 3)`,
//     `s = (s++) | 2`) writes uid a second time, so no single value of uid is
//     the right substitution;
//   - a call or any other node that could have an effect is not in the switch,
//     so it never reaches the substituting path;
//   - a component access (`v = v.x + 1`) bails because the field name is an
//     LValue that is not a value, and `<1,2,3>.x` is not legal LSL to leave
//     behind if the surrounding fold then failed.
//
// A subtree that does not mention uid at all is handed to constEval unchanged,
// which is the same treatment it got before this function existed.
func foldSubstSelf(uid UniqueID, cur, e Expression) Expression {
	if e == nil || cur == nil {
		return nil
	}
	if !foldHasUID(e, uid) {
		return constEval(e)
	}
	switch t := e.(type) {
	case *LValue:
		if t.Source != nil && t.Source.Uid == uid && !isLValue(t) {
			// Clone: the substituted value may land in several slots
			// of the expression being built (`s = s | s`), and one
			// Node in two slots is a latent miscompile.
			return cur.Clone().(Expression)
		}
	case *CompoundExpression:
		return foldSubstSelf(uid, cur, t.Expr)
	case *Prefix:
		if t.Op == INC_OP || t.Op == DEC_OP {
			return nil // a write, not a read
		}
		r := foldSubstSelf(uid, cur, t.Right)
		if r == nil {
			return nil
		}
		return constEval(&Prefix{yy: t.yy, Op: t.Op, Right: r})
	case *Binop:
		if assignment[t.Op] || t.Op == '.' {
			return nil
		}
		l := foldSubstSelf(uid, cur, t.Left)
		if l == nil {
			return nil
		}
		r := foldSubstSelf(uid, cur, t.Right)
		if r == nil {
			return nil
		}
		return constEval(&Binop{yy: t.yy, Op: t.Op, Left: l, Right: r})
	}
	return nil
}

// foldApplyDelta applies a ++ or -- to a constant numeric expression.
func foldApplyDelta(yy yySymType, val Expression, op KeyWord) Expression {
	d := float64(1)
	if op == DEC_OP {
		d = -1
	}
	switch t := val.(type) {
	case *IntConstant:
		return &IntConstant{yy: yy, Val: t.Val + int32(d)}
	case *FloatConstant:
		// ++/-- stores its result: double-precision add, then the float32
		// store narrowing (D46).
		return &FloatConstant{yy: yy, Val: f32Store(t.Val + d)}
	}
	return nil
}

// foldBaseOp maps a compound-assignment operator to its base operator.
//
// Only the first five arms are reachable.  grammar.y desugars `&= |= ^= <<=
// >>=` into `x = x <op> e` at parse time, so no Binop in the tree ever carries
// OR_ASSIGN, AND_ASSIGN, LSHIFT_ASSIGN or RSHIFT_ASSIGN (XOR_ASSIGN is not even
// a case here, which is consistent) and neither can the `return 0` be reached.
// They are kept as documentation of the mapping, and as the answer if that
// desugaring is ever moved later; the desugared form folds through
// foldSubstSelf instead.  See test-struct-bitwise-compound-assign, which pins
// the same pre-expansion from ExpandStructs' side.
func foldBaseOp(op KeyWord) KeyWord {
	switch op {
	case ADD_ASSIGN:
		return '+'
	case SUB_ASSIGN:
		return '-'
	case MUL_ASSIGN:
		return '*'
	case DIV_ASSIGN:
		return '/'
	case MOD_ASSIGN:
		return '%'
	case OR_ASSIGN:
		return '|'
	case AND_ASSIGN:
		return '&'
	case RSHIFT_ASSIGN:
		return SHIFT_RIGHT
	case LSHIFT_ASSIGN:
		return SHIFT_LEFT
	}
	return 0
}

// foldGetField returns the named component of a constant vector or rotation.
// Vector and rotation components are always float in LSL; mathFloat is allowed
// to narrow whole-valued components to IntConstant (floatTypeObserved returns
// false for vector/quaternion positions), so restore FloatConstant here so that
// downstream (string) casts produce "N.NNNNNN" rather than "N".
func foldGetField(v Expression, field string) Expression {
	// A component is a float32 slot, so restoring float type restores the
	// NARROWED value -- see floatSlotConst.
	toFloat := func(e Expression) Expression {
		if ic, ok := e.(*IntConstant); ok {
			return floatSlotConst(ic)
		}
		return e
	}
	switch t := v.(type) {
	case *Vector:
		switch field {
		case "x":
			return toFloat(t.X)
		case "y":
			return toFloat(t.Y)
		case "z":
			return toFloat(t.Z)
		}
	case *Quaternion:
		switch field {
		case "x":
			return toFloat(t.X)
		case "y":
			return toFloat(t.Y)
		case "z":
			return toFloat(t.Z)
		case "s":
			return toFloat(t.S)
		}
	}
	return nil
}

// foldSetField returns a clone of v with the named component replaced by val.
func foldSetField(v Expression, field string, val Expression) Expression {
	switch t := v.(type) {
	case *Vector:
		c := &Vector{yy: t.yy, X: t.X, Y: t.Y, Z: t.Z}
		switch field {
		case "x":
			c.X = val
		case "y":
			c.Y = val
		case "z":
			c.Z = val
		default:
			return nil
		}
		return c
	case *Quaternion:
		c := &Quaternion{yy: t.yy, X: t.X, Y: t.Y, Z: t.Z, S: t.S}
		switch field {
		case "x":
			c.X = val
		case "y":
			c.Y = val
		case "z":
			c.Z = val
		case "s":
			c.S = val
		default:
			return nil
		}
		return c
	}
	return nil
}

// FoldGlobalWriteChains folds global variables whose value is fully
// constant-computable and that are referenced exclusively within a single
// function body.  Unlike FoldWriteChains, only READ-ONLY globals qualify:
// any write makes the global stateful across calls of that function, so the
// per-body write-chain interpretation locals get would miscompile (see
// tryFoldGlobal).
func (s *Script) FoldGlobalWriteChains() {
	defer s.TraceIn()()
	if s.lexer.pragmas["no-elide"] {
		return
	}
	if s.Globals == nil {
		return
	}
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()
	s.reparentIfNeeded() // as in FoldWriteChains

	for _, g := range s.Globals.Globals {
		decl, ok := g.(*VariableDecl)
		if !ok || decl.Source == nil || decl.Source.Referenced {
			continue
		}
		var initVal Expression
		if decl.Value != nil {
			initVal = constEval(decl.Value)
			if initVal == nil && isConstant(decl.Value) {
				initVal = decl.Value
			}
		} else {
			initVal = foldDefaultVal(decl.yy, decl.Type)
			// Global list/map variables without an explicit initializer
			// represent mutable state visible to the whole script; do not
			// fold them using the implicit default value.
			if _, isList := initVal.(*List); isList {
				continue
			}
		}
		if initVal == nil || !isConstant(initVal) {
			continue
		}
		// An integer-valued initializer of a float global (e.g. `float G = 5;`)
		// is an IntConstant; restore float type before folding so a later
		// (string) cast yields "N.NNNNNN".  See FoldWriteChains for details --
		// including that a float global is a float32 SLOT, so the restored
		// value is the narrowed one (floatSlotConst).
		if decl.Type == FLOAT {
			if ic, ok2 := initVal.(*IntConstant); ok2 {
				initVal = floatSlotConst(ic)
			}
		}

		uid := decl.Source.Uid

		// Find the single function that contains all references to this
		// global.  Bail if any reference is outside a function or in
		// more than one function.
		var targetFn *Function
		onlyOneFn := true
		s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
			lv, ok2 := n.(*LValue)
			if !ok2 || lv.Source == nil || lv.Source.Uid != uid {
				return true
			}
			// Find the enclosing function (walk chain in reverse).
			fn := enclosingFunctionBody(chain)
			if fn == nil {
				onlyOneFn = false
				return false
			}
			if targetFn == nil {
				targetFn = fn
			} else if targetFn != fn {
				onlyOneFn = false
				return false
			}
			return !onlyOneFn
		})
		if !onlyOneFn || targetFn == nil {
			continue
		}

		if s.tryFoldGlobal(decl, uid, initVal, targetFn.Body.Statements) {
			changed = true
		}
	}
}

// enclosingFunctionBody returns the function whose BODY contains the node this
// chain leads to, or nil if the node is not in one.
//
// The distinction the plain "innermost *Function in the chain" test misses is a
// named $init: CollectInits files its block on the function it names, so the
// walk reaches it through that function and the chain says `f` -- but the block
// is not part of f.  CheckInit splices it into state_entry, where it runs once,
// before f is ever called; f's own body is somewhere else entirely.  A caller
// that then goes looking in targetFn.Body.Statements does not find the
// statement it was told about, which for FoldGlobalWriteChains meant a global
// written by `$init f` looked never-written and was folded to its initializer
// at every read (the assignment vanished with it).
//
// A $init block is code that runs from state_entry, so the honest answer for
// anything inside one is the same answer an UNNAMED $init gets: no enclosing
// function.  The caller reads that as "referenced outside any function" and
// declines to fold, which is what the unnamed form has always got.
func enclosingFunctionBody(chain []Node) *Function {
	for i := len(chain) - 1; i >= 0; i-- {
		// Function.Inits is the only *StatementList a *Function holds (the
		// others are Parameters and Body), so this pair identifies a $init
		// block filed on a function and nothing else.
		if _, ok := chain[i].(*StatementList); ok && i > 0 {
			if _, isFn := chain[i-1].(*Function); isFn {
				return nil
			}
		}
		if f, ok := chain[i].(*Function); ok {
			return f
		}
	}
	return nil
}

// tryFoldGlobal substitutes the constant initial value of a READ-ONLY global
// variable that is used exclusively inside one function.  stmts is the
// function body.  Any write to the global bails the fold: unlike a local, a
// global carries its value ACROSS calls of the function (and across event
// invocations), so a "write chain" within one body is stateful -- the second
// call must see the first call's value, which a fold would freeze at the
// statically-computed one.
func (s *Script) tryFoldGlobal(decl *VariableDecl, uid UniqueID, initVal Expression, stmts []Statement) bool {
	defer s.TraceIn()()
	currentVal := initVal
	var readAStmt Node

	for _, stmt := range stmts {
		if !foldHasUID(stmt, uid) {
			continue
		}
		if readAStmt != nil {
			return false
		}
		if foldStmtWritesUID(stmt, uid) {
			return false // written global is stateful across calls
		}
		aStmt, ok := stmt.(*AStatement)
		if !ok {
			// Only Return is a valid non-expression read terminal.
			// Control-flow nodes -- bail.
			if _, isReturn := stmt.(*Return); !isReturn {
				return false
			}
			if !foldHasReadUID(stmt, uid) {
				return false
			}
			readAStmt = stmt
			continue
		}
		if !foldHasReadUID(aStmt, uid) {
			return false
		}
		readAStmt = aStmt
	}

	if readAStmt == nil {
		return false // never read -- let CheckVars handle it
	}

	// Same list-safety guard as tryFoldChain.
	if _, ok := currentVal.(*List); ok {
		if !foldListSafe(readAStmt, uid) {
			return false
		}
	}

	// Replace every read-site LValue with the computed constant.
	replaced := false
	readAStmt.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		lv, ok := n.(*LValue)
		if !ok || lv.Source == nil || lv.Source.Uid != uid || isLValue(lv) {
			return true
		}
		if parent := fieldAccessOf(lv); parent != nil && !isLValue(parent) {
			// Don't fold a field access that is itself being incremented/decremented.
			if pp, ok3 := parent.Parent().(*Postfix); ok3 && (pp.Op == INC_OP || pp.Op == DEC_OP) {
				return true
			}
			if pp, ok3 := parent.Parent().(*Prefix); ok3 && (pp.Op == INC_OP || pp.Op == DEC_OP) {
				return true
			}
			if fieldLV, ok3 := parent.Right.(*LValue); ok3 {
				if fieldVal := foldGetField(currentVal, fieldLV.Name); fieldVal != nil {
					Replace(parent, fieldVal.Clone().(Expression))
					replaced = true
					return true
				}
			}
		}
		replaceKeyAware(lv, currentVal.Clone().(Expression))
		replaced = true
		return true
	})
	if !replaced {
		return false
	}

	// Mark the global declaration as elided so it is skipped in output.
	s.elide(decl, "folded global write chain")
	decl.Elide(true)

	return true
}

// FoldStructInit folds consecutive llListReplaceList assignments that
// immediately follow a local list VariableDecl into the initializer.
// This collapses the pattern produced by ExpandStructs for struct singletons:
//
//	list v = [0, 0];
//	v = llListReplaceList(v, (list)n, 0, 0);
//
// ->
//
//	list v = [n, 0];
//
// Multiple out-of-order assignments are handled:
//
//	list v = [0, 0];
//	v = llListReplaceList(v, (list)1, 1, 1);
//	v = llListReplaceList(v, (list)n, 0, 0);
//
// ->
//
//	list v = [n, 1];
//
// The fold is safe when neither the replaced init expression nor the
// replacement value has a side effect.
func (s *Script) FoldStructInit() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
			s.needsReparent = true
		}
	}()

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		block, ok := n.(*Block)
		if !ok || !notGlobal(block) {
			return true
		}
		for i, stmt := range block.Statements {
			aStmt, ok := stmt.(*AStatement)
			if !ok {
				continue
			}
			decl, ok := aStmt.Node.(*VariableDecl)
			if !ok || decl.Type != LIST || decl.Source == nil || decl.Value == nil {
				continue
			}
			initList, ok := decl.Value.(*List)
			if !ok || len(initList.Exprs) == 0 {
				continue
			}

			uid := decl.Source.Uid
			exprs := make([]Expression, len(initList.Exprs))
			copy(exprs, initList.Exprs)

			var toElide []*AStatement
			for _, next := range block.Statements[i+1:] {
				nextA, ok := next.(*AStatement)
				if !ok {
					break
				}
				idx, val, ok := matchListReplace(nextA, uid)
				if !ok {
					break
				}
				if idx < 0 || idx >= len(exprs) {
					break
				}
				if hasSideEffect(exprs[idx]) || hasSideEffect(val) {
					break
				}
				// Moving a non-constant replacement into the initializer list
				// evaluates it before the statement ended -- if another slot
				// in the list has side effects (e.g. [0, bump()] followed by
				// replacing slot 0 with g), folding puts g ahead of bump().
				if !isConstant(val) {
					listHasEffect := false
					for _, e := range exprs {
						if hasSideEffect(e) {
							listHasEffect = true
							break
						}
					}
					if listHasEffect {
						break
					}
				}
				exprs[idx] = val
				toElide = append(toElide, nextA)
			}

			if len(toElide) == 0 {
				continue
			}

			initList.Exprs = exprs
			for _, ws := range toElide {
				s.elide(ws, "folded into list init")
				ws.Node = nil
			}
			changed = true
		}
		return true
	})
}

// matchListReplace reports whether aStmt is a single-element llListReplaceList
// write to the variable identified by uid:
//
//	v = llListReplaceList(v, [val], idx, idx)
//
// where idx is a non-negative integer constant and val does not read v.
// Returns the index, the replacement value, and whether the match succeeded.
func matchListReplace(aStmt *AStatement, uid UniqueID) (int, Expression, bool) {
	b, ok := aStmt.Node.(*Binop)
	if !ok || b.Op != '=' {
		return 0, nil, false
	}
	lhs, ok := b.Left.(*LValue)
	if !ok || lhs.Source == nil || lhs.Source.Uid != uid {
		return 0, nil, false
	}
	call, ok := b.Right.(*Call)
	if !ok || call.Name != "llListReplaceList" || len(call.Parameters) != 4 {
		return 0, nil, false
	}
	baseLV, ok := call.Parameters[0].(*LValue)
	if !ok || baseLV.Source == nil || baseLV.Source.Uid != uid {
		return 0, nil, false
	}
	valList, ok := call.Parameters[1].(*List)
	if !ok || len(valList.Exprs) != 1 {
		return 0, nil, false
	}
	startC, ok1 := call.Parameters[2].(*IntConstant)
	endC, ok2 := call.Parameters[3].(*IntConstant)
	if !ok1 || !ok2 || startC.Val != endC.Val || startC.Val < 0 {
		return 0, nil, false
	}
	val := valList.Exprs[0]
	if foldHasUID(val, uid) {
		return 0, nil, false
	}
	return int(startC.Val), val, true
}
