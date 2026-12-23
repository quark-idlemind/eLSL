package simulator

// Events that a script's own calls cause but that Second Life does not queue at
// the call: the region gets round to them at its next frame, which is after the
// handler has ended or while it sleeps.  So they come behind everything the
// handler queued before that (measured 2026-12-22, sl_bench/simdiff/probes/ev).
//
//   - changed, for the script's own edits of its prim.  The bits add up, and
//     while one changed waits in the queue no other joins it (changed2.lsl).
//   - the answer to llSensor.  A second llSensor before the answer replaces the
//     first, and llSensorRemove takes it back (sensor1.lsl, sensor3.lsl).
//   - anything handed to later: a granted URL, an answer to llHTTPRequest.
//
// A state change drops the changed bits and the sensor (changed2.lsl,
// sensor4.lsl) but not the rest, which arrives in the new state.

// The changed bits a script's own edits raise.  Textures, text, names, glow,
// light and material raise none (changed.lsl).
const (
	changedColor = CHANGED_COLOR
	changedShape = CHANGED_SHAPE
	changedScale = CHANGED_SCALE
)

// minInterval is the shortest time between two ticks of a timer or a repeated
// sensor: every other frame at 45 frames a second.  Any shorter interval gave 68
// ticks in 3 seconds (timer7.lsl).
const minInterval = 2 * frameTime

// frameTime is a frame of the region, 45 to the second.
const frameTime = 1.0 / 45

// later queues fn to run when the region would get round to it.  Only the
// script's own goroutine calls it.
func (s *Sim) later(fn func()) { s.deferred = append(s.deferred, fn) }

// flushPending does what the region does between two frames of the script: the
// events above join the queue.  Called when a handler has ended and when it
// sleeps, on the script's own goroutine.
func (s *Sim) flushPending() {
	idle := len(s.ch) == 0
	s.flushAnswers()
	s.postChanged(0)
	s.idled = idle && len(s.ch) > 0
}

// framePassed moves the clock on after an event, in a run under DrainTimed.  A
// script is given one event a frame, but the state_entry of a state change comes
// in the same frame, and a script that had nothing to do is a frame late for the
// answer to what it asked (pace.lsl).
func (s *Sim) framePassed() {
	switch {
	case !s.paced:
	case s.entering:
	case s.idled:
		s.AdvanceClock(2 * frameTime)
	default:
		s.AdvanceClock(frameTime)
	}
	s.entering, s.idled = false, false
}

// flushAnswers is flushPending without the changed bits.
func (s *Sim) flushAnswers() {
	if req := s.sensorAsked; req != nil {
		s.sensorAsked = nil
		s.fireSensor(req)
	}
	fns := s.deferred
	s.deferred = nil
	for _, fn := range fns {
		fn()
	}
}

// dropPending forgets the changed bits and the sensor: a state change or a
// reset does.
func (s *Sim) dropPending() {
	s.sensorAsked = nil
	s.queueMu.Lock()
	s.changedBits = 0
	s.queueMu.Unlock()
}

// postChanged adds bits to those waiting to be reported and queues a changed
// event for them, unless one is in the queue already.
func (s *Sim) postChanged(bits int32) {
	if s.stopped.Load() {
		return
	}
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	s.changedBits |= bits
	if s.changedBits != 0 && !s.changedQueued {
		s.changedQueued = s.pushLocked(Event{Name: "changed", Args: []Value{IntVal(s.changedBits)}})
		if s.changedQueued {
			s.changedBits = 0
		}
	}
}

// primChanged reports an edit of p by this script to the scripts in p.
func (s *Sim) primChanged(p *PrimBase, bits int32) {
	if bits == 0 {
		return
	}
	p.Lock()
	scripts := append([]*Sim(nil), p.Scripts...)
	p.Unlock()
	if p == s.Prim {
		s.queueMu.Lock()
		s.changedBits |= bits
		s.queueMu.Unlock()
	}
	for _, t := range scripts {
		if t != s {
			t.postChanged(bits)
		}
	}
}

// unqueue takes every queued event called name out of the queue.  Only the
// script's own goroutine, which is the one that reads the queue, calls it.
func (s *Sim) unqueue(name string) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	for n := len(s.ch); n > 0; n-- {
		m := <-s.ch
		if ev, ok := m.(Event); ok && ev.Name == name {
			continue
		}
		s.ch <- m // there is room: one was just taken out, and queueMu is held
	}
}

// -- the timer --
//
// A tick joins the queue when it falls due, behind what is there; while one
// waits, or while the timer handler runs, no other is added.  One that falls due
// during the timer handler joins some time after that ends (tickEnded).  The
// ticks keep to a grid of intervals from llSetTimerEvent, as long as none is kept
// waiting for a whole interval (tickDelivered).  A tick that a state change drops
// counts as delivered.  llSetTimerEvent(0) takes a waiting tick out of the queue;
// setting another interval leaves it (timer1.lsl to timer6.lsl).

