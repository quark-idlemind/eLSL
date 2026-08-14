package script_test

// Live-Second-Life calibration of the CIL cost model's call-site and spill
// terms (cilcost.go).
//
// WHY THIS FILE EXISTS, AND WHY IT DOES NOT USE ~/bin/lslsize.
//
// The defect this guards against is a cost model whose per-shape DELTA has the
// wrong SIGN against reality, which is the failure that produced three
// successive wrong rulings on the CSE threshold (LOCAL/closed/S2.md).  The
// obvious oracle is `~/bin/lslsize`, and it is the wrong one: its RuntimeBytes
// column is not a measurement of heap, it is the Round-18 heap FORMULA
// evaluated on real CIL sizes.  Calibrating this model against it reproduces
// the bug rather than catching it.  Measured here, lslsize reports byte-
// identical RuntimeBytes (589) for `listChainCall` and `listChain` below, which
// differ by 785 bytes per copy in world.
//
// So the oracle is llGetUsedMemory() in live Second Life.  Each figure below is
// the MARGINAL cost of one copy of the named function: a script holding N
// identical-but-for-the-name copies was uploaded to Agni (region Haut Quai,
// 2026-08-06), llGetUsedMemory() read in state_entry, and the empty-driver
// baseline of 3364 subtracted before dividing by N.  llGetUsedMemory reports in
// 512-byte chunks, so the resolution of each figure is 512/N -- recorded in the
// `res` column and honoured by the tolerances.
//
// To refresh: rebuild the probe scripts (N copies of `fNN() { <body> }` plus a
// driver that prints llGetUsedMemory) and run them with `slprobe run`.

