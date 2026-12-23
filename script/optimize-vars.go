package script

import "fmt"

// declBlockHasLabelAfter reports whether t's enclosing block contains a
// *Label statement at or after t's own position.  Used to block constant
// propagation of a write-once local across a jump that may bypass the
// declaration (see isLabelStmt).
func declBlockHasLabelAfter(t *VariableDecl) bool {
	aStmt, ok := t.Parent().(*AStatement)
	if !ok {
		return false
	}
	block, ok := aStmt.Parent().(*Block)
	if !ok {
		return false
	}
	idx := -1
	for i, stmt := range block.Statements {
		if stmt == Statement(aStmt) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	for _, stmt := range block.Statements[idx+1:] {
		if isLabelStmt(stmt) {
			return true
		}
	}
	return false
}

func (s *Script) ElideUnusedAssignments() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	type variable struct {
		Type  KeyWord
		Name  string
		Uid   UniqueID
		block *Block
		n     Node // The node the variable is in
	}

	var variables []variable

	// Look for multiple assignments to a variable prior to reference
	// and collapse down to the final assignment.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			for _, p := range t.Parameters {
				variables = append(variables, variable{
					Uid:   p.Source.Uid,
					Type:  p.Type,
					Name:  p.Name,
					n:     t,
					block: t.Body,
				})
			}
		case *Event:
			for _, p := range t.Parameters {
				variables = append(variables, variable{
					Uid:   p.Source.Uid,
					Type:  p.Type,
					Name:  p.Name,
					n:     t,
					block: t.Body,
				})
			}
		case *VariableDecl:
			if notGlobal(n) {
				b := t.Parent().Parent().(*Block)
				// Drop the initializer only when all execution paths through
				// the enclosing block assign the variable before any read
				// (VAssigned), and the initializer has no side effects.
				//
				// The previous condition "!= VReferenced" also accepted
				// VPartial (assigned on some branches but not all).
				// Block.variableStatus stops at the first non-VIgnored
				// statement, so a partial-write block masks any subsequent
				// read and returns VPartial instead of VReferenced.  That
				// caused initializers like "texture = SelectorTexture" to be
				// wrongly removed even though the initial value was used on
				// paths that skipped the write branch.
				if t.Value != nil && b.VariableStatus(t.Source.Uid) == VAssigned && !hasSideEffect(t.Value) {
					t.Value = nil
					changed = true
				}
				variables = append(variables, variable{
					Uid:   t.Source.Uid,
					Type:  t.Type,
					Name:  t.Name,
					n:     t,
					block: b,
				})
			}
		}
		return true
	})
	for _, v := range variables {
		s.elideAssignments(v.Uid, v.block, v.n)
	}
}

