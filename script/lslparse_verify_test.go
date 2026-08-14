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

	// The two exported forms of that same question, which is what an EXTERNAL
	// caller reaches for.  LSLParse.VerifyOutput is the `nil` call above wearing
	// a public name, so it inherits the false positive and cannot do otherwise;
	// Script.VerifyOutput carries the compile's lexer and does not (T19).  Both
	// are asserted so that a change to either is visible here.
	if errs := p.VerifyOutput("ev.lsl", []byte(r.Script.String())); len(errs) == 0 {
		t.Fatal("LSLParse.VerifyOutput has no lexer to adopt events from, so it " +
			"must still reject this; if it stopped, its doc comment is now wrong")
	}
	if errs := r.Script.VerifyOutput("ev.lsl", []byte(r.Script.String())); len(errs) != 0 {
		t.Fatalf("Script.VerifyOutput reported a false positive on a valid $event "+
			"script, which is the whole reason it exists: %v", errs)
	}
}

// TestReparsePrettyPrintUsesTheInputsLanguage pins the one compile whose output
// is NOT standard LSL.  --pp does not translate, so what it emits is the input,
// reformatted -- still eLSL -- and forcing "standard" on the re-check reports
// the user's own $len back as `internal error: generated code failed to
// re-parse: $ keywords not allowed in standard mode`.  That is the compiler
// blaming itself for a feature the user asked for, and it is the entire reason
// verification could not simply be switched on for --pp.
//
// Both directions are asserted, because only the pair is meaningful: the eLSL
// output must pass through the pretty-print path, and the SAME bytes must fail
// through the ordinary standard-forcing path.  Without the second assertion
// this test would pass with the re-check gutted.
func TestReparsePrettyPrintUsesTheInputsLanguage(t *testing.T) {
	p := New(nil)
	p.Pragmas = []string{"pretty-print"}
	var out bytes.Buffer
	src := "list L = [1, 2, 3];\n" +
		"default { state_entry() { llOwnerSay((string)$len(L)); } }\n"
	r := p.Parse(&out, "len.lsl", []byte(src))
	if r.Fatal || len(r.Errors) != 0 {
		t.Fatalf("faithfully printed eLSL must survive --pp, got: %v", r.Errors)
	}
	emitted := []byte(r.Script.String())
	if !strings.Contains(string(emitted), "$len") {
		t.Fatalf("--pp did not reproduce $len, so the case is vacuous:\n%s", emitted)
	}

	// The control: judged as standard LSL -- which is what every translating
	// compile's output is, and what the re-check forced before -- those same
	// bytes are refused.  So the compile above passed because adoptLanguage
	// ran, not because nothing was checked.
	if errs := p.reparse("len.lsl", emitted, nil); len(errs) == 0 {
		t.Fatal("under the standard-forcing path $len should be refused")
	}
}

