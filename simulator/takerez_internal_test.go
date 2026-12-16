package simulator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/quark-idlemind/elsl/script"
)

// D78: a script in an object taken into inventory and rezzed again is not
// restarted; it resumes with its run state.  Measured in live SL 2026-12-13
// with slsh (probes p1-p6 in the D78 task notes): globals, current state,
// listens, timer, sensor repeat, permissions and queued events survive; the
// script's clock stands still in inventory; on_rez runs before the events
// queued at the take; a stopped script stays stopped and restarts from the
// top when started; every rez of one item resumes the same state.  In the
// simulator the take is the embed command (a take copy: the original stays)
// and the rez is llRezObject.

const takeOwner = "aaaabbbb-0000-0000-0000-000000000001"

// takeBuf is the rig's output: a bytes.Buffer that a script on its own
// goroutine and the test can write at once.
type takeBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *takeBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *takeBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *takeBuf) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

// takeRig is a synchronous world with an object Egg running src and an
// object Holder whose idle script does the rezzing.
type takeRig struct {
	t      *testing.T
	state  *CLIState
	buf    *takeBuf
	holder *Sim
}

func newTakeRig(t *testing.T, src string) *takeRig {
	t.Helper()
	egg := cliBox("Egg", Vector{128, 128, 25})
	egg.Owner = takeOwner
	egg.Inventory = []InventoryItem{{Name: "s", Type: InventoryScript, Data: src}}
	holder := cliBox("Holder", Vector{129, 128, 25})
	holder.Owner = takeOwner
	holder.Inventory = []InventoryItem{{Name: "rezzer", Type: InventoryScript, Data: `default { state_entry() { } }`}}
	var buf takeBuf
	state := cliState([]*Object{egg.Object, holder.Object})
	state.Out = &buf
	w := state.World
	w.SetOutput(&buf)
	w.SetLoader(func(name string, src []byte) *script.Script {
		r := script.New(nil).Parse(os.Stdout, name, src)
		if r.Fatal || r.Script == nil || r.Script.Failed {
			t.Fatalf("%s does not compile", name)
		}
		return r.Script
	})
	w.AddAgent(NewAgent(takeOwner, "Tester", Vector{128, 129, 25}))
	w.StartObject(egg.Object)
	sims := w.StartObject(holder.Object)
	w.DrainAll()
	return &takeRig{t: t, state: state, buf: &buf, holder: sims[0]}
}

func (r *takeRig) run(line string) {
	r.t.Helper()
	if !ProcessCommand(tokenize(r.t, line), r.state) {
		r.t.Fatalf("%q returned quit", line)
	}
}

// take embeds Egg in Holder as "egg".
func (r *takeRig) take() { r.t.Helper(); r.run("embed Holder Egg egg") }

// rez rezzes "egg" from Holder with param and drains the world.
func (r *takeRig) rez(param int32) {
	r.t.Helper()
	if r.holder.rezObjectCore("egg", [3]float64{130, 128, 25}, [4]float64{0, 0, 0, 1}, param) == "" {
		r.t.Fatal("rez failed")
	}
	r.state.World.DrainAll()
}

// tick advances the world clock and drains.
func (r *takeRig) tick(dt float64) {
	r.state.World.AdvanceTime(dt)
	r.state.World.DrainAll()
}

// lines returns the output lines starting with prefix, and clears the buffer.
func (r *takeRig) lines(prefix string) []string {
	var out []string
	for _, l := range strings.Split(r.buf.String(), "\n") {
		if strings.HasPrefix(l, prefix) {
			out = append(out, l)
		}
	}
	r.buf.Reset()
	return out
}

func wantLines(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}

