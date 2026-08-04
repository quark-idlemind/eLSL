package script

import (
	"io"
	"strings"
	"testing"
)

// An instantiation clones the stencil body, so `st(A); st(B);` leaves two
// independent copies of any fault in it and two nodes really are wrong.  Both
// copies keep the STENCIL's position, though, so before C33 the author read the
// same file:line:col twice with nothing telling the copies apart and no reason
// given for there being two -- and a third instance made it three.
//
// Each message now names the stamp it came from and the instantiation that
// asked for it.  This file is the half of that which test_cases cannot state:
// `ERROR:` lines are substring assertions (script/Testing.md), so a case
// asserting "instantiated as A" is satisfied by one message out of five,
// and none of them can assert that a message does NOT carry a note.
//
// Three things are checked here and nowhere else:
//
//   - the COUNT.  One message per stamp, still: the copies are not collapsed
//     when they are identical.  See TestStencilIdenticalCopiesAreNotCollapsed
//     for the case that decided that.
//   - the note does not LEAK.  A diagnostic outside any stencil, and a
//     diagnostic about the stencil DEFINITION (which is checked once, before
//     any stamping, and never had the defect), must carry no note at all --
//     there is no instance to name.
//   - the note lands on the message's FIRST line.  E2005 prints the offending
//     statement underneath its headline; a note appended to the whole message
//     would sit alone below that, attached to nothing.

// stencilDiags compiles src and returns the recorded diagnostics.
func stencilDiags(t *testing.T, src string, pragmas ...string) []Error {
	t.Helper()
	p := New(nil)
	p.Pragmas = pragmas
	return p.Parse(io.Discard, "test", []byte(src)).Errors
}

// notesOf returns, for every diagnostic with the given code, the instance name
// its note gives -- or "" when it carries no note.  A diagnostic whose note is
// malformed (a name but no instantiation site, say) fails the test here rather
// than silently reading as "".
func notesOf(t *testing.T, errs []Error, code int) []string {
	t.Helper()
	var got []string
	for _, e := range errs {
		if e.Code != code {
			continue
		}
		head := e.Message
		if i := strings.IndexByte(head, '\n'); i >= 0 {
			head = head[:i]
		}
		i := strings.Index(head, "; in stencil ")
		if i < 0 {
			if strings.Contains(e.Message, "; in stencil ") {
				t.Errorf("E%d: note is not on the first line of %q", code, e.Message)
			}
			got = append(got, "")
			continue
		}
		// "; in stencil st, instantiated as B at file:6"
		stencil, rest, ok := strings.Cut(head[i+len("; in stencil "):], ", instantiated as ")
		if !ok || stencil == "" {
			t.Errorf("E%d: note names no stencil: %q", code, head)
			got = append(got, "")
			continue
		}
		name, site, ok := strings.Cut(rest, " at ")
		if !ok || site == "" {
			t.Errorf("E%d: note names instance %q but no instantiation site: %q", code, rest, head)
			got = append(got, rest)
			continue
		}
		got = append(got, name)
	}
	return got
}

func TestStencilDiagnosticsNameTheirInstance(t *testing.T) {
	const body = `$stencil st(integer .base = 1) {
    integer .Chan;
    .Go() { .Chan = .base; llOwnerSay(nosuchfn()); }
}
`
	for _, tt := range []struct {
		name string
		src  string
		code int
		want []string
	}{{
		// C33's repro.  TWO messages, and that is the honest answer -- what
		// was missing is which is which.
		name: "two instances",
		src:  body + "st(A);\nst(B);\ndefault { state_entry() { A.Go(); } }",
		code: E1037,
		want: []string{"A", "B"},
	}, {
		name: "three instances",
		src:  body + "st(A);\nst(B);\nst(C);\ndefault { state_entry() { A.Go(); } }",
		code: E1037,
		want: []string{"A", "B", "C"},
	}, {
		// The note must not leak onto diagnostics that have no instance.  The
		// call here is in the state, not in any stamp.
		name: "the same mistake outside any stencil carries no note",
		src:  "default { state_entry() { llOwnerSay(nosuchfn()); } }",
		code: E1037,
		want: []string{""},
	}, {
		// checkStencil validates the DEFINITION once, ahead of stamping, so
		// its diagnostics never repeated and there is no instance to name --
		// two instantiations below still give one unnoted message.
		name: "a stencil definition error is reported once and unnoted",
		src: `$stencil st(integer .base = 1) {
    integer .Chan;
    .Go() { .Chan = .NotThere; }
}
st(A);
st(B);
default { state_entry() { A.Go(); } }`,
		code: E1034,
		want: []string{""},
	}, {
		// A member's initializer is stamped like the rest of the body.
		name: "a member initializer, not a member function",
		src: `$stencil st(integer .base = 1) {
    integer .Chan = <1, 2, 3>;
    .Go() { .Chan = .base; }
}
st(A);
st(B);
default { state_entry() { A.Go(); } }`,
		code: E2004,
		want: []string{"A", "B"},
	}, {
		// Struct lowering, a different pass again: the note is attached where
		// the diagnostic is RECORDED, so no pass has to know about it.  C32
		// made this print once per mistake instead of once per lowering
		// iteration and deliberately kept the one-per-stamp count.
		name: "a struct mistake in a stencil member function",
		src: `$struct S {
    a integer
}
$stencil st(integer .base = 1) {
    integer .Chan;
    .Go() { $struct S s; .Chan = s.nosuchfield; }
}
st(A);
st(B);
default { state_entry() { A.Go(); } }`,
		code: E4017,
		want: []string{"A", "B"},
	}} {
		t.Run(tt.name, func(t *testing.T) {
			// Both modes.  Stamping runs in Translate, ahead of the
			// optimizer, so -O off must not change any of this.
			for _, mode := range []struct {
				name    string
				pragmas []string
			}{
				{"default", nil},
				{"no-optimize", []string{"no-optimize"}},
			} {
				got := notesOf(t, stencilDiags(t, tt.src, mode.pragmas...), tt.code)
				if len(got) != len(tt.want) {
					t.Errorf("%s: E%d reported %d times %q, want %d %q",
						mode.name, tt.code, len(got), got, len(tt.want), tt.want)
					continue
				}
				for i := range got {
					if got[i] != tt.want[i] {
						t.Errorf("%s: E%d #%d attributed to %q, want %q",
							mode.name, tt.code, i, got[i], tt.want[i])
					}
				}
			}
		})
	}
}

