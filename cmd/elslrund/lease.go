package main

// The pool, the lease and the queue.
//
// # What a target is in a simulator
//
// A prim, and nothing more.  The simulator has objects -- a PrimBase with a
// uuid, a name, an inventory and its own linkset data -- and this daemon
// keeps one per target for the life of a lease, running each script in a
// fresh interpreter pointed at the same prim.  So a target is real in the
// way that matters to the contract: it is a thing scripts run inside, two
// of them cannot see each other's linkset data, and what a script leaves in
// one is there for the next.
//
// It is not real in three ways, and a caller should know which:
//
//   - Nothing is rezzed.  The prim exists because a Go struct was allocated,
//     it has no position, nobody can see it, and it costs nothing.
//   - There is no World, so the objects are mutually invisible: llSay does
//     not carry between them, llListen never fires, and llSensor finds
//     nothing.  A caller wanting two objects to talk wants Second Life.
//   - It is not the same prim between leases.  Giving a lease back throws
//     the prim away and the next lease gets a new one, so a caller relying
//     on persistent_targets gets what it was promised -- an object that
//     keeps what a script left in it BETWEEN RUNS OF THE SAME LEASE -- and
//     no more.  That is the same line scripttest draws, and for the same
//     reason: a benchmark that took an object after somebody else and
//     divided its readings against a base it never wrote would produce a
//     wrong answer rather than a failure.
//
// # A group is taken whole
//
// Handing out objects one at a time lets two callers each hold some and
// wait for the rest, which is a deadlock where a queue is merely slow.  The
// contract says so and the live pool does so; a backend that did otherwise
// would let a caller pass its tests here and hang in world.
//
// # How a run knows the lease is still the caller's
//
// The id is the proof.  A fresh one is minted at every grant and forgotten
// when the lease ends, so an id from a lease that has been given back names
// nothing and a caller cannot guess the next one.  There is nothing on a
// gRPC connection that says who a caller is, and this is the reading
// scripttest arrived at for the same reason.

import (
	"context"
	"fmt"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/quark-idlemind/elsl/simulator"
	"github.com/quark-idlemind/slgo/proto/scriptv1"
)

type group struct {
	n       int
	targets []*target

	held   bool
	heldBy string
}

type target struct {
	group *group
	name  string

	// id is what the caller holding this object was told to call it, minted
	// at grant time and cleared when the lease ends.
	id string

	// prim is the object itself, made at grant time and thrown away when
	// the lease ends.  It is what persistence is: the linkset data lives
	// here, and a run is an interpreter pointed at it.
	prim simulator.Prim

	// busy serialises runs in one object.  A lease belongs to one caller
	// but says nothing about that caller running two scripts in the same
	// object at once, and two interpreters in one prim would interleave
	// their linkset data writes.  Live, the second script would simply be
	// installed alongside the first; here the honest answer is to make it
	// wait, which is what the contract's max_concurrent_runs already tells
	// a caller may happen.
	busy chan struct{}
}

// slot is a target as one run sees it, taken under the lock.
//
// A copy rather than the target itself, because the two can part company:
// the caller's lease can end while a run it started is still going, and
// giveBack then clears the id and hands the object to somebody else.  A run
// holding the target would find the prim replaced underneath it half way
// through and write the new lessee's linkset data.  A run holding a slot
// finishes in the object it started in, which is the only answer that is
// right for both callers.
type slot struct {
	name string
	id   string
	prim simulator.Prim
	busy chan struct{}
}

// slotLocked photographs a target.  Called with s.mu held.
func (t *target) slotLocked() *slot {
	return &slot{name: t.name, id: t.id, prim: t.prim, busy: t.busy}
}

// waiter is a caller queued for a group.
type waiter struct {
	who string
	n   int
	ch  chan *group // buffered; the grant is made under the lock
}

// take finds a free group with room for n objects, or says there is none.
func (s *server) take(who string, n int) *group {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.takeLocked(who, n)
}

func (s *server) takeLocked(who string, n int) *group {
	for _, g := range s.groups {
		if g.held || len(g.targets) < n {
			continue
		}
		g.held, g.heldBy = true, who
		s.grantLocked(g)
		return g
	}
	return nil
}

// grantLocked gives every object in the group a fresh id and a fresh prim.
func (s *server) grantLocked(g *group) {
	for _, t := range g.targets {
		s.seq++
		t.id = fmt.Sprintf("%d/%s#%d", g.n, t.name, s.seq)
		t.prim = simulator.DefaultObject()
		t.prim.Base().Name = t.name
		t.busy = make(chan struct{}, 1)
	}
}

