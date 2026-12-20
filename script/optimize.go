package script

import "fmt"

// Optmizations to be done:
//		(x+1) == (x+1) should also always be true
//
//	string strReplace(string str, string search, string replace) {
//	    return llDumpList2String(llParseStringKeepNulls(str, [search], []), replace);
//	}

var bail = struct{ failed bool }{true}

// guardBail records that the caller's frame will recover panic(bail), and
// returns the function that takes the promise back.  Use it as
// `defer s.guardBail()()` in any function that supplies such a recover.
//
// It exists because the contract stated below had nothing enforcing it.  The
// three keepers of it are Translate, Optimize and AddLLOwnerSayPrefix -- the
// last being an exported entry point outside Optimize entirely, which supplies
// its own recover precisely so the sentinel does not escape.  A name-keyed check
// on the call stack would do the same job and break silently on a rename; this
// cannot.
//
// The counter is per-compile (it lives on the lexer) rather than per-process, so
// two parses in parallel do not see each other's promises.
func (s *Script) guardBail() func() {
	x := s.yy.lex
	x.bailGuard++
	return func() { x.bailGuard-- }
}

// unrecovered is what bailOnFailure raises instead of bail when nothing on the
// stack has promised to recover it.  It is an error, so it prints itself, and it
// is exported-shaped prose rather than a struct{bool}: the whole failure being
// described is a caller receiving a value it cannot interpret.
type unrecovered struct{ pass string }

func (u unrecovered) Error() string {
	return "elsl: " + u.pass + " reported a fatal diagnostic from outside " +
		"Optimize/Translate, where nothing recovers it.  A pass may only be " +
		"called from there, or from a caller that supplies the same recover " +
		"(see Script.guardBail and Script.AddLLOwnerSayPrefix)."
}

// bailOnFailure panics if there was a fatal error and expects Optimize to
// recover the panic.  Functions calling bailOnFailure must be called from
// Optimize.
//
// That contract is now checked rather than merely written down: a call site with
// no recover for panic(bail) gets `unrecovered` instead, which says what the
// caller did wrong.  It was worth checking because the failure is silent and
// remote -- a prototype that called a check directly panicked on every corpus
// script during T4 -- and because every one of the ~56 exported passes is a
// one-word call an external consumer can make on the *Script that Parse returns
// even after a fatal diagnostic.  Cost: nothing on a clean compile, since the
// test is inside the `fatal` branch and that branch fires at most once per
// failing compile.
func (s *Script) bailOnFailure() {
	// A panic already unwinding through us must not be replaced by panic(bail):
	// recover() returns the MOST RECENT value, so a genuine compiler bug would
	// reach Translate's recover as an ordinary bail and exit 0.  Re-raise it
	// instead, and do not run CheckYY over a tree a panicking pass left
	// half-rewritten.
	if r := recover(); r != nil {
		panic(r)
	}
	// The per-pass invariant check is the FINE-GRAINED mode and is opt-in: it
	// is 41% of every whole-tree walk the compiler makes, which was a fair
	// price for a debugging aid when the corpus was a few hundred scripts and
	// is not at two thousand.  checkTree runs it at the coarse points instead.
	// See verifyTreeEnabled for what turning it back on buys.
	if !s.yy.lex.fatal && s.yy.lex.verifyTreeEnabled() {
		s.checkYYAfterPass()
	}
	if s.yy.lex.fatal {
		if s.yy.lex.bailGuard == 0 {
			// runtime.Callers(0) is itself, 1 is passName, 2 is here, 3 is the
			// pass that deferred us -- one frame shallower than
			// checkYYAfterPass, which has an extra call in between.
			panic(unrecovered{pass: passName(3)})
		}
		panic(bail)
	}
}

// checkTree runs the CheckYY invariant at a COARSE point -- the end of
// Translate, the end of each optimize-loop iteration, and once more at the very
// end of Optimize -- and bails if it fired.  This is what the default build pays
// for the check: six or so walks a compile instead of one after every pass.
//
// The last of those four is not one of the loops: the tail of Optimize is a
// dozen straight-line passes (ResolveUsed, HoistConstants, Simplify,
// UnusedParams, MergeVars, ReorderDecls, ShrinkNames, ShieldStateChanges and
// the rest) that no loop check follows, so without it the tree that is actually
// EMITTED would be the one part of the compile never verified.  ShrinkNames is
// in that tail and has produced a name collision before.  One walk per compile.
//
// What the coarse placement gives up is the DIAGNOSTIC, not the detection.  A
// node left without a lexer is usually dereferenced by the next pass along, so
// with only these checks in place the compile dies in a Go panic before the
// loop's own check is reached, and the reader gets a stack trace rather than
// "Missing lex in *script.IntConstant after (*Script).Rewrite".  That is the
// accepted cost, and it is why the fine-grained mode has to stay one flag away:
// re-run with `-P verify-tree` and the check is back after every pass, naming
// the one that did it.  The panic path says so; see rethrow.
func (s *Script) checkTree() {
	if s.yy.lex.fatal {
		return
	}
	s.CheckYY()
	if s.yy.lex.fatal {
		panic(bail)
	}
}

