package script

// Tests for CILFunctionCost.
//
// Reference CodeSize values come from lslcomp.CILSizes (monodis-verified) as
// recorded in ~/lsl/lslcomp/cilsize_test.go.  lslcomp is an OLD snapshot of the
// Linden compiler, not the deployed one (it is measurably wrong on integer
// literal overflow, for instance), so these are the best local reference
// available rather than true ground truth -- see Documentation/CILCostModel.md.
// The tolerance is
// +-10 bytes: the estimator does not need to be byte-perfect, only close
// enough for the auto-inline break-even formula.

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// cilParseScript parses src with no-optimize (so user functions are not
// swept) and returns the Script.  Fails the test on errors.
func cilParseScript(t *testing.T, src string) *Script {
	t.Helper()
	p := New(nil)
	p.Pragmas = []string{"no-optimize"}
	var output bytes.Buffer
	result := p.Parse(&output, "test.lsl", []byte(src))
	if len(result.Errors) > 0 {
		t.Fatalf("Parse errors: %v", result.Errors)
	}
	if result.Script == nil {
		t.Fatal("nil script")
	}
	return result.Script
}

// cilFindFunction finds the first Function named name in s.Globals.Globals
// that has a non-nil body.
func cilFindFunction(s *Script, name string) *Function {
	if s.Globals == nil {
		return nil
	}
	for _, g := range s.Globals.Globals {
		f, ok := g.(*Function)
		if !ok || f.Name != name || f.Body == nil {
			continue
		}
		return f
	}
	return nil
}

// cilCostCase is a single test: parse src, find function wantFunc, run
// CILFunctionCost, and verify the results are within tolerance of the
// expected values.
func cilCostCase(t *testing.T, name, src, wantFunc string,
	wantCode, wantRuntime int, tolerance int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		s := cilParseScript(t, src)
		f := cilFindFunction(s, wantFunc)
		if f == nil {
			t.Fatalf("function %q not found in script", wantFunc)
		}
		got := CILFunctionCost(s, f)

		// BodySize must satisfy the formula.
		wantBody := (12 + got.CodeSize + 3) &^ 3
		if got.BodySize != wantBody {
			t.Errorf("BodySize: got %d, want (12+CodeSize+3)&^3 = %d",
				got.BodySize, wantBody)
		}

		// CodeSize within tolerance.
		if wantCode > 0 {
			diff := got.CodeSize - wantCode
			if diff < 0 {
				diff = -diff
			}
			if diff > tolerance {
				t.Errorf("CodeSize: got %d, want ~%d (diff %d > tolerance %d)",
					got.CodeSize, wantCode, diff, tolerance)
			}
		}

		// RuntimeBytes within tolerance.
		if wantRuntime > 0 {
			diff := got.RuntimeBytes - wantRuntime
			if diff < 0 {
				diff = -diff
			}
			if diff > tolerance {
				t.Errorf("RuntimeBytes: got %d, want ~%d (diff %d > tolerance %d)",
					got.RuntimeBytes, wantRuntime, diff, tolerance)
			}
		}
	})
}

// TestCILFunctionCost_Add tests a minimal two-param function.
//
// Clean CIL (monodis, lslcomp cilsize_test.go) is 6 bytes:
// ldarg.s a(2) + ldarg.s b(2) + add(1) + ret(1).  Live, parameter access
// costs 5 a read (autobench 2026-08-08, see testdata/autobench-atoms.json),
// so CodeSize -- the keep-the-function cost -- is 5+5+1+1 = 12, while
// InlineCodeSize -- the body with parameters replaced by locals, which is
// also what clean CIL happens to price -- stays 6.
func TestCILFunctionCost_Add(t *testing.T) {
	src := `
integer add(integer a, integer b) { return a + b; }
default { state_entry() {} }
`
	cilCostCase(t, "add", src, "add", 12, 0, 5)
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "add")
	if f == nil {
		t.Fatal("function add not found")
	}
	if got := CILFunctionCost(s, f); got.InlineCodeSize != 6 {
		t.Errorf("InlineCodeSize: got %d, want 6 (ldarg-priced body)", got.InlineCodeSize)
	}
}

// TestCILFunctionCost_Greet tests a string-concat return.
//
// Ground truth from monodis:
//
//	ggreet: CodeSize=13
//
// CIL: ldstr(5) + ldarg.s(2) + call String::Concat(5) + ret(1) = 13.
func TestCILFunctionCost_Greet(t *testing.T) {
	src := `
string greet(string name) { return "Hello, " + name; }
default { state_entry() {} }
`
	cilCostCase(t, "greet", src, "greet", 13, 0, 5)
}

// TestCILFunctionCost_Empty tests that an empty function body costs 1 byte
// (just 'ret').
func TestCILFunctionCost_Empty(t *testing.T) {
	src := `
foo() {}
default { state_entry() {} }
`
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "foo")
	if f == nil {
		t.Fatal("function foo not found")
	}
	got := CILFunctionCost(s, f)
	if got.CodeSize != 1 {
		t.Errorf("CodeSize: got %d, want 1 (only ret)", got.CodeSize)
	}
	if got.HasCalls {
		t.Errorf("HasCalls: got true, want false for empty function")
	}
}

// TestCILFunctionCost_BodySizeFormula verifies that BodySize = (12+CodeSize+3)&^3
// for the known test cases.
func TestCILFunctionCost_BodySizeFormula(t *testing.T) {
	cases := []struct {
		code int
		body int
	}{
		{1, 16},  // empty function (just ret)
		{6, 20},  // gadd
		{13, 28}, // ggreet
	}
	for _, c := range cases {
		got := (12 + c.code + 3) &^ 3
		if got != c.body {
			t.Errorf("BodySize(code=%d): got %d want %d", c.code, got, c.body)
		}
	}
}

