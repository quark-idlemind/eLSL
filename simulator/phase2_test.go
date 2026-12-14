package simulator_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// p2sim builds a single-script prim wired into world, runs state_entry, and
// returns the output buffer.
func p2sim(t *testing.T, src string, prim simulator.Prim, world *simulator.World) (*simulator.Sim, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.World = world
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	return sim, &buf
}

// -- G6 Rez / lifecycle extras -----------------------------------------------

func TestStartParameterAndRezWithParams(t *testing.T) {
	// The rezzed object reports its start parameter via llGetStartParameter,
	// and llRezObjectWithParams supplies it through the REZ_PARAM list.
	const rezzedJSON = `[{"prims":[{"type":"box","name":"Child","inventory":[` +
		`{"name":"c.lsl","type":"script","data":"default{state_entry(){llOwnerSay(\"param:\"+(string)llGetStartParameter());}}"}` +
		`]}]}]`
	const rezzerSrc = `default {
		state_entry() {
			llRezObjectWithParams("egg", [REZ_POS, <130,128,25>, REZ_PARAM, 42]);
		}
	}`
	rezzer := simulator.DefaultObject()
	rezzer.Base().Name = "Rezzer"
	rezzer.Base().Inventory = []simulator.InventoryItem{
		{Name: "r.lsl", Type: simulator.InventoryScript, Data: rezzerSrc},
		{Name: "egg", Type: simulator.InventoryObject, Data: rezzedJSON},
	}
	var buf bytes.Buffer
	world := simulator.NewWorld(rezzer.Base().Object)
	world.SetOutput(&buf)
	world.SetLoader(testLoader)
	world.StartObject(rezzer.Base().Object)
	world.DrainAll()

	if got := buf.String(); !strings.Contains(got, "param:42") {
		t.Errorf("expected the rezzed script to read start param 42, got %q", got)
	}
	if len(world.Objects()) != 2 {
		t.Errorf("world should hold rezzer + rezzed, got %d", len(world.Objects()))
	}
}

func TestDerezObject(t *testing.T) {
	target := simulator.NewCubeObject("Victim", "owner1", simulator.Vector{1, 2, 3})
	host := simulator.DefaultObject()
	world := simulator.NewWorld(host.Base().Object, target)
	key := target.Prims[0].Base().UUID
	src := `default { state_entry() {
		llOwnerSay("r:" + (string)llDerezObject("` + key + `", 0));
	} }`
	_, buf := p2sim(t, src, host, world)
	if got := strings.TrimSpace(buf.String()); got != "r:1" {
		t.Errorf("llDerezObject = %q, want r:1", got)
	}
	if world.FindPrim(key) != nil {
		t.Error("derezzed object should be gone from the world")
	}
}

// -- G7 Script & object management -------------------------------------------

func TestScriptStateSelf(t *testing.T) {
	src := `default { state_entry() {
		string me = llGetScriptName();
		llOwnerSay("a:" + (string)llGetScriptState(me));      // running -> 1
		llOwnerSay("b:" + (string)llGetScriptState("nope"));  // unknown -> 0
		llSetScriptState(me, FALSE);
		llOwnerSay("c:" + (string)llGetScriptState(me));      // now 0
	} }`
	prim := simulator.DefaultObject()
	_, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	got := strings.TrimSpace(buf.String())
	want := "a:1\nb:0\nc:0"
	if got != want {
		t.Errorf("script state:\n got %q\nwant %q", got, want)
	}
}

func TestObjectPermMask(t *testing.T) {
	src := `default { state_entry() {
		llOwnerSay("o:" + (string)(llGetObjectPermMask(MASK_OWNER) == PERM_ALL));
		llSetObjectPermMask(MASK_GROUP, PERM_MOVE);
		llOwnerSay("g:" + (string)llGetObjectPermMask(MASK_GROUP));
	} }`
	prim := simulator.DefaultObject()
	_, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "o:1") {
		t.Errorf("MASK_OWNER default should be PERM_ALL, got %q", got)
	}
	if !strings.Contains(got, "g:524288") { // PERM_MOVE = 0x80000
		t.Errorf("MASK_GROUP after set should be PERM_MOVE, got %q", got)
	}
}