// checkYYAfterPass is CheckYY plus the attribution that makes the fine-grained
// mode worth turning on: it names the pass that left the tree in this state.
//
// bailOnFailure is DEFERRED by the pass, so at the moment it runs the pass's own
// frame is still on the stack, two above this one.  That is the same trick
// walkcount.go's charge uses, and it is only ever paid on the opt-in path.
func (s *Script) checkYYAfterPass() {
	before := len(s.yy.lex.errors)
	s.CheckYY()
	// runtime.Callers(0) is itself, 1 is passName, 2 is here, 3 is
	// bailOnFailure, 4 is the pass that deferred it.
	if name := passName(4); name != "" {
		for i := before; i < len(s.yy.lex.errors); i++ {
			s.yy.lex.errors[i].Message += " after " + name
		}
	}
}

// rethrow re-raises a panic that is not bail -- a genuine compiler bug rather
// than a reported diagnostic -- after telling the reader how to get a
// diagnostic out of it instead of a stack trace.
//
// One function rather than the same two lines in Translate's recover and
// Optimize's: they are making the same decision about the same kind of value,
// and a hint that gets added to one of them and not the other is exactly the
// half-applied fix this file has produced before.
func (s *Script) rethrow(r any) {
	s.hintVerifyTree()
	panic(r)
}

// hintVerifyTree tells a reader staring at a compiler panic how to get a
// diagnostic instead.  Printed from rethrow, and only when the fine-grained check is not already on -- with
// it on, either the check already spoke or the panic is not a broken tree.
func (s *Script) hintVerifyTree() {
	if s.yy.lex.verifyTreeEnabled() {
		return
	}
	fmt.Fprintf(s.lexer.output,
		"// internal error: the compiler panicked.  If the tree was corrupted by a\n"+
			"// pass, re-running with `-P verify-tree` (or `#pragma verify-tree`) checks\n"+
			"// it after every pass and reports which one, instead of crashing later.\n")
}

func (s *Script) TraceIn() func() {
	return s.yy.lex.TraceIn(1)
}