// TestCILFunctionCost_IntegerArith tests a function with an integer local and
// a call (which triggers migration cost).
//
// integer x = add(1, 2);  -- local + call
func TestCILFunctionCost_IntegerArith(t *testing.T) {
	src := `
integer add(integer a, integer b) { return a + b; }
integer compute() {
    integer x = add(1, 2);
    return x;
}
default { state_entry() {} }
`
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "compute")
	if f == nil {
		t.Fatal("function compute not found")
	}
	got := CILFunctionCost(s, f)
	if !got.HasCalls {
		t.Error("HasCalls: got false, want true (compute calls add)")
	}
	// With a call, migration cost = 297 + 37 (one integer local).
	// RuntimeBytes = 16 + 7 + BodySize + 0 + 297 + 37 = 357 + BodySize.
	// BodySize = (12 + CodeSize + 3) &^ 3.
	// Just sanity-check the formula holds, not the exact value.
	wantBody := (12 + got.CodeSize + 3) &^ 3
	if got.BodySize != wantBody {
		t.Errorf("BodySize formula failed: got %d, expected %d", got.BodySize, wantBody)
	}
	if got.RuntimeBytes <= got.BodySize {
		t.Errorf("RuntimeBytes (%d) should exceed BodySize (%d) when HasCalls is true",
			got.RuntimeBytes, got.BodySize)
	}
}

// TestCILFunctionCost_NoMigrationWithoutCalls verifies that a function with
// no calls does not incur migration overhead.
func TestCILFunctionCost_NoMigrationWithoutCalls(t *testing.T) {
	src := `
integer pure(integer a, integer b) {
    integer x = a + b;
    integer y = x * 2;
    return y;
}
default { state_entry() {} }
`
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "pure")
	if f == nil {
		t.Fatal("function pure not found")
	}
	got := CILFunctionCost(s, f)
	if got.HasCalls {
		t.Error("HasCalls: got true, want false (pure has no calls)")
	}
	// RuntimeBytes = 16 + len("pure") + BodySize + 2*6 (two params) + 0 migration
	wantRuntime := cilNameBase + len("pure") + got.BodySize + 2*cilParamCost
	if got.RuntimeBytes != wantRuntime {
		t.Errorf("RuntimeBytes: got %d, want %d (no migration)", got.RuntimeBytes, wantRuntime)
	}
}

// TestCILFunctionCost_VectorField tests vector construction and field access.
func TestCILFunctionCost_VectorField(t *testing.T) {
	src := `
float getX(vector v) { return v.x; }
default { state_entry() {} }
`
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "getX")
	if f == nil {
		t.Fatal("function getX not found")
	}
	got := CILFunctionCost(s, f)
	// v.x: ldloca.s(2) + ldfld(5) = 7; ret(1); total = 8.
	// Tolerance 4 bytes.
	if got.CodeSize < 6 || got.CodeSize > 12 {
		t.Errorf("CodeSize: got %d, expected 7-9 for v.x + ret", got.CodeSize)
	}
}

// TestCILFunctionCost_ForLoop tests a simple for loop.
//
// integer i;
// for (i = 0; i < num; i++) {}
// No body in the loop.
func TestCILFunctionCost_ForLoop(t *testing.T) {
	src := `
integer countTo(integer num) {
    integer i;
    for (i = 0; i < num; i++) {}
    return i;
}
default { state_entry() {} }
`
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "countTo")
	if f == nil {
		t.Fatal("function countTo not found")
	}
	got := CILFunctionCost(s, f)
	// Just verify it compiles and gives a plausible result.
	// No calls -> no migration.
	if got.HasCalls {
		t.Error("HasCalls: got true, want false")
	}
	if got.CodeSize < 10 {
		t.Errorf("CodeSize: got %d, expected >= 10 for a for loop", got.CodeSize)
	}
}

// A do-while costs a one-time cilDoTempCost over the matching while, and that
// charge does not join the C89 two-slot pool (an int local already in the
// frame does not eat it).  Measured live 2026-08-25.
func TestDoWhilePaysAOneTimeTemp(t *testing.T) {
	whileS := cilParseScript(t, "f(){ while (0) {} }\ndefault { state_entry() {} }\n")
	doS := cilParseScript(t, "f(){ do {} while (0); }\ndefault { state_entry() {} }\n")
	w := CILFunctionCost(whileS, cilFindFunction(whileS, "f"))
	d := CILFunctionCost(doS, cilFindFunction(doS, "f"))
	if !d.HasLoop {
		t.Fatal("do-while should migrate")
	}
	delta := d.RuntimeBytes - w.RuntimeBytes
	if delta < cilDoTempCost-4 || delta > cilDoTempCost+8 {
		t.Errorf("do RuntimeBytes %d minus while %d = %d; want about %d",
			d.RuntimeBytes, w.RuntimeBytes, delta, cilDoTempCost)
	}

	whileL := cilParseScript(t, "f(){ integer L; while (0) {} }\ndefault { state_entry() {} }\n")
	doL := cilParseScript(t, "f(){ integer L; do {} while (0); }\ndefault { state_entry() {} }\n")
	wl := CILFunctionCost(whileL, cilFindFunction(whileL, "f"))
	dl := CILFunctionCost(doL, cilFindFunction(doL, "f"))
	deltaL := dl.RuntimeBytes - wl.RuntimeBytes
	if deltaL < cilDoTempCost-4 || deltaL > cilDoTempCost+8 {
		t.Errorf("do+local RuntimeBytes %d minus while+local %d = %d; want about %d (not the two-slot price)",
			dl.RuntimeBytes, wl.RuntimeBytes, deltaL, cilDoTempCost)
	}
}

