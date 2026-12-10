package script

import (
	"bytes"
	"strings"
	"testing"
)

// Code-review Group 6 (CodeReview.md): Go-level checks for the hygiene and
// latent claims that a test case cannot see.  Each test asserts what the
// review says SHOULD hold; a CONFIRMED one is parked with t.Skip.

func reviewG6Parse(t *testing.T, src string) *Script {
	t.Helper()
	var out bytes.Buffer
	r := New(nil).Parse(&out, "g6.lsl", []byte(src))
	if len(r.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", r.Errors)
	}
	return r.Script
}

func reviewG6Calls(s *Script, name string) []*Call {
	var calls []*Call
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if c, ok := n.(*Call); ok && c.Name == name {
			calls = append(calls, c)
		}
		return true
	})
	return calls
}

// G6.1.1: the llLinksetDataWrite(k, "") -> llLinksetDataDelete(k) rewrite (and
// the Protected one) must leave Call.Source describing the function now called.
func TestReviewG6_1_1_LinksetDeleteSource(t *testing.T) {
	t.Skip("CONFIRMED G6.1.1: Optimize1 renames llLinksetDataWrite(Protected) to ...Delete(Protected) but Source still names the Write declaration")
	s := reviewG6Parse(t, `default {
	    state_entry() {
	        llLinksetDataWrite(llGetObjectDesc(), "");
	        llLinksetDataWriteProtected(llGetObjectDesc(), "", "pw");
	    }
	}`)
	for _, name := range []string{"llLinksetDataDelete", "llLinksetDataDeleteProtected"} {
		calls := reviewG6Calls(s, name)
		if len(calls) != 1 {
			t.Fatalf("%s: want 1 call after the rewrite, got %d:\n%s", name, len(calls), s.String())
		}
		c := calls[0]
		if c.Source == nil {
			t.Errorf("%s: Source is nil", name)
		} else if c.Source.Name != name {
			t.Errorf("%s: Source still names %q", name, c.Source.Name)
		}
	}
}

// G6.1.3: removing an if whose arms are both effect-free must report a change.
func TestReviewG6_1_3_IfRemovalReportsChange(t *testing.T) {
	t.Skip("CONFIRMED G6.1.3 (latent): Optimize1 drops `if (n) {}` without setting changed; no observable output difference found")
	// Run Optimize1 until it is quiet, then splice in `if (n) {}`: its removal
	// is then the ONLY change the next call can make.  Observed: the if is
	// replaced by `n;` and s.changed stays false.
	s := reviewG6Parse(t, `#pragma no-optimize
	f(integer n) { llOwnerSay((string)n); }
	default { state_entry() { f(llGetUnixTime()); } }`)
	for i := 0; i < 10; i++ {
		s.changed = false
		s.Optimize1()
		if !s.changed {
			break
		}
	}
	if s.changed {
		t.Fatalf("Optimize1 never settled")
	}
	// Splice `if (n) {}` in front of the llOwnerSay in f.
	var body *Block
	var nlv *LValue
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if f, ok := n.(*Function); ok && f.Name == "f" {
			body = f.Body
		}
		if lv, ok := n.(*LValue); ok && lv.Name == "n" && nlv == nil {
			nlv = lv
		}
		return true
	})
	if body == nil || nlv == nil {
		t.Fatalf("f or n not found:\n%s", s.String())
	}
	ifs := &If{yy: body.yy, Expr: nlv.Clone().(Expression), Body: &Block{yy: body.yy}}
	body.Statements = append([]Statement{ifs}, body.Statements...)
	reparent(s)
	s.changed = false
	s.Optimize1()
	if strings.Contains(s.String(), "if") {
		t.Fatalf("Optimize1 did not remove the effect-free if:\n%s", s.String())
	}
	if !s.changed {
		t.Errorf("Optimize1 removed an if but did not report a change:\n%s", s.String())
	}
}

// G6.9.1: mathStmt must not dereference a nil Source on `x = x + 1` (the
// no-elide path does not require lv.Source != nil).
func TestReviewG6_9_1_NilSourceNoPanic(t *testing.T) {
	t.Skip("CONFIRMED G6.9.1 (latent): mathStmt panics on `x = x + 1` with nil Sources under noElide; no source-level path found that delivers a nil Source")
	lv := &LValue{Name: "x", Type: INTEGER}
	rhs := &Binop{Op: '+', Left: &LValue{Name: "x", Type: INTEGER}, Right: &IntConstant{Val: 1}}
	n := &Binop{Op: '=', Left: lv, Right: rhs}
	as := &AStatement{Node: n}
	reparent(as)
	var perr any
	func() {
		defer func() { perr = recover() }()
		mathStmt(as, true)
	}()
	if perr != nil {
		t.Errorf("mathStmt panicked: %v", perr)
	}
}

