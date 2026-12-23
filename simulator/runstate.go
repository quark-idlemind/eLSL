package simulator

import (
	"fmt"
	"strconv"
	"time"

	"github.com/quark-idlemind/elsl/script"
)

// The run state a script keeps when its object is taken into inventory (D78).
//
// Measured in live SL 2026-12-13 with slsh (objects it rezzed, all removed):
//
//   - A RUNNING script in an object taken to inventory (take or take copy) and
//     put back into the world (by the avatar, or by llRezObject, any number of
//     times from one item) is not restarted: there is no state_entry, its
//     globals, current state, listens, timer, sensor repeat, permissions and
//     queued events are all still there, and on_rez is delivered with the new
//     start parameter.  Every rez of one item resumes the same saved state.
//   - The script's own clock stands still while the object is in inventory:
//     llGetTime, the timer's phase, a sensor repeat's phase and the deadline
//     of an llSleep in progress all resume where they were at the take (7.5 s
//     in inventory were missing from all of them alike; D77's note that the
//     sleep deadline went on counting did not hold up).
//   - A handler suspended in llSleep resumes after the rez and finishes, then
//     on_rez runs, then the events that were queued at the take.
//   - A script that was STOPPED when taken (viewer "Running" box, or
//     llSetScriptState FALSE) stays stopped, gets no on_rez, and when started
//     again runs from state_entry with its globals at their initial values;
//     its llGetTime counts from the rez.
//
// The simulator models all of this; llTarget and llRotTarget registrations,
// llSetMemoryLimit and llMinEventDelay are not carried (unmeasured).  A take
// (objectInventoryJSON) captures each running script's run state -- between
// events, or in the middle of a handler, which the copy then finishes (D81,
// FrameRunJSON) -- and stores it with the script item in the object's JSON,
// where a save writes it like any other field.  A rez (startScript)
// restores it.

// takeWait bounds how long a take waits for a running handler to end before
// it gives up on that script's run state (the script then restarts when the
// object is rezzed).  A variable so tests can shorten it.
var takeWait = 30 * time.Second

// ScriptRunJSON is the saved run state of a script taken into inventory while
// running: what it resumes with when its object is rezzed.  Times are on the
// script's own clock, which stands still while it is in inventory.
type ScriptRunJSON struct {
	State   string               `json:"state"`             // current state
	Globals map[string]ValueJSON `json:"globals,omitempty"` // global variables by name
	Time    float64              `json:"time,omitempty"`    // what llGetTime read at the take

	Timer    float64 `json:"timer,omitempty"`    // llSetTimerEvent interval, 0 = off
	TimerDue float64 `json:"timerdue,omitempty"` // seconds from the take to its next tick

	Sensor *SensorRunJSON `json:"sensor,omitempty"` // llSensorRepeat, nil = none

	Listens    []ListenRunJSON `json:"listens,omitempty"`    // llListen registrations
	NextListen int32           `json:"nextlisten,omitempty"` // last listen handle issued

	Perms   int32  `json:"perms,omitempty"`   // granted permission mask
	PermKey string `json:"permkey,omitempty"` // agent the permissions are held for

	Queue []EventRunJSON `json:"queue,omitempty"` // events queued at the take, in order

	Frame *FrameRunJSON `json:"frame,omitempty"` // the handler in flight at the take, nil = none (D81)
}

// FrameRunJSON is a handler that was in the middle of its event when the
// object was taken (D81): the copy runs it to its end before anything else.
// It is kept as the handler's start -- the event, the state and the globals
// it began with -- and the results of the library calls it had made, which
// the copy replays without performing them; Sleeping says the take came
// while it slept in llSleep, with Sleep seconds of the sleep still to go.
type FrameRunJSON struct {
	State    string               `json:"state"`
	Event    EventRunJSON         `json:"event"`
	Globals  map[string]ValueJSON `json:"globals,omitempty"`
	Calls    []CallRunJSON        `json:"calls,omitempty"`
	Sleeping bool                 `json:"sleeping,omitempty"`
	Sleep    float64              `json:"sleep,omitempty"`
}

// CallRunJSON is one library call a handler made: the function, and what it
// returned (nil for a function with no result).
type CallRunJSON struct {
	Fn     string     `json:"fn"`
	Result *ValueJSON `json:"result,omitempty"`
}

