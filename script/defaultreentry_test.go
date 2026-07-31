package script

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

// defaultReentry (optimize-check.go) answers one question -- does any state
// switch back to the default state -- and it answers it with the panic-as-
// early-exit idiom: the Walk callback panics with a private Found{} the moment
// it sees one, and a deferred function turns that into the named return.  The
// idiom is fine and is used elsewhere in this package.  Before the T14 fix the
// deferred function was
//
//	defer func() { _, found = recover().(Found) }()
//
// which recovers ANY panic and throws a non-Found value away through the failed
// type assertion.  A genuine nil dereference inside that Walk therefore became
// `found = false` and total silence.
//
// That is worse than T6, whose fix this one mirrors.  T6 turned a compiler crash
// into "compilation failed", exit 1 -- visible.  This turned a crash into a
// WRONG ANSWER: the caller (optimize-init.go:129) uses `found` to decide whether
// the __init_called guard is needed, so a crashed walk reads as "nothing returns
// to default", the guard is omitted, and a script is emitted on a false premise.
//
// The three cases below pin all three outcomes, because the bug is precisely
// that two of them were indistinguishable.  A "fix" that re-raised everything --
// including Found -- would satisfy the first case alone and break the function's
// actual job; a fix that re-raised nothing is the bug itself.  The false case is
// not padding either: it is the answer the pre-fix code gave for the crash, so
// without it "the panic escaped" cannot be told from "the answer changed".
//
// defaultReentry is unexported, so this is an internal test, matching
// bail_test.go and checkyy_test.go.
//
// Unlike T6's arm, the re-raise arm here was NOT already covered: instrumented
// over TestBasic the recover block runs five times and r is Found{} every one of
// them, so the arm's own block reads count 0 in the profile.  Coverage does flag
// this gap -- but covering the arm still would not show that it re-raises the
// right thing, and only the mutation check does that.

// defaultReentryFixture returns a freshly parsed two-state script in which
// NOTHING switches back to default.  Both the false case and the panic case use
// it, so they differ only in the injected fault and the contrast between them is
// exact: same script, same walk, one answer is "no" and the other must be a
// crash.
func defaultReentryFixture(t *testing.T) *Script {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "reentry.lsl", []byte(
		`default { state_entry() { state two; } }
state two { state_entry() { llOwnerSay("a"); } }`))
	if r.Script == nil || r.Fatal {
		t.Fatalf("fixture parse failed: %v", r.Errors)
	}
	return r.Script
}

// runDefaultReentry calls the real defaultReentry and reports both of its
// possible outcomes separately: the value it returned, and whatever panic
// escaped it.  Keeping them apart is the whole point -- the pre-fix function
// could only ever report through `found`.
func runDefaultReentry(s *Script) (found bool, raised any) {
	defer func() { raised = recover() }()
	return s.defaultReentry(), nil
}

// TestDefaultReentryReRaisesGenuinePanic is the T14 regression.  A nil
// dereference inside the walk must come back out of defaultReentry as a panic.
// Before the fix it was swallowed and reported as found = false -- the same
// answer TestDefaultReentryReportsNoReentry gets from this very fixture when it
// is intact.
//
// The fault is injected the way bail_test.go and checkyy_test.go inject theirs:
// a malformed node spliced into the parsed tree.  Here it is a TYPED NIL
// *SwitchState in the event body's statement list.  Block.Walk's `if sn != nil`
// guard does not stop it (a typed nil in an interface is not a nil interface),
// SwitchState.Walk is a leaf and hands it straight to the callback, and
// defaultReentry's own `t.Name` then dereferences nil -- inside the real Walk,
// in the real callback, with no compiler source edited.
func TestDefaultReentryReRaisesGenuinePanic(t *testing.T) {
	s := defaultReentryFixture(t)

	body := s.States.States[0].Events.Events[0].Body
	body.Statements = append(body.Statements, (*SwitchState)(nil))

	found, raised := runDefaultReentry(s)

	if raised == nil {
		t.Fatalf("a nil dereference inside the walk was swallowed and reported as "+
			"found = %v; the caller cannot tell a crashed walk from an answer", found)
	}
	re, ok := raised.(runtime.Error)
	if !ok {
		t.Fatalf("recover() = %#v (%T), want the runtime error the walk raised", raised, raised)
	}
	if !strings.Contains(re.Error(), "nil pointer dereference") {
		t.Fatalf("recover() = %q, want the nil pointer dereference the walk raised", re.Error())
	}
}

// TestDefaultReentryFindsReentry pins the function's actual job: the Found
// panic is the success signal, so it must still be caught and turned into true.
// Without this case a "fix" that re-raised every panic, Found included, would
// pass the regression above and break every script with an $init block.
func TestDefaultReentryFindsReentry(t *testing.T) {
	var out bytes.Buffer
	r := New(nil).Parse(&out, "reentry.lsl", []byte(
		`default { state_entry() { state two; } }
state two { state_entry() { state default; } }`))
	if r.Script == nil || r.Fatal {
		t.Fatalf("fixture parse failed: %v", r.Errors)
	}

	found, raised := runDefaultReentry(r.Script)

	if raised != nil {
		t.Fatalf("the Found signal escaped defaultReentry as a panic: %#v", raised)
	}
	if !found {
		t.Fatalf("found = false for a script whose state two does `state default'")
	}
}

// TestDefaultReentryReportsNoReentry pins the false path, and is the case that
// gives the regression above its meaning.  This fixture is the one the panic
// case corrupts; intact, it must walk to completion and answer false without
// raising anything.  false must mean "walked the whole tree, found none" -- and
// only if false is reachable ONLY that way is the panic case's `raised == nil`
// check testing anything.
func TestDefaultReentryReportsNoReentry(t *testing.T) {
	s := defaultReentryFixture(t)

	found, raised := runDefaultReentry(s)

	if raised != nil {
		t.Fatalf("a clean walk panicked: %#v", raised)
	}
	if found {
		t.Fatalf("found = true for a script in which no state returns to default")
	}
}