// TestReparsePrettyPrintUsesTheInputsOptimization is the other half of the same
// idea and is [[C86]]: the language was adopted from the input, the OPTIMIZATION
// MODE was not.  The re-check forced "no-optimize" on every text it saw, which
// is a rule about not re-running the optimizer on optimizer output -- and --pp
// produces no optimizer output at all.  So a program whose lowering the OPTIMIZER
// performs was printed faithfully, re-checked in a mode it was never compiled
// in, and refused; eleven corpus scripts failed --pp outright, emitting nothing,
// while compiling clean.
//
// Each case is asserted in three directions, because only the three together say
// the mode is what changed:
//
//   - --pp SUCCEEDS, and its output still contains the construct, so the case is
//     not vacuous and the printer is not being credited for dropping it.
//   - the same source under --noopt FAILS with the diagnostic --pp used to
//     report.  That is the premise, measured rather than asserted: it is what
//     the forced pragma made the guard ask, and it is still the right answer to
//     that question.
//   - the same source compiles clean by DEFAULT.  That is what makes the --noopt
//     refusal the wrong question to have asked.
func TestReparsePrettyPrintUsesTheInputsOptimization(t *testing.T) {
	for _, tc := range []struct {
		name string
		// keep names out of the source so the two spellings cannot drift
		src, contains, refusal string
	}{
		// A constant fold is what makes this legal: SL's && is integer-only, so
		// both operands need a coercion.  LowerBoolBinops runs under
		// "no-optimize" and supplies the string's ("x" != ""), nothing there
		// supplies the float's, and the front end then refuses the tree the
		// compiler itself produced.  With the optimizer on, 300.0 && ... folds
		// before any check sees it.
		{
			name: "a fold the optimizer performs",
			src: "$stencil S(float .t, string .n) {\n" +
				"    integer .f() {\n" +
				"        if (.t && .n) {\n" +
				"            return 1;\n" +
				"        }\n" +
				"        return 0;\n" +
				"    }\n" +
				"}\n" +
				"S(A, 300.0, \"x\");\n" +
				"default { state_entry() { llOwnerSay((string)A.f()); } }\n",
			contains: "$stencil S(",
			refusal:  "float && integer: invalid type combination",
		},
		// The same shape stated outright: $error asserts that the optimizer
		// elides the call, so RejectErrorsNoOpt refuses it under the pragma
		// rather than let a raw $error( reach the output.  Under --pp there is
		// no output to protect -- the text is the input -- and `unused` is
		// elided by the compile that matters.
		{
			name: "an assertion the optimizer discharges",
			src: "unused() {\n" +
				"    $error(\"this call must not survive\");\n" +
				"}\n" +
				"default { state_entry() { llOwnerSay(\"hi\"); } }\n",
			contains: "$error(",
			refusal:  "$error requires optimization",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			pp := New(nil)
			pp.Pragmas = []string{"enhanced", "pretty-print"}
			r := pp.Parse(&out, "pp.elsl", []byte(tc.src))
			if r.Fatal || len(r.Errors) != 0 {
				t.Fatalf("--pp printed a program that compiles, so the guard must "+
					"pass it, got: %v", r.Errors)
			}
			if emitted := r.Script.String(); !strings.Contains(emitted, tc.contains) {
				t.Fatalf("--pp did not reproduce %q, so the case is vacuous:\n%s",
					tc.contains, emitted)
			}

			// The premise: this IS what a no-optimize compile says, so the guard
			// was reporting a real answer to the wrong question.
			no := New(nil)
			no.Pragmas = []string{"enhanced", "no-optimize"}
			switch rn := no.Parse(io.Discard, "noopt.elsl", []byte(tc.src)); {
			case len(rn.Errors) == 0:
				t.Fatalf("--noopt no longer refuses this, so the test no longer "+
					"stands for the mode the guard used to force:\n%s", tc.src)
			case !strings.Contains(rn.Errors[0].Message, tc.refusal):
				t.Fatalf("--noopt refused this for some other reason, so the case "+
					"has stopped being about %q: %v", tc.refusal, rn.Errors[0])
			}

			// And the reason that question was wrong: compiled the way the user
			// compiles it, the program is fine.
			def := New(nil)
			def.Pragmas = []string{"enhanced"}
			if rd := def.Parse(io.Discard, "def.elsl", []byte(tc.src)); rd.Fatal || len(rd.Errors) != 0 {
				t.Fatalf("the source must compile by default -- that is what makes "+
					"the --noopt refusal the wrong question: %v", rd.Errors)
			}
		})
	}
}

// TestPrettyPrintGuardStillChecksTheProgram is the negative control for the
// above: dropping "no-optimize" from the --pp re-check must not drop the CHECK.
// The guard's whole job under --pp is to refuse text that does not compile, and
// an undefined call is the class it was extended to catch in the first place (a
// pass reports it, not a grammar action).
func TestPrettyPrintGuardStillChecksTheProgram(t *testing.T) {
	p := New(nil)
	p.Pragmas = []string{"pretty-print"}
	var out bytes.Buffer
	r := p.Parse(&out, "bogus.lsl", []byte("default { state_entry() { llBogusCall(1); } }\n"))
	if !r.Fatal {
		t.Fatal("an undefined call must still fail the --pp guard")
	}
	if len(r.Errors) == 0 || !strings.Contains(r.Errors[0].Message, "llBogusCall: undefined") {
		t.Fatalf("the guard reported something other than the undefined call: %v", r.Errors)
	}
}

