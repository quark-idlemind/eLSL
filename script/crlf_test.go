package script_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// The line-ending tests drive script.Parse -- the same call cmd/elslc makes --
// rather than the lexer helper, because the defect they cover (C54) was not in
// what the lexer RETURNED.  get() folded CRLF correctly; the routines that
// slice the source buffer between two cursor positions, and the callers of
// peek() that assume it does not move the cursor, were the ones that saw the
// stray CR.  A test that only asked the lexer for a token stream would have
// passed throughout.
//
// The fixture is a fixed two-builtin definitions set so these say what they mean
// whatever upstream ships this week; same reasoning as lex-warn_test.go.
func crlfDefs() *definitions.Definitions {
	return &definitions.Definitions{
		Functions: map[string]definitions.Function{
			"llOwnerSay": {Return: "void", Arguments: []map[string]definitions.Type{
				{"msg": {Type: "string"}},
			}},
			"llStringLength": {Return: "integer", Arguments: []map[string]definitions.Type{
				{"src": {Type: "string"}},
			}},
			"llGetSubString": {Return: "string", Arguments: []map[string]definitions.Type{
				{"src": {Type: "string"}},
				{"start": {Type: "integer"}},
				{"end": {Type: "integer"}},
			}},
		},
		Events: map[string]definitions.Event{"state_entry": {}},
	}
}

// crlfCompile parses src and returns the emitted text plus every diagnostic, so
// a caller can compare two spellings of one program in full rather than just
// asking whether both compiled.
func crlfCompile(t *testing.T, path, src string) (string, []string) {
	t.Helper()
	p := script.New(nil)
	p.Definitions = crlfDefs()
	var out bytes.Buffer
	r := p.Parse(&out, path, []byte(src))
	var diag []string
	for _, e := range r.Errors {
		diag = append(diag, "error: "+e.String())
	}
	for _, w := range r.Warnings {
		diag = append(diag, "warning: "+w)
	}
	var text string
	if r.Script != nil {
		text = string(r.Script.Bytes())
	}
	return text, diag
}