import (
	"bytes"
	"math"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// spillCase is one measured shape.  body is spliced into `f00() { ... }`;
// preamble is emitted ahead of it (the user-callable helpers).
type spillCase struct {
	name    string  // key used by the delta table
	body    string  // body of f00
	measure float64 // marginal heap bytes per copy, live SL
	res     float64 // measurement resolution, 512/copies
}

// userFns are the helpers the user-call shapes call.  They are instance
// methods, which is the whole point: a user call pushes 'this' before its first
// argument, so argument 0 of a user call spills and argument 0 of a (static)
// built-in call does not.
// u_int/u_float/u_void are the C87 round's helpers: the same body but for the
// return type, so that a shape's only variable is whether the user call it makes
// brings a value back.  An unused declaration costs f00 nothing, so declaring
// both helper sets here leaves every earlier row's model figure untouched.
const userFns = `g_0(integer a) { llSetText((string)a, <1,1,1>, 1.0); }
g_1(integer a, integer b) { llSetText((string)a + (string)b, <1,1,1>, 1.0); }
integer u_int(integer p) { return p + 1; }
float u_float(integer p) { return (float)p; }
key u_key(integer p) { return (key)((string)p); }
u_void(integer p) { llSetText((string)p, <1,1,1>, 1.0); }
`

var spillCases = []spillCase{
	// --- baselines: no call, and a void call (the migration base) -----------
	{"empty", ``, 38.4, 12.8},
	{"void1", `llDie();`, 337.9, 5.1},
	{"void3", `llDie();llDie();llDie();`, 396.8, 12.8},
	{"void6", `llDie();llDie();llDie();llDie();llDie();llDie();`, 486.4, 12.8},

	// --- locals: the per-type migration cost, which S10 confirmed ----------
	{"key1", `key k; llDie();`, 389.1, 5.1},
	{"key4", `key k1; key k2; key k3; key k4; llDie();`, 532.5, 5.1},
	{"int4", `integer a1; integer a2; integer a3; integer a4; llDie();`, 491.5, 5.1},

	// --- built-in call, call nested in argument 0 vs hoisted to a local -----
	// These two measure the SAME in world.  The model used to say the nested
	// form was 36 bytes DEARER, because it charged a spill for argument 0 of a
	// static call, where nothing is live yet.
	{"argCall", `key k; llOwnerSay((string)llGetOwner());`, 455.7, 5.1},
	{"argVar", `key k; k = llGetOwner(); llOwnerSay((string)k);`, 455.7, 5.1},

	// The same pair repeated N times: this is the shape the CSE threshold and
	// the auto-inline break-even are decided on, so its SLOPE has to be right.
	{"nested1", `llOwnerSay((string)llGetOwner());`, 419.8, 5.1},
	{"nested3", `llOwnerSay((string)llGetOwner());llOwnerSay((string)llGetOwner());llOwnerSay((string)llGetOwner());`, 563.2, 5.1},
	{"flat1", `key k = llGetOwner(); llOwnerSay((string)k);`, 445.4, 5.1},
	{"flat3", `key k = llGetOwner(); llOwnerSay((string)k);llOwnerSay((string)k);llOwnerSay((string)k);`, 517.1, 5.1},

	// --- built-in call, call nested in argument 1: one value IS live --------
	{"arg2Call", `llSay(0, llGetObjectName());`, 445.4, 5.1},
	{"arg2Flat", `string s; s = llGetObjectName(); llSay(0, s);`, 450.6, 5.1},

	// --- user call: 'this' is live, so even argument 0 spills ---------------
	{"uArg0Call", `g_0(llGetFreeMemory());`, 465.9, 5.1},
	{"uArg0Flat", `integer x; x = llGetFreeMemory(); g_0(x);`, 471.0, 5.1},
	{"uPlain", `g_0(0);`, 368.6, 5.1},
	{"uArg1Call", `g_1(0, llGetFreeMemory());`, 522.2, 5.1},
	{"uArg1Flat", `integer x; x = llGetFreeMemory(); g_1(0, x);`, 471.0, 5.1},

	// --- list literals and the `+` chain RewriteListLiterals produces -------
	// With no call among the elements the chain is cheaper, which is why the
	// pass exists.  Put ONE call-valued element in and the picture inverts,
	// and by how much depends on WHERE: a call is a preemption point that
	// spills every sibling already on the stack, and a literal evaluates left
	// to right while the chain's operands evaluate right to left.
	{"listLit", listLit(-1), 750.9, 8.5},
	{"listChain", listChain(-1), 648.5, 8.5},
	{"listLitCall0", listLit(0), 785.1, 8.5},
	{"listLitCall5", listLit(5), 989.9, 8.5},
	{"listLitCall10", listLit(10), 1186.1, 8.5},
	{"listChainCall0", listChain(0), 1442.1, 8.5},
	{"listChainCall10", listChain(10), 1049.6, 8.5},

	// --- TWO call-bearing statements in ONE method (C62) --------------------
	// Measured live 2026-08-12 (profile mge, `automate`), 16 copies of an
	// uncalled function, so 32 bytes per copy of resolution.  The single-
	// statement rows repeat the listLitCallN shapes above from an independent
	// run -- 768.0 vs 785.1, 960.0 vs 989.9, 1184.0 vs 1186.1 -- and it is
	// their DIFFERENCE from the two-statement rows that matters here.
	//
	// two0 is the control: two statements each holding a call but with nothing
	// live at it, so it prices a second statement's STRUCTURE (448) with its
	// spill set to zero.  Then, with spill(5)=192 and spill(10)=416:
	//
	//	both   per-site predicts 1184+448+192 = 1824;  max predicts 1632.  Got 1632.
	//	two10  per-site predicts 1184+448+416 = 2048;  max predicts 1632.  Got 1664.
	//
	// The spill is therefore charged once per METHOD, sized by the MAXIMUM over
	// the method's preemption points -- not once per site, and not flat per
	// method either (it still scales with depth within one statement).
	{"one0", listLit(0), 768.0, 32.0},
	{"one5", listLit(5), 960.0, 32.0},
	{"one10", listLit(10), 1184.0, 32.0},
	{"two0", listLitVar(0, "L1") + " " + listLitVar(0, "L2"), 1216.0, 32.0},
	{"both", listLitVar(10, "L1") + " " + listLitVar(5, "L2"), 1632.0, 32.0},
	{"two10", listLitVar(10, "L1") + " " + listLitVar(10, "L2"), 1664.0, 32.0},

	// --- the RETURN TEMP: one migratable slot per distinct return type (C60) -
	// Measured live 2026-08-12 (profile mge, `automate`), 64 copies of an
	// uncalled function, so 8 bytes per copy of resolution.  The run reported
	// each shape with an EMPTY-BODY script as its baseline, i.e. the figures
	// exclude the empty function's own 40 bytes; 40 is added back here so that
	// these rows are on the same scale as every other row in this table (each
	// is the whole marginal cost of one copy of f00).  Two shapes appear in
	// both runs and agree within resolution, which is what licenses the shift:
	// v1 336 vs void1 337.9, v3 400 vs void3 396.8.
	//
	// Fitting v1/v3 gives a method base of 264+40 and 32 per void call.  Beyond
	// that per-call cost, the FIRST call of each return type carries a one-time
	// term: int 40, string 40, float 40, key 56 -- migratable-local magnitude.
	// ii/kk/ss/ff/i4 show that a second (or fourth) call of the SAME type adds
	// only its per-call cost, so it is not per call; i4 (four calls, one type)
	// 496 against t4 (four calls, four types) 608 shows it is not once per
	// method either.  iiL/ikL show the temp does not share the local pool: two
	// int locals cost 72 on a void-call method, while adding an int and a key
	// local to a method that already holds int and key temps costs 96.
	{"v1", `llDie();`, 336.0, 8.0},
	{"v3", `llDie();llDie();llDie();`, 400.0, 8.0},
	{"i1", `llGetFreeMemory();`, 384.0, 8.0},
	{"ii", `llGetFreeMemory(); llGetFreeMemory();`, 424.0, 8.0},
	{"i3", `llGetFreeMemory();llGetFreeMemory();llGetFreeMemory();`, 464.0, 8.0},
	{"i4", `llGetFreeMemory();llGetFreeMemory();llGetFreeMemory();llGetFreeMemory();`, 496.0, 8.0},
	{"k1", `llGetOwner();`, 392.0, 8.0},
	{"kk", `llGetOwner(); llGetOwner();`, 424.0, 8.0},
	{"s1", `llGetObjectName();`, 384.0, 8.0},
	{"ss", `llGetObjectName(); llGetObjectName();`, 424.0, 8.0},
	{"f1", `llGetTime();`, 384.0, 8.0},
	{"ff", `llGetTime(); llGetTime();`, 424.0, 8.0},
	{"ik", `llGetFreeMemory(); llGetOwner();`, 448.0, 8.0},
	{"ki", `llGetOwner(); llGetFreeMemory();`, 448.0, 8.0},
	{"iks", `llGetFreeMemory(); llGetOwner(); llGetObjectName();`, 536.0, 8.0},
	{"t4", `llGetFreeMemory(); llGetOwner(); llGetObjectName(); llGetTime();`, 608.0, 8.0},
	{"iiL", `integer a; integer b; llDie();`, 408.0, 8.0},
	{"ikL", `integer a; key b; llGetFreeMemory(); llGetOwner();`, 544.0, 8.0},

	// --- the return temp is a BUILT-IN's alone (C87) ------------------------
	// Measured live 2026-08-13 (profile mge, `automate`, sl_bench/bench-slot-*),
	// 100 copies of an uncalled f00, so 5.12 bytes per copy of resolution.
	//
	// This sub-round is baselined differently from every other row above, and
	// better: `bench-slot-b0` is the SAME script with the copies removed, so the
	// helper functions' own cost cancels instead of being spread over N.  (That
	// spreading is why the 2026-08-06 user-call rows -- whose g_0/g_1 helpers
	// were never subtracted -- sit a few bytes high.)  Absolute readings:
	//
	//	b0 4388 (baseline)  bv 37668  bi 42788  uv 39716  ui 41252  uf 41252  vL 44324
	//
	// The whole round in four numbers, per copy:
	//
	//	built-in, void -> int-returning   uBI - uBV = 384.00 - 332.80 = +51.2
	//	USER,     void -> int-returning   uUI - uUV = 368.64 - 353.28 = +15.4
	//	USER,     void -> float           identical to the int row, to the byte
	//	positive control, one int local   uVL - uUV = 399.36 - 353.28 = +46.1
	//
	// A built-in's value-returning call buys the return itself (~10) AND a
	// migratable temp (~37-40).  A user call buys the return (~13) and NOTHING
	// ELSE, while the same rig resolves a real slot at +46.  The four-script
	// multi-baseline of sl_bench/results.md (96 destination methods, D = 0.0
	// bytes/method) says the same thing from a different rig shape; this one is
	// on the same instrument as every row above it.
	//
	// Before C87 the model read ret_ui +36.4 and ret_uf +39.4 HIGH -- exactly one
	// temp slot each -- and every other row here to within 6.4.
	{"ret_bv", `llDie();`, 332.8, 5.12},
	{"ret_bi", `llGetFreeMemory();`, 384.0, 5.12},
	{"ret_uv", `u_void(1);`, 353.3, 5.12},
	{"ret_ui", `u_int(1);`, 368.6, 5.12},
	{"ret_uf", `u_float(1);`, 368.6, 5.12},
	{"ret_vL", `integer a; u_void(1);`, 399.4, 5.12},

	// --- the return temp costs the SAME for every type (C88) ----------------
	// Measured live 2026-08-13 (profile mge, `automate`, sl_bench/bench-mix-*,
	// bench-mix2-*, bench-mix4-*), the C87 rig unchanged: 100 uncalled copies of
	// f00, baselined against the same script with the copies removed, so 5.12
	// bytes per copy of resolution and the helpers cancel.  The baseline read
	// 4388 in all three rounds, and three shapes were repeated across rounds and
	// came back byte-identical (bi2/e08 46372, bik/e09 48932, b3t/e10 57636).
	//
	// Absolute llGetUsedMemory, one call each of four differently-typed 0-arg
	// built-ins -- and TWO calls each:
	//
	//	one call    llGetFreeMemory 42788   llGetOwner      42788
	//	            llGetObjectName 42788   llGetTime       42788
	//	two calls   46372            46372            46372            46372
	//
	// Byte-identical, four types, two call counts.  A temp is therefore NOT
	// priced by localMigCost, which is a LOCAL's table and does vary by type on
	// this same rig and round: one int local reads 42276 (+40.96/copy over
	// `llDie();`) and one key local 43300 (+51.20).  Hence cilRetTempCost.
	//
	// The rest of the round fixes the coefficients these rows rest on.  Per
	// copy, over the 4388 baseline: `llDie();` x1/x2/x3 = 337.92/363.52/394.24,
	// so a void built-in call is 28.2 and the method base 308.9;
	// `llGetFreeMemory();` x1..x5 = 384.00/419.84/460.80/496.64/537.60, so a
	// value-returning one is 38.4 (10.2 more, which is cilBuiltinCallRet to the
	// byte) and the FIRST one carries 35.8-36.7 beyond that -- the temp.
	//
	// The temp count is the number of distinct types and nothing else: two
	// DIFFERENT int-returning built-ins (llGetFreeMemory + llGetUsedMemory)
	// read 46372, exactly two calls of one; and 2 types cost the same at 2, 3,
	// 4 and 5 calls (48932 / 52516 / 56100 / 60196, i.e. flat once the extra
	// calls are taken off).
	{"c88_bk1", `llGetOwner();`, 384.0, 5.12},
	{"c88_bs1", `llGetObjectName();`, 384.0, 5.12},
	{"c88_bf1", `llGetTime();`, 384.0, 5.12},
	{"c88_bk2", `llGetOwner(); llGetOwner();`, 419.8, 5.12},
	{"c88_bf2", `llGetTime(); llGetTime();`, 419.8, 5.12},
	{"c88_bi5", `llGetFreeMemory();llGetFreeMemory();llGetFreeMemory();llGetFreeMemory();llGetFreeMemory();`, 537.6, 5.12},
	{"c88_bd2", `llGetFreeMemory(); llGetUsedMemory();`, 419.8, 5.12},
	{"c88_bks", `llGetOwner(); llGetObjectName();`, 445.4, 5.12},
	{"c88_bsf", `llGetObjectName(); llGetTime();`, 440.3, 5.12},

	// --- call CLASS is purely additive: there is no mix term (C88) ----------
	// C87 left open a term "keyed on the MIX of call classes", on a reported
	// +20.5 for a user-int call beside a built-in-int one.  Measured directly,
	// it is not there: a built-in int call and a user int call in one method
	// cost the sum of their parts to within one resolution unit, at three
	// different splits.  (Per copy: 450.56 / 486.40 / 512.00 against 446.50 /
	// 484.90 / 509.99 predicted from the single-class coefficients above plus a
	// user value call at 63.5.)  The 2026-08-06 user rows and the C87 ret_* rows
	// already pinned the user side; these pin the two classes together.
	{"c88_mi2", `llGetFreeMemory(); u_int(1);`, 450.6, 5.12},
	{"c88_m21", `llGetFreeMemory(); llGetFreeMemory(); u_int(1);`, 486.4, 5.12},
	{"c88_m12", `llGetFreeMemory(); u_int(1); u_int(1);`, 512.0, 5.12},
	{"c88_uik", `u_int(1); u_key(1);`, 430.1, 5.12},
	{"c88_ukk", `u_key(1); u_key(1);`, 430.1, 5.12},
}

// listElems is the length of the probe list literals.
const listElems = 20

// listLit builds `[0, 1, ... 19]` with element `at` replaced by a call
// (at < 0 for no call at all), then reads the list back so it is not dead.
func listLit(at int) string { return listLitVar(at, "L") }

// listLitVar is listLit under a caller-chosen variable name, so that two of
// them can be spliced into one function body (the C62 two-statement shapes).
// The name is not priced by the model -- a local is addressed by slot -- so
// listLit and listLitVar cost the same.
func listLitVar(at int, v string) string {
	s := "list " + v + " = ["
	for j := 0; j < listElems; j++ {
		if j > 0 {
			s += ", "
		}
		s += listElem(j, at)
	}
	return s + "]; llOwnerSay((string)llGetListLength(" + v + "));"
}

// listChain builds the same list as `(list)0 + 1 + ... + 19`, which is what
// RewriteListLiterals emits for listLit's input.
func listChain(at int) string {
	s := "list L = (list)" + listElem(0, at)
	for j := 1; j < listElems; j++ {
		s += " + " + listElem(j, at)
	}
	return s + "; llOwnerSay((string)llGetListLength(L));"
}

func listElem(j, at int) string {
	if j == at {
		return "llGetUnixTime()"
	}
	return itoa(j)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// modelCost returns the model's RuntimeBytes for f00 built from body.
func modelCost(t *testing.T, body string) int {
	t.Helper()
	src := userFns + "f00() { " + body + " }\n"
	var out bytes.Buffer
	r := script.New(nil).Parse(&out, "spill.lsl", []byte(src))
	if len(r.Errors) > 0 {
		t.Fatalf("parse error in %q: %v", src, r.Errors)
	}
	if r.PreCILCost == nil {
		t.Fatalf("no PreCILCost for %q", src)
	}
	for _, fc := range r.PreCILCost.Functions {
		if fc.Name == "f00" {
			return fc.RuntimeBytes
		}
	}
	t.Fatalf("f00 not found in PreCILCost for %q", src)
	return 0
}

// TestCILCostVsLiveSL checks the model's absolute agreement with world.
//
// The tolerance is loose on purpose: this is here to catch a coefficient going
// badly wrong, not to pin the fit.  It is not slack the model needs -- since
// C60 charged the return temp the residual over this table runs +5.0 mean,
// 9.0 mean absolute (it was -30.7 / 30.8, with every value-returning shape on
// the low side).  Do NOT widen it to admit a new shape that misses.
func TestCILCostVsLiveSL(t *testing.T) {
	for _, c := range spillCases {
		model := float64(modelCost(t, c.body))
		resid := math.Abs(model - c.measure)
		tol := c.res + 60
		if pct := c.measure * 0.10; pct > tol {
			tol = pct
		}
		if resid > tol {
			t.Errorf("%s: model %.0f vs live SL %.1f (+/-%.1f): residual %.1f exceeds tolerance %.1f\n  body: %s",
				c.name, model, c.measure, c.res, resid, tol, c.body)
		}
	}
}

// deltaCase is a pair of shapes whose DIFFERENCE the model has to get right.
//
// This is the test the previous rounds lacked.  An absolute-cost table lets a
// model be uniformly wrong and still pass; every size decision in the compiler
// -- shouldAutoInline, the CSE threshold, #pragma show-savings -- is made on a
// difference, and a difference can have the wrong sign while both endpoints
// look plausible.
type deltaCase struct {
	a, b string // spillCases names; delta is measured(b) - measured(a)
	why  string
}

var deltaCases = []deltaCase{
	// Hoisting a call out of a built-in's FIRST argument buys nothing: the
	// model said it saved 36 bytes.
	{"argCall", "argVar", "a call in argument 0 of a static call has nothing to spill"},
	// ... but out of a LATER argument it does cost, so the sign must flip.
	{"arg2Call", "arg2Flat", "argument 1 is reached with argument 0 live"},
	// ... and a user call pushes 'this', so even argument 0 has one live value
	// and hoisting is a wash again.
	{"uArg0Call", "uArg0Flat", "'this' is live across argument 0 of an instance call"},
	{"uArg1Call", "uArg1Flat", "'this' plus argument 0 are live across argument 1"},
	// The CSE / auto-inline slope: three uses of a cached call vs three raw.
	{"nested1", "nested3", "two more nested built-in call sites"},
	{"flat1", "flat3", "two more cached uses"},
	{"nested3", "flat3", "caching three uses of a nullary built-in"},
	// Void call sites, the cleanest per-call-site measurement there is.
	{"void1", "void6", "five more void built-in call sites"},
	// RewriteListLiterals, in both directions.
	{"listLit", "listChain", "the chain beats the literal when no element calls"},
	{"listLitCall0", "listChainCall0", "and loses badly when element 0 calls"},
	{"listLitCall0", "listLitCall10", "a call spills every element evaluated before it"},
	{"listChainCall0", "listChainCall10", "operands evaluate right to left, so the chain is the mirror"},
	// Locals: the migration table S10 confirmed.
	{"int4", "key4", "four keys migrate dearer than four integers"},
	{"void1", "key4", "four key locals in a migrating method"},
	// C62: what a SECOND call-bearing statement adds to a method.  These are
	// the deltas the per-method maximum exists for, and the first thing a
	// regression to per-site charging would break.
	{"one0", "two0", "a second call-bearing statement with nothing live at its call"},
	{"one10", "both", "a shallower second statement adds structure but no spill"},
	{"one10", "two10", "a second statement no deeper than the first adds no spill either"},
	// C87: the return temp is a BUILT-IN's alone.  These three deltas are one
	// round, one baseline and one variable each, so they are the sharpest
	// statement of it -- and the last is the round's own positive control,
	// without which the flat user-call deltas would only show the instrument
	// cannot see a slot.
	{"ret_bv", "ret_bi", "a built-in's returned value takes a migratable temp"},
	{"ret_uv", "ret_ui", "a USER call's returned value takes none"},
	{"ret_uv", "ret_uf", "and none for a float either"},
	{"ret_uv", "ret_vL", "positive control: one int local IS resolved, at +46"},
	// C88: a second DISTINCT built-in return type costs a temp; a second call
	// of a type already held costs none, and neither does a second built-in.
	{"c88_bk2", "c88_bks", "a second distinct return type buys a second temp"},
	{"ret_bi", "c88_bd2", "a second built-in of the SAME type buys no temp"},
}

// TestCILReturnTempIsTypeIndependent pins C88's finding: the migratable temp a
// method holds for a value-returning built-in costs the SAME for every return
// type, so it is priced by cilRetTempCost and not by localMigCost, which is a
// LOCAL's per-type table.
//
// Live, 100 copies each (sl_bench/bench-mix-*, bench-mix2-*): one call of
// llGetFreeMemory, llGetOwner, llGetObjectName and llGetTime read 42788 -- the
// same number, four times -- and two calls of each read 46372, likewise.  On
// the same rig and in the same round a LOCAL does vary by type: one int local
// 42276, one key local 43300.
//
// Before C88 the model charged localMigCost, giving 381/384/380/384 for the
// four one-call shapes, so this fails against it.
func TestCILReturnTempIsTypeIndependent(t *testing.T) {
	for _, group := range [][]string{
		{`llGetFreeMemory();`, `llGetOwner();`, `llGetObjectName();`, `llGetTime();`},
		{`llGetFreeMemory(); llGetFreeMemory();`, `llGetOwner(); llGetOwner();`,
			`llGetObjectName(); llGetObjectName();`, `llGetTime(); llGetTime();`},
	} {
		want := modelCost(t, group[0])
		for _, body := range group[1:] {
			if got := modelCost(t, body); got != want {
				t.Errorf("return temp is type-dependent: %q costs %d but %q costs %d;"+
					" live SL reads them byte-identical", group[0], want, body, got)
			}
		}
	}
	// ... and the temp is real: dropping the value-returning call for a void
	// one has to cost a whole slot, whichever type it returned.
	base := modelCost(t, `llDie();`)
	for _, body := range []string{`llGetOwner();`, `llGetTime();`} {
		if d := modelCost(t, body) - base; d < 40 || d > 52 {
			t.Errorf("%q over llDie(); is %d, want the call's return (~10) plus one temp (~36)", body, d)
		}
	}
}

func TestCILCostDeltaSigns(t *testing.T) {
	byName := map[string]spillCase{}
	for _, c := range spillCases {
		byName[c.name] = c
	}
	for _, d := range deltaCases {
		a, ok := byName[d.a]
		if !ok {
			t.Fatalf("unknown shape %q", d.a)
		}
		b, ok := byName[d.b]
		if !ok {
			t.Fatalf("unknown shape %q", d.b)
		}
		measured := b.measure - a.measure
		model := float64(modelCost(t, b.body) - modelCost(t, a.body))
		// Resolution of the difference of two chunk-quantised readings.
		res := a.res + b.res

		if math.Abs(measured) <= res {
			// World says "no difference we can see".  The model may not claim
			// a big one either way -- this is the assertion that fails on the
			// argument-0 spill bug (model -36, world 0.0 +/- 10.2).
			if math.Abs(model) > 3*res {
				t.Errorf("%s -> %s: world sees no difference (%.1f +/- %.1f) but model says %.0f\n  why: %s",
					d.a, d.b, measured, res, model, d.why)
			}
			continue
		}
		if (measured > 0) != (model > 0) {
			t.Errorf("%s -> %s: SIGN: world %+.1f (+/-%.1f), model %+.0f\n  why: %s",
				d.a, d.b, measured, res, model, d.why)
			continue
		}
		tol := 3 * res
		if pct := math.Abs(measured) * 0.35; pct > tol {
			tol = pct
		}
		if math.Abs(model-measured) > tol {
			t.Errorf("%s -> %s: world %+.1f (+/-%.1f), model %+.0f, off by %.1f > %.1f\n  why: %s",
				d.a, d.b, measured, res, model, math.Abs(model-measured), tol, d.why)
		}
	}
}

// --- statement-level calibration of the list literal vs `+` chain -----------
//
// The shapes above are whole FUNCTIONS, which is the right granularity for the
// migration base and the call-site bases.  It is the wrong one for
// RewriteListLiterals: what that pass decides, per list literal, is which of
// two spellings of ONE STATEMENT to emit, and the difference between them is
// tens of bytes, well under a function-level measurement's resolution.
//
// So this table is statement-level.  Each row is a whole script holding
// `copies` copies of `stmt` in an uncalled function, and `used` is the
// llGetUsedMemory() it reported in live Second Life (Agni, Haut Quai,
// 2026-08-06).  Only the DIFFERENCE between two rows of the same group and the
// same copy count means anything -- the absolute reading includes a script base
// nobody measured -- and at 512 copies that difference resolves to 1 byte.
//
// This is what caught the model's `(list)` cast cost: it was a flat 15, which
// made the chain look 5 bytes DEARER than the literal for a list of strings
// when world says it is 5 cheaper.  Acting on that would have kept the literal
// at 4171 corpus sites, every one of them a small loss.
type listShape struct {
	group  string // rows are comparable only within a group (same globals)
	name   string
	stmt   string
	copies int
	used   int // llGetUsedMemory of the whole script, live SL
}

// listGlobals is the global block every listShape script declares.  It is
// identical across all of them, so it cancels in every difference taken here.
const listGlobals = "list gL;\nlist gM;\nstring gS;\ninteger gI;\n"

var listShapes = []listShape{
	// Group q: does the delta depend on the number of elements?  For a
	// reference-typed element it does not (both spellings pay 10 a head); for a
	// value type the literal pays 5 more per element for the box.
	{"q", "s1lit", `gL = ["a"];`, 512, 18292},
	{"q", "s1chn", `gL = (list)"a";`, 512, 15732},
	{"q", "s2lit", `gL = ["a", "b"];`, 512, 23412},
	{"q", "s2chn", `gL = (list)"a" + "b";`, 512, 20852},
	{"q", "s3lit", `gL = ["a", "b", "c"];`, 512, 28532},
	{"q", "s3chn", `gL = (list)"a" + "b" + "c";`, 512, 25972},
	{"q", "s6lit", `gL = ["a", "b", "c", "d", "e", "f"];`, 256, 23924},
	{"q", "s6chn", `gL = (list)"a" + "b" + "c" + "d" + "e" + "f";`, 256, 22388},
	{"q", "i1lit", `gL = [1];`, 512, 20852},
	{"q", "i1chn", `gL = (list)1;`, 512, 18292},
	{"q", "i2lit", `gL = [1, 2];`, 512, 28532},
	{"q", "i2chn", `gL = (list)1 + 2;`, 512, 23412},
	{"q", "i3lit", `gL = [1, 2, 3];`, 512, 36212},
	{"q", "i3chn", `gL = (list)1 + 2 + 3;`, 512, 28532},
	{"q", "i6lit", `gL = [1, 2, 3, 4, 5, 6];`, 256, 31604},
	{"q", "i6chn", `gL = (list)1 + 2 + 3 + 4 + 5 + 6;`, 256, 23924},
	// Appending to an existing list: tightenListChains drops the cast, so the
	// rewrite is a bigger win here than for a standalone literal.
	{"q", "aplit", `gL = gM + ["a", "b"];`, 128, 10100},
	{"q", "apchn", `gL = gM + "a" + "b";`, 128, 8564},

	// Group r splits the difference the q rows only measure jointly: against a
	// plain store of the same value, how much does wrapping it in a list cost?
	// This is what says the correction belongs in the CAST and not in the list
	// literal's newobj -- the literal's 5/10 per element was already right.
	{"r", "strStore", `gS = "a";`, 512, 13194},
	{"r", "strLit", `gL = ["a"];`, 512, 18314},
	{"r", "strCast", `gL = (list)"a";`, 512, 15754},
	{"r", "intStore", `gI = 1;`, 512, 13194},
	{"r", "intLit", `gL = [1];`, 512, 20874},
	{"r", "intCast", `gL = (list)1;`, 512, 18314},
}

// modelStmtCopies is how many copies of a statement the model is asked about.
// Taking a difference over several copies divides out the 4-byte body
// alignment, exactly as the live probe divides out the script base.
const modelStmtCopies = 16

// modelListStmt returns the model's marginal RuntimeBytes for one copy of stmt.
func modelListStmt(t *testing.T, stmt string) float64 {
	t.Helper()
	body := ""
	for i := 0; i < modelStmtCopies; i++ {
		body += stmt + " "
	}
	full := modelListFn(t, body)
	empty := modelListFn(t, "")
	return float64(full-empty) / modelStmtCopies
}

// modelListFn returns RuntimeBytes for `probe() { body }` under listGlobals.
func modelListFn(t *testing.T, body string) int {
	t.Helper()
	src := listGlobals + "probe() { " + body + " }\n" +
		"default { state_entry() { probe(); } }\n"
	var out bytes.Buffer
	r := script.New(nil).Parse(&out, "liststmt.lsl", []byte(src))
	if len(r.Errors) > 0 {
		t.Fatalf("parse error in %q: %v", src, r.Errors)
	}
	if r.PreCILCost == nil {
		t.Fatalf("no PreCILCost for %q", src)
	}
	for _, fc := range r.PreCILCost.Functions {
		if fc.Name == "probe" {
			return fc.RuntimeBytes
		}
	}
	t.Fatalf("probe not found in PreCILCost for %q", src)
	return 0
}

// listDeltas are the pairs whose difference the model has to reproduce.  Every
// one of them is a decision RewriteListLiterals makes.
var listDeltas = []deltaCase{
	{"s1lit", "s1chn", "one string: the chain is the literal less the newobj"},
	{"s2lit", "s2chn", "two strings: no per-element difference for a reference type"},
	{"s3lit", "s3chn", "three strings: still the same constant"},
	{"s6lit", "s6chn", "six strings: still the same constant"},
	{"i1lit", "i1chn", "one integer: the box makes the cast dearer than for a string"},
	{"i2lit", "i2chn", "two integers: 5 a head for the box the chain does not pay"},
	{"i3lit", "i3chn", "three integers"},
	{"i6lit", "i6chn", "six integers: the slope has to hold out to six"},
	{"aplit", "apchn", "appending to a list: tightenListChains drops the cast too"},
	{"strStore", "strLit", "a one-string literal over a plain string store"},
	{"strStore", "strCast", "a (list) cast of a string is one append, not a newobj plus one"},
	{"intStore", "intLit", "a one-integer literal over a plain integer store"},
	{"intStore", "intCast", "a (list) cast of an integer boxes, so it is 5 dearer"},
}

func TestCILCostListStatementDeltas(t *testing.T) {
	byName := map[string]listShape{}
	for _, s := range listShapes {
		byName[s.name] = s
	}
	for _, d := range listDeltas {
		a, ok := byName[d.a]
		if !ok {
			t.Fatalf("unknown list shape %q", d.a)
		}
		b, ok := byName[d.b]
		if !ok {
			t.Fatalf("unknown list shape %q", d.b)
		}
		if a.group != b.group || a.copies != b.copies {
			t.Fatalf("%s -> %s: not comparable (group %q/%q, copies %d/%d)",
				d.a, d.b, a.group, b.group, a.copies, b.copies)
		}
		// llGetUsedMemory reports in 512-byte chunks, so one copy resolves to
		// 512/copies.
		res := 512.0 / float64(a.copies)
		measured := float64(b.used-a.used) / float64(a.copies)
		model := modelListStmt(t, b.stmt) - modelListStmt(t, a.stmt)
		tol := 2 * res
		if math.Abs(model-measured) > tol {
			t.Errorf("%s -> %s: world %+.1f (+/-%.1f), model %+.1f, off by %.1f > %.1f\n  why: %s",
				d.a, d.b, measured, res, model, math.Abs(model-measured), tol, d.why)
		}
	}
}
