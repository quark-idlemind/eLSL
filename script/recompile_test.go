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
		// residue, when set, is the pass-two output for a difference this
		// change did NOT fix: the case then asserts EXACTLY that difference,
		// so the known gap is pinned rather than ignored, and closing it turns
		// the case red on purpose.
		residue string
		why     string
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
		// The unary minus on a global constant survives pass one as a
		// Prefix over a literal and prints as "-12345"; pass two folds it
		// to an IntConstant, and IntConstant.String prints unsigned.  Both
		// spellings are the same 32-bit value in SL (a decimal literal in
		// [0, 0xFFFFFFFF] wraps two's-complement, re-confirmed in-world),
		// so this is four bytes and no behaviour -- but it is a real
		// non-idempotence and it is pinned here, not hidden.  See the
		// C2.negative-int-prints-unsigned finding.
		name: "negated global integer constant",
		src: `integer remoteChannel = 12345;
default { state_entry() { llListen(-remoteChannel, "", llGetOwner(), ""); } }`,
		residue: `default {
    state_entry() {
        llListen(4294954951, "", llGetOwner(), "");
    }
}`,
		why: "IntConstant prints unsigned; -12345 and 4294954951 are the same integer in SL",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			first := compileOnce(t, tt.name+".lsl", tt.src)
			second := compileOnce(t, tt.name+".out.lsl", first)
			want, why := first, "a second compile must change nothing"
			if tt.residue != "" {
				want, why = tt.residue, tt.why
			}
			if strings.TrimSpace(second) != strings.TrimSpace(want) {
				t.Errorf("%s\n--- first compile ---\n%s\n--- second compile ---\n%s\n--- wanted ---\n%s",
					why, first, second, want)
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
