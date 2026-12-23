package simulator

// This file implements Category E ("shared world registry + script scheduler")
// of the simulator function-mechanism plan -- the keystone that promotes the
// world from per-Sim []*Object snapshots to a single mutable registry owning
// every Object and every running Sim.  It is the foundation llDie / llRezObject
// / llGiveInventory and the CLI "create" command build on.

import (
	"io"
	"os"
	"sync"
	"time"

	"github.com/quark-idlemind/elsl/script"
)

// ScriptLoader compiles LSL source into a runnable script, returning nil on
// failure.  The World uses it to start scripts on objects it loads, rezzes, or
// creates.  The cmd layer supplies one that carries the LSL definitions.
type ScriptLoader func(name string, src []byte) *script.Script

// World is the shared, mutable registry of every Object and every running Sim.
// All sims in one simulation reference the same World, so a llRezObject / llDie
// / llCreateLink mutation is visible to every script's broadcasts and lookups.
//
// Use NewWorld to construct one.  A World started with SetAsync(true) runs each
// script in its own goroutine (the interactive CLI); otherwise scripts are left
// for the caller to drive synchronously (tests), and DrainAll runs them to
// quiescence.
// RegionInfo holds the configurable region/simulator metadata returned by the
// llGetRegion* family (Phase 1 G2).  defaultRegion seeds a new World.
type RegionInfo struct {
	Name         string  // llGetRegionName
	Corner       Vector  // llGetRegionCorner (global SW corner)
	Flags        int32   // llGetRegionFlags bitmask
	FPS          float64 // llGetRegionFPS
	TimeDilation float64 // llGetRegionTimeDilation
	Hostname     string  // llGetSimulatorHostname
}

var defaultRegion = RegionInfo{
	Name:         "Simulator",
	Corner:       Vector{256000, 256000, 0},
	Flags:        0,
	FPS:          45.0,
	TimeDilation: 1.0,
	Hostname:     "localhost",
}

type World struct {
	mu      sync.Mutex
	objects []*Object
	agents  []*Agent
	sims    []*Sim
	dialogs []*PendingDialog
	region  RegionInfo
	parcel  Parcel
	env     Environment

	out      io.Writer
	loader   ScriptLoader
	async    bool
	stopping bool // StopAll has run: newly started sims stop themselves too
	wg       sync.WaitGroup

	// Virtual clock (Phase 3 G10): now advances via AdvanceTime (tests) or the
	// real-time ticker (async CLI); fireDue then delivers due timer / sensor
	// events.  epoch anchors virtual time 0 to a wall-clock time; SimTime()
	// (epoch + now) is what llGetTimestamp and friends report, and SetSimTime
	// moves the anchor without disturbing the schedules on the now axis.
	clockMu  sync.Mutex
	now      float64
	epoch    time.Time
	tickOnce sync.Once
	tickDone chan struct{}

	// Simulated networking (Phase 5 G20): granted capability URLs and in-flight
	// HTTP requests.  No traffic ever leaves the process.
	netMu   sync.Mutex
	urls    map[string]*Sim
	httpReq map[string]httpPending

	// Experience (Phase 6 G22): one shared experience with a key-value store and
	// the set of agents that have accepted it.
	expMu     sync.Mutex
	expKey    string
	expName   string
	expKV     map[string]string
	expAgents map[string]bool
}

// NewWorld returns a World registering the given objects.  Output, the script
// loader, and async mode default to off; configure them with the setters before
// starting scripts that need them.
func NewWorld(objects ...*Object) *World {
	return &World{
		objects:   append([]*Object(nil), objects...),
		epoch:     time.Now().UTC(),
		region:    defaultRegion,
		parcel:    defaultParcel(),
		env:       defaultEnvironment,
		expKey:    defaultExperienceKey,
		expName:   "elslsim Experience",
		expKV:     map[string]string{},
		expAgents: map[string]bool{},
	}
}

// The world of a script run on its own: where its prim is, and who owns it.
const (
	standaloneOwner = "00000000-0000-0000-0000-000000000002" // as DefaultObject has it
	standaloneName  = "Elslsim Owner"
)

var standalonePos = Vector{128, 128, 22}

