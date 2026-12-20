package main

// The backend: what it is, what it can do, and what there is to run in.

import (
	"context"
	"fmt"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/quark-idlemind/elsl/script/definitions"
	"github.com/quark-idlemind/slgo/proto/scriptv1"
)

// theAgent is the name of the single anonymous holder of everything here.
//
// The contract's PoolAgent is "one avatar, or the single anonymous holder of
// everything on a backend with no avatars", and this is the second of those.
// It is named rather than left empty because a caller that did not ask for
// an avatar prints what it was given -- slrun says "running as %s" -- and
// "running as simulator" tells a reader something, while a blank does not.
const theAgent = "simulator"

// server answers script.v1 out of the simulator.
type server struct {
	scriptv1.UnimplementedRunnerServer

	defs    *definitions.Definitions
	version string

	// deflt is how long a run gets when the request names no timeout.
	// There has to be one: a script that never says its sentinel would
	// otherwise hold an object until the caller gave up, and this daemon's
	// whole reason for aborting a runaway is that nothing else can.
	deflt int64

	// second is what one second of the contract's second counts means here.
	// A real second when serving anybody; a millisecond in the tests, where
	// the shortest timeout the contract can express would otherwise make
	// every test of the timeout path take a second to prove a millisecond's
	// worth of code.  The idea is scripttest's Options.Second and it is
	// worth copying: without it the timeout path is the one path nobody
	// tests.
	second time.Duration

	caps *scriptv1.Capabilities

	mu     sync.Mutex
	groups []*group
	queue  []*waiter
	seq    int // mints target ids, so no two grants share one
}

func newServer(defs *definitions.Definitions, version string, groups, size int) *server {
	s := &server{defs: defs, version: version, deflt: 30, second: time.Second}
	for g := 0; g < groups; g++ {
		grp := &group{n: g}
		for i := 0; i < size; i++ {
			grp.targets = append(grp.targets, &target{group: grp, name: autoName(g*size + i)})
		}
		s.groups = append(s.groups, grp)
	}
	s.caps = &scriptv1.Capabilities{
		// Every object can run at once, because every object is an
		// independent interpreter with its own prim and its own goroutine
		// and they cannot see each other -- there is no World here, so no
		// chat, no sensors and no shared clock: each script's virtual clock
		// is its own.  The bound is the pool
		// rather than the machine: a run is one goroutine and the thing
		// that runs out first is objects to run in.
		MaxConcurrentRuns: int32(groups * size),

		// Compiling without running is what the compiler does anyway; the
		// interpreter is a separate step this daemon simply does not take.
		CompileOnly: true,

		// The simulator raises a run-time error by panicking, and this
		// daemon catches it and reports it.  True, with a caveat that
		// belongs in Health's answer and not in a flag: it raises FEWER
		// than a region does.  A division by zero, a float division that
		// gives NaN, reading a string or list local whose declaration a
		// jump skipped, and recursion past the simulator's depth bound are
		// faults here; a great many things Second Life stops a script for
		// run to completion.  Faults says a fault ARRIVES as a Fault, which
		// is the question the caller is asking, and it does.
		Faults: true,

		// Nothing here knows what a script costs.  llGetUsedMemory returns
		// the constant 4096 whatever the script, llGetFreeMemory the rest
		// of a fixed budget, and there is no allocation model behind
		// either, so no script runs out of room the way it does in world.
		// Measured, not assumed: a script building a hundred-element list
		// of 23-character strings reads 4096 before and 4096 after.
		//
		// Recursion is the one exception and does not change the answer.
		// The simulator stops it at a fixed call depth with a fault that
		// says "in Second Life this is a Stack-Heap Collision", but the
		// depth is a guard rail and not a memory limit: a benchmark that
		// turned this flag on to search for a size limit would find one
		// at a place that has nothing to do with the script's size.
		OutOfMemory: false,

		// An object keeps its linkset data from one run of a lease to the
		// next, because the prim outlives the script: a target is a
		// PrimBase held for the life of the lease and a run is a fresh
		// interpreter pointed at it.  Measured: a run writing
		// llLinksetDataWrite("mem", "4242") is followed by one whose
		// llLinksetDataRead("mem") answers 4242.
		//
		// Script globals do not survive, and should not -- a new run is a
		// new script, exactly as reinstalling one in world is.
		PersistentTargets: true,

		// No avatars.  There is no World on this path, so there is nobody
		// to own an object and nobody to own an object's objects.
		// LeaseRequest.agent is ignored, as the contract says a simulator's
		// should be.
		Agents: false,

		// Never true, and the flag that says so is the one thing here worth
		// being certain of: nothing this daemon does can be seen by anybody,
		// cost anything, or take region time.
		Grid: false,
	}
	return s
}

// autoName is what the nth object of the pool is called.  The same shape the
// live pool uses, so that a transcript taken through this daemon reads like
// one taken through a grid session and a person comparing two runs is not
// distracted by the object having a different sort of name.
func autoName(n int) string {
	if n == 0 {
		return "auto"
	}
	return fmt.Sprintf("auto %d", n+1)
}

func (s *server) Health(ctx context.Context, req *scriptv1.HealthRequest) (*scriptv1.HealthResponse, error) {
	return &scriptv1.HealthResponse{
		Backend:      "simulator",
		Version:      s.version,
		Capabilities: s.caps,
		// Always.  There is nothing to log in to and nothing to start:
		// the simulator is a library in this process, so a daemon that
		// answered at all is a daemon that can run a script.
		Ready: true,
	}, nil
}

func (s *server) Pool(ctx context.Context, req *scriptv1.PoolRequest) (*scriptv1.PoolResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := &scriptv1.PoolResponse{Waiting: int32(len(s.queue))}
	pa := &scriptv1.PoolAgent{Agent: theAgent}
	for _, g := range s.groups {
		pa.Groups = append(pa.Groups, &scriptv1.PoolGroup{
			Group: int32(g.n), Size: int32(len(g.targets)), HeldBy: g.heldBy,
		})
	}
	out.Agents = append(out.Agents, pa)
	return out, nil
}

// groupSize is how many objects one group holds.  Every group is the same
// size, so the first one answers for all of them.
func (s *server) groupSize() int { return len(s.groups[0].targets) }

// badRequest is the answer to something no wait would ever satisfy.
func badRequest(format string, args ...any) error {
	return status.Errorf(codes.InvalidArgument, format, args...)
}
