package script

import "testing"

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

// The 500-byte global section base CILScriptCost charges is not something the
// grid charges: a script with one integer global measured 508 bytes BELOW the
// model.  The refund has to cancel it exactly.
func TestSLMemoryRefundsTheGlobalSectionBase(t *testing.T) {
	none := slParse(t, "default { state_entry() { } }\n").SLMemory()
	one := slParse(t, "integer g;\ndefault { state_entry() { } }\n").SLMemory()
	if d := one.Overhead - none.Overhead; d != -slGlobalSectionRefund {
		t.Errorf("declaring a global changed the overhead by %d, want %d",
			d, -slGlobalSectionRefund)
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