// NewStandalone returns a sim for a script run on its own, in a region that holds
// nothing but the script's prim and the prim's owner, two metres off.  The script
// is an item of the prim called name, with source src.  Nothing runs until
// DrainTimed; the world has no goroutines of its own.
func NewStandalone(scr *script.Script, name, src string, out io.Writer) *Sim {
	prim := DefaultObject()
	pb := prim.Base()
	pb.Pos = standalonePos
	pb.Inventory = []InventoryItem{{
		Name: name, Type: InventoryScript, UUID: NewUUID(), Data: src,
		Creator: pb.Owner, Time: time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		Perms: defaultObjectPerms,
	}}
	w := NewWorld(pb.Object)
	w.SetOutput(out)
	w.AddAgent(NewAgent(standaloneOwner, standaloneName,
		Vector{standalonePos[0] + 2, standalonePos[1], standalonePos[2]}))
	sim := New(scr, prim, out)
	sim.ScriptName = name
	sim.World = w
	sim.resetElapsed()
	pb.Scripts = []*Sim{sim}
	w.sims = append(w.sims, sim)
	return sim
}

// Region returns the world's region metadata.
func (w *World) Region() RegionInfo {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.region
}

// SetRegion replaces the world's region metadata.
func (w *World) SetRegion(r RegionInfo) {
	w.mu.Lock()
	w.region = r
	w.mu.Unlock()
}

// SetOutput sets the writer new sims started by this World inherit.
func (w *World) SetOutput(out io.Writer) { w.out = out }

// SetLoader sets the compiler used to start scripts on loaded/rezzed objects.
func (w *World) SetLoader(l ScriptLoader) { w.loader = l }

// SetAsync selects whether StartObject runs each script in its own goroutine
// (true, for the interactive CLI) or leaves it for synchronous draining (false).
func (w *World) SetAsync(async bool) { w.async = async }

// snapshot returns a copy of the object list taken under the registry lock.
func (w *World) snapshot() []*Object {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]*Object(nil), w.objects...)
}

// Objects returns a snapshot of the registered objects.
func (w *World) Objects() []*Object { return w.snapshot() }

// FindPrim resolves a UUID or name to a prim across all registered objects.
func (w *World) FindPrim(name string) Prim { return FindPrim(name, w.snapshot()) }

// AddAgent registers an avatar in the world.  A second agent with the same UUID
// replaces the first.
func (w *World) AddAgent(a *Agent) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i, existing := range w.agents {
		if existing.UUID == a.UUID {
			w.agents[i] = a
			return
		}
	}
	w.agents = append(w.agents, a)
}

// Agents returns a snapshot of the registered avatars.
func (w *World) Agents() []*Agent {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]*Agent(nil), w.agents...)
}

// FindAgent returns the registered avatar with the given UUID, or nil.
func (w *World) FindAgent(uuid string) *Agent {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, a := range w.agents {
		if a.UUID == uuid {
			return a
		}
	}
	return nil
}

// Resolve maps an arbitrary key to either a prim or an avatar (Category F): it
// returns the matching prim (agent nil) or the matching agent (prim nil), or
// both nil if the key names neither.  A UUID that matches a prim wins over an
// agent with the same UUID, but the two namespaces never collide in practice.
func (w *World) Resolve(key string) (Prim, *Agent) {
	if p := w.FindPrim(key); p != nil {
		return p, nil
	}
	if a := w.FindAgent(key); a != nil {
		return nil, a
	}
	return nil, nil
}

// Add registers an object in the world.  It is a no-op if already present.
func (w *World) Add(obj *Object) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.addLocked(obj)
}

// addLocked registers obj; the caller must hold w.mu.
func (w *World) addLocked(obj *Object) {
	for _, o := range w.objects {
		if o == obj {
			return
		}
	}
	w.objects = append(w.objects, obj)
}

// removeLocked unregisters obj; the caller must hold w.mu.
func (w *World) removeLocked(obj *Object) {
	for i, o := range w.objects {
		if o == obj {
			w.objects = append(w.objects[:i], w.objects[i+1:]...)
			return
		}
	}
}

// Remove unregisters an object (llDie).  Its prims' scripts are not stopped
// here; callers stop them explicitly.
func (w *World) Remove(obj *Object) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.removeLocked(obj)
}

// StartObject compiles and starts every enabled script in obj's prims, wiring
// each Sim to this World and registering obj if it is not already present.  In
// async mode each script runs in its own goroutine; otherwise the sims are left
// for DrainAll / a test to drive.  The optional initial events (e.g. an on_rez)
// are queued after each script's state_entry, in order.  Returns the new sims.
func (w *World) StartObject(obj *Object, initial ...Event) []*Sim {
	w.Add(obj)
	var started []*Sim
	for _, prim := range obj.Prims {
		pb := prim.Base()
		pb.Lock()
		inv := append([]InventoryItem(nil), pb.Inventory...)
		pb.Unlock()
		for _, item := range inv {
			if sim := w.StartScript(prim, item, initial...); sim != nil {
				started = append(started, sim)
			}
		}
	}
	return started
}

