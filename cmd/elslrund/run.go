package main

// Running a script: the compiler's verdict, what the object said, and how it
// stopped.
//
// The order is the contract's: Compiled exactly once and first, then any
// number of Lines, a Fault at most once, and Finished exactly once and last.
// A script that would not compile is Compiled{ok:false} and then Finished,
// with nothing between -- there was nothing to say.
//
// # Where the sentinel is enforced
//
// Here.  A run ends when a line contains Done, when the timeout is up, when
// a fault ends it, or when the caller cancels -- and only the first of those
// sets Finished.sentinel.

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/quark-idlemind/slgo/proto/scriptv1"
)

// seconds converts one of the contract's second counts into a duration.
func (s *server) seconds(n int64) time.Duration {
	return time.Duration(n) * s.second
}

// Run runs one script and streams back what it said.
func (s *server) Run(req *scriptv1.RunRequest, stream grpc.ServerStreamingServer[scriptv1.RunEvent]) error {
	ctx := stream.Context()

	// Where to run.  A named target is one this caller was granted and
	// still holds; empty is the one-off case, which takes a group, runs,
	// and gives it back -- so a caller with a single script need not hold a
	// lease stream at all.
	t := s.find(req.GetTarget())
	if req.GetTarget() == "" {
		g := s.take("run", 1)
		if g == nil {
			// Nothing free.  Queue on the caller's own context: a one-off
			// run has no wait_seconds of its own, and the caller giving up
			// is the bound.
			w, _ := s.enqueue("run", 1)
			select {
			case g = <-w.ch:
			case <-ctx.Done():
				s.giveBack(s.unqueue(w))
				return ctx.Err()
			}
		}
		defer s.giveBack(g)
		t = s.first(g)
	}
	if t == nil {
		return status.Errorf(codes.FailedPrecondition,
			"no target %q: a target comes from a Granted on a lease that is still open",
			req.GetTarget())
	}

	// One interpreter in one prim at a time.  Waiting rather than refusing,
	// for the reason max_concurrent_runs is published at all: a caller that
	// respected the bound should not be punished for a race it cannot see.
	select {
	case t.busy <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-t.busy }()

	return s.execute(ctx, stream, req, t)
}

// execute is the run itself, once there is somewhere to run it.
func (s *server) execute(ctx context.Context, stream grpc.ServerStreamingServer[scriptv1.RunEvent], req *scriptv1.RunRequest, t *slot) error {
	start := time.Now()

	// The name is a label here and nothing else.  In world it is the
	// inventory item, and reusing one replaces that script rather than
	// adding another; nothing is installed in this backend, so there is
	// nothing for a repeated name to replace and no way for two names to
	// leave two scripts running in one object.  Where it does show up is
	// where it is worth having: the compiler files its complaints against
	// it, and so does a fault.
	name := req.GetName()
	if name == "" {
		name = "script"
	}

	finish := func(sentinel bool) error {
		return stream.Send(&scriptv1.RunEvent{Event: &scriptv1.RunEvent_Finished{
			Finished: &scriptv1.Finished{
				Sentinel:      sentinel,
				ElapsedMillis: time.Since(start).Milliseconds(),
			},
		}})
	}

	scr, errs := compile(s.defs, name, req.GetSource())
	if len(errs) > 0 {
		if err := stream.Send(&scriptv1.RunEvent{Event: &scriptv1.RunEvent_Compiled{
			Compiled: &scriptv1.Compiled{Ok: false, Errors: errs},
		}}); err != nil {
			return err
		}
		return finish(false)
	}
	// Compiled.item is left empty on purpose.  It is "the script's id inside
	// the object where a backend has such a thing", and this backend has no
	// such thing: nothing is installed, the script is compiled and handed
	// straight to an interpreter, and inventing an id would be inventing
	// something a caller could pass back.
	if err := stream.Send(&scriptv1.RunEvent{Event: &scriptv1.RunEvent_Compiled{
		Compiled: &scriptv1.Compiled{Ok: true},
	}}); err != nil {
		return err
	}
	if req.GetCompileOnly() {
		// Nothing ran, so the sentinel was never said.  False rather than
		// true is the honest answer and the one a caller can act on: it
		// asked for a verdict, and Compiled is where the verdict is.
		return finish(false)
	}

	timeout := s.seconds(req.GetTimeoutSeconds())
	if req.GetTimeoutSeconds() == 0 {
		timeout = s.seconds(s.deflt)
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()

	// The virtual clock gets the same number of seconds as the real one.
	// Not s.seconds: that scales the real wait for the tests, and the
	// script's clock is in Second Life's seconds whoever is waiting.
	limit := req.GetTimeoutSeconds()
	if limit == 0 {
		limit = s.deflt
	}
	r := launch(scr, t.prim, name, float64(limit))
	// Always, on every path out.  A run left behind is a goroutine holding
	// the prim the next run will use, and a runaway one is a goroutine
	// spinning for the life of the daemon.
	defer r.stop()

	done := req.GetDone()
	say := r.say

	for {
		select {
		case sp, ok := <-say:
			if !ok {
				// The script ran out of work: nothing queued and no timer
				// set, or its clock reached the timeout.  Not the sentinel:
				// it stopped because it had nothing left to do, which is a
				// different answer from "it said what it was told to say".
				return finish(false)
			}
			if sp.fault != "" {
				if err := stream.Send(&scriptv1.RunEvent{Event: &scriptv1.RunEvent_Fault{
					Fault: &scriptv1.Fault{
						Script: name,
						Reason: sp.fault,
						// Never true, and Capabilities says so.  There is no
						// allocation model behind llGetUsedMemory here, so
						// there is no collision to recognise.  The one fault
						// that stands for one -- "call stack too deep", the
						// simulator's bound on recursion -- is a guard rail at
						// a fixed depth rather than a measure of memory, and
						// a benchmark searching for a size limit would read
						// it as one at the wrong place.
						OutOfMemory: false,
					},
				}}); err != nil {
					return err
				}
				if !req.GetIgnoreFault() {
					return finish(false)
				}
				// ignore_fault is honoured, and in this backend it can only
				// ever mean waiting for a channel that is about to close.
				// An object here holds the one script being run -- there is
				// no second script to carry on talking, which is what the
				// flag is for -- so the loop goes round, reads the close,
				// and finishes without the sentinel.  Implemented rather
				// than refused because a caller that sets it is not making
				// a mistake, and it costs nothing.
				continue
			}
			if err := stream.Send(&scriptv1.RunEvent{Event: &scriptv1.RunEvent_Line{
				Line: &scriptv1.Line{
					Text:        sp.text,
					AtUnixNanos: time.Now().UnixNano(),
					Debug:       debugLine(sp.text),
					From:        t.name,
					Source:      t.id,
				},
			}}); err != nil {
				return err
			}
			if done != "" && strings.Contains(sp.text, done) {
				// The run is over the moment the sentinel is heard.  The
				// script may have more to do and it is stopped anyway, by
				// the deferred stop above: the object goes back to the pool
				// when this returns, and a script still running in it would
				// talk over whatever runs next.
				return finish(true)
			}

		case <-deadline.C:
			// Not an error.  The lines heard so far have already been sent,
			// and Finished says the sentinel was never seen; a script that
			// said half of what it meant to is a result worth seeing.
			return finish(false)

		case <-ctx.Done():
			// Cancelling the call stops the run, which the deferred stop
			// does.  Nothing more is sent: the caller has gone.
			return ctx.Err()
		}
	}
}
