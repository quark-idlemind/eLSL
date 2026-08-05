package script

import (
	"bytes"
	"strings"
	"sync"
	"testing"
)

// The layout tests.  All three are about the same property, from three sides:
// the emitted shape of a script belongs to the COMPILE that produced it, not to
// the process.  See emitLayout.

// TestLayoutIsPerParse is the behavioural one, and the one that fails without
// the fix.  It parses two scripts with DIFFERENT layouts and renders the first
// AFTERWARDS.
//
// While Indent/Newline/Space were package variables, the second Parse
// overwrote them, so the first script printed with the second script's layout
// -- squeezed onto one line here.  Nothing caught that in practice because
// every caller in the process asked for the same layout, which is also why
// `go test -race ./script` was the only thing complaining (I1).  Now the first
// script prints the way it was parsed, whatever anyone else is doing.
//
// No goroutines and no -race: this is a plain ordering bug once the two
// layouts differ, and a test that needed the race detector to fail would not
// run in the ordinary suite.
func TestLayoutIsPerParse(t *testing.T) {
	// llFrand keeps the initializer live: a folded-away constant would leave
	// nothing spaced to assert on.
	const src = "default { state_entry() { integer a = (integer)llFrand(2.0); " +
		"llOwnerSay((string)a); } }"

	pretty := New(nil)
	var out bytes.Buffer
	first := pretty.Parse(&out, "pretty.lsl", []byte(src))
	if first.Fatal || first.Script == nil {
		t.Fatalf("parse failed: %v", first.Errors)
	}

	squeezed := New(nil)
	squeezed.Indent, squeezed.Newline, squeezed.Space = "", "", ""
	second := squeezed.Parse(&out, "squeezed.lsl", []byte(src))
	if second.Fatal || second.Script == nil {
		t.Fatalf("parse failed: %v", second.Errors)
	}

	// Render the FIRST script after the second parse has been and gone.
	got := first.Script.String()
	if !strings.Contains(got, "\n") {
		t.Errorf("the default-layout script printed with no newlines -- it took the "+
			"other parse's layout:\n%q", got)
	}
	if !strings.Contains(got, "    ") {
		t.Errorf("the default-layout script printed with no indent -- it took the "+
			"other parse's layout:\n%q", got)
	}
	if !strings.Contains(got, "integer a = ") {
		t.Errorf("the default-layout script printed with no spaces around '=' -- it "+
			"took the other parse's layout:\n%q", got)
	}

	// And the other way round, so a fix that simply pinned everything to the
	// default would not pass: the squeezed script must still be squeezed.
	if got := second.Script.String(); strings.Contains(got, "integer a = ") {
		t.Errorf("the space-stripped script printed with spaces:\n%q", got)
	}

	// The same thing with the two renders genuinely concurrent.  This is what
	// -race reports on; the assertions are the backstop, since interleaving is
	// not guaranteed.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := New(nil)
			var o bytes.Buffer
			r := p.Parse(&o, "peer.lsl", []byte(src))
			if r.Fatal || r.Script == nil {
				t.Errorf("peer parse failed: %v", r.Errors)
				return
			}
			if s := r.Script.String(); !strings.Contains(s, "integer a = ") {
				t.Errorf("a peer's default-layout render lost its spacing:\n%q", s)
			}
		}()
		wg.Add(1)
		go func() {
			p := New(nil)
			p.Indent, p.Newline, p.Space = "", "", ""
			defer wg.Done()
			var o bytes.Buffer
			r := p.Parse(&o, "peer-squeezed.lsl", []byte(src))
			if r.Fatal || r.Script == nil {
				t.Errorf("peer parse failed: %v", r.Errors)
				return
			}
			if s := r.Script.String(); strings.Contains(s, "integer a = ") {
				t.Errorf("a peer's space-stripped render gained spacing:\n%q", s)
			}
		}()
	}
	wg.Wait()
}

// TestLayoutOfFallsBackThroughTheParent covers the two answers layoutOf gives
// for a node that cannot name a compile itself.
//
// This is the one place the design is weaker than threading the layout through
// every String() would be: a node with NEITHER a lexer nor a parent is printed
// under defaultLayout, not under the layout of the render it is part of.  Such
// a node is already a reported defect -- CheckYY calls it E7005 -- but the
// parent walk means a merely lexer-less one, which is the shape a careless
// splice actually leaves behind, still prints correctly.
func TestLayoutOfFallsBackThroughTheParent(t *testing.T) {
	p := New(nil)
	p.Indent, p.Newline, p.Space = "\t", "\r\n", "  "
	var out bytes.Buffer
	r := p.Parse(&out, "host.lsl", []byte("integer g = 1;\ndefault { state_entry() { g = 2; } }"))
	if r.Fatal || r.Script == nil {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	want := r.Script.yy.lex.layout

	// Attached to the tree but never stamped with a lexer: the parent knows.
	orphan := &IntConstant{Val: 1}
	orphan.SetParent(r.Script)
	if got := layoutOf(orphan); got != want {
		t.Errorf("a lexer-less node under a parent must take the parent's layout, got %+v want %+v",
			got, want)
	}

	// Attached to nothing at all: the default, and no panic.
	if got := layoutOf(&IntConstant{Val: 1}); got != defaultLayout {
		t.Errorf("a node with no lexer and no parent must take defaultLayout, got %+v", got)
	}
}
