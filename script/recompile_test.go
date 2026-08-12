package script_test

import (
	"bytes"
	"strings"
	"testing"

	script "github.com/quark-idlemind/elsl/script"
)

// TestSecondCompileIsIdentical compiles a program, compiles the OUTPUT of that
// compile, and requires the two to be byte-identical.
//
// A compiler whose output shrinks when it is fed back in is telling you what it
// missed: the diff between pass one and pass two IS the list of optimizations
// pass one left on the table.  That measurement used to be something someone
// ran occasionally over the corpus; this makes it something the suite says.
//
// The inputs below are the shapes that a corpus-wide two-pass measurement found
// still moving (S1), one per cause, plus a couple that were already stable and
// are here so a future change cannot break them unnoticed.  Add a case here
// when a new second-compile difference is found and fixed.
//
// What this does NOT cover, deliberately:
//
//   - `#pragma no-optimize`.  The pragma is not re-emitted, so pass two
//     optimizes what pass one was told to leave alone.  That is the pragma
//     working, not a gap.
//   - the compiler-generated comment lines (`// warning:`, `//@ lib:`, `//:`).
//     They quote the input's path and record which headers were included, so
//     they differ between a compile of a file and a compile of its output for
//     reasons that have nothing to do with optimization.  The compiles here are
//     of bare sources with no includes and no warnings, so none appear.
func TestSecondCompileIsIdentical(t *testing.T) {
	for _, tt := range []struct {
		name string
		src  string
	}{{
		name: "appended list literal",
		src: `list notes;
f(string name) { notes = notes + [name]; }
g(string a, string b) { notes = notes + [a, b]; }
default { state_entry() { f("x"); g("y", "z"); llOwnerSay((string)notes); } }`,
	}, {
		name: "constant global list",
		src: `list L = [20, 30, "a"];
default { state_entry() { llOwnerSay(llList2CSV(L)); } }`,
	}, {
		name: "runtime global list",
		src: `list M = (list)llGetKey() + 1;
default { state_entry() { llOwnerSay((string)(M != [])); } }`,
	}, {
		name: "list built from calls",
		src: `default {
    state_entry() {
        list r;
        integer i;
        for (i = 0; i < 3; ++i) {
            r = r + [llGetSubString("abc", i, i)];
        }
        llOwnerSay(llList2CSV(r));
    }
}`,
	}, {
		name: "strided list with a negative index",
		src: `list z = ["a", 1, "b", 2];
default { state_entry() { llOwnerSay(llList2CSV(llList2ListStrided(z, 0, -1, 2) + ["Cancel"])); } }`,
	}, {
		name: "loop with a break and a tail return",
		src: `f(integer n) {
    integer i;
    for (i = 0; i < n; ++i) {
        if (i == 2) {
            $break;
        }
        llOwnerSay((string)i);
    }
}
default { state_entry() { f(5); } }`,
	}, {
		// The unary minus on a global constant used to survive pass one as
		// a Prefix over the propagated literal and print as "-12345", while
		// pass two folded it and printed unsigned.  Rewrite now folds
		// `-<integer constant>` whenever it appears, so pass one already
		// emits `llListen(4294954951, ...)`: same 32-bit value (a decimal
		// literal in [0, 0xFFFFFFFF] wraps two's-complement in SL,
		// re-confirmed in-world) and one Mono byte cheaper.  C69.
		name: "negated global integer constant",
		src: `integer remoteChannel = 12345;
default { state_entry() { llListen(-remoteChannel, "", llGetOwner(), ""); } }`,
	}, {
		// Two dead stores in a row used to converge one store per compile:
		// ElideDeadInits folded the first into the declaration and never
		// revisited that declaration, so pass one emitted
		// `string blanks = "\n "; blanks = "";` and only pass two produced
		// the `string blanks = "";` pass one owed.  The pass now retries a
		// declaration after every successful fold.  C51.
		name: "two dead stores in a row",
		src: `f(integer n) {
    string blanks;
    blanks = "\n ";
    blanks = "";
    while (n-- > 0) {
        blanks += "x";
    }
    llOwnerSay(blanks);
}
default { state_entry() { f(3); } }`,
	}} {
		t.Run(tt.name, func(t *testing.T) {
			first := compileOnce(t, tt.name+".lsl", tt.src)
			second := compileOnce(t, tt.name+".out.lsl", first)
			if strings.TrimSpace(second) != strings.TrimSpace(first) {
				t.Errorf("a second compile must change nothing\n--- first compile ---\n%s\n--- second compile ---\n%s",
					first, second)
			}
		})
	}
}

// compileOnce runs one full compile and returns the emitted program, failing
// the test on any diagnostic -- a case whose pass-one output does not compile
// is a different bug from the one this file is about, and should say so.
func compileOnce(t *testing.T, name, src string) string {
	t.Helper()
	var diags bytes.Buffer
	r := script.New(nil).Parse(&diags, name, []byte(src))
	for _, err := range r.Errors {
		t.Errorf("%s: %v", name, err)
	}
	if r.Script == nil {
		t.Fatalf("%s: no script; diagnostics:\n%s", name, diags.String())
	}
	return r.Script.String()
}
