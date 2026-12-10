package script

// Review slice g2 (CodeReview.md "Group 2"): Go-level tests of internal
// functions.  Each test asserts the CORRECT behaviour; a test that starts with
// t.Skip("CONFIRMED ...") is a confirmed finding held inert.  The .lsl-level
// cases are in test_cases/test-review-g2.
//
//	go test -run '^TestReviewG2' .

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// g2Lex parses src with the bare lexer (no Translate, no optimizer), so the
// tree is what the parser built.
func g2Lex(t *testing.T, src string) *yyLex {
	t.Helper()
	lex := newLexer(io.Discard, "g2.lsl", []byte(src), nil)
	if code := lex.parse(); code != 0 {
		t.Fatalf("fixture parse failed (%d): %v", code, lex.errors)
	}
	return lex
}

func g2FindSlice(t *testing.T, s *Script) *Slice {
	t.Helper()
	var found *Slice
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if sl, ok := n.(*Slice); ok && found == nil {
			found = sl
		}
		return true
	})
	if found == nil {
		t.Fatal("fixture has no *Slice")
	}
	return found
}

func g2Compile(t *testing.T, src string) (Result, string) {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "g2.lsl", []byte(src))
	text := ""
	if r.Script != nil {
		text = r.Script.String()
	}
	return r, text
}

func g2Panics(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	f()
	return ""
}

// ---------------------------------------------------------------------------
// G2.1 / G2.7.4: string-literal slice folding indexes raw escaped bytes.

func TestReviewG2_1_ConstEvalSliceDecodesEscapes(t *testing.T) {
	t.Skip("CONFIRMED G2.1: constEval(\"a\\nb\"[2]) folds to \"n\" (raw escaped byte), not \"b\"")
	lex := g2Lex(t, `default { state_entry() { llOwnerSay("a\nb"[2]); } }`)
	sl := g2FindSlice(t, lex.script)
	sl.GetType()
	got, ok := constEval(sl).(*StringConstant)
	if !ok || got.Val != "b" {
		t.Errorf("constEval(\"a\\nb\"[2]) = %v, want \"b\"", got)
	}
}

func TestReviewG2_7_4_GlobalEvalSliceDecodesEscapes(t *testing.T) {
	t.Skip("CONFIRMED G2.7.4: globalEval(\"a\\nb\"[2]) folds to \"n\" (raw escaped byte), not \"b\"")
	lex := g2Lex(t, `default { state_entry() { llOwnerSay("a\nb"[2]); } }`)
	sl := g2FindSlice(t, lex.script)
	sl.GetType()
	got, ok := globalEval(sl).(*StringConstant)
	if !ok || got.Val != "b" {
		t.Errorf("globalEval(\"a\\nb\"[2]) = %v, want \"b\"", got)
	}
}

func TestReviewG2_7_4_GlobalEvalSliceComputedIndex(t *testing.T) {
	t.Skip("CONFIRMED G2.7.4: globalEval(\"abc\"[1+1]) reports a bogus E2023 instead of evaluating the index")
	lex := g2Lex(t, `default { state_entry() { llOwnerSay("abc"[1 + 1]); } }`)
	sl := g2FindSlice(t, lex.script)
	sl.GetType()
	before := len(lex.errors)
	got := globalEval(sl)
	if len(lex.errors) != before {
		t.Errorf("globalEval reported %v", lex.errors[before:])
	}
	if sc, ok := got.(*StringConstant); !ok || sc.Val != "c" {
		t.Errorf("globalEval(\"abc\"[1+1]) = %v, want \"c\"", got)
	}
}

// G2.7.4 (nil-deref on open slices): REFUTED -- the grammar always fills an
// omitted bound with an IntConstant (0 or -1), so Start/Stop are never nil.
func TestReviewG2_7_4_OpenSliceBoundsAreNeverNil(t *testing.T) {
	for _, e := range []string{`"abc"[1:]`, `"abc"[:1]`} {
		lex := g2Lex(t, `default { state_entry() { llOwnerSay(`+e+`); } }`)
		sl := g2FindSlice(t, lex.script)
		if sl.Start == nil || sl.Stop == nil {
			t.Errorf("%s: Start=%v Stop=%v, want both non-nil", e, sl.Start, sl.Stop)
		}
		if msg := g2Panics(func() { sl.GetType(); globalEval(sl) }); msg != "" {
			t.Errorf("%s: globalEval panicked: %s", e, msg)
		}
	}
}