// StartScript compiles and starts a single enabled inventory script in prim,
// wiring it to the World and queuing the initial events.  Returns nil for a
// disabled item, a non-script, or a compile failure.  An on_rez among the
// initial events also supplies llGetStartParameter, as it does in SL: a rez
// gives the script the rez parameter.  With no rez the script reads the start
// parameter its item carries (InventoryItem.StartParam).
func (w *World) StartScript(prim Prim, item InventoryItem, initial ...Event) *Sim {
	param, rezzed := startParamOf(initial)
	if !rezzed {
		param = item.StartParam
	}
	return w.startScript(prim, item, param, initial)
}

// StartStoppedScript starts the script item name in prim by hand, the way
// ticking "Running" in the viewer does: an item that arrived stopped (a
// llRemoteLoadScriptPin with running=FALSE, a llGiveInventory) is enabled and
// run from the top.  It reads the start parameter the item has carried since
// it arrived, with no on_rez (D58).  Returns nil when prim has no such stopped
// script, or when it does not compile.
func (w *World) StartStoppedScript(prim Prim, name string) *Sim {
	pb := prim.Base()
	pb.Lock()
	idx := invFindItem(pb, name)
	if idx < 0 || pb.Inventory[idx].Type != InventoryScript || !pb.Inventory[idx].Disabled {
		pb.Unlock()
		return nil
	}
	pb.Inventory[idx].Disabled = false
	item := pb.Inventory[idx]
	pb.Inventory[idx].HasArrived = false // the count started once; a reset starts it again
	pb.Unlock()
	sim := w.StartScript(prim, item)
	if sim == nil {
		pb.Lock()
		if i := invFindItem(pb, name); i >= 0 {
			pb.Inventory[i].Disabled = true // it did not start; it is still stopped
		}
		pb.Unlock()
	}
	return sim
}

// retire removes sim from the World's registry once the script is destroyed,
// so nothing keeps visiting it.  The sim is stopped by the caller.
func (w *World) retire(sim *Sim) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i, s := range w.sims {
		if s == sim {
			w.sims = append(w.sims[:i], w.sims[i+1:]...)
			return
		}
	}
}

// StartScriptParam starts a single enabled inventory script like StartScript,
// but seeds llGetStartParameter WITHOUT queueing any event.  This is what
// llRemoteLoadScriptPin needs: a delivered script runs state_entry and nothing
// else, yet llGetStartParameter returns the value the sender passed (measured
// in live SL 2026-08-03, V5, 13 deliveries -- see LOCAL/open/D54.md).
func (w *World) StartScriptParam(prim Prim, item InventoryItem, startParam int32) *Sim {
	return w.startScript(prim, item, startParam, nil)
}

// startScript is the body shared by StartScript and StartScriptParam: the
// start parameter is passed separately from the initial events, so a caller
// can set one without the other.
func (w *World) startScript(prim Prim, item InventoryItem, startParam int32, initial []Event) *Sim {
	if item.Type != InventoryScript || item.Disabled {
		return nil
	}
	scr := w.loadScript(item)
	if scr == nil {
		return nil
	}
	pb := prim.Base()
	sim := New(scr, prim, w.out)
	sim.ScriptName = item.Name
	sim.World = w
	sim.resetElapsed() // llGetTime starts at 0 on the World clock
	if item.HasArrived {
		sim.timeBase = item.Arrived // ... or at the delivery of an item that arrived stopped (D77)
	}
	// A script taken into inventory while running resumes where it was
	// (D78): no state_entry, its saved queue after the initial events.  The
	// item gives up its run state as it starts; the running instance now
	// holds it, and a later take captures it afresh.
	var queue []Event
	resumed := false
	if item.Run != nil {
		queue, resumed = sim.restoreRun(item.Run)
		pb.Lock()
		if i := invFindItem(pb, item.Name); i >= 0 {
			pb.Inventory[i].Run = nil
		}
		pb.Unlock()
	}
	pb.Lock()
	pb.Scripts = append(pb.Scripts, sim)
	pb.Unlock()
	w.mu.Lock()
	w.sims = append(w.sims, sim)
	w.mu.Unlock()
	if resumed {
		w.resumeSim(sim, startParam, initial, queue)
	} else {
		w.startSim(sim, startParam, initial)
	}
	return sim
}