func TestObjectLinkKeyAndPrimCount(t *testing.T) {
	obj := multiPrim(linkOwner, "Root", "ChildA", "ChildB")
	host := simulator.DefaultObject()
	world := simulator.NewWorld(host.Base().Object, obj)
	rootKey := obj.Prims[0].Base().UUID
	child2 := obj.Prims[2].Base().UUID
	src := `default { state_entry() {
		key r = "` + rootKey + `";
		llOwnerSay("n:" + (string)llGetObjectPrimCount(r));
		llOwnerSay("eq:" + (string)(llGetObjectLinkKey(r, 3) == "` + child2 + `"));
	} }`
	_, buf := p2sim(t, src, host, world)
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "n:3") {
		t.Errorf("prim count should be 3, got %q", got)
	}
	if !strings.Contains(got, "eq:1") {
		t.Errorf("link 3 should be ChildB, got %q", got)
	}
}

func TestReturnObjectsByOwner(t *testing.T) {
	a := simulator.NewCubeObject("A", "own-x", simulator.Vector{0, 0, 0})
	b := simulator.NewCubeObject("B", "own-x", simulator.Vector{0, 0, 0})
	host := simulator.DefaultObject() // different owner
	world := simulator.NewWorld(host.Base().Object, a, b)
	src := `default { state_entry() {
		llOwnerSay("n:" + (string)llReturnObjectsByOwner("own-x", OBJECT_RETURN_REGION));
	} }`
	_, buf := p2sim(t, src, host, world)
	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "n:2") {
		t.Errorf("should return 2 objects owned by own-x, got %q", got)
	}
	if world.FindPrim("A") != nil || world.FindPrim("B") != nil {
		t.Error("returned objects should be gone from the world")
	}
}

// -- G8 Avatar data, lookup & dataserver -------------------------------------

func TestAvatarLookupSync(t *testing.T) {
	agent := simulator.NewAgent("dddd1111-0000-0000-0000-000000000001", "Joe Resident", simulator.Vector{})
	agent.Username = "joe.resident"
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(agent)
	src := `default { state_entry() {
		llOwnerSay("k:" + (string)(llName2Key("Joe Resident") == "dddd1111-0000-0000-0000-000000000001"));
		llOwnerSay("lang:" + llGetAgentLanguage("dddd1111-0000-0000-0000-000000000001"));
		llOwnerSay("n:" + (string)llGetListLength(llGetAgentList(AGENT_LIST_REGION, [])));
		llOwnerSay("miss:" + (string)(llName2Key("Nobody") == NULL_KEY));
	} }`
	_, buf := p2sim(t, src, prim, world)
	got := strings.TrimSpace(buf.String())
	for _, want := range []string{"k:1", "lang:en", "n:1", "miss:1"} {
		if !strings.Contains(got, want) {
			t.Errorf("avatar lookup: missing %q in %q", want, got)
		}
	}
}

func TestRequestAgentDataDataserver(t *testing.T) {
	agent := simulator.NewAgent("dddd2222-0000-0000-0000-000000000002", "Ann Avatar", simulator.Vector{})
	agent.Username = "ann.avatar"
	agent.Display = "Ann"
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(agent)
	// Each request returns a query id; the result arrives as a dataserver event.
	src := `key qName; key qUser; key qOnline;
	default {
		state_entry() {
			key a = "dddd2222-0000-0000-0000-000000000002";
			qName = llRequestAgentData(a, DATA_NAME);
			qUser = llRequestUsername(a);
			qOnline = llRequestAgentData(a, DATA_ONLINE);
		}
		dataserver(key id, string data) {
			if (id == qName)   llOwnerSay("name:" + data);
			if (id == qUser)   llOwnerSay("user:" + data);
			if (id == qOnline) llOwnerSay("online:" + data);
		}
	}`
	sim, buf := p2sim(t, src, prim, world)
	sim.DrainPending() // process the queued dataserver events
	got := strings.TrimSpace(buf.String())
	for _, want := range []string{"name:Ann Avatar", "user:ann.avatar", "online:1"} {
		if !strings.Contains(got, want) {
			t.Errorf("dataserver: missing %q in %q", want, got)
		}
	}
}

// -- G9 Geometry helpers -----------------------------------------------------

