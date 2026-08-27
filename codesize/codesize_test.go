package codesize_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/codesize"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// minimalDefinitionsCache is enough for definitions.Load to succeed and for the
// small scripts below to parse: the events and built-ins they name, and one
// constant.  The leading "#" line mimics the real cache's comment header.
const minimalDefinitionsCache = `#
constants:
  TRUE:
    type: integer
    value: "1"
events:
  state_entry:
    arguments: []
  touch_start:
    arguments: [{num_detected: {type: integer}}]
functions:
  llOwnerSay:
    arguments: [{msg: {type: string}}]
  llGetScriptName:
    return: string
    arguments: []
`

// testDefs loads the minimal cache once per test, which keeps every Predict
// call in the file off the network.
func testDefs(t *testing.T) *definitions.Definitions {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lsl_definitions.yaml")
	if err := os.WriteFile(path, []byte(minimalDefinitionsCache), 0644); err != nil {
		t.Fatal(err)
	}
	defs, err := codesize.LoadDefinitions("", path, 0)
	if err != nil {
		t.Fatal(err)
	}
	return defs
}

func predict(t *testing.T, src string) *codesize.Report {
	t.Helper()
	r, err := codesize.Predict("test.lsl", []byte(src), &codesize.Options{Definitions: testDefs(t)})
	if err != nil {
		t.Fatalf("Predict: %v", err)
	}
	return r
}

const sample = `integer count;
string  greeting = "hello";

integer add(integer a, integer b)
{
    return a + b;
}

default
{
    state_entry()
    {
        count = 0;
        llOwnerSay(greeting);
    }
}
`

// The breakdown names every element the script declares, once, and the total is
// the sum of the parts -- which is the whole contract a caller reads a Report
// for.
func TestPredictBreaksDownEveryElement(t *testing.T) {
	r := predict(t, sample)

	if r.Path != "test.lsl" {
		t.Errorf("Path = %q, want test.lsl", r.Path)
	}
	// "global.ctor" is the one-time globals overhead, so two variables give
	// three entries.
	wantGlobals := []string{"global.ctor", "count", "greeting"}
	if got := names(r.Globals); !equal(got, wantGlobals) {
		t.Errorf("globals = %v, want %v", got, wantGlobals)
	}
	if got := names(r.Functions); !equal(got, []string{"add"}) {
		t.Errorf("functions = %v, want [add]", got)
	}
	if got := names(r.Events); !equal(got, []string{"default.state_entry"}) {
		t.Errorf("events = %v, want [default.state_entry]", got)
	}
	for _, it := range append(append(r.Globals, r.Functions...), r.Events...) {
		if it.Bytes <= 0 {
			t.Errorf("%s %s = %d bytes, want positive", it.Kind, it.Name, it.Bytes)
		}
	}
	// "hello" is five UTF-16 code units, 2*5 + 2 in the user-string heap -- but
	// it initializes a GLOBAL, so those 12 bytes are inside GlobalsCode and not
	// in the element heap.  A literal in a function still lands in Strings; that
	// is TestPredictInternsRepeatedLiterals, whose scripts declare no globals.
	if r.Strings != 0 {
		t.Errorf("Strings = %d, want 0 -- the only literal initializes a global", r.Strings)
	}
	// The globals are deliberately absent: their per-element figures are
	// reported for the itemization but superseded by GlobalsCode, and adding
	// GlobalBytes() here is exactly the double count this arithmetic avoids.
	sum := r.FunctionBytes() + r.EventBytes() + r.Strings
	if r.Total != sum {
		t.Errorf("Total = %d, want %d (functions + events + strings)", r.Total, sum)
	}
}

// A second copy of a literal the script already has costs nothing: identical
// literals intern to one blob, which is why the string heap is reported per
// script and not per element.
func TestPredictInternsRepeatedLiterals(t *testing.T) {
	one := predict(t, `default { state_entry() { llOwnerSay("hello"); } }`)
	two := predict(t, `default { state_entry() { llOwnerSay("hello"); llOwnerSay("hello"); } }`)
	if one.Strings != two.Strings {
		t.Errorf("Strings = %d with one occurrence, %d with two; want equal", one.Strings, two.Strings)
	}
	if two.Total <= one.Total {
		t.Errorf("Total = %d for two calls, %d for one; the second call still costs code", two.Total, one.Total)
	}
}

