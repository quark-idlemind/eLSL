package simulator

// Event represents a queued LSL event to dispatch.
type Event struct {
	Name string
	Args []Value
	// Detected carries the per-detection context for detection events (touch,
	// collision, sensor); the llDetected* family indexes into it.  nil for
	// every non-detection event.
	Detected []DetectedRecord
	// seq is the stamp EnqueueEvent gave the event, in queue order: a reset
	// by another script drops the events stamped up to its cut (D80).
	seq uint64
}

// control flow signals (used with panic/recover)

type returnSignal struct{ val Value }
type jumpSignal struct{ label string }
type stateSignal struct{ name string }

// resetSignal unwinds llResetScript.  Unlike returnSignal it is NOT caught at a
// function boundary: measured in-world 2026-07-28, llResetScript takes effect
// IMMEDIATELY -- a call in the middle of an expression never yields a value and
// the whole handler stops, so the signal has to reach execEvent.
type resetSignal struct{}

// abortSignal unwinds a handler that Abort has given up on.  It is not a
// language construct like the three above -- no LSL statement raises it --
// but it travels the same way, because there is no other way out of a
// statement the interpreter is in the middle of.
//
// Only execEvent catches it.  The recover sites in execBlock, execLoop and
// callFunction re-panic anything they do not recognise, so a script cannot
// swallow its own abort on the way out.
type abortSignal struct{}

// stopEvent is sent on Sim.ch to terminate the Run loop (e.g. by llRemoveInventory).
type stopEvent struct{}