// toCRLF and toCR rewrite a source's line endings.  The LF form is written in
// the test and converted here, so the two spellings cannot drift apart the way
// they would if both were typed out.
func toCRLF(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
func toCR(s string) string   { return strings.ReplaceAll(s, "\n", "\r") }

// crlfSources are programs whose LF form compiles cleanly.  Each one puts a
// different construct immediately before a line ending, with no space to hide
// behind: the C54 report notes that `default \r\n` -- one space added -- already
// worked, so anything that ends a line with a space proves nothing.
var crlfSources = []struct {
	name string
	src  string
	// inLiteral marks a source with a line ending INSIDE a string literal.
	// Converting one of those to CRLF or CR does not just respell the file's
	// line endings, it changes a string's contents: SL keeps a raw CR in a
	// literal and counts a CRLF there as two characters (C56).  Such a case is
	// still compiled in all three forms here -- it must not fail -- but the
	// byte-for-byte equality the other cases assert is not true of it, and
	// TestCRInLiteralIsKept owns what its bytes must be instead.
	inLiteral bool
}{{
	// The C54 repro itself: a KEYWORD flush against the line ending.  The
	// keyword table is consulted with the identifier text, so `default\r` was
	// an unknown identifier and the parser went looking for a parameter list.
	name: "keyword before the line ending",
	src:  "default\n{\nstate_entry()\n{\nllOwnerSay(\"hi\");\n}\n}\n",
}, {
	name: "identifier and integer before the line ending",
	src: "integer counter =\n7\n;\n" +
		"default { state_entry() { llOwnerSay((string)counter); } }\n",
}, {
	// The float scanner ends its scan with unget() too, which is the same
	// shape as the identifier scanner and was equally untested.
	name: "float before the line ending",
	src: "float f =\n1.5\n;\n" +
		"default { state_entry() { llOwnerSay((string)f); } }\n",
}, {
	// eatTo("\n") slices the buffer for a //@ magic comment, which is emitted
	// verbatim -- a CR that survives here reaches the output file.
	name: "magic comment",
	src:  "//@ lib: crlf\ndefault { state_entry() { llOwnerSay(\"x\"); } }\n",
}, {
	name: "plain comment before the line ending",
	src:  "// a note\ndefault { state_entry() { llOwnerSay(\"x\"); } }\n",
}, {
	// cppLine slices the buffer as well, and its \<newline> continuation
	// looked for a backslash immediately followed by '\n'.
	name: "define with a continuation line",
	src: "#define GREET \\\n\"hello\"\n" +
		"default { state_entry() { llOwnerSay(GREET); } }\n",
}, {
	name: "conditional compilation",
	src: "#define ON 1\n#ifdef ON\ninteger on = 1;\n#else\ninteger on = 0;\n#endif\n" +
		"default { state_entry() { llOwnerSay((string)on); } }\n",
}, {
	name:      "string literal spanning two lines",
	src:       "default { state_entry() { llOwnerSay(\"one\ntwo\"); } }\n",
	inLiteral: true,
}, {
	name: "no trailing line ending at end of file",
	src:  "default { state_entry() { llOwnerSay(\"x\"); } }",
}}

// TestLineEndingsCompileIdentically is the acceptance test for C54: the same
// program written with LF, CRLF and lone-CR line endings must compile to the
// same bytes and produce the same diagnostics.  It is stated as an equivalence
// rather than as "CRLF compiles" because the failure that shipped was not a
// refusal to compile -- 108 corpus files compiled under both spellings and
// emitted DIFFERENT text, the CR having survived into a comment in the output.
//
// The equivalence is about LINE ENDINGS, and a line ending inside a string
// literal is not one -- see inLiteral above.
func TestLineEndingsCompileIdentically(t *testing.T) {
	for _, c := range crlfSources {
		t.Run(c.name, func(t *testing.T) {
			wantText, wantDiag := crlfCompile(t, "crlf.lsl", c.src)
			if len(wantDiag) != 0 {
				t.Fatalf("the LF form must compile cleanly, got %q", wantDiag)
			}
			if wantText == "" {
				t.Fatalf("the LF form emitted nothing")
			}
			for _, form := range []struct {
				name string
				src  string
			}{
				{"CRLF", toCRLF(c.src)},
				{"CR", toCR(c.src)},
			} {
				gotText, gotDiag := crlfCompile(t, "crlf.lsl", form.src)
				if c.inLiteral {
					// The CR is data now, so the text differs on purpose and
					// the control-byte warning is expected.  What must still
					// hold is that it compiles at all.
					for _, d := range gotDiag {
						if !strings.HasPrefix(d, "warning: W9205") {
							t.Errorf("%s form: %q", form.name, d)
						}
					}
					if gotText == "" {
						t.Errorf("%s form emitted nothing", form.name)
					}
					continue
				}
				if len(gotDiag) != 0 {
					t.Errorf("%s form: %q\nthe same program with LF endings compiles cleanly", form.name, gotDiag)
					continue
				}
				if gotText != wantText {
					t.Errorf("%s form emitted different code\n got: %q\nwant: %q", form.name, gotText, wantText)
				}
			}
		})
	}
}

// TestCRLFKeywordIsNotAnIdentifier pins the exact symptom C54 was reported
// under, because the equivalence test above would also pass if BOTH forms broke
// in the same way.  The message is asserted on too: an author who sees
// "expecting '('" on line 2 of a Windows-saved file has been told nothing about
// line endings and will read line 2 forever.
func TestCRLFKeywordIsNotAnIdentifier(t *testing.T) {
	src := "default\r\n{\r\nstate_entry()\r\n{\r\nllOwnerSay(\"hi\");\r\n}\r\n}\r\n"
	text, diag := crlfCompile(t, "crlf.lsl", src)
	for _, d := range diag {
		if strings.Contains(d, "expecting '('") {
			t.Errorf("a CRLF file failed with %q -- `default` was lexed as `default\\r`", d)
		}
	}
	if len(diag) != 0 {
		t.Fatalf("a CRLF file must compile, got %q", diag)
	}
	if !strings.Contains(text, "default") || !strings.Contains(text, "state_entry") {
		t.Errorf("emitted %q, want a default state with a state_entry", text)
	}
}

// TestLineEndingsReportTheSameLine covers the half of the defect a CRLF file
// hid.  A lone-CR file DID compile before the fix, but every diagnostic in it
// named the wrong line: peek() over a CR left x.line incremented, because
// unget's undo tested the byte it stepped back onto for '\n' and a CR is not
// one, so the next get() counted the same line ending twice.
func TestLineEndingsReportTheSameLine(t *testing.T) {
	// bogus() is undefined and sits on line 5 in all three spellings.
	src := "default\n{\n    state_entry()\n    {\n        bogus();\n    }\n}\n"
	for _, form := range []struct {
		name string
		src  string
	}{
		{"LF", src},
		{"CRLF", toCRLF(src)},
		{"CR", toCR(src)},
	} {
		_, diag := crlfCompile(t, "e.lsl", form.src)
		if len(diag) == 0 {
			t.Errorf("%s form: bogus() is undefined, expected a diagnostic", form.name)
			continue
		}
		if !strings.Contains(diag[0], "e.lsl:5:") {
			t.Errorf("%s form reported %q, want line 5", form.name, diag[0])
		}
	}
}

// TestCRLFIncludeIsNormalized checks the second place a source buffer enters the
// lexer.  A header pulled in by #include arrives raw from os.ReadFile, so a
// project whose main file was converted to LF but whose headers were not -- or
// the other way round -- would still have failed if only the top-level buffer
// were normalized.
func TestCRLFIncludeIsNormalized(t *testing.T) {
	body := "integer included = 3;\n"
	main := "#include \"lib.h\"\ndefault { state_entry() { llOwnerSay((string)included); } }\n"

	compile := func(header, top string) (string, []string) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "lib.h"), []byte(header), 0644); err != nil {
			t.Fatal(err)
		}
		return crlfCompile(t, filepath.Join(dir, "main.lsl"), top)
	}

	wantText, wantDiag := compile(body, main)
	if len(wantDiag) != 0 {
		t.Fatalf("the LF form must compile cleanly, got %q", wantDiag)
	}
	for _, c := range []struct {
		name           string
		header, top    string
		wantSameOutput bool
	}{
		{"CRLF header, LF main", toCRLF(body), main, true},
		{"LF header, CRLF main", body, toCRLF(main), true},
		{"CRLF header, CRLF main", toCRLF(body), toCRLF(main), true},
	} {
		gotText, gotDiag := compile(c.header, c.top)
		if len(gotDiag) != 0 {
			t.Errorf("%s: %q", c.name, gotDiag)
			continue
		}
		if gotText != wantText {
			t.Errorf("%s emitted different code\n got: %q\nwant: %q", c.name, gotText, wantText)
		}
	}
}

