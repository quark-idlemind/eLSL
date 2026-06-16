package simulator

// Event represents a queued LSL event to dispatch.
type Event struct {
	Name string
	Args []Value
	// Detected carries the per-detection context for detection events (touch,
	// collision, sensor); the llDetected* family indexes into it.  nil for
	// every non-detection event.
	Detected []DetectedRecord
}

// control flow signals (used with panic/recover)

type returnSignal struct{ val Value }
type jumpSignal struct{ label string }
type stateSignal struct{ name string }

// stopEvent is sent on Sim.ch to terminate the Run loop (e.g. by llRemoveInventory).
type stopEvent struct{}