// TestCILFunctionCost_RuntimeBytesFormula verifies the RuntimeBytes formula
// is applied correctly for a known simple case.
//
// For a void function with no locals and no calls:
//
//	RuntimeBytes = 16 + len(Name) + BodySize + N_params * 6 + 0
func TestCILFunctionCost_RuntimeBytesFormula(t *testing.T) {
	src := `
noop() {}
default { state_entry() {} }
`
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "noop")
	if f == nil {
		t.Fatal("function noop not found")
	}
	got := CILFunctionCost(s, f)
	// noop(): 0 params, no locals, no calls.
	// CodeSize = 1 (ret only).
	// BodySize = (12+1+3)&^3 = 16.
	// RuntimeBytes = 16 + 4 + 16 + 0 + 0 = 36.
	wantCode := 1
	wantBody := 16
	wantRuntime := 16 + 4 + 16 // cilNameBase + len("noop") + bodySize

	if got.CodeSize != wantCode {
		t.Errorf("CodeSize: got %d, want %d", got.CodeSize, wantCode)
	}
	if got.BodySize != wantBody {
		t.Errorf("BodySize: got %d, want %d", got.BodySize, wantBody)
	}
	if got.RuntimeBytes != wantRuntime {
		t.Errorf("RuntimeBytes: got %d, want %d", got.RuntimeBytes, wantRuntime)
	}
}

// TestCILFunctionCost_SlotBoundary checks that local slot 0-3 use 1-byte
// ldloc/stloc and slot 4+ uses 2-byte ldloc.s/stloc.s.
func TestCILFunctionCost_SlotBoundary(t *testing.T) {
	// Declare 5 integer locals.  The 5th (index 4) should use 2-byte ops.
	src := `
integer fiveLocals() {
    integer a; integer b; integer c; integer d; integer e;
    a = 1; b = 2; c = 3; d = 4; e = 5;
    return a + b + c + d + e;
}
default { state_entry() {} }
`
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "fiveLocals")
	if f == nil {
		t.Fatal("function fiveLocals not found")
	}
	got := CILFunctionCost(s, f)
	if got.HasCalls {
		t.Error("HasCalls: should be false")
	}
	// The 5th local (e) uses ldloc.s(2)/stloc.s(2) vs 1-byte forms.
	// Just verify the code size is plausible (not testing exact value).
	if got.CodeSize < 20 {
		t.Errorf("CodeSize: got %d, expected >= 20 for 5 locals + assignments", got.CodeSize)
	}
}

// TestCILFunctionCost_GlobalAccess verifies global field access overhead.
func TestCILFunctionCost_GlobalAccess(t *testing.T) {
	src := `
integer g_count = 0;
increment() { g_count = g_count + 1; }
default { state_entry() {} }
`
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "increment")
	if f == nil {
		t.Fatal("function increment not found")
	}
	got := CILFunctionCost(s, f)
	if got.HasCalls {
		t.Error("HasCalls: should be false (no function calls)")
	}
	// g_count access: ldarg.0(1)+ldfld(5) = 6 per read.
	// Global write (as stmt): 13 bytes.
	// Total: 6 (read g_count) + ldc.i4(5) + add(1) + 13 (write g_count) + ret(1) = 26
	// Tolerance 8 bytes.
	if got.CodeSize < 18 || got.CodeSize > 34 {
		t.Errorf("CodeSize: got %d, expected 18-34 for global read+write", got.CodeSize)
	}
}

// TestAutoDemigrationCredit checks the caller-side credit shouldAutoInline
// adds when inlining a leaf function would let its callers stop migrating.
// The shape is the one validated live on 2026-08-08 (script/testdata/
// inline-validation, program P4): a ~220-byte leaf helper called once each
// from two otherwise call-free, loop-free functions.  The raw break-even
// keeps it; with the credit it inlines, and the measured saving was 712
// bytes (2160 kept vs 1448 inlined).
func TestAutoDemigrationCredit(t *testing.T) {
	body := `integer t = p;
	t = t * 3 + 11; t = t / 7 + 13; t = t * 5 + 17; t = t % 251 + 19;
	t = t * 7 + 23; t = t / 3 + 29; t = t * 11 + 31; t = t % 241 + 37;
	t = t * 13 + 41; t = t / 5 + 43; t = t * 17 + 47; t = t % 239 + 53;
	return t;`
	src := `
integer u4(integer p) { ` + body + ` }
integer f1(integer p) { integer x = u4(p) + 5; return x * 3; }
integer f2(integer p) { integer y = u4(p + 1) + 7; return y * 5; }
default { state_entry() { llOwnerSay((string)(f1(1) + f2(2))); } }
`
	s := cilParseScript(t, src)
	f := cilFindFunction(s, "u4")
	if f == nil {
		t.Fatal("function u4 not found")
	}
	// f1 and f2 each free the migration base plus one param and one local
	// slot; state_entry also calls llOwnerSay, so it is not credited.
	// Nothing is credited for the return temp of the u4() call each frame
	// stops making: a user call carries none (see TestAutoDemigrationCredit's
	// second half and Documentation/CILCostModel.md).
	//
	// Minus the C89 two-slot discount, once per freed frame: one parameter and
	// one local is EXACTLY TWO migratable slots, and such a frame never cost
	// the sum of its two slots, so crediting the sum would hand back 16 bytes
	// the destination was not paying.
	want := 2 * (cilMigrationBase + 2*localMigCost(INTEGER) - cilTwoSlotDiscount)
	if got := s.autoDemigrationCredit(f); got != want {
		t.Errorf("autoDemigrationCredit(u4): got %d, want %d", got, want)
	}
	if !s.shouldAutoInline(f, 2) {
		t.Errorf("u4 at 2 sites: should inline once callers' de-migration is credited")
	}

	// Negative: a caller with any other call keeps migrating, so a helper
	// whose callers all have other calls earns no credit at all.
	//
	// Zero, not one slot.  C81 credited localMigCost(f.Return) here on the
	// reasoning that f1 stops holding the C60 return temp its u4() call
	// supplied.  Refuted in world: a USER call that returns a value carries
	// no per-method migratable temp (0.0 bytes/method over 96 methods, and
	// autobench's f0/f1 mix lands on the exact average), so f1 was never
	// holding one to lose.  C60's own measurements were all built-ins; the
	// extension to user calls was inferred.  Keep this at 0.
	src2 := `
integer u4(integer p) { ` + body + ` }
integer f1(integer p) { integer x = u4(p) + 5; llOwnerSay("x"); return x * 3; }
default { state_entry() { llOwnerSay((string)f1(1)); } }
`
	s2 := cilParseScript(t, src2)
	f2 := cilFindFunction(s2, "u4")
	if f2 == nil {
		t.Fatal("function u4 not found in src2")
	}
	if got := s2.autoDemigrationCredit(f2); got != 0 {
		t.Errorf("autoDemigrationCredit(u4, caller has other calls): got %d, want 0", got)
	}
}