// ---------------------------------------------------------------------------
// G2.2: hasSideEffect.

func TestReviewG2_2_1_NonConstantLoopIsNotElided(t *testing.T) {
	t.Skip("CONFIRMED G2.2.1: spin(x){while(x){}} is classed NoSideEffect and the call is deleted")
	_, out := g2Compile(t, `spin(integer x) { while (x) {} }
default { state_entry() { spin((integer)llGetObjectName()); llOwnerSay("done"); } }`)
	if !strings.Contains(out, "while") {
		t.Errorf("possibly non-terminating loop was elided:\n%s", out)
	}
}

func TestReviewG2_2_2_UnresolvedCallIsASideEffect(t *testing.T) {
	t.Skip("CONFIRMED G2.2.2 (latent): hasSideEffect(Call with nil Source) is false; CheckSources errors E7011 before any reachable case")
	if !hasSideEffect(&Call{Name: "llSay", Parameters: []Expression{&IntConstant{Val: 0}, &StringConstant{Val: "x"}}}) {
		t.Error("hasSideEffect(unresolved llSay(...)) = false, want true")
	}
}

func TestReviewG2_2_3_ContinueIsASideEffect(t *testing.T) {
	t.Skip("CONFIRMED G2.2.3 (latent): hasSideEffect(*Continue) is false; FixContinues lowers it to *Jump before any optimizer caller")
	if !hasSideEffect(&Continue{}) {
		t.Error("hasSideEffect(*Continue) = false, want true (like *Break)")
	}
}

// ---------------------------------------------------------------------------
// G2.3 / G2.4: comments.go encode/decode.

func TestReviewG2_3_IsEnhancedSeesEncomment(t *testing.T) {
	t.Skip("CONFIRMED G2.3: IsEnhanced(Encomment(src)) is false -- the banner at offset 0 has no leading newline")
	src := []byte("default { state_entry() { llOwnerSay(\"x\"); } }\n")
	if !IsEnhanced(Encomment(src)) {
		t.Error("IsEnhanced(Encomment(src)) = false, want true")
	}
	if !IsEnhanced(EncodeData(src)) {
		t.Error("IsEnhanced(EncodeData(src)) = false, want true")
	}
}

func TestReviewG2_4_DecodeDataEmptyBody(t *testing.T) {
	t.Skip("CONFIRMED G2.4: DecodeData panics on ndata[3:0] when stop follows start directly")
	data := append(append([]byte{}, start[1:]...), stop...)
	var got []byte
	var ok bool
	if msg := g2Panics(func() { got, ok = DecodeData(data) }); msg != "" {
		t.Fatalf("DecodeData(start+stop) panicked: %s", msg)
	}
	if !ok || len(bytes.TrimSpace(got)) != 0 {
		t.Errorf("DecodeData(start+stop) = (%q, %v), want (empty, true)", got, ok)
	}
}

func TestReviewG2_4_DecodeEncommentEmpty(t *testing.T) {
	t.Skip("CONFIRMED G2.4: DecodeData(Encomment(\"\")) returns ok=false (stop[1:] lacks the leading newline)")
	got, ok := DecodeData(Encomment(nil))
	if !ok || len(bytes.TrimSpace(got)) != 0 {
		t.Errorf("DecodeData(Encomment(\"\")) = (%q, %v), want (empty, true)", got, ok)
	}
}

// Control: a normal round trip works.
func TestReviewG2_4_DecodeEncommentRoundTrip(t *testing.T) {
	src := "integer a;\ndefault { state_entry() { } }\n"
	got, ok := DecodeData(Encomment([]byte(src)))
	if !ok || string(got) != src {
		t.Errorf("round trip = (%q, %v), want (%q, true)", got, ok, src)
	}
}

// ---------------------------------------------------------------------------
// G2.5: PrintCallTree.

const g2CallTreeSrc = `#pragma no-optimize
#pragma print-call-tree
integer baz() { return llGetUnixTime(); }
integer qux() { return llGetUnixTime() + 1; }
integer myFunc() { return llGetUnixTime() + 2; }
integer llamaCount() { return llGetUnixTime() + 3; }
bar(integer x) { llOwnerSay((string)x); }
integer foo(integer n) { if (n > 0) return foo(baz()); return 0; }
default { state_entry() {
  bar(baz()); bar(qux());
  foo(1);
  llOwnerSay(llList2String(llCSV2List(llList2String([myFunc()], 0)), 0));
  llOwnerSay((string)llamaCount());
} }
`

