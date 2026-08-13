package script

// Tests for the script-wide user-string-heap term of the CIL cost model
// (cilStringHeapBytes / cilStringHeap, C61).
//
// The measured facts these encode, from the LOCAL/autobench-survey
// share-literal series (autobench copy mode) and the S17 re-measurement:
//
//   - identical literals INTERN: n occurrences of one literal cost what one
//     costs, so the term is per DISTINCT literal per SCRIPT;
//   - a distinct literal costs 2*units + 2, exact at 4 and at 32 characters.
//
// The unit is the UTF-16 code unit, which the (ASCII-only) measurements cannot
// distinguish from the character; that half comes from the storage format --
// see the cilStringHeapBytes doc comment.

import (
	"strings"
	"testing"
)

func TestCILStringHeapBytes(t *testing.T) {
	for _, c := range []struct {
		s    string
		want int
		why  string
	}{
		{"", 0, "#US always holds the empty blob at offset 0"},
		{"A", 4, "2*1 + 2"},
		{"AAAA", 10, "measured: survey P02 minus P01"},
		{strings.Repeat("A", 32), 66, "measured: survey P04 minus P03"},
		{strings.Repeat("A", 63), 128, "last length with a 1-byte prefix"},
		{strings.Repeat("A", 64), 131, "blob 129 needs a 2-byte prefix"},
		// Multi-byte source characters: charged per UTF-16 CODE UNIT.
		{"\u00e9", 4, "U+00E9 is one BMP code unit"},
		{"\u65e5\u672c", 6, "two BMP code units, 3 UTF-8 bytes each"},
		{"\U0001f600", 6, "non-BMP: a surrogate PAIR, two code units"},
	} {
		if got := cilStringHeapBytes(c.s); got != c.want {
			t.Errorf("cilStringHeapBytes(%q) = %d, want %d (%s)", c.s, got, c.want, c.why)
		}
	}
}

// cilScriptStrings parses src and returns the script-wide user-string bytes.
func cilScriptStrings(t *testing.T, src string) int {
	t.Helper()
	return cilParseScript(t, src).CILScriptCost().UserStrings
}

// TestCILStringHeapInterns is the property the term exists to model: repeating
// a literal is free, and only the DISTINCT set is charged.
func TestCILStringHeapInterns(t *testing.T) {
	one := cilScriptStrings(t, `default { state_entry() { llOwnerSay("hello"); } }`)
	if want := cilStringHeapBytes("hello"); one != want {
		t.Fatalf("one literal: got %d, want %d", one, want)
	}
	three := cilScriptStrings(t, `default { state_entry() {
		llOwnerSay("hello"); llOwnerSay("hello"); llOwnerSay("hello"); } }`)
	if three != one {
		t.Errorf("three copies of one literal: got %d, want %d (identical literals intern)", three, one)
	}
	distinct := cilScriptStrings(t, `default { state_entry() {
		llOwnerSay("helloA"); llOwnerSay("helloB"); llOwnerSay("helloC"); } }`)
	if want := 3 * cilStringHeapBytes("helloA"); distinct != want {
		t.Errorf("three distinct literals: got %d, want %d", distinct, want)
	}
}

// TestCILStringHeapEmpty: `ldstr ""` points at the heap's built-in empty blob,
// so a script whose only literals are empty pays nothing for storage.
func TestCILStringHeapEmpty(t *testing.T) {
	got := cilScriptStrings(t, `default { state_entry() { llOwnerSay(""); llOwnerSay(""); } }`)
	if got != 0 {
		t.Errorf("empty literals: got %d, want 0", got)
	}
}

// TestCILStringHeapDistinctIsDecoded: the interning key is the DECODED value,
// not the source spelling.  A `\t` in a literal is four spaces in SL (C56), so
// "\t" and "    " are one blob of four code units, not two blobs.
func TestCILStringHeapDistinctIsDecoded(t *testing.T) {
	tabOnly := cilScriptStrings(t, `default { state_entry() { llOwnerSay("\t"); } }`)
	if want := cilStringHeapBytes("    "); tabOnly != want {
		t.Fatalf(`"\t" alone: got %d, want %d (a tab decodes to four spaces)`, tabOnly, want)
	}
	both := cilScriptStrings(t, `default { state_entry() { llOwnerSay("\t"); llOwnerSay("    "); } }`)
	if both != tabOnly {
		t.Errorf(`"\t" and four spaces: got %d, want %d (same decoded value, one blob)`, both, tabOnly)
	}
}

// TestCILStringHeapMultibyteScript: a multi-byte source character reaches the
// script-wide term as UTF-16 code units, not as UTF-8 bytes.
func TestCILStringHeapMultibyteScript(t *testing.T) {
	got := cilScriptStrings(t, "default { state_entry() { llOwnerSay(\"\u65e5\u672c\"); } }")
	if want := 6; got != want {
		t.Errorf("two BMP multi-byte characters: got %d, want %d", got, want)
	}
}

// TestCILStringHeapCountsGlobalInits: a literal in a global initializer is
// emitted and must be charged; the initializer is walked from CILScriptCost's
// global branch, not from any function body.
func TestCILStringHeapCountsGlobalInits(t *testing.T) {
	got := cilScriptStrings(t, `string g = "hello"; default { state_entry() { llOwnerSay(g); } }`)
	if want := cilStringHeapBytes("hello"); got != want {
		t.Errorf("global initializer literal: got %d, want %d", got, want)
	}
}

// TestCILFunctionCostIgnoresLiteralLength is the other half of the C61 ruling:
// the per-FUNCTION model charges the ldstr and nothing else, so literal length
// cannot move an inline decision.  If this ever fails, the storage term has
// leaked into CILFunctionCost and shouldAutoInline is being biased against
// string-heavy helpers.
func TestCILFunctionCostIgnoresLiteralLength(t *testing.T) {
	short := cilParseScript(t, `f(){ string x; x = "AAAA"; } default { state_entry() { f(); } }`)
	long := cilParseScript(t, `f(){ string x; x = "`+strings.Repeat("A", 32)+`"; } default { state_entry() { f(); } }`)
	a := CILFunctionCost(short, cilFindFunction(short, "f"))
	b := CILFunctionCost(long, cilFindFunction(long, "f"))
	if a.RuntimeBytes != b.RuntimeBytes || a.CodeSize != b.CodeSize {
		t.Errorf("literal length changed the per-function cost: 4-char %+v vs 32-char %+v", a, b)
	}
}
