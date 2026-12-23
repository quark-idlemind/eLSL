package script

import (
	"sort"
)

// AutoInline inlines user-defined functions when it is profitable to do so
// according to the CIL break-even formula.
//
// It is enabled by the "auto-inline" pragma and is experimental.
//
// A function with N call sites is inlined when:
//
//	N * (C - I) < D
//
// where D = RuntimeBytes of the function definition, C = estimated CIL
// CodeSize of the function body, and I = CILCallOverhead (6 bytes per site).
// When C <= I the function is always inlined regardless of N.
//
// Functions with multiple return paths are inlined using a result variable
// and a jump to a trailing label, which may increase bytecode size when the
// function body is large.  The pragma exists so the trade-off can be
// evaluated per-script.
// inlinePass performs one inlining sweep and reports whether it inlined any
// call.  When forcedOnly is true only $inline (forced) functions are
// considered; otherwise cost-profitable functions are considered too (gated by
// the auto-inline pragma inside shouldInline).  $no_inline functions are never
// inlined.  See shouldInline for the policy.
func (s *Script) inlinePass(forcedOnly bool) (didInline bool) {
	defer s.TraceIn()()
	defer s.bailOnFailure()
	// FULL reparent, not reparentIfNeeded: inlining edits the tree through
	// Parent() (autoFindEnclosingStmt walks up; Replace patches the parent's
	// slot), so a stale parent pointer left by an earlier pass makes it write
	// the replacement into a DETACHED node while the live statement keeps the
	// original call.  The call is then inlined AGAIN on the next fixpoint
	// iteration and a side-effecting callee runs twice.  Earlier passes move
	// expressions between nodes (an if/while condition or a variable
	// initializer becoming a statement of its own) without always marking the
	// tree dirty, so "if needed" is not a safe basis here.
	reparent(s)

	// Phase 1: count call sites for each user-defined function and record the
	// caller->callee edges so the break-even decision can account for cascade:
	// a function inlined into a caller that is itself inlined N times appears N
	// times in the output, not once.
	callCount := map[string]int{}
	funcByName := map[string]*Function{}
	// edges[callee][callerContext] is the number of calls to callee that appear
	// directly inside callerContext (a function or event name).
	edges := map[string]map[string]int{}
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if fn, ok := n.(*Function); ok {
			funcByName[fn.Name] = fn
			return true
		}
		c, ok := n.(*Call)
		if !ok {
			return true
		}
		src := c.yy.Lookup(c.Name)
		if src == nil {
			// An unresolved name, NOT a builtin.  A builtin resolves, and its
			// src.Node is a *Function with a nil Body, so it passes both this
			// check and the *Function check below and is counted here like any
			// other callee; Phase 2 is where it drops out, on `f.Body == nil`.
			// A name that resolves to nothing is an undeclared callee, already
			// diagnosed elsewhere -- there is nothing to count.
			return true
		}
		if _, ok := src.Node.(*Function); !ok {
			return true
		}
		callCount[c.Name]++
		ctx := autoFindContext(c)
		if edges[c.Name] == nil {
			edges[c.Name] = map[string]int{}
		}
		edges[c.Name][ctx]++
		return true
	})

	// effectiveCopies(name) estimates how many times the body of function `name`
	// will appear in the final output once every profitable caller is inlined.
	// A call inside a caller that will itself be inlined is multiplied by that
	// caller's own effective copy count; a call inside an event -- or a function
	// that will not be inlined -- counts once.  Without this, the break-even
	// formula uses the raw direct call count and under-counts cascade: e.g. a
	// helper called once from a function that is inlined twice ends up with two
	// copies, not one.  willInline mirrors shouldInline but feeds it the
	// effective count.  The recursion climbs the call graph toward events;
	// candidates are non-recursive (recursive functions are excluded below), and
	// a `computing` guard keeps any unexpected cycle finite.
	// Functions that lie on a call cycle are never inlined -- see
	// autoCallCycles for why, and C75 for what happens when they are.  Computed
	// here rather than in Phase 2 because willInline has to know it too: a
	// caller that cannot be inlined does not multiply its callees' copies.
	cyclic := autoCallCycles(s)

	copiesMemo := map[string]int{}
	computing := map[string]bool{}
	willInlineMemo := map[string]bool{}
	willInlineDone := map[string]bool{}
	var effectiveCopies func(name string) int
	willInline := func(name string) bool {
		if willInlineDone[name] {
			return willInlineMemo[name]
		}
		f := funcByName[name]
		res := f != nil && !cyclic[name] && s.shouldInline(f, effectiveCopies(name))
		willInlineDone[name] = true
		willInlineMemo[name] = res
		return res
	}
	effectiveCopies = func(name string) int {
		if v, ok := copiesMemo[name]; ok {
			return v
		}
		if computing[name] {
			return callCount[name] // cycle guard: fall back to the direct count
		}
		computing[name] = true
		total := 0
		for ctx, c := range edges[name] {
			if ctx != name && willInline(ctx) {
				total += c * effectiveCopies(ctx)
			} else {
				total += c
			}
		}
		computing[name] = false
		copiesMemo[name] = total
		return total
	}

	// Phase 2: collect (call, function) pairs for profitable functions.
	// Walk DepthFirst so a nested call is collected (and therefore inlined in
	// Phase 3) before the call that encloses it.  Inlining innermost-first
	// means an enclosing call no longer sees an un-inlined inner call as a
	// side effect, so it does not force an unnecessary argument temp.
	type candidate struct {
		call *Call
		fn   *Function
	}
	var candidates []candidate
	recursiveReported := map[string]bool{}
	s.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		c, ok := n.(*Call)
		if !ok || isPin(c) { // a `${ }$` block's stand-in call is not a call site
			return true
		}
		src := c.yy.Lookup(c.Name)
		if src == nil {
			return true
		}
		f, ok := src.Node.(*Function)
		if !ok || f.Body == nil {
			return true
		}
		if forcedOnly && !f.Inlined {
			return true
		}
		if cyclic[f.Name] {
			// A forced $inline function cannot be expanded if it can reach
			// itself; the definition is dropped (Function.String returns ""),
			// so silently skipping would leave dangling calls.  Error instead
			// (once per function, not per call site).  Say which kind of cycle
			// it is: for a mutually recursive pair "is recursive" names a call
			// the author cannot find in the function it is reported against.
			if f.Inlined && !recursiveReported[f.Name] {
				recursiveReported[f.Name] = true
				why := "is recursive"
				if !autoIsRecursive(f) {
					why = "is part of a call cycle"
				}
				f.yy.Errorf(E4001, "$inline function %s() %s and cannot be inlined", f.Name, why)
			}
			return true
		}
		if !s.shouldInline(f, effectiveCopies(c.Name)) {
			return true
		}
		candidates = append(candidates, candidate{c, f})
		return true
	})

	// Phase 3: inline each candidate and collect per-function records.
	//
	// The shouldInline re-check below is NOT redundant with the one in Phase 2
	// (the filter that collects candidates).  It fires, and the test case
	// `test-inline-recheck` is the counterexample: with the re-check disabled
	// that case inlines all four sites and its OUTPUT changes.
	//
	// It fires because a callee's BODY can grow between the two checks, within
	// a single Phase 3.  Phase 2 walks DepthFirst, so a call to g inside f's
	// body is collected before the calls to f; Phase 3 splices g into f first,
	// and f's break-even is then re-evaluated against a body bigger than the
	// one Phase 2 priced.  No later optimize ITERATION is needed, which is why
	// 46 single-shot probes saw zero firings -- a 550-shape sweep of
	// (g-size, f-size, call-count) reaches it in 65.
	//
	// What Phase 2 does pre-empt is a re-check that differs through n, the call
	// count.  That is a separate quantity and it cannot move here:
	//
	//   - the n argument is the same at both sites.  effectiveCopies memoizes
	//     into copiesMemo and nothing invalidates it during Phase 3.
	//   - the cascade count is already priced in by that Phase-2 filter.
	//     effectiveCopies is recursive and consults willInline, which calls
	//     shouldInline, so Phase 2 already knows the whole chain: a callee
	//     whose copies multiply through an inlined caller is judged there with
	//     the grown count in hand.
	//
	// So the re-check is load-bearing on exactly one axis, body cost, and is a
	// no-op on the other.  Removing it would inline callees the cost model says
	// are no longer worth it -- a size regression, not a miscompile, since
	// inlining is behaviour-preserving either way.
	//
	// Bodies only grow from inlining, so once a function fails the re-check it
	// will never become profitable again; noInline caches that to skip the
	// remaining call sites without recomputing CIL cost.
	type inlineSite struct {
		context string // enclosing event or function name at the call site
		file    string
		line    int
	}
	type inlineRecord struct {
		fn        *Function
		callCount int
		cost      CILCost
		// credit and slotCharge are the caller-side terms AT DECISION TIME.
		// They cannot be recomputed when the records are printed: by then
		// the calls they were computed from have been inlined away and
		// autoCallerAccounting answers 0.
		credit     int
		slotCharge int
		sites      []inlineSite
	}
	var recordOrder []string
	records := map[string]*inlineRecord{}
	noInline := map[string]bool{}
	// Sites skipped because inlining a state change there would be observable.
	type declinedSite struct {
		fn, context, file string
		line              int
	}
	var declined []declinedSite
	// Sites skipped because the body reads a local whose declaration it can
	// jump past, and the call is in a loop (refuseSkippedLocal).
	var declinedSkipped []declinedSite

	for _, cand := range candidates {
		if noInline[cand.fn.Name] {
			continue
		}
		if !s.shouldInline(cand.fn, effectiveCopies(cand.fn.Name)) {
			noInline[cand.fn.Name] = true
			continue
		}
		// A state change may be inlined only where NOTHING runs after the call:
		// inlining moves it from the callee into the caller, so anything the
		// caller had left to do would be skipped that it previously ran.  At a
		// tail call there is nothing left and the two are identical.
		//
		// Deliberately not cached in noInline: this is a property of the SITE.
		// One call site failing must not disqualify the others, which is the
		// whole point -- the idiom worth inlining is a large handler factored
		// into a helper called in tail position.
		//
		// $inline is exempt: the author asked for the body here and gets it.
		// U10 warns separately when that lands inside a function.
		if !cand.fn.Inlined && changesState(cand.fn) && !autoInTailPosition(cand.call) {
			// Declining is silent by design -- nothing is wrong and warning on
			// every skipped inline would be constant noise.  But the author
			// with auto-inline on can reasonably wonder why THIS function never
			// inlines when others do, so record it for show-inlines.
			if s.lexer.pragmas["show-inlines"] {
				declined = append(declined, declinedSite{
					fn:      cand.fn.Name,
					context: autoFindContext(cand.call),
					file:    cand.call.yy.file,
					line:    cand.call.yy.line,
				})
			}
			continue
		}
		// A forced $inline call is type-checked HERE because in a moment there
		// will be no call left to check.  autoInlineOne replaces it with the
		// callee's body and binds each argument by overlaying it on the
		// parameter's *LValue (`e.Expr = sub`) -- and LValue.GetType answers the
		// PARAMETER's declared type, never the overlay's, so from that instant the
		// argument's own type is invisible to every type check in the compiler.
		//
		// That is C31.  CheckAsWritten (C24/C25) runs later in Translate and, for
		// `$inline string g(list l) { return llList2String(l, 0); }` called
		// `g("abc")`, walks an expansion whose types all agree: the argument hides
		// behind `list l`.  Only the optimize loop strips the overlay -- Optimize1
		// in argument position, foldConstLValue for a literal -- so the loop's own
		// CheckUndefined saw `llList2String("abc", 0)` and refused it, and --noopt,
		// where nothing strips it, emitted that call and exited 0 for a script
		// Second Life will not take.
		//
		// An ORDINARY call was never affected, in either mode, and that asymmetry
		// is the whole of the defect: its *Call node survives Translate, so
		// CheckAsWritten checks it.  This gives the $inline call the same check at
		// the last moment it exists -- so both modes now say the same thing, and
		// say it about the call the author wrote rather than about a builtin
		// somewhere inside the expanded body.
		//
		// FORCED only.  An AutoInline candidate is expanded from inside the
		// optimize loop, long after CheckAsWritten has checked its call.
		if cand.fn.Inlined && !s.checkInlineCall(cand.call) {
			// Ill-typed: leave the call where it is rather than expand a body
			// whose parameter bindings do not type-check.  bailOnFailure ends this
			// pass, and with it Translate, before anything downstream can meet the
			// call that stayed -- and skipping the expansion is also what keeps
			// the E7004 below from adding a second complaint about the same call.
			continue
		}
		// Capture call-site info before the node may be replaced.
		site := inlineSite{
			context: autoFindContext(cand.call),
			file:    cand.call.yy.file,
			line:    cand.call.yy.line,
		}
		// Same reason: the parent chain is gone once the call is replaced.
		callerFn := autoEnclosingFunc(cand.call)
		intoFunction := callerFn != nil
		// The caller-side terms have to be read BEFORE the splice below:
		// they are computed from the calls to cand.fn still in the tree,
		// and inlining is what removes them.
		credit, slotCharge := 0, 0
		if records[cand.fn.Name] == nil {
			slotCharge, credit = s.autoCallerAccounting(cand.fn, CILFunctionCost(s, cand.fn))
		}
		inlined, why := s.autoInlineOne(cand.call, cand.fn)
		if inlined {
			// Preserve named `$init f` blocks when f is inlined: once all calls
			// to f are inlined, WalkStates elides f and CheckInit would drop
			// f.Inits.  When f has a single call site inside another function,
			// attach f.Inits to that caller so reachability stays coupled;
			// otherwise promote f.Inits to s.Inits so WalkStates keeps its
			// dependencies live and CheckInit splices it into state_entry.
			if cand.fn.Inits != nil && len(cand.fn.Inits.Statements) > 0 {
				if callerFn != nil && callerFn != cand.fn && callCount[cand.fn.Name] == 1 {
					if callerFn.Inits == nil {
						callerFn.Inits = &StatementList{yy: cand.fn.Inits.yy}
					}
					callerFn.Inits.Statements = append(callerFn.Inits.Statements, cand.fn.Inits.Statements...)
				} else {
					for _, st := range cand.fn.Inits.Statements {
						if blk, ok := st.(*Block); ok {
							s.Inits = append(s.Inits, &Init{yy: blk.yy, Block: blk})
						}
					}
				}
				cand.fn.Inits = nil
			}
			// U10.  Putting a state change into a FUNCTION changes that
			// function's contract for its own callers: it now ends there,
			// yielding the return type's zero value, and whatever followed the
			// call inside it no longer runs.  The $inline was written on the
			// callee, so the consequence lands a level away from the directive.
			//
			// Not warned for an event.  There the emitted code reads
			// `state next;` followed by more statements, and "a state change in
			// an event aborts the handler" is the rule every LSL programmer
			// knows -- what you see is what happens.  Inside a function the same
			// text reads as though it continues, and knowing it does not
			// requires the far more obscure function-level rule.
			// Only for a FORCED $inline.  An auto-inline that got here already
			// passed the tail-position gate, so it is behaviour-preserving and
			// there is nothing to warn about -- warning anyway would fire on
			// every safe inline AND claim the author wrote "$inline" when they
			// did not.
			if cand.fn.Inlined && intoFunction && changesState(cand.fn) &&
				!s.lexer.warnSuppressed(site.file, site.line) {
				s.lexer.Warnf(W9200, "%s:%d: $inline %s() puts a state change inside %s(), "+
					"which now ends there: code after the call in %s() will not run, "+
					"and %s() returns its type's zero value to ITS callers",
					site.file, site.line, cand.fn.Name, site.context, site.context, site.context)
			}
			// $used(F) must stay TRUE when F's definition disappears through
			// inlining rather than elision (optimize-used.go).
			s.lexer.usedInlined[cand.fn.Name] = true
			rec := records[cand.fn.Name]
			if rec == nil {
				rec = &inlineRecord{
					fn:         cand.fn,
					callCount:  callCount[cand.fn.Name],
					cost:       CILFunctionCost(s, cand.fn),
					credit:     credit,
					slotCharge: slotCharge,
				}
				records[cand.fn.Name] = rec
				recordOrder = append(recordOrder, cand.fn.Name)
			}
			rec.sites = append(rec.sites, site)
			s.changed = true
			s.needsReparent = true
			didInline = true
		} else if why == refuseSkippedLocal && !cand.fn.Inlined {
			if s.lexer.pragmas["show-inlines"] {
				declinedSkipped = append(declinedSkipped, declinedSite{
					fn: cand.fn.Name, context: site.context, file: site.file, line: site.line,
				})
			}
		} else if cand.fn.Inlined {
			// Forced inline that autoInlineOne could not perform (e.g. a void
			// function used as an expression, or an unhandled call context).
			// The definition will not be emitted, so this must be an error
			// rather than a silently dropped call.
			cand.call.yy.Errorf(E7004, "$inline function %s() could not be inlined at this call site: %s", cand.fn.Name, inlineFailureReason(cand.call, cand.fn, why))
		}
	}

	// Phase 4: emit one grouped comment block per inlined function.
	// effectiveMult returns the total number of times a call site in the
	// named context ends up in the final output, following the inlining
	// chain recursively.  A context not in records was not inlined, so it
	// contributes exactly one copy.
	var effectiveMult func(context string) int
	effectiveMult = func(context string) int {
		callerRec := records[context]
		if callerRec == nil {
			return 1
		}
		total := 0
		for _, site := range callerRec.sites {
			total += effectiveMult(site.context)
		}
		return total
	}

	if s.lexer.pragmas["show-inlines"] && len(declined) > 0 {
		s.lexer.Commentf("//:")
		s.lexer.Commentf("//: Not inlined -- a state change with code after the call site.")
		s.lexer.Commentf("//: Inlining would move the state change into the caller, which would")
		s.lexer.Commentf("//: then stop there instead of running on.  A call in TAIL position")
		s.lexer.Commentf("//: (nothing after it in the enclosing body) inlines normally.")
		for _, d := range declined {
			s.lexer.Commentf("//: declined %s() in %s() [%s:%d]", d.fn, d.context, d.file, d.line)
		}
	}
	if s.lexer.pragmas["show-inlines"] && len(declinedSkipped) > 0 {
		s.lexer.Commentf("//:")
		s.lexer.Commentf("//: Not inlined -- a jump skips a local's declaration, and the call is in a loop.")
		s.lexer.Commentf("//: A call starts with its locals zeroed; an inlined copy would keep the")
		s.lexer.Commentf("//: value from one pass of the loop to the next.")
		for _, d := range declinedSkipped {
			s.lexer.Commentf("//: declined %s() in %s() [%s:%d]", d.fn, d.context, d.file, d.line)
		}
	}
	// The other silent refusal, and the one an author is likeliest to file a
	// bug about: a function on a call cycle is never a candidate at all, so it
	// appears in none of the accounting below.  Say so rather than leave it
	// unexplained.  Sorted, because the cycle set comes out of a map.
	if s.lexer.pragmas["show-inlines"] && len(cyclic) > 0 && !s.lexer.cyclicShown {
		var names []string
		for name := range cyclic {
			if callCount[name] > 0 && funcByName[name] != nil {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			sort.Strings(names)
			s.lexer.cyclicShown = true
			s.lexer.Commentf("//:")
			s.lexer.Commentf("//: Not inlined -- these functions can reach themselves through the")
			s.lexer.Commentf("//: call graph (directly, or around a cycle of several functions).")
			s.lexer.Commentf("//: Inlining one step of a cycle is not supported; see C75.")
			for _, name := range names {
				f := funcByName[name]
				s.lexer.Commentf("//: recursive %s() [%s:%d]", name, f.yy.file, f.yy.line)
			}
		}
	}
	if s.lexer.pragmas["show-inlines"] {
		s.lexer.Commentf("//:")
		s.lexer.Commentf("//: Inlining:\n")
		for _, name := range recordOrder {
			rec := records[name]
			f := rec.fn
			D := rec.cost.RuntimeBytes
			// InlineCodeSize, matching shouldAutoInline: what a copy costs.
			C := rec.cost.InlineCodeSize
			I := cilCallOverhead(f)
			n := len(rec.sites)
			// The caller-side terms are part of what the decision compared;
			// without them a credit-tipped inline prints old_cost less than
			// inline_cost and looks like a mistake.
			credit := rec.credit
			if credit > 0 || rec.slotCharge > 0 {
				s.lexer.Commentf("//: inlined %s() [%s:%d] function_cost=%d call_count=%d inline_cost=%d call_cost=%d slot_charge=%d caller_credit=%d",
					f.Name, f.yy.file, f.yy.line, D, rec.callCount, C, I, rec.slotCharge, credit)
			} else {
				s.lexer.Commentf("//: inlined %s() [%s:%d] function_cost=%d call_count=%d inline_cost=%d call_cost=%d",
					f.Name, f.yy.file, f.yy.line, D, rec.callCount, C, I)
			}
			D += credit
			effectiveCopies := 0
			hasCascade := false
			for _, site := range rec.sites {
				mult := effectiveMult(site.context)
				effectiveCopies += mult
				if mult > 1 {
					hasCascade = true
					s.lexer.Commentf("//:    %s [%s:%d] x%d", site.context, site.file, site.line, mult)
				} else {
					s.lexer.Commentf("//:    %s [%s:%d]", site.context, site.file, site.line)
				}
			}
			if hasCascade {
				s.lexer.Commentf("//:    old_cost=%d inline_cost=%d effective_copies=%d effective_inline_cost=%d",
					D+n*I, n*C+rec.slotCharge, effectiveCopies, effectiveCopies*C)
			} else {
				s.lexer.Commentf("//:    old_cost=%d inline_cost=%d", D+n*I, n*C+rec.slotCharge)
			}
		}
	}
	return didInline
}

