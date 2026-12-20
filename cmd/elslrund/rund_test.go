package main

// What the contract means, checked against the thing that has to mean it.
//
// Everything here goes over a connection rather than calling the server's
// methods.  A pipe gives one with no port and no network, and what it keeps
// is everything above the socket: the messages are marshalled, the streams
// are HTTP/2 streams, and a caller that goes away has its server context
// cancelled and the server has to notice.  That last one is the whole reason
// a lease is a stream, and an in-process fake cannot fail it.  The argument
// is scripttest's and it was right.

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/quark-idlemind/elsl/script/definitions"
	"github.com/quark-idlemind/elsl/simulator"
	"github.com/quark-idlemind/slgo/proto/scriptv1"
)

// testDefs loads the LSL definitions once for the whole test binary.
//
// From the cache and never from the source, with an age no cache will ever
// exceed.  Tests must not reach the network: one that did would pass or fail
// on whether GitHub was up, and would quietly do so from a machine that is
// meant to be offline.  A missing cache is a skip and not a failure -- there
// is nothing wrong with the daemon when the definitions have never been
// fetched on this machine.
func testDefs(t *testing.T) *definitions.Definitions {
	t.Helper()
	defs := definitions.CheckCache(definitions.Cache, 100*365*24*time.Hour)
	if defs == nil {
		t.Skipf("no LSL definitions cached at %s; run elslc once to fetch them", definitions.Cache)
	}
	simulator.AddSimFunctions(defs)
	return defs
}

// dial starts a server on a pipe and hands back a client.  groups and size
// are the pool; the timeout unit is a millisecond, so a test of the timeout
// path costs a millisecond rather than the second the contract's smallest
// expressible timeout would otherwise cost.
func dial(t *testing.T, groups, size int) scriptv1.RunnerClient {
	t.Helper()
	s := newServer(testDefs(t), "test", groups, size)
	s.second = time.Millisecond

	lis := bufconn.Listen(1 << 20)
	g := grpc.NewServer()
	scriptv1.RegisterRunnerServer(g, s)
	go g.Serve(lis)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(); g.Stop() })
	return scriptv1.NewRunnerClient(conn)
}

// collect runs one script and gathers every event, in order.
func collect(t *testing.T, c scriptv1.RunnerClient, req *scriptv1.RunRequest) []*scriptv1.RunEvent {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stream, err := c.Run(ctx, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var events []*scriptv1.RunEvent
	for {
		ev, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return events
		}
		if err != nil {
			t.Fatalf("receiving run events: %v", err)
		}
		events = append(events, ev)
	}
}

// shape names each event by kind, so a test can say what order it wanted in
// one string instead of a dozen assertions.
func shape(events []*scriptv1.RunEvent) []string {
	var out []string
	for _, ev := range events {
		switch {
		case ev.GetCompiled() != nil:
			out = append(out, "compiled")
		case ev.GetLine() != nil:
			out = append(out, "line")
		case ev.GetFault() != nil:
			out = append(out, "fault")
		case ev.GetFinished() != nil:
			out = append(out, "finished")
		default:
			out = append(out, "?")
		}
	}
	return out
}

func lines(events []*scriptv1.RunEvent) []string {
	var out []string
	for _, ev := range events {
		if l := ev.GetLine(); l != nil {
			out = append(out, l.GetText())
		}
	}
	return out
}

func finished(t *testing.T, events []*scriptv1.RunEvent) *scriptv1.Finished {
	t.Helper()
	if len(events) == 0 {
		t.Fatal("a run sent no events at all; Finished comes last and always")
	}
	f := events[len(events)-1].GetFinished()
	if f == nil {
		t.Fatalf("the last event of a run was not Finished but %v", shape(events))
	}
	return f
}

func eq(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestARunSaysCompiledFirstThenItsLinesThenFinished: the order is the whole
// of what a caller is written against.  slbench decides whether anything
// ran from Compiled, whether to trust the transcript from Fault, and whether
// the script got to the end from Finished -- and it reads them as a stream,
// so an event out of order is read as the wrong answer to a different
// question rather than as a malformed message.
func TestARunSaysCompiledFirstThenItsLinesThenFinished(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Source: `default { state_entry() {
			llOwnerSay("one");
			llOwnerSay("two");
			llOwnerSay("DONE");
		} }`,
		Done: "DONE",
	})
	want := []string{"compiled", "line", "line", "line", "finished"}
	if got := shape(events); !eq(got, want) {
		t.Errorf("a run's events were %v, want %v", got, want)
	}
	if !events[0].GetCompiled().GetOk() {
		t.Errorf("a script that compiles was reported as refused: %v",
			events[0].GetCompiled().GetErrors())
	}
	if got, want := lines(events), []string{"one", "two", "DONE"}; !eq(got, want) {
		t.Errorf("the object said %q, want %q", got, want)
	}
	if !finished(t, events).GetSentinel() {
		t.Error("the script said DONE and Finished says it did not")
	}
}

