package script_test

// Calibration regression test for the CIL cost model (cilcost.go).
//
// Each case pairs an LSL function with the real Mono byte cost measured
// in-world by autobench (2026-06-02, +/- the noted margin).  The model's
// PreCILCost (unoptimized -- what the lslcomp snapshot sees) is compared against the
// measurement.  The test guards against gross regressions in the recalibrated
// coefficients (call bases, loop migration/back-edge, div/mod/sub, call spill);
// it is not a bit-exact fit, so the tolerance is the autobench margin plus
// slack, or 12% of the measurement, whichever is larger.  The two loop-and-call
// heavy rows now read HIGH by a few tens of bytes (`llAbs` x3 +22, ftos +56):
// C60 charged the return temp these bodies were missing, and where it lands on
// top of the loop rows' pre-existing +14 it overshoots.  Both are 2026-06-02
// autobench absolutes; the live-SL rig in cilcost_spill_test.go is the more
// direct evidence and it improves on every shape.
//
// To refresh: rerun the probes with ~/bin/autobench (see the autobench skill)
// and update the measured column.

import (
	"bytes"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

type calibCase struct {
	name     string // function whose RuntimeBytes we read from PreCILCost
	measured int    // autobench Size (real Mono bytes)
	pm       int    // autobench +/- margin
	src      string
}

func TestCILCostCalibration(t *testing.T) {
	cases := []calibCase{
		// straight-line, no call/loop: the model is exact here.
		{"foo_000", 39, 0, `foo_000(){}`},
		{"foo_000", 47, 0, `foo_000(){ integer a; integer b; integer c; integer d; }`},
		{"bmul_000", 52, 0, `bmul_000(string num, integer mul){ }`},
		// parameter access, measured 2026-08-08: a live param read costs 5,
		// not ldarg.s's 2.  The pre-recalibration model priced this body at
		// 57; the measured 65 is what caught the gap.
		{"foo_000", 65, 0, `foo_000(integer p){ integer x; x = p + p + p; }`},
		// void calls + migration base.
		{"foo_000", 344, 3, `foo_000(){ llOwnerSay(""); }`},
		{"foo_000", 384, 7, `string num; foo_000(){ llOwnerSay(num); llOwnerSay(num); }`},
		{"bmul_000", 432, 7, `string bmul_000(string num, integer mul){ llOwnerSay(num); return num; }`},
		{"foo_000", 496, 7, `foo_000(){ integer a; integer b; integer c; integer d; llOwnerSay(""); }`},
		// loops (migrate even with no call) + back-edge cost.
		{"foo_000", 448, 7, `foo_000(){ integer i; integer c; for (i = 0; i < 10; i++) c += 1; }`},
		{"foo_000", 416, 7, `foo_000(){ integer i; integer c; while (i) c = 0; }`},
		// value-returning calls (with and without being consumed by an operator).
		{"foo_000", 416, 7, `foo_000(){ integer n; n = llAbs(n); }`},
		{"foo_000", 496, 7, `foo_000(){ integer n; n = llAbs(n); n = llAbs(n); n = llAbs(n); }`},
		{"bmul_000", 432, 7, `integer bmul_000(string num){ return llSubStringIndex(num, num); }`},
		// the task's named examples (string + loop + call heavy).
		{"bmul", 976, 15, ftosSrc},
		{"ftos", 1792, 31, ftosSrc},
	}

	var out bytes.Buffer
	for _, c := range cases {
		r := script.New(nil).Parse(&out, "calib.lsl", []byte(c.src))
		if len(r.Errors) > 0 {
			t.Fatalf("parse error in %q: %v", c.src, r.Errors)
		}
		model := -1
		if r.PreCILCost != nil {
			for _, fc := range r.PreCILCost.Functions {
				if fc.Name == c.name {
					model = fc.RuntimeBytes
				}
			}
		}
		if model < 0 {
			t.Errorf("function %q not found in PreCILCost for %q", c.name, c.src)
			continue
		}
		resid := c.measured - model
		if resid < 0 {
			resid = -resid
		}
		tol := c.pm + 12
		if pct := c.measured * 12 / 100; pct > tol {
			tol = pct
		}
		if resid > tol {
			t.Errorf("%s: model %d vs measured %d (+/-%d): residual %d exceeds tolerance %d\n  src: %s",
				c.name, model, c.measured, c.pm, resid, tol, c.src)
		}
	}
}

// ftosSrc is the exact-decimal float32 printer from sl_bench/bench-f32-exact.lsl
// (bmul + ftos), heavy on string concatenation, loops, and builtin calls -- the
// task's concrete mis-estimated functions.
const ftosSrc = `string bmul(string num, integer mul) {
    integer carry = 0; string out = ""; integer i = llStringLength(num) - 1;
    for (; i >= 0; i--) {
        integer p = ((integer)llGetSubString(num, i, i)) * mul + carry;
        out = (string)(p % 10) + out; carry = p / 10;
    }
    while (carry > 0) { out = (string)(carry % 10) + out; carry /= 10; }
    return out;
}
string ftos(float f) {
    if (f == 0.0) return "0";
    string sign = "";
    if (f < 0) { sign = "-"; f = -f; }
    integer e = 0;
    while (f >= 16777216.0) { f *= 0.5; e++; }
    while (f < 8388608.0)   { f *= 2.0; e--; }
    string num = (string)((integer)f);
    integer i;
    if (e >= 0) {
        for (i = 0; i < e; i++) num = bmul(num, 2);
        return sign + num;
    }
    integer k = -e;
    for (i = 0; i < k; i++) num = bmul(num, 5);
    while (k > 0 && llGetSubString(num, -1, -1) == "0") { num = llGetSubString(num, 0, -2); k--; }
    if (k == 0) return sign + num;
    integer L = llStringLength(num);
    if (L <= k) {
        string z = "";
        for (i = 0; i < k - L; i++) z += "0";
        return sign + "0." + z + num;
    }
    return sign + llGetSubString(num, 0, L - k - 1) + "." + llGetSubString(num, L - k, -1);
}`
