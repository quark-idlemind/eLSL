package script

// Code-review verification tests for CodeReview.md Group 1 (generators) and
// Group 4 (scoping, $NaN, cost and memory models).  Each test asserts the
// behaviour the review says is CORRECT.  A test that fails the way the review
// describes is parked with t.Skip("CONFIRMED ...") as its first statement; the
// assertion code below the skip is left intact so deleting the skip arms it.
//
// Run with:  go test -run '^TestReviewG1G4' .

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// g1g4Parse parses src and returns the result.  opt=false adds no-optimize.
func g1g4Parse(t *testing.T, src string, pragmas ...string) Result {
	t.Helper()
	p := New(nil)
	p.Pragmas = pragmas
	var out bytes.Buffer
	return p.Parse(&out, "test.lsl", []byte(src))
}

func g1g4MustParse(t *testing.T, src string, pragmas ...string) *Script {
	t.Helper()
	r := g1g4Parse(t, src, pragmas...)
	if r.Fatal || r.Script == nil || len(r.Errors) > 0 {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	return r.Script
}

// ---------------------------------------------------------------- Group 1

// G1.1: the generated slice arm of Replace(old, nil) must delete the element
// without panicking.  It caches ln before the loop and neither decrements it
// nor revisits i, so deleting any element but the last runs off the end.
func TestReviewG1G4_G1_1_BlockReplaceNilDeletes(t *testing.T) {
	t.Skip("CONFIRMED G1.1: Block.Replace(mid, nil) panics index out of range [2] with length 2 (latent: no caller passes nil)")
	a, b, c := &Return{}, &Return{}, &Return{}
	blk := &Block{Statements: []Statement{a, b, c}}
	var ok bool
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Block.Replace(b, nil) panicked: %v", r)
			}
		}()
		ok = blk.Replace(b, nil)
	}()
	if !ok || len(blk.Statements) != 2 || blk.Statements[0] != a || blk.Statements[1] != c {
		t.Fatalf("Replace(b, nil) = %v, Statements = %v; want true, [a c]", ok, blk.Statements)
	}
}

// G1.1 corollary: two adjacent matches must both go (the review's "skips the
// element shifted into index i").
func TestReviewG1G4_G1_1_BlockReplaceNilAdjacent(t *testing.T) {
	t.Skip("CONFIRMED G1.1: deleting two adjacent matches panics (same cached-ln defect)")
	a, b := &Return{}, &Return{}
	blk := &Block{Statements: []Statement{a, b, b}}
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("Block.Replace(b, nil) panicked: %v", r)
			}
		}()
		blk.Replace(b, nil)
	}()
	if len(blk.Statements) != 1 || blk.Statements[0] != a {
		t.Fatalf("Statements = %v, want [a]", blk.Statements)
	}
}

// G1.2: Replace(old, nil) on a single-node field should clear it and report
// success, consistently with the slice arm's delete.
func TestReviewG1G4_G1_2_ReplaceElemNilClears(t *testing.T) {
	t.Skip("CONFIRMED G1.2: Return.Replace(expr, nil) returns false and leaves Expr set (latent: no caller passes nil)")
	e := &IntConstant{Val: 1}
	r := &Return{Expr: e}
	ok := r.Replace(e, nil)
	if !ok || r.Expr != nil {
		t.Fatalf("Replace(e, nil) = %v, Expr = %v; want true, nil", ok, r.Expr)
	}
}