func (s *Script) Translate() (okay bool) {
	defer s.TraceIn()()
	defer s.guardBail()()
	defer func() {
		switch r := recover(); r {
		case bail:
			okay = false
		case nil:
		default:
			s.rethrow(r)
		}
	}()

	// FIRST, ahead of even the "before everything else" below: the literals'
	// source spellings are for --pp, which returns before Translate, and no
	// pass below may see one.  See sourcetext.go for why the guarantee is this
	// ordering and not a mode flag.
	s.ClearSourceText()

	// The parser leaves parent pointers unset; mark dirty so the first
	// pass that reads Parent() triggers an initial reparent.
	s.needsReparent = true

	// NOTE: "standard" mode is a FRONT-END restriction -- it refuses the eLSL
	// enhancements (the lexer rejects $ keywords and # directives) -- it does
	// NOT mean "skip translation" and it does not disable optimization.
	//
	// This used to return early here, which skipped the setup Optimize()
	// depends on (scope/reference resolution, SetTypes, CheckSources) while
	// lex.go still ran Optimize(), because that is gated only on
	// "no-optimize".  The liveness passes then saw an unprepared tree with no
	// live references and elided the ENTIRE script body: `elslc --std`
	// emitted `default { state_entry() { } }` for ordinary valid standard LSL.
	//
	// The expansion passes below are no-ops on standard input (their
	// constructs cannot be spelled without the eLSL syntax the lexer already
	// refused), and the ones that are NOT eLSL-specific -- ResolveFieldRefs
	// for `v.x`, BasicChecks, SetTypes, CheckLabels -- are exactly the setup
	// standard LSL needs too.  So run the normal pipeline in both modes.

	// Before everything else: the $NaN global has to be in the globals list
	// before any pass reads that list, and a write to it has to be refused
	// before HoistNonConstGlobalInits adds the one write that is allowed.  Both
	// are no-ops in a script that never wrote $NaN.  See nonfinite.go.
	s.AddNaNGlobal()
	s.CheckNaNGlobal()

	// Then the fold grammar.y used to do as it parsed: `-3` is one
	// IntConstant from here on, exactly as it was before P1/U1, so every pass
	// and check below sees the tree it has always seen.  Skipped under
	// no-optimize, which is what makes `--noopt` show the author `-3`.  See
	// optimize-negate.go for why this is a once-only pass here and not an arm
	// in Rewrite.
	s.FoldNegatedLiterals()

	s.ExpandStencils() // Stamp stencil instances first: the clones flow
	// through every later expansion and check as if hand-written.
	s.ExpandAlias()
	s.ExpandPragmas()
	s.ExpandForSimple()
	s.ExpandConst() // Expand all constants
	s.ExpandRange() // Expand all range statements
	// After ExpandConst, so a $const argument is already substituted, and
	// before ExpandLen (which folds $char) and any optimization (which folds
	// llChar): character zero is refused rather than folded away (C14).  Being
	// in Translate is what makes the refusal fire under --noopt too.
	s.CheckCharZero()
	// Before ExpandLen: `$len(Inst.member)` and `$len(p.field)` hold a deferred
	// `A.B` until it is resolved, and an unresolved one reads as a float, so
	// $len refused it (C116).
	s.ResolveFieldRefs() // Resolve parser-deferred var.field (vector/rotation/struct)
	s.ExpandLen()
	s.ResolveStructArrayRefs()      // Resolve parser-deferred arr[i].field / $find targets
	s.CheckInstanceUses()           // Bare/misused stencil-instance names (after resolution)
	s.ExpandStructs()               // Lower all $struct declarations and usages
	s.LowerBitwiseCompoundAssigns() // Lower &=, |=, ^=, <<=, >>= after struct hoisting

	// CollectInits rebuilds Globals.Globals; the new globals slice has
	// fewer entries but the surviving children's parents are still valid.
	// BasicChecks reads Parent(), so make sure pointers are current.
	s.CollectInits()
	s.needsReparent = true
	s.reparentIfNeeded()

	// Before BasicChecks, which has no notion of a $init block: it type-checks
	// each Return against the enclosing Function or Event, and a $init block is
	// neither.  LowerInitReturns turns the returns into jumps to the end of the
	// block and reports the forms that cannot be lowered, so nothing reaches
	// BasicChecks without an enclosing function or event.
	s.LowerInitReturns()

	// Before BasicChecks so the duplicate is the first thing said about a state
	// that has one, and in Translate rather than in Optimize1 (where it used to
	// ride on the rewriting walk) so that it is said in every mode: --noopt
	// printed both handlers at exit 0 for a file SL refuses (C22).  The handler
	// list is settled by the parse, so here is as good an answer as the end of
	// the pipeline gives -- see CheckDuplicateEvents.
	s.CheckDuplicateEvents()

	s.BasicChecks()
	s.CheckLabels()             // Validate user jump targets and label uniqueness
	s.SetTypes()                // Set up the types of all of our slices
	s.HoistSliceAssignIndices() // Capture side-effecting slice-assign indices in temps
	s.ExpandSwitchAndSlice()    // Expand all switch and slice statements
	s.ExpandLeftToRight()       // Expand all $(...) if conditions
	s.CheckSources()            // Make sure relevant Source fields are filled
	s.CheckUsed()               // $used args must name user functions (pre-inline)
	s.CheckSwitchesAndSlices()
	s.CheckCasts()
	s.FixBreaks()    // Create lables for breaks (which are the same as jumps)
	s.FixContinues() // Create labels for continues
	s.inlineForced() // expand $inline functions (forced; shares autoInlineOne)
	s.reparentIfNeeded()

	// At the end of the translation step, remove any EmptyStatements from
	// the global list.  These are inserted by ExpandAlias (for $alias decls)
	// and ExpandPragmas (for $noSideEffect, $hasSideEffect, $reference,
	// $idempotent decls) as placeholders.  EmptyStatement.String prints as
	// ";", so leaving them produces extraneous semicolons in the emitted
	// LSL (especially visible under #pragma no-optimize, which skips the
	// optimizer passes that would otherwise clean up).  We do the elision
	// here (in Translate, which always runs) rather than only in Optimize
	// so that --noopt output is clean.
	if s.Globals != nil {
		ng := make([]Node, 0, len(s.Globals.Globals))
		for _, g := range s.Globals.Globals {
			if _, ok := g.(*EmptyStatement); ok {
				continue
			}
			ng = append(ng, g)
		}
		s.Globals.Globals = ng
	}

	// Standard-mode conformance, on the tree as parsed and in EVERY mode.  The
	// refusals of eLSL's implicit coercions used to live in fixBoolBinop and
	// coerceStringConcat, inside the optimize loop, so they never saw a
	// violation an earlier pass had already folded or elided away and --std
	// accepted `if (l || 1)` (C13).  A check that Optimize can pre-empt is not a
	// check; this one runs before anything transforms the tree, and before the
	// no-optimize block below, so all four of --std, --std --noopt, default and
	// --noopt give the same verdict.
	s.CheckStandardCoercions()

	// The rest of the conformance checks, on the tree as parsed and in every
	// mode, for exactly the reason above -- CheckStandardCoercions was only the
	// first half of the answer.  CheckUndefined refuses an undefined name, a
	// mistyped initializer, a bad parameter and an operand combination SL will
	// not take, and it runs from inside the optimize loop, so all four verdicts
	// depended on what the folds and the elision passes left in front of it:
	// `integer b = 1.0;` was narrowed past the check (C24), a type error in an
	// uncalled function was elided before it (C25), and so was a dead `~f;`
	// (OptimizerSafety.md 6a-bis).  All three exit 0 by default and 1 under
	// --noopt, for source SL refuses in every case -- measured.
	//
	// AFTER CheckStandardCoercions, so a --std user still gets E3018/E3008 with
	// their remedies rather than E2005's generic "invalid type combination", and
	// before the no-optimize block below, so all four of --std, --std --noopt,
	// default and --noopt give the same verdict.  It is the diagnostic half
	// only; see CheckAsWritten for what that costs and why the loop keeps its
	// own full walk.
	s.CheckAsWritten()
	// Warn about the value of an `integer *= float`, which SL compiles and
	// will not run (intmulfloat.go).  Here so that every mode warns.
	s.CheckIntMulFloat()
	if s.lexer.standard() {
		s.CheckStandardReturns()
	}

	// CollectInits (above) moved every $init block out of Globals into
	// s.Inits; CheckInit is what injects them into state_entry.  CheckInit
	// normally runs in Optimize, which is skipped under #pragma no-optimize --
	// so without this the collected init blocks would silently vanish from
	// --noopt / --pp output.  Run it here for that case only: the optimized
	// path still calls CheckInit later (after dead-code elision, so the
	// named-$init/reachability coupling holds), and the two paths are mutually
	// exclusive, so there is no double injection.  With no elision under
	// no-optimize, every $init (named or not) is emitted, which is correct --
	// nothing is dead here.
	if s.lexer.pragmas["no-optimize"] {
		s.HoistNonConstGlobalInits()
		s.CheckInit()
		s.reparentIfNeeded()
		// eLSL's implicit "string + anything" conversion is a REQUIRED
		// lowering, normally done by CheckUndefined inside Optimize.  Without
		// this the no-optimize output keeps a bare `"n=" + count`, which the
		// SL compiler rejects with "Type mismatch" (see the $init precedent
		// above -- same hazard, different lowering).
		//
		// CheckUndefined performs that coercion AND the semantic checks that
		// go with it (undefined names, parameter and initializer types,
		// invalid operand combinations); it strictly subsumes the standalone
		// coercion walk that used to stand here.  Together with the two
		// return checks below it closes a gap where --noopt / --pp exited 0
		// on a script the real SL compiler refuses:
		//
		//   integer f(integer x) { if (x > 0) return 1; }
		//	-> SL: "Not all code paths return a value"
		//   integer x = "s";
		//	-> SL: "Type mismatch"
		//
		// The optimizer being off is not a reason to emit a broken script:
		// these passes only diagnose (plus the required coercion), so they
		// are safe on an unoptimized tree.
		//
		// eLSL's `!` on a string, list, vector or rotation is a required
		// lowering of exactly the same kind, normally done by fixNotPrefix
		// inside Rewrite: SL's `!` is integer-only, so a bare `!s` in the
		// output is another "Type mismatch" (C17/C19).  It runs before
		// CheckUndefined because that is the pass which now refuses a `!`
		// operand with no lowering, and it must not see the four that have one.
		//
		// eLSL's `&&` and `||` on a non-integer operand are the same lowering
		// once more, done by fixBoolBinop inside Rewrite: SL's boolean
		// operators are integer-only, so the coercion `s != ""` has to reach
		// the output.  Without it --noopt did not merely leave the coercion
		// undone -- CheckUndefined below saw the raw operand and REFUSED the
		// program, "string && integer: invalid type combination", so --noopt
		// rejected ordinary eLSL that compiles by default (C12).  Both
		// lowerings run before CheckUndefined for that reason, and `!` first:
		// `!s && 1` becomes `(s == "") && 1`, whose operands are then integers
		// and need no coercion at all.
		s.LowerNotPrefixes()
		s.LowerBoolBinops()
		// Another lowering of the same kind, for generated code rather than
		// source: inlining can substitute a constant 0 into a callee's
		// llChar(n), and with no optimizer to fold it the output would be a
		// llChar(0) this compiler's own front end refuses (C14).
		s.LowerCharZero()
		s.CheckUndefined()
		s.CheckReturnTypes()
		s.CheckReturns()
		s.TerminateFallThroughFunctions()
		// $error is an optimizer-dependent assertion (it fires only for a call
		// that survives dead-code elimination).  With the optimizer off it
		// cannot work, and CheckErrors -- which consumes the node -- never
		// runs, so reject its use here with a clear message rather than letting
		// the raw $error(...) leak into the output.
		s.ShieldStateChanges()
		s.CheckStates()
		s.CheckEmptyStates()
		s.CheckDeprecated()
		s.CheckStateAfterCall()
		s.RejectErrorsNoOpt()
		// With the optimizer off nothing is elided, so every function is in
		// use: resolve each $used to TRUE (see optimize-used.go) and fire
		// every $warn.
		s.ResolveUsedNoOpt()
		s.CheckWarns()
	}

	// The coarse invariant check for the whole of Translate.  Under
	// #pragma verify-tree every pass above has already been checked and this is
	// one more walk; by default it is the only one Translate makes.
	s.checkTree()

	return true
}

