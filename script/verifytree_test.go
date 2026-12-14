package script

import (
	"bytes"
	"strings"
	"testing"
)

// The two behaviours of the CheckYY invariant check, both of which are now
// intended -- see Script.checkTree and verifyTreeEnabled.
//
// DEFAULT (coarse).  CheckYY runs at the end of Translate, at the end of each
// optimize-loop iteration, and once more at the very end of Optimize, on the
// tree that is about to be emitted.  A tree corrupted by a pass is usually
// dereferenced by the NEXT pass before the loop's own check is reached, so what
// the reader gets is a Go panic.  That is the accepted cost of not walking the
// whole program after every one of forty passes.
//
// #pragma verify-tree (fine).  The check goes back after every pass, and
// because bailOnFailure is deferred BY the pass, it can name it: E7005/E7006
// "... after (*Script).Rewrite".
//
// Both cases below drive the SAME broken tree through the SAME entry point and
// differ only in the flag, which is what makes them a comparison rather than
// two anecdotes.

// verifyTreeFixture parses a valid script and then splices in one node with a
// zero yySymType -- no lexer, no scope -- reachable from the event body.  This
// is the shape checkyy_test.go, bail_test.go and defaultreentry_test.go all use
// to stand in for a pass that built a node out of nothing, which is the defect
// CheckYY exists to find.
//
// The AStatement wrapper carries a real yy of its own, so exactly one node is
// bad and the diagnostics below are exact.
func verifyTreeFixture(t *testing.T) (*Script, *bytes.Buffer) {
	t.Helper()
	out := &bytes.Buffer{}
	r := New(nil).Parse(out, "verifytree.lsl", []byte(
		`integer n;
default {
    state_entry() {
        integer i;
        for (i = 0; i < 4; ++i) { n += i; }
        llOwnerSay("n=" + (string)n);
    }
}
`))
	if r.Script == nil || r.Fatal {
		t.Fatalf("fixture parse failed: %v", r.Errors)
	}
	s := r.Script
	body := s.States.States[0].Events.Events[0].Body
	// Parented as a correct pass would leave them, so that the only defect
	// is the missing lexer and scope (E7005/E7006) and not a stale parent
	// (E7045) as well.
	st := &AStatement{yy: body.yy, Node: &IntConstant{Val: 1}}
	st.SetParent(body)
	st.Node.SetParent(st)
	body.Statements = append(body.Statements, st)
	s.yy.lex.fatal = false
	s.yy.lex.errors = nil
	// The returned buffer is where the compiler writes; emptied so that what a
	// case reads from it belongs to the run it is about to make.
	out.Reset()
	return s, out
}

// TestVerifyTreeFineModeNamesThePass is the proof that the opt-in mode still
// does the job the default gives up: a diagnostic, at the pass that produced
// the bad node, instead of a crash somewhere downstream.
func TestVerifyTreeFineModeNamesThePass(t *testing.T) {
	defer withVerifyTree(t)()

	s, _ := verifyTreeFixture(t)
	s.Optimize() // recovers its own bail, like any reported fatal error

	if !s.yy.lex.fatal {
		t.Fatal("a tree with a positionless node compiled without a fatal error; " +
			"the per-pass check did not run")
	}
	var lex, scope *Error
	for i := range s.yy.lex.errors {
		e := &s.yy.lex.errors[i]
		switch e.Code {
		case E7005:
			if lex == nil {
				lex = e
			}
		case E7006:
			if scope == nil {
				scope = e
			}
		}
	}
	if lex == nil || scope == nil {
		t.Fatalf("want an E7005 and an E7006, got %v", s.yy.lex.errors)
	}
	for _, e := range []*Error{lex, scope} {
		if !strings.Contains(e.Message, "*script.IntConstant") {
			t.Errorf("E%d %q does not name the offending node type", e.Code, e.Message)
		}
		// The attribution is the reason to turn this mode on.  It must name a
		// pass -- a method on *Script -- and not the check's own machinery.
		i := strings.Index(e.Message, " after ")
		if i < 0 {
			t.Errorf("E%d %q does not say which pass left the tree that way; without "+
				"that the fine-grained mode is only telling you what the coarse check "+
				"would have said later", e.Code, e.Message)
			continue
		}
		pass := e.Message[i+len(" after "):]
		if !strings.HasPrefix(pass, "(*Script).") {
			t.Errorf("E%d blames %q, which is not a compiler pass", e.Code, pass)
		}
		for _, bad := range []string{"checkYYAfterPass", "bailOnFailure", "CheckYY"} {
			if strings.Contains(pass, bad) {
				t.Errorf("E%d blames %q -- the frame skip is counting the check's own "+
					"machinery, so every report will name the same function", e.Code, pass)
			}
		}
	}
	t.Logf("fine mode: %v", s.yy.lex.errors)
}