// g1g4RunGenerator runs a COPY of generators/generate/generate.go over a fake
// AllTypes (types embedding a script node type under a lower-case alias, so
// they implement Node but contribute no exported child field), and returns
// the generated text.  The real generator and its inputs are not touched.
func g1g4RunGenerator(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile("generators/generate/generate.go")
	if err != nil {
		t.Fatal(err)
	}
	const orig = "reflect.TypeOf(script.AllTypes{})"
	if !bytes.Contains(src, []byte(orig)) {
		t.Fatalf("generator no longer contains %q", orig)
	}
	src = bytes.Replace(src, []byte(orig), []byte("reflect.TypeOf(fakeAll{})"), 1)
	dir := t.TempDir()
	fake := `package main

import "github.com/quark-idlemind/elsl/script"

type intConstant = script.IntConstant

// G1.3.1: a LEAF node type with Skip and no WalkCount.
type LeafSkip struct {
	*intConstant
	X int
}

func (*LeafSkip) Skip() bool { return true }

// G1.3.2: a map field.
type WithMap struct {
	*intConstant
	M map[string]int
	E script.Expression
}

// G1.3.3: a value slice.
type WithNames struct {
	*intConstant
	Names []string
	E     script.Expression
}

// G1.3.4: a map of node slices.
type WithMapSlice struct {
	*intConstant
	MS map[string][]script.Expression
}

// G1.3.5: EmptyWalk with a Node field.
type EmptyWithNode struct {
	*intConstant
	E script.Expression
}

func (*EmptyWithNode) EmptyWalk() {}

type fakeAll struct {
	EmptyWithNode *EmptyWithNode
	LeafSkip      *LeafSkip
	WithMap       *WithMap
	WithMapSlice  *WithMapSlice
	WithNames     *WithNames
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fake.go"), []byte(fake), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", filepath.Join(dir, "main.go"), filepath.Join(dir, "fake.go"))
	cmd.Dir = ".."
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("generator: %v\n%s", err, stderr.String())
	}
	return string(out)
}

// g1g4Func extracts one generated method, from its "func (" header to the next.
func g1g4Func(out, header string) string {
	i := strings.Index(out, header)
	if i < 0 {
		return ""
	}
	rest := out[i:]
	if j := strings.Index(rest[1:], "\nfunc "); j >= 0 {
		return rest[:j+1]
	}
	return rest
}

func TestReviewG1G4_G1_3_GeneratorGaps(t *testing.T) {
	out := g1g4RunGenerator(t)

	// G1.3.1: a leaf type implementing Skip gets no Skip() check in Walk.
	t.Run("G1.3.1 leaf Skip honoured by Walk", func(t *testing.T) {
		t.Skip("CONFIRMED G1.3.1: generated Walk for a leaf Skip type is the one-liner wf(n, chain, LeafNode); latent, no such real type")
		w := g1g4Func(out, "func (n *LeafSkip) Walk(")
		if w == "" {
			w = g1g4Func(out, "func (*LeafSkip) Walk(")
		}
		if !strings.Contains(w, "Skip()") {
			t.Errorf("LeafSkip.Walk does not consult Skip():\n%s", w)
		}
	})

	// G1.3.2: Clone copies a map field by reference.
	t.Run("G1.3.2 Clone deep-copies maps", func(t *testing.T) {
		t.Skip("CONFIRMED G1.3.2: generated Clone emits `M: n.M` (shared map)")
		c := g1g4Func(out, "func (n *WithMap) Clone(")
		if strings.Contains(c, "M: n.M,") || strings.Contains(c, "M:            n.M,") {
			t.Errorf("WithMap.Clone shares the map:\n%s", c)
		}
	})

	// G1.3.3: Compare skips a value slice.
	t.Run("G1.3.3 Compare covers value slices", func(t *testing.T) {
		t.Skip("CONFIRMED G1.3.3: generated Compare never mentions a []string field")
		c := g1g4Func(out, "func (n *WithNames) Compare(")
		if !strings.Contains(c, "n.Names") {
			t.Errorf("WithNames.Compare ignores Names:\n%s", c)
		}
	})

	// G1.3.4: map-of-slices Walk ranges over the map directly.
	t.Run("G1.3.4 map-of-slices Walk is ordered", func(t *testing.T) {
		t.Skip("CONFIRMED G1.3.4: generated Walk is `for _, value := range n.MS` (random order); latent, no real map-of-Node-slice field")
		w := g1g4Func(out, "func (n *WithMapSlice) Walk(")
		if strings.Contains(w, "range n.MS {") {
			t.Errorf("WithMapSlice.Walk iterates the map in Go's random order:\n%s", w)
		}
	})

	// G1.3.5: an EmptyWalk type with a Node field gets a no-op Replace.
	t.Run("G1.3.5 EmptyWalk still gets a real Replace", func(t *testing.T) {
		t.Skip("CONFIRMED G1.3.5: generated Replace is `return false` for an EmptyWalk type with Node fields")
		r := g1g4Func(out, "func (*EmptyWithNode) Replace(")
		if r != "" && strings.Contains(r, "return false }") {
			t.Errorf("EmptyWithNode.Replace is a no-op:\n%s", r)
		}
	})
}

// The real AST is not reachable by G1.3.1/3/4: pin that, so a new type that
// WOULD expose the gap shows up here.
func TestReviewG1G4_G1_3_RealTypesAvoidLatentGaps(t *testing.T) {
	g1g4CheckRealTypes(t)
}

// G1.3.2 on the real tree: Script.Clone shares Structs/Instances/badStructs.
func TestReviewG1G4_G1_3_2_ScriptCloneSharesMaps(t *testing.T) {
	t.Skip("CONFIRMED G1.3.2: Script.Clone shares its maps; writing the clone's Instances writes the original's (latent: Script.Clone has no caller)")
	s := &Script{Instances: map[string]bool{}, Structs: map[string]*Struct{}, badStructs: map[string]bool{}}
	c := s.Clone().(*Script)
	c.Instances["x"] = true
	c.Structs["S"] = &Struct{Name: "S"}
	c.badStructs["B"] = true
	if len(s.Instances) != 0 || len(s.Structs) != 0 || len(s.badStructs) != 0 {
		t.Fatalf("mutating the clone's maps mutated the original: %v %v %v", s.Instances, s.Structs, s.badStructs)
	}
}

// G1.3.5 on the real tree: EventDecl/Struct/Stencil hold Node fields but
// Replace is a constant false.
func TestReviewG1G4_G1_3_5_EventDeclReplace(t *testing.T) {
	t.Skip("CONFIRMED G1.3.5: EventDecl.Replace(param, v) returns false and leaves Parameters unchanged (latent: Walk never descends, so nothing Replaces there)")
	p, q := &Variable{Name: "a"}, &Variable{Name: "b"}
	e := &EventDecl{Name: "ev", Parameters: []*Variable{p}}
	if !e.Replace(p, q) || e.Parameters[0] != q {
		t.Fatalf("EventDecl.Replace failed: %v", e.Parameters)
	}
}

// G1.4: the text-based generators exit 0 with truncated output when a
// delimiter is missing, and treat a non-struct `type` whose line mentions
// "struct" as a struct.
func g1g4RunTextGen(t *testing.T, gen string, stdin string, args ...string) (string, error) {
	t.Helper()
	cmdArgs := append([]string{"run", gen}, args...)
	cmd := exec.Command("go", cmdArgs...)
	cmd.Stdin = strings.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil && stderr.Len() > 0 && !strings.Contains(stderr.String(), "exit status") {
		t.Logf("stderr: %s", stderr.String())
	}
	return string(out), err
}

func TestReviewG1G4_G1_4_TypesGenNoTrailingNewline(t *testing.T) {
	t.Skip("CONFIRMED G1.4: types --list on input whose last line is `type Foo struct{ A int }` with no newline exits 0 and emits no AllTypes")
	out, err := g1g4RunTextGen(t, "./generators/types", "package script\n\ntype Foo struct{ A int }", "--list")
	if err == nil && !strings.Contains(out, "AllTypes") {
		t.Fatalf("exit 0 with truncated output (no AllTypes):\n%s", out)
	}
}

func TestReviewG1G4_G1_4_TypesGenTruncatedBlock(t *testing.T) {
	t.Skip("CONFIRMED G1.4: types (full mode) on a struct block closed by `}` at EOF exits 0 and emits no AllTypes")
	out, err := g1g4RunTextGen(t, "./generators/types", "package script\n\ntype Foo struct {\n\tA int\n}")
	if err == nil && !strings.Contains(out, "AllTypes") {
		t.Fatalf("exit 0 with truncated output (no AllTypes):\n%s", out)
	}
}

func TestReviewG1G4_G1_4_TypesGenStructInComment(t *testing.T) {
	t.Skip("CONFIRMED G1.4: `type Kind int // not a struct` lands in AllTypes")
	out, err := g1g4RunTextGen(t, "./generators/types",
		"package script\n\ntype Kind int // not a struct\n\ntype Foo struct {\n\tA int\n}\n", "--list")
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}
	if strings.Contains(out, "Kind *Kind") {
		t.Fatalf("non-struct type listed in AllTypes:\n%s", out)
	}
}