// optimizeLoopLimit is how many times a fixpoint loop may run its pass list
// before the compiler gives up on reaching a fixpoint.  Three loops share it:
// Optimize's two, and resolveUsedRound's (optimize-used.go), which C63 did not
// know about.
//
// The headroom is large but the limit is NOT unreachable.  Measured: over the
// whole ./script suite (13457 compiles) the deepest script takes 8 iterations of
// the first loop and 4 of the second; over the 984 files of the
// src.lsl corpus, 6 and 2.  A script that reverses the declaration
// order of a chain of constant-folding globals -- which eLSL supports and
// README.md documents -- used to need one iteration per link and reach the
// limit at 48 links (C64), and its LIST form at 48 too (C79).  Both converge in
// three now, so no known input reaches the limit; see loopDidNotConverge, and
// loopLimit for how the arm is still tested.
const optimizeLoopLimit = 50

// loopLimit is how many iterations THIS compile allows a fixpoint loop, which
// is optimizeLoopLimit unless a test lowered it (LSLParse.loopLimit).
//
// The seam is there because the give-up arm outlived both of the scripts that
// used to drive it: each was a real defect, each was fixed, and each fix left
// the arm covered by nothing until the next one noticed.  Coverage of a
// permanent arm should not depend on a defect staying unfixed, and a lowered
// limit drives the same code with the same script -- the loop still runs, still
// fails to reach a fixpoint within its budget, and still reports.
func (s *Script) loopLimit() int {
	if s.lexer != nil && s.lexer.loopLimit > 0 {
		return s.lexer.loopLimit
	}
	return optimizeLoopLimit
}

