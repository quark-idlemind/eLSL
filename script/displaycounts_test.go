package script_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// DisplayCounts is the "#pragma show-refs" reference dump.  It writes to the
// parse-time output stream, which the test_cases harness throws away -- so a
// case file can execute the function but cannot assert a single character of
// what it produced.  This test calls it directly and pins the dump text, which
// is what makes the sort comparator and the per-reference formatting testable.
//
// Three of the arms need a *Source shape the compiler does not build:
//
//	Source.Node == nil    the sort comparator's two nil guards
//	Source.Name == ""     the "probably a call parameter" skip
//
// Both are reached by adding hand-built Sources to the map CountVars returned,
// which is the only route available -- the parser attaches a Node and a Name to
// every Source it makes.

const refSrc = `
integer gi;
f(integer n) {
    integer x = n + 1;
    gi = x * x;
}
g(integer n) {
    integer x = n + 2;
    gi = gi + x * x;
}
default {
    state_entry() {
        f(llGetFreeMemory());
        g(llGetUsedMemory());
        llOwnerSay((string)gi);
    }
}
`

// dumpCounts compiles refSrc, optionally adds extra Sources, and returns the
// DisplayCounts dump.
func dumpCounts(t *testing.T, extra ...*script.Source) string {
	t.Helper()
	r := script.New(nil).Parse(io.Discard, "refs", []byte(refSrc))
	if r.Fatal || r.Script == nil {
		for _, e := range r.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	srcs := r.Script.CountVars()
	for _, s := range extra {
		srcs[s] = struct{}{}
	}
	var buf bytes.Buffer
	script.DisplayCounts(&buf, srcs)
	return buf.String()
}

// userLines keeps only the lines describing things declared in "refs" -- the
// builtin table contributes hundreds of entries under its own file header.
func userLines(dump string) []string {
	var out []string
	keep := false
	for _, line := range strings.Split(dump, "\n") {
		switch {
		case strings.HasPrefix(line, "// File refs:"), strings.HasPrefix(line, "// File nil:"):
			keep = true
			out = append(out, line)
			continue
		case strings.HasPrefix(line, "// File "), strings.HasPrefix(line, "// Builtins:"):
			keep = false
			continue
		case line == "//", line == "":
			continue
		}
		if keep {
			out = append(out, line)
		}
	}
	return out
}

// TestDisplayCountsRefLines pins the per-variable line, including the "&"
// marker that distinguishes a write reference from a read one.  Two locals
// named "x" live in two different functions, so the comparator has to fall
// through file and name and decide on the declaration LINE.
func TestDisplayCountsRefLines(t *testing.T) {
	got := userLines(dumpCounts(t))
	want := []string{
		"// File refs:",
		"//   3 void     f() [0,2] 3 13",
		"//   7 void     g() [0,2] 7 14",
		"//   2 integer  gi [2,2] 2 &5 &9 9 15",
		"//   3 integer  n [0,2] 3 4",
		"//   7 integer  n [0,2] 7 8",
		"//   4 integer  x [1,2] &4 5 5",
		"//   8 integer  x [1,2] &8 9 9",
	}
	if len(got) != len(want) {
		t.Fatalf("dump line count: got %d want %d\ngot:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d:\ngot  %q\nwant %q", i, got[i], want[i])
		}
	}
}

// TestDisplayCountsNilNodeSource pins what happens to a Source with no Node.
// The comparator sorts every nil-Node Source AFTER every source that has one
// (si.Node == nil -> false, sj.Node == nil -> true), and because ref.file stays
// the placeholder "nil" the entry lands under its own "// File nil:" header at
// the end of the dump.  Swapping either guard's result moves the entry.
func TestDisplayCountsNilNodeSource(t *testing.T) {
	nilNode := &script.Source{Name: "zz", Type: script.INTEGER, Read: 3, Write: 4}
	got := userLines(dumpCounts(t, nilNode))
	want := []string{
		"// File refs:",
		"//   3 void     f() [0,2] 3 13",
		"//   7 void     g() [0,2] 7 14",
		"//   2 integer  gi [2,2] 2 &5 &9 9 15",
		"//   3 integer  n [0,2] 3 4",
		"//   7 integer  n [0,2] 7 8",
		"//   4 integer  x [1,2] &4 5 5",
		"//   8 integer  x [1,2] &8 9 9",
		"// File nil:",
		"//   0 integer  zz [4,3]",
	}
	if len(got) != len(want) {
		t.Fatalf("dump line count: got %d want %d\ngot:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d:\ngot  %q\nwant %q", i, got[i], want[i])
		}
	}
}

// TestDisplayCountsUnnamedSourceSkipped pins that a Source with no name
// contributes nothing at all.  Without the skip it would print a line with an
// empty name -- and, having no Node either, would open a spurious file header.
func TestDisplayCountsUnnamedSourceSkipped(t *testing.T) {
	unnamed := &script.Source{Type: script.INTEGER, Read: 7, Write: 8}
	got := strings.Join(userLines(dumpCounts(t, unnamed)), "\n")
	base := strings.Join(userLines(dumpCounts(t)), "\n")
	if got != base {
		t.Errorf("an unnamed Source changed the dump:\ngot:\n%s\nwant:\n%s", got, base)
	}
	if strings.Contains(got, "[8,7]") {
		t.Errorf("the unnamed Source was printed:\n%s", got)
	}
}
