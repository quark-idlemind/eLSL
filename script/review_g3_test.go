package script

// Tests written to verify or refute the "Group 3: Lexer, Parser & Grammar"
// findings of CodeReview.md.  Each test asserts the behaviour the review says
// is CORRECT.  A confirmed finding is parked with t.Skip("CONFIRMED ...") as its
// first statement, leaving the assertion below it intact so that deleting the
// Skip turns it into a live regression test once the fix lands.  A refuted
// finding's test stays live as a guard.
//
// Companion test cases: test_cases/test-review-g3.

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// g3Compile runs a whole compile through the public entry point and returns
// the emitted text and every error message.  A panic is returned as an error
// rather than taking the test binary down.
func g3Compile(t *testing.T, path, src string, setup func(p *LSLParse)) (out string, errs []string, panicked any) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			panicked = r
		}
	}()
	p := New(nil)
	if setup != nil {
		setup(p)
	}
	var w bytes.Buffer
	r := p.Parse(&w, path, []byte(src))
	for _, e := range r.Errors {
		errs = append(errs, e.String())
	}
	if r.Script != nil && !r.Fatal {
		out = r.Script.String()
	}
	return out, errs, nil
}

// g3Lex returns every token the lexer produces for src.
func g3Lex(t *testing.T, src string) (toks []*token, x *yyLex) {
	t.Helper()
	var output bytes.Buffer
	x = newLexer(&output, "g3.lsl", []byte(src), nil)
	for {
		tk := nextToken(x)
		if tk == nil {
			return toks, x
		}
		toks = append(toks, tk)
	}
}

// G3.1: (float)"1e+" -- convertIntPart strips '+' and then indexes s[0] of
// the now-empty string.
func TestReviewG3_1_ConvertFloatPlusExponentNoPanic(t *testing.T) {
	t.Skip(`CONFIRMED G3.1: convertFloat("1e+") panics, index out of range in convertIntPart`)
	for _, s := range []string{"1e+", "+", "2.5e+"} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("convertFloat(%q) panicked: %v", s, r)
				}
			}()
			want := 0.0
			switch s {
			case "1e+":
				want = 1
			case "2.5e+":
				want = 2.5
			}
			if got := convertFloat(s); got != want {
				t.Errorf("convertFloat(%q) = %v, want %v", s, got, want)
			}
		}()
	}
}

// G3.2.2: (float)"0e999" must be 0, not 0 * Pow10(999) = 0 * Inf = NaN.
func TestReviewG3_2_2_ConvertFloatZeroTimesHugeExponent(t *testing.T) {
	t.Skip(`CONFIRMED G3.2.2: convertFloat("0e999") is NaN (0 * Pow10(999))`)
	for _, s := range []string{"0e999", "0.0e400", "-0e999"} {
		if got := convertFloat(s); got != 0 || math.IsNaN(got) {
			t.Errorf("convertFloat(%q) = %v, want 0", s, got)
		}
	}
}

// G3.2.3: an exponent too large for an int must saturate (to +Inf here), not
// wrap.  2^64+1 wraps to 1 in convertIntPart's int accumulator, giving 10.
func TestReviewG3_2_3_ConvertFloatExponentOverflow(t *testing.T) {
	t.Skip(`CONFIRMED G3.2.3: exponent 2^64+1 wraps to 1, so "1e18446744073709551617" folds to 10`)
	for _, s := range []string{"1e18446744073709551617", "1e99999999999999999999"} {
		if got := convertFloat(s); !math.IsInf(got, 1) {
			t.Errorf("convertFloat(%q) = %v, want +Inf", s, got)
		}
	}
	if got := convertFloat("1e-18446744073709551617"); got != 0 {
		t.Errorf("convertFloat(1e-18446744073709551617) = %v, want 0", got)
	}
}

// G3.3.2: a float literal whose exponent overflows the accumulator must not
// silently lex as 1.0.  Either +Inf or a lex error is acceptable.
func TestReviewG3_3_2_FloatLiteralExponentOverflow(t *testing.T) {
	t.Skip(`CONFIRMED G3.3.2: literal 1e18446744073709551616 lexes as 1.0 (exponent wraps)`)
	for _, src := range []string{"1e18446744073709551616", "1.0e18446744073709551617"} {
		toks, _ := g3Lex(t, src)
		if len(toks) != 1 {
			t.Errorf("%s: got %d tokens %v, want 1", src, len(toks), toks)
			continue
		}
		tk := toks[0]
		if tk.kind == bad {
			continue
		}
		if tk.kind != float || !math.IsInf(tk.f, 1) {
			t.Errorf("%s lexed as kind %d value %v, want +Inf (or a lex error)", src, tk.kind, tk.f)
		}
	}
}