// TestCRInLiteralIsKept is the acceptance test for C56, and it OVERTURNS a
// ruling this file used to record.  Until it was measured, a carriage return
// inside a string literal was treated as a line ending and folded to '\n' --
// the ruling was written down here as "TestCRInLiteralIsALineEnding", with a
// note that whether Second Life agreed was unmeasured.  It does not agree.
//
// Measured in world 2026-08-09 by posting the raw source through slprobe (no
// elslc, no viewer, no printer in the path), with a raw tab in a sibling
// literal as the positive control:
//
//	"a<0x0D>b"        -> a%0Db, length 3, base64 YQ1i     CR kept, byte for byte
//	"p<0x0D><0x0A>q"  -> p%0D%0Aq, length 4               BOTH bytes kept
//	"x<0x09>y"        -> x%20%20%20%20y, length 6         tab IS four spaces
//
// and the stored asset holds 22 61 0d 62 22, so the round trip is real rather
// than an artifact of how it was uploaded.  Folding the CR was therefore a
// silent miscompile: elslc emitted "a\nb", a different byte, and "p\nq", a
// different byte AND a shorter string.
//
// The emitted spelling of a kept CR is the RAW BYTE.  LSL has no escape for it
// -- \r decodes to the letter 'r' -- so the raw byte is the only spelling that
// survives, which is why encodeLSLString no longer writes \r and why
// noteControlByte now warns about a CR like any other invisible byte.
func TestCRInLiteralIsKept(t *testing.T) {
	for _, c := range []struct {
		name string
		src  string
		want string // the literal as it must be emitted, byte for byte
	}{{
		// A lone CR is a character, not a line ending, and stays raw.
		name: "lone CR",
		src:  "default { state_entry() { llOwnerSay(\"a\rb\"); } }",
		want: "llOwnerSay(\"a\rb\")",
	}, {
		// A CRLF inside a literal is TWO characters.  The CR is raw and the
		// LF keeps the escape an LSL literal spells a newline with.
		name: "CRLF",
		src:  "default { state_entry() { llOwnerSay(\"p\r\nq\"); } }",
		want: "llOwnerSay(\"p\r\\nq\")",
	}, {
		// The LF case is unchanged, and is here so that a fix which simply
		// stopped folding everything would not pass.
		name: "LF",
		src:  "default { state_entry() { llOwnerSay(\"a\nb\"); } }",
		want: "llOwnerSay(\"a\\nb\")",
	}, {
		// SL drops a backslash before a control byte and keeps the byte
		// (W9206's whole subject), so this is the same three characters as
		// the lone-CR case and must be emitted with the backslash intact --
		// dropping it here would change nothing, but respelling the CR
		// would.
		name: "backslash before the CR",
		src:  "default { state_entry() { llOwnerSay(\"a\\\rb\"); } }",
		want: "llOwnerSay(\"a\\\rb\")",
	}, {
		// eLSL's formatted string is a third literal scanner, and it stores
		// the value rather than the escaped source form.  It has to keep the
		// byte too, or the same literal would mean two things depending on
		// which quote introduced it.
		name: "formatted string",
		src:  "default { state_entry() { llOwnerSay(%\"a\rb\"); } }",
		want: "llOwnerSay(\"a\rb\")",
	}} {
		t.Run(c.name, func(t *testing.T) {
			text, diag := crlfCompile(t, "lit.lsl", c.src)
			for _, d := range diag {
				if !strings.HasPrefix(d, "warning: W920") {
					t.Errorf("%q", d)
				}
			}
			if !strings.Contains(text, c.want) {
				t.Errorf("emitted %q, want it to contain %q", text, c.want)
			}
			// And the emitted text must mean the same thing to elslc as the
			// source did: a second compile has to reproduce it exactly.  This
			// is the property that makes a raw byte an acceptable spelling.
			again, diag2 := crlfCompile(t, "lit.lsl", text)
			for _, d := range diag2 {
				if !strings.HasPrefix(d, "warning: W920") {
					t.Errorf("re-compile: %q", d)
				}
			}
			if again != text {
				t.Errorf("re-compiling the output changed it\n got: %q\nwant: %q", again, text)
			}
		})
	}
}

