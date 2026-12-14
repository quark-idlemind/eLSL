package script

import (
	"bytes"
	"strings"
	"testing"
)

// bailOnFailure is deferred at 50 call sites and is the compiler's only route
// out of a pass that has reported a fatal diagnostic.  Before the T6 fix it did
// not recover(), so a genuine panic -- a nil dereference in a pass, say --
// unwound INTO it, and `if s.yy.lex.fatal { panic(bail) }` then ran while that
// panic was still in flight.  Go's rule is that the newer panic supersedes the
// older one: recover() returns the MOST RECENT value.  So Translate's recover
// (optimize.go:33) saw bail rather than the nil deref, matched `case bail`, and
// returned okay = false.  A compiler crash became an ordinary "compilation
// failed", exit 1, no trace -- and the `default: panic(r)` re-emit arm that was
// written precisely for this never fired, because the value it inspects had
// already been replaced.
//
// The recover-and-re-emit idiom at the two recover sites is correct and was
// never the bug.  The fix is in the deferred function: recover first, re-raise
// anything that is not bail, and only then do the bail check.
//
// The cases below pin all three outcomes of that function, because a fix that
// re-raises everything -- including bail -- would also "pass" a test that only
// checked the first one, and would break every pass in the compiler.
//
// bailOnFailure is unexported, so this is an internal test, matching
// checkyy_test.go and the other *_test.go files in package script.
//
// Coverage does not distinguish any of this, and it is worth saying why: the
// new `panic(r)` arm already reads as COVERED without these cases.  Passes
// nest, so bail raised by an inner pass unwinds through an outer pass's
// bailOnFailure, which recovers it and re-raises it -- three times in TestBasic
// alone, always with r == bail.  The arm therefore executes on the very value
// for which the arm is a no-op.  What is untested is the arm's whole reason to
// exist, a value that is NOT bail, and only mutation shows that.

// withVerifyTree turns the fine-grained per-pass CheckYY on and returns the
// function that puts the previous setting back.  It restores what it FOUND
// rather than assuming false, so a caller that nests it -- or a future TestMain
// that turns it on globally -- does not leave the flag wrong for whatever runs
// next in the same binary.
func withVerifyTree(t *testing.T) func() {
	t.Helper()
	was := forceVerifyTree
	forceVerifyTree = true
	return func() { forceVerifyTree = was }
}

// withoutVerifyTree is the inverse, for a case that measures or asserts the
// DEFAULT -- the coarse placement a user's compile gets.  TestMain forces the
// per-pass check on for the whole suite (see its verify-tree flag), so such a
// case has to turn it off for itself, exactly as withoutVerifyOutput does for
// the emitted-code guard.
func withoutVerifyTree(t *testing.T) func() {
	t.Helper()
	was := forceVerifyTree
	forceVerifyTree = false
	return func() { forceVerifyTree = was }
}

// bailProbe is a panic value of the test's own, distinguishable from bail by
// identity.  A pass cannot be made to nil-dereference on demand without editing
// compiler source, so the probe raises this instead; bailOnFailure treats every
// non-bail value alike, so the distinction does not matter to what is tested.
type bailProbe struct{ id int }

// bailFixture returns a freshly parsed, valid script.  It is a real *Script
// with a real lexer, so s.yy.lex.fatal is the same flag the compiler sets, and
// the tree satisfies CheckYY -- which matters for the fatal=false case, where
// bailOnFailure walks it.  (checkyy_test.go asserts that property directly.)
func bailFixture(t *testing.T) *Script {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "bail.lsl", []byte(`default { state_entry() { llOwnerSay("a"); } }`))
	if r.Script == nil || r.Fatal {
		t.Fatalf("fixture parse failed: %v", r.Errors)
	}
	s := r.Script
	s.yy.lex.fatal = false
	s.yy.lex.errors = nil
	return s
}

// bailPass is a stand-in for any of the 50 passes: it defers the real
// bailOnFailure and optionally panics, exactly as a pass with a latent bug
// would.  Nothing here reimplements bailOnFailure -- it is called, not copied.
func bailPass(s *Script, raise any) {
	defer s.bailOnFailure()
	if raise != nil {
		panic(raise)
	}
}

// runBailPass plays the part of Translate: it calls a pass and reports what
// reaches its own recover().  nil means the pass returned normally.
//
// Playing that part now means saying so.  bailOnFailure raises `unrecovered`
// rather than bail when nothing on the stack has promised a recover (T19), and
// guardBail is the promise; a stand-in for Translate that omitted it would be
// testing the violation path while claiming to test the ordinary one.
func runBailPass(s *Script, raise any) (got any) {
	defer func() { got = recover() }()
	defer s.guardBail()()
	bailPass(s, raise)
	return nil
}

// runBailPassUnguarded is the same call WITHOUT that promise: an external
// consumer calling a pass on the *Script Parse handed back, which is the shape
// the contract at optimize.go was always about and the shape nothing checked.
func runBailPassUnguarded(s *Script, raise any) (got any) {
	defer func() { got = recover() }()
	bailPass(s, raise)
	return nil
}

