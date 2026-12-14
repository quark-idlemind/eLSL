package script

// The walk-count tests.  See walkcount.go for what a walk is and Result.WalkCount
// for the definition a consumer reads.
//
// TestWalkCensus is a REPORT -- it prints the per-pass breakdown and asserts
// nothing -- and is off unless -walk-census is given, because the attribution it
// needs is not concurrency-safe and so has to compile serially.  Run it with
//
//	go test ./script -run TestWalkCensus -walk-census -v
//
// The other two tests here assert, and run always.

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

var walkCensusFlag = flag.Bool("walk-census", false,
	"report whole-tree AST walks per pass (TestWalkCensus); implies a serial compile")

// censusScript is a representative script rather than a small one: it has
// globals, a function, a loop, a branch, a second state and a state change, so
// every arm of the pipeline that walks conditionally has something to find.
const censusScript = `
integer count;
string  name = "probe";
integer twice(integer n) { return n + n; }
default {
    state_entry() {
        integer i;
        for (i = 0; i < 4; ++i) {
            if (i & 1) { count += twice(i); } else { count -= i; }
        }
        llOwnerSay(name + ": " + (string)count);
        state two;
    }
}
state two {
    state_entry() { llOwnerSay("two"); }
}
`

// censusCompile compiles src with per-pass attribution on and returns both the
// breakdown and the Result, so a test can check that the shipped total and the
// counted total are the same number.
func censusCompile(t *testing.T, name, src string, pragmas []string) (*passCensus, Result) {
	t.Helper()
	prev := startWalkCensus()
	defer func() { walkCensus = prev }()
	p := New(nil)
	p.Pragmas = pragmas
	var out bytes.Buffer
	r := p.Parse(&out, name, []byte(src))
	return stopWalkCensus(prev), r
}

// reportWalks prints a counter as a total plus a per-pass table.
func reportWalks(t *testing.T, label string, w *passCensus, compiles int) {
	t.Helper()
	names, counts := w.ByPass()
	var b strings.Builder
	fmt.Fprintf(&b, "%s:\n", label)
	if compiles > 1 {
		fmt.Fprintf(&b, "  %d whole-tree walks over %d compiles (%d per compile)\n",
			w.Total(), compiles, w.Total()/compiles)
	} else {
		fmt.Fprintf(&b, "  %d whole-tree walks\n", w.Total())
	}
	for i, n := range names {
		fmt.Fprintf(&b, "  %7d  %s\n", counts[i], n)
	}
	t.Log(b.String())
}

func TestWalkCensus(t *testing.T) {
	if !*walkCensusFlag {
		t.Skip("pass -walk-census to run the walk census (it compiles serially)")
	}
	// The census is of the compile a USER gets, which runs CheckYY at the
	// coarse points only; the suite forces the per-pass check on.
	defer withoutVerifyTree(t)()

	// 1.  One representative script, optimized and not.  The no-optimize
	//     figure is the floor: what Translate and the required lowerings cost
	//     before a single optimizer pass runs.
	w, _ := censusCompile(t, "census.lsl", censusScript, nil)
	reportWalks(t, "representative script, optimized", w, 1)
	w, _ = censusCompile(t, "census.lsl", censusScript, []string{"no-optimize"})
	reportWalks(t, "representative script, #pragma no-optimize", w, 1)

	// 2.  The whole test_cases corpus, aggregated.  One script cannot exercise
	//     a pass that only fires on what it does not contain; 300-odd can.
	total := NewWalkCounterForCorpus()
	compiles := 0
	forEachCorpusCase(t, func(name, src string) {
		w, _ := censusCompile(t, name, src, nil)
		total.Add(w)
		compiles++
	})
	if compiles == 0 {
		t.Fatal("no corpus compiles measured")
	}
	reportWalks(t, "test_cases corpus", total, compiles)
}

// NewWalkCounterForCorpus returns an empty counter to aggregate into.
func NewWalkCounterForCorpus() *passCensus { return &passCensus{byPass: map[string]int{}} }

