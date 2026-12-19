package script

import (
	"bytes"
	"os"
	"sort"
	"strings"
	"testing"
)

// The `${ ... }$` barrier (optimize-sealed.go).  test_cases/test-sealed-block is
// the behavioural contract; these pin the mechanism, the way nofold_test.go
// pins $no_fold's.

const sealedFixture = `integer g = 7;
integer twice(integer n) { return n * 2; }
default {
    state_entry() {
        integer k = 4;
        ${
            integer inner = k + g;
            llOwnerSay((string)twice(inner));
            state other;
        }$
    }
}
state other { state_entry() { llOwnerSay("other"); } }
`

// translated parses src and runs Translate only (no-optimize), so a test can
// drive SealBlocks and UnsealBlocks by hand.
func translated(t *testing.T, src string) *Script {
	t.Helper()
	p := New(nil)
	p.Pragmas = []string{"no-optimize"}
	r := p.Parse(&bytes.Buffer{}, "sealed.lsl", []byte(src))
	if r.Script == nil || r.Fatal {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	return r.Script
}

// guarded runs f the way Optimize runs a pass: a reported fatal error unwinds
// as panic(bail), which is recovered here.
func guarded(s *Script, f func()) {
	defer s.guardBail()()
	defer func() {
		if r := recover(); r != nil && r != bail {
			panic(r)
		}
	}()
	f()
}

func sealedOf(t *testing.T, s *Script) []*Sealed {
	t.Helper()
	var out []*Sealed
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if sn, ok := n.(*Sealed); ok {
			out = append(out, sn)
		}
		return true
	})
	return out
}

func hasCode(s *Script, code int) bool {
	for _, e := range s.yy.lex.errors {
		if e.Code == code {
			return true
		}
	}
	return false
}

// TestSealedBodyIsOutOfReach pins the barrier itself: once sealed, no walk --
// and so no pass, present or future -- visits a node of the block.  If this
// fails, Sealed's body became a walked field and every `${ }$` is an ordinary
// block again.
func TestSealedBodyIsOutOfReach(t *testing.T) {
	s := translated(t, sealedFixture)
	var body []Node
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if b, ok := n.(*Block); ok && b.sealed {
			b.Walk(SelfFirst, nil, func(m Node, _ []Node, _ int) bool {
				body = append(body, m)
				return true
			})
			return false
		}
		return true
	})
	if len(body) == 0 {
		t.Fatal("fixture has no sealed block")
	}
	guarded(s, s.SealBlocks)
	if len(sealedOf(t, s)) != 1 {
		t.Fatalf("want one *Sealed after SealBlocks, got %d", len(sealedOf(t, s)))
	}
	reached := map[Node]bool{}
	s.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		reached[n] = true
		return true
	})
	for _, n := range body {
		if reached[n] {
			t.Errorf("a walk reached %T %q inside a sealed block", n, n)
		}
	}
	sn := sealedOf(t, s)[0]
	if !hasSideEffect(sn) {
		t.Error("a *Sealed must count as a side effect, or a pass may delete or move it")
	}
	// The pins: k and g (read and maybe written), twice (called) and other
	// (changed to).  inner is the block's own and gets none.
	var sigs []string
	for _, p := range sn.Pins {
		sigs = append(sigs, pinSignature(p))
	}
	got := strings.Join(sigs, "; ")
	for _, want := range []string{"var k ", "var g ", "call twice/1 ", "state other"} {
		if !strings.Contains(got, want) {
			t.Errorf("pins %q lack %q", got, want)
		}
	}
	if strings.Contains(got, "inner") {
		t.Errorf("pins %q name the block's own local", got)
	}
	guarded(s, s.UnsealBlocks)
	if s.yy.lex.fatal {
		t.Fatalf("unseal of an untouched tree failed: %v", s.yy.lex.errors)
	}
	if len(sealedOf(t, s)) != 0 {
		t.Error("UnsealBlocks left a *Sealed in the tree")
	}
}

// TestSealedPinDamageIsReported is the check that makes a pass which rewrites a
// pin fail loudly: here a constant is substituted for the variable read, which
// is what a propagation pass that did not know better would do.
func TestSealedPinDamageIsReported(t *testing.T) {
	for _, check := range []struct {
		name string
		run  func(s *Script)
	}{
		{"CheckYY", func(s *Script) { s.CheckYY() }},
		{"UnsealBlocks", func(s *Script) { guarded(s, s.UnsealBlocks) }},
	} {
		t.Run(check.name, func(t *testing.T) {
			s := translated(t, sealedFixture)
			guarded(s, s.SealBlocks)
			sn := sealedOf(t, s)[0]
			damaged := false
			for _, p := range sn.Pins {
				if as, ok := p.(*AStatement); ok {
					if b, ok := as.Node.(*Binop); ok {
						b.Right = &IntConstant{yy: b.yy, Val: 4}
						damaged = true
						break
					}
				}
			}
			if !damaged {
				t.Fatal("no variable pin to damage")
			}
			check.run(s)
			if !hasCode(s, E7047) {
				t.Errorf("a rewritten pin was not reported; errors: %v", s.yy.lex.errors)
			}
		})
	}
}