// TestStencilPerInstanceFault is the case that rules out the other fix for C33
// -- suppressing every stamp after the first.  A formal that folds to a bad
// value is a fault in ONE stamp, and the position the message carries is a line
// of the stencil body that reads perfectly well for every other instance.
//
// Suppression would keep this message (there is only one), but it would still
// leave it unattributed, which is the whole complaint; and with the arguments
// the other way round -- the FIRST instance good, a later one bad -- a rule
// phrased as "report the first stamp only" would have dropped it entirely.
// Both orders are checked, because that asymmetry is invisible in one of them.
func TestStencilPerInstanceFault(t *testing.T) {
	const body = `$stencil st(integer .base = 1) {
    integer .Chan;
    .Go() { .Chan = 100 / .base; }
}
`
	for _, tt := range []struct {
		name string
		src  string
		want []string
	}{{
		name: "the later instance is the bad one",
		src:  body + "st(A, 5);\nst(B, 0);\ndefault { state_entry() { A.Go(); B.Go(); } }",
		want: []string{"B"},
	}, {
		name: "the first instance is the bad one",
		src:  body + "st(A, 0);\nst(B, 5);\ndefault { state_entry() { A.Go(); B.Go(); } }",
		want: []string{"A"},
	}} {
		t.Run(tt.name, func(t *testing.T) {
			// The fold is the optimizer's, so this one has no -O off form:
			// unoptimized, `100 / 0` is emitted and SL rejects it at upload.
			got := notesOf(t, stencilDiags(t, tt.src), E9102)
			if len(got) != len(tt.want) || (len(got) == 1 && got[0] != tt.want[0]) {
				t.Errorf("E9102 attributed to %q, want %q", got, tt.want)
			}
		})
	}
}

// TestStencilIdenticalCopiesAreNotCollapsed pins the decision NOT to fold the
// copies together when every instance says the same thing.
//
// The tempting rule is "identical in every instance means the fault is in the
// stencil TEXT, so print it once".  It is wrong, and this is the input that
// shows it: both instantiations pass 0, so both stamps divide by zero with the
// same message at the same position -- yet the mistake is in the ARGUMENTS, and
// the two edits that fix it are on the two instantiation lines the two messages
// name.  Collapsed, the author gets one unlabelled message pointing at a
// division that is correct for every argument but theirs.
func TestStencilIdenticalCopiesAreNotCollapsed(t *testing.T) {
	src := `$stencil st(integer .base = 1) {
    integer .Chan;
    .Go() { .Chan = 100 / .base; }
}
st(A, 0);
st(B, 0);
default { state_entry() { A.Go(); B.Go(); } }`
	got := notesOf(t, stencilDiags(t, src), E9102)
	if len(got) != 2 || got[0] != "A" || got[1] != "B" {
		t.Errorf("E9102 attributed to %q, want [A B] -- one per instantiation, "+
			"since each names an argument the author has to change", got)
	}
}

// TestStencilNoteOnFirstLine guards the placement.  E2005's message is
// deliberately two lines, the second being the offending statement; the note
// belongs to the headline, and appended to the whole message it would sit under
// the statement with nothing above it to attach to.
func TestStencilNoteOnFirstLine(t *testing.T) {
	src := `$stencil st(integer .base = 1) {
    integer .Chan;
    .Go() { .Chan = <1, 2, 3>; }
}
st(A);
st(B);
default { state_entry() { A.Go(); } }`
	errs := stencilDiags(t, src)
	var seen int
	for _, e := range errs {
		if e.Code != E2005 {
			continue
		}
		seen++
		head, tail, multi := strings.Cut(e.Message, "\n")
		if !multi {
			t.Fatalf("E2005 is no longer multi-line (%q); this test has lost its subject", e.Message)
		}
		if !strings.Contains(head, "; in stencil ") {
			t.Errorf("E2005 note is not on the headline: head %q, tail %q", head, tail)
		}
		if strings.Contains(tail, "; in stencil ") {
			t.Errorf("E2005 note is below the offending statement: tail %q", tail)
		}
	}
	if seen != 2 {
		t.Errorf("E2005 reported %d times, want 2 (one per stamp)", seen)
	}
}
