package script

import (
	"strings"
	"testing"
)

// A state change inside a function ends only that function -- the caller
// carries on, and the switch happens when the handler finishes.  Anyone reading
// `state next;` as "stop here", which is what it means in an EVENT, gets this
// wrong.  So warn wherever something actually follows the call.
//
// Tail position gets no warning: nothing follows, so nothing is surprising.
// That is the same condition that lets auto-inline inline the call, and not by
// coincidence -- the code inlining would skip is the code that surprisingly
// runs without it.
func TestStateAfterCall(t *testing.T) {
	const fn = `integer g;
doIt() { llOwnerSay("c1"); if (g) { state next; } }
`
	const tail = `default { state_entry() { doIt(); } }
state next { state_entry() { llOwnerSay("n1"); } }`
	const after = `default { state_entry() { doIt(); llOwnerSay("d2"); } }
state next { state_entry() { llOwnerSay("n1"); } }`
	// Something after an ENCLOSING if still runs, so the innermost block is not
	// the right unit -- this must warn even though the call ends its own block.
	const afterEnclosing = `default { state_entry() { if (g) { doIt(); } llOwnerSay("d2"); } }
state next { state_entry() { llOwnerSay("n1"); } }`
	// A loop comes round again, so statements do run after the call.
	const inLoop = `default { state_entry() { integer i; for (i = 0; i < 2; i++) { doIt(); } } }
state next { state_entry() { llOwnerSay("n1"); } }`

	for _, c := range []struct {
		name string
		src  string
		want int
	}{
		{"tail position", fn + tail, 0},
		{"code after the call", fn + after, 1},
		{"code after an enclosing if", fn + afterEnclosing, 1},
		{"call inside a loop", fn + inLoop, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := parseWarn(t, c.src)
			n := 0
			for _, w := range r.Warnings {
				if strings.Contains(w, "still runs") {
					n++
				}
			}
			if n != c.want {
				t.Errorf("state-after warnings = %d, want %d: %q", n, c.want, r.Warnings)
			}
		})
	}
}

// One warning per call SITE, not per call node.  CheckStateAfterCall keys its
// "seen" set on the called name plus the source file and LINE, so two calls to
// the same state-changing function on one line report once -- a repeat there
// tells the reader nothing the first did not, and the position it would print
// is character-for-character identical.  Two calls on two lines are two sites
// and must both report.
//
// Only a warning COUNT can see this: the case-file WARN: assertion is a subset
// match, so a duplicated warning is invisible to it.
func TestStateAfterCallWarnsOncePerLine(t *testing.T) {
	const fn = `integer g;
doIt() { llOwnerSay("c1"); if (g) { state next; } }
`
	const next = "\nstate next { state_entry() { llOwnerSay(\"n1\"); } }"
	// Two calls, one line: one site.
	oneLine := fn + `default { state_entry() { doIt(); doIt(); llOwnerSay("d2"); } }` + next
	// The same two calls split across two lines: two sites.
	twoLines := fn + "default { state_entry() { doIt();\ndoIt(); llOwnerSay(\"d2\"); } }" + next

	for _, c := range []struct {
		name string
		src  string
		want int
	}{
		{"two calls on one line", oneLine, 1},
		{"two calls on two lines", twoLines, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := parseWarn(t, c.src)
			n := 0
			for _, w := range r.Warnings {
				if strings.Contains(w, "still runs") {
					n++
				}
			}
			if n != c.want {
				t.Errorf("state-after warnings = %d, want %d: %q", n, c.want, r.Warnings)
			}
		})
	}
}

// The warning must not depend on the auto-inline pragma.  With it on, a tail
// call is inlined and cannot warn; with it off nothing inlines, and a tail call
// still must not warn, because the behaviour is identical either way.
func TestStateAfterCallIgnoresAutoInline(t *testing.T) {
	src := `integer g;
doIt() { llOwnerSay("c1"); if (g) { state next; } }
default { state_entry() { doIt(); } }
state next { state_entry() { llOwnerSay("n1"); } }`
	for _, pragmas := range [][]string{nil, {"auto-inline"}} {
		r := parseWarn(t, src, pragmas...)
		for _, w := range r.Warnings {
			if strings.Contains(w, "still runs") {
				t.Errorf("pragmas %v: unexpected warning on a tail call: %q", pragmas, w)
			}
		}
	}
}
