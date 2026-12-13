package script

import "sort"

// ReorderDecls reorders the initial contiguous run of top-level local variable
// declarations in each function/event body so the most-frequently accessed
// variables are declared first, promoting them into the 4-slot fast-access
// window (slots 1-4 cost 14 bytes/access; slots 5+ cost 15 bytes/access).
//
// Enabled by #pragma reorder-decls.
//
// Bench result (bench-param-slot, 2026-05-23): function parameters do NOT
// consume local fast slots.  Locals always get their own 1-4 window.
// fast_slots_available = 4 regardless of parameter count.
//
// Dependency handling: top-level Group B declarations (those with an
// initializer) may reference other top-level locals.  The reordering
// respects dependency edges: if a.Value references b, b is placed before a.
// A high-frequency Group B node blocked by a low-frequency dependency can be
// "separated": its init is stripped out into a standalone assignment inserted
// immediately after the reordered header, and its bare declaration is promoted
// to its frequency-ordered slot.  Separation is only done when savings exceed
// the zero-init overhead cost and the init is side-effect-free.

// zeroInitSeparationCost returns the byte cost of separating a VariableDecl's
// initializer from its declaration.  Separating adds an implicit zero-init of
// the variable before the explicit assignment.  These costs are derived from
// the bench measurements in sl_bench/results.md.
func zeroInitSeparationCost(t KeyWord) int {
	switch t {
	case INTEGER:
		return 18
	case FLOAT:
		return 22 // int + float type-tax overhead
	case STRING, LLKEY, LIST:
		return 16
	case VECTOR:
		return 53
	case QUATERNION:
		return 68
	default:
		return 18
	}
}

// ReorderDecls implements the fast-slot promotion pass.
func (s *Script) ReorderDecls() {
	defer s.TraceIn()()
	defer s.bailOnFailure()

	if !s.lexer.pragmas["reorder-decls"] {
		return
	}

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

		s.reorderBody(body)
		return true
	})
}

