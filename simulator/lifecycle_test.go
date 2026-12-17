package simulator_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/quark-idlemind/elsl/simulator"
)

// -- What happens to a script when its item is removed, reset or stopped (D75) --
//
// Measured in live Second Life 2026-12-13 (D75).  Two worn objects, a
// controller script in one and a copy of a second script delivered into the
// other with llRemoteLoadScriptPin, so the two share a prim; 3 runs for the
// removal, 2 for each of the others:
//
//   - llRemoveInventory of ANOTHER script destroys it on the spot: a victim in
//     the middle of llSleep never printed what followed, one in the middle of
//     a long loop never finished it, and the events queued for it never ran.
//     Nobody was told by a changed(CHANGED_INVENTORY).
//   - llRemoveInventory of the script's OWN item: the statements after the
//     call still ran (three llOwnerSay in a row), the llSleep after them never
//     returned, and the link_message it had sent itself and the timer tick it
//     had queued never ran.
//   - llResetOtherScript of a running script is a full reset: the globals are
//     back at their initializers, the timer and the listens are gone, the
//     queued events are gone, and state_entry runs with llGetStartParameter()
//     0.  A loop in progress is cut short.  Naming itself is llResetScript.
//   - llResetOtherScript of a stopped script (llSetScriptState FALSE, or an
//     item delivered stopped) does nothing: it stays stopped, and when it is
//     started it carries on with its globals and start parameter as they were.
//   - llSetScriptState(name, TRUE) of a script item that arrived stopped starts
//     it from the top, with the start parameter the sender passed.
//   - llDie is assumed to behave as the self-removal does for the queued events.

// vicSrc is the script the others act on.  Everything it can have pending or
// registered says VIC when it runs, so a survivor is unmistakable.
const vicSrc = `integer g = 5;
default
{
	state_entry()
	{
		llOwnerSay("VIC state_entry g=" + (string)g + " sp=" + (string)llGetStartParameter());
		llListen(-5, "", "", "");
		llSetTimerEvent(1.0);
	}
	link_message(integer s, integer n, string m, key id)
	{
		if (m == "arm") { g = 99; llOwnerSay("VIC armed g=" + (string)g); }
		else if (m == "status") llOwnerSay("VIC status g=" + (string)g + " sp=" + (string)llGetStartParameter());
		else llOwnerSay("VIC link " + m);
	}
	listen(integer c, string n, key id, string m) { llOwnerSay("VIC heard " + m); }
	timer() { llOwnerSay("VIC timer"); }
	changed(integer c) { llOwnerSay("VIC changed"); }
}`

// witSrc watches the prim's inventory.
const witSrc = `default { changed(integer c) { llOwnerSay("WIT changed " + (string)c); } }`

const lcOwner = "00000000-0000-0000-0000-0000000000aa"

// lcRig puts the items in one prim, starts every enabled script in it and
// returns the world, the prim and the shared output (startup chatter cleared).
func lcRig(t *testing.T, items ...simulator.InventoryItem) (*simulator.World, simulator.Prim, *bytes.Buffer) {
	t.Helper()
	w, p, buf := lcRigLoud(t, items...)
	buf.Reset()
	return w, p, buf
}

// lcRigLoud is lcRig with the startup output kept.
func lcRigLoud(t *testing.T, items ...simulator.InventoryItem) (*simulator.World, simulator.Prim, *bytes.Buffer) {
	t.Helper()
	obj := simulator.NewCubeObject("O", lcOwner, simulator.Vector{0, 0, 0})
	obj.Prims[0].Base().Inventory = items
	var buf bytes.Buffer
	w := simulator.NewWorld(obj)
	w.SetOutput(&buf)
	w.SetLoader(testLoader)
	w.StartObject(obj)
	w.DrainAll()
	return w, obj.Prims[0], &buf
}

func scriptItem(name, src string) simulator.InventoryItem {
	return simulator.InventoryItem{Name: name, Type: simulator.InventoryScript, Data: src}
}

// lcSeq numbers the one-shot scripts lcRun adds.
var lcSeq int

