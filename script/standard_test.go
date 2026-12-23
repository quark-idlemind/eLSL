package script

import (
	"bytes"
	"testing"

	"github.com/quark-idlemind/elsl/script/definitions"
)

// TestCheckStandard: what SL's compiler said of each body of f, 2026-12-22
// (beta grid), against CheckStandard.
func TestCheckStandard(t *testing.T) {
	defs, err := definitions.Load(definitions.Source, definitions.Cache, 1<<62)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		body    string
		refused bool
	}{
		// A state change in a function.
		{`if (g) state b;`, false},
		{`if (g) { state b; }`, false},
		{`if (g) { { state b; } }`, false},
		{`{ if (g) state b; }`, false},
		{`while (g) state b;`, false},
		{`do state b; while (g);`, false},
		{`for (; g; ) state b;`, false},
		{`if (g) ; else if (g) state b;`, false},
		{`while (g) { if (g) ; else state b; }`, false},
		{`state b;`, true},
		{`{ state b; }`, true},
		{`if (g) ; state b;`, true},
		{`if (g) return; state b;`, true},
		{`if (g) ; else state b;`, true},
		{`if (g) state b; else ;`, true},
		{`if (g) ; else if (g) state b; else ;`, true},
		// A declaration on its own.
		{`if (g) { integer x = 1; }`, false},
		{`if ((integer)"1") g = 1; integer x = 1;`, false},
		{`do g = 0; while (g); integer x = 1;`, false},
		{`if (g) integer x = 1;`, true},
		{`if (g) ; else integer x = 1;`, true},
		{`while ((g)) integer x = 1;`, true},
		{`for (; g; ) integer x = 1;`, true},
		{`do integer x = 1; while (g);`, true},
		{`string s = "if (g) integer x"; // if (g) integer x`, false},
		// A part of a constant.
		{`vector v = ZERO_VECTOR; float x = v.x;`, false},
		{`float x = ZERO_VECTOR.x;`, true},
		{`float x = ZERO_ROTATION.s;`, true},
		{`float x = TOUCH_INVALID_TEXCOORD.x;`, true},
		// Something other than a number in a vector.
		{`vector v = <1, 2.5, g>;`, false},
		{`vector v = <1, 2, "3">;`, true},
		{`key k; rotation r = <1, 2, 3, k>;`, true},
		// Nothing, used as something.
		{`nothing();`, false},
		{`(nothing());`, false},
		{`for (nothing(); g; nothing()) ;`, false},
		{`if (nothing()) ;`, true},
		{`while (nothing()) ;`, true},
		{`string s = (string)nothing();`, true},
		{`list l = [1, llResetTime()];`, true},
		{`vector v = <1, 2, nothing()>;`, true},
		{`integer i = llSetText("", ZERO_VECTOR, 0);`, true},
	} {
		src := []byte("integer g;\nnothing() { }\nf() {\n" + tt.body + "\n}\n" +
			"default { state_entry() { f(); } }\nstate b { state_entry() { } }\n")
		p := New(defs)
		p.Pragmas = []string{"standard", "no-optimize"}
		r := p.Parse(&bytes.Buffer{}, "t.lsl", src)
		if r.Fatal || r.Script == nil || r.Script.Failed {
			t.Errorf("%s: did not parse: %v", tt.body, r.Errors)
			continue
		}
		errs := r.Script.CheckStandard(defs, "t.lsl", src)
		if tt.refused != (len(errs) > 0) {
			t.Errorf("%s: got %v, refused in SL: %v", tt.body, errs, tt.refused)
		}
		for _, e := range errs {
			if e.File != "t.lsl" || e.Line != 4 {
				t.Errorf("%s: reported at %s:%d, want t.lsl:4", tt.body, e.File, e.Line)
			}
		}
	}
}
