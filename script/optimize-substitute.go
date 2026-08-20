package script

// SubstituteSingleUseTemps replaces a local that is written once, read once and
// never referenced again with the expression it was initialized from, and drops
// the declaration.
//
//	string __v = "X " + who;      ==>   llOwnerSay("X " + who);
//	llOwnerSay(__v);
//
// The shape is almost entirely the inliner's.  autoSimpleSubstBody takes the
// substitution path only when the callee's body is exactly one `return expr;`,
// and it asks that of the body AS WRITTEN, before folding.  A callee with a
// switch or an if gets the general path -- a temp plus a block -- and folding
// then specializes each copy down to a single pure assignment, by which point
// the temp is pointless and nothing removes it.  Constant propagation
// (optimize-vars.go) is the only other forward substitution in the compiler,
// and it bails on a value that is not constant, which "X " + who is not.
//
// 366 such temps survived across 90 of the 340 corpus scripts before this pass.
// Each is a migratable slot -- 37 to 48 bytes by the C89 series -- plus a store
// (S24).
//
// Read == 1 is required, not preferred: substituting into two use sites would
// duplicate the expression, and one slot is cheaper than a second copy of a
// concatenation.
func (s *Script) SubstituteSingleUseTemps() {
	defer s.TraceIn()()
	defer s.bailOnFailure()

	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	// Read and Write drive every decision below, so count them here rather
	// than inheriting whatever the last pass left: a stale count of 1 on a
	// variable that has since grown a second reader would substitute into one
	// of them and delete the value the other needs.
	s.CountVars()
	// Replace and the ancestor walk below both read Parent(), and the pass
	// that runs immediately before this one (ElideDeadInits) rewrites
	// Statements slices and only MARKS the tree for reparenting.  Without
	// this, use.Parent() is nil on a node whose statement moved and Replace
	// dereferences it.
	s.needsReparent = true
	s.reparentIfNeeded()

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
		// As in ElideDeadInits and MergeVars: a jump can reach a point having
		// bypassed the declaration, so the "what runs between D and the use"
		// reasoning below does not hold.  hasJump walks the whole subtree, so
		// this covers a jump nested anywhere in the body.
		if hasJump(body) {
			return true
		}
		for _, b := range blocksIn(body) {
			if substituteInBlock(b) {
				changed = true
				s.needsReparent = true
			}
		}
		return true
	})
}

// substituteInBlock does the work for one block.  Returns true if it changed
// anything.
func substituteInBlock(b *Block) bool {
	changed := false
	for i := 0; i < len(b.Statements); i++ {
		vd := declAt(b, i)
		if vd == nil || !substitutableDecl(vd) {
			continue
		}
		use, useAt := singleReadAfter(b, i, vd.Source)
		if use == nil {
			continue
		}
		if !safeToSubstitute(b, i, useAt, vd.Value, use) {
			continue
		}
		Replace(use, substituted(use, vd.Value))
		b.Statements = append(b.Statements[:i], b.Statements[i+1:]...)
		i-- // the statement that followed now occupies index i
		changed = true
	}
	return changed
}

// substituted returns value in the form that can stand where use stood.
//
// wrapExpr parenthesizes anything that is not already a constant, an LValue or
// a compound, which is what a binary operator or a cast needs -- `(list)("a " +
// who) + ...` binds wrong without it.  A context delimited by a comma, a
// bracket or a semicolon needs no such help, and adding it there prints
// `llOwnerSay(("a " + who))`, so those parents are asked for first.
func substituted(use *LValue, value Expression) Expression {
	e := value.Clone().(Expression)
	switch use.Parent().(type) {
	case *Call, *ExprList, *List, *AStatement, *Return:
		return e
	}
	return wrapExpr(e)
}

// declAt returns the VariableDecl that b.Statements[i] declares, or nil.
func declAt(b *Block, i int) *VariableDecl {
	as, ok := b.Statements[i].(*AStatement)
	if !ok {
		return nil
	}
	vd, ok := as.Node.(*VariableDecl)
	if !ok {
		return nil
	}
	return vd
}