// SensorRunJSON is a saved llSensorRepeat.
type SensorRunJSON struct {
	Name  string  `json:"name,omitempty"`
	ID    string  `json:"id,omitempty"`
	Type  int32   `json:"type"`
	Range float64 `json:"range"`
	Arc   float64 `json:"arc"`
	Rate  float64 `json:"rate"`
	Due   float64 `json:"due,omitempty"` // seconds from the take to its next sweep
}

// ListenRunJSON is a saved llListen registration.
type ListenRunJSON struct {
	Handle  int32  `json:"handle"`
	Channel int32  `json:"channel"`
	Name    string `json:"name,omitempty"`
	ID      string `json:"id,omitempty"`
	Msg     string `json:"msg,omitempty"`
	Off     bool   `json:"off,omitempty"` // llListenControl FALSE
}

// EventRunJSON is a saved queued event.
type EventRunJSON struct {
	Name     string           `json:"name"`
	Args     []ValueJSON      `json:"args,omitempty"`
	Detected []DetectedRecord `json:"detected,omitempty"`
}

// ValueJSON is one LSL value tagged with its type, exactly one field set:
// {"integer": 5}, {"float": "0.5"}, {"string": "a"}, {"key": "..."},
// {"vector": ["1", "2", "3"]}, {"rotation": [...]}, {"list": [...]}.  Floats
// are strings so that infinities, NaN and -0 survive.
type ValueJSON struct {
	Integer  *int32       `json:"integer,omitempty"`
	Float    *string      `json:"float,omitempty"`
	String   *string      `json:"string,omitempty"`
	Key      *string      `json:"key,omitempty"`
	Vector   []string     `json:"vector,omitempty"`
	Rotation []string     `json:"rotation,omitempty"`
	List     *[]ValueJSON `json:"list,omitempty"`
}

func fmtFloat(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

func parseFloats(ss []string, n int) ([]float64, bool) {
	if len(ss) != n {
		return nil, false
	}
	out := make([]float64, n)
	for i, s := range ss {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, false
		}
		out[i] = f
	}
	return out, true
}

// valueToJSON encodes v.
func valueToJSON(v Value) ValueJSON {
	switch v.kind {
	case KInt:
		i := v.ival
		return ValueJSON{Integer: &i}
	case KFloat:
		f := fmtFloat(v.fval)
		return ValueJSON{Float: &f}
	case KString:
		s := v.sval
		return ValueJSON{String: &s}
	case KKey:
		s := v.sval
		return ValueJSON{Key: &s}
	case KVector:
		return ValueJSON{Vector: []string{fmtFloat(v.vval[0]), fmtFloat(v.vval[1]), fmtFloat(v.vval[2])}}
	case KRotation:
		r := v.rval
		return ValueJSON{Rotation: []string{fmtFloat(r[0]), fmtFloat(r[1]), fmtFloat(r[2]), fmtFloat(r[3])}}
	case KList:
		l := make([]ValueJSON, len(v.lval))
		for i, e := range v.lval {
			l[i] = valueToJSON(e)
		}
		return ValueJSON{List: &l}
	}
	return ValueJSON{}
}

// valueFromJSON decodes j; ok is false for a malformed value.  Floats are
// taken as stored, without narrowing again.
func valueFromJSON(j ValueJSON) (Value, bool) {
	switch {
	case j.Integer != nil:
		return IntVal(*j.Integer), true
	case j.Float != nil:
		f, err := strconv.ParseFloat(*j.Float, 64)
		return Value{kind: KFloat, fval: f}, err == nil
	case j.String != nil:
		return StringVal(*j.String), true
	case j.Key != nil:
		return KeyVal(*j.Key), true
	case j.Vector != nil:
		f, ok := parseFloats(j.Vector, 3)
		if !ok {
			return Value{}, false
		}
		return Value{kind: KVector, vval: [3]float64{f[0], f[1], f[2]}}, true
	case j.Rotation != nil:
		f, ok := parseFloats(j.Rotation, 4)
		if !ok {
			return Value{}, false
		}
		return Value{kind: KRotation, rval: [4]float64{f[0], f[1], f[2], f[3]}}, true
	case j.List != nil:
		l := make([]Value, len(*j.List))
		for i, e := range *j.List {
			v, ok := valueFromJSON(e)
			if !ok {
				return Value{}, false
			}
			l[i] = v
		}
		return ListVal(l), true
	}
	return Value{}, false
}

