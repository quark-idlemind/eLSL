package simulator_test

// Abort is the only way out of a script that will not come back.  Everything
// here is about the difference between "stop when you next get the chance"
// and "stop now", which is the difference between a caller with a deadline
// getting an answer and hanging.

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

// abortable compiles src, starts it on a goroutine of its own, and hands back
// the sim and a channel that closes when Drain returns.  A test that got this
// wrong would hang rather than fail, so every caller waits on the channel with
// a bound and says so.
func abortable(t *testing.T, src string, out *bytes.Buffer) (*simulator.Sim, <-chan struct{}) {
	t.Helper()
	var mu sync.Mutex
	sim := simulator.New(mustParse(t, src), nil, &lockedWriter{mu: &mu, w: out})
	sim.Prim.Scripts = []*simulator.Sim{sim}
	done := make(chan struct{})
	go func() {
		defer close(done)
		sim.Drain("default")
	}()
	return sim, done
}

// lockedWriter guards the buffer a test reads while the script is still
// writing to it.  Without it the assertions race the interpreter and -race
// fails the build for a reason that has nothing to do with what is being
// tested.
type lockedWriter struct {
	mu *sync.Mutex
	w  *bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func (l *lockedWriter) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.String()
}

// TestAbortEndsALoopThatNeverWould: without this the simulator has no answer
// to `while (TRUE);' at all.  Stop only takes effect between events and a
// runaway never finishes the one it is in, so anything driving the simulator
// on somebody else's deadline -- a daemon serving script.v1, elslsim run over
// a script from outside -- could only leak the goroutine and lie about the
// result.
func TestAbortEndsALoopThatNeverWould(t *testing.T) {
	// An EMPTY body, which is the case the statement check alone does not
	// reach and the shape a runaway usually has.  The optimizer will empty
	// out a body whose work is dead anyway, so a loop with something in it
	// would not have proved the harder half.
	var buf bytes.Buffer
	sim, done := abortable(t, `default { state_entry() {
		llOwnerSay("looping");
		while (TRUE);
		llOwnerSay("never");
	} }`, &buf)

	// The script has to be INSIDE the loop before the abort, or the test
	// would pass by aborting a script that had not started.
	waitFor(t, func() bool { return strings.Contains(readBuf(sim, &buf), "looping") })
	sim.Abort()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Abort did not end a loop that never would; the goroutine is still spinning")
	}
	if !sim.Aborted() {
		t.Error("the run was cut short but Aborted() says it finished")
	}
	if got := readBuf(sim, &buf); strings.Contains(got, "never") {
		t.Errorf("the statement after the loop ran anyway:\n%s", got)
	}
}

// TestAbortLeavesWhatTheScriptAlreadySaid: a run that was cut short is still
// a result.  A caller reporting a timeout wants the lines heard so far --
// half a transcript says where the script got to, and throwing it away turns
// every timeout into the same empty answer.
func TestAbortLeavesWhatTheScriptAlreadySaid(t *testing.T) {
	var buf bytes.Buffer
	sim, done := abortable(t, `default { state_entry() {
		llOwnerSay("first");
		llOwnerSay("second");
		while (TRUE) { integer i = 1; }
	} }`, &buf)
	waitFor(t, func() bool { return strings.Contains(readBuf(sim, &buf), "second") })
	sim.Abort()
	<-done

	got := readBuf(sim, &buf)
	if !strings.Contains(got, "first") || !strings.Contains(got, "second") {
		t.Errorf("the abort lost what the script had already said:\n%s", got)
	}
}

// TestAbortAfterTheScriptFinishedIsNotAnAbort: every deadline races the run it
// bounds, and a script that finished a millisecond before the timer fired
// finished.  Reporting it as abandoned would make a caller distrust its own
// successful runs.
func TestAbortAfterTheScriptFinishedIsNotAnAbort(t *testing.T) {
	sim := simulator.New(mustParse(t, `default { state_entry() { llOwnerSay("done"); } }`), nil, &bytes.Buffer{})
	sim.Prim.Scripts = []*simulator.Sim{sim}
	sim.Drain("default")

	sim.Abort()
	if sim.Aborted() {
		t.Error("a script that had already finished was reported as abandoned")
	}
}