// TestLinesArriveAsTheyAreHeard: the contract streams rather than returning a
// transcript because a run can last minutes and a person watching wants the
// lines as they arrive.  The simulator has no callback, only an io.Writer,
// and it would have been easy to collect the whole run into a buffer and send
// it at the end -- which would satisfy every other test in this file and
// none of the reason the call streams.
func TestLinesArriveAsTheyAreHeard(t *testing.T) {
	c := dial(t, 1, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// simSleep is the simulator's own clock control, and llSleep does not
	// really sleep without a World, so the delay has to come from work.  A
	// loop counting to a few million takes long enough to tell "sent as it
	// was said" from "sent at the end" and not so long as to be a slow test.
	stream, err := c.Run(ctx, &scriptv1.RunRequest{
		Source: `default { state_entry() {
			integer i;
			llOwnerSay("first");
			for (i = 0; i < 2000000; i++);
			llOwnerSay("DONE");
		} }`,
		Done: "DONE",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Compiled, then the first line, both before the script has finished.
	if _, err := stream.Recv(); err != nil {
		t.Fatalf("waiting for Compiled: %v", err)
	}
	start := time.Now()
	ev, err := stream.Recv()
	if err != nil {
		t.Fatalf("waiting for the first line: %v", err)
	}
	first := time.Since(start)
	if ev.GetLine().GetText() != "first" {
		t.Fatalf("the first line was %q, want %q", ev.GetLine().GetText(), "first")
	}
	// And the rest of the run has to take measurably longer than getting
	// that line did, or the whole thing arrived at once.
	for {
		ev, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if ev.GetFinished() != nil {
			whole := time.Since(start)
			if whole < 2*first {
				t.Errorf("the first line took %v of a %v run: the transcript was buffered, not streamed",
					first, whole)
			}
		}
	}
}

// TestAScriptThatWillNotCompileIsRefusedAndNothingRuns: a refusal is an
// ordinary answer and not an error, and it has to arrive as Compiled{ok
// false} rather than as a gRPC failure -- a caller told the call failed
// cannot tell a bad script from a backend that fell over, and one of those
// is its own fault.
func TestAScriptThatWillNotCompileIsRefusedAndNothingRuns(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Source: `default { state_entry() { llOwnerSay(; } }`,
		Done:   "DONE",
	})
	want := []string{"compiled", "finished"}
	if got := shape(events); !eq(got, want) {
		t.Fatalf("a script that will not compile produced %v, want %v", got, want)
	}
	cm := events[0].GetCompiled()
	if cm.GetOk() {
		t.Fatal("a script with a syntax error was reported as having compiled")
	}
	if len(cm.GetErrors()) == 0 {
		t.Fatal("the script was refused and nothing was said about why; a caller has nothing to print")
	}
	if !strings.Contains(cm.GetErrors()[0], "syntax error") {
		t.Errorf("the compiler's complaint was %q, which does not say what was wrong", cm.GetErrors()[0])
	}
	if finished(t, events).GetSentinel() {
		t.Error("nothing ran and Finished claims the sentinel was said")
	}
}

// TestAFaultEndsTheRunAndKeepsWhatWasSaidBeforeIt: a fault beats the silence
// it causes.  A script that stopped was never going to say its sentinel, and
// a caller told only "it did not finish" has lost the one detail it acts on.
// The lines before the fault matter just as much -- they are where the script
// got to.
func TestAFaultEndsTheRunAndKeepsWhatWasSaidBeforeIt(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Name: "faulty",
		Source: `integer zero;
		default { state_entry() {
			llOwnerSay("got this far");
			llOwnerSay((string)(1 / zero));
			llOwnerSay("DONE");
		} }`,
		Done: "DONE",
	})
	want := []string{"compiled", "line", "fault", "finished"}
	if got := shape(events); !eq(got, want) {
		t.Fatalf("a script that faulted produced %v, want %v", got, want)
	}
	if got, want := lines(events), []string{"got this far"}; !eq(got, want) {
		t.Errorf("the lines before the fault were %q, want %q", got, want)
	}
	f := events[2].GetFault()
	if f.GetScript() != "faulty" {
		t.Errorf("the fault blamed %q, want the script that was sent, %q", f.GetScript(), "faulty")
	}
	if !strings.Contains(f.GetReason(), "Math Error") {
		t.Errorf("the fault's reason was %q, which does not say what happened", f.GetReason())
	}
	if f.GetOutOfMemory() {
		t.Error("a divide by zero was reported as running out of memory; " +
			"this backend has no memory model and Capabilities says out_of_memory is false")
	}
	if finished(t, events).GetSentinel() {
		t.Error("a script that faulted before its sentinel was reported as having said it")
	}
}