// lcRun adds a script that runs body once, from its state_entry, and drains
// the world.  The controller is the last script in the prim, so whatever it
// queues for the others is still queued when they run.
func lcRun(t *testing.T, w *simulator.World, p simulator.Prim, body string) {
	t.Helper()
	lcSeq++
	item := scriptItem("ctl"+string(rune('a'+lcSeq%26)), "default { state_entry() { "+body+" } }")
	pb := p.Base()
	pb.Lock()
	pb.Inventory = append(pb.Inventory, item)
	pb.Unlock()
	if w.StartScript(p, item) == nil {
		t.Fatal("controller failed to compile")
	}
	w.DrainAll()
}

// lcSay starts a script in a second object that says text on channel -5, and
// does NOT drain: a prim does not hear itself, so the chat has to come from
// elsewhere, and the next lcRun drains it in registration order -- before the
// controller, after the victim.
func lcSay(t *testing.T, w *simulator.World, text string) {
	t.Helper()
	lcSeq++
	obj := simulator.NewCubeObject("S", lcOwner, simulator.Vector{1, 0, 0})
	w.Add(obj)
	item := scriptItem("say"+string(rune('a'+lcSeq%26)), `default { state_entry() { llRegionSay(-5, "`+text+`"); } }`)
	pb := obj.Prims[0].Base()
	pb.Lock()
	pb.Inventory = append(pb.Inventory, item)
	pb.Unlock()
	if w.StartScript(obj.Prims[0], item) == nil {
		t.Fatal("speaker failed to compile")
	}
}

// lcAsync is an async world holding the items in one prim, started.
func lcAsync(items ...simulator.InventoryItem) (*simulator.World, *simulator.Object, *lockedBuf) {
	obj := simulator.NewCubeObject("O", lcOwner, simulator.Vector{0, 0, 0})
	obj.Prims[0].Base().Inventory = items
	out := &lockedBuf{}
	w := simulator.NewWorld(obj)
	w.SetOutput(out)
	w.SetLoader(testLoader)
	w.SetAsync(true)
	w.StartObject(obj)
	return w, obj, out
}

// lcAddAsync adds and starts a script in the object's prim.
func lcAddAsync(w *simulator.World, obj *simulator.Object, name, src string) {
	item := scriptItem(name, src)
	pb := obj.Prims[0].Base()
	pb.Lock()
	pb.Inventory = append(pb.Inventory, item)
	pb.Unlock()
	w.StartScript(obj.Prims[0], item)
}

// -- llRemoveInventory of another script ---------------------------------------

func TestRemoveOtherScriptDestroysIt(t *testing.T) {
	w, p, buf := lcRig(t, scriptItem("vic", vicSrc), scriptItem("wit", witSrc))
	w.AdvanceTime(1)
	w.DrainAll()
	if !strings.Contains(buf.String(), "VIC timer") {
		t.Fatalf("setup: the victim is not alive: %q", buf.String())
	}
	buf.Reset()

	// A link_message and a chat line are queued for it when it is removed.
	lcSay(t, w, "queued")
	lcRun(t, w, p, `llMessageLinked(LINK_THIS, 0, "queued", "");
		llRemoveInventory("vic");`)
	w.AdvanceTime(5)
	w.DrainAll()

	if got := buf.String(); strings.Contains(got, "VIC") {
		t.Errorf("the removed script is still alive: %q", got)
	}
	if got := buf.String(); strings.Contains(got, "WIT") {
		t.Errorf("a removal is not announced with changed: %q", got)
	}
	if n, total := scriptsNamed(p, "vic"); n != 0 || total != 2 {
		t.Errorf("the prim holds %d scripts named vic among %d, want 0 among 2 (wit and the controller)", n, total)
	}
}

// A script stopped with llSetScriptState(FALSE) is still a Sim in the prim, and
// removing its item removes that too.
func TestRemoveStoppedScript(t *testing.T) {
	w, p, buf := lcRig(t, scriptItem("vic", vicSrc))
	lcRun(t, w, p, `llSetScriptState("vic", FALSE); llRemoveInventory("vic");
		llOwnerSay("type=" + (string)llGetInventoryType("vic") + " n=" + (string)llGetInventoryNumber(INVENTORY_SCRIPT));`)
	if got := strings.TrimSpace(buf.String()); got != "type=-1 n=1" {
		t.Errorf("got %q", got)
	}
	if n, total := scriptsNamed(p, "vic"); n != 0 || total != 1 {
		t.Errorf("the prim holds %d scripts named vic among %d, want 0 among 1", n, total)
	}
}

