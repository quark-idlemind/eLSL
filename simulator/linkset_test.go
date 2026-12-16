package simulator_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

const linkOwner = "11110000-0000-0000-0000-000000000001"

// primNames lists an object's prim names, for test diagnostics.
func primNames(obj *simulator.Object) []string {
	names := make([]string, len(obj.Prims))
	for i, p := range obj.Prims {
		names[i] = p.Base().Name
	}
	return names
}

// multiPrim builds an object of len(names) boxes (root first) owned by owner.
func multiPrim(owner string, names ...string) *simulator.Object {
	obj := &simulator.Object{}
	prims := make([]simulator.Prim, len(names))
	for i, n := range names {
		prims[i] = &simulator.Box{PrimBase: &simulator.PrimBase{
			UUID:    simulator.NewUUID(),
			Owner:   owner,
			Creator: owner,
			Object:  obj,
			Name:    n,
			Type:    simulator.PrimTypeBox,
			Size:    simulator.Vector{0.5, 0.5, 0.5},
			Rot:     simulator.Rotation{0, 0, 0, 1},
			Group:   simulator.NullKey,
		}}
	}
	obj.Prims = prims
	return obj
}

// linkScriptInRoot attaches src to obj's root prim, wires it into world, and
// returns the sim and its output buffer.
func linkScriptInRoot(t *testing.T, world *simulator.World, obj *simulator.Object, src string) (*simulator.Sim, *bytes.Buffer) {
	t.Helper()
	root := obj.Prims[0]
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), root, &buf)
	sim.World = world
	root.Base().Scripts = []*simulator.Sim{sim}
	return sim, &buf
}

// -- llBreakAllLinks ----------------------------------------------------------

func TestBreakAllLinks(t *testing.T) {
	obj := multiPrim(linkOwner, "Root", "ChildA", "ChildB")
	world := simulator.NewWorld(obj)
	src := `default {
		state_entry() { llRequestPermissions(llGetOwner(), PERMISSION_CHANGE_LINKS); }
		run_time_permissions(integer p) {
			llOwnerSay("before:" + (string)llGetNumberOfPrims());
			llBreakAllLinks();
			llOwnerSay("after:" + (string)llGetNumberOfPrims());
		}
		changed(integer c) { if (c & CHANGED_LINK) llOwnerSay("changed_link"); }
	}`
	sim, buf := linkScriptInRoot(t, world, obj, src)
	sim.Drain("default")

	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, "before:3") {
		t.Errorf("expected before:3, got %q", got)
	}
	if !strings.Contains(got, "after:1") {
		t.Errorf("expected after:1 (root alone), got %q", got)
	}
	if !strings.Contains(got, "changed_link") {
		t.Errorf("expected changed(CHANGED_LINK), got %q", got)
	}
	// Root keeps its object; the two children each become a new object: 3 total.
	if n := len(world.Objects()); n != 3 {
		t.Errorf("world object count = %d, want 3 after break-all", n)
	}
}

// -- llBreakLink --------------------------------------------------------------

func TestBreakLink(t *testing.T) {
	obj := multiPrim(linkOwner, "Root", "ChildA", "ChildB")
	world := simulator.NewWorld(obj)
	src := `default {
		state_entry() { llRequestPermissions(llGetOwner(), PERMISSION_CHANGE_LINKS); }
		run_time_permissions(integer p) {
			llBreakLink(2); // delink ChildA
			llOwnerSay("prims:" + (string)llGetNumberOfPrims());
		}
	}`
	sim, buf := linkScriptInRoot(t, world, obj, src)
	sim.Drain("default")

	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "prims:2") {
		t.Errorf("expected prims:2 after breaking one link, got %q", got)
	}
	if n := len(world.Objects()); n != 2 {
		t.Errorf("world object count = %d, want 2 (linkset + broken prim)", n)
	}
}

func TestBreakLinkNoPermission(t *testing.T) {
	obj := multiPrim(linkOwner, "Root", "ChildA")
	world := simulator.NewWorld(obj)
	src := `default { state_entry() {
		llBreakAllLinks(); // no PERMISSION_CHANGE_LINKS -> no-op
		llOwnerSay("prims:" + (string)llGetNumberOfPrims());
	} }`
	sim, buf := linkScriptInRoot(t, world, obj, src)
	sim.Drain("default")

	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "prims:2") {
		t.Errorf("break without permission should be a no-op (prims:2), got %q", got)
	}
	if n := len(world.Objects()); n != 1 {
		t.Errorf("world object count = %d, want 1 (unchanged)", n)
	}
}

// -- llCreateLink -------------------------------------------------------------

func TestCreateLink(t *testing.T) {
	a := multiPrim(linkOwner, "A") // script's object
	b := multiPrim(linkOwner, "B") // target
	bKey := b.Prims[0].Base().UUID
	world := simulator.NewWorld(a, b)

	src := `default {
		state_entry() { llRequestPermissions(llGetOwner(), PERMISSION_CHANGE_LINKS); }
		run_time_permissions(integer p) {
			llCreateLink("` + bKey + `", TRUE); // A stays root
			llOwnerSay("prims:" + (string)llGetNumberOfPrims());
		}
	}`
	sim, buf := linkScriptInRoot(t, world, a, src)
	sim.Drain("default")

	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "prims:2") {
		t.Errorf("expected prims:2 after linking, got %q", got)
	}
	// The two objects merged into one; B was removed from the world.
	if n := len(world.Objects()); n != 1 {
		t.Errorf("world object count = %d, want 1 after link", n)
	}
	if world.FindPrim(bKey) == nil {
		t.Error("B should still be findable by UUID as a child of the merged linkset")
	}
	// A is the root (parent==TRUE) at link 1, B is the child at link 2.
	if len(a.Prims) != 2 || a.Prims[0].Base().Name != "A" || a.Prims[1].Base().Name != "B" {
		t.Errorf("merged linkset = %v, want [A B]", primNames(a))
	}
}

func TestCreateLinkDifferentOwner(t *testing.T) {
	a := multiPrim(linkOwner, "A")
	b := multiPrim("22220000-0000-0000-0000-000000000002", "B") // different owner
	bKey := b.Prims[0].Base().UUID
	world := simulator.NewWorld(a, b)
	src := `default {
		state_entry() { llRequestPermissions(llGetOwner(), PERMISSION_CHANGE_LINKS); }
		run_time_permissions(integer p) {
			llCreateLink("` + bKey + `", TRUE);
			llOwnerSay("prims:" + (string)llGetNumberOfPrims());
		}
	}`
	sim, buf := linkScriptInRoot(t, world, a, src)
	sim.Drain("default")

	if got := strings.TrimSpace(buf.String()); !strings.Contains(got, "prims:1") {
		t.Errorf("link across owners should fail (prims:1), got %q", got)
	}
	if n := len(world.Objects()); n != 2 {
		t.Errorf("world object count = %d, want 2 (link refused)", n)
	}
}