// forEachCorpusCase calls fn with the input of every runnable case in
// test_cases/.
func forEachCorpusCase(t *testing.T, fn func(name, src string)) {
	t.Helper()
	fd, err := os.Open("test_cases")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fd.Readdirnames(-1)
	fd.Close()
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	for _, name := range names {
		if !strings.HasPrefix(name, "test") {
			continue
		}
		data, err := os.ReadFile("test_cases/" + name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		cases, err := DecodeTest(data)
		if err != nil {
			continue // TestNoDeadTestFiles reports decode errors
		}
		for _, tc := range cases {
			if tc.Skip || tc.Input == "" {
				continue
			}
			fn(name, tc.Input)
		}
	}
}

// TestWalkCountIsCounted is the guard on the instrument: one that silently
// counts nothing reports a fine-looking zero, and every conclusion drawn from it
// -- including a maintainer's decision not to merge two passes -- is wrong.
//
// It pins the three properties Result.WalkCount promises: that the hook is
// reached at all, that it counts TRAVERSALS and not nodes, and that the number
// in Result is the number that was counted.
func TestWalkCountIsCounted(t *testing.T) {
	w, r := censusCompile(t, "count.lsl", censusScript, nil)
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture did not compile: %v", r.Errors)
	}
	if r.WalkCount != r.Script.WalkCount {
		t.Errorf("Result.WalkCount = %d but the tree says %d; the shipped number is not "+
			"the counted one", r.WalkCount, r.Script.WalkCount)
	}
	// The census sees every Script.Walk in the process, which includes the
	// verify-output guard's own tree -- so it must be at least this compile's
	// own count, and a census SMALLER than the tree's count means the
	// attribution is missing walks the increment saw.
	if w.Total() < r.WalkCount {
		t.Errorf("the census counted %d walks but this tree alone made %d; attribution "+
			"is missing walks", w.Total(), r.WalkCount)
	}
	if r.WalkCount < 10 {
		t.Errorf("a full compile reports %d whole-tree walks; the hook is not being "+
			"reached and every number it produces is wrong", r.WalkCount)
	}
	names, _ := w.ByPass()
	if len(names) < 5 {
		t.Errorf("walks were charged to only %d passes (%v); attribution is broken",
			len(names), names)
	}

	// One explicit walk is one count -- not one per node, and not zero.  This
	// is what pins the hook to Script.Walk rather than to every node's Walk.
	prev := startWalkCensus()
	nodes := 0
	r.Script.Walk(DepthFirst, nil, func(Node, []Node, int) bool { nodes++; return true })
	one := stopWalkCensus(prev)
	if nodes < 20 {
		t.Fatalf("the walk visited %d nodes; the fixture is not a tree", nodes)
	}
	if one.Total() != 1 {
		t.Errorf("one Script.Walk over %d nodes counted %d walks, want 1: the counter is "+
			"counting nodes, not traversals", nodes, one.Total())
	}
	if walkCensus != nil {
		t.Error("stopWalkCensus left attribution on")
	}
}