// reorderBody applies the fast-slot promotion reordering to one function or
// event body.
func (s *Script) reorderBody(body *Block) {
	// -------------------------------------------------------------------
	// Step 1: collect the initial contiguous run of top-level VariableDecl
	// statements (the "header").
	// -------------------------------------------------------------------
	type topDecl struct {
		stmt    *AStatement
		vd      *VariableDecl
		src     *Source
		freq    int // src.Read + src.Write
		origIdx int // position in decls slice; used for stable tie-breaking
	}

	var decls []topDecl
	headerLen := 0

	for i, stmt := range body.Statements {
		as, ok := stmt.(*AStatement)
		if !ok {
			break
		}
		vd, ok2 := as.Node.(*VariableDecl)
		if !ok2 {
			break
		}
		headerLen = i + 1
		src := vd.Source
		if src == nil {
			// Untracked variable; bail for safety.
			return
		}
		if src.Referenced || vd.StructName != "" {
			// $reference-pinned or struct-backed; cannot safely reorder.
			return
		}
		decls = append(decls, topDecl{
			stmt:    as,
			vd:      vd,
			src:     src,
			freq:    src.Read + src.Write,
			origIdx: len(decls),
		})
	}

	if len(decls) < 2 {
		return
	}

	// -------------------------------------------------------------------
	// Step 2: build the dependency graph.
	// deps[i] = set of decl indices that must be placed before decls[i].
	// -------------------------------------------------------------------
	srcToIdx := map[*Source]int{}
	for i, d := range decls {
		srcToIdx[d.src] = i
	}

	deps := make([]map[int]bool, len(decls))
	for i := range deps {
		deps[i] = map[int]bool{}
	}
	for i, d := range decls {
		if d.vd.Value == nil {
			continue // Group A: no deps
		}
		// Walk the init expression for LValue references to other header locals.
		d.vd.Value.Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
			lv, ok := inner.(*LValue)
			if !ok {
				return true
			}
			if j, found := srcToIdx[lv.Source]; found && j != i {
				deps[i][j] = true
			}
			return true
		})
	}

	// Name capture: an initializer can read an OUTER variable (a global, a
	// parameter) that a header local of the same name shadows from its own
	// declaration on -- `integer y = x; integer x = x + 1;` with a global x
	// reads the global twice, because a local's initializer is resolved before
	// the local is in scope (C106).  Hoisting the local `x` above `y` would
	// make y's x the local, so y must stay before it.  Neither may be
	// separated either: a separated init runs after the whole header, where
	// every header name is in scope, and a separated `x` would let its bare
	// declaration jump the queue.
	nameIdx := map[string]int{}
	for i, d := range decls {
		nameIdx[d.vd.Name] = i
	}
	noSep := make([]bool, len(decls))
	for i, d := range decls {
		if d.vd.Value == nil {
			continue
		}
		d.vd.Value.Walk(SelfFirst, nil, func(inner Node, _ []Node, _ int) bool {
			lv, ok := inner.(*LValue)
			if !ok || lv.Source == nil || lv.Expr != nil {
				return true
			}
			if j, found := nameIdx[lv.Name]; found && decls[j].src != lv.Source {
				noSep[i] = true
				noSep[j] = true
				if j != i {
					deps[j][i] = true
				}
			}
			return true
		})
	}

	// Side-effect ordering: for any two Group B decls where at least one has
	// a side-effecting initializer, preserve their original relative order.
	// Without this, two side-effecting inits could be swapped, changing the
	// observable order of side effects.  A pure-init Group B reordered past
	// a side-effecting Group B could also see different global state.
	sideEff := make([]bool, len(decls))
	for i, d := range decls {
		sideEff[i] = d.vd.Value != nil && hasSideEffect(d.vd.Value)
	}
	for i := 0; i < len(decls); i++ {
		if decls[i].vd.Value == nil {
			continue
		}
		for j := i + 1; j < len(decls); j++ {
			if decls[j].vd.Value == nil {
				continue
			}
			if sideEff[i] || sideEff[j] {
				deps[j][i] = true // j must be placed after i
			}
		}
	}

	// Build reverse map: blockedBy[j] = indices blocked by j.
	blockedBy := make([][]int, len(decls))
	for i := range decls {
		for j := range deps[i] {
			blockedBy[j] = append(blockedBy[j], i)
		}
	}

	// remaining[i] = count of unsatisfied dependencies.
	remaining := make([]int, len(decls))
	for i := range decls {
		remaining[i] = len(deps[i])
	}

	// -------------------------------------------------------------------
	// Step 3: priority-queue topological sort.
	// -------------------------------------------------------------------
	placed := make([]bool, len(decls))
	result := make([]*AStatement, 0, len(decls))

	// separatedStmts: assignment statements for Group B inits that were
	// separated from their declarations, with the decl's original index.
	// They are emitted in ORIGINAL declaration order: separation order is
	// frequency-driven, but a separated init may read another separated
	// variable (a = b + 1 after b = c + 1), and in valid LSL an initializer
	// only references earlier declarations, so original order satisfies
	// every such dependency.
	type sepAssign struct {
		origIdx int
		stmt    *AStatement
	}
	var separatedStmts []sepAssign

	// popBest picks the highest-frequency eligible node; ties broken by
	// original index (lower = earlier in source = preferred).
	popBest := func(eligible []int) (int, []int) {
		if len(eligible) == 0 {
			return -1, eligible
		}
		bestPos := 0
		for i := 1; i < len(eligible); i++ {
			a, b := decls[eligible[i]], decls[eligible[bestPos]]
			if a.freq > b.freq || (a.freq == b.freq && a.origIdx < b.origIdx) {
				bestPos = i
			}
		}
		idx := eligible[bestPos]
		eligible = append(eligible[:bestPos], eligible[bestPos+1:]...)
		return idx, eligible
	}

	// Build initial eligible set (all nodes with no unsatisfied deps).
	var eligible []int
	for i := range decls {
		if remaining[i] == 0 {
			eligible = append(eligible, i)
		}
	}

	for len(result) < len(decls) {
		if len(eligible) == 0 {
			// Should not happen for valid LSL (no cycles in decl deps).
			// Fall back: append all remaining in original order.
			for i, d := range decls {
				if !placed[i] {
					result = append(result, d.stmt)
					placed[i] = true
				}
			}
			break
		}

		// Before placing the next eligible node, check whether any blocked
		// Group B node has high enough frequency to justify separation.
		// We separate it (make it eligible as a bare decl) only when:
		//   - it is more frequent than the next candidate we would place, AND
		//   - its init has no side effects, AND
		//   - frequency * 1 byte > zero-init separation cost
		nextBestFreq := decls[eligible[0]].freq
		for _, ei := range eligible {
			if decls[ei].freq > nextBestFreq {
				nextBestFreq = decls[ei].freq
			}
		}

		bestSep := -1
		bestSepFreq := nextBestFreq // strictly greater required
		for i, d := range decls {
			if placed[i] || remaining[i] == 0 {
				continue
			}
			if d.vd.Value == nil || hasSideEffect(d.vd.Value) || noSep[i] {
				continue
			}
			// Separation moves this init to AFTER the whole header, so it is
			// unsound when anything in the header must run after it.  blockedBy[i]
			// captures exactly those constraints: a header init that reads this
			// variable (it would be unblocked by the bare decl and read the zero
			// init), and -- via the side-effect ordering edges -- a later
			// side-effecting init (the separated init would move past it and see
			// its writes).
			if len(blockedBy[i]) > 0 {
				continue
			}
			savings := d.freq // * 1 byte per access
			if savings <= zeroInitSeparationCost(d.vd.Type) {
				continue
			}
			if d.freq > bestSepFreq {
				bestSep = i
				bestSepFreq = d.freq
			}
		}

		if bestSep >= 0 {
			// Separate: strip the init, build an assignment statement, make eligible.
			d := &decls[bestSep]
			origInit := d.vd.Value
			d.vd.Value = nil // bare declaration
			bvYY := d.vd.yy
			assignStmt := &AStatement{
				yy: bvYY,
				Node: &Binop{
					yy: bvYY,
					Op: '=',
					Left: &LValue{
						yy:     bvYY,
						Type:   d.vd.Type,
						Name:   d.vd.Name,
						Source: d.src,
					},
					Right: origInit.Clone().(Expression),
				},
			}
			separatedStmts = append(separatedStmts,
				sepAssign{origIdx: d.origIdx, stmt: assignStmt})
			remaining[bestSep] = 0
			deps[bestSep] = map[int]bool{}
			eligible = append(eligible, bestSep)
			continue // re-evaluate eligible set with bestSep included
		}

		// Place the best eligible node.
		idx, newEligible := popBest(eligible)
		eligible = newEligible
		result = append(result, decls[idx].stmt)
		placed[idx] = true

		// Unblock dependents.
		for _, blocked := range blockedBy[idx] {
			if placed[blocked] {
				continue
			}
			remaining[blocked]--
			if remaining[blocked] == 0 {
				eligible = append(eligible, blocked)
			}
		}
	}

	if len(result) != len(decls) {
		return // something went wrong; leave body unchanged
	}

	// -------------------------------------------------------------------
	// Step 4: apply the reordering if anything changed.
	// -------------------------------------------------------------------
	changed := len(separatedStmts) > 0
	if !changed {
		for i, d := range decls {
			if result[i] != d.stmt {
				changed = true
				break
			}
		}
	}
	if !changed {
		return
	}

	// Rebuild body.Statements:
	//   [reordered decls] ++ [separated init assignments] ++ [original non-header body]
	// Separated assignments run in original declaration order (see above).
	sort.Slice(separatedStmts, func(i, j int) bool {
		return separatedStmts[i].origIdx < separatedStmts[j].origIdx
	})
	newStmts := make([]Statement, 0, len(body.Statements))
	for _, stmt := range result {
		newStmts = append(newStmts, stmt)
	}
	for _, sep := range separatedStmts {
		newStmts = append(newStmts, sep.stmt)
	}
	newStmts = append(newStmts, body.Statements[headerLen:]...)
	body.Statements = newStmts
	s.needsReparent = true
}