// startParamOf returns the start parameter carried by an on_rez event among
// initial, and whether there was one: a rezzed script reads it back with
// llGetStartParameter as well as receiving it in the event.
func startParamOf(initial []Event) (int32, bool) {
	for _, ev := range initial {
		if ev.Name == "on_rez" && len(ev.Args) > 0 {
			return ev.Args[0].ToInt().ival, true
		}
	}
	return 0, false
}

// loadScript reads an inventory script's source (path or inline) and compiles
// it through the World's loader.  Returns nil if there is no loader or
// compilation fails.
func (w *World) loadScript(item InventoryItem) *script.Script {
	if w.loader == nil {
		return nil
	}
	name := item.Name
	src := []byte(item.Data)
	if ScriptDataIsPath(item.Data) {
		name = item.Data
		data, err := os.ReadFile(item.Data)
		if err != nil {
			return nil
		}
		src = data
	}
	return w.loader(name, src)
}

// startSim sets the sim's start parameter, queues its initial state_entry plus
// any extra events (in order), then either launches its Run loop in a goroutine
// (async) or leaves it for a synchronous drain.
func (w *World) startSim(sim *Sim, startParam int32, initial []Event) {
	sim.startParam = startParam
	sim.setState("default")
	sim.EnqueueEvent("state_entry")
	for _, ev := range initial {
		sim.EnqueueEventDetected(ev.Name, ev.Detected, ev.Args...)
	}
	w.launch(sim)
}

// resumeSim is startSim for a script whose run state restoreRun has put back:
// no state_entry, the initial events (an on_rez) and then the events that
// were queued when it was taken.  Measured in live SL 2026-12-13 (D77, D78):
// on_rez runs before the events queued at the take.
func (w *World) resumeSim(sim *Sim, startParam int32, initial, queue []Event) {
	sim.startParam = startParam
	for _, ev := range initial {
		sim.EnqueueEventDetected(ev.Name, ev.Detected, ev.Args...)
	}
	for _, ev := range queue {
		sim.markQueued(ev.Name)
		sim.EnqueueEventDetected(ev.Name, ev.Detected, ev.Args...)
	}
	w.launch(sim)
}

// launch runs a sim whose first events are queued: in its own goroutine in
// an async world, or not at all (left for a synchronous drain).
func (w *World) launch(sim *Sim) {
	if w.async {
		// A script can start another script (llRemoteLoadScriptPin) after
		// StopAll has taken its snapshot, and a sim nobody ever stops keeps
		// Wait blocked forever.  Reading the flag under w.mu pairs with
		// StopAll setting it there: either the snapshot saw this sim, or this
		// sees the flag.  The newcomer still runs its state_entry -- the stop
		// is queued behind it -- so shutdown does not swallow its output.  The
		// real-time ticker must not be (re)started during shutdown either: its
		// goroutine is in the same WaitGroup and nothing would stop it again.
		w.mu.Lock()
		stopping := w.stopping
		w.mu.Unlock()
		if !stopping {
			w.startClock() // real-time timer/sensor ticking for the interactive CLI
		}
		w.wg.Add(1)
		sim.loopDone = make(chan struct{})
		go func() {
			defer w.wg.Done()
			sim.runLoop()
		}()
		if stopping {
			sim.Stop()
		}
	}
}

// StopAll stops the clock and every registered sim's Run loop.  The stopping
// flag is raised in the same critical section that snapshots the sims, so a
// script that starts another one during shutdown cannot slip through unstopped
// (see startSim).
func (w *World) StopAll() {
	w.stopClock()
	w.mu.Lock()
	w.stopping = true
	sims := append([]*Sim(nil), w.sims...)
	w.mu.Unlock()
	for _, sim := range sims {
		sim.Stop()
	}
}

// Wait blocks until every goroutine-run script has exited (async mode).
func (w *World) Wait() { w.wg.Wait() }

// DrainAll runs every registered sim to quiescence (synchronous mode): it
// repeatedly drains all sims' pending events until no sim has any left, so
// cross-script effects (a rez delivering object_rez, a give firing changed)
// settle.  A guard caps the number of rounds to avoid spinning forever on a
// self-perpetuating event loop.
func (w *World) DrainAll() {
	for round := 0; round < 10000; round++ {
		w.mu.Lock()
		sims := append([]*Sim(nil), w.sims...)
		w.mu.Unlock()
		progressed := false
		for _, sim := range sims {
			if sim.DrainPending() {
				progressed = true
			}
		}
		if !progressed {
			return
		}
	}
}