// TestWalkCountMeasuresThePipelineNotTheProgram gives the metric teeth without
// pinning a magic number.
//
// A walk count that has to be edited every time a pass is added tells a reader
// nothing and gets rubber-stamped; the number that IS worth asserting is the one
// that follows from how the pipeline is built:
//
//	Nearly every pass is one traversal of the whole program, so the count is a
//	property of the PIPELINE and not of the program.  Give the compiler eight
//	times as much code and it does the same passes over a bigger tree -- more
//	work per walk, not more walks.
//
// So: an 8x larger program must not cost 8x the walks.  The bound is 2x, which
// is loose on purpose -- Optimize1 and the inliner run to a fixpoint and a
// bigger program can legitimately need another round or two -- and still fails
// hard on the thing worth catching, which is a pass that walks the tree once per
// function, per state or per global instead of once per compile.  That is the
// shape that turns a compile quadratic in its own source, and it is invisible in
// wall time on a 20-line test case.
//
// It also fails if a later pass starts a whole-tree walk from inside another
// pass's per-node callback, which is the same defect wearing a different hat.
func TestWalkCountMeasuresThePipelineNotTheProgram(t *testing.T) {
	one := New(nil)
	var out bytes.Buffer
	small := one.Parse(&out, "small.lsl", []byte(censusScript))
	if small.Fatal {
		t.Fatalf("fixture did not compile: %v", small.Errors)
	}

	// Eight copies of the same shapes, renamed apart so it is a legal script
	// with 8x the globals, functions, states and statements.
	var b strings.Builder
	for i := 0; i < 8; i++ {
		b.WriteString(fmt.Sprintf(`
integer count%d;
string  name%d = "probe";
integer twice%d(integer n) { return n + n; }
`, i, i, i))
	}
	b.WriteString("default {\n    state_entry() {\n        integer i;\n")
	for i := 0; i < 8; i++ {
		b.WriteString(fmt.Sprintf(`
        for (i = 0; i < 4; ++i) {
            if (i & 1) { count%d += twice%d(i); } else { count%d -= i; }
        }
        llOwnerSay(name%d + ": " + (string)count%d);
`, i, i, i, i, i))
	}
	b.WriteString("        state two;\n    }\n}\n")
	for i := 0; i < 8; i++ {
		b.WriteString(fmt.Sprintf("state s%d { state_entry() { llOwnerSay(\"%d\"); } }\n", i, i))
	}
	b.WriteString("state two { state_entry() { llOwnerSay(\"two\"); } }\n")

	out.Reset()
	big := New(nil).Parse(&out, "big.lsl", []byte(b.String()))
	if big.Fatal {
		t.Fatalf("8x fixture did not compile: %v", big.Errors)
	}

	if small.WalkCount == 0 || big.WalkCount == 0 {
		t.Fatalf("walks not counted: small=%d big=%d", small.WalkCount, big.WalkCount)
	}
	// The 8x program must be bigger in the way the test assumes, or the bound
	// below is satisfied by a fixture that never grew.
	if len(b.String()) < 4*len(censusScript) {
		t.Fatalf("the 8x fixture is only %d bytes against %d; it is not 8x anything",
			len(b.String()), len(censusScript))
	}
	if big.WalkCount > 2*small.WalkCount {
		t.Errorf("8x the program cost %d whole-tree walks against %d for 1x (%.1fx).\n"+
			"Walks are meant to be a property of the pipeline, not of the program: some "+
			"pass is now walking the whole tree once per function, state or global "+
			"rather than once per compile, which makes a compile quadratic in its own "+
			"source.", big.WalkCount, small.WalkCount,
			float64(big.WalkCount)/float64(small.WalkCount))
	}
	t.Logf("1x: %d whole-tree walks; 8x: %d (%.2fx)",
		small.WalkCount, big.WalkCount, float64(big.WalkCount)/float64(small.WalkCount))
}