// substitutableDecl reports whether vd is the write-once read-once shape this
// pass moves, judged from the declaration alone.
func substitutableDecl(vd *VariableDecl) bool {
	src := vd.Source
	if src == nil || src.IsParameter || src.Referenced || vd.StructName != "" {
		return false
	}
	if vd.Value == nil {
		return false
	}
	// Exactly one write (this initializer -- CountVars counts it) and exactly
	// one read.
	if src.Read != 1 || src.Write != 1 {
		return false
	}
	// A store NARROWS.  SL evaluates float arithmetic at double precision and
	// rounds to float32 only when the value is stored (D46), so removing the
	// store changes the number: `float f = a / b; g(f)` is not `g(a / b)`.
	// Vectors and rotations are float components and narrow the same way.
	// Excluding all three keeps this pass out of that entirely; the inliner's
	// floatConsumerNarrows is where the machinery to do better already lives.
	switch vd.Type {
	case FLOAT, VECTOR, QUATERNION:
		return false
	}
	// A declaration of one type initialized from another performs an implicit
	// conversion that substitution would silently drop -- `float f = 7;` is the
	// case constant propagation had to special-case, and the general form is no
	// better.  Require the value to already be the declared type.
	if vd.Value.GetType() != vd.Type {
		return false
	}
	if hasSideEffect(vd.Value) {
		return false
	}
	// hasSideEffect is the wrong question for a MOVE.  llLinksetDataRead
	// writes nothing and is side-effect free, but it reads mutable state, so
	// evaluating it three statements later can return something else --
	// exactly the reasoning that keeps it out of CSE (LinksetData CSE
	// verdict).  llGetTime, llFrand and llGetPos are the same shape.
	//
	// Refusing every call is broader than it has to be: a builtin that is a
	// deterministic function of its arguments (llDumpList2String, llList2String)
	// really is movable once its arguments' inputs are checked, which they are
	// below.  Widening to those needs a "pure in its arguments" classification
	// held to the standard idempotentBuiltins is held to, and that is a
	// separate piece of work -- the corpus win here does not depend on it.
	if containsCall(vd.Value) {
		return false
	}
	// A fault is observable POSITIONING, not just a value: moving `a / b` past
	// an llOwnerSay changes which happens first when b is zero, and moving it
	// into an if changes whether it happens at all.
	return !mayFault(vd.Value)
}

// singleReadAfter finds the one read of src in the statements after index i,
// returning the LValue and the index of the statement holding it.  The caller
// has already established Read == 1, so the first read found is the only one.
func singleReadAfter(b *Block, i int, src *Source) (*LValue, int) {
	for j := i + 1; j < len(b.Statements); j++ {
		var found *LValue
		b.Statements[j].Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
			if found != nil {
				return false
			}
			if lv, ok := inner.(*LValue); ok && lv.Source == src && !isLValue(lv) {
				found = lv
			}
			return true
		})
		if found != nil {
			return found, j
		}
	}
	return nil, 0
}

