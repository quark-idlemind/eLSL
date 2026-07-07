package script

// Tests for the post-parse self-verification step (LSLParse.verify /
// LSLParse.reparse).  After lslparse emits code it re-parses that output as
// standard, unoptimized LSL; a re-parse failure means lslparse miscompiled
// the input (for example, emitting `++expr` where expr is not an lvalue) and
// is reported like any other error.

import (
	"bytes"
	"strings"
	"testing"
)

// TestReparseValid confirms that legal, standard LSL re-parses without error.
func TestReparseValid(t *testing.T) {
	p := New(nil)
	errs := p.reparse("valid.lsl", []byte(`default { state_entry() { integer a; ++a; } }`))
	if len(errs) != 0 {
		t.Fatalf("valid code should re-parse cleanly, got %d error(s): %v", len(errs), errs)
	}
}

// TestReparseInvalid confirms that the re-parse rejects a `++` applied to a
// non-lvalue -- the exact miscompile class the verify step exists to catch.
func TestReparseInvalid(t *testing.T) {
	p := New(nil)
	errs := p.reparse("invalid.lsl", []byte(`default { state_entry() { ++1; } }`))
	if len(errs) == 0 {
		t.Fatalf("`++1` is not legal LSL and must fail to re-parse")
	}
}

// TestVerifyNoFalsePositive drives a full Parse of enhanced LSL and confirms
// verify does not spuriously flag the well-formed output it produces.
func TestVerifyNoFalsePositive(t *testing.T) {
	p := New(nil)
	var out bytes.Buffer
	r := p.Parse(&out, "ok.lsl", []byte(`default { state_entry() { integer a = 1; a++; } }`))
	for _, e := range r.Errors {
		if strings.Contains(e.Message, "generated code failed to re-parse") {
			t.Fatalf("verify falsely rejected valid output: %v", e)
		}
	}
	if r.Fatal {
		t.Fatalf("unexpected fatal result: %v", r.Errors)
	}
}

// TestVerifyGuards confirms verify does nothing when there is no trustworthy
// output to check: an already-fatal Result, or one with a nil Script.  In
// both cases the Result must be left untouched (no spurious errors added).
func TestVerifyGuards(t *testing.T) {
	p := New(nil)

	fatal := &Result{Fatal: true}
	p.verify(fatal, "x.lsl")
	if len(fatal.Errors) != 0 {
		t.Fatalf("verify must skip an already-fatal Result, added %v", fatal.Errors)
	}

	nilScript := &Result{}
	p.verify(nilScript, "x.lsl")
	if nilScript.Fatal || len(nilScript.Errors) != 0 {
		t.Fatalf("verify must skip a nil-Script Result, got Fatal=%v Errors=%v",
			nilScript.Fatal, nilScript.Errors)
	}
}
