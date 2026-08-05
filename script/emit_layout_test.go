package script_test

import (
	"bytes"
	"strings"
	"testing"

	script "github.com/quark-idlemind/elsl/script"
)

// These two tests were written for the removed "#pragma obfuscate" / --obs
// identifier-renaming pass.  Both invariants they guard outlived it, so the
// tests were retargeted rather than deleted:
//
//   - space-stripped output (Space == "", still reachable through the
//     Newline/Indent/Space knobs on LSLParse) must not paste two operators
//     into one token;
//   - a renaming pass must not rename a vector/rotation component accessor --
//     now exercised through #pragma shrink-names, which does the renaming
//     obfuscate used to.

// TestNoTokenPasteWhenSpaceStripped checks that space-stripped output does not
// paste two operators into one token.  `a + ++b` printed as `a+++b` relexes as
// `(a++) + b` -- a different tree, and a silent miscompile that the ordinary
// re-parse check misses because `a+++b` is still valid LSL.  The guard: the
// stripped text must re-parse to the SAME tree that emitted it.
func TestNoTokenPasteWhenSpaceStripped(t *testing.T) {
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
			p.Newline, p.Indent, p.Space = "", "", ""
			var out bytes.Buffer
			r := p.Parse(&out, c.name, []byte(src))
			if r.Fatal || r.Script == nil {
				t.Fatalf("parse failed: %v", r.Errors)
			}
			got := r.Script.String()

			// The stripped text must still re-parse to the same tree.  A paste
			// would make the re-parse associate the ++/-- with the wrong operand.
			//
			// The re-parse is given the SAME stripped layout as the first.
			// Compare falls back to comparing rendered text, and a tree now
			// renders with the layout its own parse was configured with (see
			// emitLayout), so two trees compared across different layouts
			// differ on every statement -- for spacing, not for shape.  This
			// used to pass with the default layout here only because the
			// layout was a package variable and the SECOND parse's settings
			// were therefore the ones both trees printed under.
			p2 := script.New(nil)
			p2.Newline, p2.Indent, p2.Space = "", "", ""
			var out2 bytes.Buffer
			r2 := p2.Parse(&out2, c.name+"-reparse", []byte(got))
			if r2.Fatal || len(r2.Errors) > 0 {
				t.Fatalf("stripped output is not valid LSL: %v\n%s", r2.Errors, got)
			}
			if diffs := r.Script.Compare(r2.Script); len(diffs) > 0 {
				t.Errorf("stripped output %q reparses to a different tree (token paste):\n%v", got, diffs)
			}
		})
	}
}

// A vector/rotation component accessor (the x/y/z/s on the right of a '.') is a
// fixed keyword, not a renamable identifier.  A regression once renamed it,
// emitting invalid code like "v._3" (see LValue.isField).
func TestShrinkNamesPreservesComponents(t *testing.T) {
	cases := []struct {
		name string
		in   string
		comp string
	}{
		{
			name: "vector components",
			in: `#pragma shrink-names
vector someVector;
default { state_entry() {
    someVector.x = llFrand(2.0);
    someVector.y = someVector.x + 1.0;
    someVector.z = someVector.y * 2.0;
    llOwnerSay((string)someVector.z);
} }`,
			comp: ".z",
		},
		{
			name: "rotation s component",
			in: `#pragma shrink-names
rotation someRotation;
default { state_entry() {
    someRotation.s = llFrand(2.0);
    llOwnerSay((string)someRotation.s);
} }`,
			comp: ".s",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			r := script.New(nil).Parse(&out, c.name, []byte(c.in))
			if r.Fatal || r.Script == nil {
				t.Fatalf("parse failed: %v", r.Errors)
			}
			got := r.Script.String()
			if !strings.Contains(got, c.comp) {
				t.Errorf("shrink-names renamed a component accessor (%q missing):\n%s", c.comp, got)
			}
			// And the result must still be valid LSL.
			var out2 bytes.Buffer
			r2 := script.New(nil).Parse(&out2, c.name+"-reparse", []byte(got))
			if r2.Fatal || len(r2.Errors) > 0 {
				t.Errorf("shrink-names output is not valid LSL: %v\n%s", r2.Errors, got)
			}
		})
	}
}
