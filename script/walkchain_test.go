package script

import (
	"bytes"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// The ancestor chain's pre-sizing.  See walkchain.go for the protocol and for
// where chainCap's value comes from.
//
// Nothing here is about what a walk COMPUTES -- the whole suite covers that, and
// a broken chainAppend would fail it loudly.  What these cases pin is the thing
// the suite cannot see: how much garbage a walk makes.  A regression to plain
// `append` leaves every test green and puts the allocations straight back.

// TestChainAppendGrowsOnceAtTheRoot pins the three cases chainAppend has to get
// right, in the order they occur during a walk.
func TestChainAppendGrowsOnceAtTheRoot(t *testing.T) {
	n1, n2 := &IntConstant{Val: 1}, &IntConstant{Val: 2}

	// The root: a nil chain comes back holding one node, sized so nothing
	// below has to grow it again.
	root := chainAppend(nil, n1)
	if len(root) != 1 || root[0] != Node(n1) {
		t.Fatalf("chainAppend(nil, n) = %v, want the one node", root)
	}
	if cap(root) != chainCap {
		t.Errorf("the root chain has capacity %d, want %d: every node below it "+
			"will grow the slice again, which is the allocation this exists to "+
			"remove", cap(root), chainCap)
	}

	// Every node below: no reallocation, so the child's chain shares the
	// root's array.  Checked by identity of the backing array rather than by
	// capacity, because that is the property that costs nothing.
	child := chainAppend(root, n2)
	if len(child) != 2 || child[1] != Node(n2) {
		t.Fatalf("chainAppend(root, n) = %v, want both nodes", child)
	}
	if &child[0] != &root[0] {
		t.Errorf("appending to a pre-sized chain reallocated; the pre-sizing is " +
			"not being reused by the children it exists for")
	}
	// ... and the parent's own view is untouched, which is the whole safety
	// argument: a node only requires chain[0:len] to hold still.
	if len(root) != 1 || root[0] != Node(n1) {
		t.Errorf("a child's append changed its parent's chain to %v", root)
	}

	// A caller that starts a walk from a chain of its own (types_util.go does,
	// twice) gets the same treatment -- and its slice must NOT be written
	// through, since chainAppend has to copy to grow it.
	own := []Node{n1}
	got := chainAppend(own, n2)
	if cap(got) != chainCap {
		t.Errorf("a caller-supplied chain was not pre-sized: capacity %d, want %d",
			cap(got), chainCap)
	}
	if len(own) != 1 || own[0] != Node(n1) || &got[0] == &own[0] {
		t.Errorf("chainAppend wrote through a caller's own slice: %v", own)
	}
}

// TestWalkAllocatesTheChainOnce is the case that would have caught the original
// defect, and the one that stops it coming back.
//
// With a plain `append`, the chain is grown from nothing on EVERY branch,
// because the slice travels down the tree rather than being kept: a node whose
// inherited chain has len == cap allocates, and so does each of its siblings.
// The result is an allocation for every node at depth 1, 2, 4, 8, 16 ... which
// on a real AST is most of the tree, paid on all ~130 walks of a compile.
//
// A walk with a callback that allocates nothing should therefore cost ONE
// allocation, not one per branch.  The bound is 4 rather than 1 to leave room
// for whatever the runtime does around the closure; the number to beat is in
// the hundreds.
func TestWalkAllocatesTheChainOnce(t *testing.T) {
	// A wide tree rather than the census fixture: the allocation being measured
	// is one per BRANCH, so a script with many siblings at the depths where the
	// old growth sequence reallocated is what makes the two worlds far apart.
	var src strings.Builder
	src.WriteString("integer count;\ndefault {\n    state_entry() {\n        integer i;\n")
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&src, `        for (i = 0; i < 4; ++i) {
            if (i & 1) { count += i * %d; } else { count -= i + %d; }
        }
        llOwnerSay("%d: " + (string)count);
`, i+2, i+3, i)
	}
	src.WriteString("    }\n}\n")

	var out bytes.Buffer
	r := New(nil).Parse(&out, "chain.lsl", []byte(src.String()))
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture did not compile: %v", r.Errors)
	}

	nodes := 0
	r.Script.Walk(DepthFirst, nil, func(Node, []Node, int) bool { nodes++; return true })
	if nodes < 300 {
		t.Fatalf("the fixture has %d nodes; too few for this to measure anything", nodes)
	}

	got := testing.AllocsPerRun(50, func() {
		r.Script.Walk(DepthFirst, nil, func(Node, []Node, int) bool { return true })
	})
	if got > 4 {
		t.Errorf("one walk over %d nodes made %.0f allocations, want the single "+
			"pre-sized chain.  The chain is being grown from nothing on every "+
			"branch again -- see chainCap.", nodes, got)
	}
	t.Logf("%d nodes, %.1f allocations per walk", nodes, got)
}