// TestAutoInlineResultTempOnlyWhereDeclared pins the third C81 credit: the
// per-site __result charge is levied only where autoInlineOne actually declares
// a `_v_N` local.
//
// Its simple substitution path -- a body that is exactly one `return expr;`,
// with no argument temp to prepend -- replaces the call with the return
// expression itself and declares nothing.  Charging that site for a variable
// the compiler never emits is not a modelling approximation, it is a charge for
// something that is not there; TestAutoInlineNoResultVarEmitted below is the
// corresponding statement about the emitted text.
func TestAutoInlineResultTempOnlyWhereDeclared(t *testing.T) {
	// keepPrec is the precision mode the accounting is asked in.
	keepPrec := false
	charge := func(name, callee, event string) int {
		t.Helper()
		s := cilParseScript(t, callee+"\ndefault { state_entry() {\n"+event+"\n} }\n")
		s.lexer.pragmas["keep-precision"] = keepPrec
		f := cilFindFunction(s, name)
		if f == nil {
			t.Fatalf("function %s not found", name)
		}
		slotCharge, _ := s.autoCallerAccounting(f, CILFunctionCost(s, f))
		return slotCharge
	}
	intTemp := localMigCost(INTEGER)

	// One-statement body, constant argument: substituted in place, no local
	// of any kind lands in the destination.
	one := `integer one(integer p) { return p * 3 + 11; }`
	if got := charge("one", one, `llOwnerSay((string)one(2));`); got != 0 {
		t.Errorf("simple substitution site: got %d, want 0", got)
	}
	// Same body, but the argument has a side effect, so autoInlineOne
	// prepends a temp declaration -- which makes the body more than one
	// statement and sends it down the general strategy, __result and all.
	// (__result plus the argument temp.  No C80 charge: the llGetFreeMemory
	// call is the destination's own, not one the copy brings in.)
	if got, want := charge("one", one, `llOwnerSay((string)one(llGetFreeMemory()));`),
		2*intTemp; got != want {
		t.Errorf("side-effecting argument: got %d, want %d", got, want)
	}
	// Same body shape, but the parameter is written, so it needs a temp at
	// every site however simple the argument.
	wr := `integer wr(integer p) { return p++ * 3; }`
	// (C89: state_entry holds no slot of its own, so the two the copy adds
	// leave it holding exactly two, and a two-slot frame costs 16 less than
	// its two slots -- hence the discount on the charge here and below.)
	if got, want := charge("wr", wr, `llOwnerSay((string)wr(2));`),
		2*intTemp-cilTwoSlotDiscount; got != want {
		t.Errorf("written parameter: got %d, want %d", got, want)
	}
	// Two statements: not the simple path, so the __result is real.  The
	// body's local is charged beside it.
	two := `integer two(integer p) { integer t = p * 3; return t + 11; }`
	if got, want := charge("two", two, `llOwnerSay((string)two(2));`),
		2*intTemp-cilTwoSlotDiscount; got != want {
		t.Errorf("two-statement body: got %d, want %d", got, want)
	}
	// A float one-liner takes the simple path whatever its consumer by
	// default (S29): the last bits of its result are not kept, and there is
	// no __result.
	fl := `float fl(float p) { return p * 1.5 + 0.25; }`
	if got := charge("fl", fl, `float g = 2.0; llOwnerSay((string)(fl(g) * 3.0));`); got != 0 {
		t.Errorf("wide float return: got %d, want 0", got)
	}
	if got := charge("fl", fl, `float g = 2.0; float h = fl(g); llOwnerSay((string)h);`); got != 0 {
		t.Errorf("float return stored straight into a float local: got %d, want 0", got)
	}
	// Under keep-precision it takes the simple path only where its consumer
	// narrows: SL may return the value at either width (S28), and the spliced
	// expression is always full precision.  Elsewhere the site is predicted to
	// take the general strategy, __result and all (beside g, a two-slot frame).
	keepPrec = true
	if got, want := charge("fl", fl, `float g = 2.0; llOwnerSay((string)(fl(g) * 3.0));`),
		localMigCost(FLOAT)-cilTwoSlotDiscount; got != want {
		t.Errorf("keep-precision, wide float return: got %d, want %d", got, want)
	}
	if got := charge("fl", fl, `float g = 2.0; float h = fl(g); llOwnerSay((string)h);`); got != 0 {
		t.Errorf("keep-precision, float return stored straight into a float local: got %d, want 0", got)
	}
}

