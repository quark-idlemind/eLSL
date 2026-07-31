package script

import (
	"bytes"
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
	body.Statements = append(body.Statements, &AStatement{yy: body.yy, Node: bad})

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
