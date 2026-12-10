package script

import (
	"bytes"
	"testing"
)

// Review verification, slice g5a (CodeReview.md Group 5, G5.1 - G5.13): the
// internal/hygiene sub-claims that a test case cannot see.  The behavioural
// claims are in test_cases/test-review-g5a.

// g5aRaw parses src WITHOUT translating it -- the lexer is driven directly, so
// neither Translate nor the output re-parse runs -- leaving the caller to drive
// individual passes by hand.
func g5aRaw(t *testing.T, src string) *Script {
	t.Helper()
	var out bytes.Buffer
	lex := newLexer(&out, "g5a.lsl", []byte(src), nil)
	lex.applyConfig(New(nil))
	if code := lex.parse(); code != 0 || lex.fatal || lex.script == nil {
		t.Fatalf("parse failed (%d): %v\n%s", code, lex.errors, out.String())
	}
	s := lex.script
	s.needsReparent = true
	s.reparentIfNeeded()
	return s
}

// g5aRun runs pass with the same bail guard Translate supplies and returns
// whatever it panicked with (nil if it returned normally).
func g5aRun(s *Script, pass func()) (r any) {
	defer s.guardBail()()
	defer func() { r = recover() }()
	pass()
	return nil
}

// g5aStaleParents walks the tree and reports every node whose Parent() is not
// the node the walk reached it through.
func g5aStaleParents(n Node) []string {
	var bad []string
	n.Walk(DepthFirst, nil, func(n Node, chain []Node, _ int) bool {
		if len(chain) > 0 && n.Parent() != chain[len(chain)-1] {
			bad = append(bad, n.String())
		}
		return true
	})
	return bad
}

// G5.5.1 / G5.5.2 -- CONFIRMED (latent; [RISK] is the right label): CheckUndefined's _ListIndex -> llListFindList rewrite wraps
// the needle in a *List whose parent is the call's PARENT rather than the call,
// and renames the call without moving its Source to llListFindList.
func TestReviewG5a_ListIndexRewriteParentAndSource(t *testing.T) {
	t.Skip("CONFIRMED G5.5: synthesized *List parent is the call's parent, and Call.Source still names _ListIndex")
	s := g5aRaw(t, `default { state_entry() { list L = [1, 2, 3]; llOwnerSay((string)_ListIndex(L, 2)); } }`)
	if r := g5aRun(s, func() { s.Translate() }); r != nil {
		t.Fatalf("Translate panicked: %v", r)
	}
	var call *Call
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok && c.Name == "_ListIndex" {
			call = c
		}
		return true
	})
	if call == nil {
		t.Fatal("no _ListIndex call survived Translate")
	}
	if r := g5aRun(s, func() { s.CheckUndefined() }); r != nil {
		t.Fatalf("CheckUndefined panicked: %v", r)
	}
	if call.Name != "llListFindList" {
		t.Fatalf("call not rewritten: %s", call.Name)
	}
	list, ok := call.Parameters[1].(*List)
	if !ok {
		t.Fatalf("needle not wrapped: %T", call.Parameters[1])
	}
	if list.Parent() != Node(call) {
		t.Errorf("G5.5.1: synthesized list's parent is %T, want the *Call", list.Parent())
	}
	want := call.yy.Lookup("llListFindList")
	if call.Source != want {
		name := "<nil>"
		if call.Source != nil {
			name = call.Source.Name
		}
		t.Errorf("G5.5.2: call.Source names %q, want the llListFindList source", name)
	}
}

// G5.5.3 -- REFUTED as stated.  The claim: BasicChecks walks WalkBoth and the
// *IReturn arm has no SelfFirst guard, so it runs twice per node, masked only
// by Errorf deduplication.  In fact *IReturn is a leaf (visited once, as
// LeafNode) and yySymType.Errorf does not deduplicate; the *VariableDecl and
// *Switch arms do run twice but are idempotent.  Asserts the diagnostic is
// RECORDED once, not merely printed once.
func TestReviewG5a_BasicChecksIReturnReportedOnce(t *testing.T) {
	var out bytes.Buffer
	r := New(nil).Parse(&out, "g5a.lsl", []byte(`default { state_entry() { $return; } }`))
	n := 0
	for _, e := range r.Errors {
		if e.Code == E4002 {
			n++
		}
	}
	if n != 1 {
		t.Errorf("E4002 recorded %d times, want 1: %v", n, r.Errors)
	}
}