// TestAutoInlineNoResultVarEmitted is the evidence behind the third C81 credit,
// stated about what the compiler EMITS rather than about what it costs: a
// one-statement `return expr;` callee inlines with no result variable in the
// output, so the per-site __result charge had nothing to pay for.  A callee that
// needs the general strategy emits one, which is what the charge is for.
func TestAutoInlineNoResultVarEmitted(t *testing.T) {
	compile := func(src string) string {
		t.Helper()
		p := New(nil)
		p.Pragmas = []string{"auto-inline"}
		var out bytes.Buffer
		r := p.Parse(&out, "test.lsl", []byte(src))
		if len(r.Errors) > 0 {
			t.Fatalf("Parse errors: %v", r.Errors)
		}
		if r.Script == nil {
			t.Fatal("nil script")
		}
		return r.Script.String()
	}
	// A non-constant argument, so nothing folds the expansion away.
	simple := compile(`
integer one(integer p) { return p * 3 + 11; }
default { state_entry() { integer n = llGetFreeMemory(); llOwnerSay((string)one(n)); } }
`)
	if strings.Contains(simple, "_v_") {
		t.Errorf("simple substitution emitted a result variable:\n%s", simple)
	}
	if strings.Contains(simple, "one(") {
		t.Errorf("one() was not inlined, so the case proves nothing:\n%s", simple)
	}
	general := compile(`
integer two(integer p) { if (p > 3) { return p * 3; } return p + 11; }
default { state_entry() { integer n = llGetFreeMemory(); llOwnerSay((string)two(n)); } }
`)
	if !strings.Contains(general, "_v_") {
		t.Errorf("general strategy emitted no result variable:\n%s", general)
	}
}

// TestAutoInlineFlipPoint pins the break-even against the measured N-sweep of
// 2026-08-08 (script/testdata/inline-validation/RESULTS.md): a six-statement
// leaf helper inlined into a migrating state_entry.  Measured, inlining wins
// at one call site (692 vs 752) and loses from two (912 vs 820), because each
// copy's locals and result temp join the migrating caller's frame at ~37 a
// slot.  The model flipped at four sites until the destination slot charge
// was added; it must flip at two.
func TestAutoInlineFlipPoint(t *testing.T) {
	prog := func(n int) string {
		calls := "h(seed)"
		for k := 1; k < n; k++ {
			calls += " + h(seed + " + string(rune('0'+k)) + ")"
		}
		return `
integer h(integer p) {
    integer t = p * 3 + 11;
    t = t / 7 + 13;
    t = t * 5 + 17;
    t = t % 251 + 19;
    t = t * 7 + 23;
    t = t / 3 + 29;
    return t;
}
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)(` + calls + `));
} }
`
	}
	for n, want := range map[int]bool{1: true, 2: false, 3: false} {
		s := cilParseScript(t, prog(n))
		f := cilFindFunction(s, "h")
		if f == nil {
			t.Fatal("function h not found")
		}
		if got := s.shouldAutoInline(f, n); got != want {
			t.Errorf("shouldAutoInline(h, %d): got %v, want %v (measured flip is at 2)", n, got, want)
		}
	}
}

// TestAutoInlineMergeVarsCharge checks that #pragma merge-vars halves the
// destination slot charge for body locals: sibling inlined copies share
// merged __ZZ slots (measured 2026-08-08: 4-local helper x3 sites, 1396
// plain vs 1080 merged), while the per-site result temp does not merge.
func TestAutoInlineMergeVarsCharge(t *testing.T) {
	src := `
integer h(integer p) {
    integer t = p * 3 + 11;
    integer u = t / 7 + 13;
    integer v = u * 5 + 17;
    integer w = v % 251 + 19;
    return t + u + v + w;
}
default { state_entry() {
    integer seed = llGetUnixTime();
    llOwnerSay((string)(h(seed) + h(seed + 1) + h(seed + 2)));
} }
`
	charge := func(pragmas ...string) int {
		t.Helper()
		p := New(nil)
		p.Pragmas = pragmas
		var out bytes.Buffer
		r := p.Parse(&out, "test.lsl", []byte(src))
		if len(r.Errors) > 0 {
			t.Fatalf("Parse errors: %v", r.Errors)
		}
		f := cilFindFunction(r.Script, "h")
		if f == nil {
			t.Fatal("function h not found")
		}
		slotCharge, _ := r.Script.autoCallerAccounting(f, CILFunctionCost(r.Script, f))
		return slotCharge
	}
	plain := charge("no-optimize")
	merged := charge("no-optimize", "merge-vars")
	// 3 sites: plain = 3*(4 locals + ret) = 3*5*37; merged = 4 locals once
	// + 3 result temps.  Both also LOSE the C89 two-slot discount: the
	// destination holds exactly two slots before the copies land (the `seed`
	// local and the integer temp of its own llGetUnixTime call) and many more
	// after, so a term it was getting is taken away -- a charge either way.
	if want := 3*5*localMigCost(INTEGER) + cilTwoSlotDiscount; plain != want {
		t.Errorf("plain slot charge: got %d, want %d", plain, want)
	}
	if want := 4*localMigCost(INTEGER) + 3*localMigCost(INTEGER) + cilTwoSlotDiscount; merged != want {
		t.Errorf("merge-vars slot charge: got %d, want %d", merged, want)
	}
}