// A bigger function costs more than a smaller one -- the least a size predictor
// can be asked for, and the check that catches a breakdown wired to a constant.
func TestPredictGrowsWithTheFunction(t *testing.T) {
	small := predict(t, `integer f(integer a) { return a; }
default { state_entry() { } }
`)
	large := predict(t, `integer f(integer a) { integer i; for (i = 0; i < a; ++i) { a = a + i * 3; } return a; }
default { state_entry() { } }
`)
	if small.FunctionBytes() >= large.FunctionBytes() {
		t.Errorf("functions = %d small, %d large; want the loop to cost more",
			small.FunctionBytes(), large.FunctionBytes())
	}
}

// The eLSL extensions are refused rather than lowered: this package answers
// "what will Second Life charge for this script", and a script Second Life
// cannot compile has no such answer.
func TestPredictRefusesELSL(t *testing.T) {
	_, err := codesize.Predict("test.lsl", []byte("$const integer X = 3;\ndefault { state_entry() { } }\n"),
		&codesize.Options{Definitions: testDefs(t)})
	if err == nil {
		t.Fatal("Predict accepted an eLSL script under standard mode")
	}
	var errs *codesize.Errors
	if !errors.As(err, &errs) {
		t.Fatalf("err = %T, want *codesize.Errors", err)
	}
	if len(errs.List) == 0 {
		t.Fatal("Errors carries no diagnostics")
	}
	if !strings.Contains(err.Error(), "standard mode") {
		t.Errorf("err = %q, want it to name standard mode", err)
	}
}

// A source with no state is a fragment, not a script: Second Life refuses it,
// so a size for it would be a size for something that cannot run.
func TestPredictRefusesAFragment(t *testing.T) {
	_, err := codesize.Predict("test.lsl", []byte("integer x;\n"),
		&codesize.Options{Definitions: testDefs(t)})
	if err == nil {
		t.Fatal("Predict accepted a source with no state")
	}
	if !strings.Contains(err.Error(), "no states defined") {
		t.Errorf("err = %q, want it to say no states are defined", err)
	}
}

// Nothing the optimizer would do to the script may change the answer: what is
// costed is the program as written, because that is the one Second Life gets.
func TestPredictDoesNotOptimize(t *testing.T) {
	r := predict(t, `unused() { }
default { state_entry() { } }
`)
	if got := names(r.Functions); !equal(got, []string{"unused"}) {
		t.Errorf("functions = %v, want [unused] -- an unreferenced function must still be costed", got)
	}
}

// Print lines up its three sections in one column and ends each with a
// subtotal, so a report can be read down rather than across.
func TestPrint(t *testing.T) {
	var b bytes.Buffer
	r := predict(t, sample)
	if err := r.Print(&b, codesize.PrintOptions{}); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"test.lsl", "Globals:", "Functions:", "Events:", "add",
		"globals", "per-script overhead", "blocks of 512", "llGetUsedMemory"} {
		if !strings.Contains(out, want) {
			t.Errorf("Print output missing %q:\n%s", want, out)
		}
	}
	// Every figure ends in the same column, in all three sections and in the
	// total: that shared column is what makes the report readable downwards.
	figure := regexp.MustCompile(`^ +([0-9]+)  \S`)
	column := -1
	lines := 0
	for _, line := range strings.Split(out, "\n") {
		m := figure.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		lines++
		end := strings.Index(line, m[1]) + len(m[1])
		if column == -1 {
			column = end
		} else if end != column {
			t.Errorf("figure ends at column %d on %q, want %d:\n%s", end, line, column, out)
		}
	}
	// globals(3) + functions(1) + events(1) + 3 subtotals + strings, then the
	// six-line prediction: by-element, globals, overhead, code, blocks, heap,
	// reading.
	if want := 16; lines != want {
		t.Errorf("printed %d figure lines, want %d:\n%s", lines, want, out)
	}
}

