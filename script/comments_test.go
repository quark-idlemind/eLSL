package script

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/internal/sigcomment"
)

func TestDecodeTest(t *testing.T) {
	// Non-test files should return nil, nil without any error output.
	nonTests := []string{
		`default {
	state_entry() { }
}`,
		`foo() { }`,
		`// just a comment`,
		`$noSideEffect(llAbs);`,
		`

foo() { }`,
	}
	for _, s := range nonTests {
		tests, err := DecodeTest([]byte(s))
		if err != nil {
			t.Errorf("non-test file returned error: %v\ninput: %q", err, s)
		}
		if len(tests) != 0 {
			t.Errorf("non-test file returned %d tests, want 0\ninput: %q", len(tests), s)
		}
	}

	// Test files should be recognised and parsed.
	testFiles := []struct {
		input  string
		nTests int
	}{
		{`NAME:
	my-test
INPUT:
	foo
OUTPUT:
	bar`, 1},
		{`INPUT:
	foo
OUTPUT:
	bar`, 1},
		{`INPUT: foo()
OUTPUT:
	bar`, 1},
		{`

NAME:
	my-test
INPUT:
	foo`, 1},
	}
	for _, tt := range testFiles {
		tests, err := DecodeTest([]byte(tt.input))
		if err != nil {
			t.Errorf("test file returned error: %v\ninput: %q", err, tt.input)
		}
		if len(tests) != tt.nTests {
			t.Errorf("test file returned %d tests, want %d\ninput: %q", len(tests), tt.nTests, tt.input)
		}
	}
}

// TestSkipNamesItsCase pins the guard that makes a SKIP: line safe to merge.
//
// A bare `SKIP:' is identical in every case, so anything reasoning about lines
// rather than cases can drop one or attach one to the wrong case and leave a
// file that still parses.  Both have happened: a three-way merge silently
// disarmed two live cases, and a conflict resolution left an orphan SKIP: that
// armed a third.  Naming the case makes the line unique -- nothing to collapse
// -- and makes a misplaced one detectable, which is what this asserts.
func TestSkipNamesItsCase(t *testing.T) {
	for _, tt := range []struct {
		what    string
		input   string
		wantErr bool
		skipped bool
	}{
		{"named SKIP matching its case", "NAME:\tone\nINPUT:\n\tfoo\nSKIP:\tone\n", false, true},
		{"bare SKIP still works", "NAME:\tone\nINPUT:\n\tfoo\nSKIP:\n", false, true},
		{"SKIP naming another case", "NAME:\tone\nINPUT:\n\tfoo\nSKIP:\ttwo\n", true, true},
		{"named SKIP in a case with no NAME", "INPUT:\n\tfoo\nSKIP:\tone\n", true, true},
	} {
		tests, err := DecodeTest([]byte(tt.input))
		switch {
		case tt.wantErr && err == nil:
			t.Errorf("%s: decoded without error; a SKIP: that names the wrong case "+
				"must be refused, or it is no better than a bare one", tt.what)
		case !tt.wantErr && err != nil:
			t.Errorf("%s: %v", tt.what, err)
		}
		// The case is skipped either way: the guard is about noticing a
		// misplaced marker, not about arming a test as a side effect of one.
		if len(tests) != 1 {
			t.Fatalf("%s: decoded %d cases, want 1", tt.what, len(tests))
		}
		if tests[0].Skip != tt.skipped {
			t.Errorf("%s: Skip = %v, want %v", tt.what, tests[0].Skip, tt.skipped)
		}
	}
}

// crlfFixture is a fixture using every section a case can carry, written with LF
// and respelled CRLF by the tests below.  It is one string so the two spellings
// cannot drift apart, which is the same reason crlf_test.go converts rather than
// typing both forms out.
const crlfFixture = "NAME:\tfirst\n" +
	"INPUT:\n" +
	"\tdefault { state_entry() { llOwnerSay(\"x\"); } }\n" +
	"\n" +
	"OUTPUT:\n" +
	"\tdefault { state_entry() { llOwnerSay(\"x\"); } }\n" +
	"RESULT:\n" +
	"\tx\n" +
	"// a comment between cases\n" +
	"\n" +
	"NAME:\n" +
	"\tsecond\n" +
	"INPUT:\n" +
	"\t$const a = 1 + foo();\n" +
	"ERROR:\n" +
	"\tconsts must be constants\n" +
	"WARN:\n" +
	"\tW9204: something\n" +
	"COMMENTS:\n" +
	"\tinlined leaf()\n" +
	"NOPARSE:\n"