func TestReviewG1G4_G1_4_FakeGenNoTrailingNewline(t *testing.T) {
	t.Skip("CONFIRMED G1.4: fake on input whose last line is a struct type with no newline exits 0 and emits no stubs")
	out, err := g1g4RunTextGen(t, "./generators/fake", "package script\n\ntype Foo struct{ A int }")
	if err == nil && !strings.Contains(out, "func (*Foo) Walk") {
		t.Fatalf("exit 0 with truncated output (no Foo stubs):\n%s", out)
	}
}

func TestReviewG1G4_G1_4_FakeGenStructInComment(t *testing.T) {
	t.Skip("CONFIRMED G1.4: fake emits Node stubs for `type Kind int // not a struct`")
	out, err := g1g4RunTextGen(t, "./generators/fake",
		"package script\n\ntype Kind int // not a struct\n\ntype Foo struct {\n\tA int\n}\n")
	if err != nil {
		t.Fatalf("generator failed: %v", err)
	}
	if strings.Contains(out, "func (*Kind) Walk") {
		t.Fatalf("stubs emitted for a non-struct type:\n%s", out)
	}
}

// G1.5: a blank line in NoSideEffect.txt silently drops every later entry.
// Runs a COPY of side-effect.sh in a temp dir over modified COPIES of the two
// lists.
func TestReviewG1G4_G1_5_SideEffectBlankLine(t *testing.T) {
	t.Skip("CONFIRMED G1.5: a blank line in NoSideEffect.txt drops every later function from the output, exit 0")
	dir := t.TempDir()
	sh, err := os.ReadFile("side-effect.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "side-effect.sh"), sh, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "NoSideEffect.txt"), []byte("llAbs\n\nllFabs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "HasSideEffect.txt"), []byte("llOwnerSay\n\nllSay\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", "side-effect.sh")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("side-effect.sh: %v", err)
	}
	for _, want := range []string{"$noSideEffect(llAbs)", "$noSideEffect(llFabs)", "$hasSideEffect(llOwnerSay)", "$hasSideEffect(llSay)"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("output lacks %s:\n%s", want, out)
		}
	}
}