// AutoInline is the cost-based inlining pass run inside the Optimize loop.  It
// also picks up any $inline (forced) calls, though inlineForced has normally
// already expanded those in Translate.
func (s *Script) AutoInline() { s.inlinePass(false) }

// inlineForced expands every $inline (forced) function to a fixpoint.  It runs
// in Translate so $inline works regardless of the auto-inline pragma and even
// under --noopt (Optimize, and thus AutoInline, does not run there).  Cascading
// -- a $inline function that calls another $inline function -- is handled by
// repeating until no forced call remains; direct recursion is rejected in
// inlinePass.
func (s *Script) inlineForced() {
	for s.inlinePass(true) {
	}
}

// checkInlineCall gives one call the conformance check CheckAsWritten gives
// every call that survives Translate, and reports whether it passed -- false
// means a diagnostic has just been filed about it.  See the call site in
// inlinePass for why a forced $inline call cannot wait for CheckAsWritten.
//
// The body is checkUndefinedNode's, unchanged and shared, so an $inline call and
// an ordinary one are refused by the same code, on the same rule, with the same
// message: `g parameter `list l' passed string "abc"'.  Sharing is also what
// keeps E2003 (and E2002, and E1006) at the one call site TestDiagnosticCodes
// requires.
//
// `lower` is false, as it is for CheckAsWritten and for the same reason: this
// runs from Translate, ahead of the lowerings, so the tree still holds eLSL
// extensions that will only look well-typed once a later pass has rewritten
// them.  The exemptions that buys -- an argument whose type is not settled
// until the string concatenation is coerced, chiefly -- are exactly the ones a
// $inline call needs too, and refusing any of them would trade C31's
// silent-wrong-output for a rejects-valid-input defect (C12's shape).
//
// It reports by comparing the fatal flag rather than by returning from the
// check, because a script that was ALREADY failing must not have its remaining
// inlines suppressed: the errors after the first are what an author fixes in the
// same pass.
func (s *Script) checkInlineCall(c *Call) bool {
	was := s.yy.lex.fatal
	s.checkUndefinedNode(c, false)
	return s.yy.lex.fatal == was
}

// inlineRefusal is why autoInlineOne declined a call.  It travels from the
// guard that refused to inlineFailureReason, which has to name THAT cause: a
// forced $inline that cannot be performed is an error, and an error that blames
// the wrong thing gives advice that does not work.
//
// Recording the cause where it happens replaced re-deriving it afterwards from
// the call site.  The re-derivation tested the shapes it knew about and blamed
// evaluation order for everything else, so a value function with no return
// statement, or a call inside $no_fold(...), was told to move the call to a
// temporary -- which changed nothing.
type inlineRefusal int

const (
	refuseNone         inlineRefusal = iota // inlined
	refuseShadowPinned                      // a caller name shadowing a global the body uses cannot be renamed
	refuseVoidValue                         // a void call used as a value (a for-init or for-post clause is not one)
	refuseNoReturn                          // a value function whose body has no return statement
	refuseNoSubstArm                        // autoSubstituteExpr has no arm for the call's parent
	refuseLoopSlot                          // statements needed in a slot the loop re-evaluates
	refuseForInitOrder                      // statements needed in a for-init, ahead of an effect to their left
	refuseNoBlock                           // statements needed, and no block holds the enclosing statement
	refuseEvalOrder                         // an observable body would be hoisted over earlier-evaluated work
	refuseFloatStore                        // the __result store would round a float a real call returns unrounded
	refuseFloatReturn                       // keep-precision: SL may return the value narrow, and the spliced expression is not
	refuseSkippedLocal                      // a jump skips a local's declaration, and the call site runs more than once
)

// inlineFailureReason explains why a forced $inline could not be performed
// here, given the cause autoInlineOne recorded.  `$inline` is a promise -- the
// body appears at the call site or the program is refused -- so the refusal has
// to say what to change, not merely that it happened.
//
// Most causes come from the general strategy: a body that needs STATEMENTS
// (more than one return, or parameter temps) has to put them somewhere, and
// several causes are a place with no room for them.  A cause with no specific
// advice says the call site is not supported, rather than naming a reason that
// is not the real one.
func inlineFailureReason(c *Call, f *Function, why inlineRefusal) string {
	switch why {
	case refuseShadowPinned:
		return "a local variable or parameter in scope here has the same name as a global that " + f.Name + "() uses, and it cannot be renamed out of the way because it is $reference'd.  Rename it"
	case refuseVoidValue:
		return "a void function cannot be used as an expression; call it as its own statement"
	case refuseNoReturn:
		// CheckReturns would report this as E3006 "missing return statement",
		// but it runs in Optimize, after inlineForced -- and the definition of
		// an $inline function is never emitted, so it must be said here.
		return "it is declared to return " + f.Return.String() + " but its body has no return statement, so there is no value to put here.  Add a return statement"
	case refuseNoSubstArm:
		return "this call site is not supported: the inliner cannot put the body's value " + inlineSubstPlace(c) + ".  Assign the call to a variable in a statement of its own and use that, or drop $inline and let it be a call"
	case refuseForInitOrder:
		// The init clause holds expressions, not statements, so a body that
		// needs statements goes in front of the whole loop -- which is what
		// autoInlineVoidForClause does when it can.  This cause means it could
		// not: the body is observable and something to the call's left in a
		// comma list would be reordered.  "Call it as its own statement" is
		// right, and the missing half is WHERE, since the init clause is
		// already a statement position.
		return "its body needs statements, and this is " + slotForInit + ", which holds expressions rather than statements -- they would have to run before the loop, ahead of the init expressions to its left.  Move the init clause out and run its expressions as statements ahead of the loop, in the order they are written"
	case refuseLoopSlot:
		slot := autoLoopExprSlot(c)
		if slot == "" {
			slot = autoForClauseSlot(c)
		}
		if slot == slotForPost {
			// Same cause as a condition -- re-evaluated every iteration, nowhere
			// to put the statements -- but a different fix: the loop body
			// already runs each time, so moving the call there needs no
			// restructuring.
			return "its body needs statements, and this is " + slot + ", which is re-evaluated every iteration -- there is nowhere to put them that runs each time.  Move the call to the end of the loop body, or drop $inline and let it be a call"
		}
		return "its body needs statements, and this is " + slot + ", which is re-evaluated every iteration -- there is nowhere to put them that runs each time.  Rewrite the loop so the call is a statement, e.g. `while (1) { integer t = " + inlineCallSketch(f) + "; if (!t) $break; ... }`, or drop $inline and let it be a call"
	case refuseNoBlock:
		// ORDER MATTERS: ask "is there a block at all?" BEFORE "is the
		// enclosing statement a braceless body?".  autoEnclosingStmtInBlock,
		// the guard that refused, returns false for two different endings -- it
		// met a control-flow node holding a bare statement, or it ran off the
		// top having met no Block.  A call in a GLOBAL INITIALIZER is the
		// second: its parents run up to the globals list.  Asked
		// braceless-first, such a program was told to brace an if/while/for/do
		// it does not contain, around a body that does not exist (C10).
		//
		// autoFindEnclosingStmt separates them: it returns a block for the
		// braceless case (the else-if that reaches it still sits inside one),
		// and nil only when there is no enclosing block at all.
		if _, encBlock, _ := autoFindEnclosingStmt(c); encBlock == nil {
			return "its body needs statements and there is no enclosing block to hold them: this call is not inside a function or event.  Do the initialization in a $init block or an event instead, e.g. `$init { " + inlineInitTarget(c) + " = " + inlineCallSketch(f) + "; }`"
		}
		return "its body needs statements, and this call is the braceless body of an if/while/for/do, so they would land outside it.  Put that body in braces"
	case refuseFloatStore:
		return "its body needs statements, so its result would have to be held in a float variable, and a float variable rounds to single precision where a returned float may not (#pragma keep-precision is on).  Store the call's result in a float variable yourself (`float r = " + inlineCallSketch(f) + ";`) and use that, or drop $inline and let it be a call"
	case refuseFloatReturn:
		return "#pragma keep-precision is on, and SL may hand back this function's result at single or at full precision while the inlined expression is always full precision.  Store the call's result in a float variable yourself (`float r = " + inlineCallSketch(f) + ";`) and use that, store the value in a float variable before returning it, or drop $inline and let it be a call"
	case refuseSkippedLocal:
		name := skippedLocalRead(f.Body).Name
		return "a jump in it skips the declaration of " + name + ", and this call is in a loop -- the inlined " + name + " would keep its value from one pass to the next, where a call starts with it zeroed.  Declare " + name + " ahead of the jump, or drop $inline and let it be a call"
	case refuseEvalOrder:
		return "inlining it here would move its side effects ahead of subexpressions that LSL evaluates first (binop operands run right-to-left, call arguments left-to-right).  Assign the call to a temporary on its own statement, then use that"
	}
	return "this call site is not supported.  Assign the call to a variable in a statement of its own and use that, or drop $inline and let it be a call"
}

// inlineSubstPlace names, for inlineFailureReason, where a call stands when
// autoSubstituteExpr has no arm for its parent.
func inlineSubstPlace(c *Call) string {
	if _, ok := c.Parent().(*NoFold); ok {
		return "inside $no_fold(...)"
	}
	return "where this call stands"
}

// inlineCallSketch writes a call to f the way the author would type it, for use
// inside a suggested rewrite: `f()` when it takes no arguments and `f(...)` when
// it does.  A suggestion is only followed if it reads like code, and `two(...)`
// for a function declared `two()` reads like a typo.
func inlineCallSketch(f *Function) string {
	if len(f.Parameters) == 0 {
		return f.Name + "()"
	}
	return f.Name + "(...)"
}

// inlineInitTarget names the variable a call is initializing, for the suggested
// rewrite of a global initializer.  Falls back to a placeholder if the call is
// not in an initializer after all -- the message is still true, only less
// specific.
func inlineInitTarget(c *Call) string {
	for cur := Node(c); cur != nil; cur = cur.Parent() {
		if vd, ok := cur.(*VariableDecl); ok {
			return vd.Name
		}
	}
	return "g"
}

// shouldInline is the inlining policy.  $no_inline never inlines; $inline
// always inlines (forced, ignoring cost); otherwise inline only when the
// auto-inline pragma is set and the CIL break-even formula (shouldAutoInline)
// predicts a memory saving.
func (s *Script) shouldInline(f *Function, n int) bool {
	// A `f() ${ }$` function is never inlined (E0021 refuses $inline on one),
	// and nor is one holding a sealed block: the inliner renames the callee's
	// names as it copies the body and cannot reach the hidden ones.
	if f.NoInline || isSealedFunction(f) || containsSealed(f.Body) {
		return false
	}
	if f.Inlined {
		// $inline is the author asking for the body at the call site, which is
		// what they get -- including the state-change timing change described
		// in changesState below.
		return true
	}
	if !s.lexer.pragmas["auto-inline"] {
		return false
	}
	// NOTE: changesState is deliberately NOT checked here.  Whether inlining a
	// state change is observable depends on the CALL SITE, not the function, so
	// it is decided per candidate in inlinePass -- see autoInTailPosition.
	// Checking it here would cache "never inline this" for the whole function
	// and lose the tail-call sites, which are safe and are the ones worth
	// having.
	return s.shouldAutoInline(f, n)
}

