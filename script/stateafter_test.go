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
