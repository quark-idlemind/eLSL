package script_test

import (
	"bytes"
	"strings"
	"testing"

	script "github.com/quark-idlemind/elsl/script"
)

// The #pragma obfuscate pass runs after the emitted-output re-parse check, so
// it has no safety net of its own -- the tests in this file are that net.
//
// TestObfuscateNoTokenPaste checks that obfuscated (space-stripped) output does
// not paste two operators into one token.  `a + ++b` printed as `a+++b` relexes
// as `(a++) + b` -- a different tree, and a silent miscompile that the existing
// re-parse check misses because `a+++b` is still valid LSL.  The guard: the
// obfuscated text must re-parse to the SAME tree that emitted it.
func TestObfuscateNoTokenPaste(t *testing.T) {
	cases := []struct{ name, body string }{
		{"plus-preincrement", "integer c = a + ++b;"},
		{"minus-unary-minus", "integer c = a - -b;"},
		{"minus-predecrement", "integer c = a - --b;"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := "default { state_entry() { integer a = 1; integer b = 2; " +
				c.body + " llOwnerSay((string)c); } }"
			p := script.New(nil)
			p.Obfuscate = true
			p.Newline, p.Indent, p.Space = "", "", ""
			var out bytes.Buffer
			r := p.Parse(&out, c.name, []byte(src))
			if r.Fatal || r.Script == nil {
				t.Fatalf("parse failed: %v", r.Errors)
			}
			r.Script.Obfuscate()
			got := r.Script.String()

			// The obfuscated text must still re-parse to the same tree.  A paste
			// would make the re-parse associate the ++/-- with the wrong operand.
			var out2 bytes.Buffer
			r2 := script.New(nil).Parse(&out2, c.name+"-reparse", []byte(got))
			if r2.Fatal || len(r2.Errors) > 0 {
				t.Fatalf("obfuscated output is not valid LSL: %v\n%s", r2.Errors, got)
			}
			if diffs := r.Script.Compare(r2.Script); len(diffs) > 0 {
				t.Errorf("obfuscated output %q reparses to a different tree (token paste):\n%v", got, diffs)
			}
		})
	}
}

// Obfuscation renames user identifiers, but a vector/rotation component
// accessor (the x/y/z/s on the right of a '.') is a fixed keyword, not a
// renamable identifier.  A regression once renamed it, emitting invalid code
// like "v._3" (see display.go Obfuscate / LValue.isField).
func TestObfuscatePreservesComponents(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{
			name: "vector component read in comparison",
			in: `#pragma obfuscate
default {
    touch_start(integer nNumDetected) {
        vector v = llDetectedTouchUV(0);
        if (0.1 < v.x) {
            llOwnerSay("hello");
        }
    }
}`,
		},
		{
			name: "rotation components and component write",
			in: `#pragma obfuscate
default {
    state_entry() {
        rotation r = llGetRot();
        vector v = <1, 2, 3>;
        v.x = r.s + r.z;
        v.y += 2.0;
        llOwnerSay((string)v.z + (string)r.x);
    }
}`,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			r := script.New(nil).Parse(&out, c.name, []byte(c.in))
			if r.Fatal || r.Script == nil {
				t.Fatalf("parse failed: %v", r.Errors)
			}
			r.Script.Obfuscate()
			got := r.Script.String()

			// The component keywords must survive verbatim; a renamed
			// component would render as "._<digits>".
			for _, comp := range []string{"._"} {
				if strings.Contains(got, comp) {
					t.Errorf("obfuscated output renamed a component accessor (%q):\n%s", comp, got)
				}
			}

			// The obfuscated text must still be valid LSL.
			var out2 bytes.Buffer
			r2 := script.New(nil).Parse(&out2, c.name+"-reparse", []byte(got))
			if r2.Fatal || len(r2.Errors) > 0 {
				t.Errorf("obfuscated output is not valid LSL: %v\n%s", r2.Errors, got)
			}
		})
	}
}
