package script

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// The globals-heap rule is the half of a reading that is exact: 53 live probes
// on 2026-08-25 fitted it with no residual at all, so these are equalities and
// not tolerances.  Each row is a measured heap delta over a script declaring no
// globals (which reads 292).
func TestSLGlobalHeapMatchesTheMeasurements(t *testing.T) {
	for _, tt := range []struct {
		name  string
		decls string
		want  int
	}{
		// A scalar takes a 4-byte slot and the slot block is handed out in
		// 8-byte granules, which is why one integer and two cost the same.
		{"one integer", "integer a;", 8},
		{"two integers", "integer a; integer b;", 8},
		{"three integers", "integer a; integer b; integer c;", 16},
		{"eight integers", "integer a;integer b;integer c;integer d;" +
			"integer e;integer f;integer g;integer h;", 32},
		{"one float", "float a;", 8},
		// An uninitialised key measures the same as an integer, so it is a null
		// reference rather than an empty string.
		{"one key", "key a;", 8},
		// Vectors and rotations are stored inline: 12 and 16 bytes, the total
		// still rounded up to eight.
		{"one vector", "vector a;", 16},
		{"two vectors", "vector a; vector b;", 24},
		{"one rotation", "rotation a;", 16},
		{"two rotations", "rotation a; rotation b;", 32},
		// A string and a list are references, so they cost a slot AND an object.
		{"one string", "string a;", 22},
		{"two strings", "string a; string b;", 36},
		{"one list", "list a;", 44},
		{"five lists", "list a;list b;list c;list d;list e;", 204},
		// Mixtures are additive in the objects and shared in the slot block.
		{"vector rotation list", "vector a; rotation b; list c;", 68},
		{"sample.lsl's globals", "integer a;integer b;integer c;integer d;" +
			"integer e;integer f;integer g;integer h;" +
			"float i; list j; list k; string l;", 134},
		// An initialised string carries its characters at two bytes each.
		{"initialised string", `string a = "abcdefghij";`, 42},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := slParse(t, tt.decls+"\ndefault { state_entry() { } }\n")
			if got := s.slGlobalHeap(); got != tt.want {
				t.Errorf("slGlobalHeap = %d, want %d", got, tt.want)
			}
		})
	}
}

// A reading is code rounded up to whole blocks PLUS a heap that is not rounded.
// The two halves have to stay separate: adding a global must move the answer by
// its heap alone, and adding code must move it in whole blocks or not at all.
func TestSLMemorySplitsBlocksFromHeap(t *testing.T) {
	bare := slParse(t, "default { state_entry() { } }\n").SLMemory()
	if bare.Heap != slBaseHeap {
		t.Errorf("bare heap = %d, want %d", bare.Heap, slBaseHeap)
	}
	if bare.Used != bare.Blocks*slBlock+bare.Heap {
		t.Errorf("Used = %d, want %d*%d + %d", bare.Used, bare.Blocks, slBlock, bare.Heap)
	}

	withGlobal := slParse(t, "integer g;\ndefault { state_entry() { } }\n").SLMemory()
	if d := withGlobal.Used - bare.Used; d != 8 {
		t.Errorf("one integer global moved the prediction by %d, want 8 -- a global "+
			"is heap, and heap is not block-rounded", d)
	}

	// An unreferenced leaf function is code.  It must not move the heap, and it
	// must move the prediction by a whole block or not at all.
	withFunc := slParse(t, "uf() { }\ndefault { state_entry() { } }\n").SLMemory()
	if withFunc.Heap != bare.Heap {
		t.Errorf("a function moved the heap from %d to %d", bare.Heap, withFunc.Heap)
	}
	if d := withFunc.Used - bare.Used; d%slBlock != 0 {
		t.Errorf("a function moved the prediction by %d, which is not a whole "+
			"number of %d-byte blocks", d, slBlock)
	}
}