// TestSealedCopyIsReported: a pass that copied a *Sealed (the inliner, were it
// allowed to inline a callee holding one) puts a second body in the tree whose
// names were never renamed for its new home.
func TestSealedCopyIsReported(t *testing.T) {
	s := translated(t, sealedFixture)
	guarded(s, s.SealBlocks)
	sn := sealedOf(t, s)[0]
	b, ok := sn.Parent().(*Block)
	if !ok {
		t.Fatalf("sealed block's parent is %T", sn.Parent())
	}
	cp := sn.Clone().(*Sealed)
	cp.SetParent(b)
	b.Statements = append(b.Statements, cp)
	guarded(s, s.UnsealBlocks)
	if !hasCode(s, E7047) {
		t.Errorf("a copied sealed block was not reported; errors: %v", s.yy.lex.errors)
	}
}

// TestSealedMatchesNoOpt is the rule of thumb in README made mechanical: the
// code of every `${ }$` block in the optimized output is the code --noopt
// produces for it.  It runs over the behavioural cases, skipping those whose
// pragmas legitimately rename inside the block.  The blocks are compared as a
// set.
func TestSealedMatchesNoOpt(t *testing.T) {
	data, err := os.ReadFile("test_cases/test-sealed-block")
	if err != nil {
		t.Fatal(err)
	}
	tests, err := DecodeTest(data)
	if err != nil {
		t.Fatal(err)
	}
	blocks := func(pragmas []string, src string) []string {
		p := New(nil)
		p.Pragmas = pragmas
		r := p.Parse(&bytes.Buffer{}, "sealed.lsl", []byte(src))
		if r.Script == nil || r.Fatal {
			return nil
		}
		var out []string
		r.Script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
			if b, ok := n.(*Block); ok && b.sealed {
				out = append(out, sealedText(b))
			}
			return true
		})
		return out
	}
	compared := 0
	for _, tc := range tests {
		if len(tc.Errors) > 0 || strings.Contains(tc.Input, "shrink-names") {
			continue
		}
		noopt := blocks([]string{"no-optimize"}, tc.Input)
		opt := blocks(nil, tc.Input)
		if len(opt) == 0 || len(opt) != len(noopt) {
			// None survived (an unreachable block is deleted whole), or
			// the case has nothing sealed to compare.
			continue
		}
		// As sets: a pass outside may reorder whole blocks (inverting an if
		// swaps its arms), which moves nothing across a boundary.
		sort.Strings(opt)
		sort.Strings(noopt)
		for i := range opt {
			compared++
			if opt[i] != noopt[i] {
				t.Errorf("%s: sealed block %d differs from --noopt\noptimized:\n%s\n--noopt:\n%s",
					tc.Name, i, opt[i], noopt[i])
			}
		}
	}
	if compared < 20 {
		t.Errorf("compared only %d sealed blocks; the cases no longer exercise this", compared)
	}
}

// TestSealedPrettyPrintRoundTrip: --pp reprints source, so a `${ }$` block comes
// back with its markers, wherever a block may stand -- and the reprint is a
// fixed point that compiles to the same script as the original.
func TestSealedPrettyPrintRoundTrip(t *testing.T) {
	const src = `integer g;
$init ${ g = 2 + 3; }$
integer f(integer a) ${ return a * (1 + 1); }$
default {
    state_entry() ${
        integer i;
        while (i < 2) ${ i++; }$
        for (i = 0; i < 2; i++) ${ llOwnerSay((string)i); }$
        do ${ i--; }$ while (i > 0);
        if (i) ${ llOwnerSay("t"); }$ else ${ llOwnerSay("e"); }$
        { ${ ${ llOwnerSay((string)f(g)); }$ }$ }
        { llOwnerSay("plain"); }
    }$
}
`
	run := func(pragmas []string, src string) string {
		t.Helper()
		p := New(nil)
		p.Pragmas = pragmas
		var out bytes.Buffer
		r := p.Parse(&out, "sealed.lsl", []byte(src))
		if r.Script == nil || r.Fatal {
			t.Fatalf("pragmas %v: %v %s", pragmas, r.Errors, out.String())
		}
		return r.Script.String()
	}
	pp := run([]string{"pretty-print"}, src)
	if got, want := strings.Count(pp, "${"), 10; got != want {
		t.Errorf("--pp wrote %d `${`, want %d:\n%s", got, want, pp)
	}
	if got, want := strings.Count(pp, "}$"), 10; got != want {
		t.Errorf("--pp wrote %d `}$`, want %d:\n%s", got, want, pp)
	}
	if again := run([]string{"pretty-print"}, pp); again != pp {
		t.Errorf("--pp is not a fixed point:\nfirst:\n%s\nsecond:\n%s", pp, again)
	}
	if a, b := run(nil, src), run(nil, pp); a != b {
		t.Errorf("the reprint compiles differently:\noriginal:\n%s\nreprint:\n%s", a, b)
	}
	if out := run(nil, src); strings.Contains(out, "${") || strings.Contains(out, "}$") {
		t.Errorf("the emitted LSL kept a marker:\n%s", out)
	}
}