// setTimer is llSetTimerEvent.
func (s *Sim) setTimer(interval float64) {
	if !(interval > 0) {
		interval = 0
		s.unqueue("timer")
	}
	now := s.clockNow()
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	if interval == 0 {
		s.tickQueued = false
	}
	s.timer, s.timerNext = interval, 0
	s.tickAfter = 0
	if interval > 0 {
		s.timerNext = now + interval
		if s.tickQueued {
			s.timerNext = now // tickDelivered adds the interval
		}
	}
}

// tickDelivered schedules the tick after the one that has just left the queue:
// an interval after that one was due, or, if that is past, an interval from now
// (rebase2.lsl).
func (s *Sim) tickDelivered() {
	now := s.clockNow()
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	if s.tickQueued = false; s.timer > 0 {
		if s.timerNext += s.timer; s.timerNext <= now {
			s.timerNext = now + s.timer
		}
		s.tickAfter = now + minInterval
	}
}

// tickBegun marks the timer handler as running; tickEnded lets a tick
// that fell due while it ran come, two frames later at the soonest: it is behind
// what the next handler queues before it sleeps (timefuzz.py, seed 53).
func (s *Sim) tickBegun() {
	s.tickDelivered()
	s.setQueued(&s.tickRunning, true)
}

func (s *Sim) tickEnded() {
	now := s.clockNow()
	s.schedMu.Lock()
	if s.tickRunning {
		s.tickAfter = now + minInterval
	}
	s.tickRunning = false
	s.schedMu.Unlock()
}

// tickDropped is tickDelivered for a queue that has been emptied, whether or
// not a tick was in it.
func (s *Sim) tickDropped() {
	s.schedMu.Lock()
	queued := s.tickQueued
	s.schedMu.Unlock()
	if queued {
		s.tickDelivered()
	}
}

// nextWake is when the script's timer or repeated sensor next falls due, or 0
// if neither is running.
func (s *Sim) nextWake() float64 {
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	next := 0.0
	if s.timer > 0 && !s.tickQueued {
		next = max(s.timerNext, s.tickAfter)
	}
	if s.sensorReq != nil && s.sensorNext > 0 && !s.sweepQueued && (next == 0 || s.sensorNext < next) {
		next = s.sensorNext
	}
	return next
}

// fireDueSim queues the tick and the repeated sensor's answer that have fallen
// due by now, the earlier first.
func (s *Sim) fireDueSim(now float64) {
	s.schedMu.Lock()
	tick := s.timer > 0 && !s.tickQueued && !s.tickRunning && s.timerNext > 0 && max(s.timerNext, s.tickAfter) <= now+1e-9
	req := s.sensorReq
	sweep := req != nil && !s.sweepQueued && s.sensorNext > 0 && s.sensorNext <= now+1e-9
	sweepFirst := sweep && tick && s.sensorNext < s.timerNext
	if sweep {
		// Counted from the delivery if there is an event, from here if not
		// (a range or a type of 0 answers nothing).
		s.sensorNext = now + max(req.rate, minInterval)
	}
	s.schedMu.Unlock()
	if sweepFirst {
		s.fireRepeat(req)
	}
	if tick {
		// Marked before it is queued: an async script may take it at once.
		s.setQueued(&s.tickQueued, true)
		if !s.enqueue(Event{Name: "timer"}) {
			s.setQueued(&s.tickQueued, false)
		}
	}
	if sweep && !sweepFirst {
		s.fireRepeat(req)
	}
}

func (s *Sim) setQueued(flag *bool, v bool) {
	s.schedMu.Lock()
	*flag = v
	s.schedMu.Unlock()
}

// fireRepeat queues the answer of a repeated sensor; like a tick, only one
// waits at a time (sensor5.lsl).
func (s *Sim) fireRepeat(req *sensorRequest) {
	s.setQueued(&s.sweepQueued, true)
	if !s.fireSensor(req) {
		s.setQueued(&s.sweepQueued, false)
	}
}

// sweepDelivered starts the interval of the repeated sensor again.
func (s *Sim) sweepDelivered() {
	now := s.clockNow()
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	if s.sweepQueued {
		s.sweepQueued = false
		if s.sensorReq != nil {
			s.sensorNext = now + max(s.sensorReq.rate, minInterval)
		}
	}
}

// markQueued notes that an event of which only one waits at a time has been put
// back in the queue, for a script that resumes from a saved run state.
func (s *Sim) markQueued(name string) {
	switch name {
	case "timer":
		s.setQueued(&s.tickQueued, true)
	case "sensor", "no_sensor":
		s.setQueued(&s.sweepQueued, true)
	case "changed":
		s.queueMu.Lock()
		s.changedQueued = true
		s.queueMu.Unlock()
	}
}
