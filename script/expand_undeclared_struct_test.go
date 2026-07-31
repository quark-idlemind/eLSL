package script_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// TestUndeclaredStructTypeEmitsUnloweredFieldRef pins a MISCOMPILE, not a
// desired behaviour.
//
// ExpandStructs builds s.Structs from Globals and then returns early on
// `len(s.Structs) == 0` (optimize-expand-struct.go).  A script that USES a
// struct type it never DECLARES has an empty map, so the whole pass -- lowering
// and diagnostics alike -- is skipped.  The declaration silently degrades to a
// plain `list` and the field reference `arr[0].X` reaches the emitted script
// verbatim.  That is eLSL syntax, not LSL: the script cannot be uploaded, and
// there is no diagnostic anywhere to say so.
//
// The tell that this is the early return and not a missing diagnostic: adding
// ANY unrelated struct declaration to the same script produces E4010 for the
// declaration and E4016 for each field read.
//
// This lives in a Go test because the case-file harness re-parses every OUTPUT,
// and this output does not re-parse -- see INSTRUCTIONS section 10.  The
// correct behaviour is asserted, SKIPped, in test_cases/test-pending-fixes
// ("a field read through an undeclared struct type should be reported, not
// emitted"); when that is fixed this test is the one to delete.
func TestUndeclaredStructTypeEmitsUnloweredFieldRef(t *testing.T) {
	const src = `$struct Missing []arr;
default {
    state_entry() {
        integer z = arr[0].X;
        llOwnerSay((string)z);
    }
}
`
	var out bytes.Buffer
	r := script.New(nil).Parse(&out, "undeclared.lsl", []byte(src))
	if len(r.Errors) != 0 {
		t.Fatalf("the gap has been closed -- the compiler now reports %v; "+
			"delete this test and un-SKIP the test-pending-fixes case", r.Errors)
	}
	if r.Script == nil {
		t.Fatal("no script")
	}
	got := r.Script.String()
	if !strings.Contains(got, "arr[0].X") {
		t.Fatalf("expected the unlowered field reference to survive into the "+
			"output (that is the defect being pinned), got:\n%s", got)
	}

	// The emitted text is not a valid script: re-parsing elslc's own output
	// fails.  This is what makes it a miscompile rather than a style
	// complaint, and it is the check the case-file harness would have run.
	var out2 bytes.Buffer
	rr := script.New(nil).Parse(&out2, "undeclared.out", []byte(got))
	if len(rr.Errors) == 0 {
		t.Errorf("the emitted output now re-parses cleanly; the miscompile may "+
			"be fixed, or the check moved.  Output:\n%s", got)
	}
}