func (s *Script) elideAssignments(uid UniqueID, b *Block, d Node) {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	b.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Binop:
			if isPin(t) {
				// A `${ }$` block's stand-in store: it says the block may
				// read and write the variable, and it is never emitted.
				return true
			}
			if lv, ok := t.Left.(*LValue); ok && assignment[t.Op] && lv.Source != nil && lv.Source.Uid == uid {
				// Every rewrite below keeps only t.Right, which for a
				// `x /= z` or `x %= z` drops the division -- and with a
				// divisor not provably non-zero, the Math Error it can
				// raise.  Keep the store (C104; CheckVars has the same
				// guard).
				if divMayFault(t) {
					return true
				}
				// When the assignment's result value is consumed (it is not the
				// whole statement), replacing it with t.Right is only valid when:
				//   - t.Op == '=' (a compound assignment `x += r` evaluates to
				//     `x + r`, not `r`),
				//   - no implicit type coercion is dropped (e.g. `k = "abc"`
				//     coerces string -> key; `f = n` coerces int -> float), and
				//   - for FLOAT targets, t.Right alone is the assignment's
				//     value (assignValueIsRight).  For a local or a parameter,
				//     the only targets this pass sees, it always is: SL keeps
				//     the unrounded value of `(x = r)` there (S31 s31a), so
				//     `(f = (float)n) - 16777216.0` and `((float)n) -
				//     16777216.0` agree in every mode.  This used to ask
				//     floatSubstOK, which under keep-precision kept such a
				//     store for nothing.
				if _, isStmt := t.Parent().(*AStatement); !isStmt {
					if t.Op != '=' || lv.GetType() != t.Right.GetType() {
						return true
					}
					if lv.GetType() == FLOAT && !assignValueIsRight(s.lexer, t) {
						return true
					}
				}
				p := Node(t)
				// Set once some construct the assignment sits INSIDE can jump
				// away from it.  A jump forward can skip a later store, and a
				// jump back can reach an earlier read, so neither arm below
				// may then call this store dead.
				enclosingJump := false
				// The right operand outlives the store whenever its value is
				// consumed or it does something, since every rewrite below
				// keeps it.  Its reads of uid then still run -- and run on
				// the NEXT pass round a loop, where they read what this store
				// wrote: `for (...) { c = (g1 = c + 1); }` keeps `g1 = c + 1`,
				// which needs c advanced every time (C108).  Only a back edge
				// makes that a read of THIS store; in straight-line code the
				// right operand runs before the store and reads the old value.
				_, isStmt := t.Parent().(*AStatement)
				rhsReadsUid := (!isStmt || hasSideEffect(t.Right)) && referencesVar(t.Right, uid, nil)
				for p.Parent() != Node(b) {
					p = p.Parent()
					if p == nil {
						b.yy.Errorf(E7026, "internal error: statement not in the block")
						return true
					}
					if containsJump(p) {
						enclosingJump = true
					}
					if rhsReadsUid {
						switch p.(type) {
						case *For, *While, *Do:
							return true
						}
						if enclosingJump {
							// A jump inside something enclosing the store
							// may go back to a point before it -- the same
							// back edge, spelled with a label.
							return true
						}
					}
					// Walk up to the block that is the scope of the variable.
					// As we walk up check to see if we are referenced and if
					// so we need to keep this assignment.
					//
					// The question here is "can anything inside p read what
					// this assignment stored", and VariableStatus cannot answer
					// it: it is a SUMMARY that stops at the first touching
					// statement, so an assignment at the top of a block masks
					// every read below it.  `if (c) { i = 2; say(i); } else { i
					// = 4; say(i); } i = 3;` reported VAssigned for the if and
					// the walk deleted `i = 2` with say(i) live right after it
					// (C92).  Ask the subtree directly instead; the assignment
					// itself does not count, and neither does its own RHS:
					// it runs before the store, so it reads the old value --
					// except round a back edge, handled above (C108).
					if referencesVar(p, uid, t) {
						return true
					}
				}
				// Once at the block find the statment our parent is in
				// and then check the following statements to see if they
				// will reassign our value.
				for i, s := range b.Statements {
					if Node(s) == p {
						fakeBlock := &Block{
							Statements: b.Statements[i+1:],
						}
						switch fakeBlock.VariableStatus(uid) {
						case VAssigned:
							if !enclosingJump {
								Replace(t, t.Right)
								changed = true
							}
						case VIgnored:
							// Nothing ahead touches the variable at all, and b
							// is where it was declared -- a local goes out of
							// scope at the closing brace and a parameter goes
							// with the call -- so there is no later reader.
							// That is at least as strong a reason to drop the
							// store as VAssigned's "something ahead overwrites
							// it first"; this arm used to fall through and keep
							// it, so a trailing `id = llGetKey();` survived to
							// the end of an event (C93).
							//
							// The only way the value is read after this is
							// control going BACK over the store to a read above
							// it.  A jump in the statements ahead is already
							// covered: Jump.variableStatus answers VReferenced
							// for every variable, so fakeBlock would not be
							// VIgnored.  What that misses is a jump inside a
							// construct the store is nested in --
							//
							//	@top;
							//	say(id);
							//	if (n++ < 2) { id = llGetKey(); jump top; }
							//
							// where the statements AFTER the if are innocent
							// and the jump never appears in fakeBlock.  Hence
							// enclosingJump, collected on the way up.
							//
							// Escaping b entirely is not a path: re-entering it
							// re-runs the declaration, which re-zeroes, and a
							// parameter's block is only re-entered by a call.
							if !enclosingJump {
								Replace(t, t.Right)
								changed = true
							}
						case VReferenced:
							return true
						}
						return true
					}
				}
			}
		}
		return true
	})
}

// containsJump reports whether n's subtree carries any jump, which is to say
// whether control can leave it other than by falling out of the bottom.  A
// caller reasoning about "what runs after this" needs to know, because with a
// jump in the way statement order is not execution order.
//
// Deliberately coarse: it does not ask where the jump goes, or whether it sits
// before or after the statement the caller cares about.  The cost of being
// wrong is a miscompile; the cost of being conservative is one missed elision
// inside a construct that uses jump, break, continue or $switch.
func containsJump(n Node) bool {
	found := false
	n.Walk(SelfFirst, nil, func(m Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		if _, ok := m.(*Jump); ok {
			found = true
			return false
		}
		return true
	})
	return found
}

