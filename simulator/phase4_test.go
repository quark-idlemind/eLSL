package simulator_test

import (
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// -- G14 Environment ---------------------------------------------------------

func TestEnvironment(t *testing.T) {
	src := `default { state_entry() {
		llOwnerSay("sun:" + (string)llGetSunDirection());
		llOwnerSay("water:" + (string)llWater(ZERO_VECTOR));
		llOwnerSay("ground:" + (string)llGround(ZERO_VECTOR));
		llOwnerSay("normal:" + (string)llGroundNormal(ZERO_VECTOR));
		llOwnerSay("day:" + (string)llGetDayLength());
		llOwnerSay("edge:" + (string)llEdgeOfWorld(ZERO_VECTOR, <1,0,0>));
		llOwnerSay("maxprims:" + llGetEnv("region_max_prims"));
	} }`
	prim := simulator.DefaultObject()
	_, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	got := strings.TrimSpace(buf.String())
	for _, want := range []string{
		"sun:<0.00000, 0.00000, 1.00000>",
		"water:20.000000",
		"ground:21.000000",
		"normal:<0.00000, 0.00000, 1.00000>",
		"day:14400",
		"edge:1",
		"maxprims:15000",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("environment: missing %q in %q", want, got)
		}
	}
}

// -- G15 Parcel --------------------------------------------------------------

func TestParcel(t *testing.T) {
	prim := simulator.DefaultObject()
	prim.Base().Owner = "0wner000-0000-0000-0000-00000000000a"
	world := simulator.NewWorld(prim.Base().Object)
	world.SetParcel(simulator.Parcel{
		Name: "Test Parcel", Owner: "0wner000-0000-0000-0000-00000000000a",
		Group: simulator.NullKey, Area: 1024, MaxPrims: 234,
	})
	src := `default { state_entry() {
		list d = llGetParcelDetails(ZERO_VECTOR, [PARCEL_DETAILS_NAME, PARCEL_DETAILS_AREA]);
		llOwnerSay("name:" + llList2String(d, 0));
		llOwnerSay("area:" + (string)llList2Integer(d, 1));
		llOwnerSay("max:" + (string)llGetParcelMaxPrims(ZERO_VECTOR, FALSE));
		llOwnerSay("owner:" + (string)(llGetLandOwnerAt(ZERO_VECTOR) == "0wner000-0000-0000-0000-00000000000a"));
		llOwnerSay("over:" + (string)llOverMyLand(llGetKey()));
		llSetParcelMusicURL("http://music");
		llOwnerSay("music:" + llGetParcelMusicURL());
	} }`
	_, buf := p2sim(t, src, prim, world)
	got := strings.TrimSpace(buf.String())
	for _, want := range []string{
		"name:Test Parcel", "area:1024", "max:234", "owner:1", "over:1", "music:http://music",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("parcel: missing %q in %q", want, got)
		}
	}
}

func TestLandBanList(t *testing.T) {
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	src := `default { state_entry() {
		llAddToLandBanList("aaaa1111-0000-0000-0000-000000000001", 0.0);
		llAddToLandBanList("bbbb2222-0000-0000-0000-000000000002", 0.0);
	} }`
	p2sim(t, src, prim, world)
	if n := len(world.Parcel().BanList); n != 2 {
		t.Errorf("ban list should have 2 entries, got %d", n)
	}
}

func TestSetRegionPos(t *testing.T) {
	src := `default { state_entry() {
		llOwnerSay("in:" + (string)llSetRegionPos(<100,100,30>));
		llOwnerSay("out:" + (string)llSetRegionPos(<300,100,30>));
		llOwnerSay("pos:" + (string)llGetPos());
	} }`
	prim := simulator.DefaultObject()
	_, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "in:1") || !strings.Contains(got, "out:0") {
		t.Errorf("setRegionPos bounds: got %q", got)
	}
	if !strings.Contains(got, "pos:<100.00000, 100.00000, 30.00000>") {
		t.Errorf("setRegionPos should have moved to <100,100,30>, got %q", got)
	}
}

// -- G16 Animation (avatar) --------------------------------------------------

func TestAnimations(t *testing.T) {
	// Owner-granted PERMISSION_TRIGGER_ANIMATION lets the script animate the avatar.
	agent := simulator.NewAgent("aaaa3333-0000-0000-0000-000000000003", "Dancer", simulator.Vector{})
	prim := simulator.DefaultObject()
	prim.Base().Owner = agent.UUID
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(agent)
	src := `key av = "aaaa3333-0000-0000-0000-000000000003";
	default {
		state_entry() { llRequestPermissions(llGetOwner(), PERMISSION_TRIGGER_ANIMATION); }
		run_time_permissions(integer p) {
			llStartAnimation("dance");
			llStartAnimation("wave");
			llOwnerSay("n:" + (string)llGetListLength(llGetAnimationList(av)));
			llStopAnimation("dance");
			llOwnerSay("after:" + (string)llGetListLength(llGetAnimationList(av)));
		}
	}`
	_, buf := p2sim(t, src, prim, world)
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "n:2") || !strings.Contains(got, "after:1") {
		t.Errorf("animations: got %q (want n:2, after:1)", got)
	}
}

// -- G17 Social / teleport ---------------------------------------------------

func TestSameGroup(t *testing.T) {
	const grp = "9999aaaa-0000-0000-0000-000000000001"
	prim := simulator.DefaultObject()
	prim.Base().Group = grp
	agent := simulator.NewAgent("cccc4444-0000-0000-0000-000000000004", "Member", simulator.Vector{})
	agent.Group = grp
	stranger := simulator.NewAgent("dddd5555-0000-0000-0000-000000000005", "Stranger", simulator.Vector{})
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(agent)
	world.AddAgent(stranger)
	src := `default { state_entry() {
		llOwnerSay("same:" + (string)llSameGroup("cccc4444-0000-0000-0000-000000000004"));
		llOwnerSay("diff:" + (string)llSameGroup("dddd5555-0000-0000-0000-000000000005"));
	} }`
	_, buf := p2sim(t, src, prim, world)
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "same:1") || !strings.Contains(got, "diff:0") {
		t.Errorf("sameGroup: got %q (want same:1, diff:0)", got)
	}
}

func TestTeleportAgent(t *testing.T) {
	agent := simulator.NewAgent("eeee6666-0000-0000-0000-000000000006", "Traveler", simulator.Vector{1, 1, 1})
	prim := simulator.DefaultObject()
	prim.Base().Owner = agent.UUID
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(agent)
	src := `default {
		state_entry() { llRequestPermissions(llGetOwner(), PERMISSION_TELEPORT); }
		run_time_permissions(integer p) {
			llTeleportAgent("eeee6666-0000-0000-0000-000000000006", "", <128,64,25>, ZERO_VECTOR);
			llOwnerSay("done");
		}
	}`
	p2sim(t, src, prim, world)
	if got := agent.Pos; got != (simulator.Vector{128, 64, 25}) {
		t.Errorf("teleport should move the agent to <128,64,25>, got %v", got)
	}
}