// Globals, the current state and the listens survive; there is no state_entry,
// and on_rez carries the rez parameter, which llGetStartParameter reads too
// (SL probes p1/p3: g=43 and state two kept, the listen heard "after", sp=0
// for a place; p4: /7 and /8 for llRezObject).
func TestTakeKeepsGlobalsStateAndListens(t *testing.T) {
	r := newTakeRig(t, `integer g;
		default { state_entry() { g = 42; state two; } }
		state two {
			state_entry() { llListen(5, "", "", ""); llOwnerSay("copy entry"); }
			listen(integer c, string n, key id, string m) { ++g; llOwnerSay("copy heard " + m + " g=" + (string)g + " sp=" + (string)llGetStartParameter()); }
			on_rez(integer p) { llOwnerSay("copy on_rez " + (string)p + " g=" + (string)g + " sp=" + (string)llGetStartParameter()); }
		}`)
	r.run("Egg sayto 5 before")
	r.state.World.DrainAll()
	r.buf.Reset()

	r.take()
	r.rez(7)
	wantLines(t, "after the rez", r.lines("copy"), "copy on_rez 7 g=43 sp=7")

	// Chat reaches the copy's restored listen (and the original's).
	r.run("say 5 after")
	r.state.World.DrainAll()
	wantLines(t, "chat after the rez", r.lines("copy heard"),
		"copy heard after g=44 sp=0", "copy heard after g=44 sp=7")
}

// The script's clock stands still in inventory: llGetTime, the timer's phase
// and a sensor repeat's phase resume where they were at the take (SL probe
// p3: on_rez read t=38.1 after 45.7 s, the next tick came at t=40.0; p5: the
// sensor kept its 7 s period on the script clock).
func TestTakeFreezesScriptClock(t *testing.T) {
	r := newTakeRig(t, `default {
			state_entry() { llResetTime(); llSetTimerEvent(10.0); llSensorRepeat("", NULL_KEY, AGENT, 20.0, PI, 4.0); }
			timer() { llOwnerSay("tick sp=" + (string)llGetStartParameter() + " t=" + (string)llRound(llGetTime() * 10)); }
			sensor(integer n) { llOwnerSay("sense sp=" + (string)llGetStartParameter() + " t=" + (string)llRound(llGetTime() * 10)); }
			on_rez(integer p) { llOwnerSay("tick on_rez t=" + (string)llRound(llGetTime() * 10)); }
		}`)
	r.tick(3) // script time 3: timer due at 10, sensor at 4
	r.buf.Reset()
	r.take()
	r.tick(100) // in inventory; the original goes on
	r.buf.Reset()
	r.rez(5)
	wantLines(t, "on_rez", r.lines("tick on_rez"), "tick on_rez t=30")
	r.tick(0.5) // script time 3.5
	wantLines(t, "nothing due yet", r.lines("sense sp=5"))
	r.tick(0.6) // 4.1: the sensor's first sweep
	wantLines(t, "sensor phase", r.lines("sense sp=5"), "sense sp=5 t=41")
	r.tick(5.8) // 9.9
	wantLines(t, "no tick before 10", r.lines("tick sp=5"))
	r.tick(0.2) // 10.1
	wantLines(t, "timer phase", r.lines("tick sp=5"), "tick sp=5 t=101")
}

// Permissions survive (SL probe p5: perms=16 and the owner's key after two
// llRezObject of a taken object).
func TestTakeKeepsPermissions(t *testing.T) {
	r := newTakeRig(t, `default {
			link_message(integer s, integer n, string m, key id) { llRequestPermissions(llGetOwner(), PERMISSION_TRIGGER_ANIMATION); }
			on_rez(integer p) { llOwnerSay("perm " + (string)llGetPermissions() + " " + (string)(llGetPermissionsKey() == llGetOwner())); }
		}`)
	egg := r.state.findPrim("Egg").Base()
	egg.Lock()
	sim := egg.Scripts[0]
	egg.Unlock()
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(0), StringVal(""), KeyVal(NullKey))
	r.state.World.DrainAll()
	r.take()
	r.rez(1)
	wantLines(t, "permissions", r.lines("perm"), "perm 16 1")
}