// TestWalkCountIsHistoryNotStructure guards the two decisions about what
// WalkCount is: it is HISTORY -- what happened to this node -- and not part of
// the program.  Both follow from that, and neither is guarded by anything else
// in the suite (verified: making Clone copy the count leaves every other test
// green).
//
//	Clone starts at zero.  A fresh node has no history.  The alternative --
//	splitting the count between original and clone -- leaves neither figure
//	true, decays if a tree is cloned repeatedly, and makes the number depend on
//	how many clones happened, which would defeat the whole point of asserting
//	on it.
//
//	Compare ignores it.  Two structurally identical trees are the same program
//	however often either was walked.  This one IS reachable from the suite --
//	TestNoTokenPasteWhenSpaceStripped fails with "WalkCount: 201 != 169" if the
//	exclusion is dropped -- but it fails there as a confusing token-paste
//	report, so say it plainly here too.
func TestWalkCountIsHistoryNotStructure(t *testing.T) {
	p := New(nil)
	var out bytes.Buffer
	r := p.Parse(&out, "history.lsl", []byte(censusScript))
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture did not compile: %v", r.Errors)
	}
	before := r.Script.WalkCount
	if before == 0 {
		t.Fatal("the compile counted no walks; there is no history to test")
	}

	clone, ok := r.Script.Clone().(*Script)
	if !ok {
		t.Fatalf("Script.Clone returned %T", r.Script.Clone())
	}
	if clone.WalkCount != 0 {
		t.Errorf("a clone starts with WalkCount = %d, want 0: a fresh node has never "+
			"been walked, and carrying the original's count over makes the number "+
			"depend on how often the tree was copied rather than on how often it was "+
			"walked", clone.WalkCount)
	}
	if r.Script.WalkCount != before {
		t.Errorf("cloning changed the original's count from %d to %d; the count is a "+
			"fact about walking and nothing else must move it", before, r.Script.WalkCount)
	}

	// Structurally identical, historically not: Compare must not mention the
	// count.  It is checked by name rather than by "no diffs at all" because
	// Clone and the printer already disagree about a trailing newline inside a
	// block, which has nothing to do with this and is not this test's business.
	if d := walkCountDiffs(r.Script.Compare(clone)); len(d) != 0 {
		t.Errorf("a clone compares unequal to its original on the walk count: %v\n"+
			"A walk count is not part of the program; comparing it makes two identical "+
			"trees differ because one of them was walked.", d)
	}

	// And it must stay that way once the two have different histories.
	r.Script.Walk(DepthFirst, nil, func(Node, []Node, int) bool { return true })
	if r.Script.WalkCount != before+1 {
		t.Errorf("a walk moved the count from %d to %d, want %d",
			before, r.Script.WalkCount, before+1)
	}
	if d := walkCountDiffs(r.Script.Compare(clone)); len(d) != 0 {
		t.Errorf("walking one of two identical trees made them compare unequal: %v", d)
	}
}

// walkCountDiffs picks the walk-count entries out of a Compare result.
func walkCountDiffs(diffs []string) (out []string) {
	for _, d := range diffs {
		if strings.Contains(d, "WalkCount") {
			out = append(out, d)
		}
	}
	return out
}

// TestWalkCountThroughTheInterface is the first consumer of WalkCounter, and
// exists to prove the interface is usable for what it is for: reaching the count
// while walking, without naming a concrete node type.
//
// It also pins the nil case.  A parse that fails before building a tree returns
// a typed nil -- (*Script)(nil) inside a non-nil Node -- which passes `n == nil`
// and would be dereferenced by the generated accessor.  Every compile with a
// syntax error goes through here.
func TestWalkCountThroughTheInterface(t *testing.T) {
	p := New(nil)
	var out bytes.Buffer
	r := p.Parse(&out, "iface.lsl", []byte(censusScript))
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture did not compile: %v", r.Errors)
	}

	// The count reached through the interface is the count in Result.
	var n Node = r.Script
	wc, ok := n.(WalkCounter)
	if !ok {
		t.Fatalf("%T does not implement WalkCounter; the generated accessor is missing "+
			"and a caller cannot ask for the count without a type switch", n)
	}
	if wc.GetWalkCount() != r.WalkCount {
		t.Errorf("GetWalkCount() = %d but Result.WalkCount = %d", wc.GetWalkCount(), r.WalkCount)
	}

	// Walking to find the counting nodes -- the shape T28 will use -- finds the
	// script and, today, nothing else.  This is a report, not a bound: a second
	// type opting in must not fail a test that has nothing to do with it.
	counters := 0
	r.Script.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if _, ok := n.(WalkCounter); ok {
			counters++
		}
		return true
	})
	if counters == 0 {
		t.Error("walking the tree found no WalkCounter at all; per-node reporting " +
			"through this interface would find nothing")
	}
	t.Logf("%d node(s) in the tree count their walks", counters)

	// A tree that was never built must answer 0, not panic.
	out.Reset()
	bad := New(nil).Parse(&out, "bad.lsl", []byte("default { state_entry() { "))
	if !bad.Fatal {
		t.Fatal("the malformed fixture compiled; it cannot test the no-tree path")
	}
	if bad.WalkCount != 0 {
		t.Errorf("a compile that built no tree reports %d walks, want 0", bad.WalkCount)
	}
}