// referencesVar reports whether uid appears anywhere in n's subtree, ignoring
// the subtree rooted at skip.
//
// This is the precise form of the question VariableStatus only summarizes: that
// summary stops at the first statement that touches uid and reports ITS status,
// which is the right answer for "does the code ahead overwrite uid before
// reading it" and the wrong answer for "is uid read anywhere in here".  Callers
// deciding whether a store is dead need the second one -- see the C92 comment at
// the walk in elideAssignments.
//
// skip is the assignment under consideration.  Its whole subtree is excluded,
// RHS included: a read there (as in `i = i + 1`) is consumed by the very store
// being elided and disappears along with it.
func referencesVar(n Node, uid UniqueID, skip Node) bool {
	found := false
	n.Walk(SelfFirst, nil, func(m Node, _ []Node, _ int) bool {
		if found || m == skip {
			return false
		}
		if lv, ok := m.(*LValue); ok && lv.Source != nil && lv.Source.Uid == uid {
			found = true
			return false
		}
		return true
	})
	return found
}

func (s *Script) elide(n Node, what string) {
	defer s.TraceIn()()
	if _, ok := n.(*NoStatement); ok || n == nil {
		return
	}
	if what == "" {
		switch n.(type) {
		case *Function:
			what = "function"
		case *VariableDecl:
			what = "variable"
		case *State:
			what = "state"
		default:
			what = fmt.Sprintf("%T", n)
		}
	}
	s.changed = true
	yy := n.YY()
	msg := fmt.Sprintf("%s:%d: elided (%T) %s", yy.file, yy.line, n, what)
	if nm, ok := n.(Namer); ok {
		name := nm.GetName()
		// The one global `$NaN` aliases is elided under the name the author
		// wrote, like every other diagnostic about it: the message cites the
		// author's `$NaN` line, so it may not name something that line does not
		// contain (U18).  Identity, not the spelling -- a `__NaN` of the
		// script's own is a different node.
		if s.lexer != nil && s.lexer.nanDecl != nil && n == Node(s.lexer.nanDecl) {
			name = nanKeyword
		}
		msg += " " + name
	}
	s.Elided = append(s.Elided, ElidedNode{
		Node:    n,
		Message: msg,
	})
	if e, ok := n.(Elider); ok {
		e.Elide(true)
	}
}