// Events queued at the take run after on_rez, in order (D77 probe: woke,
// on_rez, q1, q2, q3; D78 p6 the same after llRezObject).
func TestTakeKeepsQueueAfterOnRez(t *testing.T) {
	r := newTakeRig(t, `default {
			link_message(integer s, integer n, string m, key id) { llOwnerSay("ev " + m); }
			on_rez(integer p) { llOwnerSay("ev on_rez " + (string)p); }
		}`)
	egg := r.state.findPrim("Egg").Base()
	egg.Lock()
	sim := egg.Scripts[0]
	egg.Unlock()
	for _, m := range []string{"q1", "q2", "q3"} {
		sim.EnqueueEvent("link_message", IntVal(0), IntVal(0), StringVal(m), KeyVal(NullKey))
	}
	r.take() // with three events waiting
	r.rez(3)
	wantLines(t, "copy and original", r.lines("ev"),
		"ev q1", "ev q2", "ev q3", // the original's, still queued
		"ev on_rez 3", "ev q1", "ev q2", "ev q3")
}

// A script stopped when taken stays stopped: no on_rez, not running, and when
// started again it runs from state_entry with fresh globals and llGetTime
// counting from the rez (SL probes p3 and p5, viewer stop and
// llSetScriptState FALSE alike).
func TestTakeStoppedScriptStaysStopped(t *testing.T) {
	r := newTakeRig(t, `integer c;
		default {
			state_entry() { llOwnerSay("q entry c=" + (string)c + " t=" + (string)llRound(llGetTime())); c = 5; }
			on_rez(integer p) { llOwnerSay("q on_rez"); }
		}`)
	egg := r.state.findPrim("Egg").Base()
	egg.Lock()
	egg.Scripts[0].running.Store(false) // llSetScriptState("s", FALSE)
	egg.Unlock()
	r.tick(10)
	r.buf.Reset()
	r.take()
	r.tick(50)
	r.rez(2)
	wantLines(t, "after the rez", r.lines("q "))
	var copySim *Sim
	var copyPrim Prim
	for _, o := range r.state.World.Objects() {
		if p := o.Prims[0]; p.Base().Name == "Egg" && p != r.state.findPrim("Egg") {
			copyPrim = p
			p.Base().Lock()
			if len(p.Base().Scripts) > 0 {
				copySim = p.Base().Scripts[0]
			}
			p.Base().Unlock()
		}
	}
	if copyPrim == nil {
		t.Fatal("nothing rezzed")
	}
	if copySim != nil {
		t.Fatal("the stopped script runs in the copy")
	}
	r.tick(4)
	if r.state.World.StartStoppedScript(copyPrim, "s") == nil {
		t.Fatal("the copy has no stopped script to start")
	}
	r.state.World.DrainAll()
	wantLines(t, "started by hand", r.lines("q "), "q entry c=0 t=4")
}

// Every rez of one item resumes the same saved state, and the item keeps it
// (SL probe p4: both llRezObject copies read g=3 and ticked at t=18).
func TestTakeEveryRezResumes(t *testing.T) {
	r := newTakeRig(t, `integer g;
		default {
			state_entry() { g = 1; }
			link_message(integer s, integer n, string m, key id) { ++g; }
			on_rez(integer p) { ++g; llOwnerSay("g " + (string)p + " " + (string)g); }
		}`)
	egg := r.state.findPrim("Egg").Base()
	egg.Lock()
	sim := egg.Scripts[0]
	egg.Unlock()
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(0), StringVal(""), KeyVal(NullKey))
	r.state.World.DrainAll() // g = 2
	r.take()
	r.rez(1)
	r.rez(2)
	r.rez(3)
	wantLines(t, "three rezzes", r.lines("g "), "g 1 3", "g 2 3", "g 3 3")
}

// The run state goes into the item's JSON, so a saved and reloaded world
// still resumes it.
func TestTakeRunStateSurvivesSave(t *testing.T) {
	r := newTakeRig(t, `integer g = 1;
		list l;
		default {
			state_entry() { g = 9; l = [1, 2.5, "s", <1,2,3>, ZERO_ROTATION]; llSetTimerEvent(2.0); state two; }
		}
		state two {
			on_rez(integer p) { llOwnerSay("saved g=" + (string)g + " l=" + llList2CSV(l)); }
			timer() { llOwnerSay("saved tick"); llSetTimerEvent(0); }
		}`)
	r.take()
	data, err := MarshalWorld(r.state.World.Objects(), r.state.World.Agents())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `\"run\"`) {
		t.Fatalf("the saved world has no run state:\n%s", data)
	}
	objs, _, err := ParseWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	// Rebuild the rig on the reloaded objects.
	var holderObj *Object
	for _, o := range objs {
		if o.Prims[0].Base().Name == "Holder" {
			holderObj = o
		}
	}
	w := NewWorld(holderObj)
	w.SetOutput(r.buf)
	w.SetLoader(r.state.World.loader)
	r.buf.Reset()
	r.holder = w.StartObject(holderObj)[0]
	r.state.World = w
	r.rez(4)
	r.tick(2.5)
	wantLines(t, "after save and load", r.lines("saved"),
		"saved g=9 l=1, 2.500000, s, <1.000000, 2.000000, 3.000000>, <0.000000, 0.000000, 0.000000, 1.000000>",
		"saved tick")
}

