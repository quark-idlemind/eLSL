package script

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// TestCheckYYReportsPositionlessNodes covers CheckYY (optimize-check.go), which
// had neither of its two arms executed by anything.
//
// CheckYY is not an ordinary pass: bailOnFailure runs it after EVERY pass that
// defers bailOnFailure, so it is the standing invariant check that every node in
// the tree carries a lexer and a scope.  A node without them is a pass that built
// something with a zero yySymType, and the damage shows up much later -- a nil
// lexer means no source position and no diagnostics from that node, and a nil
// scope means name lookup through it silently finds nothing.  Several downstream
// guards (CheckUndefined's E7012 among them) exist only because this one can fire
// first.
//
// Nothing in the case suite reaches either arm, which is the good news: no pass
// currently makes such a node.  That also means the detector itself is untested,
// so this violates the invariant on purpose and checks that CheckYY says so.  It
// is the same shape as TestSharedNodesDetectsSharing: a positive control for a
// probe whose every other use asserts an empty result.
//
// CheckYY is the one check function that must NOT call bailOnFailure (its own
// comment says so), so it can be called directly on a broken tree without the
// panic every other pass would raise.  That is what makes this testable at all.
func TestCheckYYReportsPositionlessNodes(t *testing.T) {
	p := New(nil)
	var out bytes.Buffer
	r := p.Parse(&out, "yy.lsl", []byte(`default { state_entry() { llOwnerSay("a"); } }`))
	if r.Script == nil || r.Fatal {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	s := r.Script

	// A clean tree first: if CheckYY complained here the assertion below
	// would be measuring the wrong thing.
	s.lexer.errors = nil
	s.CheckYY()
	if len(s.lexer.errors) != 0 {
		t.Fatalf("a parsed tree must satisfy CheckYY, got %v", s.lexer.errors)
	}

	// One node with a zero yySymType -- no lexer, no scope -- reachable from
	// the event body.  The AStatement wrapper keeps its own position so that
	// exactly one node is bad and the counts below are exact.
	body := s.States.States[0].Events.Events[0].Body
	bad := &IntConstant{Val: 1}
	st := &AStatement{yy: body.yy, Node: bad}
	st.SetParent(body) // parented, so the parent check (E7045) stays quiet
	bad.SetParent(st)
	body.Statements = append(body.Statements, st)

	s.lexer.errors = nil
	s.CheckYY()
	if len(s.lexer.errors) != 2 {
		t.Fatalf("one positionless node must produce exactly the missing-lex and "+
			"missing-scope reports, got %d: %v", len(s.lexer.errors), s.lexer.errors)
	}
	for i, want := range []struct {
		code int
		text string
	}{
		{E7005, "Missing lex in *script.IntConstant"},
		{E7006, "Missing scope in *script.IntConstant"},
	} {
		got := s.lexer.errors[i]
		if got.Code != want.code || !strings.Contains(got.Message, want.text) {
			t.Errorf("error %d = E%d %q, want E%d containing %q",
				i, got.Code, got.Message, want.code, want.text)
		}
	}
}

// TestCheckYYReportsAStaleParent is the positive control for CheckYY's parent
// arm (I17).  A node whose Parent() is not the node that holds it is the
// dangerous kind of broken: Replace through it patches the node it USED to
// belong to and the live tree is left as it was, so a rewrite is silently
// lost.  The check must report one on a clean tree and must accept it on a
// tree marked dirty, because the flag is the promise that the next reader
// repairs it first.
func TestCheckYYReportsAStaleParent(t *testing.T) {
	defer withVerifyTree(t)()
	p := New(nil)
	var out bytes.Buffer
	r := p.Parse(&out, "stale.lsl", []byte(
		`default { state_entry() { llOwnerSay("a"); llOwnerSay("b"); } }`))
	if r.Script == nil || r.Fatal {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	s := r.Script
	s.lexer.errors = nil
	if s.needsReparent {
		t.Fatal("a finished compile left the tree marked dirty; the case below needs a clean one")
	}
	s.CheckYY()
	if len(s.lexer.errors) != 0 {
		t.Fatalf("a compiled tree must satisfy CheckYY, got %v", s.lexer.errors)
	}

	// Move the second call's argument into the first call, the way a pass
	// that splices without reparenting would: the node is now held by the
	// first call but still names the second as its parent.
	body := s.States.States[0].Events.Events[0].Body
	first := body.Statements[0].(*AStatement).Node.(*Call)
	second := body.Statements[1].(*AStatement).Node.(*Call)
	first.Parameters[0] = second.Parameters[0]

	s.lexer.errors = nil
	s.CheckYY()
	// Once: both calls hold the node now, and the second is its recorded
	// parent, so only the first call's slot is wrong.
	if len(s.lexer.errors) != 1 || s.lexer.errors[0].Code != E7045 {
		t.Fatalf("one moved node must produce exactly one E7045, got %v", s.lexer.errors)
	}
	if msg := s.lexer.errors[0].Message; !strings.Contains(msg, "*script.StringConstant") ||
		!strings.Contains(msg, "has parent *script.Call") {
		t.Errorf("E7045 %q does not name the node and its recorded parent", msg)
	}

	// Without verify-tree the parent half is off: an ordinary compile's
	// coarse check does not refuse a script over a hazard (see CheckYY).
	func() {
		defer withoutVerifyTree(t)()
		s.lexer.errors = nil
		s.CheckYY()
		if len(s.lexer.errors) != 0 {
			t.Errorf("the parent check ran without verify-tree: %v", s.lexer.errors)
		}
	}()

	// The same tree, marked dirty: the next reader will reparent, so it is
	// not a defect yet.
	s.needsReparent = true
	s.lexer.errors = nil
	s.CheckYY()
	if len(s.lexer.errors) != 0 {
		t.Errorf("a tree marked needsReparent must be accepted as it is, got %v", s.lexer.errors)
	}
}

// TestParseMarksTheTreeDirty pins the other half of the protocol CheckYY's
// parent arm relies on: the grammar builds nodes without parents, so a freshly
// parsed tree must arrive marked needsReparent.  Without it a pass run on the
// parsed tree directly -- as several unit tests do -- reads nil parents with
// the flag clear, and the check cannot tell a fresh parse from a pass bug.
func TestParseMarksTheTreeDirty(t *testing.T) {
	defer withVerifyTree(t)()
	lex := newLexer(io.Discard, "dirty.lsl", []byte(`default { state_entry() { llOwnerSay("a"); } }`), nil)
	if code := lex.parse(); code != 0 || len(lex.errors) != 0 {
		t.Fatalf("parse failed (%d): %v", code, lex.errors)
	}
	if !lex.script.needsReparent {
		t.Fatal("a freshly parsed tree has nil parents but is not marked needsReparent")
	}
	lex.script.CheckYY()
	if len(lex.errors) != 0 {
		t.Errorf("CheckYY on a fresh parse: %v", lex.errors)
	}
	lex.script.reparentIfNeeded()
	lex.script.CheckYY()
	if len(lex.errors) != 0 {
		t.Errorf("CheckYY after the first repair: %v", lex.errors)
	}
}