// safeToSubstitute reports whether value may be evaluated at use's position
// instead of at the declaration's.  The value is already known to be
// side-effect free and non-faulting, so what is left to check is that it reads
// the same things there, and that it is not evaluated a different number of
// times.
func safeToSubstitute(b *Block, declAt, useAt int, value Expression, use *LValue) bool {
	// A loop between the declaration and the use turns one evaluation into N.
	// Correct for a pure expression, but the point of this pass is to save
	// bytes, not to spend runtime.
	//
	// The use's own statement has to be tested SEPARATELY from its ancestors:
	// a while's condition is part of the while statement, so the ancestor walk
	// -- which stops when it reaches that statement -- never sees the loop it
	// is standing in.  That hole is how `integer last = llLinksetDataRead(k);
	// while (first <= last)` became a read per iteration.
	//
	// The call is refused outright now, so what is left here is a cost
	// argument rather than a correctness one: re-evaluating a pure expression
	// N times cannot change an answer, it just spends the bytes this pass came
	// to save.  Nothing in a dual run can see it, so the case pinning it is an
	// OUTPUT one.
	switch b.Statements[useAt].(type) {
	case *For, *While, *Do:
		return false
	}
	for p := Node(use); p != nil && p != Node(b.Statements[useAt]); p = p.Parent() {
		switch p.(type) {
		case *For, *While, *Do:
			return false
		}
	}

	inputs := map[UniqueID]bool{}
	inputNames := map[string]*Source{}
	readsGlobal := false
	value.Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
		if lv, ok := inner.(*LValue); ok && lv.Source != nil {
			inputs[lv.Source.Uid] = true
			inputNames[lv.Source.Name] = lv.Source
			if isGlobalVar(lv) {
				readsGlobal = true
			}
		}
		return true
	})

	// The destination may REBIND a name the value reads.  An LValue carries a
	// resolved Source, so the tree stays correct either way -- what breaks is
	// the text, because the identifier printed at the new position binds to
	// whatever declaration encloses it there.
	//
	// The shape that found this: auto-inline parks an argument in a temp
	// rather than renaming a callee local that shares a name with something
	// the argument reads.  Substituting the temp back undoes that bargain and
	// walks the reference straight into the shadow --
	//
	//	string msg = llList2String(gC, 0);
	//	{ string msg = llList2String(gL, 0);        // callee's own msg
	//	  llOwnerSay(msg + " " + (string)((integer)msg)); }
	//
	// -- where the cast now reads "hint" instead of "77".  Caught by the
	// emitted leg of the dual run, which re-parses the output; nothing that
	// looked only at the tree could see it.
	if rebinds(use, b, inputNames) {
		return false
	}
	// The shadow can also be a SIBLING: auto-inline emits the argument temp
	// and the callee's local into the same block, temp first, so the
	// declaration that rebinds the name sits between the two statements this
	// pass is trying to join and no ancestor walk reaches it.
	for k := declAt + 1; k <= useAt; k++ {
		if declaresAny(b.Statements[k], inputNames) {
			return false
		}
	}

	// Anything written between the declaration and the use changes what the
	// value would evaluate to there.  A call can write a global that no
	// syntactic scan can see, so a global input rules out an intervening call
	// entirely -- the same bargain isTransportable strikes going the other way.
	written := map[UniqueID]bool{}
	for k := declAt + 1; k < useAt; k++ {
		collectWriteTargets(b.Statements[k], written)
		if readsGlobal && stmtHasGlobalWritingCall(b.Statements[k]) {
			return false
		}
	}
	// The use's own statement counts too, and for a subtler reason: the value
	// lands among siblings whose evaluation order relative to it is fixed by
	// SL (call arguments left to right, binary operators RIGHT to left), so a
	// sibling that writes an input can be sequenced against the value
	// differently after the move than the separate statements were before it.
	collectWriteTargets(b.Statements[useAt], written)
	if readsGlobal && stmtHasGlobalWritingCall(b.Statements[useAt]) {
		return false
	}
	for uid := range inputs {
		if written[uid] {
			return false
		}
	}
	return true
}

// mayFault reports whether evaluating n can stop the script.  Division and
// modulo by something not provably non-zero is the only such operator in LSL;
// see divMayFault, which CheckVars uses for the same reason.
func mayFault(n Node) bool {
	found := false
	n.Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		if bin, ok := inner.(*Binop); ok && divMayFault(bin) {
			found = true
			return false
		}
		return true
	})
	return found
}

// rebinds reports whether any block between use and the declaring block home
// declares a name the substituted value reads, bound to a different variable.
// Position within the block is not consulted: a match anywhere in an enclosing
// block is enough to refuse.
func rebinds(use *LValue, home *Block, names map[string]*Source) bool {
	if len(names) == 0 {
		return false
	}
	for p := Node(use); p != nil && p != Node(home); p = p.Parent() {
		blk, ok := p.(*Block)
		if !ok {
			continue
		}
		for _, stmt := range blk.Statements {
			as, ok := stmt.(*AStatement)
			if !ok {
				continue
			}
			vd, ok := as.Node.(*VariableDecl)
			if !ok || vd.Source == nil {
				continue
			}
			if src, seen := names[vd.Source.Name]; seen && src != vd.Source {
				return true
			}
		}
	}
	return false
}

// declaresAny reports whether n declares, anywhere in its subtree, a variable
// whose name is one the substituted value reads but which is a different
// variable.
func declaresAny(n Node, names map[string]*Source) bool {
	if len(names) == 0 {
		return false
	}
	found := false
	n.Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		vd, ok := inner.(*VariableDecl)
		if !ok || vd.Source == nil {
			return true
		}
		if src, seen := names[vd.Source.Name]; seen && src != vd.Source {
			found = true
			return false
		}
		return true
	})
	return found
}