func (s *Script) CheckVars() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()
	// Every step below reads Parent() -- Replace climbs through it, and the
	// propagation walk classifies a read by its parent -- so the pointers have
	// to be current before the first one.  A pass that leaves the tree dirty
	// (needsReparent) hands the repair to its reader, and this pass is a
	// reader: ElideDeadInits, right before the trailing CheckVars at the end
	// of Optimize, moves a CLONE of a store's right operand into the
	// declaration, and a clone's nodes have no parent at all.  Without this
	// the propagation walk found the declaration's reads with a nil parent and
	// Replace dereferenced it (C110, C112).  A stale parent is worse than a
	// nil one: Replace would patch the node it USED to belong to and leave the
	// live tree untouched.
	s.reparentIfNeeded()
	// First step is to elide statements.
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *AStatement:
			switch b := t.Node.(type) {
			case *Binop:
				if b.Left != nil && assignment[b.Op] {
					// Descend
					return true
				}
				// The operator itself can stop the script: a `/` or `%` by a
				// divisor that is not provably non-zero.  The rewrites below
				// keep only ONE operand, which discards the operator and with
				// it the fault, so this whole statement has to stay put.
				if divMayFault(b) {
					return true
				}
				le := hasSideEffect(b.Left)
				re := hasSideEffect(b.Right)
				switch {
				case le && re:
				// The kept operand moves up into the statement, so its
				// parent moves with it.  Left pointing at the discarded
				// Binop, it was a stale parent the propagation walk below
				// read -- a Replace through it patches the dead Binop and
				// leaves the statement unchanged -- and nothing marks the
				// tree dirty here for a later reader to repair.
				case le:
					s.elide(b.Right, "useless rhs")
					t.Node = b.Left
					t.Node.SetParent(t)
				case re:
					s.elide(b.Left, "useless lhs")
					t.Node = b.Right
					t.Node.SetParent(t)
				default:
					// Claim the change only once Replace has actually made
					// it: a recorded elide for a statement that is still in
					// the output makes --elides lie, and a spurious `changed`
					// re-runs the whole pass list for nothing (and, sustained,
					// aborts with loopDidNotConverge).  Same shape as the twin
					// rule in optimize-const.go.
					if Replace(t, &EmptyStatement{yy: t.yy}) {
						s.elide(t, "unused expression")
						changed = true
					}
				}
			default:
				// Any other bare expression statement computes a value
				// nothing consumes, so it is dead unless evaluating it does
				// something.  hasSideEffect answers yes for the statement
				// nodes an AStatement also carries -- a VariableDecl, a Label,
				// a Jump, a Return -- and a bare *Block is unwrapped by
				// Optimize1 before this pass ever sees one, so this arm does
				// not reach any of them.
				//
				// The shape that made this necessary is a write to a variable
				// whose last read has just gone: the write is replaced by its
				// right operand (see the Left/LValue arm below, "keep the
				// right operand so its side effects survive"), and if that
				// operand is not a Binop nothing was left to judge it.  A
				// `$no_fold(0)` RHS emitted a bare `0;` (C48).
				//
				// A bare *LValue lands here too.  It used to have an arm of
				// its own that dropped it WITHOUT asking, which was wrong in
				// principle: inline expansion overlays the caller's argument
				// on the parameter's LValue (LValue.Expr, set at
				// optimize-autoinline.go's `e.Expr = sub`), and LValue.Walk
				// descends into it, so hasSideEffect can legitimately answer
				// yes for an *LValue (C76).
				if !hasSideEffect(b) {
					if Replace(t, &EmptyStatement{yy: t.yy}) {
						s.elide(t, "unused expression")
						changed = true
					}
				}
			}
			return true
		case *GlobalList:
			ng := make([]Node, 0, len(t.Globals))
			for _, g := range t.Globals {
				// None of these actually change the
				// program so they do not need to force
				// us to re-evaluate.
				switch g.(type) {
				case nil:
				case *EmptyStatement:
				case *NoStatement:
				case *Enum:
				case *Const:
				default:
					ng = append(ng, g)
				}
			}
			t.Globals = ng
		}
		return true
	})
	if changed {
		s.needsReparent = true
	}

	s.CountVars()

	// Replace reads of write-once constant variables with their constant
	// value.  A VariableDecl with an initial value contributes Write=1;
	// if that is the only write and the value is a compile-time constant,
	// every read site can be replaced with a clone of that constant.
	// After replacement CountVars is re-run so the elision pass below
	// sees accurate Read/Write counts and can remove the now-unused decl.
	//
	// A GLOBAL initializer may name another global, in either declaration
	// order, and then it is not a literal here however constant it is.  Waiting
	// for Rewrite to fold it advanced such a chain by one link per iteration of
	// the optimize loop and refused a 48-link one outright (C64), so the
	// resolver is asked instead: it evaluates the initializer in dependency
	// order, on a copy, under these same two guards.  It answers nil for a
	// local, for a cycle, and for anything that does not reduce, and then this
	// walk behaves exactly as it did.  See optimize-globalconst.go.
	gc := newGlobalConstResolver(s)
	propagated := false
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		t, ok := n.(*VariableDecl)
		if !ok || t.Source == nil || t.Source.Write != 1 {
			return true
		}
		// $reference pins the variable; do not propagate it away.
		if t.Source.Referenced {
			return true
		}
		if t.Value == nil {
			return true
		}
		value := t.Value
		if !isConstant(value) {
			if value = gc.value(t.Source); value == nil {
				return true
			}
		}
		// An integer-valued initializer of a float variable (`float f = 7;`)
		// is an IntConstant occupying a float slot.  Propagating it verbatim
		// makes every READ an integer: `f / n` becomes integer division and
		// `[f]` becomes an integer list element, both silently wrong.  Restore
		// the float type first, exactly as FoldWriteChains and
		// FoldGlobalWriteChains already do -- this is the third propagation
		// path and the only one that was missing the guard.
		// The decl is also a float32 SLOT, so the value propagated to the read
		// sites is the one the store leaves behind -- floatSlotConst, D46/M6.
		if t.Type == FLOAT {
			if ic, ok2 := value.(*IntConstant); ok2 {
				value = floatSlotConst(ic)
			}
		}
		// A label later in the same block is a join point with unknown
		// predecessors: a jump may reach it having bypassed this
		// declaration entirely, leaving the variable at its type default
		// rather than this constant.  See FoldWriteChains/isLabelStmt for
		// the same reasoning.
		if declBlockHasLabelAfter(t) {
			return true
		}
		// When a constant list variable is read more than once, inlining it
		// at every site would duplicate the literal.  However, reads via
		// constant-indexed calls (e.g. llList2String(a, 1)) will be folded
		// away by OptimizeConstSlice once the literal is inlined, so they
		// do not contribute to bloat.  Fold those reads in place now, then
		// re-count: if more than one non-foldable read remains, keep the
		// variable rather than bloating the output.
		if cList, isList := value.(*List); isList && t.Source.Read != 1 {
			foldedAny := false
			s.Walk(DepthFirst, nil, func(inner Node, _ []Node, _ int) bool {
				lv, ok := inner.(*LValue)
				if !ok || lv.Source != t.Source || isLValue(lv) {
					return true
				}
				call, ok := lv.Parent().(*Call)
				if !ok || len(call.Parameters) == 0 || call.Parameters[0] != Expression(lv) {
					return true
				}
				var replacement Expression
				switch call.Name {
				case "llList2String", "llList2Key", "llList2Integer",
					"llList2Float", "llList2Vector", "llList2Quaternion":
					if len(call.Parameters) < 2 {
						return true
					}
					index, ok := getIndex(call.Name, call.Parameters[1], len(cList.Exprs))
					if !ok {
						return true
					}
					replacement = cList.Exprs[index].Clone().(Expression)
					if !listElemFoldOK(s.lexer, call.Name, replacement) {
						// SL returns a fixed zero/empty value for
						// a type mismatch, or narrows via float32
						// for llList2Float; don't fold.
						return true
					}
					replacement = listElemAsReturnType(replacement, listFuncElemType(call.Name), cList.yy)
				case "llList2List":
					if len(call.Parameters) < 3 {
						return true
					}
					start, stop, ok := getIndicies(call.Name, call.Parameters[1], call.Parameters[2], len(cList.Exprs))
					if !ok {
						return true
					}
					exprs := make([]Expression, stop-start+1)
					for i, e := range cList.Exprs[start : stop+1] {
						exprs[i] = e.Clone().(Expression)
					}
					replacement = &List{yy: cList.yy, Exprs: exprs}
				default:
					return true
				}
				if Replace(call, replacement) {
					changed = true
					foldedAny = true
				}
				return true
			})
			if foldedAny {
				s.CountVars()
			}
			if t.Source.Read != 1 {
				return true
			}
		}
		// Do not propagate a variable that is modified through field
		// assignment (e.g. v.x = 10).  CountVars does not count such
		// operations as writes to v, so Write==1 does not rule them out;
		// scan explicitly before touching any read site.
		fieldWrite := false
		s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
			lv, ok := n.(*LValue)
			if !ok || lv.Source != t.Source {
				return !fieldWrite
			}
			if p, ok2 := lv.Parent().(*Binop); ok2 && p.Op == '.' && isLValue(p) {
				fieldWrite = true
			}
			return !fieldWrite
		})
		if fieldWrite {
			return true
		}
		s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
			lv, ok := n.(*LValue)
			if !ok || lv.Source != t.Source || isLValue(lv) {
				return true
			}
			// Skip reads that are part of a ++/-- operation; those
			// are also writes and would make no sense with a literal.
			if p, ok2 := lv.Parent().(*Prefix); ok2 {
				if p.Op == INC_OP || p.Op == DEC_OP {
					return true
				}
			}
			if p, ok2 := lv.Parent().(*Postfix); ok2 {
				if p.Op == INC_OP || p.Op == DEC_OP {
					return true
				}
			}
			// When the read is the base of a component access (v.x), replace the
			// whole field-access Binop with the specific component value rather
			// than the literal base alone.  Substituting just the base yields
			// invalid LSL like "<1,2,3>.x" -- a component access requires an
			// addressable variable base.  Mirrors FoldWriteChains' handling.
			if parent := fieldAccessOf(lv); parent != nil && !isLValue(parent) {
				if fieldLV, ok3 := parent.Right.(*LValue); ok3 {
					if fieldVal := foldGetField(value, fieldLV.Name); fieldVal != nil {
						Replace(parent, fieldVal.Clone().(Expression))
						changed = true
						propagated = true
						return true
					}
				}
			}
			replaceKeyAware(lv, value.Clone().(Expression))
			changed = true
			propagated = true
			return true
		})
		return true
	})
	if propagated {
		s.CountVars()
	}

	if s.lexer.pragmas["no-elide"] {
		return
	}

	// Now elide any variable that either has no references or its only
	// reference is the initial assignment and the assignment makes no
	// call or does any other assignment.
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		switch t := n.(type) {
		case *Binop:
			if !assignment[t.Op] {
				return true
			}
			switch l := t.Left.(type) {
			case *LValue:
				// $reference pins the variable; external code may
				// observe writes to it, so the assignment must stay
				// even if no in-script read consumes the value.
				if l.Source.Read > 0 || l.Source.Referenced {
					return true
				}
				// An assignment is also an EXPRESSION whose value is the
				// value STORED -- which for a compound operator is NOT the
				// right operand: the value of `x += 3` is x+3.  Dropping the
				// store is therefore only safe when nothing consumes that
				// value, i.e. when the assignment IS the whole statement.
				//
				// Nil-ing Left left a half-formed Binop that Binop.String()
				// prints as just the right operand, so `integer y = (x += 3)`
				// emitted `integer y = (3)` -- y became 3 instead of 8, and SL
				// compiled it happily.  The same malformed node crashed any
				// later pass that read Left (exprNameSet nil-deref), which
				// made `gl = [(x = 3), 2];` -- nine lines of plain standard
				// LSL -- panic the compiler.
				if _, ok := t.Parent().(*AStatement); !ok {
					return true
				}
				// A dead `x /= z` or `x %= z` is still a division, and a
				// divisor that is not provably non-zero can stop the script
				// with a Math Error.  Keeping only the right operand would
				// drop the division and with it the fault, so the store
				// stays (C104).  `x = x / z` survives for the same reason
				// by another route: its right operand is the division.
				if divMayFault(t) {
					return true
				}
				// Keep the right operand so its side effects survive; it
				// becomes a bare expression statement that the unused-
				// expression elision below can then drop if it is pure.
				if Replace(t, t.Right) {
					// This write is gone, so the declaration elision below
					// may now drop the variable itself.  Without this the
					// two halves disagree: the decl would be removed while
					// a surviving write still names it.
					l.Source.Write--
					changed = true
				}
				return false
			}
		case *VariableDecl:
			if t.Source.Read > 0 {
				break
			}
			if t.Source.Write > 1 {
				break
			}
			// A write that is NOT this declaration's own initializer is still
			// somewhere in the tree -- a value-consumed assignment such as the
			// `x = 3` of `gl = [(x = 3), 2]`, which cannot be dropped because
			// something reads its value.  Removing the declaration would emit
			// a reference to an undeclared name ("Name not defined within
			// scope").  The Binop case above decrements Write when it does
			// manage to remove one.
			extraWrites := t.Source.Write
			if t.Value != nil {
				extraWrites--
			}
			if extraWrites > 0 {
				break
			}
			if t.Source.Referenced {
				break
			}
			switch parent := chain[len(chain)-1].(type) {
			case *AStatement:
				switch {
				case t.Source.Write == 0:
					s.elide(t, "unused uninitialized variable")
					parent.Node = nil
					removeIdentifier(parent, t.Source)

					changed = true
				case t.Value != nil && hasSideEffect(t.Value):
					s.elide(t, "unused initialized variable")
					parent.Node = t.Value
					// The initializer just MOVED from the VariableDecl up to
					// the AStatement; without this its parent pointer still
					// names the now-detached decl.  A later pass that edits
					// the tree through Parent() then patches the dead node and
					// leaves the live one alone.  That is exactly how
					// auto-inline came to emit a body TWICE: it inlined the
					// call, replaced it via the stale parent (writing into the
					// discarded decl), left the real statement still holding
					// the call, and inlined it again on the next fixpoint
					// iteration -- so a side-effecting callee ran twice.
					t.Value.SetParent(parent)
					removeIdentifier(parent, t.Source)
					changed = true
				default:
					s.elide(t, "unused variable")
					parent.Node = nil
					removeIdentifier(parent, t.Source)
					changed = true
				}
				return false
			case *GlobalList:
				if t.Value != nil && hasSideEffect(t.Value) {
					// Preserve the side effect so HoistNonConstGlobalInits can
					// move `g = expr;` into state_entry, where a later CheckVars
					// pass drops the dead write to `g` while keeping `expr`.
					return true
				}
				for _, g := range parent.Globals {
					if g != n {
						continue
					}
					if _, ok := g.(Elider); ok {
						s.elide(g, "")
					} else {
						t.YYp().Errorf(E7027, "Eliding type %T", g)
					}
					changed = true
					break
				}
				return true
			default:
			}
		}
		return true
	})
}
