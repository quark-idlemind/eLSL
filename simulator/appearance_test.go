package simulator_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// PRIM_* codes used by the appearance tests (the minimal parser used by
// runScript does not define the named constants, so the scripts use the raw
// integer codes, matching the existing prim-param tests).
//
//	17 = PRIM_TEXTURE   18 = PRIM_COLOR   26 = PRIM_TEXT   -1 = ALL_SIDES

// TestSetTextRoundTrip checks llSetText stores the floating text, color and
// alpha and that PRIM_TEXT reads them back.
func TestSetTextRoundTrip(t *testing.T) {
	src := `default { state_entry() {
		llSetText("hello", <1.0, 0.0, 0.0>, 0.5);
		list r = llGetPrimitiveParams([26]);
		llOwnerSay(llList2String(r, 0) + "|" + (string)llList2Vector(r, 1) + "|" + (string)llList2Float(r, 2));
	} }`
	got := runScript(t, src)
	want := "hello|<1.00000, 0.00000, 0.00000>|0.500000"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestSetTextureRoundTrip checks llSetTexture stores a per-face texture and
// that an untouched face reports the default texture.
func TestSetTextureRoundTrip(t *testing.T) {
	src := `default { state_entry() {
		llSetTexture("5748decc-f629-461c-9a36-a35a221fe21f", 0);
		llOwnerSay(llList2String(llGetPrimitiveParams([17, 0]), 0));
		llOwnerSay(llList2String(llGetPrimitiveParams([17, 1]), 0));
	} }`
	got := runScript(t, src)
	want := "5748decc-f629-461c-9a36-a35a221fe21f\n" + simulator.DefaultTexture
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestScaleAndOffsetTexture checks llScaleTexture / llOffsetTexture store the
// texture transform and that the dedicated getters read it back.
func TestScaleAndOffsetTexture(t *testing.T) {
	src := `default { state_entry() {
		llScaleTexture(2.0, 3.0, 0);
		llOffsetTexture(0.25, -0.5, 0);
		llOwnerSay((string)llGetTextureScale(0));
		llOwnerSay((string)llGetTextureOffset(0));
	} }`
	got := runScript(t, src)
	want := "<2.00000, 3.00000, 0.00000>\n<0.25000, -0.50000, 0.00000>"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestSetAlpha checks llSetAlpha stores per-face alpha (read via PRIM_COLOR),
// clamps to [0,1], and applies to every face under ALL_SIDES.
func TestSetAlpha(t *testing.T) {
	src := `default { state_entry() {
		llSetAlpha(0.25, 0);
		llOwnerSay((string)llList2Float(llGetPrimitiveParams([18, 0]), 1));
		llSetAlpha(2.0, 0);   // clamps to 1.0
		llOwnerSay((string)llList2Float(llGetPrimitiveParams([18, 0]), 1));
		llSetAlpha(-1.0, 0);  // clamps to 0.0
		llOwnerSay((string)llList2Float(llGetPrimitiveParams([18, 0]), 1));
		llSetAlpha(0.5, -1);  // ALL_SIDES -> face 3 too
		llOwnerSay((string)llList2Float(llGetPrimitiveParams([18, 3]), 1));
	} }`
	got := runScript(t, src)
	want := "0.250000\n1.000000\n0.000000\n0.500000"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestSetPrimitiveParamsColorTexture checks the PRIM_COLOR and PRIM_TEXTURE
// setters in llSetPrimitiveParams write the face store and round-trip through
// llGetPrimitiveParams.
func TestSetPrimitiveParamsColorTexture(t *testing.T) {
	src := `default { state_entry() {
		llSetPrimitiveParams([18, 0, <0.5, 0.25, 0.75>, 0.75]);
		list c = llGetPrimitiveParams([18, 0]);
		llOwnerSay((string)llList2Vector(c, 0) + "|" + (string)llList2Float(c, 1));

		llSetPrimitiveParams([17, 0, "5748decc-f629-461c-9a36-a35a221fe21f", <4.0, 5.0, 0.0>, <0.25, 0.5, 0.0>, 1.5]);
		list r = llGetPrimitiveParams([17, 0]);
		llOwnerSay(llList2String(r, 0) + "|" + (string)llList2Vector(r, 1) + "|" +
			(string)llList2Vector(r, 2) + "|" + (string)llList2Float(r, 3));
	} }`
	got := runScript(t, src)
	want := "<0.50000, 0.25000, 0.75000>|0.750000\n" +
		"5748decc-f629-461c-9a36-a35a221fe21f|<4.00000, 5.00000, 0.00000>|<0.25000, 0.50000, 0.00000>|1.500000"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAllSidesTexture checks an ALL_SIDES llSetTexture is visible on an
// individual face.
func TestAllSidesTexture(t *testing.T) {
	src := `default { state_entry() {
		llSetTexture("5748decc-f629-461c-9a36-a35a221fe21f", -1);
		llOwnerSay(llList2String(llGetPrimitiveParams([17, 4]), 0));
	} }`
	if got := runScript(t, src); got != "5748decc-f629-461c-9a36-a35a221fe21f" {
		t.Errorf("got %q, want the texture on every face", got)
	}
}

// TestGetCreator checks llGetCreator returns the prim's creator key.
func TestGetCreator(t *testing.T) {
	src := `default { state_entry() { llOwnerSay((string)llGetCreator()); } }`
	if got := runScript(t, src); got != "00000000-0000-0000-0000-000000000002" {
		t.Errorf("got %q, want default creator", got)
	}
}

// TestGetLinkNumberAndNameSingle checks the single-prim case: llGetLinkNumber
// is 0, llGetLinkName(0) is the prim name, and an out-of-bounds link is NULL_KEY.
func TestGetLinkNumberAndNameSingle(t *testing.T) {
	src := `default { state_entry() {
		llOwnerSay((string)llGetLinkNumber());
		llOwnerSay(llGetLinkName(0));
		llOwnerSay(llGetLinkName(5));
	} }`
	got := runScript(t, src)
	want := "0\nObject\n" + simulator.NullKey
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestLinkNumberAndNameMulti checks link numbering and naming for a script
// running in a child prim of a two-prim linkset, plus a per-link face write via
// llSetLinkPrimitiveParamsFast.
func TestLinkNumberAndNameMulti(t *testing.T) {
	root := &simulator.Box{PrimBase: &simulator.PrimBase{
		UUID: simulator.NewUUID(), Owner: simulator.NullKey, Name: "Root",
	}}
	child := &simulator.Box{PrimBase: &simulator.PrimBase{
		UUID: simulator.NewUUID(), Owner: simulator.NullKey, Name: "Child",
	}}
	obj := &simulator.Object{Prims: []simulator.Prim{root, child}}
	root.Object = obj
	child.Object = obj

	src := `default { state_entry() {
		llOwnerSay((string)llGetLinkNumber());
		llOwnerSay(llGetLinkName(1) + "|" + llGetLinkName(2));
		llSetLinkPrimitiveParamsFast(2, [17, 0, "5748decc-f629-461c-9a36-a35a221fe21f", <1.0,1.0,0.0>, <0.0,0.0,0.0>, 0.0]);
		llOwnerSay(llList2String(llGetLinkPrimitiveParams(2, [17, 0]), 0));
	} }`

	script := mustParse(t, src)
	var buf bytes.Buffer
	sim := simulator.New(script, child, &buf)
	child.Scripts = []*simulator.Sim{sim}
	sim.Drain("default")

	got := strings.TrimSpace(buf.String())
	want := "2\nRoot|Child\n5748decc-f629-461c-9a36-a35a221fe21f"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// sidesForPrim runs llGetNumberOfSides for a script in the given prim.
func sidesForPrim(t *testing.T, prim simulator.Prim) string {
	t.Helper()
	obj := &simulator.Object{Prims: []simulator.Prim{prim}}
	prim.Base().Object = obj
	src := `default { state_entry() { llOwnerSay((string)llGetNumberOfSides()); } }`
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	return strings.TrimSpace(buf.String())
}

// box builds a *Box with the given type code, path cut and hollow.
func box(typ int, cut simulator.Vector, hollow float32) simulator.Prim {
	return &simulator.Box{
		PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Owner: simulator.NullKey, Type: typ},
		Cut:      cut,
		Hollow:   hollow,
	}
}

// sphere builds a *Sphere with the given path cut, profile dimple and hollow.
func sphere(cut, dimple simulator.Vector, hollow float32) simulator.Prim {
	return &simulator.Sphere{
		PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Owner: simulator.NullKey, Type: simulator.PrimTypeSphere},
		Cut:      cut,
		Dimple:   dimple,
		Hollow:   hollow,
	}
}

// revolved builds a plain torus/tube/ring of the given type code.
func revolved(typ int) simulator.Prim {
	pb := &simulator.PrimBase{UUID: simulator.NewUUID(), Owner: simulator.NullKey, Type: typ}
	switch typ {
	case simulator.PrimTypeTube:
		return &simulator.Tube{PrimBase: pb}
	case simulator.PrimTypeRing:
		return &simulator.Ring{PrimBase: pb}
	default:
		return &simulator.Torus{PrimBase: pb}
	}
}

// TestNumberOfSidesHollowAndCut checks that llGetNumberOfSides applies the SL
// wiki rule for box/cylinder/prism: base count + 1 for hollow + 2 for a path
// cut.  The default (<0,1,0>) and unset (<0,0,0>) cut vectors count as no cut.
func TestNumberOfSidesHollowAndCut(t *testing.T) {
	noCut := simulator.Vector{0, 1, 0}
	cut := simulator.Vector{0, 0.5, 0}
	cases := []struct {
		name string
		prim simulator.Prim
		want string
	}{
		{"box default", box(simulator.PrimTypeBox, noCut, 0), "6"},
		{"box unset cut", box(simulator.PrimTypeBox, simulator.Vector{0, 0, 0}, 0), "6"},
		{"box hollow", box(simulator.PrimTypeBox, noCut, 0.5), "7"},
		{"box path cut", box(simulator.PrimTypeBox, cut, 0), "8"},
		{"box hollow+cut", box(simulator.PrimTypeBox, simulator.Vector{0.25, 0.75, 0}, 0.3), "9"},
		{"cylinder default", box(simulator.PrimTypeCylinder, noCut, 0), "3"},
		{"cylinder hollow+cut", box(simulator.PrimTypeCylinder, cut, 0.5), "6"},
		{"prism default", box(simulator.PrimTypePrism, noCut, 0), "5"},
		{"prism hollow", box(simulator.PrimTypePrism, noCut, 0.5), "6"},
		// D15: revolved shapes. Tube base=4, Ring base=3 (Sphere/Torus base=1);
		// a sphere gains faces with hollow (->4) or a path cut / dimple (->3).
		{"sphere plain", sphere(noCut, noCut, 0), "1"},
		{"sphere hollow", sphere(noCut, noCut, 0.5), "4"},
		{"sphere pathcut", sphere(cut, noCut, 0), "3"},
		{"sphere dimple", sphere(noCut, cut, 0), "3"},
		{"torus plain", revolved(simulator.PrimTypeTorus), "1"},
		{"tube plain", revolved(simulator.PrimTypeTube), "4"},
		{"ring plain", revolved(simulator.PrimTypeRing), "3"},
	}
	for _, c := range cases {
		if got := sidesForPrim(t, c.prim); got != c.want {
			t.Errorf("%s: llGetNumberOfSides = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestNumberOfSidesConcreteCylinder exercises the *Cylinder type-switch branch
// of shapeCutHollow (cylinder built as its own named type, not a *Box).
func TestNumberOfSidesConcreteCylinder(t *testing.T) {
	cb := simulator.Cylinder(simulator.Box{
		PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Owner: simulator.NullKey, Type: simulator.PrimTypeCylinder},
		Cut:      simulator.Vector{0, 1, 0},
		Hollow:   0.5,
	})
	if got := sidesForPrim(t, &cb); got != "4" {
		t.Errorf("hollow cylinder llGetNumberOfSides = %q, want %q", got, "4")
	}
}

// TestAddedFaceIsWritable checks that the extra faces from hollow+cut are real
// storage slots: face 8 of a 9-face box can be textured and read back.
func TestAddedFaceIsWritable(t *testing.T) {
	prim := box(simulator.PrimTypeBox, simulator.Vector{0.25, 0.75, 0}, 0.3) // 9 faces
	obj := &simulator.Object{Prims: []simulator.Prim{prim}}
	prim.Base().Object = obj
	src := `default { state_entry() {
		llSetTexture("5748decc-f629-461c-9a36-a35a221fe21f", 8);
		llOwnerSay(llList2String(llGetPrimitiveParams([17, 8]), 0));
	} }`
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), prim, &buf)
	prim.Base().Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	if got := strings.TrimSpace(buf.String()); got != "5748decc-f629-461c-9a36-a35a221fe21f" {
		t.Errorf("face 8 texture = %q, want the one set", got)
	}
}

// TestColorAlphaWrappers checks llSetColor/llGetColor and llGetAlpha, including
// the in-world-confirmed ALL_SIDES quirks: llGetColor averages the faces while
// llGetAlpha sums them.
func TestColorAlphaWrappers(t *testing.T) {
	src := `default { state_entry() {
		llSetColor(<1.0,1.0,1.0>, -1);
		llSetAlpha(1.0, -1);
		llSetColor(<1.0,0.0,0.0>, 0);
		llSetColor(<0.0,0.0,1.0>, 1);
		llSetAlpha(0.25, 0);
		llSetAlpha(0.75, 1);
		llOwnerSay((string)llGetColor(0) + "|" + (string)llGetColor(-1) + "|" +
			(string)llGetAlpha(0) + "|" + (string)llGetAlpha(-1));
	} }`
	got := runScript(t, src)
	want := "<1.00000, 0.00000, 0.00000>|<0.83333, 0.66667, 0.83333>|0.250000|5.000000"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestTextureClickLinkWrappers checks llSetTexture/llGetTexture, the link-form
// llSetLinkColor (LINK_THIS), and llSetClickAction (read back via PRIM_CLICK_ACTION).
func TestTextureClickLinkWrappers(t *testing.T) {
	src := `default { state_entry() {
		llSetTexture("5748decc-f629-461c-9a36-a35a221fe21f", 0);
		llSetLinkColor(-4, <0.0,1.0,0.0>, 3);   // -4 = LINK_THIS
		llSetClickAction(2);
		llOwnerSay(llGetTexture(0) + "|" + (string)llGetColor(3) + "|" +
			(string)llList2Integer(llGetPrimitiveParams([43]), 0));
	} }`
	got := runScript(t, src)
	want := "5748decc-f629-461c-9a36-a35a221fe21f|<0.00000, 1.00000, 0.00000>|2"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestRotateTextureAndOmega checks llRotateTexture (read back via PRIM_TEXTURE
// rotation) and llTargetOmega (read back via PRIM_OMEGA); both in-world validated.
func TestRotateTextureAndOmega(t *testing.T) {
	src := `default { state_entry() {
		llRotateTexture(1.5, 0);
		list tx = llGetPrimitiveParams([17, 0]);   // PRIM_TEXTURE -> [tex, repeats, offsets, rot]
		llTargetOmega(<0.0, 0.0, 1.0>, 2.0, 1.0);
		list o = llGetPrimitiveParams([32]);        // PRIM_OMEGA -> [axis, spinrate, gain]
		llOwnerSay((string)llList2Float(tx, 3) + "|" + (string)llList2Vector(o, 0) + "|" +
			(string)llList2Float(o, 1) + "|" + (string)llList2Float(o, 2));
	} }`
	got := runScript(t, src)
	want := "1.500000|<0.00000, 0.00000, 1.00000>|2.000000|1.000000"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestLinkSetSingleAndMulti checks llSetLinkColor with LINK_SET on a single-prim
// object (the script's own prim) and the multi-prim selectors.
func TestLinkSetSingleAndMulti(t *testing.T) {
	// Single prim: LINK_SET addresses the one prim.
	if got := runScript(t, `default { state_entry() {
		llSetLinkColor(-1, <1.0, 0.5, 0.0>, -1);   // LINK_SET, ALL_SIDES
		llOwnerSay((string)llGetColor(0));
	} }`); got != "<1.00000, 0.50000, 0.00000>" {
		t.Errorf("single-prim LINK_SET: got %q", got)
	}

	// Multi-prim: LINK_SET colors every prim.
	root := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Owner: simulator.NullKey, Name: "Root"}}
	child := &simulator.Box{PrimBase: &simulator.PrimBase{UUID: simulator.NewUUID(), Owner: simulator.NullKey, Name: "Child"}}
	obj := &simulator.Object{Prims: []simulator.Prim{root, child}}
	root.Object = obj
	child.Object = obj
	src := `default { state_entry() {
		llSetLinkColor(-1, <0.25, 0.5, 0.75>, -1);   // LINK_SET
		llOwnerSay((string)llList2Vector(llGetLinkPrimitiveParams(1, [18, 0]), 0) + "|" +
			(string)llList2Vector(llGetLinkPrimitiveParams(2, [18, 0]), 0));
	} }`
	var buf bytes.Buffer
	sim := simulator.New(mustParse(t, src), root, &buf)
	root.Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	got := strings.TrimSpace(buf.String())
	want := "<0.25000, 0.50000, 0.75000>|<0.25000, 0.50000, 0.75000>"
	if got != want {
		t.Errorf("multi-prim LINK_SET: got %q, want %q", got, want)
	}
}