// collidingScript compiles a script whose inner block declares an `x` that the
// enclosing block declares too -- legal, because the inner one is scoped to its
// braces -- and then UNWRAPS that block by hand, splicing its statements into
// the parent's list.  That is the M1 miscompile performed deliberately: the
// input is valid, the emitted text redeclares x, and no pass in the tree today
// will do it for us because M1 is fixed.
//
// The returned Script is the tree as it stands where Optimize calls
// verifyGenerated, i.e. before ShrinkNames.
func collidingScript(t *testing.T) *Script {
	t.Helper()
	p := New(nil)
	p.Pragmas = []string{"no-optimize", "no-elide"}
	src := "default\n{\n    state_entry()\n    {\n" +
		"        { integer x = 5; llOwnerSay((string)x); }\n" +
		"        integer x = 7;\n" +
		"        llOwnerSay((string)x);\n    }\n}\n"
	var out bytes.Buffer
	r := p.Parse(&out, "collide.lsl", []byte(src))
	if r.Fatal {
		t.Fatalf("the INPUT is valid LSL and must compile: %v", r.Errors)
	}

	// Statements arrive wrapped in *AStatement; the block is inside.
	held := func(s Statement) Node {
		if a, ok := s.(*AStatement); ok {
			return a.Node
		}
		return s
	}

	var spliced bool
	r.Script.Walk(SelfFirst, nil, func(n Node, _ []Node, _ int) bool {
		b, ok := n.(*Block)
		if !ok || spliced {
			return !spliced
		}
		for i, st := range b.Statements {
			inner, ok := held(st).(*Block)
			if !ok {
				continue
			}
			ns := append([]Statement{}, b.Statements[:i]...)
			ns = append(ns, inner.Statements...)
			b.Statements = append(ns, b.Statements[i+1:]...)
			spliced = true
			return false
		}
		return true
	})
	if !spliced {
		t.Fatal("expected a nested *Block to unwrap")
	}
	return r.Script
}

// bailed runs f and reports whether it ended in panic(bail) -- the way a pass
// inside Optimize reports a fatal diagnostic.  Any other panic is re-raised.
func bailed(f func()) (b bool) {
	defer func() {
		switch r := recover(); r {
		case bail:
			b = true
		case nil:
		default:
			panic(r)
		}
	}()
	f()
	return
}

// TestVerifyOutputIsOptIn is the gate: the guard must do nothing at all unless
// it was asked for.  The tree here emits code the guard rejects, so "no error"
// is only possible if the check never ran -- a gate that silently left the
// check running would fail this, and so would one that left it off when asked.
//
// All three ways of asking are covered: off (the shipped default), the
// verify-output pragma (a user's #pragma, .elslrc or -P), and forceVerify (the
// test binary's own switch, which is why it is saved and restored).
func TestVerifyOutputIsOptIn(t *testing.T) {
	saved := forceVerify
	defer func() { forceVerify = saved }()
	forceVerify = false

	s := collidingScript(t)
	if bailed(s.verifyGenerated) {
		t.Fatal("the guard must not run when it was not asked for")
	}
	if len(s.lexer.errors) != 0 || s.lexer.fatal {
		t.Fatalf("off by default means no diagnostics at all, got %v", s.lexer.errors)
	}
	if s.lexer.verified != "" {
		t.Fatal("nothing was checked, so nothing should be recorded as checked")
	}

	s = collidingScript(t)
	s.lexer.pragma("verify-output")
	if !bailed(s.verifyGenerated) {
		t.Fatal("#pragma verify-output must enable the guard")
	}
	if !s.lexer.fatal || len(s.lexer.errors) == 0 {
		t.Fatal("an enabled guard must report the redeclaration it emitted")
	}

	forceVerify = true
	s = collidingScript(t)
	if !bailed(s.verifyGenerated) {
		t.Fatal("forceVerify must enable the guard for the test binary")
	}
}

