package script

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// Optimize's two fixpoint loops give up after optimizeLoopLimit iterations.
// Unlike breakSurvived and switchSurvived, that arm IS reachable, so it is
// driven by a real compile rather than pinned by an invariant.
//
// It is no longer driven by a script that fails to converge, because no such
// script is known any more.  Two were, in turn, and each was a DEFECT that got
// fixed: the scalar global chain `integer vN = v(N-1) + 1; ...`, refused at 48
// links until C64, and then the list form `list LN = L(N-1) + [1];`, refused at
// 48 as well until C79.  Both now converge in three iterations at any length,
// which is what TestGlobalConstChainConverges pins.  Each fix left this arm
// covered by nothing until the next person noticed, so the coverage no longer
// depends on a defect surviving: the test lowers the per-compile limit instead
// (LSLParse.loopLimit, see Script.loopLimit) and compiles a script that needs
// more iterations than the lowered budget.  Everything else about the arm --
// the loop, the script, the diagnostic, the recover -- is unchanged by that.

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

// listGlobalChain is the LIST form of the same chain, the shape that walked the
// first loop one link at a time until C79 -- constEval has no answer for a list,
// so the resolver C64 added had nothing to hand the propagation walk until it
// was taught to ask constListChain.  The read is a length so that the folded
// answer is the same one-number string the scalar chains produce.
func listGlobalChain(n int) string {
	var b strings.Builder
	for i := n; i >= 1; i-- {
		fmt.Fprintf(&b, "list L%d = L%d + [1];\n", i, i-1)
	}
	b.WriteString("list L0 = [1];\n")
	fmt.Fprintf(&b, "default { state_entry() { llOwnerSay((string)llGetListLength(L%d)); } }\n", n)
	return b.String()
}

// TestGlobalConstChainConverges is the C64 and C79 regression test.  What it
// pins is not that a long chain compiles -- that is what
// test-global-const-chain and test-global-list-chain do, with the VALUE checked
// against the simulator -- but that the iteration count does not GROW with the
// chain, in either declaration order and for either element type.  A 1:1 fix
// that merely moved the cliff would still fail here.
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
		{"list", listGlobalChain},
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

// loweredLoopLimit is the budget the two tests below compile under.  Two is the
// smallest value that still distinguishes the arm from an ordinary compile: a
// script that changes nothing converges in one iteration and a script that
// changes something in the first needs at least two, so a limit of 2 is reached
// only by a script that is still changing on its THIRD trip -- which the chains
// here, at three iterations, are.
const loweredLoopLimit = 2

// TestOptimizeLoopDoesNotConverge drives the give-up arm.  What it asserts is
// what a user meets: a REPORTED diagnostic rather than a panic, naming the loop,
// naming the script, and naming a remedy that works.
//
// The limit is lowered rather than the script made pathological; see the file
// comment for why there is no longer a script that fails to converge on its own.
func TestOptimizeLoopDoesNotConverge(t *testing.T) {
	// The control, and the reason the seam is honest: at the SHIPPED limit this
	// very script compiles.  Without this, a fix that made every long chain
	// refuse would still pass the assertions below.
	var ok bytes.Buffer
	if r := New(nil).Parse(&ok, "chain.lsl", []byte(listGlobalChain(80))); r.Fatal {
		t.Fatalf("the 80-link list chain should converge at the shipped limit "+
			"(C79); it did not: %v", r.Errors)
	}

	var out bytes.Buffer
	p := New(nil)
	p.loopLimit = loweredLoopLimit
	// A panic here fails the test by itself; that is the point.  The arm used to
	// raise panic("looping"), which nothing in this package recovers.
	r := p.Parse(&out, "chain.lsl", []byte(listGlobalChain(80)))
	// Fatal, not merely reported: it is what makes cmd/elslc exit 1 and print no
	// script.  A warning here would emit a tree that may still be carrying an
	// un-lowered eLSL construct; see loopDidNotConverge.
	if !r.Fatal {
		t.Fatalf("a chain that takes more than %d iterations compiled under a "+
			"limit of %d, or the diagnostic is not fatal, so the limit was not "+
			"reached and this test no longer covers the arm.  Errors: %v",
			loweredLoopLimit, loweredLoopLimit, r.Errors)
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
	// The limit the message quotes has to be the one that was applied, or the
	// reader is told the compiler gave up after a number of iterations it did
	// not run.
	if !strings.Contains(got.Message, fmt.Sprintf("after %d iterations", loweredLoopLimit)) {
		t.Errorf("message %q does not carry the limit that was applied", got.Message)
	}
	// The pass counts are what tell a maintainer which loop ran away.
	if !strings.Contains(got.Message, fmt.Sprintf("%d pass(es)", loweredLoopLimit+1)) {
		t.Errorf("message %q does not carry the first loop's pass count", got.Message)
	}
}

// TestOptimizeLoopLimitDefaults pins the shipped value the seam falls back to,
// so a stray override -- or a Script built without a lexer -- cannot quietly
// change how much headroom a real compile gets.
func TestOptimizeLoopLimitDefaults(t *testing.T) {
	var out bytes.Buffer
	r := New(nil).Parse(&out, "chain.lsl", []byte(listGlobalChain(4)))
	if r.Fatal || r.Script == nil {
		t.Fatalf("the control script did not compile: %v", r.Errors)
	}
	if got := r.Script.loopLimit(); got != optimizeLoopLimit {
		t.Errorf("a compile with no override allows %d iterations, want %d",
			got, optimizeLoopLimit)
	}
	if got := (&Script{}).loopLimit(); got != optimizeLoopLimit {
		t.Errorf("a lexer-less Script allows %d iterations, want %d",
			got, optimizeLoopLimit)
	}
}

// TestOptimizeLoopLimitIsNoOptEscape pins the remedy the message names.  A
// message that recommends something that does not work is worse than one that
// recommends nothing.
func TestOptimizeLoopLimitIsNoOptEscape(t *testing.T) {
	var out bytes.Buffer
	src := "#pragma no-optimize\n" + listGlobalChain(80)
	// Same lowered limit as the test above, so this is the same compile the
	// message was printed for, with the remedy applied and nothing else changed.
	p := New(nil)
	p.loopLimit = loweredLoopLimit
	r := p.Parse(&out, "chain.lsl", []byte(src))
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
