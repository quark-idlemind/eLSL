package simulator

// Event represents a queued LSL event to dispatch.
type Event struct {
	Name string
	Args []Value
}

// control flow signals (used with panic/recover)

type returnSignal struct{ val Value }
type jumpSignal struct{ label string }
type stateSignal struct{ name string }

// stopEvent is sent on Sim.ch to terminate the Run loop (e.g. by llRemoveInventory).
type stopEvent struct{}