// G6.9.2: the self-assignment / self-compare folds must compare identity
// (Source), not just the name.
func TestReviewG6_9_2_NameOnlyIdentity(t *testing.T) {
	t.Skip("CONFIRMED G6.9.2 (latent): mathBinop folds `a == a`/`a = a` for two different variables named a; no reachable miscompile found: the review's inline global-vs-local scenario is an inliner capture instead (test-review-g6)")
	s1 := &Source{Name: "a", Type: INTEGER, Uid: UniqueID{Name: "a"}}
	s2 := &Source{Name: "a", Type: INTEGER, Uid: UniqueID{Name: "a", Param: true}}
	for _, op := range []int{EQ, '='} {
		b := &Binop{Op: KeyWord(op),
			Left:  &LValue{Name: "a", Type: INTEGER, Source: s1},
			Right: &LValue{Name: "a", Type: INTEGER, Source: s2}}
		as := &AStatement{Node: b}
		reparent(as)
		if mathBinop(b) {
			t.Errorf("op %v: folded two distinct variables both named a into %s", KeyWord(op), as.Node.String())
		}
	}
}

// G6.10: tightenListChains must not rotate `scalar + (scalar + list)`.
func TestReviewG6_10_TightenListChainsScalarOperands(t *testing.T) {
	t.Skip("CONFIRMED G6.10 (latent): tightenListChains rotates a + (b + [3]) into (a + b) + [3]; unreachable from source today (parens/CompoundExpression block it, mathBinop rotates first)")
	s := reviewG6Parse(t, `#pragma no-optimize
	default {
	    state_entry() {
	        integer a = llGetUnixTime();
	        integer b = llGetUnixTime();
	        list L = a + (b + [3]);
	        llOwnerSay(llList2CSV(L));
	    }
	}`)
	var outer *Binop
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if b, ok := n.(*Binop); ok && b.Op == '+' && outer == nil {
			if ce, ok := b.Right.(*CompoundExpression); ok {
				if _, ok := ce.Expr.(*Binop); ok {
					outer = b
				}
			}
		}
		return true
	})
	if outer == nil {
		t.Fatalf("no a + (b + [3]) in:\n%s", s.String())
	}
	// Strip the parentheses so the tree holds the bare right-nested shape the
	// review describes.
	outer.Right = outer.Right.(*CompoundExpression).Expr
	reparent(outer)
	s.tightenListChains()
	var bad string
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if b, ok := n.(*Binop); ok && b.Op == '+' && b.GetType() == INTEGER {
			bad = b.String()
		}
		return true
	})
	if bad != "" {
		t.Errorf("rotation produced an integer sum %q: %s", bad, s.String())
	}
}

// G6.13.1: llListReplaceList(L, [], i, j) -> llDeleteSubList(L, i, j) must
// update Call.Source.
func TestReviewG6_13_1_DeleteSubListSource(t *testing.T) {
	t.Skip("CONFIRMED G6.13.1: Rewrite renames llListReplaceList to llDeleteSubList but Source still names llListReplaceList")
	s := reviewG6Parse(t, `default {
	    state_entry() {
	        list L = llParseString2List(llGetObjectDesc(), [","], []);
	        L = llListReplaceList(L, [], 1, 2);
	        llOwnerSay(llList2CSV(L));
	    }
	}`)
	calls := reviewG6Calls(s, "llDeleteSubList")
	if len(calls) != 1 {
		t.Fatalf("want 1 llDeleteSubList, got %d:\n%s", len(calls), s.String())
	}
	if c := calls[0]; c.Source == nil || c.Source.Name != "llDeleteSubList" {
		name := "<nil>"
		if c.Source != nil {
			name = c.Source.Name
		}
		t.Errorf("llDeleteSubList Source names %s", name)
	}
}

// G6.13.2: the elements of foldConstSlice's llList2List replacement must be
// parented to the new list.  REFUTED: Replace() calls reparent() on the new
// subtree, so the reused elements are reparented to the fresh *List.
func TestReviewG6_13_2_List2ListReparent(t *testing.T) {
	s := reviewG6Parse(t, `default {
	    state_entry() {
	        integer a = llGetUnixTime();
	        integer b = llGetUnixTime() + 1;
	        integer c = llGetUnixTime() + 2;
	        llOwnerSay(llList2CSV(llList2List([a, b, c], 0, 1)));
	    }
	}`)
	if n := len(reviewG6Calls(s, "llList2List")); n != 0 {
		t.Fatalf("llList2List did not fold (%d left):\n%s", n, s.String())
	}
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		if l, ok := n.(*List); ok {
			for i, e := range l.Exprs {
				if e.Parent() != Node(l) {
					t.Errorf("element %d (%s) of %s has parent %T", i, e.String(), l.String(), e.Parent())
				}
			}
		}
		return true
	})
}