// TestAFixtureCanPinACRInALiteral is the C56 half of the T30 fix, and it is here
// rather than in comments_test.go because what it really asserts is a fact about
// the LANGUAGE that made the harness's line-ending rule choosable.
//
// The decoder consumes a CR that ENDS a line -- it is half of a terminator --
// and keeps one anywhere else, because a section whose content were normalized
// could never pin what SL does with a CR in a string literal.  The worry that
// consuming the trailing one forecloses the CRLF-in-a-literal case is answered
// by TestCRInLiteralIsKept above: elslc EMITS such a literal as a raw CR
// followed by the `\n` escape, on one line.  So the two-character CRLF string is
// writable in a test_cases fixture after all, and a fixture is not confined to
// the lone-CR case.
func TestAFixtureCanPinACRInALiteral(t *testing.T) {
	// "p<CR>\nq" -- the CR is a raw byte in the middle of the line, the LF is
	// the escape.  Four characters, exactly as a physical CRLF inside the
	// literal would be.
	fixture := "NAME:\ta CRLF in a literal is two characters\n" +
		"INPUT:\n" +
		"\tdefault { state_entry() { llOwnerSay((string)llStringLength(\"p\r\\nq\")); } }\n" +
		"RESULT:\n" +
		"\t4\n"
	for _, form := range []struct{ name, data string }{
		{"LF", fixture},
		{"CRLF", strings.ReplaceAll(fixture, "\n", "\r\n")},
	} {
		cases, err := script.DecodeTest([]byte(form.data))
		if err != nil {
			t.Errorf("%s: %v", form.name, err)
			continue
		}
		if len(cases) != 1 {
			t.Errorf("%s: decoded %d cases, want 1", form.name, len(cases))
			continue
		}
		if !strings.Contains(cases[0].Input, "\"p\r\\nq\"") {
			t.Errorf("%s: the raw CR did not survive decoding: %q", form.name, cases[0].Input)
			continue
		}
		// And the compiler agrees it is four characters: the fold is the same
		// one TestCRInLiteralCountsAsOneCharacter checks, reached this time
		// through a fixture rather than a Go string.
		text, _ := crlfCompile(t, "fixture.lsl", cases[0].Input)
		if !strings.Contains(text, `llOwnerSay("4")`) {
			t.Errorf("%s: emitted %q, want it to fold llStringLength to 4", form.name, text)
		}
	}
}