func TestRemoveOtherScriptMidSleep(t *testing.T) {
	w, obj, out := lcAsync(scriptItem("slp", `default { state_entry() {
		llOwnerSay("SLP before");
		llSleep(0.6);
		llOwnerSay("SLP after");
	} }`))
	waitForSaid(t, out, "SLP before")
	lcAddAsync(w, obj, "ctl", `default { state_entry() { llRemoveInventory("slp"); llOwnerSay("ctl removed"); } }`)
	waitForSaid(t, out, "ctl removed")
	time.Sleep(900 * time.Millisecond) // longer than the sleep it was in
	if strings.Contains(out.String(), "SLP after") {
		t.Errorf("the removed script woke up and went on: %q", out.String())
	}
	w.StopAll()
	w.Wait()
}

// -- llResetOtherScript --------------------------------------------------------

func TestResetOtherScript(t *testing.T) {
	item := scriptItem("vic", vicSrc)
	item.StartParam = 77
	w, p, buf := lcRig(t, item)
	// Give it state to lose: a changed global.
	lcRun(t, w, p, `llMessageLinked(LINK_THIS, 0, "arm", "");`)
	if got := buf.String(); !strings.Contains(got, "VIC armed g=99") {
		t.Fatalf("setup: not armed: %q", got)
	}
	buf.Reset()

	// A message and a chat line are waiting in its queue when the reset comes.
	lcSay(t, w, "queued")
	lcRun(t, w, p, `llMessageLinked(LINK_THIS, 0, "queued", "");
		llResetOtherScript("vic");`)
	got := buf.String()
	if !strings.Contains(got, "VIC state_entry g=5 sp=0") {
		t.Errorf("the reset script should start again with its globals initial and start parameter 0, got %q", got)
	}
	for _, ghost := range []string{"VIC link queued", "VIC heard queued"} {
		if strings.Contains(got, ghost) {
			t.Errorf("what was queued for the script survived its reset (%q): %q", ghost, got)
		}
	}
	buf.Reset()

	// The registrations were reset with it: one listen again, not two.
	lcSay(t, w, "late")
	lcRun(t, w, p, `llMessageLinked(LINK_THIS, 0, "status", "");`)
	got = buf.String()
	if !strings.Contains(got, "VIC status g=5 sp=0") {
		t.Errorf("after the reset: globals back at their initializers and start parameter 0, got %q", got)
	}
	if strings.Count(got, "VIC heard late") != 1 {
		t.Errorf("exactly one listen should be registered after the reset, got %q", got)
	}
}

// The timer goes with the reset: measured in SL, an idle script that was
// ticking stopped ticking until its new state_entry set one.
func TestResetOtherScriptClearsTimer(t *testing.T) {
	const src = `default {
		state_entry() { llOwnerSay("T state_entry sp=" + (string)llGetStartParameter()); if (llGetStartParameter() == 0) return; llSetTimerEvent(1.0); }
		timer() { llOwnerSay("T tick"); } }`
	item := scriptItem("t", src)
	item.StartParam = 5
	w, p, buf := lcRig(t, item)
	w.AdvanceTime(1)
	w.DrainAll()
	if !strings.Contains(buf.String(), "T tick") {
		t.Fatalf("setup: no tick: %q", buf.String())
	}
	buf.Reset()
	lcRun(t, w, p, `llResetOtherScript("t");`)
	w.AdvanceTime(3)
	w.DrainAll()
	if got := strings.TrimSpace(buf.String()); got != "T state_entry sp=0" {
		t.Errorf("got %q, want the new state_entry and no ticks", got)
	}
}

// A reset that arrives while the script is in the middle of a loop that never
// ends cuts the loop short, as it does in SL.
func TestResetOtherScriptMidLoop(t *testing.T) {
	spin := scriptItem("spin", `default { state_entry() {
		if (llGetStartParameter() == 77) { llOwnerSay("SPIN loop"); while (TRUE) { } }
		llOwnerSay("SPIN restarted sp=" + (string)llGetStartParameter());
	} }`)
	spin.StartParam = 77
	w, obj, out := lcAsync(spin)
	waitForSaid(t, out, "SPIN loop")
	lcAddAsync(w, obj, "ctl", `default { state_entry() { llResetOtherScript("spin"); } }`)
	waitForSaid(t, out, "SPIN restarted sp=0")
	w.StopAll()
	w.Wait()
}