// globalVars returns the script's global variable declarations, the ones its
// run state carries.
func (s *Sim) globalVars() []*script.VariableDecl {
	if s.gvars != nil || s.scr.Globals == nil {
		return s.gvars
	}
	out := []*script.VariableDecl{}
	for _, g := range s.scr.Globals.Globals {
		if n, ok := g.(*script.VariableDecl); ok && !n.IsElided() {
			out = append(out, n)
		}
	}
	s.gvars = out
	return out
}

// captureRun returns the script's run state.  It must run on the script's
// own goroutine -- between events, or where a handler in flight serves a take
// (serveTake, sleepFor) -- or in a synchronous world between drains.
func (s *Sim) captureRun() *ScriptRunJSON {
	r := &ScriptRunJSON{State: s.state}
	for _, g := range s.globalVars() {
		if v, ok := s.globals.Get(g.Name); ok {
			if r.Globals == nil {
				r.Globals = make(map[string]ValueJSON)
			}
			r.Globals[g.Name] = valueToJSON(v)
		}
	}
	now := s.clockNow()
	r.Time = now - s.timeBase

	s.schedMu.Lock()
	if s.timer > 0 && s.timerNext > 0 {
		r.Timer = s.timer
		r.TimerDue = max(s.timerNext-now, 0)
	}
	if q := s.sensorReq; q != nil && q.rate > 0 {
		r.Sensor = &SensorRunJSON{
			Name: q.name, ID: q.id, Type: q.typ,
			Range: q.rng, Arc: q.arc, Rate: q.rate,
			Due: max(s.sensorNext-now, 0),
		}
	}
	s.schedMu.Unlock()

	s.listenMu.Lock()
	for _, l := range s.listeners {
		r.Listens = append(r.Listens, ListenRunJSON{
			Handle: l.handle, Channel: l.channel,
			Name: l.name, ID: l.id, Msg: l.msg, Off: !l.active,
		})
	}
	r.NextListen = s.nextHandle
	s.listenMu.Unlock()

	if s.permGranted != 0 {
		r.Perms, r.PermKey = s.permGranted, s.permAgent
	}

	for _, ev := range s.queuedEvents() {
		r.Queue = append(r.Queue, eventToJSON(ev))
	}
	s.queueMu.Lock()
	if s.changedBits != 0 { // edits not reported yet
		r.Queue = append(r.Queue, eventToJSON(Event{Name: "changed", Args: []Value{IntVal(s.changedBits)}}))
	}
	s.queueMu.Unlock()
	if s.frame != nil {
		r.Frame = s.frame.toJSON(s)
	}
	return r
}

// eventToJSON encodes a queued or handled event.
func eventToJSON(ev Event) EventRunJSON {
	ej := EventRunJSON{Name: ev.Name, Detected: ev.Detected}
	for _, a := range ev.Args {
		ej.Args = append(ej.Args, valueToJSON(a))
	}
	return ej
}

// queuedEvents returns a copy of the events waiting in the queue, in order,
// leaving the queue as it was.  A channel cannot be read without taking from
// it, so the events are taken and put back under queueMu, which keeps senders
// (EnqueueEventDetected, pushLocked) and a reset's drain from slipping in
// between; the events keep their stamps (seq), so a later reset cut still
// applies to them.
func (s *Sim) queuedEvents() []Event {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	var held []any
	for {
		select {
		case m := <-s.ch:
			held = append(held, m)
			continue
		default:
		}
		break
	}
	var evs []Event
	for _, m := range held {
		select {
		case s.ch <- m:
		default:
		}
		if ev, ok := m.(Event); ok && ev.Name != resetMarker {
			evs = append(evs, ev)
		}
	}
	return evs
}

// snapshotRun captures the run state of a running script for a take.  In an
// async world the capture runs on the script's own goroutine: between
// events, or in the middle of a handler -- asleep in llSleep, or at its next
// statement -- which the copy then finishes (D81).  A handler that cannot be
// captured where it stands (see capturable) is waited for, for up to
// takeWait, and its end is what the take saves.  ok is false when the script
// could not be captured: it is no longer running, or its handler did not
// end in time.
func (s *Sim) snapshotRun() (r *ScriptRunJSON, ok bool) {
	if s.stopped.Load() {
		return nil, false
	}
	if s.loopDone == nil {
		return s.captureRun(), true
	}
	s.takeReq.Add(1)
	defer s.takeReq.Add(-1)
	reply := make(chan *ScriptRunJSON, 1)
	t := time.NewTimer(takeWait)
	defer t.Stop()
	select {
	case s.ctl <- func() { reply <- s.captureRun() }:
		// The loop runs the request as soon as it takes it.
		return <-reply, true
	case <-s.loopDone:
	case <-t.C:
	}
	return nil, false
}

