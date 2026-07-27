package script_test

import (
	"bytes"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// TestSharedNodes checks the invariant that no AST node sits in two slots
// (Script.SharedNodes).  Each source below exercises a lowering that used to
// store one of the lexer's shared literal singletons -- `for()`'s implicit
// TRUE, $range/$egnar's index and stride, the open-ended slice bounds, the
// `#expr` shift -- and does it TWICE in one body, which is what put two parents
// on one node.
func TestSharedNodes(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"for() twice", `default { state_entry() { integer i; for () { if (i > 2) $break; i++; } for () { $break; } } }`},
		{"range and egnar", `list L = [1,2,3];
default { state_entry() { string s;
  for s = $range(L) { llOwnerSay(s); }
  for s = $egnar(L) { llOwnerSay(s); } } }`},
		// NOTE: a ONE-index slice (`s[2]`) is deliberately excluded.  It shares
		// its bound node -- `Start == Stop` is how the tree says "one index,
		// not a range", and several passes test that pointer identity.  See
		// the slice rule in grammar.y.
		{"open-ended slices", `default { state_entry() { string s = "abcdef";
  llOwnerSay(s[1:]); llOwnerSay(s[:2]); llOwnerSay(s[2:]); } }`},
		{"compound assigns", `default { state_entry() { integer a = 1; a &= 3; a <<= 2; a &= 7; llOwnerSay((string)a); } }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			r := script.New(nil).Parse(&out, "probe.lsl", []byte(tc.src))
			if r.Script == nil {
				for _, e := range r.Errors {
					t.Errorf("parse: %v", e)
				}
				t.Fatal("parse failed")
			}
			if got := r.Script.SharedNodes(); len(got) > 0 {
				t.Errorf("nodes reachable through two slots:\n  %v", got)
			}
		})
	}
}