// loopDidNotConverge refuses the compile when a fixpoint loop hits
// optimizeLoopLimit.  It does not return.
//
// `loop` names the loop for the reader, and is a STRING rather than the number
// C63 asked for because the third caller is not numbered: "1", "2" and "the
// $used resolution round" all have to read naturally in the same sentence.
//
// # Why a diagnostic and not a panic
//
// This used to be panic("looping"), which named neither the loop nor the script
// and left the reader a Go stack trace -- preceded, since T6, by hintVerifyTree's
// advice to re-run with -P verify-tree, which is about a CORRUPTED TREE and has
// nothing to say about non-convergence.  So the loudest thing the compiler said
// about it pointed the wrong way.
//
// # Why FATAL and not a warning that stops optimizing
//
// The tempting alternative -- stop iterating, emit what the tree currently holds
// -- is unsafe, and it is unsafe for a specific reason rather than a general
// nervousness.  Some of what the loop does is not optimization at all but
// REQUIRED LOWERING: Rewrite's fixNotPrefix and fixBoolBinop turn eLSL's `!` and
// `&&`/`||` on non-integer operands into forms SL will accept, and the
// llChar(0) refusal is the same shape.  Optimize's no-optimize branch calls
// LowerNotPrefixes, LowerBoolBinops and LowerCharZero by hand for exactly that
// reason, and the comments there record what leaking one costs: SL rejects the
// upload with "Type mismatch" (C12, C17, C19).  A pass can create work for
// another one -- inlining substitutes a constant into a callee's llChar(n) --
// so `s.changed` still being true at the limit means a required lowering may
// still be outstanding.  Emitting then is the silent-wrong-output failure this
// compiler ranks worst.
//
// Refusing is not free either: the input that reaches the limit today is legal,
// so this refuses a script elslc ought to compile.  That is the lesser evil only
// because the message names a remedy that WORKS -- --noopt compiles the same
// script, correctly, by skipping the loop entirely -- and because the behaviour
// it replaces was a crash, which refuses the script too and says nothing.
func (s *Script) loopDidNotConverge(loop string) {
	// Naming the SCRIPT is half the point of the change, and s.yy cannot do it:
	// the Script node's position is in the built-in "$test functions$" preamble
	// rather than in the user's file -- checked, on all 865 corpus compiles that
	// got this far.  lex.basePath is the main file.  There is no source LINE to
	// blame, because the claim is about the whole compile and not about one
	// statement, so the position stays 0:0; Error.String prints "path:0:0",
	// which is the standard prefix every consumer already knows how to read, so
	// the message body does not repeat the path.
	yy := s.yy
	yy.file, yy.line, yy.column = s.lexer.basePath, 0, 0
	yy.Errorf(E7044, "internal error: optimizer loop %s did not converge on this "+
		"script after %d iterations (loop 1 has run %d pass(es), loop 2 %d).  "+
		"This is a compiler bug, not an error in the script: compiling with "+
		"--noopt (or `#pragma no-optimize`) skips the optimizer and produces a "+
		"correct, unoptimized script.  Please report this one",
		loop, s.loopLimit(), s.lexer.passes1, s.lexer.passes2)
	panic(bail)
}

