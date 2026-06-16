package simulator

// Category H: interactive UI over a channel (llDialog / llTextBox).  Opening a
// dialog registers a PendingDialog on the World; a driver (the CLI "reply"
// command) injects the avatar's chosen button or typed text back as a listen on
// the dialog's channel, reusing the existing llListen machinery.  Without a
// driver the dialog is just logged and never answered -- a graceful no-op.

// PendingDialog is a dialog or text box awaiting the recipient avatar's reply.
type PendingDialog struct {
	Agent   string    // recipient avatar UUID
	Channel int32     // channel the reply arrives on as a listen
	Message string    // prompt text
	Buttons []string  // dialog buttons; nil/empty for a text box
	Source  *PrimBase // prim that opened the dialog (receives the listen)
	TextBox bool      // true for llTextBox (free-text reply, no buttons)
}

// AddDialog registers a pending dialog (newest last).
func (w *World) AddDialog(d *PendingDialog) {
	w.mu.Lock()
	w.dialogs = append(w.dialogs, d)
	w.mu.Unlock()
}

// validButton reports whether a button dialog accepts response (a text box
// accepts anything).
func (d *PendingDialog) validButton(response string) bool {
	if d.TextBox {
		return true
	}
	for _, b := range d.Buttons {
		if b == response {
			return true
		}
	}
	return false
}

// ReplyDialog answers the most recent pending dialog for agent: it validates the
// response (a dialog button must match; a text box takes any string), removes
// the dialog, and delivers a listen on its channel -- sender = the agent -- to
// the source prim's matching scripts.  Returns false if no pending dialog for
// the agent accepts the response.
func (w *World) ReplyDialog(agent, response string) bool {
	w.mu.Lock()
	idx := -1
	for i := len(w.dialogs) - 1; i >= 0; i-- {
		if w.dialogs[i].Agent == agent && w.dialogs[i].validButton(response) {
			idx = i
			break
		}
	}
	if idx < 0 {
		w.mu.Unlock()
		return false
	}
	d := w.dialogs[idx]
	w.dialogs = append(w.dialogs[:idx], w.dialogs[idx+1:]...)
	w.mu.Unlock()

	name := ""
	if a := w.FindAgent(agent); a != nil {
		a.Lock()
		name = a.Name
		a.Unlock()
	}
	listenArgs := []Value{IntVal(d.Channel), StringVal(name), KeyVal(agent), StringVal(response)}
	src := d.Source
	if src == nil {
		return true
	}
	src.Lock()
	scripts := append([]*Sim(nil), src.Scripts...)
	src.Unlock()
	for _, sim := range scripts {
		if sim.ShouldDeliver(d.Channel, name, agent, response) {
			sim.EnqueueEvent("listen", listenArgs...)
		}
	}
	return true
}