// g2CallTree runs PrintCallTree and returns caller -> callees.
func g2CallTree(t *testing.T, src string) map[string][]string {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "g2.lsl", []byte(src))
	if r.Script == nil || len(r.Errors) != 0 {
		t.Fatalf("fixture failed: %v", r.Errors)
	}
	out.Reset()
	r.PrintCallTree()
	tree := map[string][]string{}
	caller := ""
	for _, line := range strings.Split(out.String(), "\n") {
		switch {
		case strings.HasPrefix(line, "//     "):
			tree[caller] = append(tree[caller], strings.TrimSpace(line[2:]))
		case strings.HasPrefix(line, "//   "):
			caller = strings.TrimSpace(line[2:])
			tree[caller] = tree[caller]
		}
	}
	return tree
}

func g2Has(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestReviewG2_5_1_CallTreeWalksArgumentsOfRepeatedCalls(t *testing.T) {
	t.Skip("CONFIRMED G2.5.1: bar(qux()) after bar(baz()), foo(baz()) inside foo, and myFunc() under nested llList2String are dropped")
	tree := g2CallTree(t, g2CallTreeSrc)
	se := tree["default-state_entry"]
	for _, want := range []string{"bar", "baz", "foo", "qux", "myFunc"} {
		if !g2Has(se, want) {
			t.Errorf("default-state_entry missing %s; got %v", want, se)
		}
	}
	for _, want := range []string{"foo", "baz"} {
		if !g2Has(tree["foo"], want) {
			t.Errorf("foo missing %s; got %v", want, tree["foo"])
		}
	}
}

func TestReviewG2_5_2_CallTreeShowsUserFunctionsNamedLL(t *testing.T) {
	t.Skip("CONFIRMED G2.5.2: user function llamaCount is hidden by the HasPrefix(\"ll\") test")
	tree := g2CallTree(t, g2CallTreeSrc)
	if !g2Has(tree["default-state_entry"], "llamaCount") {
		t.Errorf("default-state_entry missing llamaCount; got %v", tree["default-state_entry"])
	}
}

func TestReviewG2_5_3_CallTreeNilEvents(t *testing.T) {
	t.Skip("CONFIRMED G2.5.3 (latent): PrintCallTree nil-derefs a State with Events == nil; the grammar never builds one")
	var out bytes.Buffer
	r := New(nil).Parse(&out, "g2.lsl", []byte("#pragma no-optimize\ndefault { state_entry() { llOwnerSay(\"x\"); } }\n"))
	if r.Script == nil {
		t.Fatalf("fixture failed: %v", r.Errors)
	}
	r.Script.States.States[0].Events = nil
	if msg := g2Panics(r.Script.PrintCallTree); msg != "" {
		t.Errorf("PrintCallTree panicked: %s", msg)
	}
}

// ---------------------------------------------------------------------------
// G2.7: globalEval (no production caller).

func TestReviewG2_7_0_GlobalEvalHasNoProductionCaller(t *testing.T) {
	// Informational, asserted so it stays true: the only non-recursive callers
	// of globalEval are tests.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "types_util.go" {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("globalEval(")) {
			t.Errorf("%s calls globalEval", name)
		}
	}
}

func TestReviewG2_7_1_GlobalEvalVariableDeclClones(t *testing.T) {
	t.Skip("CONFIRMED G2.7.1 (latent, no production caller): globalEval(*VariableDecl) returns the decl's own Value node")
	lex := g2Lex(t, "integer a = 5;\ndefault { state_entry() { } }\n")
	var vd *VariableDecl
	lex.script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if d, ok := n.(*VariableDecl); ok && d.Name == "a" {
			vd = d
		}
		return true
	})
	if vd == nil {
		t.Fatal("no decl a")
	}
	if got := globalEval(vd); got == vd.Value {
		t.Error("globalEval(decl) returned the decl's own Value node (shared AST node)")
	}
}

func TestReviewG2_7_2_GlobalEvalListNoPartialMutation(t *testing.T) {
	t.Skip("CONFIRMED G2.7.2 (latent, no production caller): a failing *List eval leaves earlier elements rewritten in place")
	first := &CompoundExpression{Expr: &IntConstant{Val: 1}}
	l := &List{Exprs: []Expression{first, &Call{Name: "f"}}}
	if got := globalEval(l); got != nil {
		t.Fatalf("globalEval(list with call) = %v, want nil", got)
	}
	if l.Exprs[0] != Expression(first) {
		t.Errorf("failed globalEval mutated Exprs[0] to %T", l.Exprs[0])
	}
}