// Globals are priced by the v3 model (slglobals.go), and everything
// CILScriptCost charges for them -- the per-field items, the 500-byte .ctor
// base, the initializer literals' string heap -- is removed from the CIL
// total at the source.  Nothing global-related flows through Overhead at
// all, so declaring a global must leave it exactly alone; the old test here
// asserted the -500 refund dance that this replaced.
func TestSLMemoryGlobalsBypassOverhead(t *testing.T) {
	none := slParse(t, "default { state_entry() { } }\n").SLMemory()
	one := slParse(t, "integer g;\ndefault { state_entry() { } }\n").SLMemory()
	if d := one.Overhead - none.Overhead; d != 0 {
		t.Errorf("declaring a global changed the overhead by %d, want 0 -- "+
			"globals are the v3 model's, not Overhead's", d)
	}
	if d := one.CIL - none.CIL; d != 0 {
		t.Errorf("declaring a global changed the (globals-stripped) CIL total "+
			"by %d, want 0", d)
	}
}

// Imports are per DISTINCT library function, not per call site: the name is
// stored once per assembly and the sites are free.
func TestSLMemoryImportsAreDistinct(t *testing.T) {
	one := slParse(t, `default { state_entry() { llOwnerSay("a"); } }`)
	twice := slParse(t, `default { state_entry() { llOwnerSay("a"); llOwnerSay("b"); } }`)
	two := slParse(t, `default { state_entry() { llOwnerSay("a"); llResetTime(); } }`)
	if got := len(one.SLMemory().Imports); got != 1 {
		t.Errorf("one call -> %d imports, want 1", got)
	}
	if got := len(twice.SLMemory().Imports); got != 1 {
		t.Errorf("two calls of one function -> %d imports, want 1", got)
	}
	if got := len(two.SLMemory().Imports); got != 2 {
		t.Errorf("calls of two functions -> %d imports, want 2", got)
	}
	// A user function is not an import: it has a declaration of its own, which
	// the CIL model already charges for.
	user := slParse(t, "uf() { }\ndefault { state_entry() { uf(); } }\n")
	if got := len(user.SLMemory().Imports); got != 0 {
		t.Errorf("a user call -> %d imports, want 0", got)
	}
}

// The end-to-end anchor: two whole scripts read live on Agni on 2026-08-25,
// neither of which the constants were fitted to.  If a change to the cost model
// moves either of these, it has moved the answer this package exists to give.
func TestSLMemoryAgainstLiveReadings(t *testing.T) {
	const trivial = `default {
    state_entry() {
        llOwnerSay("Used Memory: " + (string)llGetUsedMemory());
        llOwnerSay("DONE");
        return;
    }
}
`
	if got := slParse(t, trivial).SLMemory().Used; got != 3364 {
		t.Errorf("trivial script predicted %d, measured live at 3364", got)
	}
}

// slParse compiles src the way codesize.Predict does -- standard LSL, no
// optimization -- and fails the test if it does not compile.
// Four uninitialised int locals cost 4 bytes of overhead that CILFunctionCost
// does not charge.  Measured live 2026-08-25 (r4-decl4 vs r0-none).
// A frame's local slots cost a 4-byte STAIRCASE beyond what BodySize charges,
// not a flat byte each: 4*ceil((k-1)/4), the same sawtooth C89 measured.  Rows
// are byte-exact live readings from 2026-08-25.
func TestSLMemoryLocalStaircase(t *testing.T) {
	for _, tt := range []struct{ k, want int }{
		{0, 0}, {1, 0}, {2, 4}, {3, 4}, {4, 4},
		{5, 4}, {6, 8}, {8, 8}, {9, 8}, {10, 12}, {40, 40},
	} {
		if got := slLocalFrameCost(tt.k); got != tt.want {
			t.Errorf("slLocalFrameCost(%d) = %d, want %d", tt.k, got, tt.want)
		}
	}

	decls := func(k int) string {
		out := ""
		for i := 0; i < k; i++ {
			out += fmt.Sprintf("integer v%d; ", i)
		}
		return "f(){ " + out + "}\ndefault { state_entry() { } }\n"
	}
	// slLocalCost directly, not Overhead: Overhead also carries the body term,
	// which moves with the statement count and would swamp the staircase.
	none := slParse(t, decls(0)).slLocalCost()
	for _, k := range []int{1, 2, 4, 8, 40} {
		got := slParse(t, decls(k)).slLocalCost() - none
		if want := slLocalFrameCost(k); got != want {
			t.Errorf("%d locals changed overhead by %d, want %d", k, got, want)
		}
	}

	// The staircase is PER FRAME.  Twenty functions of two locals pay twenty
	// steps; one function of forty pays one run of the staircase, and they are
	// not the same number.
	spread, one := "", "g(){ "
	for i := 0; i < 20; i++ {
		spread += fmt.Sprintf("f%d(){ integer a; integer b; }\n", i)
	}
	for i := 0; i < 40; i++ {
		one += fmt.Sprintf("integer v%d; ", i)
	}
	tail := "default { state_entry() { } }\n"
	a := slParse(t, spread+tail).slLocalCost()
	b := slParse(t, one+"}\n"+tail).slLocalCost()
	if want := 20 * slLocalFrameCost(2); a != want {
		t.Errorf("twenty two-local frames cost %d, want %d", a, want)
	}
	if a <= b {
		t.Errorf("twenty small frames cost %d and one big one %d; the staircase "+
			"is per frame, so the spread must cost more", a, b)
	}
}

