package script

// FlattenBlocks splices a bare nested block that declares nothing into the
// block that contains it.
//
// The eLSL expansions wrap their lowerings in a block so that any temporaries
// they need are scoped ($range's __n__/__i__, $find's index arithmetic, the
// slice-assign index temps).  When an expansion ends up needing no
// temporaries -- or the optimizer later elides the ones it made -- what is
// left is a block that only groups statements.  In LSL that block has no
// meaning at all, but it does hide its contents from passes that reason over
// one statement list: a store followed by an unconditional overwrite inside a
// nested block is not recognised as dead, and neighbouring declarations are
// not merged.
//
// This is why compiling elslc's own output a second time used to produce
// smaller code than the first compile did: re-parsing flattens nothing, but
// the second compile sees the statements in one list and can then do the
// elisions the first compile missed.  A block that declares nothing is safe
// to splice: LSL scopes only declarations, and labels are function-scoped, so
// nothing inside can be captured by the block itself.
//
// A block that DOES declare something is left alone -- merging its names into
// the parent scope could collide with a later declaration of the same name.
func (s *Script) FlattenBlocks() {
	defer s.TraceIn()()
	// The collection below reads Parent() to tell a bare block from a body,
	// so a pending reparent must be honoured first: a stale pointer hid a
	// bare block from it (G6.18).  Free when the pointers are good.
	s.reparentIfNeeded()

	// Collect first: splicing rewrites the statement list being walked.
	var flatten []*Block
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		b, ok := n.(*Block)
		if !ok {
			return true
		}
		parent, ok := b.Parent().(*Block)
		if !ok {
			// Not a bare block in a statement list: it is a function or
			// event body, or the body of an if/for/while, where the braces
			// are structural.
			return true
		}
		var isStatement bool
		for _, st := range parent.Statements {
			if st == Statement(b) {
				isStatement = true
				break
			}
		}
		if !isStatement {
			return true
		}
		if blockDeclares(b) {
			return true
		}
		flatten = append(flatten, b)
		return true
	})

	for _, b := range flatten {
		// An earlier splice may have moved this block's parent out from
		// under it; re-check rather than trusting the collected pointer.
		if _, ok := b.Parent().(*Block); !ok {
			continue
		}
		spliceStatement(b, b.Statements)
		s.changed = true
	}
}

// blockDeclares reports whether b introduces a name into its own scope, i.e.
// whether merging b's statements into the enclosing statement list would widen
// a declaration's scope.  It is the safety test for every transform that
// DISCARDS a block's braces -- FlattenBlocks' splice, Simplify's unwrap of a
// one-statement block and Optimize1's one-level merge -- and the three must ask
// the same question, so they share this one implementation rather than each
// carrying its own copy.
//
// The question is asked of the STATEMENTS and not of b.yy.scope.Identifiers,
// which is the other way it could be asked and was at one of those sites.  The
// two disagree whenever a declaration has been elided -- its scope entry
// outlives its statement -- and there the scope count says "declares" for a
// block that no longer has anything to scope, so it refuses splices that are
// safe (429 of 4039 blocks over the two corpora, +10028 bytes if this test were
// changed to match it).  It is also the wrong error direction: the scope count
// is the form that can call a block holding a live VariableDecl statement
// empty, which is the case that emits code that will not re-parse.  See
// optimize-const.go's Block case for the measurement and
// TestBlockDeclaresAsksTheStatements for the pin.
//
// A Block's statements are *AStatement wrappers, not the nodes themselves, so
// the test has to unwrap.  Testing the wrapper directly silently matches
// nothing, which discards the braces around blocks that DO declare and merges
// two same-named declarations into one scope -- the emitted text then fails to
// re-parse with "redeclaration of ...".
//
// Only DIRECT statements are examined, and that is deliberate rather than an
// oversight: a declaration nested one level deeper is inside a block of its
// own, which survives the transform intact and keeps scoping it.  Labels are
// function-scoped in LSL, so a Label is not a declaration for this purpose.
func blockDeclares(b *Block) bool {
	for _, st := range b.Statements {
		n := Node(st)
		if a, ok := st.(*AStatement); ok {
			n = a.Node
		}
		if _, ok := n.(*VariableDecl); ok {
			return true
		}
	}
	return false
}