// TestVerifyPreRenameSeesCollision is change B's proof, in two halves.
//
// The first half is the guard doing its job: the collision is caught, reported
// as an elslc defect, and attributed to the SOURCE line of the declaration that
// collided rather than to a position in the generated text.
//
// The second half is why it must run where it does.  ShrinkNames renames the
// two declarations apart, after which the emitted text re-parses perfectly --
// so a guard that only looked at the final output would pass this program and
// call a miscompile correct.  That is the whole of T20's ruling, as a test.
func TestVerifyPreRenameSeesCollision(t *testing.T) {
	saved := forceVerify
	defer func() { forceVerify = saved }()
	forceVerify = true

	s := collidingScript(t)
	if !bailed(s.verifyGenerated) {
		t.Fatal("the emitted text redeclares x; the guard must reject it")
	}
	var found bool
	for _, e := range s.lexer.errors {
		if e.CodeTag() != "E1043: " {
			continue
		}
		found = true
		if !strings.Contains(e.Message, "generated code failed to re-parse") {
			t.Errorf("must be tagged as an elslc defect, got %q", e.Message)
		}
		if e.File != "collide.lsl" || e.Line != 6 {
			t.Errorf("want attribution to collide.lsl:6 (the second declaration), got %s:%d",
				e.File, e.Line)
		}
	}
	if !found {
		t.Fatalf("want E1043 (redeclaration), got %v", s.lexer.errors)
	}

	// The masking control.  Same corrupt tree, renamed: the output is now
	// clean, so the end-of-compile check has nothing to find.
	s = collidingScript(t)
	s.lexer.pragma("shrink-names")
	s.ShrinkNames()
	p := New(nil)
	if errs := p.reparse("collide.lsl", []byte(s.String()), s.lexer); len(errs) != 0 {
		t.Fatalf("ShrinkNames should have hidden the collision, got %v", errs)
	}
}

// TestVerifyGeneratedRunsBeforeRename pins the call site and its POSITION: a
// full, ordinary compile with shrink-names on must have checked text that still
// carries the user's names.  Delete the call from Optimize and nothing is
// recorded as checked; move it below ShrinkNames and the recorded text is the
// renamed one.  Either way this fails, which is what the unit tests above --
// calling verifyGenerated directly -- cannot notice.
func TestVerifyGeneratedRunsBeforeRename(t *testing.T) {
	saved := forceVerify
	defer func() { forceVerify = saved }()
	forceVerify = false

	p := New(nil)
	p.Pragmas = []string{"verify-output", "shrink-names"}
	var out bytes.Buffer
	src := "integer counterVariable;\n" +
		"default {\n    state_entry() { counterVariable = llGetUnixTime(); }\n" +
		"    touch_start(integer n) { llOwnerSay((string)counterVariable); }\n}\n"
	r := p.Parse(&out, "rename.lsl", []byte(src))
	if r.Fatal {
		t.Fatalf("valid script must compile with the guard on: %v", r.Errors)
	}
	checked, final := r.Script.lexer.verified, r.Script.String()
	if checked == "" {
		t.Fatal("Optimize did not run the pre-rename guard at all")
	}
	if !strings.Contains(checked, "counterVariable") {
		t.Errorf("the checked text should still carry the source names:\n%s", checked)
	}
	if strings.Contains(final, "counterVariable") {
		t.Errorf("shrink-names should have renamed the emitted text:\n%s", final)
	}
}