func TestGeometryHelpers(t *testing.T) {
	// A default 0.5 m box: bbox +/-0.25, 6 sides, scale factors from the 0.5 dim.
	src := `default { state_entry() {
		list bb = llGetBoundingBox(llGetKey());
		llOwnerSay("min:" + (string)llList2Vector(bb, 0));
		llOwnerSay("max:" + (string)llList2Vector(bb, 1));
		llOwnerSay("sides:" + (string)llGetLinkNumberOfSides(LINK_THIS));
		llOwnerSay("max:" + (string)llGetMaxScaleFactor());
		llOwnerSay("scaled:" + (string)llScaleByFactor(2.0));
	} }`
	prim := simulator.DefaultObject()
	_, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	got := strings.TrimSpace(buf.String())
	for _, want := range []string{
		"min:<-0.25000, -0.25000, -0.25000>",
		"max:<0.25000, 0.25000, 0.25000>",
		"sides:6",
		"scaled:1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("geometry: missing %q in %q", want, got)
		}
	}
	// llScaleByFactor(2) doubled the 0.5 box to 1.0.
	if sz := prim.Base().Size; sz != (simulator.Vector{1, 1, 1}) {
		t.Errorf("after llScaleByFactor(2) size = %v, want <1,1,1>", sz)
	}
}

// -- G7 llRemoteLoadScriptPin (D54) ------------------------------------------
//
// What a delivered script sees was measured in live SL 2026-08-03 over 13
// deliveries (LOCAL/inworld-tasks/V5-results.md): state_entry and nothing
// else, with llGetStartParameter returning the sent value.  The rig below is
// the measurement rig: object A holds "payload" installed but NOT running (as
// the live probe did) and the sender script; object B holds "witness", which
// sets the access pin and reports every changed it sees.

const v5PayloadSrc = `integer N;
report(string what)
{
	N = N + 1;
	llOwnerSay("PL " + (string)N + " " + what + " | sp=" + (string)llGetStartParameter());
}
default
{
	state_entry() { report("state_entry"); }
	on_rez(integer p) { report("on_rez p=" + (string)p); }
	changed(integer c) { report("changed c=" + (string)c); }
}`

const v5WitnessSrc = `default
{
	state_entry()
	{
		llSetRemoteScriptAccessPin(4217);
		llOwnerSay("WI state_entry");
	}
	changed(integer c)
	{
		llOwnerSay("WI changed c=" + (string)c
			+ " scripts=" + (string)llGetInventoryNumber(INVENTORY_SCRIPT));
	}
}`

// v5Rig builds the sender A (holding the stopped payload plus a notecard) and
// the receiver B (holding the pin-setting witness), drains their startup so B's
// pin is set, and returns the world, the two prims and the shared output.
// pinned selects whether B's witness runs at all -- a receiver that never sets
// a pin is one of the error arms.
func v5Rig(t *testing.T, pinned bool) (*simulator.World, simulator.Prim, simulator.Prim, *bytes.Buffer) {
	t.Helper()
	return v5RigWith(t, pinned)
}

// v5RigWith is v5Rig with extra inventory items in the receiver B, so a test
// can put a script there that a delivery will land on.
func v5RigWith(t *testing.T, pinned bool, extraB ...simulator.InventoryItem) (*simulator.World, simulator.Prim, simulator.Prim, *bytes.Buffer) {
	t.Helper()
	owner := "00000000-0000-0000-0000-0000000000aa"
	a := simulator.NewCubeObject("A", owner, simulator.Vector{0, 0, 0})
	b := simulator.NewCubeObject("B", owner, simulator.Vector{2, 0, 0})
	a.Prims[0].Base().Inventory = []simulator.InventoryItem{
		{Name: "payload", Type: simulator.InventoryScript, Data: v5PayloadSrc, Disabled: true},
		{Name: "note", Type: simulator.InventoryNotecard, Data: "hello"},
	}
	if pinned {
		b.Prims[0].Base().Inventory = []simulator.InventoryItem{
			{Name: "witness", Type: simulator.InventoryScript, Data: v5WitnessSrc},
		}
	}
	b.Prims[0].Base().Inventory = append(b.Prims[0].Base().Inventory, extraB...)
	var buf bytes.Buffer
	w := simulator.NewWorld(a, b)
	w.SetOutput(&buf)
	w.SetLoader(testLoader)
	w.StartObject(a)
	w.StartObject(b)
	w.DrainAll()
	buf.Reset() // startup chatter is not what these tests are about
	return w, a.Prims[0], b.Prims[0], &buf
}

// v5Send runs src as a fresh script in prim and drains the world.
func v5Send(t *testing.T, w *simulator.World, prim simulator.Prim, name, src string) {
	t.Helper()
	if sim := w.StartScript(prim, simulator.InventoryItem{
		Name: name, Type: simulator.InventoryScript, Data: src,
	}); sim == nil {
		t.Fatalf("%s failed to compile", name)
	}
	w.DrainAll()
}