// TestAbortIsNotCaughtByTheScript: the signal unwinds through the same
// recover sites LSL's own control flow uses.  If a loop's break handler or a
// function call swallowed it the script would carry on with the abort flag
// still set, aborting again at every statement -- forward progress, forever.
func TestAbortIsNotCaughtByTheScript(t *testing.T) {
	var buf bytes.Buffer
	sim, done := abortable(t, `
	integer spin() {
		while (TRUE) { integer i = 1; }
		return 0;
	}
	default { state_entry() {
		llOwnerSay("calling");
		spin();
		llOwnerSay("returned");
	} }`, &buf)
	waitFor(t, func() bool { return strings.Contains(readBuf(sim, &buf), "calling") })
	sim.Abort()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("an abort inside a function call never reached the event handler")
	}
	if got := readBuf(sim, &buf); strings.Contains(got, "returned") {
		t.Errorf("the call returned normally from an aborted function:\n%s", got)
	}
}

// TestUnabortedRunsAreUnchanged: the check runs before every statement of
// every script in the process, so the one thing that must not change is what
// a script does when nobody aborts it.
func TestUnabortedRunsAreUnchanged(t *testing.T) {
	got := runScript(t, `
	integer add(integer a, integer b) { return a + b; }
	default { state_entry() {
		integer i;
		integer total;
		for (i = 0; i < 5; i++) {
			if (i == 2) jump skip;
			total = add(total, i);
			@skip;
		}
		llOwnerSay((string)total);
	} }`)
	if got != "8" {
		t.Errorf("ordinary control flow changed under the abort check: got %q, want %q", got, "8")
	}
}

func readBuf(sim *simulator.Sim, buf *bytes.Buffer) string {
	if l, ok := sim.Out.(*lockedWriter); ok {
		return l.String()
	}
	return buf.String()
}

// waitFor polls until cond holds, and fails rather than hanging if it never
// does.  A millisecond of polling is cheaper than a channel the interpreter
// would have to be taught to signal on.
func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the script never got as far as the test needed it to")
}

// TestRunawayRecursionIsStoppedBeforeItTakesTheProcessDown: a runaway LOOP
// merely hangs, and Abort is the answer to that.  A runaway RECURSION is
// worse: it exhausts the goroutine's Go stack, and a Go stack overflow is a
// fatal runtime error no recover() can catch.  Without a bound,
//
//	integer f(integer n) { return f(n + 1); }
//
// kills the whole process -- measured, by sending exactly that to elslrund,
// which died and took every other caller's run with it.  A run-time error is
// the right answer and the one Second Life gives.
//
// Unoptimized, and that is not a detail: the optimizer rewrites a self tail
// call into `@L; ++n; jump L;', which is a runaway LOOP and Abort's problem
// rather than this one.  So the recursion this guards against is what an
// interpreter running what it was handed sees -- which is what elslrund
// does, deliberately.
func TestRunawayRecursionIsStoppedBeforeItTakesTheProcessDown(t *testing.T) {
	p := script.New(nil)
	p.Pragmas = []string{"no-optimize"}
	r := p.Parse(&bytes.Buffer{}, "recursion.lsl", []byte(`
	integer f(integer n) { return f(n + 1); }
	default { state_entry() { llOwnerSay((string)f(0)); } }`))
	if r.Fatal || r.Script == nil || r.Script.Failed {
		t.Fatalf("the recursive script did not compile: %v", r.Errors)
	}

	var caught any
	func() {
		defer func() { caught = recover() }()
		sim := simulator.New(r.Script, nil, &bytes.Buffer{})
		sim.Prim.Scripts = []*simulator.Sim{sim}
		sim.Drain("default")
	}()
	if caught == nil {
		t.Fatal("unbounded recursion ran to completion; it should have been stopped")
	}
	if s, _ := caught.(string); !strings.Contains(s, "call stack too deep") {
		t.Errorf("unbounded recursion raised %v, which does not say the stack ran out", caught)
	}
}

// TestOrdinaryRecursionIsNotStopped: the bound is a guard rail, and a guard
// rail that a real script can hit is a bug.  Nothing anybody writes recurses
// thousands deep, but plenty recurses tens.
func TestOrdinaryRecursionIsNotStopped(t *testing.T) {
	got := runScript(t, `
	integer sum(integer n) { if (n <= 0) return 0; return n + sum(n - 1); }
	default { state_entry() { llOwnerSay((string)sum(100)); } }`)
	if got != "5050" {
		t.Errorf("a hundred-deep recursion gave %q, want %q", got, "5050")
	}
}
