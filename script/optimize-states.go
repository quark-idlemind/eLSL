package script

import "strings"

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
//
// # Why the unshielded arm no longer speaks to the author
//
// E4041's wording used to name a remedy ("SL accepts it only inside an if
// (without else) or a loop body; or mark the function $inline").  No author can
// ever have read it: ShieldStateChanges runs IMMEDIATELY before this check on
// both paths (Script.Optimize, in the no-optimize branch and at the tail) and
// wraps every unshielded state change in `if (1) { ... }`, after which
// shieldedFromStateCheck is true for all of them.  Both passes ask the SAME
// predicate about the SAME nodes, reached by the same two walks, so the sets
// cannot differ.  Its one non-wrapping path -- a failed Replace -- reports
// E7023, which is fatal, so its own deferred bailOnFailure bails before this
// pass runs at all.
//
// Measured, not only argued: an instrumented build reporting each firing saw
// ZERO over the whole ./script suite -- which does exercise the shielding, 21
// wrappers applied -- and zero over the 984 files of the src.lsl
// corpus.  There is no test for it anywhere either.
//
// Retiring the code was the other option and is the wrong one: this arm is the
// only thing standing between a shielding failure and an upload SL refuses,
// which is the job the section above says this check exists to do.  What was
// wrong was the CATEGORY, not the check -- a message that blames the author for
// a state a transformation put the tree in.  So it is now an internal-invariant
// assert, and it is tested as one (TestCheckStatesUnshieldedIsInternal) by
// unshielding a wrapped state change by hand, which is the only way in.
func (s *Script) CheckStates() {
	defer s.TraceIn()()
	defer s.bailOnFailure()

	// No early return on a state-less script.  It used to bail on
	// `s.States == nil`, which made E1025 -- "state X is not defined" -- depend
	// on whether the file happened to declare a `default` state, and suppressed
	// it entirely for the one input where it is most certainly true: a file with
	// no states at all, where EVERY `state X;` names something undefined.  T31's
	// repro, `f() { state two; }`, came back from Parse with no error, no
	// warning and a populated Result.Script.  An empty table means nothing is
	// defined; that is an answer, not a reason to skip the question.
	defined := map[string]bool{}
	if s.States != nil {
		for _, st := range s.States.States {
			defined[st.Name] = true
		}
	}
	// The OTHER claim T31 asked for, and a different one: not "you named a state
	// that does not exist" but "this file is not a whole script".  SL rejects a
	// script with no state, and one renders as the empty string here, so a
	// caller that emits the result ships an empty file.
	//
	// It is asked only when the caller says the input was meant to BE a script.
	// Nothing in the source can distinguish a script from a fragment -- 386 of
	// this suite's own INPUT blocks declare no state, and so does every header
	// and include file -- so the question belongs to whoever supplied the input;
	// see LSLParse.RequireStates.  It used to be asked in cmd/elslc's driver
	// instead, where no library consumer could hear the answer (T33).
	//
	// Reported here rather than returning, so that a state-less file which also
	// changes state gets both diagnostics: an empty table means every `state X;`
	// below names something undefined, and saying so is not noise.
	if s.lexer.requireStates && len(defined) == 0 {
		s.lexer.Errorf(E3038, "no states defined; an LSL script must have at "+
			"least a default state")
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
				sw.yy.Errorf(E1025, "state %s is not defined", sw.yy.nanName(sw.Name, sw.yy.Lookup(sw.Name)))
				return true
			}
			if inFunction && !shieldedFromStateCheck(sw, chain) {
				// An assert about ShieldStateChanges, NOT advice to the author;
				// see "Why the unshielded arm no longer speaks to the author"
				// above.
				sw.yy.Errorf(E4041, "internal error: state %s: a state change in a "+
					"global function reached the final tree unshielded, and the script "+
					"about to be emitted is one SL refuses to compile.  "+
					"ShieldStateChanges runs immediately before this check and wraps "+
					"every one of them, so this is a compiler bug", sw.Name)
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

// CheckEmptyStates refuses a state that is about to be printed with no handlers
// in it.
//
// LSL has no such form.  Measured on the live grid 2026-08-03: a hand-written
// `default { }' is refused with `(0, 10) : ERROR : Syntax error', and so are the
// exact bytes elslc used to emit for it --
//
//	default {
//	}                                     (1, 0) : ERROR : Syntax error
//	state two {
//	}                                     (7, 0) : ERROR : Syntax error
//
// -- so the rule is "a state needs at least one handler", not "a state needs
// state_entry": `default { timer() { } }' compiles.
//
// elslc's own grammar already refuses the hand-written form (state_body has no
// empty production), which left exactly one way to reach it: the `%' marker.
// `%state_entry() { }' asks for the handler to be dropped once its body is
// empty, and when it was the state's only handler the emitter printed a state
// with nothing in it, at exit 0, with no diagnostic -- silent output SL will not
// accept.  That is defect C18.
//
// # Why here and not in a pass named "elide"
//
// There is no such pass to hook.  Handler elision is decided by the PRINTER --
// Event.String returns "" for an ElideEmpty handler whose body came out empty --
// so the earliest moment the question can be answered is on a tree that no
// further pass will change the answer for.  Asking Event.ElidesToNothing rather
// than re-deriving its condition is what keeps the prediction honest.
//
// Called from two places, both after the last pass that can empty a handler or
// fill one: just before verifyGenerated on the optimized path, and beside
// CheckStates in Translate's no-optimize branch (which has no verifyGenerated of
// its own; the guard site there is LSLParse.verify, after Parse).
//
// BEFORE verifyGenerated, not after, and not at the very end beside CheckStates.
// An emptied state is exactly the miscompile the emitted-code re-parse catches,
// so when that guard is on it reports first, bails, and every tail check is
// skipped -- the author would get "internal error: generated code failed to
// re-parse" and a position in the generated text.  Ordering this ahead of it is
// what makes the SAME message come out whether the guard is on or off.
//
// And it is deliberately not left to that guard at all: it is opt-in (see
// verifyOutputEnabled) and off in the shipping CLI, so it fired for the test
// suite and never for a user -- which is how this reached a release.  A check on
// the tree also has what the re-parse cannot have: the name of the state, and of
// the handlers whose elision emptied it.
func (s *Script) CheckEmptyStates() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil {
		return
	}

	for _, st := range s.States.States {
		var elided []string
		kept := 0
		if st.Events != nil {
			for _, e := range st.Events.Events {
				if e.ElidesToNothing() {
					elided = append(elided, e.Name)
					continue
				}
				kept++
			}
		}
		if kept > 0 {
			continue
		}

		label := "state " + st.Name
		remedy := "drop the `%' from a handler this state should keep, or delete the state"
		if st.Name == "default" {
			label = "default"
			remedy = "drop the `%' from a handler default should keep -- a script cannot do without its default state"
		}

		// One report site: a code names one origin (see diagnostics.go), so the
		// wording is assembled rather than branched over two Errorf calls.
		msg := label + " has no handlers left"
		switch len(elided) {
		case 0:
			// The state arrived here with no handlers at all.  The grammar
			// cannot build that -- state_body has no empty production, and
			// nothing appends to or removes from Events.Events -- but the
			// printer would emit the same broken state for it, so say the fact
			// and skip the blame: with no `%' to point at there is no remedy to
			// name and naming one would send the reader looking for a marker
			// that is not there.
			remedy = ""
		case 1:
			msg += ": " + elided[0] + " was elided because its body is empty"
		default:
			msg += ": " + strings.Join(elided, ", ") + " were elided because their bodies are empty"
		}
		msg += ", and SL refuses a state with no handler in it"
		if remedy != "" {
			msg += "; " + remedy
		}
		st.yy.Errorf(E3024, "%s", msg)
	}
}

// CheckDuplicateEvents refuses a state that declares the same event handler
// twice.  Second Life accepts one handler per event in a state and rejects
//
//	default { state_entry() { } state_entry() { } }
//
// so emitting both is emitting a file that cannot be uploaded.
//
// # Why it runs from Translate
//
// Because it has to run in EVERY mode.  This check used to be four lines riding
// on Optimize1's rewriting walk, which `#pragma no-optimize' (and the --noopt /
// --pp flags that set it) skip entirely: elslc refused the duplicate by default
// and printed both handlers under --noopt, at exit 0, with no diagnostic.  That
// is defect C22, and the same structural cause as C12 and C13 -- a thing that
// must happen in every mode living somewhere only one mode goes.
//
// Translate is also the earliest point that can answer the question, which is
// the other half of why it belongs here: the handler list of a state is fixed by
// the PARSE.  Nothing in Translate or Optimize appends to Events.Events except
// CheckInit, and that searches for an existing state_entry first and only
// synthesizes one when default has none -- so no pass can create a duplicate
// after this, and none can hide one from it either.  A duplicate is refused
// where it was written, before any fold or elision has had a chance to make one
// of the two invisible.
//
// The three neighbouring redeclarations -- a duplicate global (E1043), a
// duplicate function (E1048) and a duplicate state (E1046) -- are all caught at
// PARSE time by scope.go, from the grammar, and were structurally immune to
// this; checked, both modes, when C22 was fixed.  A handler is the one
// declaration with no scope entry of its own, which is how it came to be checked
// somewhere else and got it wrong.
func (s *Script) CheckDuplicateEvents() {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	if s.States == nil {
		return
	}
	for _, st := range s.States.States {
		if st.Events == nil {
			continue
		}
		label := "state " + st.Name
		if st.Name == "default" {
			label = "default"
		}
		first := map[string]*Event{}
		for _, e := range st.Events.Events {
			prev, dup := first[e.Name]
			if !dup {
				first[e.Name] = e
				continue
			}
			// Reported at the SECOND declaration, with declaredAt naming the
			// first: that is the one the author is looking at, and it matches
			// what E1043/E1046/E1048 do for the other redeclarations.
			//
			// The old wording was "multiple declarations of state %s" with the
			// HANDLER's name substituted, so a duplicate state_entry was
			// reported as a duplicate `state state_entry' -- a state of that
			// name does not exist, and E1046 says almost exactly those words
			// for the redeclaration that really is one.
			e.yy.Errorf(E1010, "%s declares %s more than once%s; SL accepts one "+
				"handler per event, so merge the two bodies into one",
				label, e.Name, declaredAt(prev))
		}
	}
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