// TestCRInLiteralCountsAsOneCharacter pins the VALUE, not the spelling: the
// compiler's own constant folder must count a kept CR the way SL's runtime
// does.  A fix that emitted the right bytes but decoded them to something else
// internally would pass the test above and fold llStringLength wrong.
func TestCRInLiteralCountsAsOneCharacter(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"lone CR", "\"a\rb\"", `llOwnerSay("3")`},
		{"CRLF", "\"p\r\nq\"", `llOwnerSay("4")`},
		{"backslash before the CR", "\"a\\\rb\"", `llOwnerSay("3")`},
		{"a raw tab is four spaces", "\"x\ty\"", `llOwnerSay("6")`},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := "default { state_entry() { llOwnerSay((string)llStringLength(" + c.src + ")); } }"
			text, _ := crlfCompile(t, "len.lsl", src)
			if !strings.Contains(text, c.want) {
				t.Errorf("emitted %q, want it to contain %q", text, c.want)
			}
		})
	}
}

// TestCRInLiteralFoldsThroughEncodeLSLString covers the one place a CR-bearing
// VALUE turns back into a literal.  The llGetSubString constant fold is the
// single encodeLSLString call site with no stringLiteralSafe guard in front of
// it (see test-getsubstring-literal-safety), and until C56 it was unreachable
// with a real CR because no literal could hold one.  It is reachable now, so
// encodeLSLString has to spell the CR the way the lexer reads it: raw.  Writing
// the \r escape it used to write would decode to the letter 'r' -- a fold that
// changes the string, which is the tab/CR miscompile class all over again.
func TestCRInLiteralFoldsThroughEncodeLSLString(t *testing.T) {
	src := "default { state_entry() { llOwnerSay(llGetSubString(\"a\rb!\", 0, 2)); } }"
	want := "llOwnerSay(\"a\rb\")"
	text, _ := crlfCompile(t, "sub.lsl", src)
	if !strings.Contains(text, want) {
		t.Errorf("emitted %q, want it to contain %q", text, want)
	}
	if strings.Contains(text, `\r`) {
		t.Errorf("emitted the \\r escape, which LSL decodes to the letter r: %q", text)
	}
}

// TestCRInLiteralWarns checks the lint half of C56.  A CR reaching a literal is
// new, and it is exactly the shape the raw-control-byte warning exists for: an
// author who opened a Windows-edited file has a 0x0D in a string, cannot see
// it, and now gets different bytes out of SL than out of a LF-edited copy.
// noteControlByte used to exempt CR because it could not reach there.
func TestCRInLiteralWarns(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"raw CR", "default { state_entry() { llOwnerSay(\"a\rb\"); } }",
			"warning: W9205: lit.lsl:1: string literal holds a raw 0x0D (CR) byte"},
		{"backslash before the CR", "default { state_entry() { llOwnerSay(\"a\\\rb\"); } }",
			"warning: W9206: lit.lsl:1: string literal holds a backslash before a raw 0x0D (CR) byte"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, diag := crlfCompile(t, "lit.lsl", c.src)
			for _, d := range diag {
				if strings.HasPrefix(d, c.want) {
					return
				}
			}
			t.Errorf("no warning about the CR; diagnostics: %q, want one starting %q", diag, c.want)
		})
	}
}