// TestDecodeTestReadsCRLF is the acceptance test for T30.
//
// A fixture saved on Windows carried a '\r' at the end of every line, so a
// keyword line read "OUTPUT:\r" and matched nothing.  DecodeTest printed to
// stderr, returned a nil error, and handed back cases whose sections had been
// merged into one another -- assertions gone, nothing red.  The two spellings
// must now decode to the same cases, field for field.
func TestDecodeTestReadsCRLF(t *testing.T) {
	lf, err := DecodeTest([]byte(crlfFixture))
	if err != nil {
		t.Fatalf("the LF spelling must decode cleanly: %v", err)
	}
	if len(lf) != 2 {
		t.Fatalf("the LF spelling decoded %d cases, want 2", len(lf))
	}
	crlf, err := DecodeTest([]byte(strings.ReplaceAll(crlfFixture, "\n", "\r\n")))
	if err != nil {
		t.Fatalf("the CRLF spelling must decode cleanly: %v", err)
	}
	if len(crlf) != len(lf) {
		t.Fatalf("the CRLF spelling decoded %d cases, want %d -- its sections have "+
			"been merged into one another", len(crlf), len(lf))
	}
	for i := range lf {
		if d := diffTests(lf[i], crlf[i]); d != "" {
			t.Errorf("case %d (%q) decodes differently with CRLF endings:\n%s",
				i+1, lf[i].Name, d)
		}
	}
}

// diffTests reports the fields on which two decoded cases differ, or "".
func diffTests(a, b *Test) string {
	var d []string
	add := func(field string, x, y interface{}) {
		if fmt.Sprint(x) != fmt.Sprint(y) {
			d = append(d, fmt.Sprintf("\t%s: %q vs %q", field, fmt.Sprint(x), fmt.Sprint(y)))
		}
	}
	add("Name", a.Name, b.Name)
	add("Skip", a.Skip, b.Skip)
	add("SkipName", a.SkipName, b.SkipName)
	add("NoParse", a.NoParse, b.NoParse)
	add("Input", a.Input, b.Input)
	add("Output", a.Output, b.Output)
	add("Result", a.Result, b.Result)
	add("Errors", a.Errors, b.Errors)
	add("Warns", a.Warns, b.Warns)
	add("Comments", a.Comments, b.Comments)
	return strings.Join(d, "\n")
}

