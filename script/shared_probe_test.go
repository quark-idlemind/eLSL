package script_test

import (
	"bytes"
	"strings"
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

// TestSharedNodesDetectsSharing is the POSITIVE control for the probe above.
//
// Every case in TestSharedNodes asserts an EMPTY result, so all four would still
// pass if SharedNodes returned nil unconditionally -- the invariant they check is
// only as good as the detector's ability to fire.  Nothing exercised that.  Here
// one statement is deliberately put into a block twice, which is exactly the
// two-slots-one-node shape the probe exists to catch, and the report must name it.
//
// The nil-receiver case is the other half of the contract: SharedNodes is called
// on a *Script that may have come back from a failed parse (TestSharedNodes'
// own `r.Script == nil` branch is one caller's version of that guard), so a nil
// receiver has to be an empty answer rather than a panic.
func TestSharedNodesDetectsSharing(t *testing.T) {
	var nilScript *script.Script
	if got := nilScript.SharedNodes(); got != nil {
		t.Errorf("nil script: SharedNodes = %v, want nil", got)
	}

	var out bytes.Buffer
	r := script.New(nil).Parse(&out, "probe.lsl",
		[]byte(`default { state_entry() { llOwnerSay("a"); llOwnerSay("b"); } }`))
	if r.Script == nil {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	if got := r.Script.SharedNodes(); len(got) > 0 {
		t.Fatalf("the unmodified tree must be clean first, got %v", got)
	}

	body := r.Script.States.States[0].Events.Events[0].Body
	if len(body.Statements) < 1 {
		t.Fatalf("expected a non-empty event body, got %d statements", len(body.Statements))
	}
	// The same *AStatement now sits in two slots of one Block.
	body.Statements = append(body.Statements, body.Statements[0])

	got := r.Script.SharedNodes()
	if len(got) != 1 {
		t.Fatalf("SharedNodes = %v, want exactly one entry for the duplicated statement", got)
	}
	if !strings.Contains(got[0], `llOwnerSay("a")`) {
		t.Errorf("SharedNodes reported %q, want the duplicated statement's text", got[0])
	}
}
