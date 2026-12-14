package simulator_test

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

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

// -- llRemoteLoadScriptPin over a script of the same name (D59) ---------------
//
// In SL the replaced script is destroyed.  elslsim kept the old Sim running in
// the prim beside the new one, so two scripts answered for one item.
//
// Measured in live SL 2026-12-13 (D59; two objects, a same-named script in
// each, the sender delivering a copy of itself over the other; 2 runs mid-event,
// 3 idle): the old script is gone the moment the delivery lands.  Mid-event, in
// llSleep(2.5), it never printed what followed the sleep, and neither its queued
// link_message nor its timer tick ever ran; idle, its timer stopped ticking
// after "V timer 1" and it never saw the link_message the new copy sent.  It is
// not told about the change either.  The replacement starts from the top with
// the sent parameter, and the object's script count does not change.

// oldPayloadSrc is the victim: everything it can have pending or registered,
// each tagged OLD so a survivor is unmistakable.
const oldPayloadSrc = `default
{
	state_entry()
	{
		llOwnerSay("OLD state_entry");
		llListen(-5, "", "", "");
		llSetTimerEvent(1.0);
	}
	listen(integer c, string n, key id, string m) { llOwnerSay("OLD heard " + m); }
	timer() { llOwnerSay("OLD timer"); }
	changed(integer c) { llOwnerSay("OLD changed"); }
}`

// redeliverer chatters on the victim's channel before and after the delivery,
// so one message is still queued for the old script when it is replaced.
func redeliverer(key string, running string) string {
	return fmt.Sprintf(`default { state_entry() {
		llRegionSay(-5, "before");
		llRemoteLoadScriptPin((key)"%s", "payload", 4217, %s, 7);
		llRegionSay(-5, "after");
	} }`, key, running)
}

func TestRemoteLoadReplacesRunningScript(t *testing.T) {
	w, a, b, buf := v5RigWith(t, true,
		simulator.InventoryItem{Name: "payload", Type: simulator.InventoryScript, Data: oldPayloadSrc})
	// Proof the victim is alive before it is replaced.
	if n, _ := scriptsNamed(b, "payload"); n != 1 {
		t.Fatalf("setup: %d scripts named payload, want 1", n)
	}
	w.AdvanceTime(1)
	w.DrainAll()
	if !strings.Contains(buf.String(), "OLD timer") {
		t.Fatalf("setup: the victim's timer never fired: %q", buf.String())
	}
	buf.Reset()

	v5Send(t, w, a, "sender", redeliverer(b.Base().UUID, "TRUE"))
	w.AdvanceTime(5)
	w.DrainAll()
	got := buf.String()

	if n, total := scriptsNamed(b, "payload"); n != 1 || total != 2 {
		t.Errorf("B holds %d scripts named payload among %d, want 1 among 2 (witness + the new one)", n, total)
	}
	if !strings.Contains(got, "PL 1 state_entry | sp=7") {
		t.Errorf("the replacement should start from the top with its parameter, got %q", got)
	}
	// Nothing of the old instance may happen after the replacement: not its
	// timer, not the chat that was already queued for it, not the changed.
	for _, ghost := range []string{"OLD timer", "OLD heard", "OLD changed"} {
		if strings.Contains(got, ghost) {
			t.Errorf("the replaced script is still alive (%q): %q", ghost, got)
		}
	}
	// ... but the receiver's OTHER script hears the replacement.
	if !strings.Contains(got, "WI changed c=1 scripts=2") {
		t.Errorf("the witness should hear the inventory change, got %q", got)
	}
}

// TestRemoteLoadStoppedReplacesRunningScript: a stopped delivery over a running
// script still destroys it -- the item it ran from is gone.
func TestRemoteLoadStoppedReplacesRunningScript(t *testing.T) {
	w, a, b, buf := v5RigWith(t, true,
		simulator.InventoryItem{Name: "payload", Type: simulator.InventoryScript, Data: oldPayloadSrc})
	v5Send(t, w, a, "sender", redeliverer(b.Base().UUID, "FALSE"))
	w.AdvanceTime(5)
	w.DrainAll()

	if got := buf.String(); strings.Contains(got, "OLD") || strings.Contains(got, "PL ") {
		t.Errorf("neither the old nor the stopped new script may run, got %q", got)
	}
	if n, total := scriptsNamed(b, "payload"); n != 0 || total != 1 {
		t.Errorf("B holds %d scripts named payload among %d, want 0 among 1", n, total)
	}
	if it := itemNamed(t, b, "payload"); !it.Disabled || it.StartParam != 7 {
		t.Errorf("the item should be the stopped delivery, got disabled %v StartParam %d", it.Disabled, it.StartParam)
	}
}

// lockedBuf is a bytes.Buffer safe for several script goroutines.
type lockedBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// TestRemoteLoadReplacesScriptMidEvent: the old script is in the middle of an
// event that never ends.  Replacing it must end that event; before the fix the
// old goroutine spun for ever and World.Wait never returned.
func TestRemoteLoadReplacesScriptMidEvent(t *testing.T) {
	owner := "00000000-0000-0000-0000-0000000000aa"
	a := simulator.NewCubeObject("A", owner, simulator.Vector{0, 0, 0})
	b := simulator.NewCubeObject("B", owner, simulator.Vector{2, 0, 0})
	a.Prims[0].Base().Inventory = []simulator.InventoryItem{
		{Name: "payload", Type: simulator.InventoryScript, Data: v5PayloadSrc, Disabled: true},
	}
	b.Prims[0].Base().Inventory = []simulator.InventoryItem{
		{Name: "witness", Type: simulator.InventoryScript, Data: v5WitnessSrc},
	}
	var out lockedBuf
	w := simulator.NewWorld(a, b)
	w.SetOutput(&out)
	w.SetLoader(testLoader)
	w.SetAsync(true)
	w.StartObject(b)
	// The victim says it started, then never leaves state_entry.
	spin := simulator.InventoryItem{Name: "payload", Type: simulator.InventoryScript, Data: `default { state_entry() {
		integer i;
		llOwnerSay("SPIN start");
		while (TRUE) { i = i + 1; }
	} }`}
	b.Prims[0].Base().Lock()
	b.Prims[0].Base().Inventory = append(b.Prims[0].Base().Inventory, spin)
	b.Prims[0].Base().Unlock()
	if w.StartScript(b.Prims[0], spin) == nil {
		t.Fatal("victim failed to compile")
	}
	waitForSaid(t, &out, "SPIN start")

	w.StartScript(a.Prims[0], simulator.InventoryItem{Name: "sender", Type: simulator.InventoryScript,
		Data: v5Sender(b.Prims[0].Base().UUID, "payload", 4217, 7, "TRUE")})
	waitForSaid(t, &out, "PL 1 state_entry | sp=7")

	w.StopAll()
	done := make(chan struct{})
	go func() { w.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the replaced script is still spinning: World.Wait never returned")
	}
}

func waitForSaid(t *testing.T, out *lockedBuf, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(out.String(), want) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never saw %q in %q", want, out.String())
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
