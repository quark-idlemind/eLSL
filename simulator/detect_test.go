package simulator_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

// simWithHandler compiles src, attaches a sim to a default prim, runs
// state_entry, and returns the sim and its output buffer ready for event
// injection.
func simWithHandler(t *testing.T, src string) (*simulator.Sim, *bytes.Buffer) {
	t.Helper()
	p := script.New(nil)
	result := p.Parse(os.Stdout, "test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	sim.Prim.Scripts = []*simulator.Sim{sim}
	sim.Drain("default") // run state_entry
	return sim, &buf
}

// -- Category G: detected-event context --------------------------------------

func TestDetectedContext(t *testing.T) {
	src := `default {
		touch_start(integer n) {
			llOwnerSay((string)n + "|" + llDetectedKey(0) + "|" +
				llDetectedName(0) + "|" + (string)llDetectedType(0) + "|" +
				(string)llDetectedLinkNumber(0) + "|" +
				(string)llDetectedTouchFace(0) + "|" + (string)llDetectedTouchST(0));
		}
	}`
	sim, buf := simWithHandler(t, src)

	rec := simulator.NewTouchDetect()
	rec.Key = "11112222-0000-0000-0000-000000000009"
	rec.Name = "Toucher"
	rec.Type = simulator.DetectAgent
	rec.LinkNumber = 2
	rec.TouchFace = 3
	rec.TouchST = simulator.Vector{0.25, 0.75, 0}

	sim.EnqueueEventDetected("touch_start", []simulator.DetectedRecord{rec}, simulator.IntVal(1))
	sim.DrainPending()

	got := strings.TrimSpace(buf.String())
	want := "1|11112222-0000-0000-0000-000000000009|Toucher|1|2|3|<0.25000, 0.75000, 0.00000>"
	if got != want {
		t.Errorf("detected context:\n got %q\nwant %q", got, want)
	}
}

// Out-of-range indices and a missing detection context return per-function
// defaults rather than panicking.
func TestDetectedDefaults(t *testing.T) {
	src := `default {
		touch_start(integer n) {
			// index 5 is out of range for a single-toucher event.
			llOwnerSay(llDetectedKey(5) + "|" + (string)llDetectedTouchFace(5) + "|" +
				(string)llDetectedTouchST(5) + "|" + (string)llDetectedPos(5));
		}
	}`
	sim, buf := simWithHandler(t, src)
	sim.EnqueueEventDetected("touch_start", []simulator.DetectedRecord{simulator.NewTouchDetect()}, simulator.IntVal(1))
	sim.DrainPending()

	got := strings.TrimSpace(buf.String())
	// NULL_KEY | TOUCH_INVALID_FACE | TOUCH_INVALID_TEXCOORD | ZERO_VECTOR
	want := simulator.NullKey + "|-1|<-1.00000, -1.00000, 0.00000>|<0.00000, 0.00000, 0.00000>"
	if got != want {
		t.Errorf("detected defaults:\n got %q\nwant %q", got, want)
	}
}

// -- Category D: permission system -------------------------------------------

func TestRequestPermissionsAutoGrant(t *testing.T) {
	// Requesting from the owner auto-grants and fires run_time_permissions.
	src := `default {
		state_entry() {
			llRequestPermissions(llGetOwner(), PERMISSION_TAKE_CONTROLS | PERMISSION_DEBIT);
		}
		run_time_permissions(integer perm) {
			llOwnerSay("granted=" + (string)perm +
				" have=" + (string)llGetPermissions() +
				" key=" + (string)(llGetPermissionsKey() == llGetOwner()));
		}
	}`
	_, buf := simWithHandler(t, src)
	got := strings.TrimSpace(buf.String())
	// PERMISSION_TAKE_CONTROLS(4) | PERMISSION_DEBIT(2) == 6
	want := "granted=6 have=6 key=1"
	if got != want {
		t.Errorf("auto-grant: got %q, want %q", got, want)
	}
}

func TestRequestPermissionsNonOwnerDenied(t *testing.T) {
	// Requesting from a non-owner is denied: run_time_permissions(0) and the
	// held key stays NULL_KEY.
	src := `default {
		state_entry() {
			llRequestPermissions("99998888-0000-0000-0000-000000000000", PERMISSION_DEBIT);
		}
		run_time_permissions(integer perm) {
			llOwnerSay("granted=" + (string)perm +
				" key=" + (string)(llGetPermissionsKey() == NULL_KEY));
		}
	}`
	_, buf := simWithHandler(t, src)
	got := strings.TrimSpace(buf.String())
	want := "granted=0 key=1"
	if got != want {
		t.Errorf("non-owner deny: got %q, want %q", got, want)
	}
}