// TestAutoInlineDestinationReturnTemps pins the C80 term of the break-even: the
// CIL return temps an inlined copy's own calls make the DESTINATION need.
//
// A migrating method holds one migratable temp per DISTINCT return type among
// the calls it makes (C60, measured live 2026-08-12).  Inlining moves the
// callee's calls into the destination, so a return type the destination makes no
// call of yet costs it one more slot there.  What this asserts:
//
//	a destination that already calls a BUILT-IN of that type is NOT charged again
//	a destination that does not IS charged, once, at the flat temp rate (C88)
//	two copies in one destination are charged ONCE between them (per method)
//	the callee's OWN return type IS charged (C87: the user call it removes was
//	  never supplying a temp), and a user call among the destination's other
//	  calls does not cover a type either
//	a callee whose calls are all void is charged nothing
func TestAutoInlineDestinationReturnTemps(t *testing.T) {
	// keepPrec is the precision mode the accounting is asked in.
	keepPrec := false
	charge := func(name, callee, event string) int {
		t.Helper()
		s := cilParseScript(t, callee+"\ndefault { state_entry() {\n"+event+"\n} }\n")
		s.lexer.pragmas["keep-precision"] = keepPrec
		f := cilFindFunction(s, name)
		if f == nil {
			t.Fatalf("function %s not found", name)
		}
		slotCharge, _ := s.autoCallerAccounting(f, CILFunctionCost(s, f))
		return slotCharge
	}
	// hStr returns a string and makes one INTEGER-returning call, so the temp
	// its copies need is not the one the hStr() call itself supplied.
	hStr := `
string hStr(integer p) {
    integer t = p + llGetFreeMemory();
    return (string)t;
}`
	// Per copy, whatever the destination: the __result variable (string) and
	// the body's one local (integer).  No parameter temp -- p is read-only and
	// the argument is a constant.
	perCopy := localMigCost(STRING) + localMigCost(INTEGER)
	intTemp := cilRetTempCost

	one := charge("hStr", hStr, `llOwnerSay(hStr(1));`)
	if want := perCopy + intTemp; one != want {
		t.Errorf("one copy, destination with no int-returning call: got %d, want %d", one, want)
	}
	// Same destination plus a call of its own returning the same type: the
	// temp is there either way, so it is not charged.
	oneHasInt := charge("hStr", hStr, `integer q = llGetFreeMemory();
    llOwnerSay(hStr(1) + (string)q);`)
	// (+ C89: this destination holds exactly two slots before the copy lands --
	// `q` and the temp of its own llGetFreeMemory call -- and four after, so
	// the two-slot discount it was getting is taken away.)
	if want := perCopy + cilTwoSlotDiscount; oneHasInt != want {
		t.Errorf("destination already calling an int-returning built-in: got %d, want %d", oneHasInt, want)
	}
	// A call of a DIFFERENT return type does not cover it.
	oneHasStr := charge("hStr", hStr, `llOwnerSay(llGetObjectName());
    llOwnerSay(hStr(1));`)
	if oneHasStr != one {
		t.Errorf("destination calling a string-returning built-in: got %d, want %d (an int temp is still needed)", oneHasStr, one)
	}
	// Two copies in one destination share the destination's single temp of
	// each type: the second copy adds its own slots and nothing else.
	two := charge("hStr", hStr, `llOwnerSay(hStr(1));
    llOwnerSay(hStr(2));`)
	if want := 2*perCopy + intTemp; two != want {
		t.Errorf("two copies in one destination: got %d, want %d (one shared int temp, not two)", two, want)
	}
	twoHasInt := charge("hStr", hStr, `integer q = llGetFreeMemory();
    llOwnerSay(hStr(1));
    llOwnerSay(hStr(2) + (string)q);`)
	if want := 2*perCopy + cilTwoSlotDiscount; twoHasInt != want {
		t.Errorf("two copies, destination already has the temp: got %d, want %d", twoHasInt, want)
	}
	// The callee's own return type buys NO exemption (C87).  C80 exempted it,
	// reasoning that the hSame() call the inlining removes was already holding
	// an integer temp in the destination; it was not.  A USER call carries no
	// return temp at all -- 0.0 bytes per method over 96 methods, measured live
	// 2026-08-13 -- so the destination gains an integer temp here that it did
	// not have before, and the copies pay for it.
	hSame := `
integer hSame(integer p) {
    integer t = p + llGetFreeMemory();
    return t;
}`
	same := charge("hSame", hSame, `llOwnerSay((string)hSame(1));`)
	if want := 2*localMigCost(INTEGER) + cilRetTempCost; same != want {
		t.Errorf("callee returning the type it calls: got %d, want %d (__result + local + the int temp the moved llGetFreeMemory needs)", same, want)
	}
	// ... unless the destination itself calls a built-in of that type, which is
	// the only way the temp is there in both worlds.
	sameHasInt := charge("hSame", hSame, `integer q = llGetFreeMemory();
    llOwnerSay((string)(hSame(1) + q));`)
	if want := 2*localMigCost(INTEGER) + cilTwoSlotDiscount; sameHasInt != want {
		t.Errorf("callee's type covered by the destination's own built-in call: got %d, want %d", sameHasInt, want)
	}
	// A USER call of that type in the destination does NOT cover it: it holds
	// no temp for the destination to share (C87).
	sameHasUserInt := charge("hSame", `integer other() { return 1; }`+hSame,
		`llOwnerSay((string)(hSame(1) + other()));`)
	if want := 2*localMigCost(INTEGER) + cilRetTempCost; sameHasUserInt != want {
		t.Errorf("destination's other int-returning call is a USER call: got %d, want %d (no temp to share)", sameHasUserInt, want)
	}
	// Void calls bring no temp with them.
	hVoid := `
string hVoid(integer p) {
    llResetTime();
    return (string)p;
}`
	void := charge("hVoid", hVoid, `llOwnerSay(hVoid(1));`)
	if want := localMigCost(STRING); void != want {
		t.Errorf("callee making only void calls: got %d, want %d (__result only)", void, want)
	}
	// Two distinct types moved in cost two temps, each at its own rate.
	hTwo := `
float hTwo(integer p) {
    integer t = p + llGetFreeMemory();
    if (llGetOwner() == NULL_KEY) return 0.0;
    return (float)t;
}`
	twoTypes := charge("hTwo", hTwo, `llOwnerSay((string)hTwo(1));`)
	if want := localMigCost(FLOAT) + localMigCost(INTEGER) + 2*cilRetTempCost; twoTypes != want {
		t.Errorf("callee calling two return types: got %d, want %d", twoTypes, want)
	}
}