// TestFixturesReadTheSameWithCRLF is the corpus-wide form of the test above,
// and it is the one that keeps working as fixtures are added.
//
// Every file in test_cases/ must decode identically whether its lines end with
// LF or CRLF.  Nothing here converts a file on disk -- the respelling is done in
// memory -- so this asserts a property of the DECODER using the whole corpus as
// its input, and a fixture that arrives with CRLF endings (a Windows editor, a
// tool that rewrites line endings, a copy-paste through a browser) runs exactly
// as the author wrote it.
//
// It also stands in for the audit that T30 wanted: no file under test_cases/
// holds a CR today, so no coverage had already been lost when this was written.
// If one ever does, the file's LF spelling is what this compares against, so a
// deliberate mid-line CR does not trip it.
func TestFixturesReadTheSameWithCRLF(t *testing.T) {
	fd, err := os.Open("test_cases")
	if err != nil {
		t.Fatal(err)
	}
	names, err := fd.Readdirnames(-1)
	fd.Close()
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	for _, name := range names {
		if !strings.HasPrefix(name, "test") {
			continue
		}
		data, err := os.ReadFile("test_cases/" + name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		lf, err := DecodeTest(data)
		if err != nil {
			continue // TestNoDeadTestFiles reports decode errors
		}
		crlf, err := DecodeTest([]byte(strings.ReplaceAll(string(data), "\n", "\r\n")))
		if err != nil {
			t.Errorf("%s: decodes only with LF endings: %v", name, err)
			continue
		}
		if len(lf) != len(crlf) {
			t.Errorf("%s: decodes to %d cases with LF endings and %d with CRLF -- "+
				"sections are being merged into one another", name, len(lf), len(crlf))
			continue
		}
		for i := range lf {
			if d := diffTests(lf[i], crlf[i]); d != "" {
				t.Errorf("%s: case %d (%q) decodes differently with CRLF endings:\n%s",
					name, i+1, lf[i].Name, d)
			}
		}
	}
}

// TestDecodeTestKeepsACRInsideALine is the other half of the rule, and the
// reason the fix is not a wholesale normalization.
//
// A CR at the end of a line is half of a terminator.  A CR anywhere else is
// data, and it has to stay data: SL keeps a raw 0x0D inside a string literal and
// counts a CRLF there as two characters (C56), so a fixture that normalized its
// content could never pin what the compiler does with one.  Both spellings of
// the file must deliver the same CR-bearing source.
func TestDecodeTestKeepsACRInsideALine(t *testing.T) {
	const src = "default { state_entry() { llOwnerSay(\"a\rb\"); } }"
	fixture := "NAME:\tcr in a literal\nINPUT:\n\t" + src + "\n"
	for _, form := range []struct{ name, data string }{
		{"LF", fixture},
		{"CRLF", strings.ReplaceAll(fixture, "\n", "\r\n")},
	} {
		tests, err := DecodeTest([]byte(form.data))
		if err != nil {
			t.Errorf("%s: %v", form.name, err)
			continue
		}
		if len(tests) != 1 {
			t.Errorf("%s: decoded %d cases, want 1", form.name, len(tests))
			continue
		}
		if got := strings.TrimSpace(tests[0].Input); got != src {
			t.Errorf("%s: INPUT decoded as %q, want %q -- a CR inside a line is "+
				"data and must survive", form.name, got, src)
		}
	}
}

// TestDecodeTestRefusesALineItCannotRead pins the third part of T30, which is
// wrong on its own terms whatever is done about line endings: an unreadable line
// used to be reported by printing to stderr and RETURNING SUCCESS.  The file
// loaded, whatever cases it still produced ran, and the line's content was
// simply gone.  That is how the CRLF defect stayed invisible -- every keyword
// line in a Windows-saved file went through that branch.
func TestDecodeTestRefusesALineItCannotRead(t *testing.T) {
	for _, tt := range []struct{ what, input string }{
		{
			"a line that is neither keyword, comment nor content",
			"NAME:\tone\nINPUT:\n\tfoo\nOUTPUT\n\tbar\n", // OUTPUT, no colon
		},
		{
			"indented content with no section above it",
			"NAME:\tone\n\tstranded\nINPUT:\n\tfoo\n",
		},
		{
			"a stray carriage return that is not a line ending",
			"NAME:\tone\nINPUT:\n\tfoo\n\rOUTPUT:\n\tbar\n",
		},
		{
			"bare-CR line endings",
			"NAME:\tone\rINPUT:\r\tfoo\r",
		},
	} {
		if _, err := DecodeTest([]byte(tt.input)); err == nil {
			t.Errorf("%s: decoded without error -- a fixture whose bytes are not "+
				"what its author thinks must not load quietly", tt.what)
		}
	}
}

// TestDecodeTestLeavesSourceFilesAlone is the other side of the test above, and
// it belongs beside it because the two inputs are indistinguishable by the
// obvious test: both hold carriage returns and no line feeds.
//
// DecodeTest is handed every file elslc compiles, and its answer for one that is
// not a test file is (nil, nil) -- no tests, and no error.  A source file with
// classic-Mac line endings is a file the COMPILER supports (C54, C56), so a
// bare-CR check written before the recognition pass refuses a program that
// compiles perfectly well.  What separates them is the first non-blank line, and
// finding it means splitting on the CR for that question only.
func TestDecodeTestLeavesSourceFilesAlone(t *testing.T) {
	const src = "default {\n state_entry() {\n  llOwnerSay(\"hi\");\n }\n}\n"
	for _, form := range []struct{ name, data string }{
		{"LF", src},
		{"CRLF", strings.ReplaceAll(src, "\n", "\r\n")},
		{"bare CR", strings.ReplaceAll(src, "\n", "\r")},
		// A CR that is DATA, in a source file that is not a test either.
		{"a CR inside a string literal", "default { state_entry() { llOwnerSay(\"a\rb\"); } }\n"},
		// Leading comments do not make it a test file either, whatever the
		// endings: the recognition pass reads past them.
		{"comments then code, bare CR",
			strings.ReplaceAll("// a note\n// another\n"+src, "\n", "\r")},
	} {
		tests, err := DecodeTest([]byte(form.data))
		if err != nil {
			t.Errorf("%s: a source file must decode as (nil, nil), got error: %v",
				form.name, err)
		}
		if len(tests) != 0 {
			t.Errorf("%s: a source file must decode as (nil, nil), got %d tests",
				form.name, len(tests))
		}
	}
}

func TestNewIsEnhanced(t *testing.T) {
	for _, s := range []string{
		"//@ pre: something",
		"// //@ pre: something",
		"\n\n// //@ pre: something",
		"\n//##-- Start of original code.  Do not edit.\n",
		"\n//@ pre:\n",
	} {
		if !IsEnhanced([]byte(s)) {
			t.Errorf("not marked as enhanced:\n%s\n", s)
		}
	}
	for _, s := range []string{
		"",
		"///@ pre: something",
		" // //@ pre: something",
	} {
		if IsEnhanced([]byte(s)) {
			t.Errorf("marked as enhanced:\n%s", s)
		}
	}
}

func TestNewEncomment(t *testing.T) {
	for i, tt := range []struct {
		in  string
		out string
	}{
		{
			out: `
//##-- Start of original code.  Do not edit.
//##-- End of original code.  Do not edit.
`[1:],
		},

		{
			in: "this is a test",
			out: `
//##-- Start of original code.  Do not edit.
// this is a test
//##-- End of original code.  Do not edit.
`[1:],
		},

		{
			in: "this is a test\n",
			out: `
//##-- Start of original code.  Do not edit.
// this is a test
//##-- End of original code.  Do not edit.
`[1:],
		},
	} {
		out := string(Encomment([]byte(tt.in)))
		if out != tt.out {
			t.Errorf("%d: Got :\n%s:::\nWant:\n%s:::", i, out, tt.out)
		}
	}
}

func TestNewEncodeData(t *testing.T) {
	for i, tt := range []struct {
		in  string
		out string
	}{
		{
			in: "",
			out: `
//##-- Start of original code.  Do not edit.
//##-- End of original code.  Do not edit.
`[1:],
		},
		{
			in: "x\n",
			out: (`
// Errors:
// Line 2:0 syntax error: unexpected end of file, expecting ` + "`(`" + `
//##-- Start of original code.  Do not edit.
// x
//##-- End of original code.  Do not edit.
`)[1:],
		},
		{
			in: `
foo() {
}
`[1:],
			out: `
//##-- Start of original code.  Do not edit.
// foo() {
// }
//##-- End of original code.  Do not edit.
foo() {
}
`[1:],
		},
	} {
		out := string(EncodeData([]byte(tt.in)))
		if out != tt.out {
			t.Errorf("#%d Encode:\nGot :\n%s:::\nWant:\n%s:::", i, out, tt.out)
		}
		outb, _ := DecodeData([]byte(out))
		out = string(outb)
		if tt.in != "" && out != tt.in {
			t.Errorf("#%d Decode:\nGot :\n%s:::\nWant:\n%s:::", i, out, tt.in)
		}
	}

	const hello = "Hello There!\n"
	out, _ := DecodeData([]byte(hello))
	if string(out) != hello {
		t.Errorf("Non-encoded got %q, want %q", out, hello)
	}
}

// stripBuildStamp removes elslc's build-provenance comments so a test can
// compare the rest of the output verbatim; they carry timestamps and the commit
// of whatever elslc is installed, none of which a fixed expectation can match.
//
// It defers to sigcomment.Strip rather than matching the wording itself.  An
// earlier version tested for the literal "// elslc built " / "// compiled "
// prefixes and silently stopped working when those became signature comments:
// this test runs the INSTALLED elslc, so it kept passing until that binary was
// rebuilt, and only then went red -- long after the change that broke it.
func stripBuildStamp(s string) string {
	return string(sigcomment.Strip([]byte(s)))
}

func TestNewExternalData(t *testing.T) {
	if _, err := os.Stat(Home + "/bin/elslc"); err != nil {
		return
	}
	for i, tt := range []struct {
		in  string
		out string
	}{
		{
			// A complete script, states and all: 70e8188 made a state-less
			// source a diagnostic ("no states defined"), which --errors emits
			// as a comment and which would otherwise show up in this
			// comparison.  The fragment this used to be was not testing
			// anything the state does not.
			in: `
//@ pre: something
$int foo() { return 1; }
default { state_entry() { llOwnerSay((string)foo()); } }
`[1:],
			out: `
//##-- Start of original code.  Do not edit.
// //@ pre: something
// $int foo() { return 1; }
// default { state_entry() { llOwnerSay((string)foo()); } }
//##-- End of original code.  Do not edit.
//@ pre: something
integer foo() {
    return 1;
}


default {
    state_entry() {
        llOwnerSay((string)foo());
    }
}
`[1:],
		},
		{
			in: `
//@ pre: something
bint foo() { return 1; }
`[1:],
			out: (`
// <stdin>:2:8 syntax error: ` + "`bint`" + ` is not a type
//##-- Start of original code.  Do not edit.
// //@ pre: something
// bint foo() { return 1; }
//##-- End of original code.  Do not edit.
`)[1:],
		},
	} {
		b, err := EncodeDataExternal([]byte(tt.in), "-c", "-e", "--norc")
		if err != nil {
			t.Errorf("#%d: unexpected error: %v", i, err)
		}
		out := stripBuildStamp(string(b))
		if out != tt.out {
			t.Errorf("#%d: Got :\n%s:::\nWant:\n %s:::", i, out, tt.out)
		}
	}
	b, err := EncodeDataExternal([]byte(""), "-c", "-e", "-x", "--norc")
	if err == nil {
		t.Errorf("With error: expected a non-nil error for an invalid flag")
	}
	out := string(b)
	want := "Failed: exit status 1\n"
	if !strings.HasPrefix(out, want) {
		t.Errorf("With error: Got:\n%s\nWant: %s", out, want)
	}
}
