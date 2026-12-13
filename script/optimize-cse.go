package script

// idempotentBuiltins is the whitelist of nullary built-in functions whose
// return value is invariant for the script's lifetime.  A function must be
// both NoSideEffect AND guaranteed to return the same value on every call
// within a single script run before it can be listed here.
//
// Functions like llGetScale or llGetPos are NoSideEffect but NOT here because
// external events (resize, move) can change their return value between calls.
var idempotentBuiltins = map[string]bool{
	"llGetOwner":   true,
	"llGetKey":     true,
	"llGetCreator": true,
}

// isNullaryPureBuiltin reports whether c is a call with zero parameters whose
// name is on the idempotent whitelist and whose return type is a primitive.
func isNullaryPureBuiltin(c *Call) bool {
	if len(c.Parameters) != 0 {
		return false
	}
	if !idempotentBuiltins[c.Name] {
		return false
	}
	switch c.GetType() {
	case INTEGER, FLOAT, STRING, LLKEY, VECTOR, QUATERNION, LIST:
		return true
	}
	return false
}

// isBranchBoundary reports whether stmt ends a basic block.
func isBranchBoundary(stmt Statement) bool {
	switch t := stmt.(type) {
	case *If, *While, *For, *Do, *Switch, *SwitchState,
		*Jump, *Label, *Return, *Break, *Continue, *Block:
		return true
	case *AStatement:
		if _, ok := t.Node.(*Block); ok {
			return true
		}
	}
	return false
}

// CSENullaryBuiltins replaces repeated calls to idempotent nullary built-ins
// within a single basic block with a single cached local variable.
//
// Groups with fewer than 3 calls are left unchanged.
//
// The threshold is 3 and break-even is just under 2, so the pass pays wherever
// it fires.  Measured in live Second Life 2026-08-06 with llGetUsedMemory, a
// function whose body is N copies of llOwnerSay((string)llGetOwner()) with and
// without the call cached in a local:
//
//	N            1     3     6
//	uncached   420   560   776       349 + 71N
//	cached     448   520   624       413 + 35N
//	delta      +28   -40  -152        64 - 36N   ->  break-even N = 1.8
//
// Confirmed independently by reading llGetUsedMemory off two whole scripts of
// 60 such functions each: 37668 uncached against 34596 cached, 51 bytes a site.
//
// The arithmetic this comment used to carry -- "32*3=96 bytes vs 48+32+2+3*2=88
// with CSE" -- was not wrong by a tuning increment; it was computed on emitted
// bytes, and so is the CIL model that later put break-even at 1.6 and the heap
// model that put it at 11.  None of them charges anything for a CALL SITE, and
// in world one costs about 36 bytes beyond its IL, which is the entire term that
// decides this.  Do not re-derive the threshold from a model until that is
// fixed; see the S10 measurements.
func (s *Script) CSENullaryBuiltins() {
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
		if coalesceCallsInBlock(block) {
			changed = true
		}
		return true
	})
}

func coalesceCallsInBlock(block *Block) bool {
	changed := false
	groups := map[string][]*Call{}

	// stmts captures the original slice so iteration stays stable even
	// after hoistCallGroup splices new statements into block.Statements.
	stmts := block.Statements

	flushGroups := func() {
		// Sort names so that hoisting order is deterministic when multiple
		// eligible groups share the same anchor statement.
		for _, name := range sortedKeys(groups) {
			calls := groups[name]
			if len(calls) < 3 {
				continue
			}
			if hoistCallGroup(block, calls, name) {
				changed = true
			}
		}
	}

	for _, stmt := range stmts {
		if isBranchBoundary(stmt) {
			flushGroups()
			groups = map[string][]*Call{}
			continue
		}
		stmt.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
			if n != stmt {
				if sub, ok := n.(Statement); ok && isBranchBoundary(sub) {
					return false
				}
			}
			c, ok := n.(*Call)
			if !ok || !isNullaryPureBuiltin(c) {
				return true
			}
			groups[c.Name] = append(groups[c.Name], c)
			return true
		})
	}
	// Tail: end of block -- flush any remaining groups.
	flushGroups()
	return changed
}

// hoistCallGroup introduces one cached local for the given calls, inserts the
// declaration before the first call's enclosing top-level statement, and
// replaces every call with an LValue read of the new local.
func hoistCallGroup(block *Block, calls []*Call, name string) bool {
	if len(calls) == 0 || block.yy.scope == nil {
		return false
	}
	firstCall := calls[0]

	// Walk up the parent chain from firstCall to find the direct child of
	// block that contains the first call.  This is the anchor — we insert
	// the declaration immediately before it.
	var anchor Statement
	cur := Node(firstCall)
	for cur != nil {
		p := cur.Parent()
		if p == block {
			if stmt, ok := cur.(Statement); ok {
				anchor = stmt
			}
			break
		}
		cur = p
	}
	if anchor == nil {
		return false
	}

	tempName := firstCall.yy.lex.nextVar()

	// Clone is safe because the call has zero parameters; there is no user
	// expression to duplicate, only the call node itself.
	callClone := firstCall.Clone().(*Call)

	callType := firstCall.GetType()
	vd := &VariableDecl{
		yy:   firstCall.yy,
		Type: callType,
		Name: tempName,
	}
	src := block.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)
	vd.Source = src
	vd.Value = callClone

	declStmt := &AStatement{yy: firstCall.yy, Node: vd}

	// Insert declStmt immediately before anchor in block.Statements.
	for i, s := range block.Statements {
		if s == anchor {
			tail := make([]Statement, len(block.Statements[i:]))
			copy(tail, block.Statements[i:])
			block.Statements = append(block.Statements[:i], declStmt)
			block.Statements = append(block.Statements, tail...)
			break
		}
	}

	// Replace every collected call with an LValue read of the new temp.
	for _, c := range calls {
		lv := &LValue{
			yy:     c.yy,
			Type:   src.Type,
			Name:   tempName,
			Source: src,
		}
		Replace(c, lv)
	}

	return true
}
