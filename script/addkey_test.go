package script_test

// Tests for Script.AddLLOwnerSayPrefix, which prepends a caller-supplied string
// to the argument of every llOwnerSay call so an automated harness can tell
// which lines of chat.txt came from which script.
//
// The method has no in-repo callers: its only consumer is another program that
// imports this package, so what is tested here is a LIBRARY contract.  These
// tests are therefore written the way that consumer must write it -- external
// (package script_test), exported API only, no reaching into the tree through
// unexported fields.  Everything the sequence needs turned out to be exported:
// New/Parse, Result.Script, Script.AddLLOwnerSayPrefix, Script.String,
// Script.SharedNodes, Script.Walk (walkFn is unexported but its underlying type
// is assignable from an ordinary func literal), Node.Parent, and
// LSLParse.VerifyOutput.
//
// The sequence under test is the maintainer's specification: Parse with NO
// optimizations, transform the AST, then produce the script.  Each case then
// takes the emitted text all the way back round -- VerifyOutput to prove it is
// legal standard LSL, re-Parse, and RUN it in the simulator -- because that is
// the only assertion that proves the prefix reaches chat rather than merely
// appearing in the tree.  Comparing the emitted text as well is what catches a
// transform that stops firing but leaves behaviour unchanged.

import (
	"bytes"
	"strings"
	"testing"

	script "github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/simulator"
)

// addKeyParse compiles src with no optimizations, the way the consumer does.
func addKeyParse(t *testing.T, name, src string) (*script.LSLParse, *script.Script) {
	t.Helper()
	p := script.New(nil)
	p.Pragmas = []string{"no-optimize"}
	var out bytes.Buffer
	r := p.Parse(&out, name, []byte(src))
	if r.Fatal || r.Script == nil {
		t.Fatalf("%s: parse failed: %v", name, r.Errors)
	}
	return p, r.Script
}

// addKeyRun emits s, checks the emitted text is legal standard LSL, re-parses
// it and runs it.  The chat the RE-PARSED program produces is what the consumer
// actually ships, so that -- not a run of the in-memory tree -- is the value
// every RESULT assertion below compares.
func addKeyRun(t *testing.T, p *script.LSLParse, name string, s *script.Script) (emitted, chat string) {
	t.Helper()
	emitted = s.String()
	if errs := p.VerifyOutput(name, []byte(emitted)); len(errs) > 0 {
		t.Errorf("%s: emitted code is not legal LSL: %v\n%s", name, errs, emitted)
	}
	var out bytes.Buffer
	r := script.New(nil).Parse(&out, name+".again", []byte(emitted))
	if r.Fatal || r.Script == nil {
		t.Fatalf("%s: emitted code did not re-parse: %v\n%s", name, r.Errors, emitted)
		return
	}
	chat = simChat(t, r.Script)
	return
}

func simChat(t *testing.T, s *script.Script) (chat string) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("simulator panicked: %v", r)
			chat = ""
		}
	}()
	var buf bytes.Buffer
	sim := simulator.New(s, nil, &buf)
	sim.Prim.Scripts = []*simulator.Sim{sim}
	sim.Drain("default")
	return strings.TrimSpace(buf.String())
}

// checkTreeInvariants asserts the two whole-tree invariants every transform is
// expected to preserve.  AddLLOwnerSayPrefix installs a node that CONTAINS the
// node it replaces, which is exactly the shape that produces a node in two
// slots (or a cycle) if Replace does not rewire the parent chain, so both are
// checked on every case rather than once.
//
// CheckYY is the third such invariant and is checked for free: the method
// defers bailOnFailure, which runs CheckYY and panics(bail) if it reports, so
// any case that returns without panicking has already passed it.
func checkTreeInvariants(t *testing.T, s *script.Script) {
	t.Helper()
	if shared := s.SharedNodes(); len(shared) > 0 {
		t.Errorf("node reachable through more than one slot: %v", shared)
	}
	s.Walk(script.SelfFirst, nil, func(n script.Node, chain []script.Node, _ int) bool {
		if len(chain) == 0 {
			return true
		}
		if want := chain[len(chain)-1]; n.Parent() != want {
			t.Errorf("stale parent pointer on %T %v: Parent() = %T, walk reached it from %T",
				n, n, n.Parent(), want)
		}
		return true
	})
}