// G5.10 -- REFUTED.  The expansion passes call reparentIfNeeded without setting
// needsReparent.  The claim is that this leaves stale parent pointers, e.g.
// the $len operand inside ExpandLen's synthesized division.  Replace() reparents
// the replacement subtree itself, so assert the tree is consistent after each
// pass.
func TestReviewG5a_ExpandPassesLeaveParentsConsistent(t *testing.T) {
	src := `$struct Item {
    a integer
    b string
}
$struct Item []items;
integer bar;
$alias foo = bar;
$noSideEffect(f);
integer f() { return 1; }
default { state_entry() {
    integer i;
    for (i < 3) { i++; }
    foo = $len(items) + $len("abc") + $len([1, 2]);
    string s = "xy";
    if $( i && f() ) { llOwnerSay("l2r"); }
    llOwnerSay((string)(foo + $len(s) + f()));
} }`
	s := g5aRaw(t, src)
	passes := []struct {
		name string
		fn   func()
	}{
		{"ExpandAlias", s.ExpandAlias},
		{"ExpandPragmas", s.ExpandPragmas},
		{"ExpandForSimple", s.ExpandForSimple},
		{"ExpandConst", s.ExpandConst},
		{"ExpandLen", s.ExpandLen},
		{"ExpandLeftToRight", s.ExpandLeftToRight},
	}
	for _, p := range passes {
		if r := g5aRun(s, p.fn); r != nil {
			t.Fatalf("%s panicked: %v", p.name, r)
		}
		if bad := g5aStaleParents(s); len(bad) > 0 {
			t.Errorf("after %s: %d stale parent pointers, first %q", p.name, len(bad), bad[0])
		}
	}
	// The division ExpandLen synthesized for the two-field struct array.
	found := false
	s.Walk(DepthFirst, nil, func(n Node, _ []Node, _ int) bool {
		if b, ok := n.(*Binop); ok && b.Op == '/' {
			if c, ok := b.Left.(*Call); ok && c.Name == "llGetListLength" {
				found = true
				if c.Parent() != Node(b) {
					t.Errorf("$len operand parent is %T, want the synthesized division", c.Parent())
				}
			}
		}
		return true
	})
	if !found {
		t.Error("ExpandLen did not synthesize the struct-array division")
	}
}

// G5.8.3: ExpandAlias reports E1018 / E1055 / E1056 but has no deferred
// bailOnFailure, so the pass that reported a fatal diagnostic does not stop
// the pipeline itself.
func TestReviewG5a_ExpandAliasBailsOnItsOwnError(t *testing.T) {
	t.Skip("CONFIRMED G5.8.3: ExpandAlias returns normally after E1018 (no bailOnFailure); latent, the next pass bails")
	s := g5aRaw(t, `$alias foo = bar;
$alias foo = baz;
bar() { llOwnerSay("bar"); }
default { state_entry() { foo(); } }`)
	r := g5aRun(s, s.ExpandAlias)
	if !s.yy.lex.fatal {
		t.Fatal("E1018 not reported")
	}
	if r != bail {
		t.Errorf("ExpandAlias returned with a fatal diagnostic pending (recovered %v), want panic(bail)", r)
	}
}

// G5.2.3: CheckInit must have a deferred bailOnFailure.  (After G5.2.2 picks a
// collision-free name, user `__init_called` no longer triggers E1043, so verify
// both that the collision is gone and that CheckInit bails if fatal is set.)
func TestReviewG5a_CheckInitBailsOnItsOwnError(t *testing.T) {
	s := g5aRaw(t, `integer __init_called = 5;
integer n;
$init { n++; }
default { state_entry() { state other; } }
state other { state_entry() { state default; } }`)
	if r := g5aRun(s, s.CollectInits); r != nil {
		t.Fatalf("CollectInits panicked: %v", r)
	}
	if r := g5aRun(s, s.CheckInit); r != nil {
		t.Fatalf("CheckInit panicked: %v", r)
	}
	if s.yy.lex.fatal {
		t.Fatalf("CheckInit reported a collision on user __init_called: %v", s.yy.lex.errors)
	}
	s.yy.lex.fatal = true
	if r := g5aRun(s, s.CheckInit); r != bail {
		t.Errorf("CheckInit returned with a fatal diagnostic pending (recovered %v), want panic(bail)", r)
	}
}