// ---------------------------------------------------------------- Group 4

// G4.1.1: `$event foo(integer foo);` must be a diagnostic, not a Go panic.
func TestReviewG1G4_G4_1_1_EventParamSameNameNoPanic(t *testing.T) {
	t.Skip("CONFIRMED G4.1.1: panic: interface conversion: script.Expression is *script.Variable, not *script.EventDecl (scope.go newEvent)")
	var r Result
	func() {
		defer func() {
			if p := recover(); p != nil {
				t.Fatalf("parse panicked: %v", p)
			}
		}()
		r = g1g4Parse(t, "$event foo(integer foo);\ndefault { state_entry() { llOwnerSay(\"x\"); } }\n")
	}()
	_ = r
}

// G4.3: a builtin's Function.Source must be the registered Source -- the one
// a call resolves to -- not a detached dummy with a zero Uid.
func TestReviewG1G4_G4_3_BuiltinFunctionSourceIsRegistered(t *testing.T) {
	t.Skip("CONFIRMED G4.3: llOwnerSay's Function.Source != call.Source (zero Uid, nil Scope); no reader found that is affected")
	s := g1g4MustParse(t, "default { state_entry() { llOwnerSay(\"x\"); } }\n", "no-optimize")
	var call *Call
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok && c.Name == "llOwnerSay" {
			call = c
		}
		return true
	})
	if call == nil || call.Source == nil {
		t.Fatal("no resolved llOwnerSay call")
	}
	fn, ok := call.Source.Node.(*Function)
	if !ok {
		t.Fatalf("call.Source.Node is %T", call.Source.Node)
	}
	if fn.Source != call.Source {
		t.Fatalf("fn.Source = %+v (Uid %v, Scope %p), registered = Uid %v Scope %p",
			fn.Source.Name, fn.Source.Uid, fn.Source.Scope, call.Source.Uid, call.Source.Scope)
	}
	if fn.UID() != call.Source.Uid {
		t.Fatalf("fn.UID() = %v, want %v", fn.UID(), call.Source.Uid)
	}
}

