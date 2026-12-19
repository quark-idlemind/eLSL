package script

import "fmt"

// blockChainContains reports whether blk appears anywhere in chain.
func blockChainContains(chain []*Block, blk *Block) bool {
	for _, b := range chain {
		if b == blk {
			return true
		}
	}
	return false
}

// blocksOverlap returns true when two locals can both be live at the same
// time, in which case they cannot share a slot.  Each local carries the chain
// of Block ancestors that enclose its declaration (outermost..owning block).
// Two locals overlap when one's owning block lexically encloses (or equals)
// the other's -- i.e. the owning block of one appears in the ancestor chain of
// the other.  Locals in disjoint sibling blocks never overlap.
//
// This is computed from the AST block nesting rather than the Scope.parent
// tree: passes such as auto-inline synthesize nested blocks without rebuilding
// the scope tree, leaving Scope.parent pointers that do not reflect lexical
// nesting (sibling scopes for blocks that are actually nested).  Trusting that
// stale tree merged simultaneously-live variables and miscompiled the script.
func blocksOverlap(aChain []*Block, aBlock *Block, bChain []*Block, bBlock *Block) bool {
	return blockChainContains(bChain, aBlock) ||
		blockChainContains(aChain, bBlock)
}

// hasJump returns true if any Jump node exists anywhere under n -- including
// inside a `${ }$` block, which the walk cannot see into, so it is asked
// directly.  Such a jump stays inside its block (E4080), but the passes that ask
// are declining a body on the strength of the answer, and a yes is the
// conservative one.
func hasJump(n Node) bool {
	found := false
	n.Walk(DepthFirst, nil, func(node Node, _ []Node, _ int) bool {
		switch t := node.(type) {
		case *Jump:
			found = true
		case *Sealed:
			if t.body != nil && hasJump(t.body) {
				found = true
			}
		}
		return !found
	})
	return found
}

// zeroExprForType returns the zero-value expression for the given LSL type.
// This extends zeroExprFor (which does not handle LIST) to cover all types.
func zeroExprForType(t KeyWord, yy yySymType) Expression {
	if t == LIST {
		return &List{yy: yy}
	}
	return zeroExprFor(t, yy)
}

// nameShadowedAtUse reports whether renaming src to targetName could be
// captured by a local declaration named targetName inside body.  If body
// itself declares a local named targetName, or if any nested block enclosing
// an LValue reference to src declares targetName, merging into targetName
// would bind those references to the shadowing local instead.
func nameShadowedAtUse(body *Block, src *Source, targetName string) bool {
	shadowBlocks := map[*Block]bool{}
	body.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		vd, ok := n.(*VariableDecl)
		if !ok || vd.Name != targetName {
			return true
		}
		for i := len(chain) - 1; i >= 0; i-- {
			if b, ok2 := chain[i].(*Block); ok2 {
				shadowBlocks[b] = true
				break
			}
		}
		return true
	})
	if len(shadowBlocks) == 0 {
		return false
	}
	if shadowBlocks[body] {
		return true
	}
	captured := false
	body.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		if captured {
			return false
		}
		lv, ok := n.(*LValue)
		if !ok || lv.Source != src {
			return true
		}
		for _, anc := range chain {
			if b, ok2 := anc.(*Block); ok2 && shadowBlocks[b] {
				captured = true
				return false
			}
		}
		return true
	})
	return captured
}