// TestCILFunctionCost_ReturnTempPerDistinctType pins the C60 term: a method
// that makes value-returning calls holds one migratable temp per DISTINCT
// return type.  The slot is the same size for every type (C88, measured live
// 2026-08-13): four differently-typed built-ins read byte-identical in world,
// so it is cilRetTempCost and not the per-type LOCAL table.
//
// Measured live 2026-08-12 (64 copies, 8 bytes/copy resolution; the table is in
// cilcost_spill_test.go).  The two facts a per-call or a per-method charge gets
// wrong, and this asserts:
//
//	four calls of ONE type cost the same one slot as one call     (i4 == i1)
//	four calls of FOUR types cost four slots                      (t4)
func TestCILFunctionCost_ReturnTempPerDistinctType(t *testing.T) {
	cost := func(body string) CILCost {
		t.Helper()
		s := cilParseScript(t, "f() { "+body+" }\ndefault { state_entry() { f(); } }\n")
		f := cilFindFunction(s, "f")
		if f == nil {
			t.Fatal("function f not found")
		}
		return CILFunctionCost(s, f)
	}
	// A void call is the zero-temp reference; its CodeSize differs from the
	// value-returning shapes, so compare RuntimeBytes less BodySize.
	frame := func(c CILCost) int { return c.RuntimeBytes - c.BodySize }

	v1 := frame(cost(`llDie();`))
	i1 := frame(cost(`llGetFreeMemory();`))
	i4 := frame(cost(`llGetFreeMemory();llGetFreeMemory();llGetFreeMemory();llGetFreeMemory();`))
	t4 := frame(cost(`llGetFreeMemory(); llGetOwner(); llGetObjectName(); llGetTime();`))
	consumed := frame(cost(`llOwnerSay((string)llGetFreeMemory());`))

	if want := v1 + cilRetTempCost; i1 != want {
		t.Errorf("one int-returning call: frame %d, want %d (one int temp over a void call)", i1, want)
	}
	if i4 != i1 {
		t.Errorf("four calls of one type: frame %d, want %d (the temp is reused)", i4, i1)
	}
	if want := v1 + 4*cilRetTempCost; t4 != want {
		t.Errorf("four calls of four types: frame %d, want %d (one temp each)", t4, want)
	}
	// Not measured directly -- every C60 probe discarded its result -- but the
	// 2026-08-06 shapes whose results ARE consumed only fit with the temp
	// charged there too (see Documentation/CILCostModel.md).
	if consumed != i1 {
		t.Errorf("consumed result: frame %d, want %d (a consumed result takes the same temp)", consumed, i1)
	}
}

