package script

// The $no_fold barrier is enforced by ABSENCE: every constant evaluator in the
// package (isConstant, isTrue, isFalse, constEval, globalEval, keyOrStringConst)
// is a type switch whose default refuses an unrecognized node, so a *NoFold is
// non-constant everywhere without a single line of folding code being aware of
// it.  See the NoFold doc comment in types.go.
//
// That is a strong property and a fragile one, because it fails SILENTLY.  If a
// pass unwraps a NoFold -- or replaces its parent with something rebuilt from the
// child, which drops the wrapper without touching it -- then every test relying
// on that barrier quietly reverts to being a constant-fold test, still green.
// This file converts that silence into a compile error.
//
// VOCABULARY, because an earlier revision of this header used the opposite sense of
// the word and contradicted the function below within one commit -- in the one file
// whose whole subject is claims drifting away from code:
//
//	BYPASS    the wrapper is gone but the expression it guarded is STILL in the
//	          tree and still being optimized.  This is what this file reports.  A
//	          pass that unwraps a NoFold, or does Replace(parent, child), does it.
//	LOOK-THROUGH
//	          the wrapper is intact but a constant evaluator was taught to see past
//	          it -- a `case *NoFold:` added to one of the six.  Every node stays in
//	          place, so this file cannot see it; that is nofold_test.go's job, and
//	          all six switches are pinned there by mutation.
//	DELETION  the surrounding code went away and took the guarded expression with
//	          it.  Legitimate, common, and must NOT be reported: dead-code
//	          elimination does it, and reporting it refused valid programs.
//
// The census is taken before Translate (so it covers forced inlining, which runs
// there and runs even under --noopt) and checked after Optimize.
//
// WHAT THIS CHECK IS NOT.  It is not complete, and the incompleteness is a chosen
// trade rather than an oversight.  The census records child POINTERS, so a pass that
// rewrites the child in place AND unwraps it leaves no recorded pointer reachable
// and nothing is reported -- a false negative.  The count-based version it replaced
// had the opposite risk, a false positive, and refused valid programs.  For a check
// that aborts the compile that is the correct direction to be wrong in, but the
// guard should not be described as catching every bypass.

// noFoldCensus records, for each NoFold in the tree, the CHILD expression it
// wraps.  Identity of the child is what makes the check precise: see CheckNoFold.
type noFoldCensus struct {
	children []Expression
	where    yySymType
	found    bool
}

// censusNoFold collects one entry per NoFold node, keeping the child it wraps and
// the position of the first one for error reporting.
func (s *Script) censusNoFold() noFoldCensus {
	var c noFoldCensus
	s.Walk(SelfFirst, nil, func(node Node, _ []Node, _ int) bool {
		if nf, ok := node.(*NoFold); ok {
			c.children = append(c.children, nf.Expr)
			if !c.found {
				c.where = nf.yy
				c.found = true
			}
		}
		return true
	})
	return c
}

// CheckNoFold reports a fatal error when a barrier was REMOVED -- unwrapped, or
// its parent rebuilt from the child -- while the expression it protected stayed
// in the tree.
//
// It is NOT the guard against BYPASS, which is the other way a barrier dies: a
// `case *NoFold:` added to one of the six constant evaluators leaves every node
// exactly where it was, so nothing here can see it.  nofold_test.go is that
// guard.  Naming both of them after the same failure was how the two came to
// look interchangeable; see OptimizerSafety.md, "The $no_fold barrier is
// enforced by absence".
//
// Counting barriers is not enough, and getting that wrong made valid programs fail
// to compile: dead-code elimination legitimately deletes a `$no_fold` along with
// the statement holding it, so
//
//	list l = $no_fold([1]);        // l never used
//
// drops the count to zero through no fault of any fold pass.  A count-based check
// calls that an internal error and refuses the program.
//
// The distinction is the CHILD.  When a pass unwraps a NoFold, or replaces its
// parent with something rebuilt from the child, the child survives in the tree
// with no wrapper above it -- the barrier is gone but the expression it guarded is
// still being optimized, which is exactly the silent failure this exists to catch.
// When the surrounding code is deleted instead, the child goes with it and there is
// nothing left to protect.
//
// So: for every child recorded before, complain only if that child is still
// reachable AND no NoFold now wraps it.  Duplication is fine and needs no special
// case -- inlining a body containing a `$no_fold` into several sites gives each
// copy its own wrapper, and the original child is still wrapped.
func (s *Script) CheckNoFold(before noFoldCensus) {
	if len(before.children) == 0 {
		return
	}

	// Children still wrapped, and every node still reachable, after optimization.
	wrapped := map[Expression]bool{}
	reachable := map[Node]bool{}
	s.Walk(SelfFirst, nil, func(node Node, _ []Node, _ int) bool {
		reachable[node] = true
		if nf, ok := node.(*NoFold); ok && nf.Expr != nil {
			wrapped[nf.Expr] = true
		}
		return true
	})

	// No nil-child guard: the grammar production always supplies an expression, so
	// a NoFold with a nil child cannot be built from source -- Skip() already treats
	// it as the impossible case.  A defensive check here would be a statement nothing
	// executes, and it is not needed for safety either: a nil Expression converts to
	// a nil Node, which is a valid map key, so the lookup simply misses and reports
	// nothing.
	bypassed := 0
	for _, child := range before.children {
		if reachable[Node(child)] && !wrapped[child] {
			bypassed++
		}
	}
	if bypassed == 0 {
		return
	}
	before.where.Errorf(E7021, "internal error: %d $no_fold barrier(s) were bypassed during "+
		"optimization -- the guarded expression is still in the tree but its wrapper is "+
		"gone, so any test relying on those barriers is now silently a constant-fold test",
		bypassed)
}