// crPos is the position convention TestCRInLiteralDoesNotMoveTheColumn is
// written against, COMPUTED from the source bytes rather than typed in, so a
// case cannot be "fixed" by editing its expectation.  A line ends at an LF; a
// CR that is half of a CRLF belongs to that terminator and counts for nothing;
// a lone CR -- which every case here puts INSIDE a literal, where C56 says it
// is a character and not a line ending -- is worth one column.  The column is a
// 0-based byte offset into the line, so a tab is worth one too (U19).
func crPos(t *testing.T, src, mark string) (int, int) {
	t.Helper()
	off := strings.Index(src, mark)
	if off < 0 {
		t.Fatalf("the marker %q is not in the source", mark)
	}
	line, col := 1, 0
	for i := 0; i < off; i++ {
		switch {
		case src[i] == '\n':
			line, col = line+1, 0
		case src[i] == '\r' && i+1 < len(src) && src[i+1] == '\n':
			// Half of a CRLF; the LF it precedes does the counting.
		default:
			col++
		}
	}
	return line, col
}

// TestCRInLiteralDoesNotMoveTheColumn pins the POSITION half of C56.  Keeping a
// raw CR means undoing the line the fold's '\n' made get() count, and the undo
// has to put back a column as well -- the CR occupies one.  It did not: it
// recomputed the column from the buffer with findCol, a search that counted the
// newline it found, so every diagnostic after a CR-bearing literal on the same
// line came out one column too far right, on every line of a file but the first
// (U21).  findCol was the last of its two callers and is gone with it.
//
// Recomputing from the buffer at all was the deeper error, because the fold
// left a '\n' behind for every kept CR: a second CR in the same literal measured
// its column from the first, and a line with two such literals landed fourteen
// columns short.  The column is now the one the CR itself was read from, kept by
// _get, which needs no search and cannot be confused by a fold.
//
// The error text is identical in every case, so each case does its work through
// the reported LINE and COLUMN alone.
func TestCRInLiteralDoesNotMoveTheColumn(t *testing.T) {
	const mark = `integer x = "a";` // E2004, and the token under test
	const tail = "\ndefault { state_entry() { } }\n"
	for _, c := range []struct{ name, src string }{
		// The boundary: on line 1 there is no preceding newline for the old
		// search to over-count, so it happened to be right and the old code
		// passed this one.  A fix that merely
		// dropped the plus one would break this one and nothing else -- the
		// mirror image of the U19 trap.
		{"a CR-bearing literal on line 1", "string s = \"a\rb\"; " + mark},
		// The control: the same line with an ordinary character in place of
		// the CR must report the same column.
		{"a space where the CR was", "integer g;\nstring s = \"a b\"; " + mark},
		{"a CR in the middle of a literal", "integer g;\nstring s = \"a\rb\"; " + mark},
		{"a CR at the start of a literal", "integer g;\nstring s = \"\rab\"; " + mark},
		{"a CR at the end of a literal", "integer g;\nstring s = \"ab\r\"; " + mark},
		// Two shapes that the buffer search got wrong by more than one.
		{"three CRs in one literal", "integer g;\nstring s = \"a\rb\rc\rd\"; " + mark},
		{"two literals each holding a CR",
			"integer g;\nstring s = \"a\rb\"; string t = \"c\rd\"; " + mark},
		// A tab is one column on both sides of the literal, as in U19.
		{"a tab before a CR-bearing literal", "integer g;\n\tstring s = \"a\rb\";\t" + mark},
		// The other two scanners that keep a CR: getChar, which calls
		// uncountLoneCR directly because a character constant gets no W9205,
		// and the backquote format string.
		{"a CR in a character constant", "integer g;\ninteger c = '\r'; " + mark},
		{"a CR in a format string", "integer g;\nstring s = `a\rb`; " + mark},
		// A CRLF really does span two lines, so it is left counted and the
		// marker is on the NEXT line at column 4.
		{"a CRLF in a literal", "integer g;\nstring s = \"a\r\nb\"; " + mark},
		// The line number is the other half of the bookkeeping: a kept CR must
		// not shift what comes after it on later lines either.
		{"a later line after a CR-bearing literal",
			"integer g;\nstring s = \"a\rb\";\ninteger r;\n    " + mark},
	} {
		t.Run(c.name, func(t *testing.T) {
			line, col := crPos(t, c.src, mark)
			want := fmt.Sprintf("pos.lsl:%d:%d ", line, col)
			_, diag := crlfCompile(t, "pos.lsl", c.src+tail)
			for _, d := range diag {
				if strings.Contains(d, "E2004") {
					if !strings.Contains(d, want) {
						t.Errorf("reported %q, want position %q", d, want)
					}
					return
				}
			}
			t.Errorf("no E2004 for %q; diagnostics: %q", mark, diag)
		})
	}
}

