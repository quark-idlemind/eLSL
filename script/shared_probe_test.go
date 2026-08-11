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

		// The LOWERINGS below all mention one input expression twice in the
		// code they build -- the sliced variable, the index, the const's value
		// -- and each used to store one node in both slots.  A one-index slice
		// is the only sharing left, and SharedNodes exempts exactly that.
		{"list element write", `default { state_entry() { list L = [1,2,3]; integer i = 1;
  L[i] = 9; L[0] = 8; llOwnerSay(llList2CSV(L)); } }`},
		// The reads take their operands from the world, not from literals:
		// a one-index read of a CONSTANT list or string folds to its answer,
		// and a folded-away lowering shares nothing.
		{"list element read", `default { state_entry() {
  list L = llCSV2List(llGetObjectDesc()); integer i = (integer)llFrand(3.0);
  list a = L[i]; llOwnerSay(llList2CSV(a)); } }`},
		{"string index read", `default { state_entry() {
  string s = llGetObjectName(); integer i = (integer)llFrand(3.0);
  llOwnerSay(s[i]); llOwnerSay(s[i + 1]); } }`},
		{"string slice write", `default { state_entry() { string s = "abcdef"; integer i = 1;
  s[i:2] = "Z"; s[0:1] = "Y"; s[1:2] = ""; llOwnerSay(s); } }`},
		{"struct field write", `$struct P {
    X integer
    Y integer
}
default { state_entry() { $struct P p; p.X = 1; p.Y = 2; llOwnerSay((string)p.X); } }`},
		{"struct array write", `$struct P {
    X integer
    Y integer
}
default { state_entry() { $struct P []a = { $struct P{X:1,Y:2}, $struct P{X:3,Y:4} };
  integer i = 1;
  a[i].X = 1; a[0].Y = 2; llOwnerSay((string)a[i].X); } }`},
		{"struct zero fields", `$struct V {
    A vector
    B rotation
}
default { state_entry() { $struct V p; $struct V q;
  p.A = <llFrand(1.0), 0.0, 0.0>; q.B = <0.0, 0.0, 0.0, llFrand(1.0)>;
  llOwnerSay((string)p.A + (string)q.B); } }`},
		{"const used twice", `$const T = (string)llGetTime();
default { state_entry() { llOwnerSay(T); llOwnerSay(T); } }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// BOTH legs.  A lowering's sharing can be invisible in the
			// optimized tree -- the passes rewrite and replace enough of it
			// that the second reference is gone by the end -- and still be
			// there under no-optimize, which is a tree elslc emits.  The
			// one-index list read is exactly that shape.
			for _, pragmas := range [][]string{nil, {"no-optimize"}} {
				label := "optimized"
				if len(pragmas) > 0 {
					label = "no-optimize"
				}
				var out bytes.Buffer
				p := script.New(nil)
				p.Pragmas = pragmas
				r := p.Parse(&out, "probe.lsl", []byte(tc.src))
				if r.Script == nil {
					for _, e := range r.Errors {
						t.Errorf("%s: parse: %v", label, e)
					}
					t.Fatalf("%s: parse failed", label)
				}
				if got := r.Script.SharedNodes(); len(got) > 0 {
					t.Errorf("%s: nodes reachable through two slots:\n  %v", label, got)
				}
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

// TestSharedNodesOneIndexSliceExemption pins the ONE deliberate sharing and,
// more importantly, its limit.
//
// A one-index slice (`a[1]`) stores one node in both Slice.Start and
// Slice.Stop -- `Start == Stop` is how the tree says "one index, not a range",
// and several passes test that pointer identity -- so SharedNodes exempts it.
// An exemption that merely marked the node as allowed would then hide every
// other sharing of the same node, turning the detector off for it.  The
// exemption is a COUNT of one extra reference, so a third slot is still
// reported, and that is what the second half checks.
//
// The source is an error case on purpose: an integer cannot be sliced, so the
// slice is never expanded and the *Slice node survives into the tree where the
// detector can meet it.
func TestSharedNodesOneIndexSliceExemption(t *testing.T) {
	var out bytes.Buffer
	r := script.New(nil).Parse(&out, "probe.lsl",
		[]byte(`default { state_entry() { integer a; a = a[1]; } }`))
	if r.Script == nil {
		t.Fatalf("parse returned no tree: %v", r.Errors)
	}
	var slice *script.Slice
	r.Script.Walk(script.SelfFirst, nil, func(n script.Node, _ []script.Node, _ int) bool {
		if sl, ok := n.(*script.Slice); ok && slice == nil && sl.Start != nil && sl.Start == sl.Stop {
			slice = sl
		}
		return true
	})
	if slice == nil {
		t.Fatalf("no one-index slice survived in the tree:\n%v", r.Script)
	}
	if got := r.Script.SharedNodes(); len(got) > 0 {
		t.Errorf("the deliberate Start == Stop sharing must be exempt, got %v", got)
	}

	// A THIRD reference to the very same node, which no rule allows.
	slice.LHS = slice.Start
	got := r.Script.SharedNodes()
	if len(got) != 1 {
		t.Fatalf("SharedNodes = %v, want exactly one entry for the third reference", got)
	}
}