// G2.7.3: REFUTED.  `case *VariableDecl: return t.Value` does not evaluate the
// value, so an LValue lookup recurses at most one level and a cycle cannot
// overflow.  Run in a child process because a real stack overflow is fatal,
// not recoverable.
func TestReviewG2_7_3_GlobalEvalCycleTerminates(t *testing.T) {
	if os.Getenv("REVIEW_G2_CYCLE") == "1" {
		lex := g2Lex(t, "integer a = b;\ninteger b = a;\ndefault { state_entry() { } }\n")
		var lv *LValue
		lex.script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if d, ok := n.(*VariableDecl); ok && d.Name == "b" {
				lv, _ = d.Value.(*LValue)
			}
			return true
		})
		if lv == nil {
			t.Fatal("no LValue a in b's initializer")
		}
		globalEval(lv)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestReviewG2_7_3_GlobalEvalCycleTerminates$")
	cmd.Env = append(os.Environ(), "REVIEW_G2_CYCLE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("globalEval on a cyclic global did not terminate cleanly: %v\n%.2000s", err, out)
	}
}

// ---------------------------------------------------------------------------
// G2.8: AddLLOwnerSayPrefix.

func TestReviewG2_8_1_FailedScriptIsNotMutated(t *testing.T) {
	t.Skip("CONFIRMED G2.8.1 (minor): on a fatal script the tree is rewritten, then the error is returned")
	r, _ := g2Compile(t, "default { state_entry() { integer x = \"s\"; llOwnerSay(\"a\"); } }\n")
	if r.Script == nil || !r.Fatal {
		t.Fatalf("fixture should be fatal with a tree: fatal=%v script=%v", r.Fatal, r.Script != nil)
	}
	before := r.Script.String()
	if err := r.Script.AddLLOwnerSayPrefix("P:"); err == nil {
		t.Fatal("AddLLOwnerSayPrefix on a fatal script returned nil")
	}
	if after := r.Script.String(); after != before {
		t.Errorf("tree changed although an error was returned:\n--- before ---\n%s--- after ---\n%s", before, after)
	}
}

func TestReviewG2_8_3_NilScript(t *testing.T) {
	t.Skip("CONFIRMED G2.8.3 (latent): (*Script)(nil).AddLLOwnerSayPrefix panics")
	var s *Script
	var err error
	if msg := g2Panics(func() { err = s.AddLLOwnerSayPrefix("P:") }); msg != "" {
		t.Fatalf("nil script panicked: %s", msg)
	}
	if err == nil {
		t.Error("nil script: want an error")
	}
}

func TestReviewG2_8_4_NilArgument(t *testing.T) {
	t.Skip("CONFIRMED G2.8.4 (latent, malformed AST only): llOwnerSay(<nil>) panics in arg.GetType()")
	r, _ := g2Compile(t, "default { state_entry() { llOwnerSay(llGetObjectName()); } }\n")
	if r.Script == nil || r.Fatal {
		t.Fatalf("fixture failed: %v", r.Errors)
	}
	r.Script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok && c.Name == "llOwnerSay" {
			c.Parameters[0] = nil
		}
		return true
	})
	if msg := g2Panics(func() { _ = r.Script.AddLLOwnerSayPrefix("P:") }); msg != "" {
		t.Errorf("panicked: %s", msg)
	}
}

// ---------------------------------------------------------------------------
// G2.9: Test.Empty / DecodeTest.

func TestReviewG2_9_1_EmptyConsidersResult(t *testing.T) {
	t.Skip("CONFIRMED G2.9.1: Test{Result: \"x\"}.Empty() is true")
	if (&Test{Result: "x"}).Empty() {
		t.Error("Test with only a Result reports Empty()")
	}
}

func TestReviewG2_9_2_DecodeTestMalformedShorthand(t *testing.T) {
	t.Skip("CONFIRMED G2.9.2: DecodeTest panics on `INPUT: foo)` (line[:-1])")
	var err error
	if msg := g2Panics(func() { _, err = DecodeTest([]byte("NAME: x\nINPUT: foo)\n")) }); msg != "" {
		t.Fatalf("DecodeTest panicked: %s", msg)
	}
	if err == nil {
		t.Error("DecodeTest accepted `INPUT: foo)` without error")
	}
}