func (s *Script) Optimize() {
	defer s.TraceIn()()
	defer s.guardBail()()
	defer func() {
		switch r := recover(); r {
		case bail:
		case nil:
		default:
			s.rethrow(r)
		}
	}()

	// There used to be an `if false` block here that dumped the script before
	// and after this function and then listed the elides.  Every part of it is
	// a supported pragma now -- print-tree-pre and print-tree-post for the two
	// dumps (and --noopt for the un-optimized source form), show-elides for the
	// list -- so it was seven statements no build could reach.

	// First: hide every `${ }$` block from the passes below (optimize-sealed.go),
	// after sealing each method that uses the value of an `integer *= float`
	// (intmulfloat.go), which the passes must leave as written.
	s.sealIntMulFloatBodies()
	s.SealBlocks()

	s.CheckReturnTypes()

	// Initial pass at removing unreachable code.
	s.WalkStates(nil)

	// Now loop over optmization steps until we no longer are changing
	// anything.  The unified Rewrite pass replaces what used to be
	// separate FixNot, FixBool, OptimizeMath, OptimizeConstSlice, and
	// OptimizeCalls walks: 5 tree traversals folded into 1.
	cnt := 0
	s.changed = true
	for s.changed {
		s.lexer.passes1++
		cnt++
		if cnt > s.loopLimit() {
			s.loopDidNotConverge("1")
		}
		s.changed = false
		// Turn self-tail-calls into loops, first thing, so the resulting
		// parameter reassignments and any now-dead code are cleaned up by the
		// passes below.  IN the loop and not ahead of it because the passes
		// below CREATE tail positions -- by eliding a tail return, folding a
		// write chain, or flattening a block -- and a self-call that was not
		// yet in tail position when this ran once was never reconsidered.  The
		// compiler's own output proved it: compiling elslc's output turned the
		// missed call into the jump the first compile did not (C49).
		s.TailRecursion()
		s.Optimize1()
		s.FlattenBlocks()
		s.JumpToReturn()
		s.ElideTailReturns()
		s.ElideDeadLabels()
		s.UnwrapTerminatingElse()
		s.JumpToElse()
		s.Rewrite()
		s.CheckUndefined()
		s.CheckSideEfects()
		s.CSENullaryBuiltins()
		s.ExpandPureAndIf()
		s.FoldStructInit()
		s.FoldWriteChains()
		s.FoldGlobalWriteChains()
		s.CheckVars()
		if s.lexer.pragmas["auto-inline"] {
			s.AutoInline() // experimental: inline functions called exactly once
		}
		s.checkTree() // coarse invariant check; see checkTree
	}
	s.HoistNonConstGlobalInits()
	s.CheckInit()
	s.changed = true
	// We need a second round of optimizations after we have
	// handled all the init functions.
	cnt = 0
	for s.changed {
		s.lexer.passes2++
		cnt++
		if cnt > s.loopLimit() {
			s.loopDidNotConverge("2")
		}

		s.changed = false
		// Here for the same reason as in loop 1, though no input reaches it
		// today: loop 2's pass list is a strict subset of loop 1's plus
		// ElideUnusedAssignments, and the only new work between the loops is
		// HoistNonConstGlobalInits/CheckInit, which touch globals and
		// state_entry -- neither of which TailRecursion visits.  That makes it
		// insurance against a future pass being added here, not a fix; adding it
		// left all 154 compilable corpus outputs byte-identical, including the
		// 18 that do get a tail-recursion rewrite (S20).
		s.TailRecursion()
		s.Optimize1()
		s.FlattenBlocks()
		s.ElideTailReturns()
		s.ElideDeadLabels()
		s.UnwrapTerminatingElse()
		s.JumpToElse()
		s.Rewrite()
		s.FoldStructInit()
		s.CSEPureCalls()
		// $init blocks are spliced into state_entry above, AFTER the first
		// optimization loop; without these passes here that injected code never
		// gets flattened, write-chain folded, or dead-variable elided, so an
		// init like `{ integer a; cnt += a; ... }` (a is the uninitialized 0)
		// shipped verbatim -- a second compile of the output then deleted it.
		// All three already run in the first loop and are idempotent.
		s.FoldWriteChains()
		s.CheckVars()
		if s.lexer.pragmas["elide-assignments"] {
			s.ElideUnusedAssignments()
		}
		s.checkTree() // coarse invariant check; see checkTree
	}
	s.WalkStates(nil)
	// Resolve $used weak references (optimize-used.go): compute the
	// least-fixpoint liveness (guarded branches count only once their
	// guard's function is live elsewhere), substitute TRUE/FALSE, then fold
	// the guards and sweep the code they were keeping alive.
	if s.ResolveUsed() {
		s.resolveUsedRound()
		s.WalkStates(nil)
	}
	// $error and $warn are reachability assertions: fire them only after
	// every elision pass -- including $used resolution -- has finished, so
	// a directive inside an unused guarded feature stays silent.
	s.CheckErrors()
	s.CheckWarns()
	// CheckWarns leaves `if (g) { }` where a braceless $warn was the body; the
	// elision fixpoints have already finished, so clean that up here.
	s.ElideEmptyWarnBranches()
	s.CheckVars()
	s.ElideDeadInits()
	if s.changed {
		s.changed = false
		s.CheckVars()
	}
	// After ElideDeadInits, which merges a following store back into the
	// declaration: that is what turns `string __v; __v = expr;` into the
	// single-write shape SubstituteSingleUseTemps looks for, so running it
	// first is what lets an inlined temp inside a nested block be substituted
	// at all rather than only merged (S23 feeding S24).  It counts its own
	// Read/Write, so it does not depend on the CheckVars above having run.
	s.SubstituteSingleUseTemps()
	if s.changed {
		s.changed = false
		s.CheckVars()
	}
	s.HoistConstants()
	s.RewriteListAppends()
	s.RewriteListLiterals()
	s.ReorderForSpills()
	s.CheckGlobalConstants()
	s.CheckReturns()
	s.Simplify()
	// Simplify only now lowered loop break labels (While/For/Do .Label fields)
	// into real Label nodes, so a `jump <tail label>` from a $break at a
	// function/event tail was invisible to the JumpToReturn runs in the optimize
	// loops above.  Convert them here -- a jump to a tail label is a plain
	// `return` for a void body -- then elide any tail return that leaves behind.
	// A second compile of the output already does exactly this; doing it now
	// closes that size gap.
	//
	// TailRecursion deliberately does NOT join these two, even though eliding a
	// tail return is one of the ways a tail position appears and that is exactly
	// the argument for the other three sites (C49, S20).  It is unsafe HERE, and
	// for a reason that has nothing to do with tail recursion: ElideDeadInits has
	// already run, and it opts out of a body by asking hasJump() first.  It has
	// therefore already dropped inits on the strength of there being no backward
	// edge -- a decision a jump to the top of the body would invalidate, silently
	// and in the direction of a wrong answer rather than a big one.  The pass has
	// to stay upstream of it, which every other site is.
	//
	// MergeVars and ReorderDecls ask hasJump() too and used to be named here
	// alongside ElideDeadInits, but both now run BELOW this point (see their call
	// site), so neither is part of the argument any more: a jump introduced here
	// would be visible to them, and they would decline the body rather than merge
	// slots or reorder declarations on a stale assumption.  ElideDeadInits alone
	// is what still keeps TailRecursion out.
	s.JumpToReturn()
	s.ElideTailReturns()
	// ElideDeadLabels also runs inside the optimize loops above (reaping labels
	// freed by Optimize1's jump removal), but this final run is still needed:
	// Simplify lowers loop break labels (For/While/Do .Label fields) into real
	// Label nodes, so only now is a break label -- e.g. one whose jump was swept
	// as unreachable, or one JumpToReturn just emptied -- a Label node visible to
	// the dead-label scan.
	s.ElideDeadLabels()
	s.UnwrapTerminatingElse()
	s.UnusedParams()
	// Must follow every elision pass: this deliberately adds UNREACHABLE
	// returns that satisfy SL's syntactic all-paths-return check, and an
	// earlier run would just have them swept back out.
	s.TerminateFallThroughFunctions()
	// The last three transforms, immediately above ShrinkNames and its re-parse
	// guard.  MergeVars used to sit thirteen passes further up, with ReorderDecls
	// right behind it; both moved down here together, and the three lines are one
	// unit -- see below for why none of them can be separated from the others.
	//
	// WHY LAST.  MergeVars gives two locals one slot, so what it may do depends on
	// which locals still exist and where they are declared, and passes between the
	// old site and this one change both: CheckVars elides a local outright,
	// UnusedParams removes a parameter (phase 2 reuses parameter slots, and a
	// parameter that is gone is a better answer than a parameter reused), Simplify
	// and JumpToReturn between them remove the jumps that make MergeVars decline a
	// body at all.  This is the only position from which it sees the program that
	// is actually emitted -- and the only one from which the guard below re-parses
	// its work, which matters because merging is a RENAMING (references move onto
	// a shared __ZZ* slot) and renaming is what can widen a name's scope.
	//
	// WHY ReorderDecls COMES WITH IT.  ReorderDecls promotes the most-used
	// declarations into the four fast slots, and MergeVars is a pass that CREATES
	// declarations (the __ZZ* slots, prepended at the body top) and redirects
	// references onto them.  Run in the other order the slot lands in position 1
	// whatever its frequency, and the frequencies ReorderDecls sorts by are the
	// pre-merge ones.  Measured: moving MergeVars alone left the corpus 309 bytes
	// bigger under `-P merge-vars,reorder-decls` (63 files differing, +19 on each
	// of the fifteen HUD receivers) and broke test-reorder-decls'
	// merge-then-reorder-result-first; moving the pair is byte-for-byte identical
	// to the old order on every one of the 341 compiling corpus entries.
	//
	// WHY CountVars AND NOT CheckVars.  ReorderDecls sorts on Source.Read+Write
	// and a fresh __ZZ* slot starts at 0/0, so something has to recount in
	// between; the old site used the conditional CheckVars just below MergeVars
	// for that.  CheckVars cannot be that something HERE, because it is not a
	// check: it propagates a write-once constant variable to its read sites and
	// elides the declaration, which is exactly what HoistConstants (above) exists
	// to undo -- HoistConstants CREATES a write-once constant global so that N
	// read sites can share it.  Measured, not argued: with a CheckVars in this
	// position all three test-hoist-constants cases lose their `_K_*` global and
	// go back to the literal.  CountVars re-establishes the counts and nothing
	// else, which is all the old follow-up was needed for.
	s.MergeVars()
	if s.changed {
		s.changed = false
		s.CountVars()
	}
	s.ReorderDecls()
	// Before verifyGenerated, not beside CheckStates at the end.  A state every
	// one of whose handlers elided is exactly the miscompile the re-parse guard
	// catches, and when that guard is on it reports first, bails, and the tail
	// checks never run -- so the author would get "internal error: generated
	// code failed to re-parse" instead of a message naming the state and the
	// handler to un-mark.  Nothing between here and the emitter can empty a
	// handler or fill one, so this tree answers the question as well as the
	// final one does.  See CheckEmptyStates.
	s.CheckEmptyStates()
	// Spelling only, and last among the rewrites so that no pass above sees
	// the zero-value literals it adds; before verifyGenerated so the guard
	// checks what it produced.
	s.CanonicalZeroInits()
	// The last transform is done: put the `${ }$` blocks back and check that
	// the barrier held, ahead of the re-parse guard (which must check the real
	// program) and ShrinkNames (which renames inside the blocks too).
	s.UnsealBlocks()
	s.checkIntMulFloatSealed()
	// Check the program the passes above produced BEFORE any renaming: with
	// #pragma shrink-names the identifiers are all about to be renamed apart,
	// which hides every scope collision an over-eager transform can create.
	// No-op unless the verify-output pragma is set; see verifyGenerated.
	s.verifyGenerated()
	s.CheckDeprecated()
	s.ShrinkNames()
	// Last, on the final tree: shield any state change SL would refuse in the
	// position it ended up in, then check what is actually about to be emitted
	// (see ShieldStateChanges and CheckStates).
	s.ShieldStateChanges()
	s.CheckStates()
	s.CheckStateAfterCall()
	reparent(s)
	// The fourth coarse check, and the last thing that happens to the tree: the
	// tail passes above run with no loop check between them and the emitted
	// output, so this is the only one that sees the program that will actually
	// be printed.  After reparent rather than before it, so that what is checked
	// is the final tree and not a tree one step short of it.  See checkTree.
	s.checkTree()
}