// TestVerifyTreeDefaultLosesTheDiagnostic pins the ACCEPTED COST of the coarse
// placement, on the same tree.  This is not a wish: it is what the default now
// does, and pinning it is what stops someone "fixing" the panic by quietly
// putting the per-pass walk back and taking the 9% with it.
//
// The assertion is deliberately about the SHAPE of the outcome -- something
// escapes Optimize that is neither a clean return nor a reported diagnostic --
// rather than about which pass happens to fault first, which is an accident of
// pass order and would make this case a maintenance tax.
func TestVerifyTreeDefaultLosesTheDiagnostic(t *testing.T) {
	defer withoutVerifyTree(t)() // this case measures the default

	s, out := verifyTreeFixture(t)

	var got any
	func() {
		defer func() { got = recover() }()
		s.Optimize()
	}()

	if got == nil && !s.yy.lex.fatal {
		t.Fatal("a positionless node passed the default pipeline entirely unnoticed: " +
			"neither a panic nor a diagnostic.  The coarse check is meant to still " +
			"DETECT this -- only the attribution is given up.")
	}
	if got == any(bail) {
		t.Fatal("bail escaped Optimize; its own recover should have absorbed it")
	}
	if got != nil {
		t.Logf("default mode: panic %v (no E7005/E7006 -- this is the cost)", got)
		// The crash must SAY how to get the diagnostic back.  This is the
		// whole reason the coarse default is tolerable, and it is the part
		// that silently stops working if someone drops hintVerifyTree from
		// the recover arm: the tests below call the hint directly and would
		// not notice.
		if !strings.Contains(out.String(), "verify-tree") {
			t.Errorf("the compiler panicked and printed %q: nothing tells the reader "+
				"that -P verify-tree would name the pass, so the setting that pays "+
				"for this trade is one nobody will find", out.String())
		}
		for _, e := range s.yy.lex.errors {
			if e.Code == E7005 || e.Code == E7006 {
				t.Errorf("the default reported E%d as well as panicking; if the coarse "+
					"check does get there first, the fine mode's advertised advantage "+
					"is only the pass name and this comparison is misdescribed", e.Code)
			}
		}
		return
	}
	// The other possible outcome: the coarse check got there first.  That is a
	// better result than the panic, not a failure -- but it must then be the
	// coarse check that spoke, with no pass attribution.
	for _, e := range s.yy.lex.errors {
		if (e.Code == E7005 || e.Code == E7006) && strings.Contains(e.Message, " after ") {
			t.Errorf("E%d carries a pass attribution with the fine mode OFF: %q",
				e.Code, e.Message)
		}
	}
	t.Logf("default mode: coarse check reported %v", s.yy.lex.errors)
}

