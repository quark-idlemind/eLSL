package script

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// Optimize's two fixpoint loops give up after optimizeLoopLimit iterations.
// Unlike breakSurvived and switchSurvived, that arm IS reachable, so it is
// tested from source rather than pinned by an invariant.
//
// The reproducer used to be a chain of SCALAR globals in reverse declaration
// order -- `integer vN = v(N-1) + 1; ... integer v0 = 1;`.  That shape needed
// n + 3 iterations and was refused at 48 links, which was C64, and it converges
// in 3 whatever its length now (see TestGlobalConstChainConverges).  The
// reproducer here is the LIST form of the same idea, `list LN = L(N-1) + [1];`,
// which still costs n + 2 iterations and is refused at 49: constEval does not
// materialize a folded list -- its Binop arm returns an Int/Float/String,
// Vector or Rotation and nothing else -- so the resolver C64 added has no value
// to hand the propagation walk, and the chain still advances one link per
// iteration through Rewrite's list machinery alone.  Making it fold would
// change the emitted form of ordinary constant list expressions, which is a
// separate question from the one this file covers: what the loop does when it
// does give up.

// reverseGlobalChain builds a scalar global chain in reverse declaration order.
// It converges in a constant number of iterations; see
// TestGlobalConstChainConverges.
func reverseGlobalChain(n int) string {
	var b strings.Builder
	for i := n; i >= 1; i-- {
		fmt.Fprintf(&b, "integer v%d = v%d + 1;\n", i, i-1)
	}
	b.WriteString("integer v0 = 1;\n")
	fmt.Fprintf(&b, "default { state_entry() { llOwnerSay((string)v%d); } }\n", n)
	return b.String()
}

// forwardGlobalChain is the same chain in declaration order -- the shape a
// dependency SORT of the globals would produce.  It was no faster than the
// reverse one (n + 3 iterations, refused at 48 links), which is why C64 was
// fixed by resolving the dependencies rather than by reordering them.
func forwardGlobalChain(n int) string {
	var b strings.Builder
	b.WriteString("integer v0 = 1;\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "integer v%d = v%d + 1;\n", i, i-1)
	}
	fmt.Fprintf(&b, "default { state_entry() { llOwnerSay((string)v%d); } }\n", n)
	return b.String()
}

// listGlobalChain builds the chain that still walks the first loop one link at
// a time, and so still reaches optimizeLoopLimit.
func listGlobalChain(n int) string {
	var b strings.Builder
	for i := n; i >= 1; i-- {
		fmt.Fprintf(&b, "list L%d = L%d + [1];\n", i, i-1)
	}
	b.WriteString("list L0 = [1];\n")
	fmt.Fprintf(&b, "default { state_entry() { llOwnerSay(llList2CSV(L%d)); } }\n", n)
	return b.String()
}

// TestGlobalConstChainConverges is the C64 regression test.  What it pins is
// not that a long chain compiles -- that is what test-global-const-chain does, with
// the VALUE checked against the simulator -- but that the iteration count does
// not GROW with the chain, in either declaration order.  A 1:1 fix that merely
// moved the cliff would still fail here.
func TestGlobalConstChainConverges(t *testing.T) {
	// The deepest script in the whole ./script suite takes 8 iterations of the
	// first loop and the src.lsl corpus peaks at 6, so a bound of 8 is generous
	// for a script that has nothing in it but the chain, and is nowhere near
	// optimizeLoopLimit -- a linear fix that raised the limit would not pass it.
	const bound = 8
	for _, chain := range []struct {
		name string
		gen  func(int) string
	}{
		{"reverse", reverseGlobalChain},
		{"forward", forwardGlobalChain},
	} {
		for _, n := range []int{10, 48, 80, 200} {
			var out bytes.Buffer
			r := New(nil).Parse(&out, "chain.lsl", []byte(chain.gen(n)))
			if r.Fatal {
				t.Fatalf("%s chain of %d did not compile: %v", chain.name, n, r.Errors)
			}
			want := fmt.Sprintf("llOwnerSay(%q)", fmt.Sprint(n+1))
			if got := r.Script.String(); !strings.Contains(got, want) {
				t.Errorf("%s chain of %d did not fold to %s; output was:\n%s",
					chain.name, n, want, got)
			}
			if r.Passes1 > bound {
				t.Errorf("%s chain of %d took %d iterations of loop 1, want <= %d: "+
					"the count is growing with the chain again",
					chain.name, n, r.Passes1, bound)
			}
		}
	}
}

// TestOptimizeLoopDoesNotConverge drives the give-up arm.  What it asserts is
// what a user meets: a REPORTED diagnostic rather than a panic, naming the loop,
// naming the script, and naming a remedy that works.
func TestOptimizeLoopDoesNotConverge(t *testing.T) {
	var out bytes.Buffer
	// A panic here fails the test by itself; that is the point.  The arm used to
	// raise panic("looping"), which nothing in this package recovers.
	r := New(nil).Parse(&out, "chain.lsl", []byte(listGlobalChain(80)))
	// Fatal, not merely reported: it is what makes cmd/elslc exit 1 and print no
	// script.  A warning here would emit a tree that may still be carrying an
	// un-lowered eLSL construct; see loopDidNotConverge.
	if !r.Fatal {
		t.Fatalf("an 80-link list chain converged, or the diagnostic is not fatal, so "+
			"the limit was not reached and this test no longer covers the arm.  "+
			"Errors: %v", r.Errors)
	}
	var got *Error
	for i := range r.Errors {
		if r.Errors[i].Code == E7044 {
			got = &r.Errors[i]
		}
	}
	if got == nil {
		t.Fatalf("no E7044 among %v", r.Errors)
	}
	if got.File != "chain.lsl" {
		t.Errorf("diagnostic names file %q, not the script being compiled", got.File)
	}
	// The three things the old panic did not say, and the one the reader acts on.
	for _, want := range []string{"loop 1", "did not converge", "--noopt", "compiler bug"} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("message %q does not mention %q", got.Message, want)
		}
	}
	// The pass counts are what tell a maintainer which loop ran away.
	if !strings.Contains(got.Message, fmt.Sprintf("%d pass(es)", optimizeLoopLimit+1)) {
		t.Errorf("message %q does not carry the first loop's pass count", got.Message)
	}
}

// TestOptimizeLoopLimitIsNoOptEscape pins the remedy the message names.  A
// message that recommends something that does not work is worse than one that
// recommends nothing.
func TestOptimizeLoopLimitIsNoOptEscape(t *testing.T) {
	var out bytes.Buffer
	src := "#pragma no-optimize\n" + listGlobalChain(80)
	r := New(nil).Parse(&out, "chain.lsl", []byte(src))
	if r.Fatal {
		t.Fatalf("--noopt is the remedy E7044 names, and it failed: %v", r.Errors)
	}
	if r.Script == nil {
		t.Fatal("no script came back under no-optimize")
	}
	if got := r.Script.String(); !strings.Contains(got, "state_entry") {
		t.Errorf("no script was emitted under no-optimize:\n%s", got)
	}
}