// changesState reports whether f contains a state change, which makes it
// ineligible for AUTOMATIC inlining: inlining one is observable, and the author
// did not ask for it.
//
// Measured in-world 2026-07-27.  A state change inside a FUNCTION is DEFERRED:
// the function returns, the rest of the event handler runs, and the switch
// happens when the handler ends.  Executed directly in an EVENT it aborts the
// handler on the spot.  Inlining moves the statement from the first position to
// the second, so
//
//	f() { if (1) { state two; } }
//	default { state_entry() { llOwnerSay("start"); f(); llOwnerSay("after"); } }
//
// says "start after" as a call and only "start" once inlined -- the same script,
// two behaviours, with nothing in the source to say which.  A cost model must
// not make that choice.  ($inline still may: the author asked, and the README
// says what it costs.)
func changesState(f *Function) bool {
	if f == nil || f.Body == nil {
		return false
	}
	found := false
	f.Body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if _, ok := n.(*SwitchState); ok {
			found = true
			return false
		}
		return !found
	})
	return found
}

// shouldAutoInline returns true when inlining function f at n call sites
// is predicted to reduce total script memory.
//
// Break-even formula (all units: CIL bytes):
//
//	D = RuntimeBytes(f)   -- cost of keeping the function definition
//	C = CodeSize(f)       -- instruction bytes of the function body
//	L = MigLocalBytes(f)  -- migration cost of the body's locals+params, which
//	                         re-instantiates in EVERY inlined copy (D counts it
//	                         once; each copy pays it again in the caller frame)
//	I = cilCallOverhead(f)-- fixed call-site cost removed by inlining (the call
//	                         base ~48, plus ~13 for a value-returning function)
//
// Per inlined copy the caller frame grows by C (duplicated code) + L
// (duplicated local/param slots) and shrinks by I (the removed call site).
//
// Inline when: D + n*I > n*(C+L)  i.e.  n*(C+L-I) < D  (when C+L > I)
//
//	always inline         (when C+L <= I)
//
// I is the real Mono call-site cost, not the bare ldarg.0+call opcode (6) the
// model charged before recalibration -- undercounting I made inlining look far
// less profitable than it is, so the old model skewed too conservative.
// Omitting L had the opposite skew: it charged only the code (C) per copy and
// ignored that the callee's locals migrate into the caller at every site, so a
// helper with several locals inlined at n>=2 sites looked profitable when its
// duplicated frames actually grew the script (a user script displayString).
func (s *Script) shouldAutoInline(f *Function, n int) bool {
	if n == 0 {
		return false
	}
	// _getPrimNames is a synthesized helper that the reachability sweep keeps
	// even when unreached (see optimize-elide.go): its definition survives
	// inlining, so the break-even's assumption that inlining removes the
	// definition (saving D) is false.  Inlining it only duplicates its body at
	// the call site while the dead definition stays -- always a loss.
	if f.Name == "_getPrimNames" {
		return false
	}
	cost := CILFunctionCost(s, f)
	D := cost.RuntimeBytes
	// Per-copy code growth.  InlineCodeSize, not CodeSize: an inlined copy
	// accesses the substituted arguments (locals), not live parameters, and
	// the two are priced differently since the 2026-08-08 recalibration.
	//
	// NOT plus MigLocalBytes: whether the copy's slots pay migration cost
	// depends on the DESTINATION frame, not on whether f itself migrated.
	// That charge is per caller, in the walk below.  (For a non-leaf f every
	// destination migrates -- f's own calls move in -- so the walk charges
	// exactly what the old C+MigLocalBytes did; for a leaf f inlined into a
	// migrating caller the old formula charged nothing, and the N-sweep of
	// 2026-08-08 measured ~74 real bytes a copy for a one-local helper:
	// inlined copies grew the script at ~217/copy against a modelled 89,
	// which put the break-even at 4 call sites when the measured flip is 2.)
	C := cost.InlineCodeSize
	I := cilCallOverhead(f)
	slotCharge, credit := s.autoCallerAccounting(f, cost)

	if C <= I && slotCharge == 0 {
		// Inlining saves bytes at every call site; always inline.
		return true
	}
	// Integer break-even: inline when the copies' growth is less than the
	// keep-side cost: the definition, the call sites, and -- for callers
	// whose only calls are to a leaf f -- the migration machinery those
	// callers stop paying once the calls are inlined away (~270 base plus
	// their own slots; the leaf-to-non-leaf step measured ~270 live).
	//
	// n is the cascade-aware effective copy count; slotCharge is computed
	// from the DIRECT sites the walk can see, so a cascade under-counts it
	// slightly -- conservative in the direction of the (already
	// conservative) measured residuals.
	return n*(C-I)+slotCharge < D+credit
}

// autoCallerAccounting walks f's callers once and returns the two caller-side
// terms of the break-even:
//
// slotCharge: for every call site whose destination still migrates after
// inlining, the migration cost of the slots an inlined copy adds to that
// frame -- f's locals, a __result variable for a value-returning f, and a temp
// for any parameter the body writes (a read-only parameter is substituted away
// and adds no slot).  Measured live 2026-08-08 (N-sweep, RESULTS.md): ~37 a
// slot, the same rate the callee's own frame would have paid.  Plus, ONCE per
// destination, the return temps the copies' own calls newly need there (C80,
// see destRetTemps).
//
// credit: for every caller whose ONLY calls are to a leaf f and which has no
// loop, the migration machinery it stops paying when those calls are inlined
// away: the migration base plus its own locals' and parameters' slots.  Zero
// credit unless f is a leaf (inlining a non-leaf f moves f's calls into the
// caller, which then migrates as before) or when f contains a state change
// (the tail-position gate can leave sites uninlined).  Callers whose other
// calls are to functions that will themselves be inlined are not credited --
// that would need a fixpoint over the whole candidate set.
//
// NOT credited: the C60 return temp a destination might be thought to stop
// holding once the f() calls that supplied it are gone.  C81 added that credit
// on both branches and it was REFUTED in world: a USER call that returns a
// value carries no per-method migratable temp at all (0.0 bytes/method over 96
// methods), so there is nothing there to give back.  See
// Documentation/CILCostModel.md, "Measured at zero for USER calls".
func (s *Script) autoCallerAccounting(f *Function, cost CILCost) (slotCharge, credit int) {
	fLeaf := !cost.HasCalls && !cost.HasLoop && !changesState(f)

	// The slots one inlined copy adds to the destination, in two parts.
	// The body's locals live in the copy's own block, so under
	// #pragma merge-vars sibling copies share them and they are charged
	// once per destination rather than per site (measured 2026-08-08: a
	// four-local helper inlined three times cost 1396 plain and 1080 with
	// merge-vars, the 316 recovered being the eight merged slots).  The
	// __result variable is declared in the destination's own scope, which
	// MergeVars does not touch, so it stays per site.
	//
	// That __result variable is a REAL LSL local that autoInlineOne declares
	// once per expansion (`integer _v_3;` in the enclosing block), not the CIL
	// return temp of C60: a second copy in the same destination declares a
	// second _v_N, so this charge is rightly per site.  The C60 temps -- one per
	// distinct return type per METHOD -- are a separate, per-destination charge;
	// see destRetTemps below.
	mergeVars := s.lexer.pragmas["merge-vars"]
	ctx := buildSlotMap(f)
	localSlots := 0
	for _, t := range ctx.locals {
		localSlots += localMigCost(t)
	}
	// Parameters add a slot only at sites where the expansion makes an
	// argument temp.  Mirror the dominant needsTemp conditions from
	// autoInlineOne per (param, argument) pair below; the two rarer ones
	// (name capture, float rounding) are left uncharged -- a slight
	// undercount on unusual sites.
	var bodyWrites map[string]bool
	bodySECall := false
	if f.Body != nil {
		bodyWrites, bodySECall = autoBodyWriteNames(f.Body)
	}
	needsTempCharged := func(p *Variable, arg Expression) bool {
		return autoHasSideEffect(arg) || autoArgStaleAfterBody(arg, bodyWrites, bodySECall) ||
			(f.Body != nil && autoParamIsWritten(p, f.Body))
	}
	// autoSimpleSubstBody is f's half of "will this site take autoInlineOne's
	// simple substitution path?"; siteSimple below adds the per-site half.
	// See siteSlots for why the question is asked at all.
	simpleRet := autoSimpleSubstBody(f)
	keepPrec := s.lexer.keepPrecision()
	siteSimple := func(c *Call) bool {
		if simpleRet == nil {
			return false
		}
		if keepPrec && f.Return == FLOAT && !autoFloatReturnSubstOK(c, simpleRet.Expr) {
			return false
		}
		// Any argument temp puts a statement in front of the body, so
		// `len(body.Statements) == 1` fails and the general strategy runs.
		// ALL of autoInlineOne's needsTemp conditions are tested here, not
		// just the three that are charged above: over-predicting "general"
		// only keeps the old charge, while over-predicting "simple" would
		// drop a slot that really exists.  (autoArgCaptured is not among
		// them: a one-statement `return' body declares no local, so its
		// localNames set is empty and it can never fire.)
		for i, p := range f.Parameters {
			if i >= len(c.Parameters) {
				return false // arity mismatch -- keep the conservative charge
			}
			arg := c.Parameters[i]
			if needsTempCharged(p, arg) ||
				(p.GetType() == FLOAT && !floatSubstOK(s.lexer, arg)) ||
				(f.Body != nil && autoParamIsFieldBase(p, f.Body) && autoArgFoldsToLiteral(arg)) {
				return false
			}
		}
		return true
	}
	// siteSlots is the migration cost of the slots one inlined copy adds to its
	// destination frame at call site c: the __result variable and any argument
	// temp the expansion makes.
	//
	// The __result variable is charged only where autoInlineOne will actually
	// declare one.  Its simple substitution path -- a body that is exactly one
	// `return expr;`, with no argument temp to prepend -- replaces the call with
	// the return expression and declares no `_v_N` at all, so charging it there
	// is charging for a variable the compiler never emits.  C80 left the charge
	// unconditional because predicting the strategy couples the accounting to
	// autoInlineOne's guards; the corpus says the coupling pays, since 305 of the
	// 1035 value-returning inline sites under a forced `-P auto-inline` take that
	// path (C81).
	siteSlots := func(c *Call) int {
		extra := 0
		if f.Return != 0 && !siteSimple(c) && !autoDirectReturnSite(c, f) {
			extra += localMigCost(f.Return)
		}
		for i, p := range f.Parameters {
			if i >= len(c.Parameters) {
				break
			}
			if needsTempCharged(p, c.Parameters[i]) {
				extra += localMigCost(p.GetType())
			}
		}
		return extra
	}
	// siteSlotCount is siteSlots counted in SLOTS rather than bytes, for the
	// two-slot discount below, which is keyed on how many slots the frame ends
	// up holding and not on what they cost.  The two must stay in step: every
	// branch that adds bytes there adds one here.
	siteSlotCount := func(c *Call) int {
		n := 0
		if f.Return != 0 && !siteSimple(c) && !autoDirectReturnSite(c, f) {
			n++
		}
		for i, p := range f.Parameters {
			if i >= len(c.Parameters) {
				break
			}
			if needsTempCharged(p, c.Parameters[i]) {
				n++
			}
		}
		return n
	}

	// destRetTemps is the charge for the CIL return temps the copies make this
	// destination need (C80).  A migrating method holds one migratable temp per
	// DISTINCT return type among the BUILT-IN calls it makes -- once per method,
	// not per call site (C60), and nothing at all for a user call (C87).  The
	// slot is cilRetTempCost whatever the type, not localMigCost(t) (C88).
	// Inlining moves f's calls into the destination, so a built-in return type
	// that the destination has no call of yet costs it a new temp.
	//
	// Charged ONCE per destination however many copies land there, because the
	// temp is per method: two copies of the same body share the destination's
	// one temp of each type.
	//
	// A type the destination already makes a BUILT-IN call of is not charged
	// (otherRets -- it holds that temp either way).  otherRets is first-order,
	// like the `others` count beside it: a call whose own function is inlined
	// later could take its type away with it, and a user call among the others
	// contributes nothing to begin with.
	//
	// f's own return type used to be exempt too, on the reasoning that the f()
	// calls being inlined away were themselves supplying a temp of that type.
	// C87 measured that temp at zero -- a user call supplies none -- so the
	// exemption is GONE: `integer f()` whose body calls llGetFreeMemory() leaves
	// its destination holding an integer temp it did not hold before.
	destRetTemps := func(otherRets map[KeyWord]bool) int {
		charge := 0
		for _, t := range cost.RetTypes {
			if otherRets[t] {
				continue
			}
			charge += cilRetTempCost
		}
		return charge
	}

	caller := func(params []*Variable, body *Block) {
		if body == nil {
			return
		}
		callsF, others, loops := 0, 0, false
		var sites []*Call
		otherRets := map[KeyWord]bool{}
		body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			switch c := n.(type) {
			case *Call:
				if c.Name == f.Name {
					callsF++
					sites = append(sites, c)
				} else {
					others++
					// Only a BUILT-IN call leaves a return temp in this
					// destination's frame; a user call leaves none (C87), so
					// one among the others does not spare the copies' temps.
					if t := c.GetType(); t != 0 && !cilCallIsUser(c) {
						otherRets[t] = true
					}
				}
			case *While, *Do, *For:
				loops = true
			}
			return true
		})
		if callsF == 0 {
			return
		}
		if fLeaf && others == 0 && !loops {
			// This caller stops migrating once f is inlined away, so the
			// copies' slots are free here and the caller's own machinery
			// is saved.  No return-temp charge either: fLeaf means f makes
			// no calls, so cost.RetTypes is empty and there is nothing to
			// move in.
			credit += cilMigrationBase
			cctx := buildSlotMapParts(params, body)
			for _, t := range cctx.locals {
				credit += localMigCost(t)
			}
			for _, p := range params {
				credit += localMigCost(p.GetType())
			}
			// ... but a frame of exactly two slots never cost the sum of its
			// two slots in the first place (C89), so crediting the sum would
			// hand back 16 bytes the destination was not paying.  otherRets is
			// empty on this branch (others == 0), so the count is just these.
			credit -= twoSlotDiscount(len(cctx.locals) + len(params))
			// Nothing further.  The frame this caller stops saving does hold
			// C60 return temps that MigLocalBytes never counted -- but with
			// others == 0 every call it makes is to f, a USER call, and those
			// were measured to carry no temp (see the function comment).
			return
		}
		// Destination keeps migrating: every copy's slots are charged,
		// including per-site argument temps.  Body locals are shared
		// across sibling copies when merge-vars is on, charged per copy
		// otherwise.
		added := 0
		for _, c := range sites {
			slotCharge += siteSlots(c)
			added += siteSlotCount(c)
		}
		if mergeVars {
			slotCharge += localSlots
			added += len(ctx.locals)
		} else {
			slotCharge += callsF * localSlots
			added += callsF * len(ctx.locals)
		}
		slotCharge += destRetTemps(otherRets)
		for _, t := range cost.RetTypes {
			if !otherRets[t] {
				added++
			}
		}
		// C89: a frame holding EXACTLY TWO migratable slots costs 16 less than
		// its two slots do.  It is one pool -- locals, parameters and return
		// temps together -- so moving copies in can carry the destination's
		// count across two in either direction, and the term has to be levied
		// on the destination as well as on f itself (the C80/C87 lesson: a
		// whole-method term charged only forward is charged in the wrong
		// frame).  slotCharge is a COST, so losing the discount is a charge and
		// gaining it is a credit.
		dctx := buildSlotMapParts(params, body)
		before := len(dctx.locals) + len(params) + len(otherRets)
		slotCharge += twoSlotDiscount(before) - twoSlotDiscount(before+added)
	}
	if s.Globals != nil {
		for _, g := range s.Globals.Globals {
			if fn, ok := g.(*Function); ok && fn != f && fn.Body != nil {
				caller(fn.Parameters, fn.Body)
			}
		}
	}
	if s.States != nil {
		for _, state := range s.States.States {
			if state.Events == nil {
				continue
			}
			for _, e := range state.Events.Events {
				caller(e.Parameters, e.Body)
			}
		}
	}
	return slotCharge, credit
}

// autoDemigrationCredit returns the caller-side bytes freed when f is inlined
// at every call site: for each function or event whose ONLY calls are to f
// and which contains no loop, the caller stops migrating, saving the
// migration base plus the per-slot migration cost of its locals and
// parameters.
//
// Zero unless f is a leaf (no calls, no loops): inlining a non-leaf f moves
// f's calls into the caller, which then migrates as before.  Zero when f
// contains a state change: the tail-position gate (see inlinePass) can leave
// some sites uninlined, and a caller that keeps even one call keeps its
// migration base.  Callers whose other calls are to functions that will
// themselves be inlined are NOT credited -- that would need a fixpoint over
// the whole candidate set; this is the conservative first-order credit.
func (s *Script) autoDemigrationCredit(f *Function) int {
	_, credit := s.autoCallerAccounting(f, CILFunctionCost(s, f))
	return credit
}