// Naming itself, llResetOtherScript is llResetScript: nothing after it runs.
func TestResetOtherScriptSelfIsResetScript(t *testing.T) {
	item := scriptItem("me", `default { state_entry() {
		llOwnerSay("enter sp=" + (string)llGetStartParameter());
		if (llGetStartParameter() == 77) { llResetOtherScript(llGetScriptName()); llOwnerSay("not reached"); }
	} }`)
	item.StartParam = 77
	obj := simulator.NewCubeObject("O", lcOwner, simulator.Vector{0, 0, 0})
	obj.Prims[0].Base().Inventory = []simulator.InventoryItem{item}
	var out bytes.Buffer
	w := simulator.NewWorld(obj)
	w.SetOutput(&out)
	w.SetLoader(testLoader)
	w.StartObject(obj)
	w.DrainAll()
	if got := strings.TrimSpace(out.String()); got != "enter sp=77\nenter sp=0" {
		t.Errorf("got %q", got)
	}
}

func TestResetOtherStoppedScriptIsNoOp(t *testing.T) {
	item := scriptItem("vic", vicSrc)
	item.StartParam = 77
	w, p, buf := lcRig(t, item)
	lcRun(t, w, p, `llMessageLinked(LINK_THIS, 0, "arm", "");`)
	lcRun(t, w, p, `llSetScriptState("vic", FALSE);`)
	buf.Reset()
	// Set stopped, then reset, then started: it carries on, with no
	// state_entry, the global the arm set, and the start parameter it had.
	lcRun(t, w, p, `llResetOtherScript("vic");
		llOwnerSay("state=" + (string)llGetScriptState("vic"));
		llSetScriptState("vic", TRUE);
		llMessageLinked(LINK_THIS, 0, "status", "");`)
	got := buf.String()
	if !strings.Contains(got, "state=0") {
		t.Errorf("a reset must not start a stopped script: %q", got)
	}
	if strings.Contains(got, "state_entry") {
		t.Errorf("a stopped script was reset: %q", got)
	}
	if !strings.Contains(got, "VIC status g=99 sp=77") {
		t.Errorf("started again it should carry on with g=99 and sp=77, got %q", got)
	}
}

// -- llSetScriptState(name, TRUE) on a script that arrived stopped ---------------