// giveBack releases a group and hands it straight to the first waiter it
// suits.
func (s *server) giveBack(g *group) {
	if g == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, t := range g.targets {
		// The ids go too: what the last caller was holding now names
		// nothing, which is how a Run against a lease that has ended is
		// caught rather than quietly served.  The prim goes with them, and
		// with it everything a script left in it -- see the note at the top
		// on why a target is not the same object between leases.
		t.id, t.prim, t.busy = "", nil, nil
	}
	g.held, g.heldBy = false, ""

	for i, w := range s.queue {
		if len(g.targets) < w.n {
			continue
		}
		s.queue = append(s.queue[:i], s.queue[i+1:]...)
		g.held, g.heldBy = true, w.who
		s.grantLocked(g)
		w.ch <- g // buffered, and nobody else can be sending on it
		return
	}
}

// enqueue puts a caller in the queue and says how many are in front.
func (s *server) enqueue(who string, n int) (*waiter, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := &waiter{who: who, n: n, ch: make(chan *group, 1)}
	ahead := len(s.queue)
	s.queue = append(s.queue, w)
	return w, ahead
}

// unqueue takes a caller back out.  It returns a group when the caller was
// granted one on the way out -- a race the caller cannot see and must not
// lose the group to.
func (s *server) unqueue(w *waiter) *group {
	s.mu.Lock()
	for i, x := range s.queue {
		if x == w {
			s.queue = append(s.queue[:i], s.queue[i+1:]...)
			s.mu.Unlock()
			return nil
		}
	}
	s.mu.Unlock()
	select {
	case g := <-w.ch:
		return g
	default:
		return nil
	}
}

// find resolves a target id to the object it names, while the lease that
// minted it is still open.
func (s *server) find(id string) *slot {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, g := range s.groups {
		for _, t := range g.targets {
			if t.id != "" && t.id == id {
				return t.slotLocked()
			}
		}
	}
	return nil
}

// first is the slot for a group's first object, for the one-off run that
// asked for anywhere and was given this group.
func (s *server) first(g *group) *slot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return g.targets[0].slotLocked()
}

// Lease holds a group for as long as the caller is there.
//
// Returning ends the lease, and the only way to return is for the caller's
// stream to end -- by asking, by dying, or by being cut off.  There is no
// Release to forget to call and no lease timer to tune between "a long run
// loses its objects" and "a crash blocks the pool".
func (s *server) Lease(req *scriptv1.LeaseRequest, stream grpc.ServerStreamingServer[scriptv1.LeaseEvent]) error {
	ctx := stream.Context()

	n := int(req.GetTargets())
	if n == 0 {
		n = 1
	}
	if n > s.groupSize() {
		// An error rather than a wait, because no group will ever be big
		// enough and a caller waiting for one would wait forever.
		return badRequest("a lease takes at most %d objects at once; %d would need more than one group",
			s.groupSize(), n)
	}
	// LeaseRequest.agent is read and ignored, which is what the contract
	// says a backend with no avatars does with it.  Not an error: a caller
	// with a --agent meant for the grid is not making a mistake by pointing
	// the same command line at a simulator, and refusing it would make the
	// flag mean "which backend am I talking to".
	who := req.GetWho()

	g := s.take(who, n)
	if g == nil {
		w, ahead := s.enqueue(who, n)
		if err := stream.Send(&scriptv1.LeaseEvent{
			Event: &scriptv1.LeaseEvent_Queued{Queued: &scriptv1.Queued{Ahead: int32(ahead)}},
		}); err != nil {
			s.giveBack(s.unqueue(w))
			return err
		}

		var wait <-chan struct{}
		if d := s.seconds(req.GetWaitSeconds()); d > 0 {
			// A context rather than a timer, so the wait can be selected
			// against alongside the caller going away and the timer is
			// stopped on either exit.
			bounded, cancel := context.WithTimeout(ctx, d)
			defer cancel()
			wait = bounded.Done()
		}

		select {
		case g = <-w.ch:
		case <-ctx.Done():
			s.giveBack(s.unqueue(w))
			return nil
		case <-wait:
			s.giveBack(s.unqueue(w))
			return status.Errorf(codes.DeadlineExceeded,
				"every group is busy and %ds is up", req.GetWaitSeconds())
		}
	}
	defer s.giveBack(g)

	granted := &scriptv1.Granted{Agent: theAgent, Group: int32(g.n)}
	for _, t := range g.targets[:n] {
		granted.Targets = append(granted.Targets, &scriptv1.Target{Id: t.id, Name: t.name})
	}
	if err := stream.Send(&scriptv1.LeaseEvent{
		Event: &scriptv1.LeaseEvent_Granted{Granted: granted},
	}); err != nil {
		return err
	}

	// Held until the caller goes away.  Not an error when it does: that is
	// how a lease ends.
	<-ctx.Done()
	return nil
}