// autoSimpleSubstBody returns the single `return expr;` statement that makes f
// a candidate for autoInlineOne's simple substitution path, or nil when f's body
// is not of that shape.
//
// It mirrors autoInlineOne's own test -- `returnCount == 1 && len(body.Statements)
// == 1` on a *Return -- with the two differences that follow from being asked
// BEFORE the expansion rather than during it:
//
//   - autoInlineOne asks it of the CLONED body, after any argument temps have
//     been prepended.  A prepended temp is what makes len != 1, so the per-site
//     half of the question ("does any argument need a temp here?") is asked at
//     the call site, in siteSimple.
//   - returnCount is not counted separately: a *Return holds an expression, so
//     a body of one *Return statement contains exactly one return.
//
// There is no float guard here.  The one autoInlineOne makes is per site (the
// call's consumer matters) and only under keep-precision: siteSimple asks it.
func autoSimpleSubstBody(f *Function) *Return {
	if f == nil || f.Return == 0 || f.Body == nil || len(f.Body.Statements) != 1 {
		return nil
	}
	r, ok := f.Body.Statements[0].(*Return)
	if !ok || r.Expr == nil {
		return nil
	}
	return r
}

// autoIsRecursive reports whether f directly calls itself.
func autoIsRecursive(f *Function) bool {
	found := false
	f.Body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		if c, ok := n.(*Call); ok && c.Name == f.Name {
			found = true
			return false
		}
		return true
	})
	return found
}

// autoCallCycles returns the names of the user functions that can reach
// themselves through the call graph -- direct self-recursion (f calls f) and
// mutual recursion of any depth (f -> g -> f, f -> g -> h -> f, ...).  No call
// to any of them may be inlined.
//
// Why the whole cycle and not just the self-call: autoInlineOne binds an
// argument by OVERLAYING it on the parameter's *LValue (`e.Expr = sub`) rather
// than replacing the node, so the spliced copy keeps LValue nodes still tagged
// with the CALLEE's parameter symbol.  That is harmless while a body is only
// ever absorbed by other functions.  On a cycle it is not: f's body eventually
// absorbs a copy of f's own body, so f's body holds LValues tagged with f's own
// parameters whose overlay is some other expression.  The next inline of f
// matches those by symbol and overwrites the overlay, DESTROYING the argument
// the earlier inline installed -- `g(n - 1)` in the copy becomes `g(n)`.  The
// recursion then runs one level too many, or never terminates at all.  That is
// C75: a mutually recursive pair returned 14 for an answer of 10, and the
// two-statement form compiled to `total = total + 3; @L; total = total + 3;
// jump L;`.
//
// This is a REFUSAL, not a repair.  Inlining one step of a cycle is a partial
// unroll and would be sound if the substitution were, but the cost model prices
// a call count that a cycle makes meaningless, and nothing bounds how many
// times a body may absorb itself; bailing to the source form is what the
// project asks for when the compiler cannot be sure.
func autoCallCycles(s *Script) map[string]bool {
	if s.Globals == nil {
		return nil
	}
	// calls[caller] = the functions caller invokes directly.  An edge to a
	// builtin is recorded like any other and costs nothing: a builtin has no
	// body, so it has no outgoing edges and cannot lie on a cycle.
	calls := map[string]map[string]bool{}
	for _, g := range s.Globals.Globals {
		f, ok := g.(*Function)
		if !ok || f.Body == nil {
			continue
		}
		if calls[f.Name] == nil {
			calls[f.Name] = map[string]bool{}
		}
		f.Body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			c, ok := n.(*Call)
			if !ok {
				return true
			}
			src := c.yy.Lookup(c.Name)
			if src == nil {
				return true
			}
			if cf, ok := src.Node.(*Function); ok {
				calls[f.Name][cf.Name] = true
			}
			return true
		})
	}

	// Tarjan's strongly connected components.  A function lies on a cycle
	// exactly when its component has more than one member, or when it calls
	// itself.  Plain back-edge detection is NOT enough here: with a -> b, b ->
	// a, a -> c, c -> b the whole of {a, b, c} is one cycle, but a depth-first
	// search that finishes b before it reaches c sees only a cross edge out of
	// c and would leave c unmarked.
	index := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	next := 0
	cyclic := map[string]bool{}
	var connect func(v string)
	connect = func(v string) {
		next++
		index[v], low[v] = next, next
		stack = append(stack, v)
		onStack[v] = true
		for w := range calls[v] {
			if _, seen := index[w]; !seen {
				connect(w)
				if low[w] < low[v] {
					low[v] = low[w]
				}
			} else if onStack[w] && index[w] < low[v] {
				low[v] = index[w]
			}
		}
		if low[v] != index[v] {
			return
		}
		var comp []string
		for {
			w := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			onStack[w] = false
			comp = append(comp, w)
			if w == v {
				break
			}
		}
		if len(comp) > 1 {
			for _, w := range comp {
				cyclic[w] = true
			}
		} else if calls[v][v] {
			cyclic[v] = true
		}
	}
	for name := range calls {
		if _, seen := index[name]; !seen {
			connect(name)
		}
	}
	return cyclic
}

// autoParamIsWritten reports whether variable v is used in a write position
// anywhere in body.  Write positions include:
//   - direct assignment: v = expr
//   - compound assignment: v += expr, etc.
//   - increment/decrement: v++, v--, ++v, --v
//   - field-component write: v.x = expr, v.y += expr, v.z++, etc.
//
// A temp variable is required when the argument is not a simple variable
// reference and the parameter appears in any write position, because only
// a persistent variable can serve as an assignment target -- substituting a
// non-variable argument at a ++/-- or assignment site would emit invalid LSL
// like "++((start & 15) / 2)".
func autoParamIsWritten(v *Variable, body *Block) bool {
	found := false
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		lval, ok := n.(*LValue)
		if !ok || lval.Source == nil {
			return true
		}
		sv, ok := lval.Source.Node.(*Variable)
		if !ok || sv != v {
			return true
		}
		// Direct write: v = expr, v += expr, v++, --v, etc.
		if autoIsWritten(lval) {
			found = true
			return false
		}
		// Field write: v.x = expr, v.y += expr, v.z++, etc. (parent is '.',
		// and that '.' node is itself in a write position).
		if p, ok2 := lval.Parent().(*Binop); ok2 && p.Op == '.' && Node(p.Left) == Node(lval) {
			if autoIsWritten(p) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// autoIsWritten reports whether node n occupies a write position: the left
// side of an assignment operator, the operand of a postfix ++/--, or the
// operand of a prefix ++/--.  isLValue covers only assignment operators, so
// the inc/dec cases are checked here; both must be detected because
// substituting a non-variable argument at any of them would emit invalid LSL
// (e.g. "++((start & 15) / 2)").
func autoIsWritten(n Node) bool {
	if isLValue(n) {
		return true
	}
	switch p := n.Parent().(type) {
	case *Postfix:
		return Node(p.Left) == n
	case *Prefix:
		return (p.Op == INC_OP || p.Op == DEC_OP) && Node(p.Right) == n
	}
	return false
}

// autoParamIsFieldBase reports whether parameter v is ever used as the base of
// a component access (v.x, v.y, v.z, v.s), in either a read or a write position.
// In LSL the base of a component access must be an addressable variable, so
// substituting a non-variable argument -- a literal like <1,2,3> or any compound
// expression -- at such a use would emit invalid LSL ("<1,2,3>.x", which the
// grammar rejects).  When the argument is not a simple variable, the parameter
// must instead be captured in a temp.  Field *writes* are already forced into a
// temp by autoParamIsWritten (pass-by-value); this additionally catches field
// *reads*, which autoParamIsWritten does not.
func autoParamIsFieldBase(v *Variable, body *Block) bool {
	found := false
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		b, ok := n.(*Binop)
		if !ok || b.Op != '.' {
			return true
		}
		// Look through the overlay an earlier inlining left: after shift(q) is
		// inlined here, `p.x` is a read of q's component.
		if lval, ok := unwrapInlineExpr(b.Left).(*LValue); ok && lval.Source != nil {
			if sv, ok := lval.Source.Node.(*Variable); ok && sv == v {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// autoArgFoldsToLiteral reports whether constant folding may turn argument e
// into a non-lvalue literal (a constant vector or rotation).  It governs whether
// a field-base parameter (used as p.x) needs a temp: the base of a component
// access must be an addressable variable, so a literal base -- "<1,2,3>.x" --
// is invalid LSL, but a plain variable base -- "v.x" -- is fine and needs none.
// Any non-variable argument counts, and so does a $const.  A variable does not,
// even one with a constant initializer: a pass that puts the constant in its
// place replaces the whole component access (fieldAccessOf).
func autoArgFoldsToLiteral(e Expression) bool {
	// An argument that was itself an inlined call is an overlay: id(-a) is -a.
	lv, ok := unwrapInlineExpr(e).(*LValue)
	if !ok {
		// A literal, a cast, or any other compound expression: not an
		// addressable variable base.
		return true
	}
	if lv.Source == nil {
		return false
	}
	_, isConst := lv.Source.Node.(*Const)
	return isConst
}

// autoHasSideEffect reports whether evaluating expression e may have
// observable side effects: a Call, an assignment, or an inc/dec.  It is
// deliberately syntactic (no hasSideEffect), and the reason is not WHERE it
// runs.  inlineForced is optimize.go:257, inside Translate and well before the
// one CheckSideEfects call (optimize.go:520, Optimize's first loop) -- but
// CheckSources has filled every Call.Source five lines earlier, so an
// unresolved user call reads SideEffectUnknown and hasSideEffect answers YES,
// the conservative direction.  The reason is WHAT hasSideEffect answers: it
// reports observable EFFECTS, not re-evaluation, so it says no for any callee
// marked NoSideEffect -- every pure builtin, and every user function once
// CheckSideEfects has run.  Substituting llGetUnixTime() at two parameter uses
// calls it twice where a real call evaluates the argument once; measured,
// hasSideEffect is false for that argument and this test is true.
// Non-call writes matter just as much as calls here -- an argument like
// `G++` substituted at two parameter uses would run twice.
func autoHasSideEffect(e Expression) bool {
	if e == nil {
		return false
	}
	found := false
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		switch t := n.(type) {
		case *Call:
			found = true
			return false
		case *Binop:
			if assignment[t.Op] {
				found = true
				return false
			}
		case *Postfix:
			found = true
			return false
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// autoBodyWriteNames returns the set of variable names the body writes via a
// direct assignment, field write, or ++/--, plus whether the body contains a
// call that may write state (any call not proven NoSideEffect).  Used to
// decide when an argument must be captured in a temp: the body can only
// modify state a caller-scope argument reads through a global, either by
// writing it directly (the names set) or through a side-effecting call.
func autoBodyWriteNames(body *Block) (writes map[string]bool, seCall bool) {
	writes = map[string]bool{}
	writeBase := func(e Expression) {
		switch lhs := e.(type) {
		case *LValue:
			writes[lhs.Name] = true
		case *Binop: // field write: v.x = ..., v.x++
			if lhs.Op == '.' {
				if lv, ok := lhs.Left.(*LValue); ok {
					writes[lv.Name] = true
				}
			}
		}
	}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			// Only a USER function can write this script's globals; builtin
			// side effects (chat, physics, ...) live outside script memory.
			// Builtins resolve to a *Function with Body == nil.
			if t.Source == nil {
				seCall = true // unresolved: assume the worst
			} else if f, ok := t.Source.Node.(*Function); ok && f.Body != nil &&
				t.Source.SideEffect != NoSideEffect {
				seCall = true
			}
		case *Binop:
			if assignment[t.Op] {
				writeBase(t.Left)
			}
		case *Postfix:
			writeBase(t.Left)
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				writeBase(t.Right)
			}
		}
		return true
	})
	return writes, seCall
}

// isFieldSelector reports whether lv is the component name on the right of a
// vector/rotation field access (`v.x`, `r.s`).  Those nodes are stored as
// *LValue with Source == nil, so variable-reference scans must skip them rather
// than mistaking `.x` for an unresolved global variable.
func isFieldSelector(lv *LValue) bool {
	p, ok := lv.Parent().(*Binop)
	return ok && p.Op == '.' && Expression(lv) == p.Right
}

// autoArgStaleAfterBody reports whether substituting argument p at its
// parameter's use sites could read state the inlined body has already
// modified.  A real call binds the parameter to the argument's VALUE before
// the body runs (pass-by-value); inline substitution re-evaluates the
// argument at each use, after body statements have run.  That changes the
// value when the body directly writes a variable the argument names, or --
// since a callee can only reach caller-visible state through globals -- when
// the argument reads any global and the body makes a side-effecting call.
func autoArgStaleAfterBody(p Expression, bodyWrites map[string]bool, bodySECall bool) bool {
	if p == nil {
		return false
	}
	stale := false
	p.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if stale {
			return false
		}
		lv, ok := n.(*LValue)
		if !ok || isFieldSelector(lv) {
			return true
		}
		if bodyWrites[lv.Name] {
			stale = true
			return false
		}
		if bodySECall && isGlobalVar(lv) {
			stale = true
			return false
		}
		return true
	})
	return stale
}

// autoBodyObservable reports whether the inlined body (post-substitution,
// including any prepended argument-temp initializers) has effects observable
// outside it: a side-effecting call (builtin or user), a write to a global,
// or a state change.  Writes to its own locals and parameters are invisible
// to the caller.  Builtin side-effect classification comes from the
// definitions tables, so it is valid even in Translate (inlineForced);
// user functions are still SideEffectUnknown there, which conservatively
// counts as observable.  Hoisting an unobservable body above the enclosing
// statement cannot change the program trace.
func autoBodyObservable(body *Block) bool {
	obs := false
	// Names DECLARED INSIDE body: the callee's own locals, its remapped
	// parameters, and the synthesized argument temps.  Anything else a write
	// can name is visible from outside -- a global, or a local of the CALLER
	// reached by an argument expression.  That last case is the one that used
	// to slip through: for `f(j++)` the prepended temp initializer writes the
	// caller's `j`, so the body is observable even when the callee's own body
	// is pure, and hoisting it above the enclosing statement reorders the
	// trace (LSL evaluates binary operands RIGHT-to-left, so `(string)j` in
	// `(string)f(j++) + (string)j` runs BEFORE the call).
	locals := autoBodyLocals(body)
	observableTarget := func(lv *LValue) bool {
		return !locals[lv.Source]
	}
	checkWrite := func(e Expression) {
		switch lhs := e.(type) {
		case *LValue:
			if observableTarget(lhs) {
				obs = true
			}
		case *Binop: // field write: v.x = ..., v.x++
			if lhs.Op == '.' {
				if lv, ok := lhs.Left.(*LValue); ok && observableTarget(lv) {
					obs = true
				}
			}
		}
	}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if obs {
			return false
		}
		switch t := n.(type) {
		case *Call:
			if t.Source == nil || t.Source.SideEffect != NoSideEffect {
				obs = true
				return false
			}
		case *SwitchState:
			obs = true
			return false
		case *Binop:
			if assignment[t.Op] {
				checkWrite(t.Left)
			}
		case *Postfix:
			checkWrite(t.Left)
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				checkWrite(t.Right)
			}
		}
		return !obs
	})
	return obs
}

// exprReadsGlobalOrCall reports whether e reads any global (or unresolved)
// variable or makes any call, so that a side-effecting call hoisted ahead of e
// could alter the value e observes.
func exprReadsGlobalOrCall(e Expression) bool {
	found := false
	e.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		switch t := n.(type) {
		case *Call:
			found = true
			return false
		case *LValue:
			if !isFieldSelector(t) && (t.Source == nil || isGlobalVar(t)) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// autoBodyOutsideReads returns variable names referenced by body that are not
// declared inside body, whether any of those is a global (or unresolved), and
// whether body contains any call.
func autoBodyOutsideReads(body *Block) (reads map[string]bool, readsGlobal bool, hasCall bool) {
	locals := autoBodyLocals(body)
	reads = map[string]bool{}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			hasCall = true
		case *LValue:
			// An overlay reads its argument, which the walk reaches next, and
			// not the parameter it is named after.
			if isFieldSelector(t) || t.Expr != nil {
				return true
			}
			if !locals[t.Source] {
				reads[t.Name] = true
				if t.Source == nil || isGlobalVar(t) {
					readsGlobal = true
				}
			}
		}
		return true
	})
	return reads, readsGlobal, hasCall
}

