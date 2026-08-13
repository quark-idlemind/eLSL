package script

import (
	"bytes"
	"fmt"
	"testing"
)

// One owner per $init block.
//
// CollectInits takes every $init out of Globals and gives it a home: an unnamed
// one goes to Script.Inits, a named `$init f` goes to f.Inits on the function it
// names.  Both are reachable from the root, so a block filed in BOTH places is a
// block the walk finds TWICE -- and a walk-driven pass applies its rewrite once
// per visit.  That is not a hypothetical: with the block filed twice,
// HoistSliceAssignIndices captured a side-effecting slice index into two temps
// and called the index expression twice, `$switch` inside a named $init wrapped
// its case twice and then failed to compile at all, and a global written only by
// a named $init was folded to its initializer because the write was attributed
// to the function the walk had just come through (C38).
//
// So the property to pin is not "the temp is emitted once" -- that is one pass's
// symptom, and the next pass added between CollectInits and CheckInit would have
// its own.  It is that a named $init body is walked exactly as often as an
// unnamed one, which is once.
//
// The window this is about is CollectInits .. CheckInit: before it there is no
// Script.Inits, and after it CheckInit has spliced every block into state_entry
// and cleared both containers, so a finished compile cannot answer the question.
// `#pragma pretty-print` returns before Translate runs (see yyLex.optimize), so
// the $init nodes are still in Globals and CollectInits can be run by hand --
// which is what puts the tree in the window.
//
// The E4065 tolerance below is now vestigial and is kept as a guard rather than
// as a step: --pp refused a $init when this was written (it had no source form),
// and P2 gave Init.String() one, so a clean fixture reports nothing at all.  The
// loop still insists that anything reported is that refusal and not something
// new, then clears the lexer state -- the same "start from a real tree, then put
// it back" that bailFixture does.

const initOwnerScript = `#pragma pretty-print
integer n;
string gs = "abcd";
integer bump() { n = n + 1; return 0; }
f() { llOwnerSay((string)n + gs); }
$init f { gs[bump():2] = "Z"; }
$init { gs[bump():2] = "Y"; }
default { state_entry() { f(); } }
`

// initOwnerTree parses the fixture and runs CollectInits, leaving the tree in
// the CollectInits..CheckInit window, and returns the two $init bodies: the one
// filed on the function, and the unnamed one.
func initOwnerTree(t *testing.T) (s *Script, named, unnamed *Block) {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "initowner.lsl", []byte(initOwnerScript))
	if r.Script == nil {
		t.Fatalf("fixture did not parse: %v", r.Errors)
	}
	for _, e := range r.Errors {
		if e.Code != E4065 {
			t.Fatalf("fixture reported something other than the pretty-printer's "+
				"refusal of $init: %v", r.Errors)
		}
	}
	s = r.Script
	s.yy.lex.fatal = false
	s.yy.lex.errors = nil
	s.CollectInits()

	// Located by NAME rather than by position, so that a tree which files a
	// named $init here as well -- the defect -- still yields both blocks and is
	// judged by the walk below rather than by a lookup that failed.
	for _, in := range s.Inits {
		if in.Name == "" {
			unnamed = in.Block
		}
	}
	if unnamed == nil {
		t.Fatal("no unnamed $init reached Script.Inits at all")
	}
	for _, g := range s.Globals.Globals {
		fn, ok := g.(*Function)
		if !ok || fn.Inits == nil {
			continue
		}
		if fn.Name != "f" {
			t.Fatalf("$init blocks landed on %s, want f", fn.Name)
		}
		if len(fn.Inits.Statements) != 1 {
			t.Fatalf("f.Inits holds %d blocks, want 1", len(fn.Inits.Statements))
		}
		named, ok = fn.Inits.Statements[0].(*Block)
		if !ok {
			t.Fatalf("f.Inits holds a %T, want a *Block", fn.Inits.Statements[0])
		}
	}
	if named == nil {
		t.Fatal("the named $init was filed on no function at all")
	}
	return s, named, unnamed
}

// TestEachInitBlockHasOneOwner is the structural half: the map-and-function
// double filing, named directly, so a reader of a failure knows where to look
// before reading the two walk cases below.
func TestEachInitBlockHasOneOwner(t *testing.T) {
	s, _, _ := initOwnerTree(t)
	if len(s.Inits) != 1 {
		t.Errorf("Script.Inits holds %d blocks, want the 1 unnamed $init; a "+
			"named $init belongs to the function it names (Function.Inits) and "+
			"filing it here as well gives the same *Block two owners, and the "+
			"walk two routes to it", len(s.Inits))
	}
}

// TestNamedInitIsWalkedLikeAnUnnamedOne is the invariant itself.
func TestNamedInitIsWalkedLikeAnUnnamedOne(t *testing.T) {
	s, named, unnamed := initOwnerTree(t)

	visits := map[Node]int{}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		visits[n]++
		return true
	})

	if got := visits[unnamed]; got != 1 {
		t.Fatalf("an unnamed $init body was walked %d times, want 1; the control "+
			"this test measures the named form against is itself wrong", got)
	}
	if got := visits[named]; got != visits[unnamed] {
		t.Errorf("a named $init body was walked %d times and an unnamed one %d; "+
			"a walk-driven pass rewrites it once per visit, so the two forms of "+
			"the same block do not compile to the same thing", got, visits[unnamed])
	}
}

// TestInitBlocksAreReachableByOneRouteOnly is the same property stated over the
// whole tree rather than over the two blocks the fixture is built around: after
// CollectInits, no node is reachable from the root twice.
//
// It is the more useful half of the pair.  The case above says which block was
// doubled and reads as documentation; this one fails for a doubling anywhere,
// including in a container nobody thought to name -- and it is a cheap check,
// one walk over one small script.
func TestInitBlocksAreReachableByOneRouteOnly(t *testing.T) {
	s, _, _ := initOwnerTree(t)

	visits := map[Node]int{}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		visits[n]++
		return true
	})

	var doubled []string
	for n, c := range visits {
		if c > 1 {
			doubled = append(doubled, fmt.Sprintf("%T visited %d times: %v", n, c, n))
		}
	}
	if len(doubled) != 0 {
		t.Errorf("%d node(s) are reachable from the root more than once:\n\t%v\n"+
			"Every walk-driven pass visits each of them once per route and "+
			"applies its rewrite that many times.", len(doubled), doubled)
	}
}