func slParse(t *testing.T, src string) *Script {
	t.Helper()
	p := New(nil)
	p.Pragmas = []string{"standard", "no-optimize"}
	r := p.Parse(discard{}, "test.lsl", []byte(src))
	if r.Fatal || r.Script == nil || len(r.Errors) > 0 {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	return r.Script
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

// The list rule, against the ladders measured on 2026-08-25.  A list is a
// backing array allocated at a CAPACITY -- the next power of two at or above
// the length, floored at four -- plus one boxed object per value-typed element
// and one string per distinct string value.
func TestSLListCapacity(t *testing.T) {
	for _, tt := range []struct{ n, want int }{
		{0, 0}, {1, 4}, {2, 4}, {3, 4}, {4, 4},
		{5, 8}, {8, 8}, {9, 16}, {16, 16}, {17, 32}, {128, 128}, {129, 256},
	} {
		if got := slListCapacity(tt.n); got != tt.want {
			t.Errorf("slListCapacity(%d) = %d, want %d", tt.n, got, tt.want)
		}
	}
}

func TestSLListElementHeap(t *testing.T) {
	empty := slParse(t, "list g;\ndefault { state_entry() { } }\n").slGlobalHeap()
	if empty != 44 {
		t.Fatalf("empty list heap = %d, want 44", empty)
	}
	for _, tt := range []struct {
		name string
		init string
		want int // bytes above the empty list
	}{
		// One integer and four integers cost the same: the array is allocated
		// at a capacity of four either way.  This is what a per-element average
		// cannot express, and it is where the old model was 12 bytes low.
		{"one integer", "[1]", 16 + 12},
		{"four integers", "[1, 2, 3, 4]", 16 + 4*12},
		{"five integers", "[1, 2, 3, 4, 5]", 32 + 5*12},
		{"four floats", "[1.0, 2.0, 3.0, 4.0]", 16 + 4*12},
		{"two vectors", "[<1,2,3>, <4,5,6>]", 16 + 2*20},
		{"two rotations", "[<1,2,3,4>, <5,6,7,8>]", 16 + 2*24},
		// A string element is not boxed: it costs its cell, and the string
		// once per distinct value.
		{"one string", `["abcd"]`, 16 + 14 + 8},
		{"four of one string", `["abcd", "abcd", "abcd", "abcd"]`, 16 + 14 + 8},
		{"four distinct strings", `["aaaa", "bbbb", "cccc", "dddd"]`, 16 + 4*(14+8)},
		{"one long string", `["aaaaaaaaaaaaaaaa"]`, 16 + 14 + 32},
		{"mixed", `[1, 2.0, <1,2,3>, <1,2,3,4>, "abcd"]`, 32 + 12 + 12 + 20 + 24 + 14 + 8},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := "list g = " + tt.init + ";\ndefault { state_entry() { } }\n"
			got := slParse(t, src).slGlobalHeap() - empty
			if got != tt.want {
				t.Errorf("%s cost %d above the empty list, want %d", tt.init, got, tt.want)
			}
		})
	}
}