// TestAFaultCanBeIgnoredAndTheRunStillEnds: ignore_fault is for an object
// where something else is expected to carry on talking.  Here nothing is --
// an object runs the one script it was sent -- so the interesting half is
// that honouring the flag does not hang: the run must still end, without the
// sentinel, rather than waiting out the timeout for a script that has
// already stopped.
func TestAFaultCanBeIgnoredAndTheRunStillEnds(t *testing.T) {
	c := dial(t, 1, 1)
	start := time.Now()
	events := collect(t, c, &scriptv1.RunRequest{
		Source: `integer zero;
		default { state_entry() { llOwnerSay((string)(1 / zero)); } }`,
		Done:           "DONE",
		IgnoreFault:    true,
		TimeoutSeconds: 10000, // ten seconds of test time; far longer than the run
	})
	want := []string{"compiled", "fault", "finished"}
	if got := shape(events); !eq(got, want) {
		t.Fatalf("an ignored fault produced %v, want %v", got, want)
	}
	if finished(t, events).GetSentinel() {
		t.Error("the script faulted and never said DONE, and Finished claims it did")
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("the run waited %v for a script that had already stopped; "+
			"ignoring a fault must not mean waiting out the timeout", d)
	}
}

// TestATimeoutIsAResultAndNotAnError: reaching the timeout is not an error --
// the lines heard so far are still sent and Finished says the sentinel was
// never seen.  A script that says nothing is a result worth seeing rather
// than a failure to report, and a caller that got an error instead cannot
// tell it from a backend that broke.
func TestATimeoutIsAResultAndNotAnError(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Source:         `default { state_entry() { llOwnerSay("said something else"); } }`,
		Done:           "DONE",
		TimeoutSeconds: 50, // fifty milliseconds, see dial
	})
	want := []string{"compiled", "line", "finished"}
	if got := shape(events); !eq(got, want) {
		t.Fatalf("a script that never said DONE produced %v, want %v", got, want)
	}
	if got, want := lines(events), []string{"said something else"}; !eq(got, want) {
		t.Errorf("the timeout lost what the script had said: %q, want %q", got, want)
	}
	if finished(t, events).GetSentinel() {
		t.Error("a script that never said DONE was reported as having said it")
	}
}

// TestARunawayIsStoppedRatherThanLeftSpinning: this is the one the simulator
// could not do at all until Abort.  `while (TRUE);' never finishes the event
// it is in, so a daemon without a way to interrupt it could only leak the
// goroutine -- one core, for the life of the process, per runaway script a
// caller sends.  The object it holds would be unusable too.
func TestARunawayIsStoppedRatherThanLeftSpinning(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Source:         `default { state_entry() { llOwnerSay("spinning"); while (TRUE); } }`,
		Done:           "DONE",
		TimeoutSeconds: 50,
	})
	if f := finished(t, events); f.GetSentinel() {
		t.Error("a runaway script was reported as having said its sentinel")
	}

	// The proof that it really stopped: the same object runs another script
	// straight afterwards.  A leaked interpreter would still be holding the
	// prim, and this would block on it.
	events = collect(t, c, &scriptv1.RunRequest{
		Source: `default { state_entry() { llOwnerSay("DONE"); } }`,
		Done:   "DONE",
	})
	if !finished(t, events).GetSentinel() {
		t.Error("the object was still busy after a runaway script was timed out")
	}
}

// TestCompileOnlyInstallsNothingAndRunsNothing: the point of compile_only is
// to get a verdict WITHOUT disturbing what the object holds.  A backend that
// quietly ran the script instead would destroy the linkset data the caller
// was protecting, which is the worst possible answer -- worse than refusing,
// because it looks like it worked.
func TestCompileOnlyInstallsNothingAndRunsNothing(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Source: `default { state_entry() {
			llLinksetDataWrite("mem", "trampled");
			llOwnerSay("this script ran");
			llOwnerSay("DONE");
		} }`,
		Done:        "DONE",
		CompileOnly: true,
	})
	want := []string{"compiled", "finished"}
	if got := shape(events); !eq(got, want) {
		t.Fatalf("compile_only produced %v, want %v", got, want)
	}
	if !events[0].GetCompiled().GetOk() {
		t.Fatalf("a script that compiles was refused under compile_only: %v",
			events[0].GetCompiled().GetErrors())
	}
	if finished(t, events).GetSentinel() {
		t.Error("nothing ran and Finished claims the sentinel was said")
	}

	// And nothing was written.  The object is the same one, because a pool
	// of one has only the one.
	events = collect(t, c, &scriptv1.RunRequest{
		Source: `default { state_entry() {
			llOwnerSay("mem=[" + llLinksetDataRead("mem") + "]");
			llOwnerSay("DONE");
		} }`,
		Done: "DONE",
	})
	if got := lines(events); len(got) == 0 || got[0] != "mem=[]" {
		t.Errorf("compile_only wrote linkset data: the object says %q", got)
	}
}

