package script_test

import (
	"io"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// Sweep's `if f.Inlined { return false }` (optimize-sweep.go:206) stops the
// unreachable-statement walk at the door of an $inline function's definition.
//
// Reaching it at all needs $reference: without it WalkStates drops the
// definition once every call site has been stamped out, so no Function with
// Inlined set survives to be walked.  test-sweep-inlined-function covers that
// much, but it cannot SEE the guard work -- an $inline definition is not
// emitted (Function.String returns "" for it), so descending into the body and
// replacing every statement with a NoStatement changes neither the emitted LSL
// nor what the script does.
//
// What it does change is the elision log: Script.Elided gets one "unreachable
// code" entry per statement in the template body, because nothing marked that
// body reached -- it is not code that runs, it is the stamp. This test asserts
// the log stays clean, which is the only observable the guard has.
const inlinedRefSrc = `
$inline bump(integer x) {
    llOwnerSay("in");
    llOwnerSay((string)x);
}
$reference(bump);
default {
    state_entry() {
        bump(1);
        llOwnerSay("A");
    }
}
`

func TestSweepSkipsInlinedTemplate(t *testing.T) {
	r := script.New(nil).Parse(io.Discard, "inlref", []byte(inlinedRefSrc))
	if r.Fatal || r.Script == nil {
		for _, e := range r.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	for _, e := range r.Script.Elided {
		if strings.Contains(e.Message, "unreachable code") {
			t.Errorf("Sweep descended into the $inline template: %s", e.Message)
		}
	}
	// And the stamped-out copies are still there.
	got := r.Script.String()
	for _, want := range []string{`llOwnerSay("in")`, `llOwnerSay("1")`, `llOwnerSay("A")`} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted code lost %s:\n%s", want, got)
		}
	}
}
