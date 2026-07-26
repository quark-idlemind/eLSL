package simulator_test

import (
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// -- G22 Experience key-value store ------------------------------------------

func TestExperienceKeyValue(t *testing.T) {
	src := `key qc; key qr; key qd; key qcount;
	default {
		state_entry() {
			qc = llCreateKeyValue("color", "blue");
		}
		dataserver(key id, string data) {
			if (id == qc) {
				llOwnerSay("create:" + data);
				qr = llReadKeyValue("color");
			} else if (id == qr) {
				llOwnerSay("read:" + data);
				qd = llDeleteKeyValue("color");
			} else if (id == qd) {
				llOwnerSay("delete:" + data);
				qcount = llReadKeyValue("color"); // now gone
			} else if (id == qcount) {
				llOwnerSay("gone:" + data);
			}
		}
	}`
	prim := simulator.DefaultObject()
	sim, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	// The dataserver handlers chain follow-up requests; drain until quiescent.
	for i := 0; i < 6; i++ {
		sim.DrainPending()
	}
	got := strings.TrimSpace(buf.String())
	for _, want := range []string{
		"create:1",
		"read:1\nblue",
		"delete:1",
		"gone:0\n14", // XP_ERROR_KEY_NOT_FOUND
	} {
		if !strings.Contains(got, want) {
			t.Errorf("experience KV: missing %q in %q", want, got)
		}
	}
}

func TestExperienceCreateDuplicate(t *testing.T) {
	src := `key q1; key q2;
	default {
		state_entry() { q1 = llCreateKeyValue("k", "v"); }
		dataserver(key id, string data) {
			if (id == q1) { q2 = llCreateKeyValue("k", "again"); }
			else if (id == q2) { llOwnerSay("dup:" + data); }
		}
	}`
	prim := simulator.DefaultObject()
	sim, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	sim.DrainPending()
	sim.DrainPending()
	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "dup:0\n13") { // STORAGE_EXCEPTION
		t.Errorf("duplicate create should fail with 0\\n13, got %q", got)
	}
}

// -- G22 Experience permissions & details ------------------------------------

func TestExperiencePermissions(t *testing.T) {
	const av = "abcd1234-0000-0000-0000-000000000001"
	src := `default {
		state_entry() {
			llOwnerSay("before:" + (string)llAgentInExperience("` + av + `"));
			llRequestExperiencePermissions("` + av + `", "");
		}
		experience_permissions(key agent) {
			llOwnerSay("granted:" + (string)llAgentInExperience(agent));
		}
	}`
	prim := simulator.DefaultObject()
	world := simulator.NewWorld(prim.Base().Object)
	world.AddAgent(simulator.NewAgent(av, "Player", simulator.Vector{}))
	sim, buf := p2sim(t, src, prim, world)
	sim.DrainPending() // process the experience_permissions event
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "before:0") || !strings.Contains(got, "granted:1") {
		t.Errorf("experience permissions: got %q (want before:0, granted:1)", got)
	}
}

func TestExperienceDetails(t *testing.T) {
	src := `default { state_entry() {
		list d = llGetExperienceDetails(NULL_KEY);
		llOwnerSay("name:" + llList2String(d, 0));
		llOwnerSay("err:" + llGetExperienceErrorMessage(XP_ERROR_KEY_NOT_FOUND));
	} }`
	prim := simulator.DefaultObject()
	_, buf := p2sim(t, src, prim, simulator.NewWorld(prim.Base().Object))
	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "name:elslsim Experience") {
		t.Errorf("experience details name: got %q", got)
	}
	if !strings.Contains(got, "err:key doesn't exist") {
		t.Errorf("experience error message: got %q", got)
	}
}
