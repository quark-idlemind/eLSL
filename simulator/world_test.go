package simulator_test

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

// testLoader compiles LSL source without optimization, for World.StartObject.
func testLoader(name string, src []byte) *script.Script {
	r := script.New(nil).Parse(os.Stdout, name, src)
	if r.Fatal || r.Script == nil || r.Script.Failed {
		return nil
	}
	return r.Script
}

// -- World registry basics ----------------------------------------------------

func TestWorldAddRemove(t *testing.T) {
	a := simulator.DefaultObject()
	w := simulator.NewWorld(a.Base().Object)
	if got := len(w.Objects()); got != 1 {
		t.Fatalf("initial object count = %d, want 1", got)
	}
	b := simulator.NewCubeObject("B", simulator.NullKey, simulator.Vector{1, 2, 3})
	w.Add(b)
	w.Add(b) // idempotent
	if got := len(w.Objects()); got != 2 {
		t.Fatalf("after add count = %d, want 2", got)
	}
	if w.FindPrim("B") == nil {
		t.Error("FindPrim(B) should resolve the added cube")
	}
	w.Remove(a.Base().Object)
	if got := len(w.Objects()); got != 1 {
		t.Fatalf("after remove count = %d, want 1", got)
	}
}

func TestNewCubeObject(t *testing.T) {
	c := simulator.NewCubeObject("Cube", "11112222-0000-0000-0000-000000000001", simulator.Vector{10, 20, 30})
	if len(c.Prims) != 1 {
		t.Fatalf("cube should be single-prim, got %d", len(c.Prims))
	}
	b := c.Prims[0].Base()
	if b.Size != (simulator.Vector{0.5, 0.5, 0.5}) {
		t.Errorf("cube size = %v, want <0.5,0.5,0.5>", b.Size)
	}
	if b.Pos != (simulator.Vector{10, 20, 30}) {
		t.Errorf("cube pos = %v, want <10,20,30>", b.Pos)
	}
	if b.Owner != "11112222-0000-0000-0000-000000000001" {
		t.Errorf("cube owner = %q", b.Owner)
	}
}

// -- llDie --------------------------------------------------------------------

func TestLLDie(t *testing.T) {
	src := `default { state_entry() {
		llDie();
		llOwnerSay("unreachable");
	} }`
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.World = world
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")

	if got := strings.TrimSpace(buf.String()); got != "" {
		t.Errorf("llDie should interrupt the script, got output %q", got)
	}
	if len(world.Objects()) != 0 {
		t.Errorf("llDie should remove the object from the world, %d remain", len(world.Objects()))
	}
}

// -- llRezObject --------------------------------------------------------------

func TestLLRezObject(t *testing.T) {
	// The rezzer holds an OBJECT inventory item (object JSON) and a script that
	// rezzes it.  The rezzed object's own script reports its on_rez start param.
	const rezzedJSON = `[{"prims":[{"type":"box","name":"Rezzed","inventory":[` +
		`{"name":"child.lsl","type":"script","data":"default{on_rez(integer p){llOwnerSay(\"rezzed:\"+(string)p);}}"}` +
		`]}]}]`
	const rezzerSrc = `default {
		state_entry() { llRezObject("egg", <130,128,25>, ZERO_VECTOR, ZERO_ROTATION, 7); }
		object_rez(key id) { llOwnerSay("object_rez"); }
	}`

	rezzer := simulator.DefaultObject()
	rezzer.Base().Name = "Rezzer"
	rezzer.Base().Inventory = []simulator.InventoryItem{
		{Name: "rezzer.lsl", Type: simulator.InventoryScript, Data: rezzerSrc},
		{Name: "egg", Type: simulator.InventoryObject, Data: rezzedJSON},
	}

	var buf bytes.Buffer
	world := simulator.NewWorld(rezzer.Base().Object)
	world.SetOutput(&buf)
	world.SetLoader(testLoader)
	world.StartObject(rezzer.Base().Object)
	world.DrainAll()

	out := buf.String()
	if !strings.Contains(out, "object_rez") {
		t.Errorf("rezzer should receive object_rez, got %q", out)
	}
	if !strings.Contains(out, "rezzed:7") {
		t.Errorf("rezzed object's on_rez should fire with start param 7, got %q", out)
	}
	if len(world.Objects()) != 2 {
		t.Errorf("world should hold the rezzer and the rezzed object, got %d", len(world.Objects()))
	}
	if world.FindPrim("Rezzed") == nil {
		t.Error("rezzed object should be findable by name")
	}
}

// TestStopAllStopsLateStartedScript covers the shutdown race that made
// `elslsim --world world.json < commands` die with "all goroutines are asleep
// - deadlock!" after every llRemoteLoadScriptPin (D54): a script started AFTER
// StopAll took its snapshot was never sent a stopEvent, so its goroutine sat
// on its channel forever and World.Wait never returned.  The late script must
// still run its state_entry -- shutdown stops scripts, it does not silence
// them -- and Wait must then return.
func TestStopAllStopsLateStartedScript(t *testing.T) {
	prim := simulator.DefaultObject()
	var buf bytes.Buffer
	w := simulator.NewWorld(prim.Base().Object)
	w.SetOutput(&buf)
	w.SetLoader(testLoader)
	w.SetAsync(true)

	w.StopAll() // shutdown has begun
	sim := w.StartScript(prim, simulator.InventoryItem{
		Name: "late", Type: simulator.InventoryScript,
		Data: `default { state_entry() { llOwnerSay("late ran"); } }`,
	})
	if sim == nil {
		t.Fatal("late script failed to start")
	}

	done := make(chan struct{})
	go func() { w.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("World.Wait did not return: a script started during shutdown was never stopped")
	}
	if got := buf.String(); !strings.Contains(got, "late ran") {
		t.Errorf("the late script should still run state_entry, got %q", got)
	}
}