// The ladders as whole-heap figures, so a change anywhere in the globals model
// has to reproduce the live readings and not merely the deltas.  Every row is
// `list g = [...]` read on Agni on 2026-08-25; the figure is the heap, which
// for these scripts is the reading modulo 512.
func TestSLListLaddersAgainstLiveReadings(t *testing.T) {
	rep := func(n int, elem func(int) string) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = elem(i)
		}
		return "list g = [" + strings.Join(parts, ", ") + "];\n" +
			"default { state_entry() { } }\n"
	}
	ints := func(i int) string { return strconv.Itoa(i + 1) }
	vecs := func(i int) string { return fmt.Sprintf("<%d.0, 2.0, 3.0>", i+1) }
	rots := func(i int) string { return fmt.Sprintf("<%d.0, 2.0, 3.0, 4.0>", i+1) }
	same := func(int) string { return `"abcd"` }
	dist := func(i int) string { return fmt.Sprintf(`"s%03d"`, i) }
	for _, tt := range []struct {
		name string
		src  string
		want int
	}{
		// The short end, where the capacity floor shows.
		{"1 integer", rep(1, ints), 364},
		{"2 integers", rep(2, ints), 376},
		{"4 integers", rep(4, ints), 400},
		{"5 integers", rep(5, ints), 428},
		{"1 vector", rep(1, vecs), 372},
		{"1 rotation", rep(1, rots), 376},
		// And the long end, where the per-element cost dominates.
		{"128 integers", rep(128, ints), 2384},
		{"128 vectors", rep(128, vecs), 3408},
		{"128 rotations", rep(128, rots), 3920},
		{"128 copies of one string", rep(128, same), 870},
		{"128 distinct strings", rep(128, dist), 3664},
		{"16 copies of one string", rep(16, same), 422},
		{"16 distinct strings", rep(16, dist), 752},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := slBaseHeap + slParse(t, tt.src).slGlobalHeap()
			if got != tt.want {
				t.Errorf("heap = %d, measured live at %d", got, tt.want)
			}
		})
	}
}

// Who shares a string literal with whom.  Measured 2026-08-25 over 127
// generated scripts carrying planted duplicates in all three shapes: only two
// LISTS naming one literal share the string it points at.
func TestSLSharedLiteralsAcrossGlobals(t *testing.T) {
	const lit = `"aaaaaaaaaaaaaaaa"` // sixteen characters: 14 + 32 = 46 a copy
	const one = 14 + 32

	heap := func(globals string) int {
		return slParse(t, globals+"default { state_entry() { } }\n").slGlobalHeap()
	}

	// Two lists naming it: one string between them.
	twoLists := heap("list a = [" + lit + "];\nlist b = [" + lit + "];\n")
	twoListsApart := heap("list a = [" + lit + "];\nlist b = [\"zzzzzzzzzzzzzzzz\"];\n")
	if d := twoListsApart - twoLists; d != one {
		t.Errorf("two lists sharing a literal saved %d, want %d -- lists intern "+
			"with each other", d, one)
	}

	// Two scalars naming it: two strings.  A scalar keeps its own copy.
	twoScalars := heap("string a = " + lit + ";\nstring b = " + lit + ";\n")
	twoScalarsApart := heap("string a = " + lit + ";\nstring b = \"zzzzzzzzzzzzzzzz\";\n")
	if twoScalars != twoScalarsApart {
		t.Errorf("two scalars sharing a literal cost %d and not sharing cost %d; "+
			"a scalar never interns", twoScalars, twoScalarsApart)
	}

	// A scalar and a list naming it: two strings, for the same reason.
	mixed := heap("string a = " + lit + ";\nlist b = [" + lit + "];\n")
	mixedApart := heap("string a = " + lit + ";\nlist b = [\"zzzzzzzzzzzzzzzz\"];\n")
	if mixed != mixedApart {
		t.Errorf("a scalar and a list sharing a literal cost %d and not sharing "+
			"cost %d; only lists intern", mixed, mixedApart)
	}

	// Three lists naming one literal hold one string between them; three lists
	// naming three literals hold three.  The difference is exactly two strings,
	// and nothing else about the three scripts differs.
	threeSame := heap("list a = [" + lit + "];\nlist b = [" + lit + "];\nlist c = [" + lit + "];\n")
	threeApart := heap(`list a = ["aaaaaaaaaaaaaaaa"];
list b = ["bbbbbbbbbbbbbbbb"];
list c = ["cccccccccccccccc"];
`)
	if d := threeApart - threeSame; d != 2*one {
		t.Errorf("three lists sharing one literal saved %d against three distinct, "+
			"want %d (two strings)", d, 2*one)
	}
}
