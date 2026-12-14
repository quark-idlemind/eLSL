package simulator_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// -- llRemoteLoadScriptPin: the start parameter belongs to the ITEM (D58) -----
//
// Measured in live SL 2026-08-03 (V5, section 5): a script delivered with
// running=FALSE and started by hand minutes later still reads the parameter
// the sender passed, so SL keeps it with the inventory item, not with a
// running script.  The take-and-rez half is in cli_test.go
// (TestStartParamDoesNotSurviveTakeAndRez), because "taking" is the embed
// command.

func itemNamed(t *testing.T, p simulator.Prim, name string) simulator.InventoryItem {
	t.Helper()
	pb := p.Base()
	pb.Lock()
	defer pb.Unlock()
	for _, it := range pb.Inventory {
		if it.Name == name {
			return it
		}
	}
	t.Fatalf("no inventory item %q in %+v", name, pb.Inventory)
	return simulator.InventoryItem{}
}

func scriptsNamed(p simulator.Prim, name string) (named, total int) {
	pb := p.Base()
	pb.Lock()
	defer pb.Unlock()
	for _, s := range pb.Scripts {
		if s.ScriptName == name {
			named++
		}
	}
	return named, len(pb.Scripts)
}

// TestRemoteLoadStoppedKeepsStartParam: a delivery with running=FALSE starts
// nothing, but the item carries the parameter, and starting it by hand later
// (the viewer's Running tick box) reads it back, with no on_rez.
func TestRemoteLoadStoppedKeepsStartParam(t *testing.T) {
	for _, param := range []int32{0, 1, -7, 424242, 2147483647} {
		w, a, b, buf := v5Rig(t, true)
		v5Send(t, w, a, "sender", v5Sender(b.Base().UUID, "payload", 4217, param, "FALSE"))

		if strings.Contains(buf.String(), "PL ") {
			t.Fatalf("param %d: a stopped delivery said something: %q", param, buf.String())
		}
		item := itemNamed(t, b, "payload")
		if !item.Disabled || item.StartParam != param {
			t.Fatalf("param %d: delivered item = disabled %v, StartParam %d", param, item.Disabled, item.StartParam)
		}

		buf.Reset()
		if sim := w.StartStoppedScript(b, "payload"); sim == nil {
			t.Fatalf("param %d: StartStoppedScript found nothing to start", param)
		}
		w.DrainAll()
		got := buf.String()
		if want := fmt.Sprintf("PL 1 state_entry | sp=%d", param); !strings.Contains(got, want) {
			t.Errorf("param %d: missing %q in %q", param, want, got)
		}
		if strings.Contains(got, "on_rez") || strings.Contains(got, "PL 2") {
			t.Errorf("param %d: a hand start runs state_entry and nothing else, got %q", param, got)
		}
		if itemNamed(t, b, "payload").Disabled {
			t.Errorf("param %d: the item should be enabled once started", param)
		}
	}
}

// TestStartStoppedScriptRefuses: only a stopped script item can be started by
// hand.
func TestStartStoppedScriptRefuses(t *testing.T) {
	w, a, b, _ := v5Rig(t, true)
	if sim := w.StartStoppedScript(b, "witness"); sim != nil {
		t.Error("witness is already running; there is nothing to start")
	}
	if sim := w.StartStoppedScript(b, "nosuch"); sim != nil {
		t.Error("no such item")
	}
	if sim := w.StartStoppedScript(a, "note"); sim != nil {
		t.Error("a notecard is not a script")
	}
	if n, total := scriptsNamed(b, "witness"); n != 1 || total != 1 {
		t.Errorf("B scripts = %d named witness of %d, want 1 of 1", n, total)
	}
	// A stopped script starts once, not twice.
	if sim := w.StartStoppedScript(a, "payload"); sim == nil {
		t.Fatal("A's payload is stopped and should start")
	}
	if sim := w.StartStoppedScript(a, "payload"); sim != nil {
		t.Error("a second start of the same script must find it already running")
	}
}

// TestStartParamRezBeatsItem: a rez parameter replaces the one the item
// carries; with no rez the item's value is what the script reads.
func TestStartParamRezBeatsItem(t *testing.T) {
	for _, tc := range []struct {
		name  string
		rez   bool
		param int32
		want  int32
	}{
		{"no rez, item value", false, 0, 424242},
		{"rez parameter wins", true, 9, 9},
		{"a rez of 0 is still a rez", true, 0, 0},
	} {
		w, _, b, buf := v5Rig(t, true)
		item := simulator.InventoryItem{
			Name: "p", Type: simulator.InventoryScript, StartParam: 424242,
			Data: `default { state_entry() { llOwnerSay("sp=" + (string)llGetStartParameter()); } }`,
		}
		var sim *simulator.Sim
		if tc.rez {
			sim = w.StartScript(b, item, simulator.Event{Name: "on_rez", Args: []simulator.Value{simulator.IntVal(tc.param)}})
		} else {
			sim = w.StartScript(b, item)
		}
		if sim == nil {
			t.Fatalf("%s: did not start", tc.name)
		}
		w.DrainAll()
		if want := fmt.Sprintf("sp=%d", tc.want); !strings.Contains(buf.String(), want) {
			t.Errorf("%s: want %q in %q", tc.name, want, buf.String())
		}
	}
}

// TestStartParamInWorldJSON: the field is visible in the world JSON as
// "startparam" -- written for an item that carries one, omitted when it is 0,
// and read back.
func TestStartParamInWorldJSON(t *testing.T) {
	w, a, b, _ := v5Rig(t, true)
	v5Send(t, w, a, "sender", v5Sender(b.Base().UUID, "payload", 4217, -7, "FALSE"))

	data, err := simulator.MarshalObjects(w.Objects())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"startparam": -7`) {
		t.Errorf("the delivered item should carry startparam -7 in the JSON:\n%s", data)
	}
	if n := strings.Count(string(data), `"startparam"`); n != 1 {
		t.Errorf("only the delivered item has a parameter, got %d startparam fields", n)
	}

	objs, err := simulator.ParseObjects(data)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, o := range objs {
		for _, p := range o.Prims {
			for _, it := range p.Base().Inventory {
				if it.Name == "payload" && it.Disabled && it.StartParam == -7 {
					found = true
				}
			}
		}
	}
	if !found {
		t.Errorf("startparam did not survive a save and load:\n%s", data)
	}
}

// TestStartParamLostOnReset: measured in live SL 2026-12-13 (D58, 2 runs), a
// script delivered with start parameter 77 read 77 in its first state_entry
// and 0 in the state_entry after its own llResetScript.  The rezzed case is
// not measured; it is assumed to behave the same.
func TestStartParamLostOnReset(t *testing.T) {
	const src = `default { state_entry() {
		integer p = llGetStartParameter();
		llOwnerSay("sp=" + (string)p);
		if (p != 0) llResetScript();
	} }`
	for _, rez := range []bool{false, true} {
		w, _, b, buf := v5Rig(t, true)
		item := simulator.InventoryItem{Name: "r", Type: simulator.InventoryScript, Data: src, StartParam: 77}
		var sim *simulator.Sim
		if rez {
			sim = w.StartScript(b, item, simulator.Event{Name: "on_rez", Args: []simulator.Value{simulator.IntVal(77)}})
		} else {
			sim = w.StartScript(b, item)
		}
		if sim == nil {
			t.Fatal("did not start")
		}
		w.DrainAll()
		if got, want := buf.String(), "sp=77\nsp=0\n"; got != want {
			t.Errorf("rez=%v: got %q, want %q", rez, got, want)
		}
	}
}
