package simulator_test

import (
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// -- G18 Physics & motion ----------------------------------------------------

func TestPhysicsData(t *testing.T) {
	src := `default { state_entry() {
		llOwnerSay("mass:" + (string)llGetMass());            // 0.5^3 * 10 = 1.25 (SL units)
		llOwnerSay("mks:" + (string)llGetMassMKS());          // mass * 100 = 125 kg
		llSetVelocity(<1,2,3>, FALSE);
		llOwnerSay("vel:" + (string)llGetVel());
		llOwnerSay("mat:" + (string)llGetListLength(llGetPhysicsMaterial()));
		llOwnerSay("energy:" + (string)llGetEnergy());
	} }`
	prim := simulator.DefaultObject()
	_, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	got := strings.TrimSpace(buf.String())
	for _, want := range []string{
		"mass:1.250000", "mks:125.000000", "vel:<1.00000, 2.00000, 3.00000>", "mat:4", "energy:1.000000",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("physics: missing %q in %q", want, got)
		}
	}
}

func TestCastRay(t *testing.T) {
	caster := simulator.DefaultObject() // root at <0,0,0>
	target := simulator.NewCubeObject("Wall", "owner", simulator.Vector{5, 0, 0})
	tkey := target.Prims[0].Base().UUID
	world := simulator.NewWorld(caster.Base().Object, target)
	src := `default { state_entry() {
		list hits = llCastRay(<0,0,0>, <10,0,0>, [RC_MAX_HITS, 4]);
		llOwnerSay("n:" + (string)llList2Integer(hits, -1));
		llOwnerSay("hit:" + (string)(llList2Key(hits, 0) == "` + tkey + `"));
	} }`
	_, buf := p2sim(t, src, caster, world)
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "n:1") || !strings.Contains(got, "hit:1") {
		t.Errorf("castRay should hit the wall once, got %q", got)
	}
}

func TestCastRayMiss(t *testing.T) {
	caster := simulator.DefaultObject()
	target := simulator.NewCubeObject("Wall", "owner", simulator.Vector{5, 50, 0}) // off to the side
	world := simulator.NewWorld(caster.Base().Object, target)
	src := `default { state_entry() {
		list hits = llCastRay(<0,0,0>, <10,0,0>, []);
		llOwnerSay("n:" + (string)llList2Integer(hits, -1));
	} }`
	_, buf := p2sim(t, src, caster, world)
	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "n:0") {
		t.Errorf("castRay should miss, got %q", got)
	}
}

func TestPositionTarget(t *testing.T) {
	src := `integer h;
	default {
		state_entry() { h = llTarget(<0,0,0>, 2.0); } // root is at <0,0,0> -> in range
		at_target(integer num, vector tp, vector op) { llOwnerSay("at"); llTargetRemove(h); }
		not_at_target() { llOwnerSay("not"); }
	}`
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	sim, buf := p2sim(t, src, prim, world)
	world.AdvanceTime(1.0)
	sim.DrainPending()
	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "at") {
		t.Errorf("at_target should fire when in range, got %q", got)
	}
}

// -- G19 Combat / damage -----------------------------------------------------

func TestHealthAndDamage(t *testing.T) {
	victim := simulator.NewCubeObject("Victim", "owner", simulator.Vector{1, 0, 0})
	vkey := victim.Prims[0].Base().UUID
	host := simulator.DefaultObject()
	world := simulator.NewWorld(host.Base().Object, victim)
	src := `default { state_entry() {
		key v = "` + vkey + `";
		llOwnerSay("h0:" + (string)llGetHealth(v));   // 100
		llDamage(v, 30.0, 0);
		llOwnerSay("h1:" + (string)llGetHealth(v));   // 70
	} }`
	_, buf := p2sim(t, src, host, world)
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "h0:100.000000") || !strings.Contains(got, "h1:70.000000") {
		t.Errorf("health/damage: got %q", got)
	}
}

func TestLethalDamage(t *testing.T) {
	// A lethal hit fires on_death on the victim and removes it from the world.
	const victimSrc = `default { on_death() { llOwnerSay("dying"); } }`
	victim := simulator.DefaultObject()
	victim.Base().Name = "Victim"
	victim.Base().Inventory = []simulator.InventoryItem{
		{Name: "v.lsl", Type: simulator.InventoryScript, Data: victimSrc},
	}
	host := simulator.DefaultObject()
	host.Base().Name = "Host"
	vkey := victim.Base().UUID

	var buf strings.Builder
	world := simulator.NewWorld()
	world.SetOutput(&buf)
	world.SetLoader(testLoader)
	world.StartObject(victim.Base().Object)
	world.StartObject(host.Base().Object)
	world.DrainAll()

	// Host damages the victim lethally.
	hostSim := simulator.New(mustParse(t, `default{state_entry(){}}`), host, &buf)
	hostSim.World = world
	hostSim.Drain("default")
	// Use the host sim's applyDamage via a script call path:
	src := `default { state_entry() { llDamage("` + vkey + `", 200.0, 0); } }`
	killer := simulator.New(mustParse(t, src), host, &buf)
	killer.World = world
	killer.Drain("default")
	world.DrainAll()

	if !strings.Contains(buf.String(), "dying") {
		t.Errorf("victim should fire on_death, got %q", buf.String())
	}
	if world.FindPrim(vkey) != nil {
		t.Error("victim should be removed from the world after lethal damage")
	}
}
