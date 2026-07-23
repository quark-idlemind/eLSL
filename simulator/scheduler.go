package simulator

import "time"

// Phase 3 G10: the World virtual clock and event scheduler.  llSetTimerEvent and
// llSensorRepeat register periodic events keyed to World time; fireDue delivers
// the ones that have come due.  Tests advance time deterministically with
// AdvanceTime; the async CLI runs a real-time ticker (startClock) so timers fire
// on their own.

// maxCatchUp caps how many missed ticks a single fireDue replays, so a tiny
// interval against a large time jump cannot flood the queue.
const maxCatchUp = 1000

// Now returns the current World clock time in seconds.
func (w *World) Now() float64 {
	w.clockMu.Lock()
	defer w.clockMu.Unlock()
	return w.now
}

// SimTime returns the simulated wall-clock time (UTC): the epoch anchor plus
// the virtual clock.
func (w *World) SimTime() time.Time {
	w.clockMu.Lock()
	defer w.clockMu.Unlock()
	return w.epoch.Add(secsToDuration(w.now))
}

// SetSimTime repositions the simulated wall clock so SimTime() == t.  The
// virtual clock is not disturbed, so pending timer and sensor schedules
// (which live on the virtual-clock axis) keep their remaining time.
func (w *World) SetSimTime(t time.Time) {
	w.clockMu.Lock()
	defer w.clockMu.Unlock()
	w.epoch = t.UTC().Add(-secsToDuration(w.now))
}

// Async reports whether the world runs scripts in goroutines on the
// real-time ticker (SetAsync).
func (w *World) Async() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.async
}

// AdvanceTime moves the World clock forward by dt seconds and delivers any timer
// and sensor-repeat events that have come due.
func (w *World) AdvanceTime(dt float64) {
	if dt <= 0 {
		return
	}
	w.clockMu.Lock()
	w.now += dt
	w.clockMu.Unlock()
	w.fireDue()
}

// fireDue enqueues the timer and sensor-repeat events whose scheduled time has
// passed, advancing each schedule to its next due time.
func (w *World) fireDue() {
	now := w.Now()
	// Service every script attached to a world prim, not just those started via
	// StartObject (tests attach sims to prims directly).
	var sims []*Sim
	for _, obj := range w.snapshot() {
		for _, p := range obj.Prims {
			pb := p.Base()
			pb.Lock()
			sims = append(sims, pb.Scripts...)
			pb.Unlock()
		}
	}
	for _, s := range sims {
		s.schedMu.Lock()
		timer, tNext := s.timer, s.timerNext
		req, sNext := s.sensorReq, s.sensorNext
		// Compute the catch-up counts under the lock, then update the schedule.
		var timerTicks int
		for timer > 0 && tNext > 0 && tNext <= now && timerTicks < maxCatchUp {
			tNext += timer
			timerTicks++
		}
		if timerTicks > 0 {
			s.timerNext = tNext
		}
		var sensorTicks int
		if req != nil && req.rate > 0 {
			for sNext > 0 && sNext <= now && sensorTicks < maxCatchUp {
				sNext += req.rate
				sensorTicks++
			}
			if sensorTicks > 0 {
				s.sensorNext = sNext
			}
		}
		s.schedMu.Unlock()

		for i := 0; i < timerTicks; i++ {
			s.EnqueueEvent("timer")
		}
		for i := 0; i < sensorTicks; i++ {
			s.fireSensor(req)
		}
		s.fireTargets()
	}
}

// startClock launches the real-time ticker for an async World (idempotent).  It
// advances the clock by the elapsed wall time on each tick so timers fire on
// schedule during an interactive session.
func (w *World) startClock() {
	w.tickOnce.Do(func() {
		w.tickDone = make(chan struct{})
		w.wg.Add(1)
		go func() {
			defer w.wg.Done()
			last := time.Now()
			t := time.NewTicker(100 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-w.tickDone:
					return
				case <-t.C:
					nowR := time.Now()
					w.AdvanceTime(nowR.Sub(last).Seconds())
					last = nowR
				}
			}
		}()
	})
}

// stopClock stops the real-time ticker if it was started.
func (w *World) stopClock() {
	if w.tickDone != nil {
		select {
		case <-w.tickDone: // already closed
		default:
			close(w.tickDone)
		}
	}
}