// G3.3.4: getFloat accumulates fractional digits by repeated m*=0.1, which
// drifts from the correctly rounded value strconv.ParseFloat gives.  The
// assertion is on float64 (what the lexer hands on); a second, separate check
// reports whether any drift survives rounding to SL's float32.
func TestReviewG3_3_4_FloatLiteralCorrectlyRounded(t *testing.T) {
	t.Skip(`CONFIRMED G3.3.4 (float64 only): fractional digits accumulate drift, 0.3 lexes as 0.30000000000000004`)
	lits := []string{"0.3", "0.7", "1.1", "2.675", "0.123456789", "3.14159265358979323846",
		"0.000001", "123456.789", "0.1e1", "9.999999", "1.4142135623730951"}
	var bad64 []string
	for _, lit := range lits {
		toks, _ := g3Lex(t, lit)
		if len(toks) != 1 || toks[0].kind != float {
			t.Fatalf("%s: unexpected tokens %v", lit, toks)
		}
		want, _ := strconv.ParseFloat(lit, 64)
		if toks[0].f != want {
			bad64 = append(bad64, fmt.Sprintf("%s: got %.20g want %.20g", lit, toks[0].f, want))
		}
	}
	if len(bad64) != 0 {
		t.Errorf("float literals not correctly rounded (float64):\n%s", strings.Join(bad64, "\n"))
	}
}

// G3.3.4 (reachability): does the float64 drift ever change the float32 value
// SL actually stores?  Searches 50000 decimal literals plus float32 midpoints.
// CONFIRMED by the audit pass: the exact float32 midpoints at the end of the
// list (1 + 4.5*2^-23 and friends) drift upward past the tie, so
// 1.000000536441802978515625 lexes to float32 1.0000006 where round-to-even
// gives 1.0000005 -- visible in emitted code as "5.960464" for
// (a - 1.0) * 1e7 instead of "4.768372".
func TestReviewG3_3_4_FloatLiteralDriftReachesFloat32(t *testing.T) {
	t.Skip("CONFIRMED G3.3.4: exact float32 midpoints such as 1.000000536441802978515625 lex to the wrong float32")
	// One lexer over many literals: building a lexer is expensive.
	var lits []string
	for i := 0; i < 50000; i++ {
		lits = append(lits, fmt.Sprintf("%d.%07d", (i*31)%100000, (i*7919)%10000000))
	}
	// Literals exactly at (or a hair either side of) a float32 rounding
	// midpoint, where any float64 drift decides the rounding direction.
	lits = append(lits, "1.000000059604644775390625", "0.500000029802322387695312",
		"0.5000000298023223876953125", "2.00000011920928955078125",
		"0.10000000521540641784667969", "1.0000000596046448", "1.0000000596046447",
		// Exact float32 ties found by the audit; these do cross.
		"1.000000536441802978515625", "1.000000655651092529296875",
		"1.000001609325408935546875")
	toks, _ := g3Lex(t, strings.Join(lits, " "))
	if len(toks) != len(lits) {
		t.Fatalf("got %d tokens for %d literals", len(toks), len(lits))
	}
	var diffs []string
	n := 0
	for i, lit := range lits {
		// Against float32(ParseFloat(lit, 64)) -- the fix the review proposes --
		// so that a difference is the accumulation drift and not the double
		// rounding (decimal -> float64 -> float32) every float64 path has:
		// "1.0000000596046448" is above the float32 midpoint but rounds to it
		// in float64, so both paths give 1.0 where a direct float32 parse
		// gives 1.0000001.
		want, _ := strconv.ParseFloat(lit, 64)
		if float32(toks[i].f) != float32(want) {
			n++
			if len(diffs) < 5 {
				diffs = append(diffs, fmt.Sprintf("%s: lexed %v, want %v", lit, float32(toks[i].f), float32(want)))
			}
		}
	}
	if n != 0 {
		t.Errorf("%d of %d literals lex to a different float32 than the correctly rounded value, e.g.:\n%s",
			n, len(lits), strings.Join(diffs, "\n"))
	}
}

// G3.4: IMPORTED must be defined for EVERY #import, not just the first one in
// a file.
func TestReviewG3_4_ImportedDefinedOnSecondImport(t *testing.T) {
	t.Skip(`CONFIRMED G3.4: IMPORTED is not defined for the second #import in a file`)
	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.lsl", "#ifdef IMPORTED\ninteger fromA;\n#endif\n")
	write("b.lsl", "#ifdef IMPORTED\ninteger fromB;\n#endif\n")
	var output bytes.Buffer
	x := newLexer(&output, filepath.Join(dir, "main.lsl"),
		[]byte("#import \"a.lsl\"\n#import \"b.lsl\"\n"), nil)
	var names []string
	for {
		tk := nextToken(x)
		if tk == nil {
			break
		}
		if tk.kind == IDENTIFIER {
			names = append(names, tk.s)
		}
	}
	if s := output.String(); s != "" {
		t.Fatalf("lexer wrote %q", s)
	}
	if strings.Join(names, ",") != "fromA,fromB" {
		t.Errorf("identifiers = %v, want [fromA fromB]: IMPORTED was not defined for the second #import", names)
	}
}

