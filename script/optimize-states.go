package script

// CheckStates validates every `state X;` against what Second Life will actually
// compile.  Both rules below were mapped by probing the live grid on
// 2026-07-27 -- scripts written straight into a script slot, bypassing lslcomp,
// and watched for chat.
//
// # The target must exist
//
// `state nosuchstate;` does not compile, in an event or a function, bare or
// nested inside anything (probed in every position below, no exceptions).
// elslc used to emit it verbatim, so a renamed or deleted state surfaced as an
// upload failure.
//
// # A state change in a global FUNCTION is accepted only in some positions
//
// The familiar rule is "global functions can't change state", and SL does say
// exactly that -- but only for some of them.  The measured behaviour:
//
//	f() { state two; }                              REFUSED
//	f() { { state two; } }                          REFUSED
//	f(integer i) { if (i) { state two; } }          compiles and runs
//	f(integer i) { if (i) state two; }              compiles and runs
//	f(integer i) { while (i) { state two; } }       compiles and runs
//	f(integer i) { do { state two; } while (i); }   compiles and runs
//	f(integer i) { for (; i; ) { state two; } }     compiles and runs
//	f(integer i) { if (i) {..} else { state two; } }    REFUSED
//	f(integer i) { if (i) { state two; } else {..} }    REFUSED
//
// So SL's checker walks statement lists, bare blocks and BOTH branches of an
// if/else, and never descends into an if-without-else body or a loop body.  One
// such ancestor anywhere on the path is enough to hide the state change from
// it, at any depth: an if-then inside an if-else compiles, and so does an
// if/else inside a loop.
//
// That is a bug in their checker rather than a design, but it is the behaviour
// scripts are written against -- `if (1) { state two; }` inside a function is
// how you change state from a function today.  elslc therefore reports what SL
// reports, no more: a state change with no shielding ancestor.
//
// # Why this runs on the final tree
//
// At the end of Optimize, and at the end of Translate on the no-optimize path,
// because the question is what the EMITTED script contains:
//
//   - a state change in code that elision removed is not reported, since it is
//     not in the output either;
//   - an $inline function may change state anywhere: the call site becomes the
//     body, and a state change in an EVENT is always fine;
//   - and, less happily, when a transformation UNSHIELDS a state change -- the
//     optimizer folds `if (1) { state two; }` down to a bare `state two;` --
//     the script elslc is about to emit is one SL will refuse, and this is
//     where that is caught instead of at upload.
func (s *Script) CheckStates() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil {
		return
	}

	defined := map[string]bool{}
	for _, st := range s.States.States {
		defined[st.Name] = true
	}

	check := func(body *Block, inFunction bool) {
		if body == nil {
			return
		}
		body.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
			sw, ok := n.(*SwitchState)
			if !ok {
				return true
			}
			if !defined[sw.Name] {
				sw.yy.Errorf(E1025, "state %s is not defined", sw.Name)
				return true
			}
			if inFunction && !shieldedFromStateCheck(sw, chain) {
				sw.yy.Errorf(E4041, "state %s: a global function may not change state here -- SL accepts it only inside an if (without else) or a loop body; or mark the function $inline", sw.Name)
			}
			return true
		})
	}

	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			check(t.Body, true)
			return false
		case *Event:
			check(t.Body, false)
			return false
		}
		return true
	})
}

// shieldedFromStateCheck reports whether sw sits under a construct SL's
// state-change checker does not descend into: the body of an if WITHOUT an
// else, or the body of a while/do/for.  chain is the ancestor chain the walk
// carries.
//
// An if WITH an else shields nothing -- SL walks both of its branches, the
// then-branch included -- which is why the two forms are told apart here.
func shieldedFromStateCheck(sw *SwitchState, chain []Node) bool {
	for _, n := range chain {
		if shieldsStateCheck(n) {
			return true
		}
	}
	// Fall back to the parent pointers (current by the time this pass runs) if
	// the walk carried no chain.
	if len(chain) == 0 {
		for p := sw.Parent(); p != nil; p = p.Parent() {
			if shieldsStateCheck(p) {
				return true
			}
			if _, atFunction := p.(*Function); atFunction {
				break
			}
		}
	}
	return false
}

func shieldsStateCheck(n Node) bool {
	switch t := n.(type) {
	case *While, *Do, *For:
		return true
	case *If:
		return t.Else == nil
	}
	return false
}

// shieldsStateChangeInFunction reports whether n is a construct inside a global
// FUNCTION whose subtree contains a state change -- i.e. whether removing n
// could leave that state change in a position SL refuses to compile (see
// CheckStates for the measured rule).
//
// Deliberately conservative: it does not ask whether some OTHER ancestor would
// still shield the state change, so a fold is occasionally skipped that would
// have been safe.  That costs a few bytes, and only in a function that changes
// state at all, which is rare; getting it wrong emits a script that cannot be
// uploaded.
func shieldsStateChangeInFunction(n Node, chain []Node) bool {
	inFunction := false
	for _, a := range chain {
		if _, ok := a.(*Function); ok {
			inFunction = true
			break
		}
	}
	if !inFunction {
		return false
	}
	found := false
	n.Walk(SelfFirst, nil, func(c Node, _ []Node, _ int) bool {
		if _, ok := c.(*SwitchState); ok {
			found = true
			return false
		}
		return !found
	})
	return found
}

// ShieldStateChanges makes every state change in a global function legal for SL
// by wrapping it in `if (1) { ... }` -- the smallest change that works.
//
// SL's checker never descends into an if-WITHOUT-else, so the wrapper hides the
// state change from it (see CheckStates for the measured rule, and note that a
// CONSTANT condition shields just as well as a variable one -- probed
// in-world).  The wrapper is semantically transparent: the body always runs.
//
// Only the offending STATEMENT is wrapped, never the function body.  Wrapping a
// value-returning function's whole body breaks SL's all-paths-return check --
//
//	integer f(integer x) { if (1) { if (x) { state two; } return 1; } }
//
// -- does not compile, because the function can now syntactically fall off the
// end.  Wrapping just the state change leaves every return where it was.
//
// Runs last, after the folds: an always-true if the optimizer removed is put
// back here, so the shape of the emitted script is what matters and earlier
// passes need not preserve it.  The wrapper cannot then be elided -- nothing
// runs after this -- and the fold that would have removed it declines anyway
// (shieldsStateChangeInFunction, optimize-const.go).
//
// Nothing is wrapped in an event handler: a state change there is always legal.
func (s *Script) ShieldStateChanges() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	s.reparentIfNeeded()

	shield := func(body *Block) {
		if body == nil {
			return
		}
		var unshielded []*SwitchState
		body.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
			if sw, ok := n.(*SwitchState); ok && !shieldedFromStateCheck(sw, chain) {
				unshielded = append(unshielded, sw)
			}
			return true
		})
		for _, sw := range unshielded {
			wrapper := &If{
				yy:   sw.yy,
				Expr: sw.yy.lex.One(),
				Body: &Block{yy: sw.yy},
			}
			if !Replace(sw, wrapper) {
				sw.yy.Errorf(E7023, "internal error: could not shield state %s", sw.Name)
				continue
			}
			wrapper.Body.(*Block).Statements = []Statement{sw}
			s.changed = true
		}
		if len(unshielded) > 0 {
			reparent(body)
		}
	}

	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Function:
			shield(t.Body)
			return false
		case *Event:
			return false // a state change in an event is always legal
		}
		return true
	})
}
