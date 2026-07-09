package script_test

import (
	"bytes"
	"strings"
	"testing"

	script "github.com/quark-idlemind/elsl/script"
)

// Obfuscation renames user identifiers, but a vector/rotation component
// accessor (the x/y/z/s on the right of a '.') is a fixed keyword, not a
// renamable identifier.  A regression once renamed it, emitting invalid code
// like "v._3" (see display.go Obfuscate / LValue.isField).  The
// #pragma obfuscate pass runs after the emitted-output re-parse check, so it
// has no safety net of its own -- these tests are that net.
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
