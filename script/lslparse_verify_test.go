package script

// Tests for the post-parse self-verification step (LSLParse.verify /
// LSLParse.reparse).  After lslparse emits code it re-parses that output as
// standard, unoptimized LSL; a re-parse failure means lslparse miscompiled
// the input (for example, emitting `++expr` where expr is not an lvalue) and
// is reported like any other error.

import (
	"bytes"
	"io"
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

// TestFirstUserTokenLine guards that the first construct in the user's script
// is attributed to its real source line rather than inheriting the line count
// of the internal constant imports parsed before it.  Regression for the
// stale-position capture at the import->user-script frame transition, which
// previously left the first user token reporting line 522.
func TestFirstUserTokenLine(t *testing.T) {
	p := New(nil)
	p.Pragmas = []string{"no-optimize"}
	var out bytes.Buffer
	r := p.Parse(&out, "src.lsl", []byte("integer first;\ndefault { state_entry() { } }\n"))
	if r.Fatal {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	var got int
	for _, g := range r.Script.Globals.Globals {
		if g.YY().file == "src.lsl" {
			got = g.YY().line
			break
		}
	}
	if got != 1 {
		t.Fatalf("first user global should be at source line 1, got %d", got)
	}
}

// TestLineTagOffByOne documents lineTag's contract: it emits origin-1 because
// the lexer treats `#line N` as naming the FOLLOWING physical line.  A node at
// source line L thus gets `#line L-1`, and a node with no source position (line
// 0) gets no tag at all.
func TestLineTagOffByOne(t *testing.T) {
	c := &IntConstant{Val: 0}
	if tag := lineTag(c); tag != "" {
		t.Fatalf("synthetic node (line 0) must get no tag, got %q", tag)
	}
	yy := c.YYp()
	yy.line = 10
	yy.file = "x.lsl"

	saved := Newline
	Newline = "\n"
	tag := lineTag(c)
	Newline = saved

	if want := "\n#path \"x.lsl\"\n#line 9\n"; tag != want {
		t.Fatalf("lineTag = %q, want %q", tag, want)
	}
}

// TestLocateFaithful confirms the annotated (one-node-per-line, #line-tagged)
// re-emission of a VALID script still parses cleanly.  The directives and
// layout must not change how the code parses, or attribution would be
// unreliable.
func TestLocateFaithful(t *testing.T) {
	p := New(nil)
	p.Pragmas = []string{"no-optimize"}
	src := "integer g;\nf(integer a, integer b)\n{\n    if (a == b) g = a + b;\n}\n" +
		"default\n{\n    state_entry() { f(1, 2); }\n}\n"
	var out bytes.Buffer
	r := p.Parse(&out, "faith.lsl", []byte(src))
	if r.Fatal {
		t.Fatalf("seed parse failed: %v", r.Errors)
	}
	if errs := p.locate("faith.lsl", r.Script); len(errs) != 0 {
		t.Fatalf("annotated valid code must re-parse cleanly, got: %v", errs)
	}
}

// TestFormatAttributed covers the shared renderer behind the --attribute CLI
// flag: it must tag the emitted code with #path/#line directives pointing at
// the source, the tagged text must still re-parse cleanly (in enhanced mode,
// where # directives are honored), and it must leave the layout globals as it
// found them so ordinary rendering afterward is unaffected.
func TestFormatAttributed(t *testing.T) {
	p := New(nil)
	p.Pragmas = []string{"no-optimize"}
	src := "integer g;\ndefault { state_entry() { g = 1; llOwnerSay((string)g); } }\n"
	var out bytes.Buffer
	r := p.Parse(&out, "attr.lsl", []byte(src))
	if r.Fatal {
		t.Fatalf("seed parse failed: %v", r.Errors)
	}

	savedN, savedS, savedI := Newline, Space, Indent
	got := FormatAttributed(r.Script)

	if Newline != savedN || Space != savedS || Indent != savedI {
		t.Fatalf("FormatAttributed must restore layout globals, got N=%q S=%q I=%q",
			Newline, Space, Indent)
	}
	if lineDebug {
		t.Fatal("FormatAttributed must restore lineDebug to false")
	}
	if !strings.Contains(got, "#path \"attr.lsl\"") {
		t.Fatalf("attributed output missing #path directive:\n%s", got)
	}
	if !strings.Contains(got, "#line ") {
		t.Fatalf("attributed output missing #line directive:\n%s", got)
	}

	// The attribution directives must not change how the code parses: re-parse
	// the tagged text in enhanced mode (which honors #, unlike standard), with
	// no-optimize so the text is taken verbatim -- exactly as locate() does.
	lex := newLexer(io.Discard, "attr.lsl", []byte(got), p.Definitions)
	lex.applyConfig(p)
	lex.pragma("no-optimize")
	lex.parse()
	if len(lex.errors) != 0 {
		t.Fatalf("attributed output must re-parse cleanly, got: %v", lex.errors)
	}
}

// TestVerifyAttributesToSource is the end-to-end proof: when the generated
// code is invalid, verify attributes the error to the ORIGINAL source line of
// the offending node rather than a position in the generated text.  The
// invalid output is produced by mutating the AST -- turning `a++` into `1++`,
// a `++` on a non-lvalue -- while stamping the bogus operand with a distinctive
// source line, modelling a miscompile that splices a non-lvalue into a ++ site.
func TestVerifyAttributesToSource(t *testing.T) {
	p := New(nil)
	p.Pragmas = []string{"no-optimize"}
	src := "default { state_entry() { integer a; a++; llOwnerSay((string)a); } }"
	var out bytes.Buffer
	r := p.Parse(&out, "orig.lsl", []byte(src))
	if r.Fatal {
		t.Fatalf("seed parse failed: %v", r.Errors)
	}

	var mutated bool
	r.Script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		if pf, ok := n.(*Postfix); ok {
			c := &IntConstant{Val: 1}
			yy := c.YYp()
			yy.line = 42
			yy.file = "orig.lsl"
			pf.Left = c
			mutated = true
			return false
		}
		return true
	})
	if !mutated {
		t.Fatal("expected a Postfix (a++) node to corrupt")
	}

	res := &Result{Script: r.Script}
	p.verify(res, "orig.lsl")
	if !res.Fatal || len(res.Errors) == 0 {
		t.Fatal("verify must flag the corrupted output")
	}
	if got := res.Errors[0].Line; got != 42 {
		t.Fatalf("error should attribute to source line 42, got %d (%s)",
			got, res.Errors[0].Message)
	}
	if got := res.Errors[0].File; got != "orig.lsl" {
		t.Fatalf("error should attribute to orig.lsl, got %q", got)
	}
	if !strings.Contains(res.Errors[0].Message, "failed to re-parse") {
		t.Fatalf("error should be tagged as an lslparse defect, got %q", res.Errors[0].Message)
	}
}