// MergeVars merges local variables in non-overlapping (sibling) scopes of the
// same type into a single slot, reducing per-call memory footprint.
// Enabled by #pragma merge-vars.
//
// Phase 1: merge sibling-scope locals into synthetic __ZZ* slots.
// Phase 2: reuse parameter slots for locals declared after the parameter's
// last read.
func (s *Script) MergeVars() {
	defer s.TraceIn()()
	defer s.bailOnFailure()

	if !s.lexer.pragmas["merge-vars"] {
		return
	}

	changed := false
	defer func() {
		if changed {
			s.changed = true
		}
	}()

	takenNames := collectScriptNames(s)
	slotCounter := 0

	type localVar struct {
		decl       *VariableDecl
		stmt       *AStatement // the AStatement wrapping the decl in its block
		block      *Block      // block that directly owns stmt
		blockChain []*Block    // enclosing blocks, outermost..owning (lexical nesting)
		src        *Source
	}

	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		// Handle both Function and Event bodies.
		var body *Block
		var params []*Variable
		switch fn := n.(type) {
		case *Function:
			if fn.Body == nil {
				return true
			}
			body = fn.Body
			params = fn.Parameters
		case *Event:
			if fn.Body == nil {
				return true
			}
			body = fn.Body
			params = fn.Parameters
		default:
			return true
		}

		// Skip any function/event that contains jump statements;
		// a jump could enter a scope without executing the declaration.
		//
		// And any holding a `${ }$` block: merging is a renaming, and the
		// references inside the block are out of its reach.
		if hasJump(body) || containsSealed(body) {
			return true
		}

		// syntheticUIDs tracks the UIDs of __ZZ* slots created by phase 1.
		// Phase 2 skips these (they need special removal logic not yet implemented).
		syntheticUIDs := map[UniqueID]bool{}

		// ---------------------------------------------------------------
		// Phase 1: sibling-scope merging
		// ---------------------------------------------------------------

		// Collect all local VariableDecl nodes in this body.
		var vars []localVar
		body.Walk(DepthFirst, nil, func(inner Node, innerChain []Node, _ int) bool {
			vd, ok := inner.(*VariableDecl)
			if !ok {
				return true
			}
			src := vd.Source
			if src == nil || src.IsParameter || src.Referenced {
				return true
			}
			if vd.StructName != "" {
				return true
			}
			// Find the AStatement and Block that directly own this decl.
			// innerChain is the ancestor list; walk inward-to-outward.
			var ownerStmt *AStatement
			var ownerBlock *Block
			for i := len(innerChain) - 1; i >= 0; i-- {
				if as, ok2 := innerChain[i].(*AStatement); ok2 {
					ownerStmt = as
				} else if b, ok2 := innerChain[i].(*Block); ok2 && ownerStmt != nil {
					ownerBlock = b
					break
				}
			}
			if ownerStmt == nil || ownerBlock == nil {
				return true
			}
			// Record the lexical block-nesting chain (a fresh copy; the walker
			// reuses innerChain's backing array between calls).  Used for
			// interference testing instead of the scope tree.
			var blockChain []*Block
			for _, anc := range innerChain {
				if b, ok2 := anc.(*Block); ok2 {
					blockChain = append(blockChain, b)
				}
			}
			vars = append(vars, localVar{
				decl:       vd,
				stmt:       ownerStmt,
				block:      ownerBlock,
				blockChain: blockChain,
				src:        src,
			})
			return true
		})

		if len(vars) >= 2 {
			// Partition by type; only same-type variables can share a slot.
			byType := map[KeyWord][]int{}
			for i, v := range vars {
				byType[v.decl.Type] = append(byType[v.decl.Type], i)
			}

			// Sort type keys for a deterministic processing order so that
			// the prepended slot declarations always appear in the same order.
			for _, typ := range sortedKeys(byType) {
				indices := byType[typ]
				if len(indices) < 2 {
					continue
				}

				// Build conflict graph: two variables conflict when their
				// declaring blocks overlap lexically (one encloses the other).
				sz := len(indices)
				conflicts := make([]map[int]bool, sz)
				for i := range conflicts {
					conflicts[i] = map[int]bool{}
				}
				for i := 0; i < sz; i++ {
					for j := i + 1; j < sz; j++ {
						ia, ib := indices[i], indices[j]
						if blocksOverlap(
							vars[ia].blockChain, vars[ia].block,
							vars[ib].blockChain, vars[ib].block,
						) {
							conflicts[i][j] = true
							conflicts[j][i] = true
						}
					}
				}

				// Greedy coloring: assign each variable a color so that no two
				// conflicting variables share the same color.
				color := make([]int, sz)
				for i := range color {
					color[i] = -1
				}
				for i := range indices {
					used := map[int]bool{}
					for j := range conflicts[i] {
						if color[j] >= 0 {
							used[color[j]] = true
						}
					}
					c := 0
					for used[c] {
						c++
					}
					color[i] = c
				}

				// Group by color; only process groups with >= 2 members.
				colorGroups := map[int][]int{}
				for i, c := range color {
					colorGroups[c] = append(colorGroups[c], i)
				}

				// Sort color keys for a deterministic slot-creation order.
				for _, c := range sortedKeys(colorGroups) {
					members := colorGroups[c]
					if len(members) < 2 {
						continue
					}

					// Create a slot declaration at the function/event body top.
					typ := vars[indices[members[0]]].decl.Type
					var slotName string
					for {
						slotName = fmt.Sprintf("__ZZ%d", slotCounter)
						slotCounter++
						if !takenNames[slotName] {
							takenNames[slotName] = true
							break
						}
					}

					yy := body.yy
					slotDecl := &VariableDecl{
						yy:   yy,
						Type: typ,
						Name: slotName,
					}
					// scope.Add registers slotDecl in uid2source and sets
					// slotDecl.Source automatically (see scope.go add case *VariableDecl).
					yy.scope.Add(&yy, typ, slotName, slotDecl)
					slotSrc := slotDecl.Source
					s.lexer.uid2source[slotSrc.Uid] = slotSrc
					syntheticUIDs[slotSrc.Uid] = true

					// Prepend the slot declaration to the body.
					body.Statements = append(
						[]Statement{&AStatement{yy: yy, Node: slotDecl}},
						body.Statements...,
					)

					// Transform each member: replace its VariableDecl with an
					// assignment to the slot, and rename all LValue references.
					for _, mi := range members {
						v := vars[indices[mi]]
						vd := v.decl
						vdYY := vd.yy

						// Carry each merged variable's origin onto the slot decl
						// so #pragma provenance can list them all.  (Empty when
						// the pragma is off, since nothing was stamped.)
						slotDecl.Provenance = append(slotDecl.Provenance, vd.Provenance...)

						slotLV := &LValue{
							yy:     vdYY,
							Type:   typ,
							Name:   slotName,
							Source: slotSrc,
						}

						// Use a zero-init if the original variable had no initializer,
						// unless the immediately-following statement in the same block
						// is a direct, write-only assignment to this variable -- in
						// that case the zero-init would be a dead store, so we remove
						// the decl statement from the block entirely.
						var initExpr Expression
						if vd.Value != nil {
							initExpr = vd.Value.Clone().(Expression)
						} else {
							skipZero := false
							for si, s := range v.block.Statements {
								if s != v.stmt {
									continue
								}
								if si+1 < len(v.block.Statements) {
									if as, ok := v.block.Statements[si+1].(*AStatement); ok {
										if bin, ok2 := as.Node.(*Binop); ok2 && bin.Op == '=' {
											if lv, ok3 := bin.Left.(*LValue); ok3 &&
												lv.Source == v.src &&
												bin.Right.VariableStatus(v.src.Uid) == VIgnored {
												v.block.Statements = append(
													v.block.Statements[:si],
													v.block.Statements[si+1:]...,
												)
												skipZero = true
											}
										}
									}
								}
								break
							}
							if !skipZero {
								initExpr = zeroExprForType(typ, vdYY)
							}
						}

						if initExpr != nil {
							v.stmt.Node = &Binop{
								yy:    vdYY,
								Op:    '=',
								Left:  slotLV,
								Right: initExpr,
							}
						}

						// Rename all LValue references from this member's source
						// to the slot source throughout the entire body.
						body.Walk(DepthFirst, nil, func(inner Node, _ []Node, _ int) bool {
							lv, ok2 := inner.(*LValue)
							if !ok2 || lv.Source != v.src {
								return true
							}
							lv.Name = slotName
							lv.Source = slotSrc
							return true
						})
					}

					changed = true
				}
			}
		}

		// ---------------------------------------------------------------
		// Phase 2: parameter slot reuse
		//
		// For each parameter p (type T): if p is not referenced after
		// statement lastRefIdx, any body-level local of type T declared at
		// index > lastRefIdx can be merged into p's slot (no new decl
		// needed).  The boundary must advance on WRITES as well as reads: a
		// write to p after its last read is kept by CheckVars (p has earlier
		// reads), and after a merge it would clobber the local.
		// ---------------------------------------------------------------
		if len(params) > 0 {
			// Re-scan body.Statements for body-level VariableDecls.
			// (Phase 1 may have prepended __ZZ* decls and converted inner decls
			// to assignments, so we re-scan the current state of body.Statements.)
			type bodyVar struct {
				idx       int
				decl      *VariableDecl
				src       *Source
				stmt      *AStatement
				synthetic bool // true for __ZZ* slots created by phase 1
			}
			var bodyDecls []bodyVar
			for i, stmt := range body.Statements {
				as, ok := stmt.(*AStatement)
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
				bodyDecls = append(bodyDecls, bodyVar{
					idx:       i,
					decl:      vd,
					src:       src,
					stmt:      as,
					synthetic: syntheticUIDs[src.Uid],
				})
			}

			if len(bodyDecls) > 0 {
				for _, param := range params {
					if param.Source == nil || param.Type == 0 {
						continue
					}
					if param.Source.Referenced {
						continue
					}

					// Find the last body-statement index where param is
					// referenced -- read OR written (any non-VIgnored status).
					lastRefIdx := -1
					for i, stmt := range body.Statements {
						b := &Block{Statements: []Statement{stmt}}
						if b.VariableStatus(param.Source.Uid) != VIgnored {
							lastRefIdx = i
						}
					}

					// Find the first compatible body-level candidate.
					for di := range bodyDecls {
						bv := &bodyDecls[di]
						if bv.src == nil {
							continue // already consumed by a previous param
						}
						if bv.decl.Type != param.Type {
							continue
						}
						if nameShadowedAtUse(body, bv.src, param.Name) {
							continue
						}

						if bv.synthetic {
							// Synthetic __ZZ* slot: eligible if it is not used (read or
							// written) anywhere in body.Statements[0..lastRefIdx].
							// The __ZZ* VariableDecl itself returns VIgnored for its own
							// uid, so only actual reads/writes in that range disqualify.
							if lastRefIdx >= 0 {
								prefix := &Block{Statements: body.Statements[:lastRefIdx+1]}
								if prefix.VariableStatus(bv.src.Uid) != VIgnored {
									continue
								}
							}

							// Remove the __ZZ* declaration from body.Statements.
							rmIdx := bv.idx
							body.Statements = append(
								body.Statements[:rmIdx],
								body.Statements[rmIdx+1:]...,
							)

							// Shift all bodyDecl indices that were above the removed slot.
							for di2 := range bodyDecls {
								if bodyDecls[di2].idx > rmIdx {
									bodyDecls[di2].idx--
								}
							}

							// Rename all __ZZ* LValues to param throughout body.
							oldSrc := bv.src
							body.Walk(DepthFirst, nil, func(inner Node, _ []Node, _ int) bool {
								lv, ok3 := inner.(*LValue)
								if !ok3 || lv.Source != oldSrc {
									return true
								}
								lv.Name = param.Name
								lv.Source = param.Source
								return true
							})

							bv.src = nil
							changed = true
							break
						}

						// Regular local: declaration must be after param's last
						// reference (read or write).
						if bv.idx <= lastRefIdx {
							continue
						}

						// Merge bv into param's slot.
						// Replace the VariableDecl with: param = initExpr_or_zero.
						// If the variable had no initializer, check whether the
						// immediately-following body statement is a direct, write-only
						// assignment to this variable.  If so the zero-init would be a
						// dead store -- remove the decl statement instead.
						pYY := bv.decl.yy
						var initExpr Expression
						zeroRemoved := false
						if bv.decl.Value != nil {
							initExpr = bv.decl.Value.Clone().(Expression)
						} else if bv.idx+1 < len(body.Statements) {
							if as, ok := body.Statements[bv.idx+1].(*AStatement); ok {
								if bin, ok2 := as.Node.(*Binop); ok2 && bin.Op == '=' {
									if lv, ok3 := bin.Left.(*LValue); ok3 &&
										lv.Source == bv.src &&
										bin.Right.VariableStatus(bv.src.Uid) == VIgnored {
										body.Statements = append(
											body.Statements[:bv.idx],
											body.Statements[bv.idx+1:]...,
										)
										for di2 := range bodyDecls {
											if bodyDecls[di2].idx > bv.idx {
												bodyDecls[di2].idx--
											}
										}
										zeroRemoved = true
									}
								}
							}
						}
						if !zeroRemoved {
							if initExpr == nil {
								initExpr = zeroExprForType(param.Type, pYY)
							}
							paramLV := &LValue{
								yy:     pYY,
								Type:   param.Type,
								Name:   param.Name,
								Source: param.Source,
							}
							bv.stmt.Node = &Binop{
								yy:    pYY,
								Op:    '=',
								Left:  paramLV,
								Right: initExpr,
							}
						}

						// Rename all LValue references from bv.src to param.Source.
						oldSrc := bv.src
						body.Walk(DepthFirst, nil, func(inner Node, _ []Node, _ int) bool {
							lv, ok3 := inner.(*LValue)
							if !ok3 || lv.Source != oldSrc {
								return true
							}
							lv.Name = param.Name
							lv.Source = param.Source
							return true
						})

						bv.src = nil // mark consumed so subsequent params don't reuse
						changed = true
						break // one merge per parameter
					}
				}
			}
		}

		// ---------------------------------------------------------------
		// Phase 3: same-block sequential local slot reuse
		//
		// Within any block (with no jumps in the enclosing function/event),
		// if a local `a` declared at index i is never referenced after
		// statement j > i, a same-type local `b` declared at index j can
		// reuse `a`'s slot:
		//   - `T b = a;` -> delete decl, rename b -> a (zero extra store)
		//   - `T b = expr;` -> `a = expr;`, rename b -> a
		//   - `T b;` -> delete decl if S[j+1] unconditionally overwrites b,
		//     else `a = <zero>;`, rename b -> a
		//
		// Saves both CODE space (~41B per eliminated migrating local slot)
		// and RUNTIME heap (overwriting a dead list/string local lets Mono
		// GC collect the old object before the new one is kept live).
		// ---------------------------------------------------------------
		if mergeSameBlockVars(body) {
			changed = true
		}

		s.needsReparent = true
		return true
	})
}