// restoreRun puts a saved run state into a freshly built sim, before it is
// started: the state, the globals, the listens, the timer and sensor repeat
// and the llGetTime origin, all relative to now.  It reports false when the
// state does not fit the script (its state is gone from the source), in
// which case the script starts from the top instead.  The saved queue is
// returned for the caller to queue after its own initial events; an event
// whose arguments do not decode is left out.
func (s *Sim) restoreRun(r *ScriptRunJSON) ([]Event, bool) {
	if _, ok := s.states[r.State]; !ok {
		return nil, false
	}
	s.state = r.State
	for _, g := range s.globalVars() {
		j, ok := r.Globals[g.Name]
		if !ok {
			continue
		}
		// A value of another type than the declaration means the source
		// changed under the item; the declared initial value stands.
		if v, ok := valueFromJSON(j); ok && v.kind == Kind(g.Type) {
			s.globals.Define(g.Name, v)
		}
	}
	now := s.clockNow()
	s.timeBase = now - r.Time

	s.schedMu.Lock()
	if r.Timer > 0 {
		s.timer, s.timerNext = r.Timer, max(now+r.TimerDue, 1e-9)
	}
	if q := r.Sensor; q != nil && q.Rate > 0 {
		s.sensorReq = &sensorRequest{name: q.Name, id: q.ID, typ: q.Type, rng: q.Range, arc: q.Arc, rate: q.Rate}
		s.sensorNext = max(now+q.Due, 1e-9)
	}
	s.schedMu.Unlock()

	s.listenMu.Lock()
	for _, l := range r.Listens {
		s.listeners = append(s.listeners, listenRecord{
			handle: l.Handle, channel: l.Channel,
			name: l.Name, id: l.ID, msg: l.Msg, active: !l.Off,
		})
	}
	s.nextHandle = r.NextListen
	s.listenMu.Unlock()

	if r.Perms != 0 {
		s.permGranted, s.permAgent = r.Perms, r.PermKey
	}

	var queue []Event
	for _, ej := range r.Queue {
		if ev, ok := eventFromJSON(ej); ok {
			queue = append(queue, ev)
		}
	}
	if r.Frame != nil {
		s.restoreFrame(r.Frame)
	}
	return queue, true
}

// eventFromJSON decodes a saved queued event.
func eventFromJSON(ej EventRunJSON) (Event, bool) {
	ev := Event{Name: ej.Name, Detected: ej.Detected}
	for _, a := range ej.Args {
		v, ok := valueFromJSON(a)
		if !ok {
			return Event{}, false
		}
		ev.Args = append(ev.Args, v)
	}
	return ev, true
}

// takeScripts is objectInventoryJSON's take of the scripts: in the
// serialized object oj of obj, every script that is running gets its run
// state, and every script that was stopped (llSetScriptState FALSE) is
// stored stopped.  busy names the scripts whose run state could not be
// captured; they restart when the object is rezzed.
func takeScripts(obj *Object, oj *ObjectJSON) (busy []string) {
	for i, p := range obj.Prims {
		if i >= len(oj.Prims) {
			break
		}
		pb := p.Base()
		pb.Lock()
		sims := append([]*Sim(nil), pb.Scripts...)
		primName := pb.Name
		pb.Unlock()
		items := oj.Prims[i].Inventory
		for k := range items {
			if items[k].Type != "script" || items[k].Disabled {
				continue
			}
			var sim *Sim
			for _, s := range sims {
				if s.ScriptName == items[k].Name {
					sim = s
				}
			}
			if sim == nil {
				continue
			}
			if !sim.running.Load() {
				items[k].Disabled = true
				continue
			}
			if r, ok := sim.snapshotRun(); ok {
				items[k].Run = r
			} else if !sim.stopped.Load() {
				busy = append(busy, fmt.Sprintf("%q in %s", items[k].Name, primName))
			}
		}
	}
	return busy
}