// G6.14.2: hoistCallGroup must not dereference a nil block scope.  The parse
// only supplies a yy for the calls; the block is built scope-less by hand.
func TestReviewG6_14_2_CSENilScope(t *testing.T) {
	t.Skip("CONFIRMED G6.14.2 (latent): hoistCallGroup panics on a Block whose yy.scope is nil; the G6.15 synthesized block is the only known source and it is not reached (see G6.15)")
	s := reviewG6Parse(t, `default {
	    state_entry() {
	        llOwnerSay((string)llGetOwner());
	        llOwnerSay((string)llGetOwner());
	        llOwnerSay((string)llGetOwner());
	    }
	}`)
	// Build the calls afresh in a scope-less block (what insertContinueLabel
	// synthesizes) so CSE has three calls to hoist.
	blk := &Block{}
	for i := 0; i < 3; i++ {
		c := &Call{Name: "llGetOwner", Return: LLKEY}
		c.yy = s.yy
		blk.Statements = append(blk.Statements, &AStatement{Node: &Call{Name: "llOwnerSay",
			Parameters: []Expression{&Typecast{Type: STRING, Value: c}}}})
	}
	reparent(blk)
	var perr any
	func() {
		defer func() { perr = recover() }()
		coalesceCallsInBlock(blk)
	}()
	if perr != nil {
		t.Errorf("coalesceCallsInBlock panicked on a scope-less block: %v", perr)
	}
}

// G6.15: the block insertContinueLabel synthesizes must carry a yy (scope and
// lexer), like every other block.  REFUTED in practice: no source shape takes
// the "AStatement wrapping a non-block" arm -- a loop body that can hold a
// $continue is a bare *Continue/*If/... (default arm, which copies yy) or an
// AStatement wrapping a *Block (first arm).  An expression-statement body
// cannot contain $continue.  So the zero yy is in dead code.
func TestReviewG6_15_ContinueBlockYY(t *testing.T) {
	for _, body := range []string{
		"while (i < 3) if (++i == 2) $continue; else llOwnerSay((string)i);",
		"for (i = 0; i < 3; ++i) if (i == 1) $continue; else llOwnerSay((string)i);",
		"do if (++i == 2) $continue; else llOwnerSay((string)i); while (i < 3);",
		"while (++i < 3) $continue;",
		"while (++i < 3) { if (i == 1) $continue; llOwnerSay((string)i); }",
	} {
		s := reviewG6Parse(t, `#pragma no-optimize
	default { state_entry() { integer i; `+body+` } }`)
		labels := map[string]bool{}
		s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			switch l := n.(type) {
			case *While:
				labels[l.ContinueLabel] = true
			case *For:
				labels[l.ContinueLabel] = true
			case *Do:
				labels[l.ContinueLabel] = true
			}
			return true
		})
		found := false
		s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			l, ok := n.(*Label)
			if !ok || !labels[l.Name] {
				return true
			}
			found = true
			b, ok := l.Parent().(*Block)
			if !ok {
				t.Errorf("%s: continue label parent is %T", body, l.Parent())
				return true
			}
			if b.yy.scope == nil || b.yy.lex == nil {
				t.Errorf("%s: synthesized continue block has scope=%v lex=%v", body, b.yy.scope != nil, b.yy.lex != nil)
			}
			return true
		})
		if !found {
			t.Errorf("%s: no continue label found:\n%s", body, s.String())
		}
	}
}

// G6.18: FlattenBlocks should honour a pending reparent rather than trusting
// stale parent pointers.  The control (fresh parents) shows the splice works;
// the stale case is the same tree with the block's parent pointer cleared and
// needsReparent set, as a pass that edits without reparenting leaves it.
func TestReviewG6_18_FlattenBlocksStaleParent(t *testing.T) {
	t.Skip("CONFIRMED G6.18 (latent): FlattenBlocks misses a bare block whose parent pointer is stale despite needsReparent; in the pipeline Optimize1 reparents just before it, so not reachable today")
	build := func() (*Script, *Block) {
		s := reviewG6Parse(t, `#pragma no-optimize
	default { state_entry() { llOwnerSay("a"); { llOwnerSay("b"); } } }`)
		var inner *Block
		s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if as, ok := n.(*AStatement); ok {
				if b, ok := as.Node.(*Block); ok {
					if outer, ok := as.Parent().(*Block); ok {
						for i, st := range outer.Statements {
							if st == Statement(as) {
								outer.Statements[i] = b
							}
						}
						inner = b
					}
				}
			}
			return true
		})
		if inner == nil {
			t.Fatalf("no nested bare block in:\n%s", s.String())
		}
		reparent(s)
		return s, inner
	}
	for _, stale := range []bool{false, true} {
		s, inner := build()
		if stale {
			inner.parent = nil
			s.needsReparent = true
		}
		s.FlattenBlocks()
		if got := s.String(); strings.Count(got, "{") != 2 {
			t.Errorf("stale=%v: nested block not flattened:\n%s", stale, got)
		}
	}
}