// stmtsRefSource reports whether any LValue anywhere in stmts refers to src.
func stmtsRefSource(stmts []Statement, src *Source) bool {
	found := false
	for _, st := range stmts {
		if found {
			break
		}
		st.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if found {
				return false
			}
			if lv, ok := n.(*LValue); ok && lv.Source == src {
				found = true
				return false
			}
			return true
		})
	}
	return found
}

// exprRefsSource reports whether any LValue anywhere in e refers to src.
func exprRefsSource(e Expression, src *Source) bool {
	if e == nil {
		return false
	}
	found := false
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		if lv, ok := n.(*LValue); ok && lv.Source == src {
			found = true
			return false
		}
		return true
	})
	return found
}

// nameShadowedInChildren reports whether any nested *Block inside blk declares
// a DIFFERENT local named targetName (vd.Source != targetSrc) that encloses an
// LValue reference to src.
func nameShadowedInChildren(blk *Block, targetSrc, src *Source, targetName string) bool {
	shadowBlocks := map[*Block]bool{}
	blk.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		vd, ok := n.(*VariableDecl)
		if !ok || vd.Name != targetName || vd.Source == targetSrc {
			return true
		}
		for i := len(chain) - 1; i >= 0; i-- {
			if b, ok2 := chain[i].(*Block); ok2 {
				shadowBlocks[b] = true
				break
			}
		}
		return true
	})
	if len(shadowBlocks) == 0 {
		return false
	}
	captured := false
	blk.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		if captured {
			return false
		}
		lv, ok := n.(*LValue)
		if !ok || lv.Source != src {
			return true
		}
		for _, anc := range chain {
			if b, ok2 := anc.(*Block); ok2 && shadowBlocks[b] {
				captured = true
				return false
			}
		}
		return true
	})
	return captured
}