// G3.6.1: when eatTo runs off the end of the input it must count the newlines
// it skipped, not the ones before the current position.
func TestReviewG3_6_1_EatToLineCountAtEOF(t *testing.T) {
	t.Skip(`CONFIRMED G3.6.1: eatTo at EOF counts newlines before x.i, line 9 instead of 7`)
	// An unterminated block comment on line 5 spanning to line 7.
	src := "\n\n\n\n/* never\nclosed\n"
	_, x := g3Lex(t, src)
	// Before: 4 newlines precede the comment, 2 are inside it.
	if x.line != 7 {
		t.Errorf("after an unterminated /* at line 5 with 2 newlines inside, x.line = %d, want 7", x.line)
	}
}

// G3.6.2: in newline mode ($const (...)) a // comment ending the file without
// a newline must not have its last byte re-lexed as code.
func TestReviewG3_6_2_LineCommentAtEOFInNewlineMode(t *testing.T) {
	t.Skip(`CONFIRMED G3.6.2: // at EOF in $const ( re-lexes its last byte: line 3 unexpected IDENTIFIER`)
	_, errs, p := g3Compile(t, "eof.lsl", "$const (\n A = 1 // comment at EOF", nil)
	if p != nil {
		t.Fatalf("panic: %v", p)
	}
	all := strings.Join(errs, "\n")
	if strings.Contains(all, "IDENTIFIER") || strings.Contains(all, ":3:") {
		t.Errorf("the comment's last byte was re-lexed as a token (line 3 of a 2-line file):\n%s", all)
	}
	// A control: with a trailing newline the same text reports $end.
	_, errs2, _ := g3Compile(t, "eof.lsl", "$const (\n A = 1 // comment at EOF\n", nil)
	if !strings.Contains(strings.Join(errs2, "\n"), "unexpected $end") {
		t.Logf("control (with trailing newline) reported: %v", errs2)
	}
}

// G3.7: an unclosed %{ inside a #define expansion that reaches EOF of a
// shorter outer buffer must report an error, not panic slicing the wrong
// buffer.
func TestReviewG3_7_UnclosedFormatAcrossDefineNoPanic(t *testing.T) {
	t.Skip(`CONFIRMED G3.7: unclosed %{ in a -D define panics, slice bounds out of range [50:2]`)
	val := `%"` + strings.Repeat("a", 48) + `%{`
	_, errs, p := g3Compile(t, "fmt.lsl", "M\n", func(lp *LSLParse) {
		lp.Defines = []Define{{Name: "M", Value: val}}
	})
	if p != nil {
		t.Fatalf("compiler panicked: %v", p)
	}
	if !strings.Contains(strings.Join(errs, "\n"), "unclosed format string") {
		t.Errorf("want an unclosed-format-string error, got %v", errs)
	}
}

// G3.7 (related symptom, in-file #define): the message slices the OUTER
// buffer with an index from the define's buffer, so it quotes text that is
// not the format string at all.
func TestReviewG3_7_UnclosedFormatMessageQuotesTheLiteral(t *testing.T) {
	t.Skip(`CONFIRMED G3.7 (in-file #define): the message slices the outer buffer and quotes "\nM\n"`)
	src := "#define M %\"" + strings.Repeat("a", 70) + "%{\nM\n"
	_, errs, p := g3Compile(t, "fmt.lsl", src, nil)
	if p != nil {
		t.Fatalf("compiler panicked: %v", p)
	}
	all := strings.Join(errs, "\n")
	if strings.Contains(all, `\nM\n`) {
		t.Errorf("message quotes the outer buffer instead of the literal: %s", all)
	}
}

// G3.8: a backslash before a raw CR inside %"..." must be read as it is in
// "...": SL drops the backslash and keeps the CR.  The plain string and the
// formatted string must emit the same text.
func TestReviewG3_8_FormattedEscapedCR(t *testing.T) {
	t.Skip(`CONFIRMED G3.8: %"a\<CR>b" emits "a\\nb" where "a\<CR>b" keeps the CR`)
	plain := "default { state_entry() { llOwnerSay(\"a\\\rb\"); } }\n"
	formatted := "default { state_entry() { llOwnerSay(%\"a\\\rb\"); } }\n"
	pOut, pErrs, _ := g3Compile(t, "p.lsl", plain, nil)
	fOut, fErrs, _ := g3Compile(t, "f.lsl", formatted, nil)
	if len(pErrs) != 0 || len(fErrs) != 0 {
		t.Fatalf("errors: plain %v formatted %v", pErrs, fErrs)
	}
	if strings.Contains(fOut, `a\\nb`) {
		t.Errorf("formatted string emitted a backslash-n where the source had backslash-CR:\n%q", fOut)
	}
	if pOut != fOut {
		t.Errorf("plain and formatted spellings of one literal emit differently:\nplain     %q\nformatted %q", pOut, fOut)
	}
}