func TestAddLLOwnerSayPrefix(t *testing.T) {
	const prefix = "P: "
	for _, tc := range []struct {
		name    string
		src     string
		emitted string // expected LSL, whitespace-collapsed
		chat    string // expected simulator output of the RE-PARSED program
	}{{
		name:    "plain constant argument",
		src:     `default { state_entry() { llOwnerSay("hello"); } }`,
		emitted: `default { state_entry() { llOwnerSay("P: " + "hello"); } }`,
		chat:    "P: hello",
	}, {
		// Nothing here is foldable, so the prefix has to survive as a runtime
		// concatenation rather than as a literal the compiler assembled.
		name:    "non-constant argument",
		src:     `integer n = 7; default { state_entry() { llOwnerSay((string)n); } }`,
		emitted: `integer n = 7; default { state_entry() { llOwnerSay("P: " + (string)n); } }`,
		chat:    "P: 7",
	}, {
		name: "several calls in one script",
		src:  `default { state_entry() { llOwnerSay("a"); llOwnerSay("b"); llOwnerSay("c"); } }`,
		emitted: `default { state_entry() { llOwnerSay("P: " + "a"); ` +
			`llOwnerSay("P: " + "b"); llOwnerSay("P: " + "c"); } }`,
		chat: "P: a\nP: b\nP: c",
	}, {
		// A user function body and a nested block are reached through
		// different Walk arms than a bare event body; the loop also proves
		// the rewritten node is re-evaluated correctly on every iteration.
		name: "inside a user function and inside a nested block",
		src: `f() { llOwnerSay("from f"); }
		      default { state_entry() { integer i; f();
		                for (i = 0; i < 2; i++) { if (i) { llOwnerSay("odd"); } } } }`,
		emitted: `f() { llOwnerSay("P: " + "from f"); } ` +
			`default { state_entry() { integer i; f(); ` +
			`for (i = 0; i < 2; i++) { if (i) { llOwnerSay("P: " + "odd"); } } } }`,
		chat: "P: from f\nP: odd",
	}, {
		// An argument that is already a concatenation must be wrapped whole,
		// not have the prefix folded into its left operand.
		name:    "argument is already a concatenation",
		src:     `integer n = 7; default { state_entry() { llOwnerSay("n=" + (string)n); } }`,
		emitted: `integer n = 7; default { state_entry() { llOwnerSay("P: " + ("n=" + (string)n)); } }`,
		chat:    "P: n=7",
	}, {
		// llOwnerSay accepts a key argument -- LSL converts at the call
		// boundary -- but LSL's `+` does not, so the operand needs an explicit
		// (string) cast once it becomes the right-hand side of a concat.
		// Without it the emitted text is rejected by VerifyOutput (E3008, and
		// E2003 because the ill-typed `+` has type void) and by SL.
		name:    "key argument",
		src:     `key k = "00000000-0000-0000-0000-00000000002a"; default { state_entry() { llOwnerSay(k); } }`,
		emitted: `key k = "00000000-0000-0000-0000-00000000002a"; default { state_entry() { llOwnerSay("P: " + (string)k); } }`,
		chat:    "P: 00000000-0000-0000-0000-00000000002a",
	}, {
		// Not just "no crash": the emitted text is compared against the same
		// script's untransformed output below, so any stray edit shows up.
		name:    "a script with no llOwnerSay",
		src:     `default { state_entry() { llSay(0, "quiet"); } }`,
		emitted: `default { state_entry() { llSay(0, "quiet"); } }`,
		chat:    "quiet", // llSay reaches the same chat buffer -- and unprefixed
	}} {
		t.Run(tc.name, func(t *testing.T) {
			p, s := addKeyParse(t, "addkey.lsl", tc.src)
			s.AddLLOwnerSayPrefix(prefix)
			checkTreeInvariants(t, s)
			emitted, chat := addKeyRun(t, p, "addkey.lsl", s)
			if got, want := collapse(emitted), collapse(tc.emitted); got != want {
				t.Errorf("emitted code:\nGot:  %s\nWant: %s", got, want)
			}
			if chat != tc.chat {
				t.Errorf("chat:\nGot:  %q\nWant: %q", chat, tc.chat)
			}
		})
	}
}

// TestAddLLOwnerSayPrefixLeavesOtherScriptsAlone is the other half of the
// "a script with no llOwnerSay" case: it pins the output against the SAME
// script compiled without the transform, so the case cannot be satisfied by an
// expectation that was simply copied from whatever the compiler emitted.
func TestAddLLOwnerSayPrefixLeavesOtherScriptsAlone(t *testing.T) {
	const src = `f(string m) { llSay(0, m); }
	             default { state_entry() { f("quiet"); llWhisper(0, "also quiet"); } }`
	_, before := addKeyParse(t, "same.lsl", src)
	want := before.String()

	_, after := addKeyParse(t, "same.lsl", src)
	after.AddLLOwnerSayPrefix("P: ")
	checkTreeInvariants(t, after)
	if got := after.String(); got != want {
		t.Errorf("a script with no llOwnerSay was rewritten:\nGot:  %q\nWant: %q", got, want)
	}
}

