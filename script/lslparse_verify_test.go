package script

// Tests for the post-parse self-verification step (LSLParse.verify /
// LSLParse.reparse).  After elslc emits code it re-parses that output as
// standard, unoptimized LSL; a re-parse failure means elslc miscompiled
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
	errs := p.reparse("valid.lsl", []byte(`default { state_entry() { integer a; ++a; } }`), nil)
	if len(errs) != 0 {
		t.Fatalf("valid code should re-parse cleanly, got %d error(s): %v", len(errs), errs)
	}
}

// TestReparseInvalid confirms that the re-parse rejects a `++` applied to a
// non-lvalue -- the exact miscompile class the verify step exists to catch.
func TestReparseInvalid(t *testing.T) {
	p := New(nil)
	errs := p.reparse("invalid.lsl", []byte(`default { state_entry() { ++1; } }`), nil)
	if len(errs) == 0 {
		t.Fatalf("`++1` is not legal LSL and must fail to re-parse")
	}
}

// TestReparseSemanticChecks is the T4 guard proper.  Every input below is
// GRAMMATICALLY valid standard LSL -- the old parse-only re-parse returned zero
// errors for every one of them -- and is rejected only by a pass that runs
// after the parse.  That divide is exactly why the guard caught M1 (a
// redeclaration, reported from a grammar action) and missed M4 (an undefined
// call, reported by a pass), and each case here stands for one class of thing a
// bad transform can emit:
//
//	undefined call      what an over-eager elision leaves behind (M4)
//	unknown event       a handler that does not exist
//	wrong argument type a substitution that changed a type
//	bad initializer     the same, on a global
//	missing return      a control-flow rewrite that dropped a path
//	duplicate label     two minted labels colliding across sibling blocks;
//	                    Documentation/OptimizerSafety.md already claimed the
//	                    re-parse ran CheckLabels over the emitted text, which
//	                    only became true with this change
//
// The codes are asserted, not the prose: several of these messages appear at
// more than one site.
func TestReparseSemanticChecks(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want string
	}{
		{"undefined call", `default { state_entry() { f(); } }`, "E1037"},
		{"unknown event", `default { state_entry() { } bogus_event() { } }`, "E1039"},
		{"wrong argument type", "f(integer a) { }\ndefault { state_entry() { f(\"s\"); } }", "E2003"},
		{"bad initializer", "integer x = \"s\";\ndefault { state_entry() { llOwnerSay((string)x); } }", "E2004"},
		{"missing return", "integer f(integer x) { if (x > 0) return 1; }\n" +
			"default { state_entry() { llOwnerSay((string)f(1)); } }", "E3006"},
		{"duplicate label", `default { state_entry() { { @L; } { @L; } } }`, "E1024"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := New(nil)
			errs := p.reparse("gen.lsl", []byte(tc.src), nil)
			if len(errs) == 0 {
				t.Fatalf("the guard must reject this generated text:\n%s", tc.src)
			}
			for _, e := range errs {
				if e.CodeTag() == tc.want+": " {
					return
				}
			}
			t.Fatalf("want %s, got %v", tc.want, errs)
		})
	}
}

// TestReparseKnowsDeclaredEvents is the false-positive control for the case
// above, and the reason adoptEvents exists.  A $event declaration extends the
// event namespace for one compile and is not itself emitted, so the generated
// text names a handler a fresh lexer has never heard of.  Judging valid output
// against a narrower namespace than it was compiled in is the guard reporting
// an internal error on a correct script, which is worse than the hole it closes.
func TestReparseKnowsDeclaredEvents(t *testing.T) {
	p := New(nil)
	var out bytes.Buffer
	src := "$event newEvent(integer a);\n" +
		"default { newEvent(integer b) { llOwnerSay((string)b); } }\n"
	r := p.Parse(&out, "ev.lsl", []byte(src))
	if r.Fatal {
		t.Fatalf("a $event script must compile cleanly, got: %v", r.Errors)
	}

	// ...and the control on the control: without the declaration carried
	// across, that same output IS rejected.  So the test above is passing
	// because adoptEvents ran, not because nothing was checked.
	if errs := p.reparse("ev.lsl", []byte(r.Script.String()), nil); len(errs) == 0 {
		t.Fatal("without adoptEvents the emitted handler should be an unknown event")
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
	p.verify(fatal, "x.lsl", nil)
	if len(fatal.Errors) != 0 {
		t.Fatalf("verify must skip an already-fatal Result, added %v", fatal.Errors)
	}

	nilScript := &Result{}
	p.verify(nilScript, "x.lsl", nil)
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
	if errs := p.locate("faith.lsl", r.Script, nil); len(errs) != 0 {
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
	p.verify(res, "orig.lsl", nil)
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
		t.Fatalf("error should be tagged as an elslc defect, got %q", res.Errors[0].Message)
	}
}

// TestLineTagInternalSentinel pins the fix for the `#line -2` defect.
//
// initScope stamps every symbol it manufactures in Go with the pseudo-position
// `~`:-1 -- a sentinel for "came from the injected prologue, has no source
// line" -- and the builtinConstants (SEPARATOR and friends) are among them.
// lineTag emits origin-1, so treating that sentinel as a number produced
// `#line -2`, a directive the lexer rejects.  Anything not positive is not a
// source line and must get no tag at all.
func TestLineTagInternalSentinel(t *testing.T) {
	c := &StringConstant{Val: "\001"}
	yy := c.YYp()
	yy.file = "~"
	yy.line = -1
	if tag := lineTag(c); tag != "" {
		t.Fatalf("prologue node (line -1) must get no tag, got %q", tag)
	}
}

// TestBuiltinConstNoBadDirective is the end-to-end proof, and the minimised
// form of the elsl-library/timer/timer-test.lsl failure: a forward-declared
// function whose prototype is correctly not emitted makes the output fail the
// re-parse, and folding SEPARATOR plants a prologue-sourced node in that same
// output.  Before the fix the attribution pass tagged that node `#line -2`,
// E6004'd on its own directive, and -- E6004 being fatal, so locate() returned
// before running the front end -- reported that in place of the real
// CheckUndefined diagnostic, at a position in the nonexistent file `~`.
func TestBuiltinConstNoBadDirective(t *testing.T) {
	p := New(nil)
	src := "foo(string s);\ndefault { touch_start(integer n) { foo(SEPARATOR); } }\n"
	var out bytes.Buffer
	r := p.Parse(&out, "m.lsl", []byte(src))
	if !r.Fatal || len(r.Errors) == 0 {
		t.Fatal("a call to an undefined function must be reported")
	}
	for _, e := range r.Errors {
		if e.Code == E6004 {
			t.Fatalf("attribution emitted a directive it cannot itself read: %v", e)
		}
		if e.File == "~" || e.Line < 0 {
			t.Fatalf("error attributed to a non-source position: %s:%d", e.File, e.Line)
		}
	}
	e := r.Errors[0]
	if e.Code != E1037 || e.File != "m.lsl" || e.Line != 2 {
		t.Fatalf("want E1037 at m.lsl:2, got %d at %s:%d (%s)",
			e.Code, e.File, e.Line, e.Message)
	}
	if !strings.Contains(e.Message, "foo: undefined") {
		t.Fatalf("the real diagnostic must survive attribution, got %q", e.Message)
	}
}