// ---------------------------------------------------------------------------
// G2.12.2: Slice.Expand indexes f.Parameters[i] without a bound check.

func TestReviewG2_12_2_OverArityCallDoesNotPanic(t *testing.T) {
	t.Skip("CONFIRMED G2.12.2 (latent): Slice.Expand panics on an over-arity call; E2008 stops such a call first")
	lex := g2Lex(t, "g(integer a) { }\ndefault { state_entry() { list L; g(1, L[0]); } }\n")
	lex.script.needsReparent = true
	lex.script.reparentIfNeeded()
	sl := g2FindSlice(t, lex.script)
	if msg := g2Panics(func() { sl.Expand() }); msg != "" {
		t.Errorf("Slice.Expand panicked: %s", msg)
	}
}

// G2.12.4 (s.RType assigned then immediately zeroed) is a dead store with no
// observable effect: UNTESTABLE.

// ---------------------------------------------------------------------------
// G2.15: variableStatus.

var (
	g2UidX = UniqueID{Scope: "f", Name: "x"}
	g2UidY = UniqueID{Scope: "f", Name: "y"}
)

func g2LV(uid UniqueID) *LValue {
	return &LValue{Name: uid.Name, Type: INTEGER, Source: &Source{Uid: uid, Name: uid.Name}}
}

func TestReviewG2_15_1_HalfEmptyBinopSeesSurvivingOperand(t *testing.T) {
	t.Skip("CONFIRMED G2.15.1 (latent): Binop with a nil side reports VIgnored even when the other side reads the variable")
	b := &Binop{Op: '+', Right: g2LV(g2UidX)}
	if got := b.VariableStatus(g2UidX); got != VReferenced {
		t.Errorf("Binop{nil + x}.VariableStatus(x) = %v, want VReferenced", got)
	}
	b = &Binop{Op: '+', Left: g2LV(g2UidX)}
	if got := b.VariableStatus(g2UidX); got != VReferenced {
		t.Errorf("Binop{x + nil}.VariableStatus(x) = %v, want VReferenced", got)
	}
}

func TestReviewG2_15_2_NestedAssignmentIsAssigned(t *testing.T) {
	t.Skip("CONFIRMED G2.15.2: y = (x = 5) reports VIgnored for x (reachable miscompile under merge-vars, see test-review-g2)")
	b := &Binop{
		Op:   '=',
		Left: g2LV(g2UidY),
		Right: &CompoundExpression{Expr: &Binop{
			Op: '=', Left: g2LV(g2UidX), Right: &IntConstant{Val: 5},
		}},
	}
	if got := b.VariableStatus(g2UidX); got != VAssigned {
		t.Errorf("(y = (x = 5)).VariableStatus(x) = %v, want VAssigned", got)
	}
}

func TestReviewG2_15_3_NilSourceDoesNotPanic(t *testing.T) {
	t.Skip("CONFIRMED G2.15.3 (latent): Binop '=' and VariableDecl dereference a nil Source")
	// The RHS must not read x, or the VReferenced early return hides the deref.
	b := &Binop{Op: '=', Left: &LValue{Name: "z", Type: INTEGER}, Right: &IntConstant{Val: 5}}
	if msg := g2Panics(func() { b.VariableStatus(g2UidX) }); msg != "" {
		t.Errorf("Binop with nil-Source LHS panicked: %s", msg)
	}
	vd := &VariableDecl{Name: "z", Type: INTEGER, Value: g2LV(g2UidX)}
	if msg := g2Panics(func() { vd.VariableStatus(g2UidX) }); msg != "" {
		t.Errorf("VariableDecl with nil Source panicked: %s", msg)
	}
}

func TestReviewG2_15_4_CallOverlay(t *testing.T) {
	t.Skip("CONFIRMED G2.15.4 (latent): Call.variableStatus ignores c.Expr, which String() prints; no pass sets Call.Expr today")
	c := &Call{Name: "f", Expr: g2LV(g2UidX)}
	if got := c.VariableStatus(g2UidX); got != VReferenced {
		t.Errorf("Call{Expr: x}.VariableStatus(x) = %v, want VReferenced", got)
	}
}