// A handler in flight at the take (D81).
//
// Measured in live SL 2026-12-13 with slsh: a handler asleep in llSleep when
// its object is taken resumes after EVERY rez of the item (two llRezObject
// copies both printed the rest of it), and finishes before on_rez and the
// events queued at the take; the rest of its sleep is on the script's clock,
// which stands still in inventory (a 45 s sleep woke at script time 45.08,
// 7.5 s of inventory time later).  Measured again 2026-12-16 with slsh
// (LOCAL/inworld-tasks/D81-probe; take, then place from inventory):
//
//   - P1: two copies of one item both finished the sleeping handler, with its
//     locals (an llFrand drawn before the take) intact, then on_rez, then
//     the event queued behind it.
//   - P2: a BUSY handler (a 3,000,000-turn loop) is resumed the same way and
//     finishes the loop; its script clock stood still in inventory too.
//   - P3: a resumed handler that ends in a state change clears the queue as
//     any does: state_entry of the new state runs, and neither on_rez nor
//     the event saved at the take is ever delivered.
//   - P4: a copy taken again while finishing its resumed sleep resumes once
//     more and wakes on the same script clock (both stays in inventory
//     missing); the first rez's on_rez, still queued, comes after its own.
//
// A Go goroutine in the middle of the interpreter cannot be copied, let alone
// copied once per rez, so the simulator keeps a handler as something it can
// run again: its start (the event, the state, the globals it began with) and
// the results of the library calls it has made so far.  Everything else a
// handler does is a function of those, so running it again from its start
// with each library call answered from the record, and not performed, brings
// it to exactly where it stood -- locals, the call stack, a loop counter --
// and from the last recorded call on it runs for real.  A take finds the
// handler either asleep in llSleep (sleepFor serves it, and the rest of the
// sleep is saved) or busy, at its next statement or loop turn (checkAbort ->
// serveTake); a library call is never split.  What the calls did to the
// script's own run state (a listen, the timer, the queue) is in the rest of
// ScriptRunJSON, taken at the same moment, and what they did to the object
// is in the object.
//
// Recording runs in an async world only: in a synchronous one the take comes
// between drains, when no handler is in flight.  It costs a copy of the
// globals per event and an append per library call.  A handler past
// maxFrameCalls calls stops recording and is waited for as before.
//
// Unmeasured: a take that comes while a reset is pending (llResetOtherScript,
// or a script that removed itself) waits for the handler to end.

// maxFrameCalls bounds the library calls one handler's record holds.  A
// variable so tests can lower it.
var maxFrameCalls = 100000

// loggedCall is one library call a handler made, and its result.
type loggedCall struct {
	fn string
	v  Value
}

// frameLog records the handler a script is running, for a take.
type frameLog struct {
	ev         Event
	state      string
	globals    []Value // at the start, in globalVars order
	calls      []loggedCall
	over       bool      // past maxFrameCalls: not recorded
	sleepUntil time.Time // while asleep in llSleep: when the sleep ends
}

// frameReplay is a saved handler: one a rez handed over to run first
// (Sim.resume), and then the one being replayed (Sim.replay).
type frameReplay struct {
	ev       Event
	state    string
	calls    []loggedCall
	pos      int // calls answered so far
	sleeping bool
	sleep    float64 // seconds of the llSleep after the last call still to go
}

// newFrame starts the record of the handler for ev.
func (s *Sim) newFrame(ev Event) *frameLog {
	gv := s.globalVars()
	f := &frameLog{ev: ev, state: s.state, globals: make([]Value, len(gv))}
	for i, g := range gv {
		f.globals[i], _ = s.globals.Get(g.Name)
	}
	return f
}

// record adds a library call's result.
func (f *frameLog) record(fn string, v Value) {
	if f.over {
		return
	}
	if len(f.calls) >= maxFrameCalls {
		f.over, f.calls = true, nil
		return
	}
	f.calls = append(f.calls, loggedCall{fn, v})
}

// toJSON encodes the handler as it stands now.
func (f *frameLog) toJSON(s *Sim) *FrameRunJSON {
	j := &FrameRunJSON{State: f.state, Event: eventToJSON(f.ev)}
	for i, g := range s.globalVars() {
		if f.globals[i].kind == 0 {
			continue
		}
		if j.Globals == nil {
			j.Globals = make(map[string]ValueJSON)
		}
		j.Globals[g.Name] = valueToJSON(f.globals[i])
	}
	for _, c := range f.calls {
		cj := CallRunJSON{Fn: c.fn}
		if c.v.kind != 0 {
			v := valueToJSON(c.v)
			cj.Result = &v
		}
		j.Calls = append(j.Calls, cj)
	}
	if !f.sleepUntil.IsZero() {
		j.Sleeping = true
		j.Sleep = max(time.Until(f.sleepUntil).Seconds(), 0)
	}
	return j
}