// G3.10: yyLex.optimize returns true on success, like its early !lex.fatal
// return, and false on failure.
func TestReviewG3_10_OptimizeReturnValue(t *testing.T) {
	t.Skip(`CONFIRMED G3.10 (latent): optimize() returns lex.fatal, i.e. false on success`)
	run := func(src string) (bool, bool) {
		p := New(nil)
		lex := newLexer(io.Discard, "o.lsl", []byte(src), p.Definitions)
		lex.applyConfig(p)
		if lex.parse() != 0 {
			t.Fatalf("parse failed: %v", lex.errors)
		}
		ok := lex.optimize()
		return ok, lex.fatal
	}
	ok, fatal := run("default { state_entry() { llOwnerSay(\"hi\"); } }\n")
	if fatal || !ok {
		t.Errorf("valid program: optimize() = %v, fatal = %v; want true, false", ok, fatal)
	}
	ok, fatal = run("default { state_entry() { undefinedFn(); } }\n")
	if !fatal || ok {
		t.Errorf("invalid program: optimize() = %v, fatal = %v; want false, true", ok, fatal)
	}
}

// G3.11: unget across a newline must restore the column the newline was read
// at, not leave it at 0.
func TestReviewG3_11_UngetRestoresColumnAcrossNewline(t *testing.T) {
	t.Skip(`CONFIRMED G3.11 (latent): unget/peek across a newline leaves col 0`)
	// A bare frame: newLexer stacks internal definition files on top of the
	// script, and get() would read those first.
	x := &yyLex{input: input{path: "u.lsl", data: []byte("ab\ncd"), line: 1}}
	x.get() // a
	x.get() // b
	line, col := x.line, x.col
	x.get() // \n
	x.unget()
	if x.line != line || x.col != col {
		t.Errorf("after get+unget of a newline: line %d col %d, want line %d col %d", x.line, x.col, line, col)
	}
	// peek() is get-then-unget and must be position-neutral too.
	x.peek()
	if x.line != line || x.col != col {
		t.Errorf("peek at a newline moved the position: line %d col %d, want line %d col %d", x.line, x.col, line, col)
	}
}

// G3.14.2: Script.VerifyOutput on a nil Script (what Parse returns for a
// failed compile) or a Script with no lexer must not panic.
func TestReviewG3_14_2_VerifyOutputNilGuard(t *testing.T) {
	t.Skip(`CONFIRMED G3.14.2: Script.VerifyOutput nil-derefs on a nil Script or a Script with no lexer`)
	try := func(name string, s *Script) {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s: VerifyOutput panicked: %v", name, r)
			}
		}()
		s.VerifyOutput("v.lsl", []byte("default { state_entry() { } }\n"))
	}
	try("nil script", nil)
	try("script without lexer", &Script{})
}

// G3.14.1: attribute adopts the originating compile's $event declarations even
// for --pp text; recheck deliberately does not, so that a $event the
// pretty-printer dropped is caught (E1039).  The attribution then cannot
// reproduce that failure and the user gets a spurious "internal error: source
// attribution failed" (E7043) note on top of it.  Reachable today: --pp drops
// every $event declaration (see the adoptLanguage comment), so ANY --pp of a
// script with $event shows it.  The assertion is only on the E7043 note; the
// E1039 itself is the known --pp $event limitation, not this finding.
func TestReviewG3_14_1_AttributePrettyPrintEvent(t *testing.T) {
	t.Skip(`CONFIRMED G3.14.1: --pp of any $event script adds a spurious E7043 attribution-failure note`)
	src := "$event newEvent(integer a);\ndefault {\n    newEvent(integer b) {\n        llOwnerSay((string)b);\n    }\n}\n"
	_, errs, p := g3Compile(t, "e.lsl", src, func(lp *LSLParse) {
		lp.Pragmas = []string{"pretty-print"}
	})
	if p != nil {
		t.Fatalf("panic: %v", p)
	}
	for _, e := range errs {
		if strings.Contains(e, "E7043") {
			t.Errorf("--pp of a $event script reports an attribution failure: %s\n(all: %v)", e, errs)
		}
	}
}
