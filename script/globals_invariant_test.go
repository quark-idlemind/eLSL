package script

import (
	"bytes"
	"testing"

	"github.com/quark-idlemind/elsl/script/definitions"
)

// TestParseAlwaysYieldsGlobals pins the invariant that eleven `s.Globals == nil`
// guards scattered through the optimizer silently depend on:
//
//	Parse never returns a Script with a nil Globals.
//
// The grammar HAS a states-only production that would yield one
// (`lscript_program : states`, whose own comment says "This code will almost never
// be used as by default we load up a whole bunch of globals prior to this"), but
// initScope() always injects globals ahead of the user's source from two
// independent places: `$const` lines synthesized from definitions.Constants, and
// the unconditional pushImport of the side-effect source.  So the production never
// fires and all eleven guards are dead through Parse.
//
// This test exists so that the day someone makes Globals nil-able -- by trimming
// the injection, or by adding an entry point that skips initScope -- it fails here,
// pointing at the eleven guards that would become live, rather than surfacing as a
// nil dereference in whichever pass ran first.
//
// It deliberately covers no optimizer block; the guards themselves stay uncovered
// and that is the correct outcome, not a gap to close.
func TestParseAlwaysYieldsGlobals(t *testing.T) {
	const noGlobalsOfItsOwn = "default { state_entry() { llOwnerSay(\"x\"); } }"

	t.Run("optimized", func(t *testing.T) {
		var out bytes.Buffer
		r := New(nil).Parse(&out, "test.lsl", []byte(noGlobalsOfItsOwn))
		if r.Script == nil {
			t.Fatalf("no script: %v", r.Errors)
		}
		if r.Script.Globals == nil {
			t.Fatal("Globals is nil; eleven `s.Globals == nil` guards in the " +
				"optimizer are now reachable and need coverage")
		}
		// Empty, not absent: the injected globals are unreferenced and are
		// elided, but the GlobalList itself survives.  Both halves matter --
		// asserting only non-nil would not distinguish this from a parse that
		// kept 1042 dead consts in the output.
		if n := len(r.Script.Globals.Globals); n != 0 {
			t.Errorf("expected the injected globals to be elided, got %d", n)
		}
	})

	// Without optimization the injection is visible, which is what makes the
	// "empty" result above evidence of ELISION rather than of never having been
	// there.  The exact count tracks lsl_definitions.yaml, so this asserts only
	// that it is large.
	t.Run("no-optimize shows the injection", func(t *testing.T) {
		var out bytes.Buffer
		src := "#pragma no-optimize\n" + noGlobalsOfItsOwn
		r := New(nil).Parse(&out, "test.lsl", []byte(src))
		if r.Script == nil || r.Script.Globals == nil {
			t.Fatalf("no globals: %v", r.Errors)
		}
		if n := len(r.Script.Globals.Globals); n < 100 {
			t.Errorf("expected the injected $const globals to be present, got %d", n)
		}
	})

	// The second injection source is independent of the yaml: even with empty
	// Definitions the side-effect import supplies globals.  So emptying the
	// definitions is NOT a way to reach the guards.
	t.Run("empty definitions still inject", func(t *testing.T) {
		var out bytes.Buffer
		r := New(&definitions.Definitions{}).
			Parse(&out, "test.lsl", []byte("default { state_entry() { } }"))
		if r.Script == nil {
			t.Fatalf("no script: %v", r.Errors)
		}
		if r.Script.Globals == nil {
			t.Fatal("Globals is nil with empty definitions; the guards are " +
				"reachable this way and need coverage")
		}
	})
}
