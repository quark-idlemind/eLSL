package main

import (
	"context"
	"sync"

	"google.golang.org/grpc"
)

// sessions counts the RPCs in progress, so that a restart waits for a moment
// when there are none: a compile is a conversation with its client, and a
// restart in the middle of one would end it with no result.
type sessions struct {
	mu      sync.Mutex
	active  int
	pending bool          // a restart is waiting for active to reach 0
	idle    chan struct{} // closed once pending and active == 0
	closed  bool
}

func newSessions() *sessions {
	return &sessions{idle: make(chan struct{})}
}

func (s *sessions) begin() {
	s.mu.Lock()
	s.active++
	s.mu.Unlock()
}

func (s *sessions) end() {
	s.mu.Lock()
	s.active--
	s.check()
	s.mu.Unlock()
}

// restart asks for idle to be closed as soon as no session is active, which
// may be at once.
func (s *sessions) restart() {
	s.mu.Lock()
	s.pending = true
	s.check()
	s.mu.Unlock()
}

// check closes idle if a restart is pending and nothing is active.  s.mu is
// held.
func (s *sessions) check() {
	if s.pending && s.active == 0 && !s.closed {
		s.closed = true
		close(s.idle)
	}
}

func (s *sessions) unary(ctx context.Context, req any, _ *grpc.UnaryServerInfo, h grpc.UnaryHandler) (any, error) {
	s.begin()
	defer s.end()
	return h(ctx, req)
}

func (s *sessions) stream(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, h grpc.StreamHandler) error {
	s.begin()
	defer s.end()
	return h(srv, ss)
}
