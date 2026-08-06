package script

import (
	"bytes"
	"strings"
	"testing"
)

// The emitted-code guard runs from Optimize immediately BEFORE ShrinkNames
// (optimize.go), and that placement is the whole of T21's answer to T20: with
// #pragma shrink-names every user identifier is renamed apart, so a pass that
// widens a declaration's scope into a name already taken emits two DIFFERENT
// names and a re-parse that passes.  Right output, wrong reason.
//
// Nothing pinned the placement.  It cannot be pinned by a case file, because a
// case file can only observe the guard through a defect for the guard to catch,
// and there is no live scope-widening defect left -- M1 was the last one, and
// after its fix the same script compiles clean whichever side of ShrinkNames the
// guard sits on.  T21 demonstrated the placement against a historical binary
// instead, which is convincing and not repeatable.
//
// This test observes the placement DIRECTLY, and so needs no defect: it asks
// what text the guard actually checked.  verifyGenerated records that in
// yyLex.verified, so a guard that ran before renaming has the user's names in
// hand and one that ran after has the generated ones.  Moving the call past
// s.ShrinkNames() fails it.
func TestGuardChecksTheProgramBeforeRenaming(t *testing.T) {
	if !ForcedVerifyOutput() {
		t.Skip("the guard is off in this binary, so it recorded nothing")
	}
	const src = `#pragma no-elide
#pragma shrink-names
default {
    state_entry() {
        { integer notShrunk = 5; }
        integer alsoNotShrunk = 7;
        llOwnerSay((string)alsoNotShrunk);
    }
}`
	var out bytes.Buffer
	r := New(nil).Parse(&out, "prerename.lsl", []byte(src))
	if r.Fatal || r.Script == nil {
		t.Fatalf("compile failed: %v", r.Errors)
	}

	// The pragma really did rename: without this the test would pass on a
	// build where ShrinkNames silently did nothing, which proves nothing.
	emitted := r.Script.String()
	for _, name := range []string{"notShrunk", "alsoNotShrunk"} {
		if strings.Contains(emitted, name) {
			t.Fatalf("ShrinkNames left %q in the emitted text, so this test cannot "+
				"tell the two sides of it apart:\n%s", name, emitted)
		}
	}

	checked := r.Script.lexer.verified
	if checked == "" {
		t.Fatal("the guard recorded no text: verifyGenerated did not run")
	}
	for _, name := range []string{"notShrunk", "alsoNotShrunk"} {
		if !strings.Contains(checked, name) {
			t.Errorf("the guard checked text with %q already renamed away, so it ran "+
				"AFTER ShrinkNames; a scope collision is invisible there.  Checked:\n%s",
				name, checked)
		}
	}
}
