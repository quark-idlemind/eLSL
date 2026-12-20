package main

// The lease, the pool, and what a target turns out to be.

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/quark-idlemind/slgo/proto/scriptv1"
)

// lease takes one and returns what was granted, plus the way to give it
// back.  Cancelling is the only way: there is no Release.
func lease(t *testing.T, c scriptv1.RunnerClient, req *scriptv1.LeaseRequest) (*scriptv1.Granted, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	stream, err := c.Lease(ctx, req)
	if err != nil {
		cancel()
		t.Fatalf("Lease: %v", err)
	}
	for {
		ev, err := stream.Recv()
		if err != nil {
			cancel()
			t.Fatalf("waiting for a grant: %v", err)
		}
		if g := ev.GetGranted(); g != nil {
			return g, cancel
		}
	}
}

// TestALeaseIsGivenBackWhenTheCallerGoesAway: this is the whole reason a
// lease is a stream rather than a pair of calls.  A caller that dies
// mid-benchmark must not leave objects held forever, and no timeout is a
// good answer -- too short and a long run loses its objects, too long and a
// crash blocks the pool.  Nothing here calls Release, because there is
// nothing to call: the second lease can only succeed if the server noticed
// the first caller's stream end.
func TestALeaseIsGivenBackWhenTheCallerGoesAway(t *testing.T) {
	c := dial(t, 1, 4)

	g, gone := lease(t, c, &scriptv1.LeaseRequest{Targets: 4, Who: "first"})
	if len(g.GetTargets()) != 4 {
		t.Fatalf("a lease of 4 granted %d objects", len(g.GetTargets()))
	}
	held := g.GetTargets()[0].GetId()

	// The pool is the proof that it is really held: a second lease of the
	// only group would queue forever.
	pool, err := c.Pool(context.Background(), &scriptv1.PoolRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if by := pool.GetAgents()[0].GetGroups()[0].GetHeldBy(); by != "first" {
		t.Errorf("the pool says the group is held by %q, want %q", by, "first")
	}

	gone() // the caller dies

	// The group comes back, and with a fresh set of ids.  Waiting for it
	// rather than asserting immediately: the release happens on the
	// server's goroutine when it notices the cancelled context, and the
	// point of the test is that it happens at all, not how fast.
	var second *scriptv1.Granted
	deadline := time.Now().Add(10 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		stream, err := c.Lease(ctx, &scriptv1.LeaseRequest{Targets: 4, Who: "second"})
		if err == nil {
			ev, rerr := stream.Recv()
			if rerr == nil && ev.GetGranted() != nil {
				second = ev.GetGranted()
				cancel()
				break
			}
		}
		cancel()
		if time.Now().After(deadline) {
			t.Fatal("the objects were never given back after the caller went away; " +
				"a lease held by a stream that ended is a lease held forever")
		}
	}
	if second.GetTargets()[0].GetId() == held {
		t.Error("the second lease was given the first lease's target ids; " +
			"an id from a lease that ended must name nothing, or a Run against a " +
			"stale target is served instead of refused")
	}
}

// TestATargetFromAnEndedLeaseNamesNothing: the id is the only proof a caller
// has that the object is still its own -- there is nothing on a gRPC
// connection that says who a caller is.  A Run served against a stale id
// would write into an object somebody else is measuring in, which is a wrong
// answer rather than a failure.
func TestATargetFromAnEndedLeaseNamesNothing(t *testing.T) {
	c := dial(t, 1, 1)
	g, gone := lease(t, c, &scriptv1.LeaseRequest{Who: "first"})
	id := g.GetTargets()[0].GetId()
	gone()

	// The lease has to have actually ended before the id can be stale, and
	// that happens on the server's goroutine.
	deadline := time.Now().Add(10 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		stream, err := c.Run(ctx, &scriptv1.RunRequest{
			Target: id,
			Source: `default { state_entry() { llOwnerSay("DONE"); } }`,
			Done:   "DONE",
		})
		var recvErr error
		if err == nil {
			for {
				if _, recvErr = stream.Recv(); recvErr != nil {
					break
				}
			}
		}
		cancel()
		if st, ok := status.FromError(recvErr); ok && st.Code() == codes.FailedPrecondition {
			if !strings.Contains(st.Message(), "lease") {
				t.Errorf("the refusal was %q and does not say a lease is what is missing", st.Message())
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("a run against a target from an ended lease was served rather than refused (%v)", recvErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestAnObjectKeepsWhatAScriptLeftInItBetweenRunsOfALease: this is
// persistent_targets, and a caller that carries state from one run to the
// next in the object believes it -- autobench, before it became slbench,
// carried its base reading from the cnt=0 script to the cnt>0 ones through
// the object's linkset data, and a backend that claimed the flag and kept
// nothing would have had it divide every reading against zero and report
// plausible, wrong numbers.  A target here is a prim held for the life of the lease, and this
// is what that buys.
func TestAnObjectKeepsWhatAScriptLeftInItBetweenRunsOfALease(t *testing.T) {
	c := dial(t, 1, 2)
	g, gone := lease(t, c, &scriptv1.LeaseRequest{Targets: 2, Who: "bench"})
	defer gone()
	first, second := g.GetTargets()[0].GetId(), g.GetTargets()[1].GetId()

	events := collect(t, c, &scriptv1.RunRequest{
		Target: first, Done: "DONE",
		Source: `default { state_entry() {
			llLinksetDataWrite("mem", "5924");
			llOwnerSay("DONE");
		} }`,
	})
	if !finished(t, events).GetSentinel() {
		t.Fatal("the script that writes the base did not finish")
	}

	events = collect(t, c, &scriptv1.RunRequest{
		Target: first, Done: "DONE",
		Source: `default { state_entry() {
			llOwnerSay("mem=" + llLinksetDataRead("mem"));
			llOwnerSay("DONE");
		} }`,
	})
	if got := lines(events); len(got) == 0 || got[0] != "mem=5924" {
		t.Errorf("a second run in the same object read %q; what the first run left is gone", got)
	}

	// And not into the object next door.  A probe dropped into a spare
	// object must not overwrite the base the measured sequence divides
	// against, which is why a target is a prim of its own.
	events = collect(t, c, &scriptv1.RunRequest{
		Target: second, Done: "DONE",
		Source: `default { state_entry() {
			llOwnerSay("mem=[" + llLinksetDataRead("mem") + "]");
			llOwnerSay("DONE");
		} }`,
	})
	if got := lines(events); len(got) == 0 || got[0] != "mem=[]" {
		t.Errorf("one object saw another's linkset data: %q", got)
	}
}

// TestScriptGlobalsDoNotSurviveARun: the other half of the same claim, and
// the half a caller could get wrong in the opposite direction.  A run is a
// new script, exactly as reinstalling one in world is, so a global starts
// from its initialiser every time.  A backend that kept them would let a
// benchmark's second reading depend on its first through a channel the
// script never asked for.
func TestScriptGlobalsDoNotSurviveARun(t *testing.T) {
	c := dial(t, 1, 1)
	src := `integer count;
	default { state_entry() {
		count++;
		llOwnerSay("count=" + (string)count);
		llOwnerSay("DONE");
	} }`
	for i := 0; i < 2; i++ {
		events := collect(t, c, &scriptv1.RunRequest{Source: src, Done: "DONE"})
		if got := lines(events); len(got) == 0 || got[0] != "count=1" {
			t.Fatalf("run %d read %q; a global carried over from the run before", i+1, got)
		}
	}
}

// TestAnEmptyTargetMeansAnywhere: the whole of what a one-off script needs,
// and it saves a caller holding a lease stream to run a single script.  A
// program with one script to run uses it for exactly that.  The object has
// to be given back afterwards, or a pool would be spent one run at a time.
func TestAnEmptyTargetMeansAnywhere(t *testing.T) {
	c := dial(t, 1, 1)
	for i := 0; i < 3; i++ {
		events := collect(t, c, &scriptv1.RunRequest{
			Source: `default { state_entry() { llOwnerSay("DONE"); } }`,
			Done:   "DONE",
		})
		if !finished(t, events).GetSentinel() {
			t.Fatalf("run %d into no particular object did not finish; "+
				"an earlier one did not give the object back", i+1)
		}
	}
}

// TestALeaseBiggerThanAGroupIsRefusedRatherThanQueued: no group will ever be
// big enough, so a caller told to wait would wait forever.  A queue that can
// never move is worse than an error, because from outside it looks like the
// pool is merely busy.
func TestALeaseBiggerThanAGroupIsRefusedRatherThanQueued(t *testing.T) {
	c := dial(t, 1, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := c.Lease(ctx, &scriptv1.LeaseRequest{Targets: 3, Who: "greedy"})
	if err == nil {
		_, err = stream.Recv()
	}
	st, ok := status.FromError(err)
	if !ok || st.Code() != codes.InvalidArgument {
		t.Fatalf("asking for more objects than a group holds gave %v, want InvalidArgument", err)
	}
}

// TestACallerWaitingForABusyPoolIsToldSo: from outside, a queue and a hang
// look the same and one of them is worth waiting through.  Both clients print
// the Queued event for that reason, so a backend that granted silently or
// blocked without a word would make a busy pool indistinguishable from a
// broken daemon.
func TestACallerWaitingForABusyPoolIsToldSo(t *testing.T) {
	c := dial(t, 1, 1)
	_, gone := lease(t, c, &scriptv1.LeaseRequest{Who: "holder"})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream, err := c.Lease(ctx, &scriptv1.LeaseRequest{Who: "waiter"})
	if err != nil {
		t.Fatal(err)
	}
	ev, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if ev.GetQueued() == nil {
		t.Fatalf("a caller asking for a busy pool was sent %v, want Queued", ev)
	}

	// And the turn comes up when the holder goes away, without the waiter
	// asking again.
	gone()
	ev, err = stream.Recv()
	if err != nil {
		t.Fatalf("waiting for a turn: %v", err)
	}
	if ev.GetGranted() == nil {
		t.Fatalf("the queued caller was sent %v when the pool freed up, want Granted", ev)
	}
}

// TestAWaitThatRunsOutIsADeadlineAndNotASilentGrant: wait_seconds is for a
// caller that would rather fail fast than queue.  Answering it with anything
// but an error would leave that caller holding nothing and believing it
// holds something.
func TestAWaitThatRunsOutIsADeadlineAndNotASilentGrant(t *testing.T) {
	c := dial(t, 1, 1)
	_, gone := lease(t, c, &scriptv1.LeaseRequest{Who: "holder"})
	defer gone()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := c.Lease(ctx, &scriptv1.LeaseRequest{Who: "impatient", WaitSeconds: 20})
	if err != nil {
		t.Fatal(err)
	}
	var last error
	for {
		if _, last = stream.Recv(); last != nil {
			break
		}
	}
	st, ok := status.FromError(last)
	if !ok || st.Code() != codes.DeadlineExceeded {
		t.Fatalf("a wait that ran out gave %v, want DeadlineExceeded", last)
	}
}

// TestHealthSaysWhatThisBackendReallyIs: whatever is claimed here, a caller
// believes.  slbench treats out_of_memory as the answer to a size search
// rather than a failure and checks grid before doing anything it would not
// do in public, and a caller carrying state between runs trusts
// persistent_targets -- so a wrong flag is not a cosmetic error, it is a
// wrong measurement or a real object destroyed.
func TestHealthSaysWhatThisBackendReallyIs(t *testing.T) {
	c := dial(t, 2, 4)
	h, err := c.Health(context.Background(), &scriptv1.HealthRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !h.GetReady() {
		t.Errorf("a daemon that answered at all said it was not ready: %s", h.GetWhy())
	}
	caps := h.GetCapabilities()
	for _, c := range []struct {
		name string
		got  bool
		want bool
	}{
		{"compile_only", caps.GetCompileOnly(), true},
		{"faults", caps.GetFaults(), true},
		{"out_of_memory", caps.GetOutOfMemory(), false},
		{"persistent_targets", caps.GetPersistentTargets(), true},
		{"agents", caps.GetAgents(), false},
		{"grid", caps.GetGrid(), false},
	} {
		if c.got != c.want {
			t.Errorf("Capabilities.%s is %v, want %v", c.name, c.got, c.want)
		}
	}
	if caps.GetMaxConcurrentRuns() != 8 {
		t.Errorf("max_concurrent_runs is %d for a pool of 8 objects", caps.GetMaxConcurrentRuns())
	}
}

// TestThePoolSaysWhatIsBusy: it is for a person asking why their benchmark is
// queued, and for a caller deciding how many runs to start at once.  Neither
// is served by a listing that says everything is free.
func TestThePoolSaysWhatIsBusy(t *testing.T) {
	c := dial(t, 2, 4)
	_, gone := lease(t, c, &scriptv1.LeaseRequest{Targets: 4, Who: "slbench string-concat"})
	defer gone()

	pool, err := c.Pool(context.Background(), &scriptv1.PoolRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(pool.GetAgents()); n != 1 {
		t.Fatalf("the pool listed %d avatars; a backend with none has exactly one holder", n)
	}
	groups := pool.GetAgents()[0].GetGroups()
	if len(groups) != 2 {
		t.Fatalf("the pool listed %d groups, want 2", len(groups))
	}
	if groups[0].GetHeldBy() != "slbench string-concat" {
		t.Errorf("the held group says %q holds it, want the who from the lease", groups[0].GetHeldBy())
	}
	if groups[1].GetHeldBy() != "" {
		t.Errorf("a free group says %q holds it; empty means free", groups[1].GetHeldBy())
	}
	if groups[0].GetSize() != 4 {
		t.Errorf("a group of 4 objects reported size %d", groups[0].GetSize())
	}
}

// TestALeaseIgnoresTheAgentItWasAskedFor: the contract says a simulator has
// no avatars and ignores LeaseRequest.agent, and Capabilities.agents says so
// out loud.  Refusing instead would make --agent mean "which backend am I
// talking to", which is exactly the thing the seam exists to hide: the same
// command line has to work pointed at either.
func TestALeaseIgnoresTheAgentItWasAskedFor(t *testing.T) {
	c := dial(t, 1, 1)
	g, gone := lease(t, c, &scriptv1.LeaseRequest{Agent: "Somebody Resident", Who: "who"})
	defer gone()
	if g.GetAgent() != theAgent {
		t.Errorf("the grant claims to be %q's objects, want the one anonymous holder %q",
			g.GetAgent(), theAgent)
	}
}