// exprAssignsSource reports whether e is a direct, write-only assignment to
// src (`src = rhs` where rhs does not reference src).
func exprAssignsSource(e Expression, src *Source) bool {
	bin, ok := unwrapExpr(e).(*Binop)
	if !ok || bin.Op != '=' {
		return false
	}
	lv, ok := bin.Left.(*LValue)
	return ok && lv.Source == src && !lv.isField() && !exprRefsSource(bin.Right, src)
}

// overwritesBeforeRead reports whether stmts unconditionally assigns to src
// before any read or other reference to src.  When allowScan is false, only
// stmts[0] is inspected.
func overwritesBeforeRead(stmts []Statement, src *Source, allowScan bool) bool {
	limit := len(stmts)
	if !allowScan && limit > 1 {
		limit = 1
	}
	for k := 0; k < limit; k++ {
		st := stmts[k]
		if as, ok := st.(*AStatement); ok {
			if e, ok2 := as.Node.(Expression); ok2 && exprAssignsSource(e, src) {
				return true
			}
		} else if f, ok := st.(*For); ok && f.Expr1 != nil {
			if el, ok2 := f.Expr1.(*ExprList); ok2 {
				for _, ie := range el.Exprs {
					if exprAssignsSource(ie, src) {
						return true
					}
					if exprRefsSource(ie, src) {
						return false
					}
				}
			} else if exprAssignsSource(f.Expr1, src) {
				return true
			}
		}
		if stmtsRefSource(stmts[k:k+1], src) {
			return false
		}
	}
	return false
}