func TestSetScriptStateStartsStoppedItem(t *testing.T) {
	stopped := scriptItem("vic", vicSrc)
	stopped.Disabled = true
	stopped.StartParam = 77
	w, p, buf := lcRig(t, stopped)
	if got := buf.String(); got != "" {
		t.Fatalf("a stopped item must not run: %q", got)
	}
	lcRun(t, w, p, `llOwnerSay("before " + (string)llGetScriptState("vic"));
		llResetOtherScript("vic");
		llOwnerSay("after reset " + (string)llGetScriptState("vic"));
		llSetScriptState("vic", TRUE);
		llOwnerSay("after start " + (string)llGetScriptState("vic"));`)
	got := buf.String()
	for _, want := range []string{"before 0", "after reset 0", "after start 1", "VIC state_entry g=5 sp=77"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	// Exactly one instance, and the item is no longer stopped.
	if n, _ := scriptsNamed(p, "vic"); n != 1 {
		t.Errorf("%d scripts named vic, want 1", n)
	}
	if it := itemNamed(t, p, "vic"); it.Disabled {
		t.Error("the item should be running now")
	}
	// Starting something already running starts nothing more.
	lcRun(t, w, p, `llSetScriptState("vic", TRUE);`)
	if n, _ := scriptsNamed(p, "vic"); n != 1 {
		t.Errorf("%d scripts named vic after a second start, want 1", n)
	}
}

// -- Self-removal and llDie -------------------------------------------------------

// Measured in live SL (D75): the statements after the call run, up to the next
// llSleep; nothing queued for the script ever runs.
func TestSelfRemovalRunsOnUntilItSleeps(t *testing.T) {
	_, p, buf := lcRigLoud(t, scriptItem("me", `default { state_entry() {
		llMessageLinked(LINK_THIS, 0, "again", "");
		llRemoveInventory(llGetScriptName());
		llOwnerSay("A1");
		llOwnerSay("A2");
		llSleep(0.5);
		llOwnerSay("A3 after the sleep");
	}
	link_message(integer s, integer n, string m, key id) { llOwnerSay("queued event ran: " + m); } }`))
	if got := strings.TrimSpace(buf.String()); got != "A1\nA2" {
		t.Errorf("got %q, want the two statements before the sleep and nothing else", got)
	}
	if n, total := scriptsNamed(p, "me"); n != 0 || total != 0 {
		t.Errorf("the prim holds %d scripts named me among %d, want none", n, total)
	}
}

func TestSelfRemovalDropsQueuedEventsWithoutSleep(t *testing.T) {
	w, _, buf := lcRigLoud(t, scriptItem("me", `default { state_entry() {
		llMessageLinked(LINK_THIS, 0, "again", "");
		llSetTimerEvent(0.5);
		llRemoveInventory(llGetScriptName());
		llOwnerSay("A1");
	}
	link_message(integer s, integer n, string m, key id) { llOwnerSay("queued event ran: " + m); }
	timer() { llOwnerSay("timer ran"); } }`))
	w.AdvanceTime(2)
	w.DrainAll()
	if got := strings.TrimSpace(buf.String()); got != "A1" {
		t.Errorf("got %q, want only the statement after the removal", got)
	}
}

// llDie: not measured (it would destroy the owner's worn object).  The scripts
// of a deleted object are assumed to lose their queues as a self-removing one does.
func TestDieDropsQueuedEventsOfTheObjectsScripts(t *testing.T) {
	obj := simulator.NewCubeObject("O", lcOwner, simulator.Vector{0, 0, 0})
	obj.Prims[0].Base().Inventory = []simulator.InventoryItem{
		scriptItem("killer", `default { state_entry() {
			llMessageLinked(LINK_THIS, 0, "last words", "");
			llDie();
		} }`),
		scriptItem("by", `default {
			state_entry() { llOwnerSay("BY state_entry"); }
			link_message(integer s, integer n, string m, key id) { llOwnerSay("BY link " + m); } }`),
	}
	var buf bytes.Buffer
	w := simulator.NewWorld(obj)
	w.SetOutput(&buf)
	w.SetLoader(testLoader)
	w.StartObject(obj)
	w.DrainAll()
	if got := buf.String(); got != "" {
		t.Errorf("nothing queued for a script of a deleted object may run, got %q", got)
	}
	if len(w.Objects()) != 0 {
		t.Errorf("the object should be gone, %d remain", len(w.Objects()))
	}
}

// In SL the queue is cleared on a state change and state_entry is the first
// event of the new state.  A sibling floods the target with link messages,
// each of which makes it change state, so every message that arrives while a
// change is in flight is either dropped with the old queue or handled after
// the new state_entry -- never before it (D82: one sent between the drain and
// the queueing of state_entry used to get ahead of it).  A narrow race:
// meaningful under -race -count=N.
func TestStateEntryComesFirstWhileSiblingFloods(t *testing.T) {
	item := scriptItem("vic", `default
{
	state_entry() { llOwnerSay("VIC entry"); }
	link_message(integer s, integer n, string m, key id) { llOwnerSay("VIC link"); state two; }
}
state two
{
	state_entry() { llOwnerSay("VIC entry"); }
	link_message(integer s, integer n, string m, key id) { llOwnerSay("VIC link"); state default; }
}`)
	w, obj, out := lcAsync(item)
	waitForSaid(t, out, "VIC entry")
	lcAddAsync(w, obj, "flood", `default { state_entry() {
		integer i;
		for (i = 0; i < 3000; ++i) llMessageLinked(LINK_THIS, i, "", "");
		llOwnerSay("FLOOD done");
	} }`)
	waitForSaid(t, out, "FLOOD done")
	w.StopAll()
	w.Wait()
	prev, links := "", 0
	for _, line := range strings.Split(out.String(), "\n") {
		if !strings.HasPrefix(line, "VIC ") {
			continue
		}
		if line == "VIC link" {
			links++
			if prev == line {
				t.Fatalf("after %d state changes, a link message was handled in the new state before its state_entry", links-1)
			}
		}
		prev = line
	}
	if links == 0 {
		t.Fatal("the target handled no link message")
	}
}
