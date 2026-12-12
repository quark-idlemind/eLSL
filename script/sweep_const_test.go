package script_test

import (
	"io"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// (*Script).Sweep does not call Sweep on a *Const in the GLOBAL list.  It can
// afford not to: Sweep has no *Const arm, so all it ever did to one was
// markReached, and the single reader of that mark -- the block scan at the end
// of (*Script).Sweep -- looks at (*Block).Statements and nothing else.  A member
// of Globals is a child of the *GlobalList, so its mark was never read.
//
// The skip is at the CALL SITE rather than at the top of Sweep, and this test is
// why.  A $const is a Statement and may BE a block statement:
//
//	f() { $const LOCAL = 7; ... }
//
// That one arrives through SweepBlock, its mark IS read, and skipping *Const
// inside Sweep instead would leave it unmarked -- so the block scan replaces the
// declaration with a NoStatement and files it as "unreachable code".  It is the
// same node type in both places; only the parent tells them apart.
//
// The emitted script does NOT change when that goes wrong, which is what makes
// this worth a test of its own: ExpandConst has already substituted the value at
// every use, so the whole suite and a 413-script corpus sweep stay byte-identical
// with the skip in the wrong place.  What changes is the elision log -- visible
// to a user through #pragma show-elides, where it is a plain lie about their code
// -- and s.changed, which elide() sets, costing an extra Optimize1 iteration.
//
// test-grammar ("const as statement") and test-range-opt-interact also declare a
// block-local $const, and neither notices, for exactly that reason.
const sweepConstSrc = `
#pragma enhanced
$const GLOBAL = 3;
integer f(integer n) {
    $const LOCAL = 7;
    if (n) {
        return LOCAL;
    }
    return 0;
}
default {
    state_entry() {
        llOwnerSay((string)(f(1) + GLOBAL));
    }
}
`

func TestSweepDoesNotElideBlockLocalConst(t *testing.T) {
	r := script.New(nil).Parse(io.Discard, "sweepconst", []byte(sweepConstSrc))
	if r.Fatal || r.Script == nil {
		for _, e := range r.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	for _, e := range r.Script.Elided {
		if strings.Contains(e.Message, "(*script.Const)") {
			t.Errorf("a $const was elided; a block-local one is live code: %s", e.Message)
		}
	}
	// Both constants still reached their uses.
	got := r.Script.String()
	for _, want := range []string{"return 7;", "(3 +"} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted code lost %q:\n%s", want, got)
		}
	}
}