// TestCompileOnlyStillRefusesABadScript: the verdict is the whole point of
// the call, so it has to be a real one.  A backend that answered ok to
// anything it did not run would tell slbench the code was fine at exactly
// the moment slbench is trying to find out why a run failed.
func TestCompileOnlyStillRefusesABadScript(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Source:      `default { state_entry() { integer i = "not an integer at all"; } }`,
		CompileOnly: true,
	})
	if events[0].GetCompiled().GetOk() {
		t.Error("compile_only accepted a script the compiler rejects")
	}
}

// TestRunawayRecursionIsAFaultAndNotADeadDaemon: a runaway LOOP is stopped by
// the timeout; a runaway RECURSION used to be the end of the process.  Go's
// stack overflow is a fatal runtime error that no recover() can catch, so
// `integer f(integer n) { return f(n + 1); }' sent to this daemon killed it
// outright and took every other caller's run down with it.  Measured, on this
// daemon, before the simulator grew a call-depth bound.
//
// A caller sends arbitrary code by definition, so this is not an exotic case:
// it is one typo in one recursive function.
func TestRunawayRecursionIsAFaultAndNotADeadDaemon(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Source: `integer f(integer n) { return f(n + 1); }
		default { state_entry() { llOwnerSay("recursing"); llOwnerSay((string)f(0)); } }`,
		Done: "DONE",
		// Ten seconds of test time.  Unwinding a thousand interpreter
		// frames is not instant -- around 170ms, and quadratic in the
		// depth -- so the default here, thirty milliseconds, would time the
		// run out before the fault it is waiting for arrived.
		TimeoutSeconds: 10000,
	})
	want := []string{"compiled", "line", "fault", "finished"}
	if got := shape(events); !eq(got, want) {
		t.Fatalf("unbounded recursion produced %v, want %v", got, want)
	}
	if r := events[2].GetFault().GetReason(); !strings.Contains(r, "call stack too deep") {
		t.Errorf("the fault said %q, which does not say the stack ran out", r)
	}

	// And the daemon is still here to answer the next one, which is the
	// whole point.
	events = collect(t, c, &scriptv1.RunRequest{
		Source: `default { state_entry() { llOwnerSay("DONE"); } }`,
		Done:   "DONE",
	})
	if !finished(t, events).GetSentinel() {
		t.Error("the daemon did not survive a script that recursed without end")
	}
}

// TestATimerFires: a script that sets a timer and waits is the ordinary
// shape of an LSL script, and the run is not over when state_entry returns.
// The clock is the simulator's virtual one, so the ticks cost no waiting --
// three one-second ticks arrive in a run whose timeout is fifty
// milliseconds.
func TestATimerFires(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Source: `integer n;
		default {
			state_entry() { llSetTimerEvent(1.0); }
			timer() {
				llOwnerSay("tick " + (string)(++n));
				if (n == 3) { llSetTimerEvent(0); llOwnerSay("DONE"); }
			}
		}`,
		Done:           "DONE",
		TimeoutSeconds: 50,
	})
	if got, want := lines(events), []string{"tick 1", "tick 2", "tick 3", "DONE"}; !eq(got, want) {
		t.Errorf("the object said %q, want %q", got, want)
	}
	if !finished(t, events).GetSentinel() {
		t.Error("a script whose timer said DONE was reported as never saying it")
	}
}

// TestATimerIsBoundedByTheTimeout: the virtual clock runs no further than the
// run's timeout.  In world a script whose first tick is a minute away has
// said nothing when a thirty-second timeout is up, and this backend must not
// hear what it would have said later.
func TestATimerIsBoundedByTheTimeout(t *testing.T) {
	c := dial(t, 1, 1)
	events := collect(t, c, &scriptv1.RunRequest{
		Source: `default {
			state_entry() { llSetTimerEvent(60.0); }
			timer() { llOwnerSay("DONE"); }
		}`,
		Done:           "DONE",
		TimeoutSeconds: 30,
	})
	if got := lines(events); len(got) != 0 {
		t.Errorf("a timer due after the timeout was heard: %q", got)
	}
	if finished(t, events).GetSentinel() {
		t.Error("a sentinel due after the timeout was reported as said")
	}
}