func TestRunValueJSONRoundTrip(t *testing.T) {
	vals := []Value{
		IntVal(-7), FloatVal(0.1), {kind: KFloat, fval: math.Inf(-1)}, {kind: KFloat, fval: math.Copysign(0, -1)},
		StringVal("a\"b"), KeyVal(NullKey), VectorVal(1, -2, 3.5), RotationVal(0, 0, 0.6, 0.8),
		ListVal(nil), ListVal([]Value{IntVal(1), StringVal("x"), FloatVal(2)}),
	}
	for _, v := range vals {
		b, err := json.Marshal(valueToJSON(v))
		if err != nil {
			t.Fatal(err)
		}
		var j ValueJSON
		if err := json.Unmarshal(b, &j); err != nil {
			t.Fatal(err)
		}
		got, ok := valueFromJSON(j)
		if !ok || got.kind != v.kind || got.String() != v.String() || math.Signbit(got.fval) != math.Signbit(v.fval) {
			t.Errorf("%s: %v round-tripped to %v (%v)", b, v, got, ok)
		}
	}
	nan := Value{kind: KFloat, fval: math.NaN()}
	b, _ := json.Marshal(valueToJSON(nan))
	var j ValueJSON
	json.Unmarshal(b, &j)
	if got, ok := valueFromJSON(j); !ok || !math.IsNaN(got.fval) {
		t.Errorf("NaN round-tripped to %v", got)
	}
}

// goAsync makes the rig's world async and runs the Egg's script on its own
// goroutine, as the interactive CLI does.  The returned func ends that
// goroutine and makes the world synchronous again, for the rest of the test
// to drive.
func (r *takeRig) goAsync() (sim *Sim, end func()) {
	egg := r.state.findPrim("Egg").Base()
	egg.Lock()
	sim = egg.Scripts[0]
	egg.Unlock()
	r.state.World.SetAsync(true)
	sim.loopDone = make(chan struct{})
	go sim.runLoop()
	return sim, func() {
		sim.Stop()
		<-sim.loopDone
		r.state.World.SetAsync(false)
	}
}

// D81: a handler asleep in llSleep when its object is taken resumes after
// every rez of the item, before on_rez and the events queued at the take,
// with the rest of its sleep (SL, 2026-12-13: two llRezObject copies both
// printed "woke", ahead of on_rez).  The take does not wait for the handler;
// the original goes on with it too (embed is a take copy).
func TestTakeAsyncResumesSleepingHandler(t *testing.T) {
	r := newTakeRig(t, `integer g;
		default {
			link_message(integer s, integer n, string m, key id) {
				g = n; llOwnerSay("h start " + (string)n);
				float t = llGetTime();
				llSleep(0.3);
				g += 10;
				llOwnerSay("h woke " + (string)n + " g=" + (string)g + " slept=" + (string)(llGetTime() - t));
			}
			on_rez(integer p) { llOwnerSay("h on_rez " + (string)p + " g=" + (string)g); }
		}`)
	sim, end := r.goAsync()
	r.buf.Reset()
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(1), StringVal(""), KeyVal(NullKey))
	time.Sleep(50 * time.Millisecond) // the handler is asleep
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(2), StringVal(""), KeyVal(NullKey))
	start := time.Now()
	r.take()
	if d := time.Since(start); d > 150*time.Millisecond {
		t.Errorf("the take waited %v for the handler", d)
	}
	end()
	wantLines(t, "the original", r.lines("h "),
		"h start 1", "h woke 1 g=11 slept=0.000000", "h start 2", "h woke 2 g=12 slept=0.000000")

	for _, p := range []int32{5, 6} {
		r.rez(p)
		got := r.lines("h ")
		if len(got) != 4 {
			t.Fatalf("rez %d: %q", p, got)
		}
		// The copy slept only the rest of the sleep, on its own clock.
		var slept float64
		if _, err := fmt.Sscanf(got[0], "h woke 1 g=11 slept=%f", &slept); err != nil || slept < 0.1 || slept > 0.29 {
			t.Errorf("rez %d: the resumed handler: %q", p, got[0])
		}
		wantLines(t, fmt.Sprintf("rez %d", p), got[1:],
			fmt.Sprintf("h on_rez %d g=11", p), "h start 2", "h woke 2 g=12 slept=0.300000")
	}
}