// TestBailOnFailureReRaisesGenuinePanic is the T6 regression: a non-bail panic
// unwinding through bailOnFailure while fatal is set must come back out as
// itself.  Before the fix it came back out as bail.
func TestBailOnFailureReRaisesGenuinePanic(t *testing.T) {
	s := bailFixture(t)
	s.yy.lex.fatal = true

	want := bailProbe{id: 1}
	got := runBailPass(s, want)

	if got == any(bail) {
		t.Fatalf("a genuine panic was replaced by bail: the caller's recover() " +
			"cannot tell a compiler crash from a reported error")
	}
	if got != any(want) {
		t.Fatalf("recover() = %#v, want the panic that was raised, %#v", got, want)
	}
}

// TestBailOnFailureSkipsCheckYYWhileUnwinding is the second hazard in T6, and
// the case that shows the masking is not confined to already-fatal input.  With
// fatal NOT yet set, the pre-fix bailOnFailure ran CheckYY -- a full-tree walk
// -- over a tree a panicking pass had left half-rewritten.  If CheckYY reported
// anything, that SET fatal, and the panic was then replaced by bail on a script
// whose only defect was the crash itself.
//
// The tree is broken the way checkyy_test.go breaks it: one node with a zero
// yySymType, which CheckYY reports as E7005 + E7006 and which Errorf turns into
// fatal = true.  After the fix CheckYY must not run at all, so the panic
// survives and the error list stays empty.
func TestBailOnFailureSkipsCheckYYWhileUnwinding(t *testing.T) {
	// The per-pass CheckYY is opt-in now (see verifyTreeEnabled), and without
	// it this case asserts nothing: the check it is about would not run whether
	// the fix were present or not.  Turning it on is what keeps the T6
	// regression live.
	defer withVerifyTree(t)()

	s := bailFixture(t)

	// A node with no lexer and no scope, reachable from the event body.
	body := s.States.States[0].Events.Events[0].Body
	body.Statements = append(body.Statements,
		&AStatement{yy: body.yy, Node: &IntConstant{Val: 1}})

	want := bailProbe{id: 2}
	got := runBailPass(s, want)

	if got != any(want) {
		t.Fatalf("recover() = %#v, want the panic that was raised, %#v", got, want)
	}
	if len(s.yy.lex.errors) != 0 {
		t.Fatalf("CheckYY walked the tree during unwinding and reported %v; a "+
			"pass that panicked mid-rewrite must not be diagnosed as a bad tree",
			s.yy.lex.errors)
	}
	if s.yy.lex.fatal {
		t.Fatalf("fatal was set while a panic was unwinding")
	}
}

// TestBailOnFailureStillBailsWhenFatal pins the function's actual job.  With
// fatal set and no panic in flight it must panic(bail) -- that is how every
// pass in the compiler stops after a reported error.  Without this case, a
// "fix" that re-raised nothing, or that returned early, would go unnoticed
// here and break the whole pipeline.
func TestBailOnFailureStillBailsWhenFatal(t *testing.T) {
	s := bailFixture(t)
	s.yy.lex.fatal = true

	got := runBailPass(s, nil)

	if got != any(bail) {
		t.Fatalf("recover() = %#v, want bail (%#v)", got, bail)
	}
}

// TestBailOnFailureRefusesAnUnguardedCaller is the other half of the case above,
// and the one the contract at optimize.go names: "functions calling
// bailOnFailure must be called from Optimize".  Called from anywhere else,
// panic(bail) escapes as an UNEXPORTED sentinel to a caller that cannot name it,
// match it or report it -- so what escapes now is an error that says what the
// caller did wrong, and names the pass that raised it.
func TestBailOnFailureRefusesAnUnguardedCaller(t *testing.T) {
	s := bailFixture(t)
	s.yy.lex.fatal = true

	got := runBailPassUnguarded(s, nil)

	if got == any(bail) {
		t.Fatal("an unguarded caller got the bail sentinel, which it has no way " +
			"to interpret; the contract is unenforced again")
	}
	err, ok := got.(unrecovered)
	if !ok {
		t.Fatalf("recover() = %#v, want an unrecovered", got)
	}
	if !strings.Contains(err.Error(), "bailPass") {
		t.Errorf("the report does not name the pass that raised it: %q", err.Error())
	}
}

// TestBailOnFailureReturnsWhenClean pins the ordinary path: no fatal error and
// no panic, so bailOnFailure runs CheckYY over a healthy tree, finds nothing,
// and returns.  The fixture is a real parsed script, so it genuinely satisfies
// CheckYY rather than being arranged to skip it -- the assertions below check
// that the walk stayed silent and left fatal clear.
func TestBailOnFailureReturnsWhenClean(t *testing.T) {
	// Same reason as above: with the per-pass check off by default, "ran
	// CheckYY and found nothing" and "did not run CheckYY" are the same green.
	defer withVerifyTree(t)()

	s := bailFixture(t)

	got := runBailPass(s, nil)

	if got != nil {
		t.Fatalf("recover() = %#v, want nil: a clean pass must return normally", got)
	}
	if s.yy.lex.fatal || len(s.yy.lex.errors) != 0 {
		t.Fatalf("CheckYY reported on a clean tree: fatal=%v errors=%v",
			s.yy.lex.fatal, s.yy.lex.errors)
	}
}
