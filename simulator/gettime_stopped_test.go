package simulator_test

import (
	"strings"
	"testing"
)

// -- llGetTime of a script started by hand (D77) ------------------------------
//
// Measured in live SL 2026-12-13 (D75, D77; 3 runs): a script delivered
// stopped by llRemoteLoadScriptPin and started 5 s later with
// llSetScriptState(TRUE) read 8.9 s from llGetTime in its first state_entry:
// the clock counts from the delivery.  A reset of the stopped item by another
// script changed nothing; a reset of the running script (llResetScript or
// llResetOtherScript) zeroes the clock, as does llResetTime; stopping and
// starting a running script does not.

func TestGetTimeOfAStoppedItemCountsFromDelivery(t *testing.T) {
	w, a, b, buf := v5Rig(t, true)
	pa := a.Base()
	pa.Lock()
	item := scriptItem("tp", `default { state_entry() {
		llOwnerSay("TP time=" + (string)((integer)llGetTime()));
	} link_message(integer s, integer n, string m, key id) {
		if (m == "reset") llResetScript();
		else llOwnerSay("TP time=" + (string)((integer)llGetTime()));
	} }`)
	item.Disabled = true
	pa.Inventory = append(pa.Inventory, item)
	pa.Unlock()
	v5Send(t, w, a, "sender", v5Sender(b.Base().UUID, "tp", 4217, 3, "FALSE"))
	buf.Reset()
	w.AdvanceTime(5)
	w.DrainAll()
	// Another script's reset leaves the stopped item alone.
	v5Send(t, w, b, "rs", `default { state_entry() { llResetOtherScript("tp"); } }`)
	w.AdvanceTime(2)
	if w.StartStoppedScript(b, "tp") == nil {
		t.Fatal("nothing to start")
	}
	w.DrainAll()
	if got := strings.TrimSpace(buf.String()); got != "TP time=10" {
		t.Errorf("first state_entry: got %q, want the 10 s since the delivery (the sender sleeps 3 of them)", got)
	}
	buf.Reset()
	w.AdvanceTime(3)
	v5Send(t, w, b, "q", `default { state_entry() { llMessageLinked(LINK_THIS, 0, "ask", ""); } }`)
	if got := strings.TrimSpace(buf.String()); got != "TP time=13" {
		t.Errorf("later: got %q, want 13", got)
	}
	buf.Reset()
	v5Send(t, w, b, "r", `default { state_entry() { llMessageLinked(LINK_THIS, 0, "reset", ""); } }`)
	w.AdvanceTime(1)
	v5Send(t, w, b, "q2", `default { state_entry() { llMessageLinked(LINK_THIS, 0, "ask", ""); } }`)
	if got := strings.TrimSpace(buf.String()); got != "TP time=0\nTP time=1" {
		t.Errorf("after llResetScript: got %q, want the clock back at 0 and then 1", got)
	}
}