// autoHoistConflicts reports whether, within its enclosing statement, any
// subexpression that evaluates BEFORE call c conflicts with hoisting body in
// front of the whole statement.  LSL's evaluation order decides what runs
// first: call arguments left-to-right, binary operands RIGHT-to-left, list
// elements left-to-right; unrecognized parent shapes are treated
// conservatively as evaluating earlier.
//
// A conflict exists in either direction:
//   - both body and sibling q are observable (reordering effects);
//   - body writes a variable q reads, or makes a side-effecting call while q
//     reads a global or makes a call (hoisting moves body's write ahead of q);
//   - q writes a variable body reads, or makes a side-effecting call while body
//     reads a global or makes a call (hoisting moves body's read ahead of q).
func autoHoistConflicts(c *Call, body *Block) bool {
	obs := autoBodyObservable(body)
	writes, seCall := autoBodyOutsideWrites(body)
	reads, readsGlobal, hasCall := autoBodyOutsideReads(body)
	if !obs && len(writes) == 0 && !seCall && len(reads) == 0 && !hasCall {
		return false
	}
	return conflictsBeforePosition(c, func(q Expression) bool {
		if obs && autoHasSideEffect(q) {
			return true
		}
		if len(writes) > 0 {
			for name := range exprNameSet(q) {
				if writes[name] {
					return true
				}
			}
		}
		if seCall && exprReadsGlobalOrCall(q) {
			return true
		}
		if len(reads) > 0 || readsGlobal || hasCall {
			qWrites, qSECall := exprWriteSet(q)
			for name := range qWrites {
				if reads[name] {
					return true
				}
			}
			if qSECall && (readsGlobal || hasCall) {
				return true
			}
		}
		return false
	})
}

// conflictsBeforePosition is autoConflictsBeforeCall's walk, with the test for
// "this sibling is a problem" supplied by the caller.  It answers a question
// two lowerings ask: if the work at position `from` were moved to the front of
// its enclosing statement, would it cross anything?  It reports true when some
// expression that SL evaluates BEFORE `from` satisfies conflicts.
//
// The second caller is expandStructFieldComponents, which hoists a struct field
// into a temp: its conflict test is syntactic purity (indexIsSimpleMath),
// because it runs in Translate where autoHasSideEffect's call classification is
// not yet reliable.
func conflictsBeforePosition(from Node, conflicts func(Expression) bool) bool {
	child := from
	for parent := from.Parent(); parent != nil; child, parent = parent, parent.Parent() {
		switch p := parent.(type) {
		case *Call:
			// Arguments evaluate left-to-right; the dispatch runs after.
			for _, q := range p.Parameters {
				if Node(q) == child {
					break
				}
				if conflicts(q) {
					return true
				}
			}
		case *Binop:
			// Operands evaluate right-to-left: when child is the LEFT
			// operand the right one has already run.
			if Node(p.Left) == child && p.Right != nil && conflicts(p.Right) {
				return true
			}
		case *List:
			// Elements evaluate left-to-right.
			for _, q := range p.Exprs {
				if Node(q) == child {
					break
				}
				if conflicts(q) {
					return true
				}
			}
		case *ExprList:
			// A for clause's comma list -- the only ExprList that survives to
			// the optimizer (see autoSubstituteExpr's *ExprList case).  Its
			// elements evaluate left-to-right, exactly like a list literal's, so
			// only the ones to the call's left have already run.  Without this
			// arm the list fell to the conservative default below, and a lone
			// `for (bump(); ...)` -- whose clause is a one-element list until
			// optimize-const unwraps it, which is after inlineForced -- was
			// refused for a conflict with siblings it does not have.
			for _, q := range p.Exprs {
				if Node(q) == child {
					break
				}
				if conflicts(q) {
					return true
				}
			}
		case *CompoundExpression, *Typecast, *Prefix, *Postfix:
			// No sibling subexpressions.
		case *AStatement, *Return, *VariableDecl, *If:
			return false // statement boundary; nothing evaluates before
		case *For:
			// The init clause is the first thing the for statement evaluates, so
			// nothing in the statement runs before a call there -- a statement
			// boundary like the ones above.  The condition and post expressions
			// are NOT: they run once per iteration and are refused before this
			// (autoInLoopCond for a value-returning callee, autoForClauseSlot
			// for a void one), so keep the conservative answer for them in case
			// a future path arrives here.
			if Node(p.Expr1) == child {
				return false
			}
			return true
		default:
			// Vector/quaternion components, or anything not enumerated:
			// evaluation order not modeled here -- assume the worst so the call
			// is kept.
			return true
		}
	}
	return false
}

// inlineNeedsCast reports whether binding an argument of type `from` to a
// parameter of type `to` performs an implicit conversion that direct inline
// substitution would silently drop.  These are exactly LSL's implicit
// assignment conversions whose source and target types differ: int->float and
// the key<->string pair (see the '=' rows of allowedOps in optimize-check.go).
// The conversion is observable because list element type tags are preserved --
// e.g. llListFindList treats a key and a string of identical text as distinct,
// so a key argument left un-cast for a string parameter changes behaviour when
// the parameter feeds a type-sensitive list operation.
func inlineNeedsCast(from, to KeyWord) bool {
	if from == 0 || to == 0 || from == to {
		return false
	}
	switch {
	case to == FLOAT && from == INTEGER:
		return true
	case to == LLKEY && from == STRING:
		return true
	case to == STRING && from == LLKEY:
		return true
	}
	return false
}

// autoBodyLocalNames returns the set of names of variables declared as locals
// inside the (cloned) inline body.  Locals keep their original names through
// inlining -- only labels (autoRelabel) and temp'd parameters are renamed -- so
// an argument substituted inline at a parameter use captures a caller variable
// whose name matches one of these locals.
func autoBodyLocalNames(body *Block) map[string]bool {
	names := map[string]bool{}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if vd, ok := n.(*VariableDecl); ok {
			names[vd.Name] = true
		}
		return true
	})
	return names
}

// autoBodyLocals returns the variables body declares.  A test of whether body
// reads or writes something outside itself must use this and not the names: in
// `f(x)` where f has its own x, the prepended temp `integer t = x` reads the
// CALLER's x.
func autoBodyLocals(body *Block) map[*Source]bool {
	locals := map[*Source]bool{}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if vd, ok := n.(*VariableDecl); ok && vd.Source != nil {
			locals[vd.Source] = true
		}
		return true
	})
	return locals
}

// autoArgCaptured reports whether splicing expression p inline would let a
// callee local capture one of p's variable references -- i.e. p names a
// variable whose name is in localNames.  Such an argument must be evaluated
// into a uniquely-named temp instead (whose initializer runs above the body's
// locals, where the caller's name is still in scope).
func autoArgCaptured(p Expression, localNames map[string]bool) bool {
	if p == nil || len(localNames) == 0 {
		return false
	}
	captured := false
	p.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if captured {
			return false
		}
		if lv, ok := n.(*LValue); ok && localNames[lv.Name] {
			captured = true
			return false
		}
		return true
	})
	return captured
}

// autoInLoopCond reports whether n lies inside a position that is evaluated
// on every iteration of an enclosing loop: the condition of a while loop
// (While.Expr), the condition of a do-while loop (Do.Expr), the condition of a
// for loop (For.Expr2), or the post-increment expression of a for loop
// (For.Expr3).
//
// The general inlining strategy (result variable + end label) must not be
// applied at such sites because the setup code inserted before the loop only
// runs once, leaving the result variable stale after the first iteration.
// (Do was formerly omitted, so a multi-statement forced $inline in a do-while
// condition ran the general strategy and precomputed the condition once before
// the loop -- a silent miscompile, e.g. an infinite loop.  The simple
// single-return case does not reach here: autoSubstituteExpr substitutes its
// expression in place, which is re-evaluated every iteration and is sound.)
func autoInLoopCond(n Node) bool {
	return autoLoopExprSlot(n) != ""
}

// autoLoopExprSlot names the loop-evaluated position n lies in, for use in a
// diagnostic, or "" when it is in none.  It is the walk behind autoInLoopCond;
// the two are kept as one function so a slot can never be treated as
// re-evaluated by the guard and described as something else by the message.
//
// The for-post expression is re-evaluated every iteration exactly as a
// condition is, so it is disqualifying for the same reason -- but it is not a
// condition, and saying so sends the reader looking at the wrong clause.
func autoLoopExprSlot(n Node) string {
	prev := n
	cur := n.Parent()
	for cur != nil {
		switch t := cur.(type) {
		case *While:
			if Node(t.Expr) == prev {
				return slotWhileCond
			}
		case *Do:
			if Node(t.Expr) == prev {
				return slotDoCond
			}
		case *For:
			if t.Expr2 != nil && Node(t.Expr2) == prev {
				return slotForCond
			}
			if t.Expr3 != nil && Node(t.Expr3) == prev {
				return slotForPost
			}
		}
		prev = cur
		cur = cur.Parent()
	}
	return ""
}

// The loop-evaluated positions, as autoLoopExprSlot names them in diagnostics.
// Named rather than written inline because inlineFailureReason has to tell the
// post expression from the conditions to suggest the right rewrite.
//
// slotForInit is the odd one out and autoLoopExprSlot never returns it: the init
// clause runs ONCE, before the loop, so it is not a loop-evaluated position and
// nothing about it disqualifies the general strategy.  It is named here because
// autoForClauseSlot reports it and the diagnostics have to name it.
const (
	slotWhileCond = "a while-loop condition"
	slotDoCond    = "a do-while condition"
	slotForCond   = "a for-loop condition"
	slotForPost   = "a for-loop post expression"
	slotForInit   = "a for-loop init expression"
)

// autoForClauseSlot names the for-loop clause in which c stands as a
// value-DISCARDING expression -- slotForInit, slotForPost, or "" for anywhere
// else.
//
// The two for clauses are the only positions in LSL where an expression is
// evaluated and its value thrown away, which makes them the only positions
// besides a statement of its own where a call to a VOID function is legal.  SL
// compiles `for (bump(); g < 3; bump())`, so elslc must too.
//
// Precision matters here, and the walk is deliberately two steps rather than a
// search up the chain: the call is either the whole clause or one element of the
// clause's comma list.  Anything else between it and the For -- an operand, an
// argument, a cast -- CONSUMES the value, and a void call there is an error, not
// a discard.
func autoForClauseSlot(c *Call) string {
	cur := Node(c)
	if el, ok := cur.Parent().(*ExprList); ok {
		cur = el
	}
	f, ok := cur.Parent().(*For)
	if !ok {
		return ""
	}
	switch cur {
	case Node(f.Expr1):
		return slotForInit
	case Node(f.Expr3):
		return slotForPost
	}
	return ""
}

// autoEnclosingStmtInBlock reports whether the statement that the general
// inlining strategy would insert before lives directly in a Block, rather than
// being the bare (unbraced) body or else-branch of an if/while/for/do.
//
// autoFindEnclosingStmt walks up to the nearest statement whose parent is a
// Block.  When the call sits in an unbraced control-flow body that statement is
// not in a Block, so the walk steps over the control-flow node and inserts the
// result-variable setup into the OUTER block -- hoisting the inlined body out
// of the conditional (its side effects then run unconditionally) or out of the
// loop (they then run only once).  The general case must bail in that case.
//
// A control-flow node is only disqualifying when the child reached is the
// statement body/branch; condition and for-init/post expressions are not
// statements, so the walk passes through them (loop-evaluated positions are
// handled separately by autoInLoopCond, and a for-init or if-condition is
// correctly evaluated once before the construct).
func autoEnclosingStmtInBlock(n Node) bool {
	for cur := Node(n); cur != nil; cur = cur.Parent() {
		switch cur.Parent().(type) {
		case *Block:
			return true
		case *If, *While, *For, *Do:
			if _, isStmt := cur.(Statement); isStmt {
				return false
			}
		}
	}
	return false
}

// autoFindEnclosingStmt walks up the parent chain from n and returns the
// immediate Statement child of a Block, together with that Block and the
// index of the statement in its Statements slice.
func autoFindEnclosingStmt(n Node) (Statement, *Block, int) {
	cur := n
	for cur != nil {
		p := cur.Parent()
		if b, ok := p.(*Block); ok {
			for i, s := range b.Statements {
				if Node(s) == cur {
					return s, b, i
				}
			}
		}
		cur = p
	}
	return nil, nil, -1
}

// autoInsertBefore inserts stmts into b.Statements immediately before idx.
func autoInsertBefore(b *Block, idx int, stmts []Statement) {
	tail := make([]Statement, len(b.Statements)-idx)
	copy(tail, b.Statements[idx:])
	b.Statements = append(b.Statements[:idx], stmts...)
	b.Statements = append(b.Statements, tail...)
}

// autoRelabel gives every label DEFINED inside a freshly cloned inline body a
// fresh, globally-unique name and rewrites the jumps and loop break/continue
// targets that reference it.
//
// Inlining clones the callee body verbatim, so any label it contains -- a user
// "@name", a continue-label inserted by FixContinues, or an end-label left
// behind by an earlier inline of a different callee -- keeps its original name.
// When the same callee is inlined at more than one call site within a single
// event or function those names appear more than once, and Second Life rejects
// a script that defines the same label twice in one function/event.  Renaming
// per inline instance makes every copy self-consistent and collision-free.
//
// Labels in a well-formed LSL function body are only ever the target of jumps
// within that same body, so the definitions and references inside the clone
// form a closed set; rewriting them all is both safe and complete.  Each
// renamed *Label is re-registered under its new name in its own (cloned) scope
// -- the scope the cloned jumps also resolve through -- so the reachability
// sweep that runs after inlining can still find jump targets via Lookup.  Loop
// break/continue strings carry no *Label node and were never registered (Sweep
// tolerates that), so they are renamed in place without re-registration.
func autoRelabel(body *Block) {
	rename := map[string]string{}
	def := func(old string) {
		if old != "" {
			if _, seen := rename[old]; !seen {
				rename[old] = body.yy.lex.nextLabel()
			}
		}
	}

	// Phase 1: assign a fresh name to every label defined in the body.
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Label:
			def(t.Name)
		case *For:
			def(t.Label)
			def(t.ContinueLabel)
		case *While:
			def(t.Label)
			def(t.ContinueLabel)
		case *Do:
			def(t.Label)
			def(t.ContinueLabel)
		}
		return true
	})
	if len(rename) == 0 {
		return
	}

	// Phase 2: apply the renaming to every definition and reference.
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Label:
			t.Name = rename[t.Name]
			if t.yy.scope != nil {
				t.Source = t.yy.scope.Add(&t.yy, 0, t.Name, t)
			}
		case *Jump:
			if nw, ok := rename[t.Name]; ok {
				t.Name = nw
			}
		case *For:
			if nw, ok := rename[t.Label]; ok {
				t.Label = nw
			}
			if nw, ok := rename[t.ContinueLabel]; ok {
				t.ContinueLabel = nw
			}
		case *While:
			if nw, ok := rename[t.Label]; ok {
				t.Label = nw
			}
			if nw, ok := rename[t.ContinueLabel]; ok {
				t.ContinueLabel = nw
			}
		case *Do:
			if nw, ok := rename[t.Label]; ok {
				t.Label = nw
			}
			if nw, ok := rename[t.ContinueLabel]; ok {
				t.ContinueLabel = nw
			}
		}
		return true
	})
}

// returnsToJumps rewrites every `return` in body so that it leaves BODY rather
// than the larger body that body is about to be spliced into.  Each non-tail
// return becomes a jump to a single label appended at the end of body; the tail
// return is simply dropped, because it already falls through to that end.
//
// This is what "return" has to mean once a body stops being a function of its
// own: after the splice the enclosing body continues, and the statements that
// follow must still run.  Two callers need it and they need the same thing --
// autoInlineOne for the body of a void $inline function, and LowerInitReturns
// for a $init block, which CheckInit splices into state_entry ahead of the other
// $init blocks and the user's own state_entry statements.
//
// yy supplies the scope the end label is registered in, and is reused for the
// jumps, so Lookup resolves the target from the jump site.  Sweep needs that:
// with an unresolvable target it treats the label as dead, removes it, and
// orphans the jump.  Pass the yy of a scope that encloses body once body is in
// its final position -- the call site for an inline, the block itself for a
// $init.
//
// body is assumed to hold no `return expr;`, which neither caller allows: a
// value return in a void $inline function is rejected by BasicChecks, and one in
// a $init block by LowerInitReturns.  A tail `return expr;` is nonetheless kept
// as an expression statement rather than discarded, so its side effects survive
// if one ever reaches here.
func returnsToJumps(body *Block, yy yySymType) {
	// Pre-collect all returns so we can identify the tail return before
	// mutating the tree.  The tail return (last direct statement of body)
	// falls through to the end label naturally, so it needs no jump.
	var allReturns []*Return
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if r, ok := n.(*Return); ok {
			allReturns = append(allReturns, r)
		}
		return true
	})
	// Identify the tail return: a Return that is the last statement of body.
	var tailReturn *Return
	if n := len(body.Statements); n > 0 {
		if r, ok := body.Statements[n-1].(*Return); ok {
			tailReturn = r
		}
	}
	// Replace non-tail returns with jumps to an end label.
	var label string
	var endLabelNode *Label
	for _, r := range allReturns {
		if r == tailReturn {
			continue
		}
		if endLabelNode == nil {
			label = yy.lex.nextLabel()
			endLabelNode = &Label{yy: yy, Name: label}
			endLabelNode.Source = yy.scope.Add(&yy, 0, label, endLabelNode)
		}
		Replace(r, &Jump{yy: yy, Name: label})
	}
	// Remove the tail return (execution falls through to end or label).
	// The statement that keeps its value and the end label are new nodes
	// placed by hand, so their parents are set by hand: LowerInitReturns, one
	// caller, neither reparents afterwards nor marks the tree dirty (I17).
	if tailReturn != nil {
		n := len(body.Statements)
		if tailReturn.Expr == nil {
			body.Statements = body.Statements[:n-1]
		} else {
			st := &AStatement{yy: tailReturn.yy, Node: tailReturn.Expr}
			st.SetParent(body)
			st.Node.SetParent(st)
			body.Statements[n-1] = st
		}
	}
	// Append the end label after the non-tail jumps.
	if endLabelNode != nil {
		endLabelNode.SetParent(body)
		body.Statements = append(body.Statements, endLabelNode)
	}
}