// G4.4: newLValue for a $const list/string name must carry LIST/STRING.
func TestReviewG1G4_G4_4_NewLValueConstKind(t *testing.T) {
	t.Skip("CONFIRMED G4.4: the slice LHS LValue for `$const L = [...]` / `$const S = \"...\"` has Type 0 (no visible miscompile: Slice.GetType self-heals)")
	s := g1g4MustParse(t, `$const L = [1, 2, 3];
$const S = "abcdef";
default { state_entry() { llOwnerSay(llList2CSV(L[1:2])); llOwnerSay(S[1:2]); } }
`, "no-optimize")
	_ = s
	// The slice LHS is lowered by Translate even under no-optimize, so call
	// newLValue directly in a scope that can see both consts.
	var yy *yySymType
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok && c.Name == "llOwnerSay" && yy == nil {
			yy = c.YYp()
		}
		return true
	})
	if yy == nil {
		t.Fatal("no call found")
	}
	for name, want := range map[string]KeyWord{"L": LIST, "S": STRING} {
		if lv := yy.newLValue(name); lv.Type != want {
			t.Errorf("newLValue(%s).Type = %v, want %v", name, lv.Type, want)
		}
	}
}

// G4.4 second half: newLValue must not panic on a $const whose shape is nil.
func TestReviewG1G4_G4_4_NewLValueNilConstShape(t *testing.T) {
	t.Skip("CONFIRMED G4.4: newLValue on a $const with nil Value panics (nil c.GetType()); latent, the grammar never builds one")
	s := g1g4MustParse(t, "default { state_entry() { llOwnerSay(\"x\"); } }\n", "no-optimize")
	var yy *yySymType
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok && yy == nil {
			yy = c.YYp()
		}
		return true
	})
	if yy == nil || yy.scope == nil {
		t.Fatal("no call scope")
	}
	yy.scope.Identifiers["zzNilConst"] = &Source{Name: "zzNilConst", Node: &Const{Name: "zzNilConst"}}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("newLValue panicked: %v", r)
		}
	}()
	yy.newLValue("zzNilConst")
}

// G4.5: CILScriptCost should charge a global's name a byte a character.
func TestReviewG1G4_G4_5_GlobalNameCharged(t *testing.T) {
	t.Skip("PARTIAL G4.5: the name is not charged, but DELIBERATELY (commit d616ff2, SLMemoryModel.md); only the in-code comments are stale")
	short := g1g4MustParse(t, "integer a;\ndefault { state_entry() { a = 1; } }\n", "no-optimize").CILScriptCost()
	long := g1g4MustParse(t, "integer aaaaaaaaaaaaaaaaaaaa;\ndefault { state_entry() { aaaaaaaaaaaaaaaaaaaa = 1; } }\n", "no-optimize").CILScriptCost()
	var gs, gl int
	for _, g := range short.Globals {
		if g.Name == "a" {
			gs = g.RuntimeBytes
		}
	}
	for _, g := range long.Globals {
		if g.Name == "aaaaaaaaaaaaaaaaaaaa" {
			gl = g.RuntimeBytes
		}
	}
	if gl-gs != 19 {
		t.Fatalf("global item cost: short %d, long %d; want a difference of 19", gs, gl)
	}
}