// capturable reports whether a take may capture the handler where it stands:
// it is recorded, it is not being replayed, and no reset or removal is
// waiting to cut it short.
func (s *Sim) capturable() bool {
	f := s.frame
	return f != nil && !f.over && s.replay == nil && !s.resetGrace &&
		!s.resetReq.Load() && !s.dying.Load() && !s.abort.Load()
}

// serveTake runs the captures that takes have asked for, in the middle of a
// busy handler: checkAbort calls it, between statements and library calls.
func (s *Sim) serveTake() {
	if !s.capturable() {
		return
	}
	for {
		select {
		case f := <-s.ctl:
			f()
		default:
			return
		}
	}
}

// callBuiltin makes a library call: answered from the record while a resumed
// handler is replayed, made for real otherwise, and recorded either way.
func (s *Sim) callBuiltin(fn string, bf func(*Sim, []Value) Value, args []Value) Value {
	if p := s.replay; p != nil {
		if v, ok := p.next(s, fn); ok {
			if s.frame != nil {
				s.frame.record(fn, v)
			}
			return v
		}
		if p.sleeping && p.pos == len(p.calls) && fn == "llSleep" {
			// The sleep the take interrupted: only the rest of it.
			args = []Value{{kind: KFloat, fval: p.sleep}}
		}
	}
	r := s.invoke(bf, args)
	if s.frame != nil {
		s.frame.record(fn, r)
	}
	dt := fnSleep[fn]
	if s.missed {
		s.missed = false
		dt++
	}
	if dt > 0 && s.inCall == 0 && !s.stopped.Load() {
		s.sleep(dt, true)
	}
	return r
}

// invoke runs a library function, counting it in inCall.
func (s *Sim) invoke(bf func(*Sim, []Value) Value, args []Value) Value {
	s.inCall++
	defer func() { s.inCall-- }()
	return bf(s, args)
}

// next answers the replayed handler's next library call from the record.
// ok is false when the record has run out -- the handler is live from here
// -- or no longer matches the source, which then also ends the replay.
func (p *frameReplay) next(s *Sim, fn string) (Value, bool) {
	if p.pos < len(p.calls) {
		c := p.calls[p.pos]
		if c.fn == fn {
			p.pos++
			if p.pos == len(p.calls) && !p.sleeping {
				s.replay = nil
			}
			return c.v, true
		}
		fmt.Fprintf(s.Out, "[sim] %s: resumed handler calls %s where it called %s; it goes on live from here\n",
			s.ScriptName, fn, c.fn)
		p.sleeping = false
	}
	s.replay = nil
	return Value{}, false
}

// restoreFrame takes over a saved handler for runResume, and puts back the
// globals it started with.  A frame that does not decode is dropped: the
// script then goes on from the globals at the take, as if the handler had
// ended there.
func (s *Sim) restoreFrame(fj *FrameRunJSON) {
	if fj.State != s.state {
		return
	}
	ev, ok := eventFromJSON(fj.Event)
	if !ok {
		return
	}
	p := &frameReplay{ev: ev, state: fj.State, sleeping: fj.Sleeping, sleep: fj.Sleep}
	for _, c := range fj.Calls {
		var v Value
		if c.Result != nil {
			if v, ok = valueFromJSON(*c.Result); !ok {
				return
			}
		}
		p.calls = append(p.calls, loggedCall{c.Fn, v})
	}
	for _, g := range s.globalVars() {
		j, ok := fj.Globals[g.Name]
		if !ok {
			continue
		}
		if v, ok := valueFromJSON(j); ok && v.kind == Kind(g.Type) {
			s.globals.Define(g.Name, v)
		}
	}
	s.resume = p
}

// runResume runs the handler a rez handed over, before any event: replayed
// up to where the take found it, then live to its end.  It reports whether
// there was one.
func (s *Sim) runResume() bool {
	p := s.resume
	if p == nil {
		return false
	}
	s.resume = nil
	if len(p.calls) > 0 || p.sleeping {
		s.replay = p
	}
	s.dispatchFrame(p.ev)
	s.replay = nil
	return true
}