// v5Sender returns a sender script that delivers "payload" to key with the
// given pin, item name and start parameter, and then keeps running -- SL never
// stops the sender, however the load fails.
func v5Sender(key, item string, pin, param int32, running string) string {
	return fmt.Sprintf(`default { state_entry() {
		llRemoteLoadScriptPin((key)"%s", "%s", %d, %s, %d);
		llOwnerSay("SN returned");
	} }`, key, item, pin, running, param)
}

// TestRemoteLoadScriptPinNoOnRez pins the central V5 result: the delivered
// script runs state_entry and NOTHING else -- no on_rez, no changed -- while
// llGetStartParameter still returns exactly what the sender passed.  The two
// were separable in the live measurement (13 deliveries) and must be separable
// here: the old code carried the parameter in an on_rez event, which is what
// made the sim answer "does on_rez fire" with a confident, wrong yes.
func TestRemoteLoadScriptPinNoOnRez(t *testing.T) {
	for _, param := range []int32{0, 1, -7, 424242, 2147483647} {
		w, a, b, buf := v5Rig(t, true)
		key := b.Base().UUID
		v5Send(t, w, a, "sender", v5Sender(key, "payload", 4217, param, "TRUE"))

		got := buf.String()
		want := fmt.Sprintf("PL 1 state_entry | sp=%d", param)
		if !strings.Contains(got, want) {
			t.Errorf("param %d: missing %q in %q", param, want, got)
		}
		if strings.Contains(got, "on_rez") {
			t.Errorf("param %d: delivered script must not run on_rez, got %q", param, got)
		}
		if strings.Contains(got, "PL 2") {
			t.Errorf("param %d: delivered script said more than state_entry: %q", param, got)
		}
	}
}

// TestRemoteLoadScriptPinChangedRouting checks who hears the arrival: the
// scripts that were ALREADY in the target do, the arriving script does not.
func TestRemoteLoadScriptPinChangedRouting(t *testing.T) {
	w, a, b, buf := v5Rig(t, true)
	v5Send(t, w, a, "sender", v5Sender(b.Base().UUID, "payload", 4217, 424242, "TRUE"))

	got := buf.String()
	if !strings.Contains(got, "WI changed c=1 scripts=2") {
		t.Errorf("the receiver's existing script should see changed(CHANGED_INVENTORY) with 2 scripts, got %q", got)
	}
	if strings.Contains(got, "changed c=1 | sp=") {
		t.Errorf("the arriving script must not get a changed for its own arrival, got %q", got)
	}
}

// TestRemoteLoadScriptPinLaterChanged is the positive control from the live
// probe: the delivered script's changed handler is live, and DOES fire for an
// inventory change that happens after it arrives.  Without this, "no changed on
// arrival" could be a dead handler rather than an event that is not sent.
func TestRemoteLoadScriptPinLaterChanged(t *testing.T) {
	w, a, b, buf := v5Rig(t, true)
	v5Send(t, w, a, "sender", v5Sender(b.Base().UUID, "payload", 4217, 424242, "TRUE"))
	buf.Reset()

	// A notecard given to B afterwards is an ordinary inventory change.
	v5Send(t, w, a, "giver", fmt.Sprintf(`default { state_entry() {
		llGiveInventory((key)"%s", "note");
	} }`, b.Base().UUID))

	got := buf.String()
	if !strings.Contains(got, "PL 2 changed c=1 | sp=424242") {
		t.Errorf("the delivered script should hear a LATER inventory change (and keep its start param), got %q", got)
	}
	if !strings.Contains(got, "WI changed c=1") {
		t.Errorf("the receiver's existing script should hear it too, got %q", got)
	}
}

// TestRemoteLoadScriptPinRunningFalse checks that running=FALSE delivers a
// stopped script: the item is there, it says nothing, and the scripts that were
// already in the target still hear the arrival.
func TestRemoteLoadScriptPinRunningFalse(t *testing.T) {
	w, a, b, buf := v5Rig(t, true)
	v5Send(t, w, a, "sender", v5Sender(b.Base().UUID, "payload", 4217, 424242, "FALSE"))

	got := buf.String()
	if strings.Contains(got, "PL ") {
		t.Errorf("a script delivered with running=FALSE must not run, got %q", got)
	}
	if !strings.Contains(got, "WI changed c=1 scripts=2") {
		t.Errorf("the arrival is still an inventory change for the existing script, got %q", got)
	}
	bb := b.Base()
	bb.Lock()
	defer bb.Unlock()
	found := false
	for _, item := range bb.Inventory {
		if item.Name == "payload" {
			found = true
			if !item.Disabled {
				t.Error("payload delivered with running=FALSE should be disabled")
			}
		}
	}
	if !found {
		t.Errorf("payload should be in the target's inventory, got %+v", bb.Inventory)
	}
}

