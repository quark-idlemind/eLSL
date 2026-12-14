package simulator

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// The start parameter a script item carries (D58, V5) must not survive a take
// and a rez: an object taken into inventory and rezzed again gives its scripts
// the REZ parameter, not whatever a llRemoteLoadScriptPin once passed.  In the
// simulator "taking" is the embed command and "rezzing" is llRezObject.

const spReporter = `default { state_entry() { llOwnerSay("sp=" + (string)llGetStartParameter()); } }`

// spWorld builds a world with Egg (holding a stopped script that carries start
// parameter 424242, as a running=FALSE delivery leaves it) and Holder (holding
// a script that rezzes the embedded Egg with the given rez parameter).
func spWorld(t *testing.T, rezParam int) (*CLIState, *bytes.Buffer) {
	t.Helper()
	egg := cliBox("Egg", Vector{128, 128, 25})
	holder := cliBox("Holder", Vector{129, 128, 25})
	egg.Inventory = []InventoryItem{{
		Name: "payload", Type: InventoryScript, Data: spReporter,
		Disabled: true, StartParam: 424242,
	}}
	holder.Inventory = []InventoryItem{{
		Name: "rezzer", Type: InventoryScript,
		Data: fmt.Sprintf(`default { state_entry() { llRezObject("egg", <130,128,25>, ZERO_VECTOR, ZERO_ROTATION, %d); } }`, rezParam),
	}}
	var buf bytes.Buffer
	state := cliState([]*Object{egg.Object, holder.Object})
	state.Out = &buf
	state.World.SetOutput(&buf)
	state.World.SetLoader(func(name string, src []byte) *script.Script {
		r := script.New(nil).Parse(os.Stdout, name, src)
		if r.Fatal || r.Script == nil || r.Script.Failed {
			return nil
		}
		return r.Script
	})
	return state, &buf
}

func TestStartParamDoesNotSurviveTakeAndRez(t *testing.T) {
	for _, rezParam := range []int{0, 9} {
		state, buf := spWorld(t, rezParam)
		run := func(line string) {
			t.Helper()
			if !ProcessCommand(tokenize(t, line), state) {
				t.Fatalf("%q returned quit", line)
			}
		}
		holder := state.findPrim("Holder").Base()

		run("embed Holder Egg egg") // the take
		var taken string
		holder.Lock()
		for _, it := range holder.Inventory {
			if it.Name == "egg" {
				taken = it.Data
			}
		}
		holder.Unlock()
		if taken == "" {
			t.Fatal("embed stored nothing")
		}
		if strings.Contains(taken, "startparam") || strings.Contains(taken, "424242") {
			t.Errorf("rez %d: the taken object still carries the start parameter:\n%s", rezParam, taken)
		}
		// The take copies; the original keeps what it had.
		egg := state.findPrim("Egg").Base()
		egg.Lock()
		kept := egg.Inventory[0].StartParam
		egg.Unlock()
		if kept != 424242 {
			t.Errorf("rez %d: taking changed the original item: StartParam = %d", rezParam, kept)
		}

		// The rez.
		for _, o := range state.World.Objects() {
			if o.Prims[0].Base().Name == "Holder" {
				state.World.StartObject(o)
			}
		}
		state.World.DrainAll()
		var rezzed Prim
		for _, o := range state.World.Objects() {
			p := o.Prims[0]
			if p.Base().Name == "Egg" && p != state.findPrim("Egg") {
				rezzed = p
			}
		}
		if rezzed == nil {
			t.Fatalf("rez %d: nothing was rezzed", rezParam)
		}
		if strings.Contains(buf.String(), "sp=") {
			t.Fatalf("rez %d: the rezzed script was stopped and must not run: %q", rezParam, buf.String())
		}
		rb := rezzed.Base()
		rb.Lock()
		got := rb.Inventory[0].StartParam
		rb.Unlock()
		if got != int32(rezParam) {
			t.Errorf("rez %d: the rezzed script item carries StartParam %d, want the rez parameter", rezParam, got)
		}

		// Start it by hand, with the CLI command.
		rb.Lock()
		rb.Name = "RezzedEgg" // addressable apart from the original
		rb.Unlock()
		run("start RezzedEgg payload")
		state.World.DrainAll()
		if want := fmt.Sprintf("sp=%d", rezParam); !strings.Contains(buf.String(), want) || strings.Contains(buf.String(), "sp=424242") {
			t.Errorf("rez %d: started by hand it should read %q, got %q", rezParam, want, buf.String())
		}
	}
}

// TestStartCommandReadsDeliveredParam: with no take and no rez, the start
// command runs a stopped script with the parameter its item carries.
func TestStartCommandReadsDeliveredParam(t *testing.T) {
	state, buf := spWorld(t, 0)
	if !ProcessCommand(tokenize(t, "start Egg payload"), state) {
		t.Fatal("start returned quit")
	}
	state.World.DrainAll()
	if got := buf.String(); !strings.Contains(got, "sp=424242") {
		t.Errorf("want sp=424242, got %q", got)
	}
	// Already running: a second start finds nothing stopped.
	buf.Reset()
	ProcessCommand(tokenize(t, "start Egg payload"), state)
	state.World.DrainAll()
	if strings.Contains(buf.String(), "sp=") {
		t.Errorf("a running script must not be started again, got %q", buf.String())
	}
}

// A stopped script of a rezzed object counts llGetTime from the rez, not from
// the moment somebody starts it (D77; measured in live SL 2026-12-13, 1 run:
// started 20 s after the rez, it read 20.4 in its first state_entry).
func TestStoppedScriptTimeCountsFromRez(t *testing.T) {
	state, buf := spWorld(t, 0)
	egg := state.findPrim("Egg").Base()
	egg.Lock()
	egg.Inventory[0].Data = `default { state_entry() { llOwnerSay("t=" + (string)((integer)llGetTime())); } }`
	egg.Unlock()
	if !ProcessCommand(tokenize(t, "embed Holder Egg egg"), state) {
		t.Fatal("embed returned quit")
	}
	for _, o := range state.World.Objects() {
		if o.Prims[0].Base().Name == "Holder" {
			state.World.StartObject(o)
		}
	}
	state.World.DrainAll()
	for _, o := range state.World.Objects() {
		if p := o.Prims[0]; p.Base().Name == "Egg" && p != state.findPrim("Egg") {
			p.Base().Lock()
			p.Base().Name = "RezzedEgg"
			p.Base().Unlock()
		}
	}
	state.World.AdvanceTime(5)
	if !ProcessCommand(tokenize(t, "start RezzedEgg payload"), state) {
		t.Fatal("start returned quit")
	}
	state.World.DrainAll()
	if got := buf.String(); !strings.HasSuffix(strings.TrimSpace(got), "t=5") {
		t.Errorf("got %q, want t=5", got)
	}
}
