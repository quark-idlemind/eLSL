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
// Scope: this catches REMOVAL only.  A pass that merely looks THROUGH the wrapper
// -- a `case *NoFold:` added to one of the six constant evaluators -- leaves every
// node in place, so the count does not drop and this check stays quiet.  That case
// is nofold_test.go's job, and all six switches are pinned there by mutation.
//
// The count is taken before Translate (so it covers forced inlining, which runs
// there and runs even under --noopt) and checked after Optimize.

// countNoFold returns the number of NoFold nodes in the tree, and the yy of the
// first one found so a later failure can point at a real line.
func (s *Script) countNoFold() (int, yySymType) {
	n := 0
	var first yySymType
	var haveFirst bool
	s.Walk(SelfFirst, nil, func(node Node, _ []Node, _ int) bool {
		if nf, ok := node.(*NoFold); ok {
			n++
			if !haveFirst {
				first = nf.yy
				haveFirst = true
			}
		}
		return true
	})
	return n, first
}

// CheckNoFold reports a fatal error if the tree holds fewer NoFold nodes than
// want.  A drop means some pass looked through the wrapper, which silently
// removes the barrier every $no_fold test depends on.
//
// Only a DECREASE is an error.  Legitimate duplication -- inlining a function
// whose body contains a $no_fold into several call sites -- increases the count,
// and each copy is still a barrier.
func (s *Script) CheckNoFold(want int, where yySymType) {
	if want == 0 {
		return
	}
	got, _ := s.countNoFold()
	if got >= want {
		return
	}
	where.Errorf("internal error: %d of %d $no_fold barriers were removed during "+
		"optimization -- a pass looked through the wrapper (or replaced its parent), "+
		"so any test relying on those barriers is now silently a constant-fold test",
		want-got, want)
}