// TestAddLLOwnerSayPrefixEscapesPrefix pins the prefix as a RUNTIME value.  It
// lands in a StringConstant, whose Val the rest of the compiler reads as LSL
// SOURCE text -- the simulator runs it through decodeLSLString -- so a prefix
// used verbatim is read as escape syntax.  Before the fix a prefix containing a
// quote emitted `llOwnerSay("a"b" + "x")`, which is not a program, and one
// containing a backslash silently lost it: `back\slash` reached chat as
// `backslash`.
//
// The comparison is against the chat of the RE-PARSED program, so it pins the
// whole round trip and not just the tree.
func TestAddLLOwnerSayPrefixEscapesPrefix(t *testing.T) {
	for _, prefix := range []string{`P: `, `a"b `, `back\slash `, `both"and\ `, ``} {
		t.Run(prefix, func(t *testing.T) {
			p, s := addKeyParse(t, "esc.lsl", `default { state_entry() { llOwnerSay("x"); } }`)
			s.AddLLOwnerSayPrefix(prefix)
			checkTreeInvariants(t, s)
			_, chat := addKeyRun(t, p, "esc.lsl", s)
			if want := prefix + "x"; chat != want {
				t.Errorf("chat:\nGot:  %q\nWant: %q", chat, want)
			}
		})
	}
}

// TestAddLLOwnerSayPrefixTwice pins what a second call does, because nothing in
// the method says.  It is NOT idempotent: the second call finds the same
// llOwnerSay, whose argument is now the Binop the first call installed, and
// wraps that in turn.  Whether that is the intended contract is a question for
// the maintainer; this case exists so the answer cannot change by accident.
func TestAddLLOwnerSayPrefixTwice(t *testing.T) {
	p, s := addKeyParse(t, "twice.lsl", `default { state_entry() { llOwnerSay("x"); } }`)
	s.AddLLOwnerSayPrefix("A: ")
	s.AddLLOwnerSayPrefix("B: ")
	checkTreeInvariants(t, s)
	emitted, chat := addKeyRun(t, p, "twice.lsl", s)
	if got, want := collapse(emitted),
		collapse(`default { state_entry() { llOwnerSay("B: " + ("A: " + "x")); } }`); got != want {
		t.Errorf("emitted code:\nGot:  %s\nWant: %s", got, want)
	}
	if want := "B: A: x"; chat != want {
		t.Errorf("chat:\nGot:  %q\nWant: %q", chat, want)
	}
}

// TestAddLLOwnerSayPrefixPanicsOnFailedScript pins CURRENT, UNDESIRABLE
// behaviour -- see LOCAL/open/T19 item 3 and the review notes on this branch.
//
// AddLLOwnerSayPrefix is exported but defers bailOnFailure, whose contract
// (optimize.go:16) is "Functions calling bailOnFailure must be called from
// Optimize", because Optimize is what recovers the bail sentinel.  Called from
// outside, the sentinel escapes: a consumer that parses a script with any
// diagnostic, sees a non-nil Result.Script -- which it is, errors and all --
// and transforms it gets a panic carrying an UNEXPORTED value it cannot name,
// match or meaningfully report, instead of an error.
//
// The case also pins the arity guard, which is the one thing that makes this
// survivable at all: llOwnerSay() with no argument is E2008 and therefore
// fatal, but the walk still runs over that tree, so without `len(Parameters)
// != 1` the panic that escapes is an index-out-of-range from inside the
// compiler.  This is a guard that looks defensive and is in fact load-bearing.
func TestAddLLOwnerSayPrefixPanicsOnFailedScript(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
	}{
		{"a diagnostic anywhere in the script", `default { state_entry() { nosuchfunc(); llOwnerSay("x"); } }`},
		{"llOwnerSay with no argument at all", `default { state_entry() { llOwnerSay(); } }`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := script.New(nil)
			p.Pragmas = []string{"no-optimize"}
			var out bytes.Buffer
			r := p.Parse(&out, "failed.lsl", []byte(tc.src))
			if !r.Fatal {
				t.Fatalf("fixture should have failed to compile: %v", r.Errors)
			}
			if r.Script == nil {
				t.Fatalf("fixture no longer yields a Script; the hazard this pins is gone")
			}

			raised := func() (raised any) {
				defer func() { raised = recover() }()
				r.Script.AddLLOwnerSayPrefix("P: ")
				return nil
			}()

			if raised == nil {
				t.Fatalf("AddLLOwnerSayPrefix no longer panics on a failed script -- " +
					"if that was fixed deliberately, delete this case and assert the new contract")
			}
			// The value must at least be the bail sentinel and not a fault
			// from inside the walk; bail is unexported, so identify it by the
			// shape the caller can actually see.
			if _, ok := raised.(error); ok {
				t.Fatalf("the escaping panic is a runtime fault, not the bail sentinel: %v", raised)
			}
			t.Logf("panicked with %#v (an unexported sentinel the caller cannot name)", raised)
		})
	}
}

// collapse squeezes runs of whitespace to a single space so an expectation can
// be written on one line, matching what the test_cases harness does.
func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