func TestReviewG2_15_5_BlockLooksPastPartial(t *testing.T) {
	t.Skip("CONFIRMED G2.15.5 (masked): Block returns VPartial and never sees the later read")
	assign := func(uid UniqueID) Node {
		return &AStatement{Node: &Binop{Op: '=', Left: g2LV(uid), Right: &IntConstant{Val: 1}}}
	}
	blk := &Block{Statements: []Statement{
		&If{Expr: &IntConstant{Val: 1}, Body: assign(g2UidX), Else: assign(g2UidY)},
		&AStatement{Node: &Call{Name: "llOwnerSay", Parameters: []Expression{g2LV(g2UidX)}}},
	}}
	if got := blk.VariableStatus(g2UidX); got != VReferenced {
		t.Errorf("{if (c) x = 1; else y = 1; say(x);}.VariableStatus(x) = %v, want VReferenced", got)
	}
}

// ---------------------------------------------------------------------------
// G2.16: FloatConstant.Binop / IntConstant.Binop fold LSL-invalid ops.

func g2Vec() *Vector {
	return &Vector{X: &FloatConstant{Val: 1}, Y: &FloatConstant{Val: 2}, Z: &FloatConstant{Val: 3}}
}

func g2Rot() *Quaternion {
	return &Quaternion{X: &FloatConstant{Val: 1}, Y: &FloatConstant{Val: 2}, Z: &FloatConstant{Val: 3}, S: &FloatConstant{Val: 4}}
}

func TestReviewG2_16_InvalidScalarAggregateOpsDoNotFold(t *testing.T) {
	t.Skip("CONFIRMED G2.16 (latent): float+vector, float+rotation, float*rotation (and int forms) fold; BasicChecks rejects them first")
	cases := []struct {
		name string
		got  Expression
	}{
		{"float + vector", (&FloatConstant{Val: 1}).Binop('+', g2Vec())},
		{"float + rotation", (&FloatConstant{Val: 1}).Binop('+', g2Rot())},
		{"float * rotation", (&FloatConstant{Val: 1}).Binop('*', g2Rot())},
		{"int + vector", (&IntConstant{Val: 1}).Binop('+', g2Vec())},
		{"int * rotation", (&IntConstant{Val: 1}).Binop('*', g2Rot())},
	}
	for _, c := range cases {
		if c.got != nil {
			t.Errorf("%s folded to %v, want nil (not an LSL operation)", c.name, c.got)
		}
	}
}

// Control: float * vector IS legal LSL and must still fold.
func TestReviewG2_16_FloatTimesVectorFolds(t *testing.T) {
	if got := (&FloatConstant{Val: 2}).Binop('*', g2Vec()); got == nil {
		t.Error("2.0 * <1,2,3> did not fold")
	}
}

// ---------------------------------------------------------------------------
// G2.17: Case.ExpandWith with no expressions.

func TestReviewG2_17_ExpandWithNoExprs(t *testing.T) {
	t.Skip("CONFIRMED G2.17 (latent): Case{}.ExpandWith(e) panics on c.Exprs[0]; CheckSwitchesAndSlices turns `$case:` into the default first")
	c := &Case{}
	if msg := g2Panics(func() { c.ExpandWith(&IntConstant{Val: 1}, E7034) }); msg != "" {
		t.Errorf("ExpandWith panicked: %s", msg)
	}
}

// ---------------------------------------------------------------------------
// G2.18: KeyWord.String and SwitchState provenance.

func TestReviewG2_18_1_KeyWordStringBitwiseAssign(t *testing.T) {
	t.Skip("CONFIRMED G2.18.1 (latent): AND_ASSIGN/OR_ASSIGN/XOR_ASSIGN print as T<n>; the parser lowers them before any print")
	for k, want := range map[KeyWord]string{AND_ASSIGN: "&=", OR_ASSIGN: "|=", XOR_ASSIGN: "^="} {
		if got := k.String(); got != want {
			t.Errorf("KeyWord(%d).String() = %q, want %q", int(k), got, want)
		}
	}
}

func TestReviewG2_18_2_StateChangeHasProvenance(t *testing.T) {
	t.Skip("CONFIRMED G2.18.2 (minor): `state two;` carries no //# provenance comment; `return;` does")
	_, out := g2Compile(t, "#pragma enhanced provenance\n"+
		"default { state_entry() { llOwnerSay(\"a\"); state two; } }\n"+
		"state two { state_entry() { llOwnerSay(\"b\"); } }\n")
	if !strings.Contains(out, "state two; //#") {
		t.Errorf("state change has no provenance comment:\n%s", out)
	}
}
