package simulator_test

import (
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// -- G10 Timer scheduler -----------------------------------------------------

func TestTimerScheduler(t *testing.T) {
	src := `integer n;
	default {
		state_entry() { llSetTimerEvent(5.0); }
		timer() {
			n++;
			llOwnerSay("tick" + (string)n);
			if (n >= 2) llSetTimerEvent(0.0); // stop after two
		}
	}`
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	sim, buf := p2sim(t, src, prim, world)

	world.AdvanceTime(5.0)
	sim.DrainPending() // tick1
	world.AdvanceTime(5.0)
	sim.DrainPending() // tick2 -> timer stopped
	world.AdvanceTime(5.0)
	sim.DrainPending() // no tick3

	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "tick1") || !strings.Contains(got, "tick2") {
		t.Errorf("expected tick1 and tick2, got %q", got)
	}
	if strings.Contains(got, "tick3") {
		t.Errorf("timer should have stopped before tick3, got %q", got)
	}
}

// -- G11 Notecard reading ----------------------------------------------------

func TestNotecardReading(t *testing.T) {
	src := `key qCount; key qLine;
	default {
		state_entry() {
			llOwnerSay("sync:" + llGetNotecardLineSync("nc", 1));
			qCount = llGetNumberOfNotecardLines("nc");
			qLine = llGetNotecardLine("nc", 0);
		}
		dataserver(key id, string data) {
			if (id == qCount) llOwnerSay("count:" + data);
			if (id == qLine)  llOwnerSay("line0:" + data);
		}
	}`
	prim := simulator.DefaultObject()
	prim.Base().Inventory = []simulator.InventoryItem{
		{Name: "nc", Type: simulator.InventoryNotecard, Data: "line0\nline1\nline2"},
	}
	world := simulator.NewWorld(prim.Base().Object)
	sim, buf := p2sim(t, src, prim, world)
	sim.DrainPending() // process the dataserver events

	got := strings.TrimSpace(buf.String())
	for _, want := range []string{"sync:line1", "count:3", "line0:line0"} {
		if !strings.Contains(got, want) {
			t.Errorf("notecard: missing %q in %q", want, got)
		}
	}
}

// -- G12 Sit system ----------------------------------------------------------

func TestSitSystem(t *testing.T) {
	const av = "eeee1111-0000-0000-0000-000000000001"
	src := `default { state_entry() {
		llSitTarget(<0,0,0.5>, ZERO_ROTATION);
		llOwnerSay("sat:" + (string)llSitOnLink("` + av + `", LINK_THIS));
		llOwnerSay("who:" + (string)(llAvatarOnSitTarget() == "` + av + `"));
		llUnSit("` + av + `");
		llOwnerSay("after:" + (string)(llAvatarOnSitTarget() == NULL_KEY));
	} }`
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(simulator.NewAgent(av, "Sitter", simulator.Vector{}))
	_, buf := p2sim(t, src, prim, world)
	got := strings.TrimSpace(buf.String())
	for _, want := range []string{"sat:1", "who:1", "after:1"} {
		if !strings.Contains(got, want) {
			t.Errorf("sit: missing %q in %q", want, got)
		}
	}
}

func TestSitOnLinkNoAgent(t *testing.T) {
	// Sitting an unknown avatar fails (returns 0).
	src := `default { state_entry() {
		llOwnerSay("r:" + (string)llSitOnLink("99998888-0000-0000-0000-000000000000", LINK_THIS));
	} }`
	prim := simulator.DefaultObject()
	_, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	if got := strings.TrimSpace(buf.String()); got != "r:0" {
		t.Errorf("sit unknown avatar: got %q, want r:0", got)
	}
}

// -- G13 Sensors -------------------------------------------------------------

func TestSensorDetectsAgent(t *testing.T) {
	src := `default {
		state_entry() { llSensor("", NULL_KEY, AGENT, 10.0, PI); }
		sensor(integer n) { llOwnerSay("sensed:" + (string)n + ":" + llDetectedName(0)); }
		no_sensor() { llOwnerSay("none"); }
	}`
	prim := simulator.DefaultObject() // root at <0,0,0>
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(simulator.NewAgent("ssss1111-0000-0000-0000-000000000001", "Nearby", simulator.Vector{1, 1, 1}))
	sim, buf := p2sim(t, src, prim, world)
	sim.DrainPending() // llSensor queued the sensor event
	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "sensed:1:Nearby") {
		t.Errorf("sensor should detect the nearby agent, got %q", got)
	}
}

func TestSensorNoMatch(t *testing.T) {
	// An agent out of range yields no_sensor.
	src := `default {
		state_entry() { llSensor("", NULL_KEY, AGENT, 5.0, PI); }
		sensor(integer n) { llOwnerSay("sensed"); }
		no_sensor() { llOwnerSay("none"); }
	}`
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(simulator.NewAgent("ssss2222-0000-0000-0000-000000000002", "Far", simulator.Vector{100, 100, 100}))
	sim, buf := p2sim(t, src, prim, world)
	sim.DrainPending()
	if got := strings.TrimSpace(buf.String()); got != "none" {
		t.Errorf("out-of-range sensor should fire no_sensor, got %q", got)
	}
}

func TestSensorRepeat(t *testing.T) {
	src := `integer n;
	default {
		state_entry() { llSensorRepeat("", NULL_KEY, AGENT, 10.0, PI, 3.0); }
		sensor(integer c) { n++; llOwnerSay("rep" + (string)n); if (n >= 2) llSensorRemove(); }
	}`
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(simulator.NewAgent("ssss3333-0000-0000-0000-000000000003", "Rep", simulator.Vector{1, 0, 0}))
	sim, buf := p2sim(t, src, prim, world)

	world.AdvanceTime(3.0)
	sim.DrainPending() // rep1
	world.AdvanceTime(3.0)
	sim.DrainPending() // rep2 -> removed
	world.AdvanceTime(3.0)
	sim.DrainPending() // no rep3

	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "rep1") || !strings.Contains(got, "rep2") {
		t.Errorf("expected rep1 and rep2, got %q", got)
	}
	if strings.Contains(got, "rep3") {
		t.Errorf("sensor repeat should have stopped, got %q", got)
	}
}
