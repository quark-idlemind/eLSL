package script

import (
	"io"
	"strings"
	"testing"
)

// CURRENT BEHAVIOUR PIN for a MISCOMPILE, not a specification.
//
// A user function whose only call site is a non-constant global initializer is
// elided by the reachability sweep, while HoistNonConstGlobalInits then moves
// the call into state_entry -- so elslc exits 0 having emitted a call to a
// function the script does not define.  The desired behaviour is asserted by
// "a function called only from a global initializer must survive elision" in
// script/test_cases/test-pending-fixes, which is SKIP:ed until this is fixed.
//
// This lives in Go rather than in a case file because the emitted text does not
// re-parse ("E1037: f: undefined"), which is exactly the defect, and an OUTPUT:
// assertion in a case file is re-parsed by the harness.
//
// When the bug is fixed: delete the SKIP: line on the pending-fixes case and
// delete this test (or invert it).
func TestGlobalInitCallElidedCurrent(t *testing.T) {
	const src = `integer f() {
    return $no_fold(7);
}
integer g = f();
default {
    state_entry() {
        llOwnerSay((string)g);
    }
}`
	p := New(nil)
	r := p.Parse(io.Discard, "test", []byte(src))
	if r.Fatal || r.Script == nil {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	out := r.Script.String()
	if !strings.Contains(out, "g = f();") {
		t.Fatalf("expected the hoisted call to survive; got:\n%s", out)
	}
	if strings.Contains(out, "integer f()") {
		t.Fatalf("the definition survived -- the bug may be FIXED.  Remove the SKIP: "+
			"from test-pending-fixes and delete this test.  Output:\n%s", out)
	}
}
