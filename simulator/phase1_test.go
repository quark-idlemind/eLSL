package simulator_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// -- G1 Script memory model --------------------------------------------------

func TestMemoryModel(t *testing.T) {
	src := `default { state_entry() {
		llOwnerSay((string)llGetMemoryLimit());
		llOwnerSay((string)llGetUsedMemory());
		llOwnerSay((string)llGetFreeMemory());
		llOwnerSay((string)llSetMemoryLimit(32768)); // lower -> TRUE
		llOwnerSay((string)llGetMemoryLimit());
		llOwnerSay((string)llSetMemoryLimit(65536)); // raise -> TRUE
	} }`
	got := runScript(t, src)
	want := strings.Join([]string{"65536", "4096", "61440", "1", "32768", "1"}, "\n")
	if got != want {
		t.Errorf("memory model:\n got %q\nwant %q", got, want)
	}
}

// -- G2 Region / simulator metadata ------------------------------------------

func TestRegionMetadata(t *testing.T) {
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	world.SetRegion(simulator.RegionInfo{
		Name: "TestRegion", Corner: simulator.Vector{1000, 2000, 0}, Flags: 5,
		FPS: 30, TimeDilation: 0.9, Hostname: "sim1.example.com",
	})
	world.AddAgent(simulator.NewAgent("a1", "Ann", simulator.Vector{}))
	world.AddAgent(simulator.NewAgent("a2", "Bob", simulator.Vector{}))

	src := `default { state_entry() {
		llOwnerSay(llGetRegionName());
		llOwnerSay((string)llGetRegionCorner());
		llOwnerSay((string)llGetRegionFlags());
		llOwnerSay((string)llGetRegionFPS());
		llOwnerSay((string)llGetRegionTimeDilation());
		llOwnerSay(llGetSimulatorHostname());
		llOwnerSay((string)llGetRegionAgentCount());
		if (llGetGMTclock() >= 0.0 && llGetGMTclock() < 86400.0) llOwnerSay("clock_ok");
	} }`
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.World = world
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")

	got := strings.TrimSpace(buf.String())
	want := strings.Join([]string{
		"TestRegion",
		"<1000.00000, 2000.00000, 0.00000>",
		"5",
		"30.000000",
		"0.900000",
		"sim1.example.com",
		"2",
		"clock_ok",
	}, "\n")
	if got != want {
		t.Errorf("region metadata:\n got %q\nwant %q", got, want)
	}
}

func TestRegionDefaultsNoWorld(t *testing.T) {
	// With no world attached the defaults are returned (no panic).
	src := `default { state_entry() {
		llOwnerSay(llGetRegionName() + "|" + (string)llGetRegionAgentCount());
	} }`
	if got := runScript(t, src); got != "Simulator|0" {
		t.Errorf("region defaults: got %q, want %q", got, "Simulator|0")
	}
}

// -- G3 Render material / texture animation / media --------------------------

func TestRenderMaterialAndTextureRot(t *testing.T) {
	src := `default { state_entry() {
		llRotateTexture(1.5, ALL_SIDES);
		llOwnerSay((string)llGetTextureRot(0));
		llSetRenderMaterial("5748decc-f629-461c-9a36-a35a221fe21f", ALL_SIDES);
		llOwnerSay(llGetRenderMaterial(0));
		llOwnerSay((string)llIsLinkGLTFMaterial(LINK_THIS, 0));
		llOwnerSay((string)llSetPrimMediaParams(0, []));
		llOwnerSay((string)llGetListLength(llGetPrimMediaParams(0, [])));
		llSetTextureAnim(0, ALL_SIDES, 0, 0, 0.0, 0.0, 1.0); // store-or-log no-op
		llOwnerSay("done");
	} }`
	got := runScript(t, src)
	want := strings.Join([]string{"1.500000", "5748decc-f629-461c-9a36-a35a221fe21f", "0", "0", "0", "done"}, "\n")
	if got != want {
		t.Errorf("render material / media:\n got %q\nwant %q", got, want)
	}
	if strings.Contains(got, "unimplemented") {
		t.Errorf("unexpected unimplemented warning: %q", got)
	}
}

// -- G4 Sound & particles (no-ops) -------------------------------------------

func TestSoundParticlesNoop(t *testing.T) {
	src := `default { state_entry() {
		llPlaySound("snd", 1.0);
		llLoopSound("snd", 1.0);
		llTriggerSound("snd", 1.0);
		llStopSound();
		llPreloadSound("snd");
		llParticleSystem([]);
		llLinkParticleSystem(LINK_THIS, []);
		llMakeFountain(10, 1.0, 1.0, 1.0, 1.0, 0, "tex", <0,0,0>, 1.0);
		llSetSoundRadius(5.0);
		llOwnerSay("done");
	} }`
	got := runScript(t, src)
	if got != "done" {
		t.Errorf("sound/particle no-ops: got %q, want %q", got, "done")
	}
}

// -- G5 Status flags & data-only physics setters -----------------------------

func TestStatusAndPhysicsData(t *testing.T) {
	src := `default { state_entry() {
		llSetStatus(STATUS_PHANTOM, TRUE);
		llOwnerSay((string)llGetStatus(STATUS_PHANTOM));   // 1
		llOwnerSay((string)llGetStatus(STATUS_PHYSICS));   // 0
		llSetStatus(STATUS_PHANTOM, FALSE);
		llOwnerSay((string)llGetStatus(STATUS_PHANTOM));   // 0
		llSetForce(<1,2,3>, FALSE);
		llOwnerSay((string)llGetForce());
		llSetTorque(<4,5,6>, FALSE);
		llOwnerSay((string)llGetTorque());
		llSetBuoyancy(0.5);
		llSetVehicleType(0);
		llOwnerSay("done");
	} }`
	got := runScript(t, src)
	want := strings.Join([]string{
		"1", "0", "0",
		"<1.00000, 2.00000, 3.00000>",
		"<4.00000, 5.00000, 6.00000>",
		"done",
	}, "\n")
	if got != want {
		t.Errorf("status / physics data:\n got %q\nwant %q", got, want)
	}
}
