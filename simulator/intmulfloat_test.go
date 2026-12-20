package simulator_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

// runUntilFault runs src unoptimized and returns what it said and the run-time
// error it stopped with, "" when it ran to the end.
func runUntilFault(t *testing.T, src string) (said, fault string) {
	t.Helper()
	p := script.New(nil)
	p.Pragmas = []string{"no-optimize"}
	result := p.Parse(&bytes.Buffer{}, "test", []byte(src))
	if result.Fatal || result.Script == nil || result.Script.Failed {
		for _, e := range result.Errors {
			t.Logf("parse error: %s:%d: %s", e.File, e.Line, e.Message)
		}
		t.Fatal("parse failed")
	}
	var buf bytes.Buffer
	sim := simulator.New(result.Script, nil, &buf)
	sim.Prim.Scripts = []*simulator.Sim{sim}
	func() {
		defer func() {
			if r := recover(); r != nil {
				msg, ok := r.(string)
				if !ok {
					panic(r)
				}
				fault = msg
			}
		}()
		sim.Drain("default")
	}()
	return strings.TrimSpace(buf.String()), fault
}

// The value of `integer *= float` is typed float, and SL does not run a method
// that uses it: the function or handler stops when it is called, before its
// first statement, with "Invalid IL code" -- even when the use is behind a
// condition that is never true.  Measured in SL, 3 of 3 runs (S31 follow-up,
// LOCAL/inworld-tasks/S31-followups-probe m02-m20 and x1-x3).  The simulator
// used to hand back the float product (10.500000 for 7 * 1.5).
func TestIntMulFloatValueStopsTheMethod(t *testing.T) {
	uses := []string{
		`s = (string)(i *= f);`,
		`s = (string)((i *= f) + 0.25);`,
		`s = (string)((i *= f) / 4);`,
		`s = (string)llGetListEntryType([i *= f], 0);`,
		`s = (string)((integer)(i *= f));`,
		`s = (string)llFabs(i *= f);`,
		`float x = (i *= f); s = (string)x;`,
		`if (i *= f) s = "t";`,
		`s = (string)(-(i *= f));`,
		`s = (string)((float)(i *= f));`,
		`s = (string)<i *= f, 0, 0>;`,
		`if (i0 == 12345) s = (string)(i *= f);`,
	}
	for _, use := range uses {
		src := `
string F(integer i0, float f) {
    llOwnerSay("F entered");
    integer i = i0;
    string s;
    ` + use + `
    return s;
}
default {
    state_entry() {
        llOwnerSay("start");
        llOwnerSay(F((integer)llList2String(["7"], 0), (float)llList2String(["1.5"], 0)));
        llOwnerSay("after");
    }
}`
		said, fault := runUntilFault(t, src)
		if said != "start" || !strings.HasPrefix(fault, "System.InvalidProgramException: Invalid IL code in F()") {
			t.Errorf("%s: said %q, fault %q; want \"start\" and Invalid IL code in F()", use, said, fault)
		}
	}
}

// In an event handler the handler itself stops, before its first statement.
func TestIntMulFloatValueStopsTheHandler(t *testing.T) {
	said, fault := runUntilFault(t, `
default {
    state_entry() {
        llOwnerSay("start");
        integer i = 7;
        float f = 1.5;
        llOwnerSay((string)(i *= f));
    }
}`)
	if said != "" || fault != "System.InvalidProgramException: Invalid IL code in state_entry()" {
		t.Errorf("said %q, fault %q", said, fault)
	}
}

// What SL runs: the statement form and the `for` clauses, where the value is
// discarded, and a float function that returns the value, whose caller gets
// NaN.  The target gets (integer) of the product rounded to float32: truncated
// toward zero, -2147483648 out of range.  Measured in SL (m01, m14, m18, m19,
// x4, x6-x8).
func TestIntMulFloatWhatSLRuns(t *testing.T) {
	said, fault := runUntilFault(t, `
integer G;
float R(integer i, float f) { return (i *= f); }
float RC(integer i, float f) { return (float)(i *= f); }
float RN(integer i, float f) { return -(i *= f); }
float RG(float f) { return (G *= f); }
integer Q(integer p, float f) { p *= f; return p; }
t(string a, string b) {
    integer i = (integer)llList2String([a], 0);
    float f = (float)llList2String([b], 0);
    i *= f;
    llOwnerSay(a + "*" + b + "=" + (string)i);
}
default {
    state_entry() {
        t("7", "1.5"); t("-7", "1.5"); t("3", "1.9"); t("-5", "0.5");
        t("16777217", "1.0"); t("1073741824", "4.0"); t("-1073741824", "4.0");
        integer i = 7;
        float f = 1.5;
        integer k;
        for (i *= f; k < 2; i *= f, ++k) ;
        llOwnerSay("for " + (string)i);
        llOwnerSay("Q " + (string)Q(7, 1.5));
        G = 7;
        llOwnerSay("ret " + (string)R(7, 1.5) + " " + (string)RC(7, 1.5) + " " +
            (string)RN(7, 1.5) + " " + (string)RG(1.5));
        llOwnerSay("G=" + (string)G);
    }
}`)
	want := strings.Join([]string{
		"7*1.5=10", "-7*1.5=-10", "3*1.9=5", "-5*0.5=-2",
		"16777217*1.0=16777216", "1073741824*4.0=-2147483648", "-1073741824*4.0=-2147483648",
		"for 22", "Q 10", "ret NaN NaN NaN NaN", "G=10",
	}, "\n")
	if fault != "" || said != want {
		t.Errorf("fault %q, said\n%s\nwant\n%s", fault, said, want)
	}
}