// G4.6.1: elided functions and globals.  Walk itself skips an Elided Function
// or VariableDecl (generated Walk: `if n.Elided { return }`), so the full-tree
// walks cannot see them.  REFUTED: kept live.
func TestReviewG1G4_G4_6_1_ElidedFunctionNotCounted(t *testing.T) {
	const src = `vector gv = <1.0, 2.0, 3.0>;
unused(key k) { llSetText("", <1.0, 1.0, 1.0>, 1.0); }
default { state_entry() { llOwnerSay("x"); } }
`
	check := func(t *testing.T, s *Script) {
		t.Helper()
		for _, name := range s.slImports() {
			if name == "llSetText" {
				t.Errorf("slImports counts llSetText from an elided function: %v", s.slImports())
			}
		}
		if got := s.slTypeReg(nil); got != 0 {
			t.Errorf("slTypeReg = %d, want 0 (key/vector only in elided code)", got)
		}
		if got := s.slCallArgs(); got != 1 {
			t.Errorf("slCallArgs = %d, want 1", got)
		}
	}
	// Optimized: the sweep removes both from the tree outright.
	t.Run("optimized", func(t *testing.T) {
		s := g1g4MustParse(t, src)
		n := 0
		for _, g := range s.GlobalElided {
			if e, ok := g.(Elider); ok && e.IsElided() {
				n++
			}
		}
		t.Logf("GlobalElided holds %d elided node(s) of %d; Globals holds %d", n, len(s.GlobalElided), len(s.Globals.Globals))
		check(t, s)
	})
	// Unoptimized, elided by hand in place.
	t.Run("marked in place", func(t *testing.T) {
		s := g1g4MustParse(t, src, "no-optimize")
		for _, g := range s.Globals.Globals {
			if e, ok := g.(Elider); ok {
				e.Elide(true)
			}
		}
		check(t, s)
	})
}

// G4.6.1: an event handler marked `%` whose body is empty prints as nothing,
// but slTypeReg still registers its parameter types.
func TestReviewG1G4_G4_6_1_ElidedEventParamsCounted(t *testing.T) {
	t.Skip("CONFIRMED G4.6.1 (events only): `%listen(integer c, string n, key id, string m) {}` adds 48 to slTypeReg though it emits nothing; unreachable from codesize (standard mode)")
	with := g1g4MustParse(t, "default {\n state_entry() { llOwnerSay(\"x\"); }\n %listen(integer c, string n, key id, string m) { }\n}\n", "no-optimize")
	without := g1g4MustParse(t, "default {\n state_entry() { llOwnerSay(\"x\"); }\n}\n", "no-optimize")
	if a, b := with.slTypeReg(nil), without.slTypeReg(nil); a != b {
		t.Fatalf("slTypeReg with elided listen = %d, without = %d", a, b)
	}
}

// G4.6.1: an unused $const list is walked by slAbsExtras's list-literal scan.
func TestReviewG1G4_G4_6_1_ConstListCounted(t *testing.T) {
	t.Skip("CONFIRMED G4.6.1 ($const only): an unused `$const L = [1, 2];` adds 65 to slAbsExtras under eLSL no-optimize; 0 once optimized, and unreachable from codesize (standard mode)")
	with := g1g4MustParse(t, "$const L = [1, 2];\ndefault { state_entry() { llOwnerSay(\"x\"); } }\n", "no-optimize")
	without := g1g4MustParse(t, "default { state_entry() { llOwnerSay(\"x\"); } }\n", "no-optimize")
	if a, b := with.slAbsExtras(), without.slAbsExtras(); a != b {
		t.Fatalf("slAbsExtras with unused $const list = %d, without = %d", a, b)
	}
}

// G4.6.2: a body of only `return <call>;` has content but no *AStatement, so
// slAbsExtras does not count it as a content-carrying function.  Whether SL
// charges it like one is UNVERIFIABLE here; this pins the classification.
func TestReviewG1G4_G4_6_2_ReturnOnlyBodyIsContent(t *testing.T) {
	t.Skip("CONFIRMED G4.6.2 (code behaviour): `{ return llAbs(a); }` is classed empty by slAbsExtras (16 less than `{ llAbs(a); return 0; }`); SL cost UNVERIFIABLE-HERE")
	ret := g1g4MustParse(t, "integer f(integer a) { return llAbs(a); }\ndefault { state_entry() { llOwnerSay((string)f(1)); } }\n", "standard", "no-optimize")
	stmt := g1g4MustParse(t, "integer f(integer a) { llAbs(a); return 0; }\ndefault { state_entry() { llOwnerSay((string)f(1)); } }\n", "standard", "no-optimize")
	if a, b := ret.slAbsExtras(), stmt.slAbsExtras(); a != b {
		t.Fatalf("slAbsExtras: return-only body %d, statement body %d", a, b)
	}
}

