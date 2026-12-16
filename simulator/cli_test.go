package simulator

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// cliParseSim compiles src, creates a Sim attached to prim, runs state_entry
// via Drain, and registers the sim in prim.Scripts so event delivery works.
func cliParseSim(t *testing.T, src string, prim *Box, buf *bytes.Buffer) *Sim {
	t.Helper()
	p := script.New(nil)
	result := p.Parse(os.Stdout, "test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	sim := New(result.Script, prim, buf)
	sim.Drain("default") // run state_entry; registers llListen calls
	prim.Scripts = []*Sim{sim}
	return sim
}

// cliBox creates a single-prim Box object at pos.
func cliBox(name string, pos Vector) *Box {
	obj := &Object{}
	p := &Box{PrimBase: &PrimBase{
		UUID:   NewUUID(),
		Name:   name,
		Object: obj,
		Pos:    pos,
	}}
	obj.Prims = []Prim{p}
	return p
}

// cliState builds a minimal CLIState for the given world.
func cliState(objects []*Object) *CLIState {
	var def Prim
	if len(objects) > 0 && len(objects[0].Prims) > 0 {
		def = objects[0].Prims[0]
	}
	return &CLIState{
		AvatarID:   "aaaabbbb-0000-0000-0000-000000000001",
		AvatarName: "Tester",
		Default:    def,
		World:      NewWorld(objects...),
	}
}

// tokenize is a convenience wrapper around ParseBuf + ReadLine for tests.
func tokenize(t *testing.T, line string) []Token {
	t.Helper()
	ch, cch := ParseBuf([]byte(line + "\n"))
	cch <- true
	tokens, err := ReadLine(ch)
	if err != nil && err.Error() != "EOF" {
		t.Fatalf("tokenize: %v", err)
	}
	cch <- false
	return tokens
}

// ---------------------------------------------------------------------------
// Interactive fixes
// ---------------------------------------------------------------------------

// TestInteractiveSingleToken verifies that single-token lines (e.g. "quit")
// are dispatched -- the old len(tokens) > 1 guard silently dropped them.
func TestInteractiveSingleToken(t *testing.T) {
	var called bool
	err := Interactive(bytes.NewBufferString("quit\n"), "", func(tokens []Token) bool {
		called = true
		return false // stop after first command
	})
	if !called {
		t.Error("f was not called for single-token command")
	}
	_ = err
}

// TestInteractiveContinueStop verifies that returning false from f causes
// Interactive to stop without reading further lines.
func TestInteractiveContinueStop(t *testing.T) {
	count := 0
	Interactive(bytes.NewBufferString("a\nb\nc\n"), "", func(tokens []Token) bool { //nolint:errcheck
		count++
		return count < 2 // stop after second command
	})
	if count != 2 {
		t.Errorf("f called %d times, want 2", count)
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: control commands
// ---------------------------------------------------------------------------

func TestProcessCommandQuit(t *testing.T) {
	state := cliState(nil)
	if ProcessCommand(tokenize(t, "quit"), state) {
		t.Error("quit should return false")
	}
}

func TestProcessCommandHelp(t *testing.T) {
	var buf bytes.Buffer
	state := cliState(nil)
	state.Out = &buf
	if !ProcessCommand(tokenize(t, "help"), state) {
		t.Error("help should return true (continue)")
	}
	out := buf.String()
	// Every command in the table must appear in the listing, and the listing
	// must describe itself as the command list.
	if !strings.Contains(out, "Commands") {
		t.Errorf("help output missing header:\n%s", out)
	}
	for _, c := range cliCommands {
		if !strings.Contains(out, c.usage) {
			t.Errorf("help output missing %q:\n%s", c.usage, out)
		}
	}
}

func TestProcessCommandUnknown(t *testing.T) {
	state := cliState(nil)
	if !ProcessCommand(tokenize(t, "nosuchcmd"), state) {
		t.Error("unknown command should return true (continue)")
	}
}

func TestProcessCommandEmpty(t *testing.T) {
	state := cliState(nil)
	if !ProcessCommand(nil, state) {
		t.Error("nil tokens should return true (continue)")
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: avatar
// ---------------------------------------------------------------------------

func TestProcessCommandAvatar(t *testing.T) {
	state := cliState(nil)
	state.AvatarID = "old"
	ProcessCommand(tokenize(t, "avatar new-uuid-value"), state) //nolint:errcheck
	if state.AvatarID != "new-uuid-value" {
		t.Errorf("AvatarID = %q, want %q", state.AvatarID, "new-uuid-value")
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: default
// ---------------------------------------------------------------------------

func TestProcessCommandDefault(t *testing.T) {
	p := cliBox("Alpha", Vector{128, 128, 20})
	obj := p.Object
	objects := []*Object{obj}
	state := cliState(objects)
	state.Default = nil

	ProcessCommand(tokenize(t, "default Alpha"), state) //nolint:errcheck
	if state.Default != Prim(p) {
		t.Error("default should have updated state.Default to Alpha")
	}
}

func TestProcessCommandDefaultNotFound(t *testing.T) {
	state := cliState(nil)
	orig := state.Default
	ProcessCommand(tokenize(t, "default NoExist"), state) //nolint:errcheck
	if state.Default != orig {
		t.Error("default: state.Default changed when prim not found")
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: touch
// ---------------------------------------------------------------------------

const touchRecordSrc = `default {
	state_entry() {}
	touch_start(integer n) { llOwnerSay("start"); }
	touch(integer n)       { llOwnerSay("touch"); }
	touch_end(integer n)   { llOwnerSay("end"); }
}`

func TestProcessCommandTouch(t *testing.T) {
	p := cliBox("Obj", Vector{128, 128, 20})
	var buf bytes.Buffer
	sim := cliParseSim(t, touchRecordSrc, p, &buf)
	objects := []*Object{p.Object}
	state := cliState(objects)
	state.Default = p
	sim.World = NewWorld(objects...)

	ProcessCommand(tokenize(t, "touch"), state) //nolint:errcheck
	sim.DrainPending()

	got := buf.String()
	if !strings.Contains(got, "start") {
		t.Errorf("touch_start not received; output: %q", got)
	}
	if !strings.Contains(got, "touch") {
		t.Errorf("touch not received; output: %q", got)
	}
	if !strings.Contains(got, "end") {
		t.Errorf("touch_end not received; output: %q", got)
	}
}

// TestProcessCommandTouchObjectPrefix verifies that providing an object name
// as the first token routes the touch to that prim, not the default.
func TestProcessCommandTouchObjectPrefix(t *testing.T) {
	near := cliBox("Near", Vector{128, 128, 20})
	far := cliBox("Far", Vector{0, 0, 0})
	var nearBuf, farBuf bytes.Buffer
	nearSim := cliParseSim(t, touchRecordSrc, near, &nearBuf)
	farSim := cliParseSim(t, touchRecordSrc, far, &farBuf)
	objects := []*Object{near.Object, far.Object}

	state := cliState(objects)
	state.Default = near
	nearSim.World = NewWorld(objects...)
	farSim.World = NewWorld(objects...)

	// "Far touch" -- prefix selects Far, not the default (Near).
	ProcessCommand(tokenize(t, "Far touch"), state) //nolint:errcheck
	nearSim.DrainPending()
	farSim.DrainPending()

	if strings.Contains(nearBuf.String(), "start") {
		t.Error("default prim should not receive touch when OBJECT prefix is given")
	}
	if !strings.Contains(farBuf.String(), "start") {
		t.Error("prefixed prim should receive touch")
	}
}

// TestProcessCommandTouchCoords verifies that multiple [x,y] pairs each
// generate one touch event.
func TestProcessCommandTouchCoords(t *testing.T) {
	p := cliBox("Obj", Vector{128, 128, 20})
	var buf bytes.Buffer
	sim := cliParseSim(t, touchRecordSrc, p, &buf)
	objects := []*Object{p.Object}
	state := cliState(objects)
	state.Default = p
	sim.World = NewWorld(objects...)

	// Face 2, three coordinate pairs -> 3 touch events.
	ProcessCommand(tokenize(t, "touch 2 [0.1,0.2] [0.3,0.4] [0.5,0.6]"), state) //nolint:errcheck
	sim.DrainPending()

	got := buf.String()
	n := strings.Count(got, "touch\n")
	if n != 3 {
		t.Errorf("expected 3 touch events, got %d; output: %q", n, got)
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: say / whisper / shout / region-say
// ---------------------------------------------------------------------------

const listenSrc = `default {
	state_entry() { llListen(1, "", "", ""); }
	listen(integer ch, string name, key id, string msg) {
		llOwnerSay("heard:" + msg);
	}
}`

// TestProcessCommandSay verifies that say delivers to prims within 20 m and
// not to prims beyond that range.
func TestProcessCommandSay(t *testing.T) {
	// near is at cliOrigin (0 m away); far is 40 m away.
	near := cliBox("Near", Vector{128, 128, 20})
	far := cliBox("Far", Vector{128, 128, 60})
	var nearBuf, farBuf bytes.Buffer
	nearSim := cliParseSim(t, listenSrc, near, &nearBuf)
	farSim := cliParseSim(t, listenSrc, far, &farBuf)
	objects := []*Object{near.Object, far.Object}
	nearSim.World = NewWorld(objects...)
	farSim.World = NewWorld(objects...)

	state := cliState(objects)
	ProcessCommand(tokenize(t, "say 1 hello"), state) //nolint:errcheck
	nearSim.DrainPending()
	farSim.DrainPending()

	if !strings.Contains(nearBuf.String(), "heard:hello") {
		t.Error("near prim should receive say")
	}
	if strings.Contains(farBuf.String(), "heard:hello") {
		t.Error("far prim should not receive say (out of 20 m range)")
	}
}

// TestProcessCommandWhisper verifies whisper range is 10 m.
func TestProcessCommandWhisper(t *testing.T) {
	near := cliBox("Near", Vector{128, 128, 20}) // 0 m
	mid := cliBox("Mid", Vector{128, 128, 35})   // 15 m -- outside whisper (10)
	var nearBuf, midBuf bytes.Buffer
	nearSim := cliParseSim(t, listenSrc, near, &nearBuf)
	midSim := cliParseSim(t, listenSrc, mid, &midBuf)
	objects := []*Object{near.Object, mid.Object}
	nearSim.World = NewWorld(objects...)
	midSim.World = NewWorld(objects...)

	state := cliState(objects)
	ProcessCommand(tokenize(t, "whisper 1 hi"), state) //nolint:errcheck
	nearSim.DrainPending()
	midSim.DrainPending()

	if !strings.Contains(nearBuf.String(), "heard:hi") {
		t.Error("near prim should receive whisper")
	}
	if strings.Contains(midBuf.String(), "heard:hi") {
		t.Error("15-m prim should not receive whisper (range 10 m)")
	}
}

// TestProcessCommandShout verifies shout range is 100 m.
func TestProcessCommandShout(t *testing.T) {
	near := cliBox("Near", Vector{128, 128, 20})  // 0 m
	far := cliBox("Far", Vector{128, 128, 60})    // 40 m -- inside shout (100)
	huge := cliBox("Huge", Vector{128, 128, 130}) // 110 m -- outside shout
	var nearBuf, farBuf, hugeBuf bytes.Buffer
	nearSim := cliParseSim(t, listenSrc, near, &nearBuf)
	farSim := cliParseSim(t, listenSrc, far, &farBuf)
	hugeSim := cliParseSim(t, listenSrc, huge, &hugeBuf)
	objects := []*Object{near.Object, far.Object, huge.Object}
	nearSim.World = NewWorld(objects...)
	farSim.World = NewWorld(objects...)
	hugeSim.World = NewWorld(objects...)

	state := cliState(objects)
	ProcessCommand(tokenize(t, "shout 1 boom"), state) //nolint:errcheck
	nearSim.DrainPending()
	farSim.DrainPending()
	hugeSim.DrainPending()

	if !strings.Contains(nearBuf.String(), "heard:boom") {
		t.Error("near prim should receive shout")
	}
	if !strings.Contains(farBuf.String(), "heard:boom") {
		t.Error("40-m prim should receive shout (range 100 m)")
	}
	if strings.Contains(hugeBuf.String(), "heard:boom") {
		t.Error("110-m prim should not receive shout (range 100 m)")
	}
}

// TestProcessCommandRegionSay verifies region-say has no distance limit.
func TestProcessCommandRegionSay(t *testing.T) {
	p := cliBox("Distant", Vector{0, 0, 0}) // far from cliOrigin
	var buf bytes.Buffer
	sim := cliParseSim(t, listenSrc, p, &buf)
	objects := []*Object{p.Object}
	sim.World = NewWorld(objects...)

	state := cliState(objects)
	ProcessCommand(tokenize(t, "region-say 1 ping"), state) //nolint:errcheck
	sim.DrainPending()

	if !strings.Contains(buf.String(), "heard:ping") {
		t.Errorf("region-say should reach distant prim; output: %q", buf.String())
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: sayto
// ---------------------------------------------------------------------------

// TestProcessCommandSayTo verifies sayto delivers to the target prim only.
func TestProcessCommandSayTo(t *testing.T) {
	target := cliBox("Target", Vector{0, 0, 0})        // far from origin
	bystander := cliBox("Other", Vector{128, 128, 20}) // near origin
	var targetBuf, otherBuf bytes.Buffer
	targetSim := cliParseSim(t, listenSrc, target, &targetBuf)
	otherSim := cliParseSim(t, listenSrc, bystander, &otherBuf)
	objects := []*Object{target.Object, bystander.Object}
	targetSim.World = NewWorld(objects...)
	otherSim.World = NewWorld(objects...)

	state := cliState(objects)
	state.Default = target
	// Use OBJECT prefix to select target.
	ProcessCommand(tokenize(t, "Target sayto 1 direct"), state) //nolint:errcheck
	targetSim.DrainPending()
	otherSim.DrainPending()

	if !strings.Contains(targetBuf.String(), "heard:direct") {
		t.Error("target prim should receive sayto")
	}
	if strings.Contains(otherBuf.String(), "heard:direct") {
		t.Error("bystander should not receive sayto")
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: file
// ---------------------------------------------------------------------------

func TestProcessCommandFile(t *testing.T) {
	p := cliBox("Obj", Vector{128, 128, 20})
	var buf bytes.Buffer
	sim := cliParseSim(t, touchRecordSrc, p, &buf)
	objects := []*Object{p.Object}
	state := cliState(objects)
	state.Default = p
	sim.World = NewWorld(objects...)

	f, err := os.CreateTemp(t.TempDir(), "*.elslsim")
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("touch\n") //nolint:errcheck
	f.Close()

	ProcessCommand(tokenize(t, "file "+f.Name()), state) //nolint:errcheck
	sim.DrainPending()

	if !strings.Contains(buf.String(), "start") {
		t.Errorf("file command did not execute touch; output: %q", buf.String())
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: list
// ---------------------------------------------------------------------------

// cliMultiPrim builds a two-prim object (root box + child sphere).
func cliMultiPrim(rootName, childName string, pos Vector) (*Box, *Sphere) {
	obj := &Object{}
	root := &Box{PrimBase: &PrimBase{
		UUID:   NewUUID(),
		Name:   rootName,
		Type:   PrimTypeBox,
		Object: obj,
		Pos:    pos,
	}}
	child := &Sphere{PrimBase: &PrimBase{
		UUID:   NewUUID(),
		Name:   childName,
		Type:   PrimTypeSphere,
		Object: obj,
	}}
	obj.Prims = []Prim{root, child}
	return root, child
}

// TestProcessCommandListObjects verifies that "list" with no argument prints
// one line per object showing the root prim name and prim count.
func TestProcessCommandListObjects(t *testing.T) {
	single := cliBox("Alpha", Vector{128, 128, 20})
	root, _ := cliMultiPrim("Beta", "BetaChild", Vector{0, 0, 0})
	objects := []*Object{single.Object, root.Object}
	state := cliState(objects)
	var buf bytes.Buffer
	state.Out = &buf

	ProcessCommand(tokenize(t, "list"), state) //nolint:errcheck

	got := buf.String()
	// Each line shows the root prim's UUID so same-named objects stay distinct.
	if !strings.Contains(got, "Alpha ("+single.UUID+") (1 prim)") {
		t.Errorf("list: missing single-prim entry; output: %q", got)
	}
	if !strings.Contains(got, "Beta ("+root.UUID+") (2 prims)") {
		t.Errorf("list: missing multi-prim entry; output: %q", got)
	}
}

// TestProcessCommandListPrimsArg verifies that "list OBJECT" prints the prims
// of the named object with their link numbers and types.
func TestProcessCommandListPrimsArg(t *testing.T) {
	root, _ := cliMultiPrim("Root", "Child", Vector{128, 128, 20})
	objects := []*Object{root.Object}
	state := cliState(objects)
	var buf bytes.Buffer
	state.Out = &buf

	ProcessCommand(tokenize(t, "list Root"), state) //nolint:errcheck

	got := buf.String()
	if !strings.Contains(got, "link 1: Root (box)") {
		t.Errorf("list Root: missing root prim line; output: %q", got)
	}
	if !strings.Contains(got, "link 2: Child (sphere)") {
		t.Errorf("list Root: missing child prim line; output: %q", got)
	}
}

// TestProcessCommandListPrimsPrefix verifies that "OBJECT list" (object as
// command prefix) also prints the prims of that object.
func TestProcessCommandListPrimsPrefix(t *testing.T) {
	root, _ := cliMultiPrim("Root", "Child", Vector{128, 128, 20})
	objects := []*Object{root.Object}
	state := cliState(objects)
	var buf bytes.Buffer
	state.Out = &buf

	ProcessCommand(tokenize(t, "Root list"), state) //nolint:errcheck

	got := buf.String()
	if !strings.Contains(got, "link 1: Root (box)") {
		t.Errorf("Root list: missing root prim line; output: %q", got)
	}
	if !strings.Contains(got, "link 2: Child (sphere)") {
		t.Errorf("Root list: missing child prim line; output: %q", got)
	}
}

// TestProcessCommandListNotFound verifies that "list NOEXIST" prints an error
// and returns true (continues).
func TestProcessCommandListNotFound(t *testing.T) {
	state := cliState(nil)
	if !ProcessCommand(tokenize(t, "list NoSuchPrim"), state) {
		t.Error("list with unknown prim should return true (continue)")
	}
}

// TestProcessCommandListEmptyObject verifies that listObjects silently skips
// Object entries that have no prims.
func TestProcessCommandListEmptyObject(t *testing.T) {
	empty := &Object{} // zero prims
	real := cliBox("Real", Vector{128, 128, 20})
	objects := []*Object{empty, real.Object}
	state := cliState(objects)
	var buf bytes.Buffer
	state.Out = &buf

	ProcessCommand(tokenize(t, "list"), state) //nolint:errcheck

	got := buf.String()
	if !strings.Contains(got, "Real") {
		t.Errorf("list: non-empty object missing from output; got %q", got)
	}
	// Empty object should produce no line of its own.
	if strings.Count(got, "\n") != 1 {
		t.Errorf("list: expected exactly 1 output line, got: %q", got)
	}
}

// TestCLIStateOutDefault verifies that out() falls back to os.Stdout when
// CLIState.Out is nil.
func TestCLIStateOutDefault(t *testing.T) {
	state := &CLIState{}
	if state.out() != os.Stdout {
		t.Error("out() should return os.Stdout when Out is nil")
	}
}

// ---------------------------------------------------------------------------
// parseChatArgs
// ---------------------------------------------------------------------------

func TestParseChatArgs(t *testing.T) {
	tests := []struct {
		line    string
		wantCh  int32
		wantMsg string
		wantOK  bool
	}{
		{"1 hello", 1, "hello", true},
		{"0 hi there", 0, "hi there", true}, // multi-word joined with space
		{`42 "quoted msg"`, 42, "quoted msg", true},
		{"notint msg", 0, "", false}, // non-integer channel
		{"1", 0, "", false},          // missing message
		{"", 0, "", false},           // empty
	}
	for _, tc := range tests {
		var args []Token
		if tc.line != "" {
			args = tokenize(t, tc.line)
		}
		ch, msg, ok := parseChatArgs(args)
		if ok != tc.wantOK {
			t.Errorf("parseChatArgs(%q): ok=%v, want %v", tc.line, ok, tc.wantOK)
			continue
		}
		if ok && (ch != tc.wantCh || msg != tc.wantMsg) {
			t.Errorf("parseChatArgs(%q): got (%d, %q), want (%d, %q)",
				tc.line, ch, msg, tc.wantCh, tc.wantMsg)
		}
	}
}

// ---------------------------------------------------------------------------
// parseXYCoords
// ---------------------------------------------------------------------------

func TestParseXYCoords(t *testing.T) {
	tests := []struct {
		line string
		want [][2]float32
	}{
		{"", nil},
		{"[0.5,0.5]", [][2]float32{{0.5, 0.5}}},
		{"[0.1,0.2] [0.3,0.4]", [][2]float32{{0.1, 0.2}, {0.3, 0.4}}},
		{"notabracket", nil}, // stops at first non-'[' token
	}
	for _, tc := range tests {
		var tokens []Token
		if tc.line != "" {
			tokens = tokenize(t, tc.line)
		}
		got := parseXYCoords(tokens)
		if len(got) != len(tc.want) {
			t.Errorf("parseXYCoords(%q): got %v, want %v", tc.line, got, tc.want)
			continue
		}
		for i, g := range got {
			if g != tc.want[i] {
				t.Errorf("parseXYCoords(%q)[%d]: got %v, want %v", tc.line, i, g, tc.want[i])
			}
		}
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: missing-argument / usage-message paths
// ---------------------------------------------------------------------------

// TestProcessCommandUsageErrors verifies that every command with missing or
// bad arguments prints a usage message and returns true (continues).
func TestProcessCommandUsageErrors(t *testing.T) {
	p := cliBox("Obj", Vector{128, 128, 20})
	objects := []*Object{p.Object}

	tests := []struct {
		name  string
		line  string
		setup func(*CLIState)
	}{
		{"avatar no args", "avatar", nil},
		{"default no args", "default", nil},
		{"touch no target", "touch", func(s *CLIState) { s.Default = nil }},
		{"say no args", "say", nil},
		{"say missing msg", "say 0", nil},
		{"whisper no args", "whisper", nil},
		{"shout no args", "shout", nil},
		{"region-say no args", "region-say", nil},
		{"sayto no target", "sayto 1 hi", func(s *CLIState) { s.Default = nil }},
		{"sayto bad args", "sayto notint", func(s *CLIState) { s.Default = p }},
		{"file no args", "file", nil},
		{"file bad path", "file /no/such/path/xx.elslsim", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			state := cliState(objects)
			if tc.setup != nil {
				tc.setup(state)
			}
			if !ProcessCommand(tokenize(t, tc.line), state) {
				t.Errorf("%q: expected true (continue), got false", tc.line)
			}
		})
	}
}

// TestProcessCommandObjectNameOnly verifies that a line containing only a
// known prim name (no command following it) returns true and does not panic.
func TestProcessCommandObjectNameOnly(t *testing.T) {
	p := cliBox("Alpha", Vector{128, 128, 20})
	objects := []*Object{p.Object}
	state := cliState(objects)
	if !ProcessCommand(tokenize(t, "Alpha"), state) {
		t.Error("object-name-only line should return true (continue)")
	}
}

// TestProcessCommandErrorToken verifies that a token carrying an error (e.g.
// an EOF token) in the command position returns true and does not panic.
func TestProcessCommandErrorToken(t *testing.T) {
	state := cliState(nil)
	if !ProcessCommand([]Token{{err: io.EOF}}, state) {
		t.Error("error token as command should return true (continue)")
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: sayto using Default (no OBJECT prefix)
// ---------------------------------------------------------------------------

func TestProcessCommandSayToDefault(t *testing.T) {
	target := cliBox("Target", Vector{0, 0, 0})
	var buf bytes.Buffer
	sim := cliParseSim(t, listenSrc, target, &buf)
	objects := []*Object{target.Object}
	sim.World = NewWorld(objects...)

	state := cliState(objects)
	state.Default = target
	// No OBJECT prefix -- should fall back to state.Default.
	ProcessCommand(tokenize(t, "sayto 1 via-default"), state) //nolint:errcheck
	sim.DrainPending()

	if !strings.Contains(buf.String(), "heard:via-default") {
		t.Errorf("sayto via Default did not deliver; output: %q", buf.String())
	}
}

// ---------------------------------------------------------------------------
// parseChatArgs: error token in message position
// ---------------------------------------------------------------------------

// TestParseChatArgsErrorToken verifies that an error token mid-message causes
// the loop to break; the successfully scanned parts are still returned.
func TestParseChatArgsErrorToken(t *testing.T) {
	args := []Token{{s: "7"}, {s: "hello"}, {err: io.EOF}}
	ch, msg, ok := parseChatArgs(args)
	if !ok {
		t.Fatal("parseChatArgs: expected ok=true")
	}
	if ch != 7 || msg != "hello" {
		t.Errorf("got (%d, %q), want (7, %q)", ch, msg, "hello")
	}
}

// ---------------------------------------------------------------------------
// Interactive: non-EOF read error
// ---------------------------------------------------------------------------

// errReader returns a non-EOF error on every Read, exercising the
// Interactive path that propagates unexpected reader errors.
type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, fmt.Errorf("injected read error") }

func TestInteractiveReadError(t *testing.T) {
	err := Interactive(errReader{}, "", func([]Token) bool { return true })
	if err == nil {
		t.Fatal("expected non-nil error from Interactive")
	}
	if err == io.EOF {
		t.Errorf("expected non-EOF error, got EOF")
	}
}

// ---------------------------------------------------------------------------
// primTypeName
// ---------------------------------------------------------------------------

// TestPrimTypeName verifies that every PrimType* constant maps to the
// expected world-JSON string, and that an unknown value yields "unknown".
func TestPrimTypeName(t *testing.T) {
	tests := []struct {
		t    int
		want string
	}{
		{PrimTypeBox, "box"},
		{PrimTypeCylinder, "cylinder"},
		{PrimTypePrism, "prism"},
		{PrimTypeSphere, "sphere"},
		{PrimTypeTorus, "torus"},
		{PrimTypeTube, "tube"},
		{PrimTypeRing, "ring"},
		{PrimTypeSculpt, "sculpt"},
		{-1, "unknown"},
	}
	for _, tc := range tests {
		if got := primTypeName(tc.t); got != tc.want {
			t.Errorf("primTypeName(%d) = %q, want %q", tc.t, got, tc.want)
		}
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: file -- Interactive read error propagation
// ---------------------------------------------------------------------------

// TestProcessCommandFileReadError verifies that when Interactive returns a
// non-EOF error (triggered by reading from a directory fd), the file command
// prints the error to stderr and returns true (continues).
func TestProcessCommandFileReadError(t *testing.T) {
	state := cliState(nil)
	// os.Open on a directory succeeds; Read on a directory fd returns EISDIR,
	// which is non-nil and non-EOF, exercising the error-log branch.
	dir := t.TempDir()
	if !ProcessCommand(tokenize(t, "file "+dir), state) {
		t.Error("file with read error should return true (continue)")
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: touch -- detected-event context (Category G)
// ---------------------------------------------------------------------------

// TestProcessCommandTouchDetected verifies that the touch command drives the
// llDetected* family: the CLI avatar is the toucher and the optional face plus
// [s,t] coordinate flow through to llDetectedTouchFace / llDetectedTouchST.
func TestProcessCommandTouchDetected(t *testing.T) {
	src := `default {
		touch_start(integer n) {
			llOwnerSay((string)n + "|" + llDetectedKey(0) + "|" + llDetectedName(0) +
				"|" + (string)llDetectedType(0) + "|" + (string)llDetectedTouchFace(0) +
				"|" + (string)llDetectedTouchST(0));
		}
	}`
	buf := &bytes.Buffer{}
	box := cliBox("Box", Vector{128, 128, 25})
	sim := cliParseSim(t, src, box, buf)
	state := cliState([]*Object{box.Object})

	if !ProcessCommand(tokenize(t, "touch 2 [0.1,0.2]"), state) {
		t.Fatal("touch command should continue")
	}
	sim.DrainPending()

	got := strings.TrimSpace(buf.String())
	want := "1|" + state.AvatarID + "|" + state.AvatarName +
		"|1|2|<0.10000, 0.20000, 0.00000>"
	if got != want {
		t.Errorf("touch detected: got %q, want %q", got, want)
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: create -- spawn a 0.5 cube into the world (Category E)
// ---------------------------------------------------------------------------

func TestProcessCommandCreate(t *testing.T) {
	state := cliState(nil) // cliState wraps an (empty) World registry
	if !ProcessCommand(tokenize(t, "create MyCube 130 128 25"), state) {
		t.Fatal("create command should continue")
	}
	p := state.World.FindPrim("MyCube")
	if p == nil {
		t.Fatal("create should register MyCube in the world")
	}
	b := p.Base()
	if b.Size != (Vector{0.5, 0.5, 0.5}) {
		t.Errorf("created cube size = %v, want <0.5,0.5,0.5>", b.Size)
	}
	if b.Pos != (Vector{130, 128, 25}) {
		t.Errorf("created cube pos = %v, want <130,128,25>", b.Pos)
	}
	if b.Owner != state.AvatarID {
		t.Errorf("created cube owner = %q, want avatar %q", b.Owner, state.AvatarID)
	}
	if state.Default != p {
		t.Error("create should set the new cube as the default target")
	}
}

func TestProcessCommandCreateNoArgs(t *testing.T) {
	state := cliState(nil)
	// Missing name: reports usage, continues, registers nothing.
	if !ProcessCommand(tokenize(t, "create"), state) {
		t.Fatal("create with no args should continue")
	}
	if len(state.World.Objects()) != 0 {
		t.Errorf("create with no args should register nothing, got %d", len(state.World.Objects()))
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: reply -- answer a dialog/text box (Category H)
// ---------------------------------------------------------------------------

func TestProcessCommandReply(t *testing.T) {
	const avatar = "cccc1111-0000-0000-0000-000000000001"
	src := `default {
		state_entry() {
			llListen(9, "", "", "");
			llDialog("` + avatar + `", "?", ["A", "B"], 9);
		}
		listen(integer ch, string nm, key id, string msg) { llOwnerSay("got:" + msg); }
	}`
	result := script.New(nil).Parse(os.Stdout, "test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		t.Fatal("parse failed")
	}
	box := cliBox("Obj", Vector{128, 128, 20})
	world := NewWorld(box.Object)
	world.AddAgent(NewAgent(avatar, "Replier", cliOrigin))

	var buf bytes.Buffer
	sim := New(result.Script, box, &buf)
	sim.World = world
	box.Base().Scripts = []*Sim{sim}
	sim.Drain("default") // opens the dialog + registers the listen

	state := &CLIState{AvatarID: avatar, AvatarName: "Replier", Default: box, World: world}
	if !ProcessCommand(tokenize(t, "reply A"), state) {
		t.Fatal("reply command should continue")
	}
	sim.DrainPending()

	if got := buf.String(); !strings.Contains(got, "got:A") {
		t.Errorf("expected the script to receive button A as a listen, got %q", got)
	}
}

// ---------------------------------------------------------------------------
// ProcessCommand: create / link / script / save round-trip
// ---------------------------------------------------------------------------

func TestProcessCommandSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	scriptPath := dir + "/hello.lsl"
	if err := os.WriteFile(scriptPath, []byte(`default { state_entry() { llOwnerSay("hi"); } }`), 0o644); err != nil {
		t.Fatal(err)
	}
	worldPath := dir + "/world.json"

	var buf bytes.Buffer
	state := cliState(nil) // empty world
	state.Out = &buf
	state.World.SetOutput(&buf)
	state.World.SetLoader(func(name string, src []byte) *script.Script {
		r := script.New(nil).Parse(os.Stdout, name, src)
		if r.Fatal || r.Script == nil || r.Script.Failed {
			return nil
		}
		return r.Script
	})

	run := func(line string) {
		if !ProcessCommand(tokenize(t, line), state) {
			t.Fatalf("command %q returned quit", line)
		}
	}
	run("create Box1 128 128 25")
	run("create Box2 129 128 25")
	run("link Box1 Box2")
	run(`script Box1 hello.lsl ` + scriptPath)
	state.World.DrainAll() // sync world: run the freshly started script's state_entry
	run("save " + worldPath)

	// The script started and produced output.
	if !strings.Contains(buf.String(), "hi") {
		t.Errorf("script should have run, output %q", buf.String())
	}
	// Link merged Box2 into Box1's object.
	if n := len(state.World.Objects()); n != 1 {
		t.Fatalf("after link, world should hold 1 object, got %d", n)
	}

	// Reload the saved world and verify the structure round-tripped.
	objs, raw, err := LoadObjectsFull(worldPath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(objs) != 1 || len(objs[0].Prims) != 2 {
		t.Fatalf("reloaded world: want 1 object of 2 prims, got %d objects", len(objs))
	}
	if objs[0].Prims[0].Base().Name != "Box1" || objs[0].Prims[1].Base().Name != "Box2" {
		t.Errorf("reloaded prim order = %v", primNamesOf(objs[0]))
	}
	// The script inventory item survived with its file path.
	inv := raw[0].Prims[0].Inventory
	if len(inv) != 1 || inv[0].Name != "hello.lsl" || inv[0].Type != "script" || inv[0].Data != scriptPath {
		t.Errorf("saved inventory = %+v", inv)
	}
}

// TestProcessCommandSaveAvatarRoundTrip verifies that "save" persists avatars
// and their inventory (and object linkset data), and that LoadWorld restores
// them.
func TestProcessCommandSaveAvatarRoundTrip(t *testing.T) {
	dir := t.TempDir()
	worldPath := dir + "/world.json"

	box := cliBox("Alpha", Vector{128, 128, 25})
	box.Object.LinksetData = map[string]LinksetEntry{
		"open":   {Value: "true"},
		"secret": {Value: "42", Pass: "pw"},
	}
	state := cliState([]*Object{box.Object})
	state.World.AddAgent(NewAgent(state.AvatarID, state.AvatarName, cliOrigin))
	var buf bytes.Buffer
	state.Out = &buf

	run := func(line string) {
		if !ProcessCommand(tokenize(t, line), state) {
			t.Fatalf("command %q returned quit", line)
		}
	}
	run("asset me animation Wave wave-uuid")
	run("save " + worldPath)
	if !strings.Contains(buf.String(), "1 avatar(s)") {
		t.Errorf("save output should mention the avatar: %q", buf.String())
	}

	objs, agents, err := LoadWorld(worldPath)
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}
	// Object linkset data round-trips, including the protection password.
	if len(objs) != 1 {
		t.Fatalf("want 1 object, got %d", len(objs))
	}
	ld := objs[0].LinksetData
	if ld["open"].Value != "true" || ld["secret"].Value != "42" || ld["secret"].Pass != "pw" {
		t.Errorf("linkset data did not round-trip: %+v", ld)
	}
	// The avatar and its inventory round-trip.
	if len(agents) != 1 {
		t.Fatalf("want 1 avatar, got %d", len(agents))
	}
	a := agents[0]
	if a.UUID != state.AvatarID || a.Name != state.AvatarName {
		t.Errorf("avatar identity = %q/%q", a.UUID, a.Name)
	}
	if len(a.Inventory) != 1 || a.Inventory[0].Name != "Wave" ||
		a.Inventory[0].Type != InventoryAnimation || a.Inventory[0].UUID != "wave-uuid" {
		t.Errorf("avatar inventory = %+v", a.Inventory)
	}
}

// TestParseWorldLegacyArray verifies that the legacy bare-array world format
// (no avatars) still loads.
func TestParseWorldLegacyArray(t *testing.T) {
	legacy := `[{"prims":[{"type":"box","name":"Alpha","uuid":"u-1"}]}]`
	objs, agents, err := ParseWorld([]byte(legacy))
	if err != nil {
		t.Fatalf("ParseWorld(legacy): %v", err)
	}
	if len(objs) != 1 || objs[0].Prims[0].Base().Name != "Alpha" {
		t.Errorf("legacy objects = %+v", objs)
	}
	if len(agents) != 0 {
		t.Errorf("legacy array should have no agents, got %d", len(agents))
	}
}

func primNamesOf(obj *Object) []string {
	out := make([]string, len(obj.Prims))
	for i, p := range obj.Prims {
		out[i] = p.Base().Name
	}
	return out
}

// ---------------------------------------------------------------------------
// ProcessCommand: copy / embed / asset / notecard
// ---------------------------------------------------------------------------

func TestProcessCommandCopy(t *testing.T) {
	box := cliBox("Alpha", Vector{128, 128, 25})
	box.Inventory = []InventoryItem{newInventoryItem("Readme", InventoryNotecard, "hi", "owner")}
	state := cliState([]*Object{box.Object})

	if !ProcessCommand(tokenize(t, "copy Alpha Beta 130 128 25"), state) {
		t.Fatal("copy returned quit")
	}
	objs := state.World.Objects()
	if len(objs) != 2 {
		t.Fatalf("after copy, want 2 objects, got %d", len(objs))
	}
	clone := state.World.FindPrim("Beta")
	if clone == nil {
		t.Fatal("clone Beta not found")
	}
	cb := clone.Base()
	if cb.UUID == box.UUID {
		t.Error("clone must have a fresh prim UUID")
	}
	if cb.Pos != (Vector{130, 128, 25}) {
		t.Errorf("clone position = %v, want <130,128,25>", cb.Pos)
	}
	if cb.Owner != state.AvatarID {
		t.Errorf("clone owner = %q, want avatar %q", cb.Owner, state.AvatarID)
	}
	// Inventory is duplicated with a fresh item UUID but the same content.
	if len(cb.Inventory) != 1 || cb.Inventory[0].Name != "Readme" || cb.Inventory[0].Data != "hi" {
		t.Fatalf("clone inventory = %+v", cb.Inventory)
	}
	if cb.Inventory[0].UUID == box.Inventory[0].UUID {
		t.Error("clone inventory item must have a fresh UUID")
	}
	// The default target is updated to the clone.
	if state.Default != clone {
		t.Error("copy should set the clone as the default target")
	}
}

func TestProcessCommandNotecardOnPrim(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/note.txt"
	if err := os.WriteFile(path, []byte("line one\nline two"), 0o644); err != nil {
		t.Fatal(err)
	}
	box := cliBox("Alpha", Vector{128, 128, 25})
	state := cliState([]*Object{box.Object})

	if !ProcessCommand(tokenize(t, "notecard Alpha Notes "+path), state) {
		t.Fatal("notecard returned quit")
	}
	if len(box.Inventory) != 1 {
		t.Fatalf("want 1 inventory item, got %d", len(box.Inventory))
	}
	it := box.Inventory[0]
	if it.Name != "Notes" || it.Type != InventoryNotecard || it.Data != "line one\nline two" {
		t.Errorf("notecard item = %+v", it)
	}
}

func TestProcessCommandNotecardOnAvatar(t *testing.T) {
	state := cliState(nil)
	state.World.AddAgent(NewAgent(state.AvatarID, state.AvatarName, cliOrigin))

	if !ProcessCommand(tokenize(t, "notecard me MyNotes"), state) {
		t.Fatal("notecard returned quit")
	}
	a := state.World.FindAgent(state.AvatarID)
	if a == nil {
		t.Fatal("avatar not registered")
	}
	if len(a.Inventory) != 1 || a.Inventory[0].Name != "MyNotes" || a.Inventory[0].Type != InventoryNotecard {
		t.Errorf("avatar inventory = %+v", a.Inventory)
	}
}

func TestProcessCommandEmbed(t *testing.T) {
	src := cliBox("Source", Vector{128, 128, 25})
	dst := cliBox("Holder", Vector{129, 128, 25})
	state := cliState([]*Object{src.Object, dst.Object})

	if !ProcessCommand(tokenize(t, "embed Holder Source"), state) {
		t.Fatal("embed returned quit")
	}
	if len(dst.Inventory) != 1 {
		t.Fatalf("want 1 inventory item, got %d", len(dst.Inventory))
	}
	it := dst.Inventory[0]
	if it.Type != InventoryObject || it.Name != "Source" {
		t.Fatalf("embedded item = %+v", it)
	}
	// The stored Data must parse back into a one-prim object named Source.
	objs, err := ParseObjects([]byte(it.Data))
	if err != nil || len(objs) != 1 || len(objs[0].Prims) != 1 {
		t.Fatalf("embedded data did not round-trip: err=%v objs=%d", err, len(objs))
	}
	if objs[0].Prims[0].Base().Name != "Source" {
		t.Errorf("embedded root name = %q", objs[0].Prims[0].Base().Name)
	}
}

func TestProcessCommandAsset(t *testing.T) {
	box := cliBox("Alpha", Vector{128, 128, 25})
	state := cliState([]*Object{box.Object})

	if !ProcessCommand(tokenize(t, "asset Alpha texture Logo abcd-1234"), state) {
		t.Fatal("asset returned quit")
	}
	if len(box.Inventory) != 1 {
		t.Fatalf("want 1 inventory item, got %d", len(box.Inventory))
	}
	it := box.Inventory[0]
	if it.Type != InventoryTexture || it.Name != "Logo" || it.UUID != "abcd-1234" {
		t.Errorf("asset item = %+v", it)
	}

	// An unknown type is reported and adds nothing.
	if !ProcessCommand(tokenize(t, "asset Alpha bogus Thing"), state) {
		t.Fatal("asset returned quit")
	}
	if len(box.Inventory) != 1 {
		t.Errorf("unknown type should not add an item, inventory = %+v", box.Inventory)
	}
}

func TestProcessCommandInventory(t *testing.T) {
	box := cliBox("Alpha", Vector{128, 128, 25})
	box.Inventory = []InventoryItem{
		newInventoryItem("Readme", InventoryNotecard, "hi", "owner"),
		{Name: "Logo", Type: InventoryTexture, UUID: "tex-0001"},
		{Name: "Beep", Type: InventorySound, UUID: "snd-0002"},
	}
	state := cliState([]*Object{box.Object})
	var buf bytes.Buffer
	state.Out = &buf

	// Listing the named prim shows every item with index, type, name, UUID.
	if !ProcessCommand(tokenize(t, "inventory Alpha"), state) {
		t.Fatal("inventory returned quit")
	}
	out := buf.String()
	for _, want := range []string{"0: notecard Readme", "1: texture Logo (tex-0001)", "2: sound Beep (snd-0002)"} {
		if !strings.Contains(out, want) {
			t.Errorf("inventory output missing %q\n%s", want, out)
		}
	}

	// A TYPE filter restricts the listing to that type only.
	buf.Reset()
	if !ProcessCommand(tokenize(t, "inventory Alpha texture"), state) {
		t.Fatal("inventory returned quit")
	}
	out = buf.String()
	if !strings.Contains(out, "Logo") || strings.Contains(out, "Readme") || strings.Contains(out, "Beep") {
		t.Errorf("type-filtered inventory wrong:\n%s", out)
	}

	// An empty inventory reports the label, not a blank listing.
	empty := cliBox("Beta", Vector{130, 128, 25})
	state.World.Add(empty.Object)
	buf.Reset()
	if !ProcessCommand(tokenize(t, "inventory Beta"), state) {
		t.Fatal("inventory returned quit")
	}
	if !strings.Contains(buf.String(), "Beta: no inventory items") {
		t.Errorf("empty inventory output = %q", buf.String())
	}
}

func TestProcessCommandInventoryAvatar(t *testing.T) {
	state := cliState(nil)
	state.World.AddAgent(NewAgent(state.AvatarID, state.AvatarName, cliOrigin))
	var buf bytes.Buffer
	state.Out = &buf

	if !ProcessCommand(tokenize(t, "asset me animation Wave wave-uuid"), state) {
		t.Fatal("asset returned quit")
	}
	buf.Reset()
	if !ProcessCommand(tokenize(t, "inventory me"), state) {
		t.Fatal("inventory returned quit")
	}
	if !strings.Contains(buf.String(), "0: animation Wave (wave-uuid)") {
		t.Errorf("avatar inventory output = %q", buf.String())
	}
}