type shadowedCallerVar struct {
	vd    *VariableDecl
	param *Variable
	src   *Source
}

// collectShadowedCallerVars finds any local variable or parameter in scope at
// call site c that shadows a global variable referenced by f.Body.  Splicing
// f.Body into c's scope would otherwise let the caller's local capture the
// callee's global reference.  Returns the enclosing caller body, the shadowing
// declarations to alpha-rename, and ok=false if any shadowing declaration
// cannot be renamed (e.g. $reference-pinned or missing Source).
func collectShadowedCallerVars(c *Call, f *Function) (*Block, []shadowedCallerVar, bool) {
	calleeGlobals := map[string]bool{}
	f.Body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if lv, ok := n.(*LValue); ok && isGlobalVar(lv) {
			calleeGlobals[lv.Name] = true
		}
		return true
	})
	if len(calleeGlobals) == 0 {
		return nil, nil, true
	}

	var callerBody *Block
	var callerParams []*Variable
	var shadowed []shadowedCallerVar
	seen := map[*Source]bool{}

	for cur := Node(c); cur != nil; cur = cur.Parent() {
		switch p := cur.Parent().(type) {
		case *Block:
			for _, st := range p.Statements {
				if Node(st) == cur {
					break
				}
				as, ok := st.(*AStatement)
				if !ok {
					continue
				}
				vd, ok := as.Node.(*VariableDecl)
				if !ok || !calleeGlobals[vd.Name] {
					continue
				}
				if vd.Source == nil || vd.Source.Referenced {
					return nil, nil, false
				}
				if !seen[vd.Source] {
					seen[vd.Source] = true
					shadowed = append(shadowed, shadowedCallerVar{vd: vd, src: vd.Source})
				}
			}
		case *Function:
			callerBody = p.Body
			callerParams = p.Parameters
		case *Event:
			callerBody = p.Body
			callerParams = p.Parameters
		}
		if callerBody != nil {
			break
		}
	}
	if callerBody == nil {
		return nil, nil, true
	}
	for _, p := range callerParams {
		if !calleeGlobals[p.Name] {
			continue
		}
		if p.Source == nil || p.Source.Referenced {
			return nil, nil, false
		}
		if !seen[p.Source] {
			seen[p.Source] = true
			shadowed = append(shadowed, shadowedCallerVar{param: p, src: p.Source})
		}
	}
	return callerBody, shadowed, true
}

// alphaRenameCallerVars renames each shadowing caller local/parameter to a
// fresh name so spliced references to the shadowed global keep resolving to
// the global.
func alphaRenameCallerVars(callerBody *Block, shadowed []shadowedCallerVar, yy yySymType) {
	for _, sh := range shadowed {
		oldName := sh.src.Name
		newName := yy.lex.nextVar() + "_" + oldName
		if sh.vd != nil {
			sh.vd.Name = newName
		}
		if sh.param != nil {
			sh.param.Name = newName
		}
		sh.src.Name = newName
		if sh.src.Scope != nil && sh.src.Scope.Identifiers[oldName] == sh.src {
			delete(sh.src.Scope.Identifiers, oldName)
			sh.src.Scope.Identifiers[newName] = sh.src
		}
		callerBody.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			// Nothing to rename inside the declaration's own initializer: in
			// LSL `integer x = x + 1;` reads the OUTER x, and the parser binds
			// it so (C106), so no reference there carries sh.src.
			if sh.vd != nil && n == Node(sh.vd) {
				return false
			}
			if lv, ok := n.(*LValue); ok && lv.Source == sh.src {
				lv.Name = newName
			}
			return true
		})
	}
}

// autoInlineOne inlines function f at call site c.
// Returns true if inlining was performed.
func (s *Script) autoInlineOne(c *Call, f *Function) (inlined bool, why inlineRefusal) {
	defer s.TraceIn()()
	yy := c.yy
	// A refusal can come AFTER the arguments have been bound into the cloned
	// body -- as a temp's initializer, or under a parameter's .Expr -- and
	// reparent(body) has then pointed each argument at a node of a body that
	// is about to be thrown away, while the argument itself stays in c.  A
	// Replace through that parent patches the discarded body, and the very
	// next candidate in this pass may be such an argument (I17).  The call
	// is still in the tree when the inline is refused, so repairing its own
	// subtree restores every pointer this function could have moved.
	defer func() {
		if !inlined {
			reparent(c)
		}
	}()

	// A call starts with its locals zeroed.  A copy of the body in a loop does
	// not, and that shows where a jump skips a declaration.
	if skippedLocalRead(f.Body) != nil && runsAgainInCall(c) {
		return false, refuseSkippedLocal
	}

	callerBody, shadowed, ok := collectShadowedCallerVars(c, f)
	if !ok {
		return false, refuseShadowPinned
	}
	if len(shadowed) > 0 {
		defer func() {
			if inlined {
				alphaRenameCallerVars(callerBody, shadowed, yy)
			}
		}()
	}

	// Clone the function body.
	body := f.Body.Clone().(*Block)
	reparent(body)
	// Each copy owns its locals: see freshenInlineLocals (C107).
	freshenInlineLocals(body)

	// $return means "return from the CALLER".  When f's body is spliced into
	// its caller the marker's caller becomes concrete, so it degenerates to an
	// ordinary return from the caller -- but ONLY once f's own returns have been
	// rewired to jumps, because it is emphatically NOT one of f's returns.
	// Normalising it here (deferred to after every conversion below) leaves a
	// plain *Return in the caller, which the NEXT inline of that caller then
	// handles like any other return.
	//
	// Left as an *IReturn it printed as a literal "return;" that no pass ever
	// rewrote, so inlining a function containing a $return guard emitted a bare
	// return into the caller: for the require()-style guard the README documents,
	// `$inline guard(integer ok) { if (!ok) $return; }` aborted the WHOLE EVENT
	// instead of skipping the guarded work -- silently, since SL compiles it.
	var ireturns []*IReturn
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if r, ok := n.(*IReturn); ok {
			ireturns = append(ireturns, r)
		}
		return true
	})
	defer func() {
		for _, r := range ireturns {
			Replace(r, &Return{yy: r.yy})
		}
	}()

	// Give every label inside the clone a fresh, unique name.  Cloning copies
	// label names verbatim, so inlining the same callee at more than one call
	// site in a single event/function would emit the same label twice -- which
	// Second Life rejects.  Renaming per inline instance keeps each copy
	// collision-free.  See autoRelabel.
	autoRelabel(body)

	// Build parameter -> expression map (same heuristic as Inline()).
	params := map[*Variable]Expression{}
	for i, p := range f.Parameters {
		if i < len(c.Parameters) {
			params[p] = c.Parameters[i]
		}
	}

	// Count how many times each parameter is read in the body.
	useCount := map[*Variable]int{}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		lval, ok := n.(*LValue)
		if !ok {
			return true
		}
		if lval.Source == nil {
			return true
		}
		v, ok := lval.Source.Node.(*Variable)
		if !ok {
			return true
		}
		if _, isParam := params[v]; isParam {
			useCount[v]++
		}
		return true
	})

	// Decide which parameters need a temporary variable.
	// A temp is required when:
	//   - the argument is a *Binop (original safety net for complex exprs), or
	//   - the argument has side effects (contains a Call) AND is used more
	//     than once -- re-evaluating a side-effecting call on each use would
	//     change the semantics of the original single call.
	remap := map[*Variable]string{}

	// First collect the parameters in declaration (left-to-right) order so
	// nextVar() produces strictly ascending names matching LSL's left-to-right
	// argument evaluation order.
	type plist struct {
		v *Variable
		p Expression
	}
	pls := make([]plist, 0, len(f.Parameters))
	for i, v := range f.Parameters {
		if i < len(c.Parameters) {
			pls = append(pls, plist{v: v, p: c.Parameters[i]})
		}
	}

	// Names of locals declared in the body.  An argument substituted inline at
	// a parameter use is otherwise captured by a body local of the same name.
	localNames := autoBodyLocalNames(body)

	// State the body writes (directly or, for globals, via any side-effecting
	// call).  An argument reading such state must be captured in a temp so it
	// keeps its at-call-time value (pass-by-value snapshot).
	bodyWrites, bodySECall := autoBodyWriteNames(body)

	// State written by any LATER call argument (j > i).  LSL evaluates call
	// arguments left-to-right, so when a later argument mutates state that an
	// earlier argument reads (e.g. f(x, x++) or f(g, bump())), the earlier
	// argument must be snapshotted into a temp before the later argument's
	// temp initializer runs; otherwise substituting it into the body observes
	// the post-mutation value.
	laterWrites := make([]map[string]bool, len(pls))
	laterSECall := make([]bool, len(pls))
	if len(pls) > 1 {
		accWrites := map[string]bool{}
		accSECall := false
		for i := len(pls) - 1; i >= 0; i-- {
			if len(accWrites) > 0 {
				w := make(map[string]bool, len(accWrites))
				for k := range accWrites {
					w[k] = true
				}
				laterWrites[i] = w
			}
			laterSECall[i] = accSECall
			pw, pse := exprWriteSet(pls[i].p)
			for k := range pw {
				accWrites[k] = true
			}
			if pse {
				accSECall = true
			}
		}
	}

	// Now process the variables in deterministic left-to-right order so
	// nextVar returns ascending names matching parameter evaluation order.
	for i, pl := range pls {
		needsTemp := false
		switch {
		case autoHasSideEffect(pl.p):
			// Force a temp when the argument has any side effects.  In LSL
			// the call evaluates all arguments before any body statement
			// runs; substituting the argument expression at the parameter's
			// use site reorders the side effects relative to body statements
			// that come before that use.  Even when useCount == 1, the body
			// may run (side-effectful) statements before reaching the
			// parameter use, so the argument must be evaluated up front into
			// a temp.
			needsTemp = true
		case autoArgCaptured(pl.p, localNames):
			// The argument references a caller variable whose name collides
			// with a body local.  Substituting it inline would let the local
			// capture the reference; the temp's initializer is prepended above
			// the body's locals, where the caller name is still in scope.
			needsTemp = true
		case autoArgStaleAfterBody(pl.p, bodyWrites, bodySECall):
			// The body writes state the argument reads (directly, or via a
			// call when the argument reads a global).  A real call snapshots
			// the argument's value before the body runs; substitution at the
			// use sites would observe the body's writes.
			needsTemp = true
		case useCount[pl.v] > 0 && (autoArgStaleAfterBody(pl.p, laterWrites[i], laterSECall[i]) ||
			(laterSECall[i] && exprReadsGlobalOrCall(pl.p))):
			// A later call argument writes state that this earlier argument
			// reads (directly, or via a side-effecting call when this
			// argument reads a global or makes a call).  Snapshot it in
			// argument order before the later argument runs.
			needsTemp = true
		case autoParamIsWritten(pl.v, body):
			// LSL is pass-by-value: writes to a parameter must not affect the
			// caller's variable.  When the arg is a complex expression
			// (non-variable), a temp is also required for addressability --
			// e.g. "((vector)s).x = 5" is not valid.
			needsTemp = true
		case pl.v.GetType() == FLOAT && !floatSubstOK(s.lexer, pl.p):
			// A real call stores the argument into the parameter's float32
			// slot, narrowing it (D46).  Direct substitution would evaluate
			// the argument at double precision at each use site, skipping
			// that narrowing -- e.g. f(a + b) inlined as (a + b) * 2.0
			// differs by an ulp from SL.  A temp restores the store.  By
			// default (S29) the ulp is not kept, but an argument that can
			// leave float32's range still gets one: the store would make it
			// an infinity, a denormal or 0 (floatSubstOK, S32).
			needsTemp = true
		case autoParamIsFieldBase(pl.v, body) && autoArgFoldsToLiteral(pl.p):
			// The parameter is read as the base of a component access (p.x).  In
			// LSL the base must be an addressable variable, but inline
			// substitution sets the parameter LValue's .Expr to the argument; a
			// literal argument would then render as invalid LSL
			// like "<1,2,3>.x".  Capture such an argument in a temp so the base
			// is always a real local; constant folding can still reduce
			// "temp.x" to the component value because temp is a direct,
			// addressable LValue.  A plain variable base ("v.x") is left as-is.
			needsTemp = true
		}
		if needsTemp {
			remap[pl.v] = yy.lex.nextVar() + "_" + pl.v.Name
		}
	}

	// Create temp variables for remapped parameters and prepend them to the
	// body in parameter (left-to-right) order.  SL evaluates call arguments
	// left-to-right, so the temp initializers -- which capture the argument
	// expressions and may carry side effects -- must run in that same order.
	// The sort key (the zero-padded nextVar name) is assigned in parameter
	// order, so ascending order is parameter order.  Build the decls into a
	// slice and prepend the whole slice at once; prepending one decl at a time
	// would reverse their order.
	srcs := map[*Variable]*Source{}

	type vlist struct {
		name string
		v    *Variable
	}
	var vars []vlist
	for k, varName := range remap {
		vars = append(vars, vlist{name: varName, v: k})
	}
	sort.Slice(vars, func(i, j int) bool {
		return vars[i].name < vars[j].name
	})
	decls := make([]Statement, 0, len(vars))
	for _, e := range vars {
		// A constant that came through an inlined call, id(<1,2,3>), is an
		// overlay, which no pass takes for a constant.  Store it bare so the
		// temp folds away.
		val := params[e.v]
		if u := unwrapInlineExpr(val); isConstant(u) {
			val = u
		}
		vd := &VariableDecl{
			yy:    e.v.YY(),
			Type:  e.v.GetType(),
			Name:  e.name,
			Value: val,
		}
		vd.Source = body.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)
		srcs[e.v] = vd.Source
		decls = append(decls, &AStatement{yy: vd.yy, Node: vd})
	}
	body.Statements = append(decls, body.Statements...)
	reparent(body)

	// A parameter read more than once must get a SEPARATE copy of the argument at
	// each use.  One Node placed in several .Expr slots has a single parent
	// pointer, so when a later pass rewrites one occurrence -- e.g.
	// constant-propagating a vector argument into a field base -- it corrupts the
	// others, emitting invalid LSL like "<1,2,3>.y" or faulting the optimizer
	// (the shared base trips FoldWriteChains' Replace).  This must cover ANY
	// multiply-used parameter, not just field-base ones: with nested inlining an
	// outer parameter that is not itself a field base (passed straight into an
	// inner call) still ends up shared across the inner call's field bases.  Keep
	// the first occurrence on the original node and clone only the rest, so the
	// common single-use case is byte-for-byte unchanged.  (This branch runs only
	// for side-effect-free arguments, so cloning duplicates no work.)
	//
	// Only the callee's own statements are rewritten, not the temps prepended
	// above: their initializers are the CALLER's argument expressions.  An
	// argument that holds an earlier inline of this same callee still carries
	// LValues bound to its parameters (an inlined parameter keeps its Source
	// under the .Expr overlay), and remapping those to THIS call's temps made
	// `h(P, h(Q, R, 0), nx())` emit `integer __v_00002_b = __v_00001_a * 10 +
	// __v_00002_b;` -- the inner call reading the outer call's temps, and b
	// initialised from itself (C111).
	usedArg := map[*Variable]bool{}
	remapParams := func(n Node, chain []Node, _ int) bool {
		e, ok := n.(*LValue)
		if !ok {
			return true
		}
		if e.Source == nil || e.Source.Node == nil {
			return true
		}
		v, ok := e.Source.Node.(*Variable)
		if !ok {
			return true
		}
		p := params[v]
		if p == nil {
			return true
		}
		if varName := remap[v]; varName != "" {
			// Replace the parameter LValue with a fresh LValue for the temp
			// variable.  Using Replace (not Expr overlay) ensures that
			// optimizer passes which count reads and writes via Source.Uid
			// (e.g. CountVars/CheckVars) see the temp variable directly,
			// rather than through an Expr chain that they do not follow for
			// write-position detection.
			newLV := &LValue{yy: p.YY(), Type: v.Type, Name: varName, Source: srcs[v]}
			if !Replace(e, newLV) {
				// Fallback: Replace failed (parent unknown); use Expr overlay.
				e.Expr = newLV
				reparent(e)
			}
		} else {
			arg := p
			if usedArg[v] {
				arg = p.Clone().(Expression)
			}
			usedArg[v] = true
			sub := wrapExpr(arg)
			if inlineNeedsCast(p.GetType(), v.Type) {
				// The call boundary performs an implicit argument->parameter
				// conversion (int->float, string->key, key->string).  Direct
				// substitution emits the argument with its OWN type, dropping
				// that conversion -- e.g. a key argument bound to a string
				// parameter stays a key.  This is observable because list
				// element types are preserved: key != string in
				// llListFindList and similar.  Re-insert the cast.  Wrap it in
				// a CompoundExpression so it is parenthesized in any enclosing
				// context: an unparenthesized nested cast like "(list)(string)id"
				// is rejected by LSL, but "(list)((string)id)" is fine.  (The
				// temp path above already converts via its VariableDecl type.)
				sub = &CompoundExpression{yy: p.YY(), Expr: &Typecast{yy: p.YY(), Type: v.Type, Value: sub}}
			}
			e.Expr = sub
			reparent(e)
		}
		return true
	}
	for _, st := range body.Statements[len(decls):] {
		st.Walk(DepthFirst, nil, remapParams)
	}

	// --- Void function ---
	if f.Return == 0 {
		as, ok := c.Parent().(*AStatement)
		if !ok {
			// Not a statement of its own.  A for-loop init or post clause is
			// still a place the value is discarded, and a bare void call there
			// is valid LSL, so try those before giving up; everything else is a
			// void function used as a value, which the caller reports.
			why = autoInlineVoidForClause(c, body, yy)
			return why == refuseNone, why
		}
		if len(body.Statements) == 0 {
			as.Node = nil
			return true, refuseNone
		}
		if !Replace(as, body) {
			as.Node = body
		}
		returnsToJumps(body, yy)
		return true, refuseNone
	}

	// --- Value-returning function ---

	// Count return statements in the (already-remapped) body.
	returnCount := 0
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if _, ok := n.(*Return); ok {
			returnCount++
		}
		return true
	})
	if returnCount == 0 {
		return false, refuseNoReturn
	}

	// Simple case: body is just a single return expression with no prefix
	// statements.  Replace the call directly with the return expression.
	//
	// For a float function that keeps the value only when the width of the
	// return does not matter.  SL hands a returned value back at full or at
	// float precision, as Mono decides (E-F5, C109, S28: a tiny `return a +
	// 1.0;` came back narrow), and the spliced expression is always full
	// precision -- an integer one included, since the (float) cast below is
	// exact.  So under keep-precision the expression must be float32-exact or
	// its consumer must narrow it anyway (autoFloatReturnSubstOK); otherwise it
	// falls through to the general strategy, which refuses it too.  By default
	// (S29) the last bits are not kept and every return is spliced.
	if returnCount == 1 && len(body.Statements) == 1 {
		r, ok := body.Statements[0].(*Return)
		if ok && !(f.Return == FLOAT && s.lexer.keepPrecision() && !autoFloatReturnSubstOK(c, r.Expr)) {
			expr := r.Expr
			// A real call coerces the returned value to the function's declared
			// type (int->float, string<->key); the general strategy below gets
			// that for free via its typed __result var, but substituting the
			// return expression bare drops it -- `$inline float half(){return 1;}`
			// used as `half()/2` became `1/2` (integer division = 0), not
			// `1.0/2` (= 0.5).  Re-insert the cast, wrapped so a nested cast in
			// the consumer stays parenthesised (see the argument path).
			if inlineNeedsCast(expr.GetType(), f.Return) {
				expr = &CompoundExpression{yy: expr.YY(), Expr: &Typecast{yy: expr.YY(), Type: f.Return, Value: expr}}
			}
			if !autoSubstituteExpr(c, c.Parent(), expr) {
				return false, refuseNoSubstArm
			}
			return true, refuseNone
		}
	}

	// Direct-return fast path: `return f(args);` inside a function with the
	// exact same return type as f, where every path through body syntactically
	// returns (`stmtTerminates`).  Replace the Return statement directly with
	// body -- no __result slot, no return-to-jump rewrite, and no end label.
	if ret, ok := c.Parent().(*Return); ok && ret.Expr == Expression(c) {
		if callerFn := autoEnclosingFunc(ret); callerFn != nil &&
			callerFn.Return == f.Return && stmtTerminates(body) {
			if Replace(ret, body) {
				return true, refuseNone
			}
		}
	}

	// General case: multiple returns, or prefix statements from parameter
	// remapping.  Use a result variable + end label inserted into the
	// enclosing block.
	//
	// The generated code looks like:
	//
	//   integer __result;        // (or float, etc.)
	//   {                        // inlined body (each "return expr" becomes
	//       ...                  //   "__result = expr; jump __end_N;")
	//   }
	//   @__end_N;
	//   <original statement using __result instead of the call>
	//
	// This strategy cannot be applied when the call is in a repeatedly-
	// evaluated position of a loop (while condition, for condition or
	// post-increment): the setup code would only run once before the loop,
	// leaving __result stale on subsequent iterations.
	if autoInLoopCond(c) {
		return false, refuseLoopSlot
	}

	// Do not run the general strategy when the enclosing statement is the bare
	// body of an if/while/for/do; inserting setup before it would hoist the
	// inlined body out of the construct.  See autoEnclosingStmtInBlock.
	if !autoEnclosingStmtInBlock(c) {
		return false, refuseNoBlock
	}

	// The general strategy moves the inlined body in front of the whole
	// statement.  LSL evaluates binop operands right-to-left and call
	// arguments left-to-right, so other side-effecting subexpressions of the
	// statement may run BEFORE this call (e.g. m() in `f(1) + m()`); hoisting
	// an OBSERVABLE body above them would reorder the trace.  Keep the call
	// in that case.  (For a cost-based candidate this often resolves on a
	// later loop iteration, once the earlier-evaluated call has itself been
	// inlined; for $inline it surfaces as the "could not be inlined" error
	// and the user must hoist.)  An unobservable body -- local writes and
	// NoSideEffect calls only, including the prepended argument temps --
	// commutes with anything and may always be hoisted.
	if autoHoistConflicts(c, body) {
		return false, refuseEvalOrder
	}

	_, encBlock, idx := autoFindEnclosingStmt(c)
	if encBlock == nil {
		return false, refuseNoBlock // cannot find a block to insert into -- skip
	}

	// The __result variable is a float32 STORE, and a real return is not one
	// (E-F5, C109): SL may hand the caller the returned expression's double
	// value.  So for a float function the strategy is exact only when the
	// store cannot round -- every returned expression is already float32 --
	// or when the call's own consumer narrows it anyway.  Otherwise the one
	// shape that needs no __result at all is a single `return` behind argument
	// temps; under keep-precision it is refused as well (S29), since SL may
	// hand that return back narrow.
	//
	// By default the store's rounding is not kept from happening: the hoisted
	// shape is still taken where it fits, being the smaller code, and any
	// other body takes the general strategy.
	if f.Return == FLOAT && !autoFloatResultStoreExact(c, body) {
		why = s.autoInlineHoistedArgTemps(c, body, decls, encBlock, idx)
		if why == refuseNone || s.lexer.keepPrecision() {
			return why == refuseNone, why
		}
	}

	// Declare result variable in the enclosing block's scope.
	retVarName := yy.lex.nextVar()
	retDecl := &VariableDecl{yy: yy, Type: f.Return, Name: retVarName}
	retSrc := encBlock.yy.scope.Add(&retDecl.yy, f.Return, retVarName, retDecl)
	retDecl.Source = retSrc

	// Create the end label that all returns will jump to.  Register it in
	// the call-site scope so that Sweep's Lookup can find it and correctly
	// mark the code after the label as reachable.
	endLabel := yy.lex.nextLabel()
	endLabelNode := &Label{yy: yy, Name: endLabel}
	endLabelSrc := yy.scope.Add(&yy, 0, endLabel, endLabelNode)
	endLabelNode.Source = endLabelSrc

	// Replace every "return expr" in the body with "_v_N = expr; jump endLabel".
	// Collect returns first so we don't modify the tree while walking it.
	// Use the call-site yy for Jump so that Lookup uses the same scope chain
	// as the registration above.
	var returns []*Return
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if r, ok := n.(*Return); ok {
			returns = append(returns, r)
		}
		return true
	})
	for _, r := range returns {
		// Ensure the return lives directly in a Block so we can insert the
		// assignment before it.  If it's the bare body of an if/while/for
		// (e.g. "if (cond) return x;"), wrap it first.
		b, ok := r.Parent().(*Block)
		if !ok {
			wrap := &Block{yy: r.yy, Statements: []Statement{r}}
			Replace(r, wrap) // e.g. If.Body = wrap
			reparent(wrap)
			b = wrap
		}

		assign := &AStatement{yy: r.yy, Node: &Binop{
			yy:    r.yy,
			Op:    '=',
			Left:  &LValue{yy: yy, Type: f.Return, Name: retVarName, Source: retSrc},
			Right: r.Expr,
		}}
		// Find the Return's index in its parent block and insert before it.
		for i, s := range b.Statements {
			if s == r {
				b.Statements = append(b.Statements[:i+1], b.Statements[i:]...)
				b.Statements[i] = assign
				break
			}
		}
		Replace(r, &Jump{yy: yy, Name: endLabel})
	}

	// The body's trailing "jump endLabel" (left by converting the tail return)
	// falls straight through to endLabelNode, which autoInsertBefore places
	// immediately after the body block below.  It is not removed here: Optimize1's
	// fall-through-jump rule drops it -- the in-block case once a scopeless body is
	// merged into the enclosing block, or the cross-block case (a nested block
	// ending in a jump whose enclosing-block successor is the target label) when
	// the body keeps its own scope.

	// Insert the result variable declaration, the inlined body (as a nested
	// block), and the end label into the enclosing block before the original
	// statement.  Keeping the body as a nested Block means SweepBlock treats
	// it as a single non-terminal statement and continues to mark the code
	// after the label as reachable.  The registered label lets the Jump
	// inside the body find its target via Lookup and also sweep from there.
	autoInsertBefore(encBlock, idx, []Statement{
		&AStatement{yy: yy, Node: retDecl},
		body,
		endLabelNode,
	})

	// Replace the call expression with a reference to the result variable.
	Replace(c, &LValue{yy: yy, Type: f.Return, Name: retVarName, Source: retSrc})
	return true, refuseNone
}