// A busy handler is captured at its next statement, and the copy goes on
// from there: the library calls it had made are replayed, not made again,
// and it ends exactly as the original does.
func TestTakeAsyncResumesBusyHandler(t *testing.T) {
	r := newTakeRig(t, `integer sum;
		default {
			link_message(integer s, integer n, string m, key id) {
				llOwnerSay("b start");
				integer i;
				for (i = 0; i < 400000; ++i) sum += llAbs(i % 7 - 3);
				llOwnerSay("b done i=" + (string)i + " sum=" + (string)sum);
			}
			on_rez(integer p) { llOwnerSay("b on_rez sum=" + (string)sum); }
		}`)
	sim, end := r.goAsync()
	r.buf.Reset()
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(0), StringVal(""), KeyVal(NullKey))
	time.Sleep(30 * time.Millisecond)
	r.take()
	end()
	wantLines(t, "the original", r.lines("b "), "b start", "b done i=400000 sum=685713")

	item := r.state.findPrim("Holder").Base().Inventory
	var objs []ObjectJSON
	for _, it := range item {
		if it.Name == "egg" {
			if err := json.Unmarshal([]byte(it.Data), &objs); err != nil {
				t.Fatal(err)
			}
		}
	}
	run := objs[0].Prims[0].Inventory[0].Run
	if run == nil || run.Frame == nil {
		t.Fatalf("no handler was saved: %+v", run)
	}
	if n := len(run.Frame.Calls); n == 0 || n >= 400000 || run.Frame.Sleeping {
		t.Fatalf("the handler was not taken in the middle: %d calls, sleeping %v", n, run.Frame.Sleeping)
	}

	r.rez(1)
	wantLines(t, "the copy", r.lines("b "), "b done i=400000 sum=685713", "b on_rez sum=685713")
}

// A resumed handler that changes state: the change clears the queue as any
// does, on_rez and the events saved at the take with it (SL, 2026-12-16,
// probe D81 P3: "st woke", then state_entry in two, and neither on_rez nor
// the queued listen ever came).
func TestTakeAsyncResumedHandlerChangesState(t *testing.T) {
	r := newTakeRig(t, `default {
			link_message(integer s, integer n, string m, key id) {
				if (n == 2) { llOwnerSay("st queued"); return; }
				llOwnerSay("st start"); llSleep(0.3); llOwnerSay("st woke"); state two;
			}
			on_rez(integer p) { llOwnerSay("st on_rez"); }
		}
		state two {
			state_entry() { llOwnerSay("st two entry"); }
			on_rez(integer p) { llOwnerSay("st two on_rez"); }
		}`)
	sim, end := r.goAsync()
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(1), StringVal(""), KeyVal(NullKey))
	time.Sleep(50 * time.Millisecond)
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(2), StringVal(""), KeyVal(NullKey))
	r.take()
	end()
	r.buf.Reset()
	r.rez(1)
	wantLines(t, "the copy", r.lines("st "), "st woke", "st two entry")
}

