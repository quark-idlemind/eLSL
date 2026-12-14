package simulator_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

// getPrimNamesRun compiles src (optimized, or with no-optimize) and runs it in
// the root prim of a linkset with the given prim names.
func getPrimNamesRun(t *testing.T, optimize bool, src string, names ...string) string {
	t.Helper()
	p := script.New(nil)
	if !optimize {
		p.Pragmas = []string{"no-optimize"}
	}
	result := p.Parse(os.Stdout, "test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	obj := multiPrim(linkOwner, names...)
	world := simulator.NewWorld(obj)
	var buf bytes.Buffer
	sim := simulator.New(result.Script, obj.Prims[0], &buf)
	sim.World = world
	obj.Prims[0].Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	return strings.TrimSpace(buf.String())
}

// TestGetPrimNames runs the code $getPrimNames generates over a real linkset.
// The $getPrimNames test cases compare emitted text only, and the RESULT runs
// have a single prim, where nothing can be found, so this is what pins what the
// generated function DOES (U5): each variable gets the link number of the prim
// of that name, the first such prim for the first entry naming it and the next
// for a later entry naming it again; one not found stays 0; a required one that
// is missing says so; and missingPrims counts the NAMES not found, which is not
// the number of prims in the linkset.
func TestGetPrimNames(t *testing.T) {
	const src = `
$getPrimNames("Face" f1, "Face" f2, ! "Back" back, ! "Nope" nope, "Q\"x\\y" quirk, "Face" f3);
default {
	state_entry() {
		llOwnerSay((string)f1 + " " + (string)f2 + " " + (string)back + " " + (string)nope + " " + (string)quirk + " " + (string)f3);
		llOwnerSay("missing=" + (string)missingPrims);
	}
}`
	for _, optimize := range []bool{false, true} {
		got := getPrimNamesRun(t, optimize, src, "Root", "Face", "Back", "Face", "x", "Q\"x\\y", "Face", "more", "prims")
		want := "Required prim 'Nope' is missing\n2 4 3 0 6 7\nmissing=1"
		if got != want {
			t.Errorf("optimize=%v: got %q, want %q", optimize, got, want)
		}
		// Fewer prims named than entries: three names are missing here, and
		// the linkset has more prims than there are entries.
		got = getPrimNamesRun(t, optimize, src, "Root", "a", "b", "c", "d", "e", "f", "Face", "g", "h", "i", "j")
		want = "Required prim 'Back' is missing\nRequired prim 'Nope' is missing\n8 0 0 0 0 0\nmissing=5"
		if got != want {
			t.Errorf("optimize=%v, sparse: got %q, want %q", optimize, got, want)
		}
	}
}

// With no required entry there is no missingPrims and no message; the
// variables are filled in all the same.
func TestGetPrimNamesOptionalOnly(t *testing.T) {
	const src = `
$getPrimNames("B" b, "C" c);
default { state_entry() { llOwnerSay((string)b + " " + (string)c); } }`
	for _, optimize := range []bool{false, true} {
		got := getPrimNamesRun(t, optimize, src, "A", "B", "C")
		if got != "2 3" {
			t.Errorf("optimize=%v: got %q, want %q", optimize, got, "2 3")
		}
	}
}