func TestReviewG1G4_G4_6_2_LoopReturnBodyMigrates(t *testing.T) {
	t.Skip("CONFIRMED G4.6.2 (code behaviour): `{ while (a) return; }` migrates but has no AStatement, so slBodyCost charges 0; SL cost UNVERIFIABLE-HERE")
	ret := g1g4MustParse(t, "f(integer a) { while (a) return; }\ndefault { state_entry() { f(1); } }\n", "standard", "no-optimize")
	stmt := g1g4MustParse(t, "f(integer a) { while (a) a--; }\ndefault { state_entry() { f(1); } }\n", "standard", "no-optimize")
	if a, b := ret.slBodyCost(), stmt.slBodyCost(); a != b {
		t.Fatalf("slBodyCost: while/return body %d, while/a-- body %d", a, b)
	}
}

// G4.7: typecastCost on a Typecast with nil Value must not panic.
func TestReviewG1G4_G4_7_TypecastCostNilValue(t *testing.T) {
	t.Skip("CONFIRMED G4.7: typecastCost(&Typecast{Value: nil}) panics nil dereference; latent, the parser never builds one")
	ctx := &cilCostCtx{}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("typecastCost panicked: %v", r)
		}
	}()
	ctx.typecastCost(&Typecast{Type: INTEGER})
}

// G4.7: AddNaNGlobal must add the declaration even if Globals is nil.
func TestReviewG1G4_G4_7_AddNaNGlobalNilGlobals(t *testing.T) {
	t.Skip("CONFIRMED G4.7: AddNaNGlobal returns silently with Globals == nil, so $NaN would read an undeclared global; latent, initScope always creates Globals")
	s := g1g4MustParse(t, "default { state_entry() { llOwnerSay((string)$NaN); } }\n", "no-optimize")
	if s.lexer == nil || s.lexer.nanDecl == nil {
		t.Fatal("no $NaN declaration recorded")
	}
	s.lexer.nanAdded = false
	s.Globals = nil
	s.AddNaNGlobal()
	if s.Globals == nil || len(s.Globals.Globals) == 0 || s.Globals.Globals[0] != Node(s.lexer.nanDecl) {
		t.Fatalf("AddNaNGlobal did nothing with Globals == nil")
	}
}

// g1g4CheckRealTypes asserts that no real AST type exposes the latent
// generator gaps G1.3.1 (leaf Skip type without WalkCount), G1.3.3 (a
// non-special value slice) or G1.3.4 (a map of Node slices).
func g1g4CheckRealTypes(t *testing.T) {
	t.Helper()
	at := reflect.TypeOf(AllTypes{})
	nodeT := reflect.TypeOf((*Node)(nil)).Elem()
	skipT := reflect.TypeOf((*Skip)(nil)).Elem()
	emptyT := reflect.TypeOf((*EmptyWalk)(nil)).Elem()
	specialFields := map[string]bool{"Source": true, "Scope": true, "Elided": true, "lexer": true,
		"parent": true, "yy": true, "Provenance": true, "WalkCount": true}
	for i := 0; i < at.NumField(); i++ {
		sf := at.Field(i)
		tt := sf.Type.Elem()
		hasNode := false
		for j := 0; j < tt.NumField(); j++ {
			f := tt.Field(j)
			ft := f.Type
			if ft.Kind() == reflect.Map {
				if ft.Elem().Kind() == reflect.Slice && ft.Elem().Elem().Implements(nodeT) {
					t.Errorf("G1.3.4 now reachable: %s.%s is %v", sf.Name, f.Name, ft)
				}
				ft = ft.Elem()
			}
			if f.Type.Kind() == reflect.Slice && !specialFields[f.Name] {
				switch f.Type.Elem().Kind() {
				case reflect.Ptr, reflect.Interface:
				default:
					t.Errorf("G1.3.3 now reachable: %s.%s is %v, ignored by Compare", sf.Name, f.Name, f.Type)
				}
			}
			if ft.Kind() == reflect.Slice {
				ft = ft.Elem()
			}
			if c := f.Name[0]; c >= 'A' && c <= 'Z' && ft.Implements(nodeT) {
				hasNode = true
			}
		}
		_, hasWC := tt.FieldByName("WalkCount")
		if sf.Type.Implements(skipT) && !sf.Type.Implements(emptyT) && !hasNode && !hasWC {
			t.Errorf("G1.3.1 now reachable: leaf %s implements Skip but its Walk will not check it", sf.Name)
		}
	}
}
