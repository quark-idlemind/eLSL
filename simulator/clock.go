package simulator

// The virtual wall clock.  Scripts never read the host clock while running:
// llGetTimestamp and friends derive from a virtual clock that starts at the
// host's current time and advances only via llSleep, the async world ticker,
// the CLI "tick"/"time" commands, AdvanceClock, or the simSetTime /
// simAutoAdvance simulator-only builtins.  This makes time-dependent scripts
// (year-end rollover, timer schedules) testable deterministically.
//
// A Sim attached to a World shares the World's clock (epoch + World.now) so
// every script in a simulation agrees on the time.  A worldless Sim (legacy
// single-script mode, unit tests) carries its own epoch/localNow; those
// fields are only touched from the script's goroutine, so they need no lock.

import (
	"fmt"
	"time"

	"github.com/quark-idlemind/elsl/script/definitions"
)

// sltLocation is the Second Life (US Pacific) time zone used by
// llGetWallclock, falling back to the host's local zone if unavailable.
var sltLocation = func() *time.Location {
	if loc, err := time.LoadLocation("America/Los_Angeles"); err == nil {
		return loc
	}
	return time.Local
}()

// clockNow returns the sim's virtual time in seconds: the World clock when
// attached, the sim-local clock otherwise.
func (s *Sim) clockNow() float64 {
	if s.World != nil {
		return s.World.Now()
	}
	return s.localNow
}

// SimTime returns the current simulated wall-clock time (UTC).
func (s *Sim) SimTime() time.Time {
	if s.World != nil {
		return s.World.SimTime()
	}
	return s.epoch.Add(secsToDuration(s.localNow))
}

// SetSimTime repositions the simulated wall clock so SimTime() == t.  The
// virtual clock itself is not disturbed, so pending timer and sensor
// schedules (which live on the virtual clock) keep their remaining time.
func (s *Sim) SetSimTime(t time.Time) {
	if s.World != nil {
		s.World.SetSimTime(t)
		return
	}
	s.epoch = t.UTC().Add(-secsToDuration(s.localNow))
}

// AdvanceClock advances the virtual clock by dt seconds and fires any timer
// events that have come due.  With a World attached this is
// World.AdvanceTime, which also services sensor repeats and every other sim;
// a worldless sim advances its local clock and services only its own
// llSetTimerEvent schedule.
func (s *Sim) AdvanceClock(dt float64) {
	if dt <= 0 {
		return
	}
	if s.World != nil {
		s.World.AdvanceTime(dt)
		return
	}
	s.localNow += dt
	now := s.localNow
	s.schedMu.Lock()
	timer, tNext := s.timer, s.timerNext
	var ticks int
	for timer > 0 && tNext > 0 && tNext <= now && ticks < maxCatchUp {
		tNext += timer
		ticks++
	}
	if ticks > 0 {
		s.timerNext = tNext
	}
	s.schedMu.Unlock()
	for i := 0; i < ticks; i++ {
		s.EnqueueEvent("timer")
	}
}

// Elapsed returns the llGetTime clock: virtual seconds since script start or
// the last llResetTime / llGetAndResetTime.
func (s *Sim) Elapsed() float64 {
	return s.clockNow() - s.timeBase
}

// resetElapsed zeroes the llGetTime clock.
func (s *Sim) resetElapsed() {
	s.timeBase = s.clockNow()
}

func secsToDuration(secs float64) time.Duration {
	return time.Duration(secs * float64(time.Second))
}

// simTimestampLayouts are the formats ParseSimTime accepts, tried in order.
// The first is the llGetTimestamp / RFC 3339 form; a timestamp without a
// zone is taken as UTC.
var simTimestampLayouts = []string{
	"2006-01-02T15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02",
}

// ParseSimTime parses a simSetTime / CLI "time" timestamp.
func ParseSimTime(ts string) (time.Time, error) {
	for _, layout := range simTimestampLayouts {
		if t, err := time.ParseInLocation(layout, ts, time.UTC); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("cannot parse timestamp %q", ts)
}

// AddSimFunctions registers the simulator-only builtin functions in defs so
// the parser accepts scripts that call them.  elslsim calls this after
// loading the standard definitions; plain elslc does not, so these
// functions stay simulator-only and never appear in emitted LSL.
func AddSimFunctions(defs *definitions.Definitions) {
	defs.Functions["simSetTime"] = definitions.Function{
		Arguments: []map[string]definitions.Type{
			{"timestamp": {
				Type:    "string",
				ToolTip: "New wall-clock time, e.g. \"2026-12-31T23:59:55.000000Z\"",
			}},
		},
		ToolTip: "Set the simulated wall clock (elslsim only).  Pending timers keep their remaining time.",
	}
	defs.Functions["simAutoAdvance"] = definitions.Function{
		Arguments: []map[string]definitions.Type{
			{"delta": {
				Type:    "float",
				ToolTip: "Seconds to advance after each event; 0 disables",
			}},
		},
		ToolTip: "Advance the simulated clock delta seconds after every dispatched event (elslsim only).",
	}
}
