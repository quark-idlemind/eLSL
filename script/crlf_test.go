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
	name: "string literal spanning two lines",
	src:  "default { state_entry() { llOwnerSay(\"one\ntwo\"); } }\n",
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

// TestCRInLiteralIsALineEnding records a RULING, not a discovery.  A carriage
// return inside a string literal is treated as a line ending -- the same as a
// bare newline -- and does NOT survive as a 0x0D byte.
//
// That is what the compiler did before this change (get() folded every CR it
// read into '\n', wherever it found it), and it is what it does now
// (NormalizeLineEndings folds them before the lexer starts), so the fix moved
// no bytes here.  It is asserted rather than left implicit because two things
// depend on it: stringLiteralSafe refuses to fold a value containing a CR
// precisely because no literal spelling of one round-trips, and noteControlByte
// exempts CR from the raw-control-byte lint on the grounds that it never
// reaches a literal.  Whether Second Life keeps the byte instead has not been
// measured -- it could not be, from a CRLF file, until C54 was fixed.
func TestCRInLiteralIsALineEnding(t *testing.T) {
	// A raw CR, a raw CRLF and a raw LF inside the literal must all emit the
	// same literal.  \n is what an LSL literal spells a newline as.
	want := `llOwnerSay("a\nb")`
	for _, c := range []struct{ name, src string }{
		{"LF", "default { state_entry() { llOwnerSay(\"a\nb\"); } }"},
		{"CR", "default { state_entry() { llOwnerSay(\"a\rb\"); } }"},
		{"CRLF", "default { state_entry() { llOwnerSay(\"a\r\nb\"); } }"},
	} {
		text, diag := crlfCompile(t, "lit.lsl", c.src)
		if len(diag) != 0 {
			t.Errorf("%s: %q", c.name, diag)
			continue
		}
		if !strings.Contains(text, want) {
			t.Errorf("%s emitted %q, want it to contain %s", c.name, text, want)
		}
		if strings.ContainsRune(text, '\r') {
			t.Errorf("%s emitted a raw CR: %q", c.name, text)
		}
	}
}

// TestNoRawCRReachesTheOutput is the blunt version of the equivalence test: a
// CR anywhere in the source, in any construct, must not appear in the emitted
// file.  Before the fix a //@ comment carried one through -- 108 corpus files
// emitted output containing a stray 0x0D and still exited zero.
func TestNoRawCRReachesTheOutput(t *testing.T) {
	for _, c := range crlfSources {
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