// TestVerifyTreePragmaReachesTheCheck closes the loop from the user's side: the
// switch the panic hint tells them to use has to be the switch that turns the
// check on.  A process-wide test hook that works while the documented pragma
// does not would be worse than no switch at all.
func TestVerifyTreePragmaReachesTheCheck(t *testing.T) {
	defer withoutVerifyTree(t)() // "default" means a user's default
	for _, c := range []struct {
		name    string
		pragmas []string
		want    bool
	}{
		{"default", nil, false},
		{"pragma", []string{"verify-tree"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := New(nil)
			p.Pragmas = c.pragmas
			var out bytes.Buffer
			r := p.Parse(&out, "pragma.lsl", []byte(
				`default { state_entry() { llOwnerSay("a"); } }`))
			if r.Fatal || r.Script == nil {
				t.Fatalf("compile failed: %v", r.Errors)
			}
			if got := r.Script.yy.lex.verifyTreeEnabled(); got != c.want {
				t.Fatalf("verifyTreeEnabled() = %v, want %v", got, c.want)
			}
			// And it costs what it is supposed to cost.  The per-pass check is
			// one whole-tree walk after each of some forty passes, so turning it
			// on has to move the count a long way; a pragma that is read,
			// recorded and never acted on would satisfy the verifyTreeEnabled
			// assertion above and nothing else.  Half as many walks again is
			// well under what it really costs (1.7x on this script) and well
			// above anything a stray extra walk could produce.
			if plain := plainWalkCount(t); c.want && 2*r.WalkCount < 3*plain {
				t.Errorf("#pragma verify-tree cost %d walks against %d without it; the "+
					"pragma is not putting the per-pass check back", r.WalkCount, plain)
			}
		})
	}
}

// TestCheckYYRunsAtTheCoarsePoints is the other half, and the one nothing else
// would notice: that the DEFAULT still checks the tree.  Deleting the
// s.checkTree() calls from Translate, the two optimize loops and the tail of
// Optimize (TestCheckYYRunsOnTheTreeThatGetsEMITTED is about that last one)
// makes the
// compiler faster still and breaks no case file, because the invariant they
// check is one no pass currently violates.  The instrument that can see it is
// the walk census -- CheckYY charges its own walk -- so this asserts the shape
// of the count rather than a magic number:
//
//	more than nothing         the coarse checks are wired in at all
//	well short of per-pass    they are COARSE, i.e. the 9% is really saved
//
// The bounds are wide because the census counts every Script.Walk in the
// process, the verify-output guard's own re-parse included.
func TestCheckYYRunsAtTheCoarsePoints(t *testing.T) {
	defer withoutVerifyTree(t)() // this case measures the default
	w, r := censusCompile(t, "coarse.lsl", censusScript, nil)
	if r.Fatal {
		t.Fatalf("fixture did not compile: %v", r.Errors)
	}
	got := w.Count("(*Script).CheckYY")
	if got < 3 {
		t.Errorf("CheckYY ran %d times in a whole compile; the coarse checks in "+
			"Translate, the two optimize loops and the tail of Optimize are not being "+
			"reached, so nothing "+
			"verifies the tree at all by default", got)
	}
	// Per-pass would be forty-odd out of ~166 total; a fifth of the walks is
	// far above what the coarse points cost and far below that.
	if 5*got > w.Total() {
		t.Errorf("CheckYY is %d of %d whole-tree walks: that is the per-pass check, "+
			"not the coarse one, and the compile is paying for it", got, w.Total())
	}
	t.Logf("default: CheckYY %d of %d walks (Result.WalkCount %d)", got, w.Total(), r.WalkCount)

	// Translate's own coarse check, separately.  The bound above is met by the
	// two optimize loops alone, so without this a compile could translate a
	// program into a broken tree and hand it to the optimizer unchecked --
	// which is where CheckYY was most useful, since Translate is where nodes
	// get BUILT.  #pragma no-optimize is the isolating shape: neither loop runs.
	w, r = censusCompile(t, "coarse.lsl", censusScript, []string{"no-optimize"})
	if r.Fatal {
		t.Fatalf("no-optimize fixture did not compile: %v", r.Errors)
	}
	if n := w.Count("(*Script).CheckYY"); n < 1 {
		t.Errorf("CheckYY ran %d times in a #pragma no-optimize compile; Translate is "+
			"not checking the tree it produced", n)
	} else {
		t.Logf("no-optimize: CheckYY %d of %d walks", n, w.Total())
	}

	// And with the pragma it IS per-pass, on the same script.  Without this the
	// bound above is satisfied by a CheckYY that no longer works.
	func() {
		defer withVerifyTree(t)()
		w, _ := censusCompile(t, "coarse.lsl", censusScript, nil)
		fine := w.Count("(*Script).CheckYY")
		if fine <= 3*got {
			t.Errorf("#pragma verify-tree ran CheckYY %d times against %d at the coarse "+
				"points; the fine-grained mode is not per-pass", fine, got)
		}
		t.Logf("fine: CheckYY %d of %d walks", fine, w.Total())
	}()
}