// A copy taken again while its resumed handler sleeps saves that handler
// once more, with what is left of the sleep, and its copy finishes it.
func TestTakeAsyncResumedHandlerTakenAgain(t *testing.T) {
	r := newTakeRig(t, `integer g;
		default {
			link_message(integer s, integer n, string m, key id) {
				g = llGetUnixTime() * 0 + 1;
				llSleep(0.3);
				++g;
				llSleep(0.3);
				llOwnerSay("r woke g=" + (string)(g + 1));
			}
			on_rez(integer p) { llOwnerSay("r on_rez " + (string)p); }
		}`)
	sim, end := r.goAsync()
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(0), StringVal(""), KeyVal(NullKey))
	time.Sleep(50 * time.Millisecond)
	r.take()
	end()
	r.buf.Reset()

	// Rez the copy without draining it, and run it on its own goroutine.
	w := r.state.World
	if r.holder.rezObjectCore("egg", [3]float64{130, 128, 25}, [4]float64{0, 0, 0, 1}, 7) == "" {
		t.Fatal("rez failed")
	}
	objs := w.Objects()
	cp := objs[len(objs)-1].Prims[0].Base()
	cp.Lock()
	copySim := cp.Scripts[0]
	cp.Name = "Copy"
	cp.Unlock()
	w.SetAsync(true)
	copySim.loopDone = make(chan struct{})
	go copySim.runLoop()
	time.Sleep(400 * time.Millisecond) // in the second sleep now
	r.run("embed Holder Copy egg2")
	copySim.Stop()
	<-copySim.loopDone
	w.SetAsync(false)
	wantLines(t, "the first copy", r.lines("r "), "r woke g=3", "r on_rez 7")

	if r.holder.rezObjectCore("egg2", [3]float64{131, 128, 25}, [4]float64{0, 0, 0, 1}, 8) == "" {
		t.Fatal("rez failed")
	}
	w.DrainAll()
	// The first copy's on_rez was still queued behind its handler when it
	// was taken, so the second copy gets it after its own.
	wantLines(t, "the second copy", r.lines("r "), "r woke g=3", "r on_rez 8", "r on_rez 7")
}

// A handler the take cannot capture where it stands (here: past the record
// limit) is waited for, and what the copy resumes from is its end.
func TestTakeAsyncWaitsForUnrecordedHandler(t *testing.T) {
	old := maxFrameCalls
	maxFrameCalls = 0
	defer func() { maxFrameCalls = old }()
	r := newTakeRig(t, `integer g;
		default {
			link_message(integer s, integer n, string m, key id) { g = 1; llOwnerSay("orig a"); llSleep(0.3); g = 2; llOwnerSay("orig woke"); }
			on_rez(integer p) { llOwnerSay("async g=" + (string)g); }
		}`)
	sim, end := r.goAsync()
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(0), StringVal(""), KeyVal(NullKey))
	time.Sleep(50 * time.Millisecond) // the handler is asleep
	r.take()
	if got := r.buf.String(); !strings.Contains(got, "orig woke") {
		t.Errorf("the take did not wait for the handler: %q", got)
	}
	end()
	r.buf.Reset()
	r.rez(1)
	wantLines(t, "copy", r.lines("async"), "async g=2")
}

// A handler that cannot be captured and does not end in time costs the
// script its run state, not the take: it restarts when rezzed.
func TestTakeAsyncBusyScriptRestarts(t *testing.T) {
	oldWait, oldMax := takeWait, maxFrameCalls
	takeWait, maxFrameCalls = 50*time.Millisecond, 0
	defer func() { takeWait, maxFrameCalls = oldWait, oldMax }()
	r := newTakeRig(t, `integer g;
		default {
			state_entry() { llOwnerSay("busy entry g=" + (string)g); }
			link_message(integer s, integer n, string m, key id) { g = 1; llOwnerSay("x"); llSleep(0.4); }
			on_rez(integer p) { llOwnerSay("busy on_rez g=" + (string)g); }
		}`)
	sim, end := r.goAsync()
	r.buf.Reset()
	sim.EnqueueEvent("link_message", IntVal(0), IntVal(0), StringVal(""), KeyVal(NullKey))
	time.Sleep(20 * time.Millisecond)
	r.take()
	end()
	r.rez(1)
	wantLines(t, "restarted", r.lines("busy"), "busy entry g=0", "busy on_rez g=0")
}
