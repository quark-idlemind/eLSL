package simulator_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// agentSim wires a single script into a world that also holds one agent, and
// runs the script's state_entry.  Returns the source buffer and the agent.
func agentSim(t *testing.T, src string, agent *simulator.Agent) (*bytes.Buffer, *simulator.Sim) {
	t.Helper()
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	if agent != nil {
		world.AddAgent(agent)
	}
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.World = world
	prim.Base().Scripts = []*simulator.Sim{sim}
	return &buf, sim
}

// -- key resolver / agent reads ----------------------------------------------

func TestAgentResolverReads(t *testing.T) {
	agent := simulator.NewAgent("aaaa1111-0000-0000-0000-000000000001", "Bob Resident", simulator.Vector{1, 2, 3})
	agent.Display = "Bob"
	agent.Username = "bob.resident"
	agent.Size = simulator.Vector{0.5, 0.7, 1.9}

	src := `default { state_entry() {
		key a = "aaaa1111-0000-0000-0000-000000000001";
		llOwnerSay(llKey2Name(a));
		llOwnerSay(llGetDisplayName(a));
		llOwnerSay(llGetUsername(a));
		llOwnerSay((string)llGetAgentSize(a));
		llOwnerSay((string)llGetOwnerKey(a));
	} }`
	buf, sim := agentSim(t, src, agent)
	sim.Drain("default")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	want := []string{
		"Bob Resident",
		"Bob",
		"bob.resident",
		"<0.50000, 0.70000, 1.90000>",
		"aaaa1111-0000-0000-0000-000000000001", // an avatar owns itself
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines %q, want %d", len(lines), lines, len(want))
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}
}

func TestAgentSizeUnknown(t *testing.T) {
	// A non-agent key yields ZERO_VECTOR.
	src := `default { state_entry() {
		llOwnerSay((string)llGetAgentSize("99998888-0000-0000-0000-000000000000"));
	} }`
	buf, sim := agentSim(t, src, nil)
	sim.Drain("default")
	if got := strings.TrimSpace(buf.String()); got != "<0.00000, 0.00000, 0.00000>" {
		t.Errorf("llGetAgentSize(unknown) = %q, want ZERO_VECTOR", got)
	}
}

func TestGetObjectDetailsAgent(t *testing.T) {
	agent := simulator.NewAgent("aaaa2222-0000-0000-0000-000000000002", "Ann", simulator.Vector{10, 20, 30})
	agent.Velocity = simulator.Vector{1, 0, 0}

	src := `default { state_entry() {
		key a = "aaaa2222-0000-0000-0000-000000000002";
		list d = llGetObjectDetails(a, [OBJECT_NAME, OBJECT_POS, OBJECT_VELOCITY, OBJECT_OWNER, OBJECT_CREATOR]);
		llOwnerSay(llList2String(d,0) + "|" + (string)llList2Vector(d,1) + "|" +
			(string)llList2Vector(d,2) + "|" + llList2String(d,3) + "|" + llList2String(d,4));
	} }`
	buf, sim := agentSim(t, src, agent)
	sim.Drain("default")

	got := strings.TrimSpace(buf.String())
	want := "Ann|<10.00000, 20.00000, 30.00000>|<1.00000, 0.00000, 0.00000>|" +
		"aaaa2222-0000-0000-0000-000000000002|" + simulator.NullKey
	if got != want {
		t.Errorf("agent object details:\n got %q\nwant %q", got, want)
	}
}

func TestGetOwnerKeyPrim(t *testing.T) {
	// For a prim, llGetOwnerKey returns the prim's owner.
	prim := simulator.DefaultObject()
	prim.Base().Owner = "0wner000-0000-0000-0000-000000000001"
	world := simulator.NewWorld(prim.Base().Object)
	src := `default { state_entry() {
		llOwnerSay((string)llGetOwnerKey(llGetKey()));
	} }`
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.World = world
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	if got := strings.TrimSpace(buf.String()); got != "0wner000-0000-0000-0000-000000000001" {
		t.Errorf("llGetOwnerKey(prim) = %q, want the prim owner", got)
	}
}

// -- attachment (llAttachToAvatar / llDetachFromAvatar, gated by Category D) --

func TestAttachDetachWithPermission(t *testing.T) {
	// Owner-granted PERMISSION_ATTACH lets the script attach to and detach from
	// the avatar; llGetAttached reflects the relation.
	agent := simulator.NewAgent("aaaa3333-0000-0000-0000-000000000003", "Cy", simulator.Vector{0, 0, 0})
	prim := simulator.DefaultObject()
	prim.Base().Owner = agent.UUID // the owner is the agent we request from
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(agent)

	src := `default {
		state_entry() {
			llRequestPermissions(llGetOwner(), PERMISSION_ATTACH);
		}
		run_time_permissions(integer p) {
			llAttachToAvatar(ATTACH_HEAD);
			llOwnerSay("attached:" + (string)llGetAttached());
			llDetachFromAvatar();
			llOwnerSay("after:" + (string)llGetAttached());
		}
	}`
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.World = world
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")

	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "attached:2") { // ATTACH_HEAD == 2
		t.Errorf("expected attached:2, got %q", got)
	}
	if !strings.Contains(got, "after:0") {
		t.Errorf("expected after:0 (detached), got %q", got)
	}
	if a, _ := prim.Base().Object.Attachment(); a != nil {
		t.Error("object should be detached after llDetachFromAvatar")
	}
}

func TestAttachWithoutPermission(t *testing.T) {
	// Without PERMISSION_ATTACH the attach is a no-op.
	agent := simulator.NewAgent("aaaa4444-0000-0000-0000-000000000004", "Di", simulator.Vector{0, 0, 0})
	prim := simulator.DefaultObject()
	prim.Base().Owner = agent.UUID
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(agent)

	src := `default { state_entry() {
		llAttachToAvatar(ATTACH_HEAD);
		llOwnerSay("attached:" + (string)llGetAttached());
	} }`
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.World = world
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")

	if got := strings.TrimSpace(buf.String()); got != "attached:0" {
		t.Errorf("attach without permission should be a no-op, got %q", got)
	}
}