// TestCheckYYRunsOnTheTreeThatGetsEMITTED is the fourth coarse point, and it is
// the one no other case here can see.  The tail of Optimize -- ResolveUsed,
// CheckErrors, MergeVars, ElideDeadInits, ReorderDecls, HoistConstants,
// Simplify, UnusedParams, TerminateFallThroughFunctions, ShrinkNames,
// ShieldStateChanges -- runs after the second fixpoint loop, so the loop checks
// above it verify a tree that eleven passes then rewrite.  Without a check after
// them the program that is actually PRINTED is the one part of the compile the
// invariant never sees.
//
// Two assertions, because the obvious one is not enough.  The COUNT (one per
// Translate, one per iteration of each loop, one at the end) is exact
// arithmetic, so it fails if the call is deleted and equally if a second one is
// added.  But a check placed before the tail passes produces the very same
// count, so the count alone cannot tell "at the end" from "just after the loop"
// -- which is the whole point of the change.  The ORDER settles that: the last
// CheckYY must come after the last reparent, and reparent is the final statement
// of Optimize.
//
// verify-output is turned off for the compile: its guard re-parses the emitted
// text into a second tree whose own Translate charges another CheckYY to the
// same process-wide census, and that would turn the exact count into an
// approximate one.  This is the same reason the baseline figures in
// Result.WalkCount are recorded with -verify-output=false.
func TestCheckYYRunsOnTheTreeThatGetsEMITTED(t *testing.T) {
	defer withoutVerifyTree(t)() // this case measures the default
	defer withoutVerifyOutput(t)()

	w, r := censusCompile(t, "final.lsl", censusScript, nil)
	if r.Fatal {
		t.Fatalf("fixture did not compile: %v", r.Errors)
	}
	if r.Passes1 < 1 || r.Passes2 < 1 {
		t.Fatalf("fixture ran %d and %d optimize-loop iterations; the arithmetic below "+
			"assumes both loops run", r.Passes1, r.Passes2)
	}
	// Translate + one per loop iteration + one at the end of Optimize.
	want := 1 + r.Passes1 + r.Passes2 + 1
	got := w.Count("(*Script).CheckYY")
	if got != want {
		t.Errorf("CheckYY ran %d times, want %d = 1 (Translate) + %d + %d (loop "+
			"iterations) + 1 (end of Optimize).  Either the final check is gone -- "+
			"and the eleven tail passes emit a tree nothing verified -- or there is "+
			"one more walk per compile than the coarse placement is supposed to cost",
			got, want, r.Passes1, r.Passes2)
	}

	last := w.LastIndexOf("(*Script).CheckYY")
	tail := w.LastIndexOf("reparent")
	if tail < 0 {
		t.Fatal("no reparent walk in the census; this case navigates by it")
	}
	if last < tail {
		t.Errorf("the last CheckYY is walk %d and the last reparent is walk %d: the "+
			"final check runs BEFORE the tail of Optimize finishes, so the tree it "+
			"verifies is not the tree that gets emitted", last, tail)
	}
}

// withoutVerifyOutput turns the emitted-code guard off for one test and returns
// the restore.  The suite forces it on process-wide (see forceVerify), which is
// right for everything that is about generated code and wrong for a case
// counting walks, because the guard compiles a second script.
func withoutVerifyOutput(t *testing.T) func() {
	t.Helper()
	was := forceVerify
	forceVerify = false
	return func() { forceVerify = was }
}

