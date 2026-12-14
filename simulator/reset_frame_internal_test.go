package simulator

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// A target that performs a reset the moment it can still drops what the
// caller sends after the call in the same frame (D80).  The interleaving is
// forced here: the target tries to reset between the call and the caller's
// next llMessageLinked, as a fast goroutine would in an async world.  Measured
// in live SL (D77): sent in the same timestamp as the call, dropped 32 of 32.
func TestResetOtherScriptDropsTheRestOfTheFrame(t *testing.T) {
	load := func(name string, src []byte) *script.Script {
		r := script.New(nil).Parse(os.Stdout, name, src)
		if r.Fatal || r.Script == nil || r.Script.Failed {
			return nil
		}
		return r.Script
	}
	obj := NewCubeObject("O", "00000000-0000-0000-0000-0000000000aa", Vector{0, 0, 0})
	obj.Prims[0].Base().Inventory = []InventoryItem{
		{Name: "vic", Type: InventoryScript, StartParam: 77, Data: `default {
			state_entry() { llOwnerSay("VIC state_entry sp=" + (string)llGetStartParameter()); }
			link_message(integer s, integer n, string m, key id) { llOwnerSay("VIC link " + m); }
		}`},
		{Name: "ctl", Type: InventoryScript, Data: `default { state_entry() { } }`},
	}
	var buf bytes.Buffer
	w := NewWorld(obj)
	w.SetOutput(&buf)
	w.SetLoader(load)
	sims := w.StartObject(obj)
	w.DrainAll()
	if len(sims) != 2 {
		t.Fatalf("started %d scripts", len(sims))
	}
	vic, ctl := sims[0], sims[1]
	buf.Reset()

	send := func(m string) {
		ctl.builtins["llMessageLinked"](ctl, []Value{IntVal(LINK_THIS), IntVal(0), StringVal(m), StringVal("")})
	}
	ctl.builtins["llResetOtherScript"](ctl, []Value{StringVal("vic")})
	vic.takeReset(nil) // as early as the target could
	send("early")
	ctl.endFrame() // llSleep or the end of the handler
	vic.takeReset(nil)
	send("late")
	w.DrainAll()
	got := strings.TrimSpace(buf.String())
	if want := "VIC state_entry sp=0\nVIC link late"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
