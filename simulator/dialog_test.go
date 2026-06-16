package simulator_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// dialogSim builds a world holding one agent and a prim running src, runs
// state_entry (which opens the dialog and registers the listen), and returns
// the sim, the agent, and the output buffer.
func dialogSim(t *testing.T, src string) (*simulator.Sim, *simulator.Agent, *bytes.Buffer) {
	t.Helper()
	agent := simulator.NewAgent("bbbb1111-0000-0000-0000-000000000001", "Eve", simulator.Vector{0, 0, 0})
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(agent)
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	sim.World = world
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	return sim, agent, &buf
}

func TestDialogReply(t *testing.T) {
	src := `default {
		state_entry() {
			llListen(7, "", "", "");
			llDialog("bbbb1111-0000-0000-0000-000000000001", "Pick one", ["Yes", "No"], 7);
		}
		listen(integer ch, string nm, key id, string msg) {
			llOwnerSay("clicked:" + msg + " from:" + nm + " ch:" + (string)ch);
		}
	}`
	sim, agent, buf := dialogSim(t, src)

	if !sim.World.ReplyDialog(agent.UUID, "Yes") {
		t.Fatal("ReplyDialog should succeed for a valid button")
	}
	sim.DrainPending()

	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "clicked:Yes from:Eve ch:7") {
		t.Errorf("dialog reply: got %q", got)
	}
}

func TestDialogInvalidButton(t *testing.T) {
	src := `default {
		state_entry() {
			llListen(7, "", "", "");
			llDialog("bbbb1111-0000-0000-0000-000000000001", "Pick", ["Yes", "No"], 7);
		}
		listen(integer ch, string nm, key id, string msg) { llOwnerSay("clicked:" + msg); }
	}`
	sim, agent, buf := dialogSim(t, src)

	if sim.World.ReplyDialog(agent.UUID, "Maybe") {
		t.Error("ReplyDialog should reject a non-button response")
	}
	sim.DrainPending()
	if strings.Contains(buf.String(), "clicked:") {
		t.Errorf("no listen should fire for an invalid button, got %q", buf.String())
	}
}

func TestTextBoxReply(t *testing.T) {
	src := `default {
		state_entry() {
			llListen(8, "", "", "");
			llTextBox("bbbb1111-0000-0000-0000-000000000001", "Your name?", 8);
		}
		listen(integer ch, string nm, key id, string msg) { llOwnerSay("typed:" + msg); }
	}`
	sim, agent, buf := dialogSim(t, src)

	// A text box accepts any (multi-word) string.
	if !sim.World.ReplyDialog(agent.UUID, "Hello World") {
		t.Fatal("text box reply should be accepted")
	}
	sim.DrainPending()
	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "typed:Hello World") {
		t.Errorf("textbox reply: got %q", got)
	}
}

func TestReplyNoDialog(t *testing.T) {
	// Replying when nothing is pending returns false.
	w := simulator.NewWorld()
	w.AddAgent(simulator.NewAgent("bbbb2222-0000-0000-0000-000000000002", "Zoe", simulator.Vector{0, 0, 0}))
	if w.ReplyDialog("bbbb2222-0000-0000-0000-000000000002", "x") {
		t.Error("ReplyDialog should return false with no pending dialog")
	}
}