// TestVerifyRechecksOnlyChangedText covers the other half of running the guard
// early: verify skips the text verifyGenerated already cleared, and re-checks
// it as soon as a later pass changes a byte of it.  Skipping is what keeps the
// guard to one front-end run when ShrinkNames is off; re-checking is what keeps
// ShrinkNames itself covered.  The input here is text the guard rejects, so a
// skip and a check are told apart by whether the error appears.
func TestVerifyRechecksOnlyChangedText(t *testing.T) {
	s := collidingScript(t)
	emitted := s.String()

	res := &Result{Script: s}
	p := New(nil)
	s.lexer.verified = emitted
	p.verify(res, "collide.lsl", s.lexer)
	if res.Fatal || len(res.Errors) != 0 {
		t.Fatalf("verify must skip text the pre-rename check already cleared, got %v", res.Errors)
	}

	s.lexer.verified = "// what the pre-rename check saw was not this\n"
	p.verify(res, "collide.lsl", s.lexer)
	if !res.Fatal || len(res.Errors) == 0 {
		t.Fatal("verify must re-check output that changed after the pre-rename check")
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

	// c has no lexer, so it prints under defaultLayout, whose newline is "\n".
	tag := lineTag(c)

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
	// No failure to reproduce, because there is no failure: a clean annotated
	// parse of a clean script must report nothing and must not call that a
	// failed attribution either.
	errs, notes := p.locate("faith.lsl", r.Script, nil, nil)
	if len(errs) != 0 {
		t.Fatalf("annotated valid code must re-parse cleanly, got: %v", errs)
	}
	if len(notes) != 0 {
		t.Fatalf("attribution of valid code must not fail on its own directives, got: %v", notes)
	}
}

// TestFormatAttributed covers the shared renderer behind the --attribute CLI
// flag: it must tag the emitted code with #path/#line directives pointing at
// the source, the tagged text must still re-parse cleanly (in enhanced mode,
// where # directives are honored), and it must leave the compile's layout as
// it found it so ordinary rendering afterward is unaffected.
func TestFormatAttributed(t *testing.T) {
	p := New(nil)
	p.Pragmas = []string{"no-optimize"}
	src := "integer g;\ndefault { state_entry() { g = 1; llOwnerSay((string)g); } }\n"
	var out bytes.Buffer
	r := p.Parse(&out, "attr.lsl", []byte(src))
	if r.Fatal {
		t.Fatalf("seed parse failed: %v", r.Errors)
	}

	saved := r.Script.yy.lex.layout
	got := FormatAttributed(r.Script)

	if now := r.Script.yy.lex.layout; now != saved {
		t.Fatalf("FormatAttributed must restore the compile's layout, got %+v want %+v",
			now, saved)
	}
	if r.Script.yy.lex.layout.lineDebug {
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
			// Replace, not `pf.Left = c`: a pass splices a node in through
			// Replace/Inherit, which is what stamps the new node with the
			// enclosing compile's lexer and scope.  The attributed render
			// asks each node which compile it belongs to (layoutOf), so a
			// node spliced in with neither a lexer nor a parent -- which
			// CheckYY reports as E7005 in its own right -- would be laid out
			// under the default layout instead of the attribution one and
			// would lose its #line tag.  Assigning the field directly modelled
			// a splice no pass performs, and only ever worked because the
			// layout was a package variable.
			Replace(pf.Left, c)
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

// TestAttributeDiscardsOwnDirectiveErrors is T22: a malformed `#path`/`#line`
// directive is elslc complaining about text elslc wrote, and it must never be
// reported in place of the user's diagnostic.
//
// The script is TestBuiltinConstNoBadDirective's shape: a prototype is
// correctly not emitted, so the generated text calls an undefined function --
// a fault reported by a PASS (E1037), which is the class that goes missing.
// The bad directive is injected by rewriting the first `#line N` the attributed
// text carries into `#line -2`, which is the exact text lineTag produced for a
// prologue-sourced node before 42a2d48 fixed it.  Injecting it rather than
// provoking it keeps the test alive after that fix: it is the DISCARD that is
// under test here, not the arithmetic that made the directive bad.
//
// Three arms, and the middle one is the substance of the entry:
//
//	good directives  attribute reports E1037 at m.lsl:2 -- the real diagnostic,
//	                 at the real source line, which is what locate() is for
//	raw lexer, bad   the errors are E6004 and NOTHING ELSE: E6004 sets fatal,
//	                 optimize() returns at once on a fatal lexer, so the pass
//	                 that reports E1037 never runs.  The real diagnostic is not
//	                 outranked, it is never produced
//	attribute, bad   no errors at all, plus the E7043 note.  Empty is the whole
//	                 point: the caller keeps the un-attributed errors it already
//	                 has, so the user reads the real message at a worse position
func TestAttributeDiscardsOwnDirectiveErrors(t *testing.T) {
	p := New(nil)
	src := "foo(string s);\ndefault { touch_start(integer n) { foo(\"x\"); } }\n"
	var out bytes.Buffer
	r := p.Parse(&out, "m.lsl", []byte(src))
	if r.Script == nil {
		t.Fatalf("seed parse produced no script: %v", r.Errors)
	}
	good := FormatAttributed(r.Script)

	// What the plain re-parse of the same generated text reports, which is the
	// failure the attribution is asked to position -- and, since T35, the thing
	// it has to reproduce before it is believed.
	failed := p.reparse("m.lsl", []byte(r.Script.String()), nil)
	if len(failed) != 1 || failed[0].Code != E1037 {
		t.Fatalf("want one E1037 from the plain re-parse, got %v", failed)
	}

	run := func(text string) (located, notes []Error) {
		lex := newLexer(io.Discard, "m.lsl", []byte(text), p.Definitions)
		lex.applyConfig(p)
		return attribute(lex, nil, failed)
	}

	// Arm 1: the directives are sound, so attribution does its job.
	located, notes := run(good)
	if len(notes) != 0 {
		t.Fatalf("sound directives must not report an attribution failure: %v", notes)
	}
	if len(located) != 1 || located[0].Code != E1037 ||
		located[0].File != "m.lsl" || located[0].Line != 2 {
		t.Fatalf("want one E1037 at m.lsl:2, got %v", located)
	}

	// Break the first directive, exactly as lineTag once did.
	i := strings.Index(good, "#line ")
	if i < 0 {
		t.Fatalf("attributed output carries no #line directive:\n%s", good)
	}
	j := i + strings.IndexByte(good[i:], '\n')
	bad := good[:i] + "#line -2" + good[j:]

	// Arm 2: the loss, measured rather than asserted from the source.  Run the
	// same front end attribute runs, without attribute's discard.
	lex := newLexer(io.Discard, "m.lsl", []byte(bad), p.Definitions)
	lex.applyConfig(p)
	lex.pragma("no-optimize")
	if lex.parse() == 0 && !lex.fatal {
		lex.optimize()
	}
	for _, e := range lex.errors {
		if e.Code == E1037 {
			t.Fatalf("E1037 reached the error list; T22's premise is that it "+
				"cannot, so this test proves nothing: %v", lex.errors)
		}
	}
	if len(lex.errors) == 0 || lex.errors[0].Code != E6004 {
		t.Fatalf("want the lexer's own E6004 about `#line -2`, got %v", lex.errors)
	}

	// Arm 3: the fix.  Nothing is reported as the program's fault, and the
	// attribution failure is reported separately so it is not hidden either.
	located, notes = run(bad)
	for _, e := range located {
		if selfInflicted(e) {
			t.Fatalf("a complaint about elslc's own directive was reported as "+
				"the user's error: %v", e)
		}
	}
	if len(located) != 0 {
		t.Fatalf("a failed attribution has nothing trustworthy to say, got %v", located)
	}
	if len(notes) != 1 || notes[0].Code != E7043 || notes[0].File != "m.lsl" {
		t.Fatalf("want one E7043 note against m.lsl, got %v", notes)
	}
	if !strings.Contains(notes[0].Message, "attribution failed") ||
		!strings.Contains(notes[0].Message, "invalid #line line number -2") {
		t.Fatalf("the note must say what failed and why, got %q", notes[0].Message)
	}
	// Which RULE discarded it, and not merely that something did.  T35 added a
	// second and more general one -- keep the attribution only if it reproduces
	// the failure -- and this shape trips both, so without this assertion the
	// test would stay green with selfInflicted deleted, and would then be
	// pinning T35's fix while claiming to pin T22's.  They are not the same
	// rule: see unusable for what a rejected directive does to the POSITIONS of
	// an attribution whose messages are right.
	if strings.Contains(notes[0].Message, "reported a different failure") {
		t.Errorf("the directive complaint must be discarded as SELF-INFLICTED, "+
			"not merely as a non-reproduction: %q", notes[0].Message)
	}

	// The two rules disagreeing, which is the case the special case is for: an
	// attribution that reproduces the failure exactly and still may not be used,
	// because a directive it wrote was rejected and every position after that
	// one names another node's line.
	directive := []Error{{Code: E6004, Message: "invalid #line line number -2"}}
	if !sameDiagnostics(directive, directive) {
		t.Fatal("a list must reproduce itself, or this case proves nothing")
	}
	if why := unusable(directive, directive); why == "" {
		t.Error("a directive complaint must be discarded even when the attribution " +
			"reproduced the failure exactly")
	}
}

// enumMisattributed is T35's script.  `$enum` is newline-delimited, so a `#line`
// directive lineTag inserts into its member list ENDS the list, and the
// attributed re-parse fails on the compiler's own annotation -- at line 3, which
// is inside an `$enum` that is perfectly correct.  The real fault is the call to
// llBogusCall on the last line, and it is what the plain re-parse of the emitted
// text reports.
//
// --pp is what puts a `$enum` into emitted text at all (a translating compile
// lowers it away), and it forces the verify-output guard on, so this is the
// shape a user meets.
const enumMisattributed = `$enum (
    A = 1
    B
)
default { state_entry() { llOwnerSay((string)A); llBogusCall(); } }
`

// TestAttributionMustReproduceTheFailure is [[T35]]: the attributed re-parse's
// own error replaced the real diagnostic, because the caller believed any
// non-empty attribution result.
//
// This is [[T22]] a second time -- the attribution pass reporting itself in
// place of the program -- and it is why T22's fix could not stay an enumeration:
// the error here is a plain syntax error, not one of the two directive
// complaints selfInflicted names, so it walked through that filter untouched.
// What catches it is unusable's rule, which does not care how the attribution
// went wrong: it is kept only if it REPRODUCES the failure the plain re-parse
// found.
//
// Two arms.  The first is the premise, measured rather than asserted from the
// source: the annotated text really does fail on its own directive, and really
// does NOT contain the diagnostic the user needs -- so this test is about the
// discard and not about a `$enum` that stopped being annotated.  The second is
// the fix, end to end, through Parse.
func TestAttributionMustReproduceTheFailure(t *testing.T) {
	p := New(nil)
	p.Pragmas = []string{"enhanced", "pretty-print"}
	var out bytes.Buffer
	r := p.Parse(&out, "mis.elsl", []byte(enumMisattributed))
	if r.Script == nil {
		t.Fatalf("seed parse produced no script: %v", r.Errors)
	}

	// Arm 1: the premise.  Run what locate() runs, without the discard.
	lex := newLexer(io.Discard, "mis.elsl", []byte(FormatAttributed(r.Script)), p.Definitions)
	lex.applyConfig(p)
	lex.pragma("no-optimize")
	if lex.parse() == 0 && !lex.fatal {
		lex.optimize()
	}
	var sawEnumBreak bool
	for _, e := range lex.errors {
		if e.Code == E1037 {
			t.Fatalf("the annotated parse reported the real fault after all, so "+
				"this test proves nothing: %v", lex.errors)
		}
		if strings.Contains(e.Message, "unexpected '='") {
			sawEnumBreak = true
			if e.Line != 3 {
				t.Errorf("want the annotation's own error at the $enum member "+
					"line 3, got line %d (%s)", e.Line, e.Message)
			}
		}
	}
	if !sawEnumBreak {
		t.Fatalf("the #line directive no longer breaks the $enum member list, so "+
			"T35's premise is gone: %v", lex.errors)
	}

	// Arm 2: the fix.  The user reads the real diagnostic, and the note says the
	// position it carries is not a source position.
	if !r.Fatal || len(r.Errors) == 0 {
		t.Fatalf("the emitted text calls an undefined function and must be refused: %v", r.Errors)
	}
	first := r.Errors[0]
	if first.Code != E1037 || !strings.Contains(first.Message, "llBogusCall: undefined") {
		t.Fatalf("want the real E1037 first, got %d: %s", first.Code, first.Message)
	}
	for _, e := range r.Errors {
		// The note may QUOTE the annotation's error -- that is its job, and the
		// compiler's own defect must not be hidden either.  What must not happen
		// is that error being reported as the program's.
		if e.Code != E7043 && strings.Contains(e.Message, "unexpected '='") {
			t.Fatalf("the annotation's own syntax error reached the user: %v", e)
		}
	}
	last := r.Errors[len(r.Errors)-1]
	if last.Code != E7043 {
		t.Fatalf("want the E7043 attribution note last, got %d: %s", last.Code, last.Message)
	}
	if !strings.Contains(last.Message, "did not reproduce the failure") &&
		!strings.Contains(last.Message, "reported a different failure") {
		t.Fatalf("the note must say the attribution was not usable, got %q", last.Message)
	}
}

// TestSameDiagnosticsIgnoresPositionsOnly pins the comparison unusable is built
// from, in both directions.
//
// Ignoring positions is not a convenience: the two re-parses read the same
// program from two different texts, so the position is the one thing they are
// SUPPOSED to disagree about -- and a position written into the message body by
// declaredAt disagrees exactly as much as the Line field does.  Refusing those
// would drop attribution for every redeclaration, which is the class the
// pre-rename guard exists to catch (TestVerifyPreRenameSeesCollision), and
// nothing but this comparison stands between that test and a regression to a
// generated-text line.
//
// The other direction is the whole point of the rule: anything that is not a
// position must still count as a different diagnostic.
func TestSameDiagnosticsIgnoresPositionsOnly(t *testing.T) {
	const (
		at3   = "redeclaration of integer x; previously declared at collide.lsl:3"
		at5   = "redeclaration of integer x; previously declared at collide.lsl:5"
		bare3 = "redeclaration of integer x; previously declared at line 3"
		bare9 = "redeclaration of integer x; previously declared at line 9"
	)
	for _, tc := range []struct {
		name string
		a, b []Error
		want bool
	}{
		{"identical", []Error{{Code: E1037, Message: "f: undefined"}},
			[]Error{{Code: E1037, Message: "f: undefined"}}, true},
		{"position fields differ", []Error{{Code: E1037, Line: 9, Column: 8, Message: "f: undefined"}},
			[]Error{{Code: E1037, Line: 2, Column: 0, Message: "f: undefined"}}, true},
		{"position inside the message differs", []Error{{Code: E1043, Message: at3}},
			[]Error{{Code: E1043, Message: at5}}, true},
		{"fileless position inside the message differs", []Error{{Code: E1043, Message: bare3}},
			[]Error{{Code: E1043, Message: bare9}}, true},
		// T35: same length, and the annotation's syntax error even shares the
		// code every syntax error carries.  Only the message tells them apart.
		{"syntax error for a pass error", []Error{{Code: E1037, Message: "llBogusCall: undefined"}},
			[]Error{{Message: "syntax error: unexpected '=', expecting ')'"}}, false},
		{"different code", []Error{{Code: E1037, Message: "f: undefined"}},
			[]Error{{Code: E1005, Message: "f: undefined"}}, false},
		{"different name at the same position", []Error{{Code: E1043, Message: "redeclaration of integer x; previously declared at a.lsl:3"}},
			[]Error{{Code: E1043, Message: "redeclaration of integer y; previously declared at b.lsl:3"}}, false},
		{"attribution found nothing", []Error{{Code: E1037, Message: "f: undefined"}}, nil, false},
		{"attribution found one more", []Error{{Code: E1037, Message: "f: undefined"}},
			[]Error{{Code: E1037, Message: "f: undefined"}, {Message: "syntax error: unexpected ')'"}}, false},
		{"same set, other order", []Error{{Code: E1037, Message: "f: undefined"}, {Code: E1037, Message: "g: undefined"}},
			[]Error{{Code: E1037, Message: "g: undefined"}, {Code: E1037, Message: "f: undefined"}}, false},
		{"nothing failed, nothing found", nil, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sameDiagnostics(tc.a, tc.b); got != tc.want {
				t.Fatalf("sameDiagnostics = %v, want %v\n a: %v\n b: %v", got, tc.want, tc.a, tc.b)
			}
			// unusable's verdict follows, and says why when it refuses.
			why := unusable(tc.a, tc.b)
			if (why == "") != tc.want {
				t.Fatalf("unusable = %q, want usable=%v", why, tc.want)
			}
		})
	}
}