// TestChainPreSizeIsNotOversized is the other side of chainCap, and it exists
// because nothing else in the suite has an opinion about the constant being too
// BIG.  Every test above gets greener as the capacity rises -- fewer
// allocations, more headroom -- so a well-meant "make it 4096, then nothing
// ever regrows" would pass them all while putting 32KB of garbage on every one
// of a compile's ~130 walks.
//
// Bytes rather than allocation COUNT, since that is the quantity the mistake
// moves: one allocation of 32KB counts the same as one of 512 bytes.  And bytes
// are not a proxy here, they are the cost: make() zeroes the whole capacity, so
// a walk pays memclr on chainCap*16 bytes whether the depth uses them or not --
// which is why raising the constant to 512 costs 14% of a corpus compile for
// 0.06% fewer allocations (the table at chainCap).
//
// THE BOUND IS AN ABSOLUTE NUMBER ON PURPOSE.  Deriving it from chainCap -- say
// `per > 2*chainCap*16` -- reads like the tidier test and disarms it completely:
// it would then scale with whatever constant it is handed, and pass at 4096 as
// happily as at 64.  A test whose expectation moves with the value under test
// has no opinion about that value.  2048 is calibrated so that the NEXT doubling
// fails (128 measures 2304), and it was mutation-checked at 128, 256 and 512.
func TestChainPreSizeIsNotOversized(t *testing.T) {
	var out bytes.Buffer
	r := New(nil).Parse(&out, "size.lsl", []byte(censusScript))
	if r.Fatal || r.Script == nil {
		t.Fatalf("fixture did not compile: %v", r.Errors)
	}
	walk := func() {
		r.Script.Walk(DepthFirst, nil, func(Node, []Node, int) bool { return true })
	}
	walk() // warm: the first walk of a tree can touch lazily-built state

	const runs = 500
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := 0; i < runs; i++ {
		walk()
	}
	runtime.ReadMemStats(&after)

	per := (after.TotalAlloc - before.TotalAlloc) / runs
	t.Logf("%d bytes allocated per walk (chainCap %d Nodes = %d bytes)",
		per, chainCap, chainCap*16)
	// One pre-sized chain is chainCap interface values, i.e. 1KB, which the
	// allocator rounds to 1152 bytes.  2KB leaves room for that rounding and
	// for a chain that legitimately grows once, and is an order of magnitude
	// below what an oversized constant costs.
	if per > 2048 {
		t.Errorf("a walk allocates %d bytes.  The ancestor chain is meant to be one "+
			"modest allocation per walk, and there are on the order of 130 walks in "+
			"a compile -- either chainCap is far too large or the chain is being "+
			"grown per branch again.", per)
	}
}

// TestChainCapCoversTheCorpus keeps the constant honest against the code it is
// sized for.  chainCap was picked from a measurement over two script corpora
// (walkchain.go records the distribution), and the criterion was NOT "no script
// is deeper" -- one is 1074 deep -- but "the overwhelming majority never grow
// the chain at all".  A deep script costs a handful of extra allocations down
// one spine; sizing for it would cost every script an 8KB allocation per walk.
//
// So this asserts the criterion that was actually used.  It fails if the AST
// gets systematically deeper (a lowering that wraps every statement in two more
// nodes) or if someone lowers chainCap, and it does NOT fail merely because a
// case is unusually deep -- which is not a defect and must not read as one.
//
// It measures each case's FINAL tree, a lower bound on what the pipeline saw,
// and over the LARGEST cases only.  Compiling all 1,659 of them costs 35s --
// most of a second full corpus run for a slow-moving property -- and depth
// follows size closely enough that the sample finds the same maximum the whole
// corpus does (74, test-cover-reorder-sep-cost, checked both ways).
func TestChainCapCoversTheCorpus(t *testing.T) {
	type source struct{ name, src string }
	var all []source
	forEachCorpusCase(t, func(name, src string) {
		all = append(all, source{name, src})
	})
	sort.Slice(all, func(i, j int) bool { return len(all[i].src) > len(all[j].src) })
	if len(all) > 200 {
		all = all[:200]
	}

	deepest, where, over, compiles := 0, "", 0, 0
	for _, c := range all {
		name, src := c.name, c.src
		var out bytes.Buffer
		r := New(nil).Parse(&out, name, []byte(src))
		if r.Fatal || r.Script == nil {
			continue
		}
		compiles++
		max := 0
		r.Script.Walk(DepthFirst, nil, func(_ Node, chain []Node, _ int) bool {
			if len(chain) > max {
				max = len(chain)
			}
			return true
		})
		if max > deepest {
			deepest, where = max, name
		}
		if max > chainCap {
			over++
		}
	}
	if compiles < 100 {
		t.Fatalf("only %d cases compiled; the corpus is not being read", compiles)
	}
	t.Logf("%d cases: deepest final-tree chain %d (%s), %d over chainCap = %d (%.1f%%)",
		compiles, deepest, where, over, chainCap, 100*float64(over)/float64(compiles))
	// The rate is measured over the DEEPEST end of the corpus, so 5% here is a
	// far tighter bound than 5% of everything would be.
	if over*20 > compiles {
		t.Errorf("%d of %d of the largest cases (%.1f%%) reach deeper than chainCap "+
			"= %d.  The "+
			"constant was measured against a tree where that was a handful of "+
			"outliers; at this rate the pre-sizing is being paid for and not used, "+
			"so re-measure it.", over, compiles,
			100*float64(over)/float64(compiles), chainCap)
	}
}