// autoInlineVoidForClause inlines a bare void call standing in a for loop's
// init or post clause.  It returns refuseNone when it did, and otherwise the
// cause for inlineFailureReason -- refuseVoidValue for any context but a for
// clause, where a void call really is being used as a value.
//
// Both clauses are statement positions as far as the author is concerned:
// `for (bump(); g < 3; bump())` is exactly what a void function is for, SL
// compiles it, and in a for-init there is nowhere else to put the call -- the
// init slot IS the statement.  Refusing it made `$inline` reject valid LSL and
// then advise "call it as its own statement", which cannot be done (C9).
//
// The two clauses are NOT equally free, because they run a different number of
// times:
//
//   - A body that is one expression statement is substituted IN PLACE, exactly
//     as the single-return case is for a value-returning callee.  The expression
//     is then evaluated where the call stood, so this is sound in both clauses,
//     including the post, which runs every iteration.
//   - A body that needs STATEMENTS has nowhere to go inside a clause -- a clause
//     holds expressions -- so it must go in front of the whole for statement.
//     That is sound for the INIT, which runs exactly once and before everything
//     else in the loop, and WRONG for the POST, which runs every iteration: the
//     statements would run once, ahead of the loop.  So the post is refused and
//     inlineFailureReason tells the author to move the call to the end of the
//     loop body, which runs every iteration and is a statement position.
func autoInlineVoidForClause(c *Call, body *Block, yy yySymType) inlineRefusal {
	slot := autoForClauseSlot(c)
	if slot == "" {
		return refuseVoidValue
	}

	// An empty body leaves nothing to evaluate; drop the clause expression
	// entirely, as the statement path drops the statement.
	if len(body.Statements) == 0 {
		if !autoDropForClauseExpr(c) {
			return refuseNoSubstArm
		}
		return refuseNone
	}

	// One expression statement: substitute it where the call stood.
	if len(body.Statements) == 1 {
		if e := autoStmtAsExpr(body.Statements[0]); e != nil {
			if !autoSubstituteExpr(c, c.Parent(), e) {
				return refuseNoSubstArm
			}
			return refuseNone
		}
	}

	if slot != slotForInit {
		return refuseLoopSlot // the post clause cannot hold statements; see above
	}

	// Statements in the init clause: hoist them in front of the for statement.
	// The guards below are the general strategy's, held for the same reasons --
	// see the comments there.  autoConflictsBeforeCall covers the one ordering
	// hazard this shape adds: with a comma list (`for (a(), bump(); ...)`) the
	// hoist moves the body ahead of the elements to its left, and an ExprList
	// parent is one of the shapes it treats conservatively.
	if autoHoistConflicts(c, body) {
		return refuseForInitOrder
	}
	if !autoEnclosingStmtInBlock(c) {
		return refuseNoBlock
	}
	_, encBlock, idx := autoFindEnclosingStmt(c)
	if encBlock == nil {
		return refuseNoBlock
	}
	if !autoDropForClauseExpr(c) {
		return refuseNoSubstArm
	}
	// A `return;` in the body becomes a jump to a label appended to the body,
	// exactly as on the statement path -- there is no result variable, so
	// nothing else has to happen at the exit.
	returnsToJumps(body, yy)
	autoInsertBefore(encBlock, idx, []Statement{body})
	return refuseNone
}

// autoStmtAsExpr returns the expression a statement consists of, or nil when the
// statement is not simply an expression.
//
// The types are listed rather than tested with an Expression assertion because
// *VariableDecl satisfies Expression too, and `integer t = 1` is not something
// that can be dropped into a for clause.
func autoStmtAsExpr(st Statement) Expression {
	as, ok := st.(*AStatement)
	if !ok {
		return nil
	}
	switch as.Node.(type) {
	case *Binop, *Call, *Prefix, *Postfix, *CompoundExpression, *Typecast:
		if e, ok := as.Node.(Expression); ok {
			return e
		}
	}
	return nil
}

// autoDropForClauseExpr removes call c from the for clause holding it, leaving
// an empty clause (`for (; c; p)`) when it was the whole thing.  The empty
// clause is an empty ExprList, which is what the parser itself builds for a
// clause the author left out, rather than a nil Expression -- several nodes call
// methods on the clause without a nil check.
func autoDropForClauseExpr(c *Call) bool {
	switch t := c.Parent().(type) {
	case *For:
		empty := &ExprList{yy: c.yy}
		switch Node(c) {
		case t.Expr1:
			t.Expr1 = empty
			return true
		case t.Expr3:
			t.Expr3 = empty
			return true
		}
	case *ExprList:
		for i, e := range t.Exprs {
			if e == Node(c) {
				t.Exprs = append(t.Exprs[:i], t.Exprs[i+1:]...)
				return true
			}
		}
	}
	return false
}

// autoFloatResultStoreExact reports whether storing a float function's return
// values into autoInlineOne's __result variable, as its general strategy does,
// leaves the caller seeing what a real call would.  A real call may hand back
// what it returns at full precision (E-F5, C109) or at float precision (S28),
// as Mono decides; the __result store always rounds.  The two agree whatever
// SL does when the call's consumer narrows the value itself
// (floatConsumerNarrows), or when every `return` expression in body is already
// float32-exact (floatSubstSafe), so that the store cannot round it.
//
// That includes an INTEGER return expression.  SL does not narrow a return by
// its type: from a larger body, `return n;` with n = 16777217 came back wide
// (S28, s28g), so `return 5;` passes and `return n;` does not -- the same test
// cseNarrowFloatReturns makes.  (verify-d46 case 18, which had seemed to show
// an integer return narrowed, returned from a tiny body.)  Otherwise there is
// no LSL local that holds the value at both widths, and the site cannot take
// the general strategy.
func autoFloatResultStoreExact(c *Call, body *Block) bool {
	if floatConsumerNarrows(c) {
		return true
	}
	exact := true
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if r, ok := n.(*Return); ok && r.Expr != nil && !floatSubstSafe(r.Expr) {
			exact = false
		}
		return exact
	})
	return exact
}