// --sort orders each section largest first without disturbing the Report the
// caller holds, which is still in source order after printing.
func TestPrintSortBySize(t *testing.T) {
	var b bytes.Buffer
	r := predict(t, sample)
	before := names(r.Globals)
	if err := r.Print(&b, codesize.PrintOptions{SortBySize: true}); err != nil {
		t.Fatal(err)
	}
	last := 1 << 30
	for _, line := range strings.Split(b.String(), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 || f[1] == "globals" {
			continue
		}
		n := atoi(f[0])
		if n < 0 {
			continue
		}
		if n > last {
			t.Errorf("sorted output rises at %q:\n%s", line, b.String())
		}
		last = n
		if f[1] == "greeting" {
			break
		}
	}
	if got := names(r.Globals); !equal(got, before) {
		t.Errorf("globals = %v after printing, want %v -- Print must not reorder the caller's slices", got, before)
	}
}

// SummaryOnly drops the elements and keeps the arithmetic.
func TestPrintSummaryOnly(t *testing.T) {
	var b bytes.Buffer
	r := predict(t, sample)
	if err := r.Print(&b, codesize.PrintOptions{SummaryOnly: true}); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if strings.Contains(out, "add") || strings.Contains(out, "Globals:") {
		t.Errorf("summary shows elements:\n%s", out)
	}
	for _, want := range []string{"globals", "functions", "events", "strings", "llGetUsedMemory"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q:\n%s", want, out)
		}
	}
}

// The prediction is the block-rounded code plus the heap, and the heap is what
// makes a global visible in a reading where a small function is not.  Both
// halves are measured in script.SLMemory; this checks the package hands them
// back consistently.
//
// The three-way sum is the part that earns its keep.  When the globals moved to
// the whole-declaration model, Code stopped containing the per-element globals
// charge but Total still carried it, and the printed column silently stopped
// adding up -- 8038 + 3125 shown over a rule against a total of 10815.  The
// assertion is written as the arithmetic the report PRINTS, so a term that
// leaves one side has to leave the other.
func TestPredictReportsTheUsedMemoryPrediction(t *testing.T) {
	r := predict(t, sample)
	if r.Code != r.Total+r.GlobalsCode+r.Overhead {
		t.Errorf("Code = %d, want Total(%d) + GlobalsCode(%d) + Overhead(%d)",
			r.Code, r.Total, r.GlobalsCode, r.Overhead)
	}
	if want := (r.Code + 511) / 512; r.Blocks != want {
		t.Errorf("Blocks = %d, want %d", r.Blocks, want)
	}
	if want := r.Blocks*512 + r.Heap; r.UsedMemory != want {
		t.Errorf("UsedMemory = %d, want %d", r.UsedMemory, want)
	}
	if r.Heap <= r.GlobalHeap {
		t.Errorf("Heap = %d, GlobalHeap = %d -- every script carries a base heap",
			r.Heap, r.GlobalHeap)
	}
	if got := r.Imports; len(got) != 1 || got[0] != "llOwnerSay" {
		t.Errorf("Imports = %v, want [llOwnerSay]", got)
	}
}

// A global moves the prediction by its heap alone -- eight bytes for an integer
// -- while an unreferenced leaf function moves it by a whole block or by
// nothing.  This asymmetry is the whole reason the two halves are modeled
// separately, so it is worth a test that would fail if they were merged.
func TestPredictGlobalMovesTheReadingAndAFunctionMayNot(t *testing.T) {
	bare := predict(t, "default { state_entry() { } }")
	global := predict(t, "integer g;\ndefault { state_entry() { } }")
	fn := predict(t, "uf() { }\ndefault { state_entry() { } }")

	if d := global.UsedMemory - bare.UsedMemory; d != 8 {
		t.Errorf("one integer global changed the prediction by %d, want 8", d)
	}
	if d := fn.UsedMemory - bare.UsedMemory; d%512 != 0 {
		t.Errorf("an unreferenced function changed the prediction by %d, "+
			"which is not a whole number of blocks", d)
	}
}

func names(items []codesize.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Name)
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	if s == "" {
		return -1
	}
	return n
}
