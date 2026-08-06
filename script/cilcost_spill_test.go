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
const userFns = `g_0(integer a) { llSetText((string)a, <1,1,1>, 1.0); }
g_1(integer a, integer b) { llSetText((string)a + (string)b, <1,1,1>, 1.0); }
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
}

// listElems is the length of the probe list literals.
const listElems = 20

// listLit builds `[0, 1, ... 19]` with element `at` replaced by a call
// (at < 0 for no call at all), then reads the list back so it is not dead.
func listLit(at int) string {
	s := "list L = ["
	for j := 0; j < listElems; j++ {
		if j > 0 {
			s += ", "
		}
		s += listElem(j, at)
	}
	return s + "]; llOwnerSay((string)llGetListLength(L));"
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
// The model is known to run about 30 bytes LOW, once, on any method that makes
// a value-returning call (characterised but not localised -- see the report
// filed with this change), so the tolerance has to admit that.  It is here to
// catch a coefficient going badly wrong, not to pin the fit.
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