// autoFloatReturnSubstOK reports whether splicing a float function's returned
// expression e in place of call c, with no store between, leaves the caller
// seeing what a real call would.  The spliced expression is always full
// precision, and a real call's result may be either (S28: a tiny `return a +
// 1.0;` came back narrow, s28f), so it does only when the width cannot matter:
// c's consumer narrows the value anyway, or e is float32-exact.  It is asked
// only under keep-precision (S29).
func autoFloatReturnSubstOK(c *Call, e Expression) bool {
	return floatConsumerNarrows(c) || floatSubstSafe(e)
}

// autoInlineHoistedArgTemps inlines a call whose cloned body is exactly the
// argument temps autoInlineOne prepended (argDecls) followed by one `return
// expr;` -- a one-statement function some of whose arguments needed a temp.
// The temps go in front of the enclosing statement, as the general strategy
// would put them, and expr replaces the call, as the simple substitution would
// have.  No __result variable is involved, so a float return that is not
// float32-narrow reaches the caller unrounded, as from a real call when SL
// returns it wide (E-F5).  SL may also return it narrow (S28), so under
// keep-precision expr must pass autoFloatReturnSubstOK, or nothing is inlined
// and the result is refuseFloatReturn.
//
// The caller has already made every check the general strategy makes before it
// moves code in front of the statement (loop condition, braceless body,
// evaluation order, an enclosing block); the temps are a subset of the body
// those checks were made on.  The temps were registered in the body's scope,
// and the body does not survive, so each is re-registered in encBlock's scope,
// where it is now declared, and the reads in expr are repointed at the new
// Source.  For any other body shape it inlines nothing and returns
// refuseFloatStore (the store it was the alternative to is what is refused);
// refuseNone means it inlined.
func (s *Script) autoInlineHoistedArgTemps(c *Call, body *Block, argDecls []Statement, encBlock *Block, idx int) inlineRefusal {
	n := len(body.Statements)
	if n < 2 || n-1 != len(argDecls) {
		return refuseFloatStore
	}
	for i, st := range argDecls {
		if body.Statements[i] != st {
			return refuseFloatStore
		}
	}
	r, ok := body.Statements[n-1].(*Return)
	if !ok || r.Expr == nil {
		return refuseFloatStore
	}
	var vds []*VariableDecl
	for _, st := range argDecls {
		as, ok := st.(*AStatement)
		if !ok {
			return refuseFloatStore
		}
		vd, ok := as.Node.(*VariableDecl)
		if !ok || vd.Source == nil {
			return refuseFloatStore
		}
		vds = append(vds, vd)
	}
	expr := r.Expr
	if s.lexer.keepPrecision() && !autoFloatReturnSubstOK(c, expr) {
		return refuseFloatReturn
	}
	// A real call converts an integer return to float; the (float) cast is
	// that conversion, as on the simple path.  Reaching here with an integer
	// expr needs S29's integer-returns rule in autoFloatResultStoreExact.
	if inlineNeedsCast(expr.GetType(), FLOAT) {
		expr = &CompoundExpression{yy: expr.YY(), Expr: &Typecast{yy: expr.YY(), Type: FLOAT, Value: expr}}
	}
	if !autoSubstituteExpr(c, c.Parent(), expr) {
		return refuseNoSubstArm
	}
	yy := c.yy
	moved := map[*Source]*Source{}
	for i, vd := range vds {
		old := vd.Source
		delete(old.Scope.Identifiers, old.Name)
		delete(old.Scope.lex.uid2source, old.Uid)
		vd.yy = yy
		argDecls[i].(*AStatement).yy = yy
		moved[old] = encBlock.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)
	}
	expr.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if lv, ok := n.(*LValue); ok && lv.Source != nil {
			if nsrc := moved[lv.Source]; nsrc != nil {
				lv.Source = nsrc
			}
		}
		return true
	})
	autoInsertBefore(encBlock, idx, argDecls)
	return refuseNone
}

// autoDirectReturnSite reports whether call c is directly the return expression
// of an enclosing function with the same return type as f, and f's body
// syntactically terminates on all paths.  In that case autoInlineOne replaces
// the Return directly with the inlined body and allocates no __result slot.
func autoDirectReturnSite(c *Call, f *Function) bool {
	if f.Return == 0 || f.Body == nil {
		return false
	}
	ret, ok := c.Parent().(*Return)
	if !ok || ret.Expr != Expression(c) {
		return false
	}
	callerFn := autoEnclosingFunc(ret)
	return callerFn != nil && callerFn.Return == f.Return && stmtTerminates(f.Body)
}

// autoEnclosingIsFunction reports whether the nearest enclosing body is a
// FUNCTION rather than an event handler.  Used for the U10 warning: putting a
// state change into a function changes that function's contract for its own
// callers, one level removed from the $inline that caused it.
func autoEnclosingFunc(n Node) *Function {
	for cur := n.Parent(); cur != nil; cur = cur.Parent() {
		switch t := cur.(type) {
		case *Event:
			return nil
		case *Function:
			return t
		}
	}
	return nil
}

func autoEnclosingIsFunction(n Node) bool {
	return autoEnclosingFunc(n) != nil
}

// jumpReachesBodyEnd reports whether jumping to j's label lands somewhere that
// runs nothing further -- making the jump equivalent to a bare return.
//
// A `return;` inside a nested block is lowered to a jump to one shared exit
// label before inlining runs, so `f(); return;` reaches this as `f(); jump L;`
// with `@L;` near the end of the body.  Treating that as "something follows"
// would misread the most common shape there is -- it is what `Teleporter.lsl`
// does at every level of menuResponse <- menuListen <- doListen <- listen.
//
// The label may sit at any nesting depth, so rather than assume it is a direct
// child of the body this asks the question already answered for calls: is the
// LABEL itself in tail position?  Nothing running after the label is exactly
// what makes the jump transparent, and autoInTailPosition already handles
// enclosing ifs and loops correctly.
func jumpReachesBodyEnd(j *Jump, seen map[string]bool) bool {
	// A label whose tail contains another jump recurses back here, so a cycle
	// (@a; jump b; @b; jump a;) would not terminate.  Neither amd64 nor I could
	// construct one -- earlier passes collapse every cycle we tried, including
	// under --noopt -- but the guard is three lines and the failure mode is a
	// hung compiler, so it is not worth resting on a pass ordering that could
	// change.  A revisited label answers false: unproven, which declines the
	// inline rather than allowing a wrong one.
	if seen == nil {
		seen = map[string]bool{}
	}
	if seen[j.Name] {
		return false
	}
	seen[j.Name] = true
	var body *Block
	for cur := Node(j); cur != nil && body == nil; cur = cur.Parent() {
		switch t := cur.Parent().(type) {
		case *Function:
			body = t.Body
		case *Event:
			body = t.Body
		}
	}
	if body == nil {
		return false
	}
	found := false
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if found {
			return false
		}
		if l, ok := n.(*Label); ok && l.Name == j.Name {
			found = autoInTailPositionSeen(l, seen)
			return false
		}
		return true
	})
	return found
}

// autoInTailPosition reports whether NOTHING executes after n within the
// function or event body containing it.
//
// This is what makes inlining a state-changing function safe.  A state change
// inside a function ends that function and lets the CALLER continue; inlined,
// it sits at the call site and ends the caller too.  Those differ only if the
// caller had something left to run -- so at a tail call the two are identical:
//
//	tail position     not inlined  d1 c1 n1      inlined  d1 c1 n1
//	code after call   not inlined  d1 c1 d2 n1   inlined  d1 c1 n1
//
// "Nothing after" must hold for the WHOLE enclosing body, not just the
// innermost block: code following an enclosing `if` runs too, and any enclosing
// loop may iterate again.  Both disqualify.  Anything this cannot place
// conservatively returns false -- declining an inline costs bytes, allowing a
// wrong one costs correctness.
func autoInTailPosition(n Node) bool { return autoInTailPositionSeen(n, nil) }

// autoInTailPositionSeen carries the set of labels already visited, so a jump
// cycle terminates instead of recursing forever.  See jumpReachesBodyEnd.
func autoInTailPositionSeen(n Node, seen map[string]bool) bool {
	if n == nil {
		return false
	}
	cur := n
	// A call is only in tail position if it IS the whole statement (`f();` or
	// `return f();`).  Any surrounding expression, assignment, outer call, or
	// branch/loop condition still runs after the call returns.
	if _, isCall := cur.(*Call); isCall {
		switch p := cur.Parent().(type) {
		case *AStatement:
			if Node(p.Node) != cur {
				return false
			}
			cur = p
		case *Return:
			if Node(p.Expr) != cur {
				return false
			}
			cur = p
		default:
			return false
		}
	}
	for cur != nil {
		switch p := cur.Parent().(type) {
		case *Block:
			idx := -1
			for i, st := range p.Statements {
				if Node(st) == cur {
					idx = i
					break
				}
			}
			if idx < 0 {
				return false
			}
			// Anything after this statement in the block disqualifies it -- with two
			// exceptions that are genuinely nothing:
			//
			//   - statements that emit no code (the optimizer leaves those behind);
			//   - a bare `return;`, which just ends the body.  Reaching one means
			//     nothing further runs anywhere, so the call IS in tail position and
			//     no enclosing level can change that.  Verified: `f(); return;`
			//     behaves identically inlined and not, where `f(); llOwnerSay(..);`
			//     does not.
			//
			// `return expr;` is NOT transparent -- the expression still evaluates in
			// the uninlined form and would be skipped in the inlined one.
			for _, rest := range p.Statements[idx+1:] {
				if stmtIsEmpty(rest) {
					continue
				}
				if r, ok := rest.(*Return); ok && r.Expr == nil {
					return true
				}
				// A `jump` to a label with nothing executable after it is the same
				// thing as a bare return.  Real code hits this constantly: a
				// `return;` inside a nested block is lowered to a jump to a shared
				// exit before inlining runs, so without this the rule never fires
				// on the idiom it exists for.
				if j, ok := rest.(*Jump); ok && jumpReachesBodyEnd(j, seen) {
					return true
				}
				return false
			}
			cur = p
		case *If:
			if Node(p.Body) != cur && Node(p.Else) != cur {
				return false
			}
			cur = p
		case *Function, *Event:
			return true // reached the top of the body with nothing after
		default:
			return false // enclosing loop, switch, or unrecognized parent
		}
	}
	return false
}

// autoFindContext walks up the parent chain from n and returns the name of the
// nearest enclosing Event or Function, or "?" if none is found.
func autoFindContext(n Node) string {
	cur := n.Parent()
	for cur != nil {
		switch t := cur.(type) {
		case *Event:
			return t.Name
		case *Function:
			return t.Name
		}
		cur = cur.Parent()
	}
	return "?"
}

// autoSubstituteExpr replaces the Call node c (held in parent) with expr.
// Returns false if the parent context is not one we can handle.
func autoSubstituteExpr(c *Call, parent Node, expr Expression) bool {
	switch t := parent.(type) {
	case *CompoundExpression:
		t.Expr = expr
	case *VariableDecl:
		t.Value = expr
	case *Binop:
		switch Node(c) {
		case t.Right:
			t.Right = wrapExpr(expr)
		case t.Left:
			t.Left = wrapExpr(expr)
		default:
			return false
		}
	case *AStatement:
		t.Node = expr
	case *Call:
		for i, p := range t.Parameters {
			if p == Node(c) {
				t.Parameters[i] = expr
				return true
			}
		}
		return false
	case *List:
		// A call as a list element: substitute in place.  Elements are
		// comma-delimited, so no parenthesisation is needed, and each is
		// evaluated where it stands -- exactly where the call was (R2, extended
		// to list/vector/rotation literals).
		for i, e := range t.Exprs {
			if e == Node(c) {
				t.Exprs[i] = expr
				return true
			}
		}
		return false
	case *ExprList:
		// A for-init or for-post clause with two or more expressions: the
		// parser always builds one of these, and optimize-const.go unwraps only
		// the single-element case, so anything with a comma still has the
		// ExprList as the call's parent when auto-inline runs.  Substitute in
		// place for the same reason as *List: the elements are comma-delimited
		// and each is evaluated where it stands, so the return expression lands
		// exactly where the call was.  Without this case the call fell to the
		// default below and dropped into the general strategy, which then
		// refused it for being in a loop-evaluated position -- so a forced
		// $inline in `for (...; ...; one(), i++)` was rejected outright while
		// the identical call in `for (...; ...; one())` inlined.
		//
		// A for clause is the only place an ExprList survives TO THE
		// OPTIMIZER.  The other `expressionlist` productions (call arguments,
		// list literals, $case labels) copy the elements into their own node
		// and drop the list.  The one production that does keep the list --
		// StencilInstantiation.Args -- is a globals-only node that
		// ExpandStencils removes unconditionally (optimize-stencil.go: the
		// *StencilInstantiation case appends only the stamped result, never
		// the node itself, on every path including the error ones), and that
		// runs long before inlineForced or AutoInline.  So it cannot reach
		// here.  If stencils ever grow a nested form, or a new context starts
		// holding an ExprList, re-check that its elements are evaluated in
		// place before letting them through here.
		for i, e := range t.Exprs {
			if e == Node(c) {
				t.Exprs[i] = expr
				return true
			}
		}
		return false
	case *Vector:
		// Parenthesise like the *Binop case.  A bare relational expression in a
		// component (`<x > 1, 0, 0>`) is resolved the same way by SL as the
		// parenthesised form (verified: identical lslcomp CIL), but wrapExpr
		// removes the `>`-vs-vector-close ambiguity by construction.  wrapExpr
		// leaves constants and lvalues bare, so simple components are unchanged.
		switch Node(c) {
		case t.X:
			t.X = wrapExpr(expr)
		case t.Y:
			t.Y = wrapExpr(expr)
		case t.Z:
			t.Z = wrapExpr(expr)
		default:
			return false
		}
	case *Quaternion:
		switch Node(c) {
		case t.X:
			t.X = wrapExpr(expr)
		case t.Y:
			t.Y = wrapExpr(expr)
		case t.Z:
			t.Z = wrapExpr(expr)
		case t.S:
			t.S = wrapExpr(expr)
		default:
			return false
		}
	case *If:
		t.Expr = expr
	case *While:
		// A loop condition is re-evaluated every iteration, so the general
		// (result-variable + setup) strategy is unsound here -- but this simple
		// path substitutes only the body's return EXPRESSION, which is
		// re-evaluated in place exactly as the original call was.  That is
		// always sound, so a forced $inline used as a while condition inlines
		// here rather than erroring (R2).
		if Node(c) != t.Expr {
			return false
		}
		t.Expr = expr
	case *Do:
		if Node(c) != t.Expr {
			return false
		}
		t.Expr = expr
	case *For:
		// The call may be the for-init, condition, or post expression; replace
		// whichever slot it occupies.  All three re-evaluate the substituted
		// expression exactly where the call stood.
		switch Node(c) {
		case t.Expr1:
			t.Expr1 = expr
		case t.Expr2:
			t.Expr2 = expr
		case t.Expr3:
			t.Expr3 = expr
		default:
			return false
		}
	case *Return:
		t.Expr = expr
	case *Prefix:
		t.Right = &CompoundExpression{yy: expr.YY(), Expr: expr}
	case *Typecast:
		t.Value = expr
	default:
		return false
	}
	return true
}

// autoBodyOutsideWrites returns the names the inlined body assigns that are
// visible OUTSIDE it: globals, and locals of the caller reached through an
// argument expression (the `j` of `f(j++)`, which becomes a prepended argument
// temp).  Writes to the body's own locals and remapped parameters are private
// and are omitted.
//
// autoBodyOutsideWrites returns the names the inlined body assigns that are
// visible outside it, and whether the body contains a side-effecting (or
// unresolved) call that may write any global or world state.
func autoBodyOutsideWrites(body *Block) (writes map[string]bool, seCall bool) {
	locals := autoBodyLocals(body)
	writes = map[string]bool{}
	note := func(e Expression) {
		switch lhs := e.(type) {
		case *LValue:
			if !locals[lhs.Source] {
				writes[lhs.Name] = true
			}
		case *Binop: // field write: v.x = ..., v.x++
			if lhs.Op == '.' {
				if lv, ok := lhs.Left.(*LValue); ok && !locals[lv.Source] {
					writes[lv.Name] = true
				}
			}
		}
	}
	body.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		switch t := n.(type) {
		case *Call:
			if t.Source == nil || t.Source.SideEffect != NoSideEffect {
				seCall = true
			}
		case *Binop:
			if assignment[t.Op] {
				note(t.Left)
			}
		case *Postfix:
			note(t.Left)
		case *Prefix:
			if t.Op == INC_OP || t.Op == DEC_OP {
				note(t.Right)
			}
		}
		return true
	})
	return writes, seCall
}
