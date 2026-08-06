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
// The reproducer is a chain of globals in REVERSE declaration order --
// `integer vN = v(N-1) + 1; ... integer v0 = 1;`.  Out-of-order global
// initializers are a documented eLSL feature (README.md, "both declared later"),
// and the chain folds away completely: at 10 links the whole script compiles to
// `llOwnerSay("11")`.  But the constant table is filled in declaration order and
// the dependencies run against it, so each iteration of the first loop resolves
// exactly one more link.  The limit is reached at 48 links.  That linear
// convergence is a defect of its own -- filed separately, because it is about
// how the folds propagate and not about what the loop does when it gives up,
// which is what this file covers.

// reverseGlobalChain builds a script whose first optimize loop needs n + 3
// iterations to converge.
func reverseGlobalChain(n int) string {
	var b strings.Builder
	for i := n; i >= 1; i-- {
		fmt.Fprintf(&b, "integer v%d = v%d + 1;\n", i, i-1)
	}
	b.WriteString("integer v0 = 1;\n")
	fmt.Fprintf(&b, "default { state_entry() { llOwnerSay((string)v%d); } }\n", n)
	return b.String()
}

// TestOptimizeLoopConverges is the control: a chain just under the limit still
// compiles, and compiles to the fully folded answer.  Without it a fix that
// simply refused every long chain would pass the test below.
func TestOptimizeLoopConverges(t *testing.T) {
	var out bytes.Buffer
	r := New(nil).Parse(&out, "chain.lsl", []byte(reverseGlobalChain(40)))
	if r.Fatal {
		t.Fatalf("a 40-link chain should still converge: %v", r.Errors)
	}
	if got := r.Script.String(); !strings.Contains(got, `llOwnerSay("41")`) {
		t.Errorf("chain did not fold to its constant; output was:\n%s", got)
	}
}

// TestOptimizeLoopDoesNotConverge drives the give-up arm.  What it asserts is
// what a user meets: a REPORTED diagnostic rather than a panic, naming the loop,
// naming the script, and naming a remedy that works.
func TestOptimizeLoopDoesNotConverge(t *testing.T) {
	var out bytes.Buffer
	// A panic here fails the test by itself; that is the point.  The arm used to
	// raise panic("looping"), which nothing in this package recovers.
	r := New(nil).Parse(&out, "chain.lsl", []byte(reverseGlobalChain(80)))
	// Fatal, not merely reported: it is what makes cmd/elslc exit 1 and print no
	// script.  A warning here would emit a tree that may still be carrying an
	// un-lowered eLSL construct; see loopDidNotConverge.
	if !r.Fatal {
		t.Fatalf("an 80-link chain converged, or the diagnostic is not fatal, so "+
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
	src := "#pragma no-optimize\n" + reverseGlobalChain(80)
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