// TestCheckTreeStaysQuietOnAReportedError pins the guard at the top of
// checkTree.  A pass that has already reported a fatal diagnostic leaves a tree
// that may well be half-rewritten, and walking it would report the wreckage as
// a second, misleading defect -- the same hazard bail_test.go pins for the
// unwinding case.  checkTree must return without walking.
func TestCheckTreeStaysQuietOnAReportedError(t *testing.T) {
	s, _ := verifyTreeFixture(t) // deliberately broken: CheckYY would fire on it
	s.yy.lex.fatal = true

	prev := startWalkCensus()
	s.checkTree()
	w := stopWalkCensus(prev)

	if w.Total() != 0 {
		t.Errorf("checkTree walked the tree %d times with a fatal error already "+
			"reported; a compile that has failed must not be re-diagnosed against a "+
			"half-rewritten tree", w.Total())
	}
	if len(s.yy.lex.errors) != 0 {
		t.Errorf("checkTree reported %v after a fatal error", s.yy.lex.errors)
	}
}

// TestCheckTreeReportsAndBails is the coarse check doing its job, isolated from
// the question of whether a pass crashes first.
//
// The coarse placement gives up the pass NAME, not the detection, and this is
// where that claim is checked: given a broken tree and no fatal error, checkTree
// must report E7005/E7006 and then panic(bail), because the passes below it
// would otherwise go on transforming a program already known to be broken.
// Reporting without bailing would be a silent downgrade of the whole guard.
func TestCheckTreeReportsAndBails(t *testing.T) {
	s, _ := verifyTreeFixture(t)

	var got any
	func() {
		defer func() { got = recover() }()
		s.checkTree()
	}()

	if got != any(bail) {
		t.Fatalf("checkTree() recovered %#v, want bail: a tree that fails the "+
			"invariant must stop the compile, not merely be noted", got)
	}
	var codes []int
	for _, e := range s.yy.lex.errors {
		codes = append(codes, e.Code)
		if strings.Contains(e.Message, " after ") {
			t.Errorf("the coarse check attributed E%d to a pass (%q); only the "+
				"per-pass mode can know that, and claiming it here would be a lie",
				e.Code, e.Message)
		}
	}
	if len(codes) != 2 || codes[0] != E7005 || codes[1] != E7006 {
		t.Errorf("checkTree reported %v, want exactly E%d and E%d",
			s.yy.lex.errors, E7005, E7006)
	}
}

// TestHintVerifyTreeAdvertisesTheSwitchOnlyWhenItIsOff covers both arms of the
// panic-path hint.  A setting nobody can find is a setting nobody uses, so the
// crash has to say how to get the better diagnostic -- and having said it, it
// must not repeat itself at someone who has already taken the advice.
func TestHintVerifyTreeAdvertisesTheSwitchOnlyWhenItIsOff(t *testing.T) {
	for _, c := range []struct {
		name string
		fine bool
		want bool
	}{
		{"default", false, true},
		{"already-on", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			r := New(nil).Parse(&out, "hint.lsl", []byte(
				`default { state_entry() { llOwnerSay("a"); } }`))
			if r.Fatal || r.Script == nil {
				t.Fatalf("fixture did not compile: %v", r.Errors)
			}
			s := r.Script
			was := forceVerifyTree
			forceVerifyTree = c.fine
			defer func() { forceVerifyTree = was }()

			out.Reset()
			s.lexer.output = &out
			s.hintVerifyTree()

			if got := strings.Contains(out.String(), "verify-tree"); got != c.want {
				t.Errorf("hint printed %q; naming verify-tree = %v, want %v",
					out.String(), got, c.want)
			}
		})
	}
}

// plainWalkCount is the same compile with no pragmas, for the comparison above.
func plainWalkCount(t *testing.T) int {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "pragma.lsl", []byte(
		`default { state_entry() { llOwnerSay("a"); } }`))
	if r.Fatal {
		t.Fatalf("compile failed: %v", r.Errors)
	}
	return r.WalkCount
}