// TestCILFunctionCost_NoReturnTempForUserCall pins C87: the C60 return temp is
// charged for a BUILT-IN callee only.
//
// Measured live 2026-08-13, 96 destination methods per script, absolute
// llGetUsedMemory over a four-script multi-baseline whose readings all landed on
// the same 512-byte chunk boundary, so the cancellation is exact:
//
//	v1 37668  one void user call each    i1 38692  one int-returning user call
//	v2 41764  two                        i2 43812  two
//
//	D = (i1-v1) - [(i2-i1) - (v2-v1)] = 1024 - (5120-4096) = 0
//
// 0.0 bytes per method, where a real slot would have shown 96 x 37 = 3552.  The
// same for float, and the same whether the result is discarded or consumed.
// Cross-checked byte-exactly on autobench: `f0();f0();` 398, `f1();f1();` 422,
// and the MIXED `f0();f1();` 410 -- the exact average, so no second-type term.
// Positive control on the same rig: `integer x` costs +45, so the instrument
// separates a 37-45 byte slot cleanly and the null is not insensitivity.
//
// C60 inferred the user-call case rather than measuring it, and said so.
func TestCILFunctionCost_NoReturnTempForUserCall(t *testing.T) {
	const helpers = `u_void(integer p) { llSetText((string)p, <1,1,1>, 1.0); }
integer u_int(integer p) { return p + 1; }
float u_float(integer p) { return (float)p; }
`
	frame := func(body string) int {
		t.Helper()
		s := cilParseScript(t, helpers+"f() { "+body+" }\ndefault { state_entry() { f(); } }\n")
		f := cilFindFunction(s, "f")
		if f == nil {
			t.Fatal("function f not found")
		}
		c := CILFunctionCost(s, f)
		return c.RuntimeBytes - c.BodySize
	}
	v1 := frame(`u_void(1);`)
	if got := frame(`u_int(1);`); got != v1 {
		t.Errorf("discarded int-returning user call: frame %d, want %d (no return temp, C87)", got, v1)
	}
	if got := frame(`integer x = u_int(1) + 1;`); got != v1+localMigCost(INTEGER) {
		t.Errorf("consumed int-returning user call: frame %d, want %d (the local only, no return temp)", got, v1+localMigCost(INTEGER))
	}
	if got := frame(`u_int(1); u_float(1);`); got != v1 {
		t.Errorf("two distinct user return types: frame %d, want %d (neither takes a temp)", got, v1)
	}
	// A built-in in the same body still takes its temp, and the user calls
	// beside it add none.
	b1 := frame(`llGetFreeMemory();`)
	if got := frame(`llGetFreeMemory(); u_int(1); u_float(1);`); got != b1 {
		t.Errorf("built-in plus user calls: frame %d, want %d (only the built-in's temp)", got, b1)
	}
	// And the exported set the auto-inline accounting reads is built-ins only.
	s := cilParseScript(t, helpers+"f() { u_int(1); u_float(1); llGetOwner(); }\ndefault { state_entry() { f(); } }\n")
	rt := CILFunctionCost(s, cilFindFunction(s, "f")).RetTypes
	if len(rt) != 1 || rt[0] != LLKEY {
		t.Errorf("RetTypes = %v, want [key] (user callees excluded)", rt)
	}
}

// A component store is a read-modify-write of the whole vector, not a store,
// and it used to fall through the *LValue assertion in binopCost and be charged
// a flat 5 with its base never costed at all.  Forty stores into a local vector
// measured 512 bytes on 2026-08-25 and forty into a global 1024.
func TestComponentStoreIsAReadModifyWrite(t *testing.T) {
	forty := func(globals, localDecl, base string) int {
		body := ""
		for i := 0; i < 40; i++ {
			body += fmt.Sprintf("%s.x = %d.5; ", base, i)
		}
		tail := "\ndefault { state_entry() {} }\n"
		with := cilParseScript(t, globals+"f(){ "+localDecl+body+" }"+tail)
		without := cilParseScript(t, globals+"f(){ "+localDecl+" }"+tail)
		return CILFunctionCost(with, cilFindFunction(with, "f")).CodeSize -
			CILFunctionCost(without, cilFindFunction(without, "f")).CodeSize
	}
	local := forty("", "vector v; ", "v")
	if local < 40*cilFieldStore {
		t.Errorf("forty local component stores cost %d, want at least %d",
			local, 40*cilFieldStore)
	}
	// A global base costs more, by the same margin a global access costs
	// anywhere else in this file.
	global := forty("vector g;\n", "", "g")
	if d := global - local; d != 40*(cilFieldStoreGlobal-cilFieldStore) {
		t.Errorf("a global base cost %d more over forty stores, want %d",
			d, 40*(cilFieldStoreGlobal-cilFieldStore))
	}
}

// An if/else with BOTH branches terminating makes the method migrate, and pays
// cilReturnElsePenalty on top.  Rows are slbench --extra 4 readings from
// 2026-08-25; the model was 328 bytes under on the first of them before this.
func TestReturningIfElseMigrates(t *testing.T) {
	for _, tt := range []struct {
		name, fn, code string
		measured       int
	}{
		{"both branches return", "sa",
			"integer sa(integer a) { if (a > 0) { return a; } else { return 1; } }", 424},
		{"both return, void", "sc",
			"sc(integer a) { if (a > 0) { return; } else { return; } }", 407},
		{"both return, inside a loop", "sb",
			"integer sb(integer a) { integer i; for (i = 0; i < 2; ++i) " +
				"{ if (a > 0) { return a; } else { return 1; } } return 0; }", 485},
		// Neither of these triggers it: the else does not terminate.
		{"then returns, else assigns", "si",
			"integer si(integer a) { if (a > 0) { return a; } else { a = 1; } return a; }", 88},
		{"neither branch returns", "sd",
			"integer sd(integer a) { if (a > 0) { a = 2; } else { a = 1; } return a; }", 92},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := cilParseScript(t, tt.code+"\ndefault { state_entry() {} }\n")
			got := CILFunctionCost(s, cilFindFunction(s, tt.fn)).RuntimeBytes
			// Within 24: the residual on the migrating shapes is about 20 bytes
			// and is not yet explained, but it was 328 before.
			if d := got - tt.measured; d < -24 || d > 8 {
				t.Errorf("model %d against %d measured live (%+d)", got, tt.measured, d)
			}
		})
	}

	// The migration is what makes the cost scale with the frame: three
	// parameters cost far more than one, which a flat penalty could not do.
	one := cilParseScript(t, "integer u(integer a) { if (a > 0) { return a; } else { return 1; } }\ndefault { state_entry() {} }\n")
	three := cilParseScript(t, "integer u(integer a, integer b, integer c) { if (a > 0) { return a; } else { return 1; } }\ndefault { state_entry() {} }\n")
	d := CILFunctionCost(three, cilFindFunction(three, "u")).RuntimeBytes -
		CILFunctionCost(one, cilFindFunction(one, "u")).RuntimeBytes
	if d < 60 {
		t.Errorf("two more parameters cost %d; measured live at 96, and a frame "+
			"that did not migrate could not scale like that", d)
	}
}
