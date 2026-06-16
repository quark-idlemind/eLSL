package simulator_test

import (
	"bytes"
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