// TestRemoteLoadScriptPinErrors pins SL's three failure paths verbatim,
// including the silent one.  All of them are on the SENDER's DEBUG_CHANNEL,
// name the two OBJECTS rather than the script or the pin, and none of them
// stops the sender.  SL does not distinguish a wrong pin from a pin that was
// never set, and pin 0 is not a wildcard -- it is a pin nothing matches.
func TestRemoteLoadScriptPinErrors(t *testing.T) {
	const illegal = "[DEBUG] Task 'A' trying to illegally load script onto task 'B'!"
	for _, tc := range []struct {
		name   string
		pinned bool  // does the target's witness set a pin at all
		pin    int32 // what the sender passes
		item   string
		key    func(b simulator.Prim) string
		want   string // "" = SL says nothing at all
	}{
		{"ok", true, 4217, "payload", func(b simulator.Prim) string { return b.Base().UUID }, ""},
		{"pin mismatch", true, 9999, "payload", func(b simulator.Prim) string { return b.Base().UUID }, illegal},
		{"pin zero", true, 0, "payload", func(b simulator.Prim) string { return b.Base().UUID }, illegal},
		{"no pin set", false, 4217, "payload", func(b simulator.Prim) string { return b.Base().UUID }, illegal},
		{"no pin set, pin zero", false, 0, "payload", func(b simulator.Prim) string { return b.Base().UUID }, illegal},
		{"missing item", true, 4217, "nosuchscript", func(b simulator.Prim) string { return b.Base().UUID },
			"[DEBUG] Missing inventory item 'nosuchscript'."},
		{"target is nobody", true, 4217, "payload",
			func(simulator.Prim) string { return "11111111-2222-3333-4444-555555555555" }, ""},
	} {
		w, a, b, buf := v5Rig(t, tc.pinned)
		v5Send(t, w, a, "sender", v5Sender(tc.key(b), tc.item, tc.pin, 424242, "TRUE"))
		got := buf.String()

		if strings.Contains(got, "[DEBUG]") != (tc.want != "") {
			t.Errorf("%s: debug output = %q, want %q", tc.name, got, tc.want)
		}
		if tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
		if !strings.Contains(got, "SN returned") {
			t.Errorf("%s: the sender must carry on after a failed load, got %q", tc.name, got)
		}
		// Only the "ok" arm should have delivered anything.
		delivered := strings.Contains(got, "PL 1 state_entry")
		if delivered != (tc.name == "ok") {
			t.Errorf("%s: delivered = %v, got %q", tc.name, delivered, got)
		}
	}
}

// TestRezStillFiresOnRez guards the other half of the D54 change: an ordinary
// rez is still a rez.  llRezObject and llRezAtRoot must fire on_rez in the
// rezzed object's scripts with the start parameter, which llGetStartParameter
// must also report.
func TestRezStillFiresOnRez(t *testing.T) {
	const eggJSON = `[{"prims":[{"type":"box","name":"Egg","inventory":[` +
		`{"name":"e.lsl","type":"script","data":"default{on_rez(integer p){llOwnerSay(\"rez p=\"+(string)p+\" sp=\"+(string)llGetStartParameter());}}"}` +
		`]}]}]`
	for _, fn := range []string{"llRezObject", "llRezAtRoot"} {
		rezzer := simulator.DefaultObject()
		rezzer.Base().Inventory = []simulator.InventoryItem{
			{Name: "r.lsl", Type: simulator.InventoryScript, Data: fmt.Sprintf(
				`default { state_entry() { %s("egg", <1,2,3>, ZERO_VECTOR, ZERO_ROTATION, -7); } }`, fn)},
			{Name: "egg", Type: simulator.InventoryObject, Data: eggJSON},
		}
		var buf bytes.Buffer
		w := simulator.NewWorld(rezzer.Base().Object)
		w.SetOutput(&buf)
		w.SetLoader(testLoader)
		w.StartObject(rezzer.Base().Object)
		w.DrainAll()
		if got := buf.String(); !strings.Contains(got, "rez p=-7 sp=-7") {
			t.Errorf("%s: expected on_rez with param -7, got %q", fn, got)
		}
	}
}