// TestNoRawCRReachesTheOutput is the blunt version of the equivalence test: a
// CR anywhere in the source OUTSIDE a string literal, in any construct, must
// not appear in the emitted file.  Before C54 a //@ comment carried one through
// -- 108 corpus files emitted output containing a stray 0x0D and still exited
// zero.  Inside a literal the answer is the opposite one, and deliberate: see
// TestCRInLiteralIsKept.
func TestNoRawCRReachesTheOutput(t *testing.T) {
	for _, c := range crlfSources {
		if c.inLiteral {
			continue
		}
		for _, form := range []struct{ name, src string }{
			{"CRLF", toCRLF(c.src)},
			{"CR", toCR(c.src)},
		} {
			text, _ := crlfCompile(t, "crlf.lsl", form.src)
			if i := strings.IndexByte(text, '\r'); i >= 0 {
				t.Errorf("%s/%s: emitted a raw CR at byte %d: %s",
					c.name, form.name, i, fmt.Sprintf("%q", text))
			}
		}
	}
}

// TestLineEndingInLiteralIsAPrettyPrintSpelling is the boundary of the
// source-spelling feature (sourcetext.go), and it lives here because it is a
// C56 question: a CRLF inside a literal is two characters SL stores, so the
// reading of "--pp prints what the author wrote" that keeps both bytes raw is
// the correct one.
//
// IT OVERTURNS WHAT THIS TEST USED TO SAY, and the reason it used to say the
// opposite is worth keeping.  The emitter indents a nested body by rendering it
// and then prefixing every line of the rendered TEXT, and that prefixing used
// to be pborman/indent, which splits on '\n' and nothing else.  It was blind to
// string literals, so a raw newline emitted inside one came back with the
// block's indentation inserted after it -- `"p<LF>q"` in a state_entry printed
// as `"p<LF>        q"`, an eight-character change to the string's VALUE.
// #pragma verify-output cannot catch that: the result is valid LSL that
// re-parses cleanly, just a different program, so --pp forcing verify-output on
// bought nothing.  The lexer therefore refused any spelling holding a raw LF --
// a guard in setSourceTextTo, one line, a long way from the emitter it
// protected.  C85 fixed the emitter instead (layout.indentCode scans for
// literals and skips their interiors), the guard came out with the defect, and
// a raw newline now round-trips exactly as a raw tab already did.
//
// Every case here is at nesting depth three -- state, event, if -- so the
// literal passes through indented three times.  At depth zero nothing would be
// prefixed and the test would prove nothing.
//
// The spelling is only half of it.  The second half re-compiles the emitted
// text in ordinary mode and compares it with an ordinary compile of the source:
// that is the VALUE, in the canonical escaped form, and it is what says the
// preserved bytes still mean what the author wrote rather than merely looking
// like them.
func TestLineEndingInLiteralIsAPrettyPrintSpelling(t *testing.T) {
	// body wraps a statement in state -> event -> if, so anything it emits has
	// been through layout.indented three times.
	body := func(stmt string) string {
		return "default {\n state_entry() {\n  if (1) {\n   " + stmt + "\n  }\n }\n}\n"
	}
	for _, c := range []struct{ name, src, want string }{{
		// A CRLF is two characters and both are the author's; the escaped
		// form "p<CR>\nq" that non-pp modes emit means the same thing but is
		// not what was written.
		name: "CRLF",
		src:  "llOwnerSay(\"p\r\nq\");",
		want: "llOwnerSay(\"p\r\nq\");",
	}, {
		// The defect's own repro.  The eight spaces are what must NOT appear.
		name: "LF",
		src:  "llOwnerSay(\"p\nq\");",
		want: "llOwnerSay(\"p\nq\");",
	}, {
		// A backslash-newline continuation carries a real LF too, and keeping
		// the spelling is the only thing that has ever printed it correctly.
		// `"p\<LF>q"` is a PRE-EXISTING round-trip defect, older than this
		// feature and not fixed by it in general: every non-pp mode prints it
		// as `"p\\nq"`, and `\\n` re-lexes to a backslash and the letter n
		// rather than to the newline the source held.  --pp is now the one
		// mode that gets it right, because it does not respell it at all.
		// The value check below is what says so -- it compares the emitted
		// text's value against the SOURCE's, not against the non-pp form,
		// and it is the one row where those two differ.
		name: "backslash continuation",
		src:  "llOwnerSay(\"p\\\nq\");",
		want: "llOwnerSay(\"p\\\nq\");",
	}, {
		// Unchanged by C85: a lone CR was already kept, because the indenter
		// never reacted to it.  The hex spelling beside it shows the rest of
		// the token stream is unaffected.
		name: "lone CR",
		src:  "llOwnerSay(\"p\rq\" + (string)0x10);",
		want: "llOwnerSay(\"p\rq\" + (string)0x10);",
	}, {
		name: "raw tab",
		src:  "llOwnerSay(\"p\tq\");",
		want: "llOwnerSay(\"p\tq\");",
	}, {
		// The backquote literal is the other scanner (getStringLit), and it
		// has no escapes at all, so indentCode has to treat its interior by a
		// different rule than a quoted literal's.
		name: "backquoted literal",
		src:  "llOwnerSay(`p\nq`);",
		want: "llOwnerSay(`p\nq`);",
	}} {
		t.Run(c.name, func(t *testing.T) {
			const pragmas = "#pragma enhanced\n"
			src := body(c.src)

			p := script.New(nil)
			p.Definitions = crlfDefs()
			var out bytes.Buffer
			r := p.Parse(&out, "pp.lsl", []byte("#pragma pretty-print\n"+pragmas+src))
			if r.Fatal || r.Script == nil {
				t.Fatalf("compile failed: %v %s", r.Errors, out.String())
			}
			text := string(r.Script.Bytes())
			if !strings.Contains(text, c.want) {
				t.Errorf("emitted %q, want it to contain %q", text, c.want)
			}

			// The value.  An ordinary compile normalizes a literal to the
			// escaped form, so if re-compiling the pretty-printed text lands
			// on the same bytes as compiling the source did, the two literals
			// hold the same characters.
			want, wantDiag := crlfCompile(t, "v.lsl", pragmas+src)
			for _, d := range wantDiag {
				if !strings.HasPrefix(d, "warning: W920") {
					t.Fatalf("the source must compile cleanly, got %q", d)
				}
			}
			got, gotDiag := crlfCompile(t, "v.lsl", pragmas+text)
			for _, d := range gotDiag {
				if !strings.HasPrefix(d, "warning: W920") {
					t.Fatalf("the pretty-printed text must compile cleanly, got %q", d)
				}
			}
			if got != want {
				t.Errorf("the pretty-printed text does not mean what the source did\n got: %q\nwant: %q", got, want)
			}
		})
	}
}