// mergeSameBlockVars merges sequential non-overlapping same-type local
// declarations within every block of body.
func mergeSameBlockVars(body *Block) bool {
	changed := false
	body.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		blk, ok := n.(*Block)
		if !ok || len(blk.Statements) < 2 {
			return true
		}
		inLoop := false
		for _, anc := range chain {
			switch anc.(type) {
			case *For, *While, *Do:
				inLoop = true
			}
		}
		if mergeInSingleBlock(blk, inLoop) {
			changed = true
		}
		return true
	})
	return changed
}

// mergeInSingleBlock merges sequential non-overlapping same-type locals inside
// a single block blk.
func mergeInSingleBlock(blk *Block, inLoop bool) bool {
	changed := false
	for j := 1; j < len(blk.Statements); j++ {
		asB, ok := blk.Statements[j].(*AStatement)
		if !ok {
			continue
		}
		vdB, ok := asB.Node.(*VariableDecl)
		if !ok {
			continue
		}
		srcB := vdB.Source
		if srcB == nil || srcB.IsParameter || srcB.Referenced || vdB.StructName != "" || vdB.Type == 0 {
			continue
		}

		// Find an earlier same-type declaration `a` in blk that has no
		// references after statement j.  Prefer a candidate that is literally
		// `vdB.Value` (`T b = a;`) so the store disappears completely.
		var copySrc *Source
		if vdB.Value != nil {
			if lv, ok := unwrapExpr(vdB.Value).(*LValue); ok && lv.Source != nil && !lv.isField() {
				copySrc = lv.Source
			}
		}

		var targetA *VariableDecl
		for pass := 0; pass < 2 && targetA == nil; pass++ {
			for i := 0; i < j; i++ {
				asA, ok := blk.Statements[i].(*AStatement)
				if !ok {
					continue
				}
				vdA, ok := asA.Node.(*VariableDecl)
				if !ok {
					continue
				}
				srcA := vdA.Source
				if srcA == nil || srcA.IsParameter || srcA.Referenced || vdA.StructName != "" {
					continue
				}
				if vdA.Type != vdB.Type {
					continue
				}
				if pass == 0 && srcA != copySrc {
					continue
				}
				// In SL Mono, an uninitialized local relies on method-entry
				// `.locals init` rather than re-zeroing on loop re-entry.
				// Never merge a later write into an uninitialized loop-local.
				if vdA.Value == nil && inLoop {
					continue
				}
				// `a` must have no references (reads or writes) after statement j.
				if stmtsRefSource(blk.Statements[j+1:], srcA) {
					continue
				}
				// Renaming `b` -> `a` must not be captured by a nested `a`.
				if nameShadowedInChildren(blk, srcA, srcB, vdA.Name) {
					continue
				}
				targetA = vdA
				break
			}
		}
		if targetA == nil {
			continue
		}

		srcA := targetA.Source
		targetA.Provenance = append(targetA.Provenance, vdB.Provenance...)

		// Decide how to rewrite statement j.
		removed := false
		if copySrc == srcA {
			// `T b = a;` where `a` is dead after j: delete declaration entirely.
			blk.Statements = append(blk.Statements[:j], blk.Statements[j+1:]...)
			removed = true
		} else if vdB.Value != nil {
			aLV := &LValue{
				yy:     vdB.yy,
				Type:   targetA.Type,
				Name:   targetA.Name,
				Source: srcA,
			}
			asB.Node = &Binop{
				yy:    vdB.yy,
				Op:    '=',
				Left:  aLV,
				Right: vdB.Value.Clone().(Expression),
			}
		} else {
			// `T b;` (no initializer): delete if subsequent statements
			// unconditionally overwrite b before any read of b; otherwise
			// zero-assign `a`.  For heap types (list/string), only inspect the
			// immediately-following statement so the old heap object in `a` is
			// released promptly rather than kept live across intervening work.
			allowScan := targetA.Type != LIST && targetA.Type != STRING
			if overwritesBeforeRead(blk.Statements[j+1:], srcB, allowScan) {
				blk.Statements = append(blk.Statements[:j], blk.Statements[j+1:]...)
				removed = true
			} else {
				aLV := &LValue{
					yy:     vdB.yy,
					Type:   targetA.Type,
					Name:   targetA.Name,
					Source: srcA,
				}
				asB.Node = &Binop{
					yy:    vdB.yy,
					Op:    '=',
					Left:  aLV,
					Right: zeroExprForType(targetA.Type, vdB.yy),
				}
			}
		}

		// Rename all LValue references to srcB in subsequent statements of blk.
		startIdx := j + 1
		if removed {
			startIdx = j
		}
		for k := startIdx; k < len(blk.Statements); k++ {
			blk.Statements[k].Walk(DepthFirst, nil, func(inner Node, _ []Node, _ int) bool {
				lv, ok := inner.(*LValue)
				if !ok || lv.Source != srcB {
					return true
				}
				lv.Name = targetA.Name
				lv.Source = srcA
				return true
			})
		}

		if removed {
			j--
		}
		changed = true
	}
	return changed
}
