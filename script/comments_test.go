package script

import (
	"os"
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
			out: `
// Errors:
// Line 2:0 syntax error: unexpected $end, expecting '('
//##-- Start of original code.  Do not edit.
// x
//##-- End of original code.  Do not edit.
`[1:],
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
			out: `
// <stdin>:2:9 syntax error: unexpected IDENTIFIER, expecting '('
//##-- Start of original code.  Do not edit.
// //@ pre: something
// bint foo() { return 1; }
//##-- End of original code.  Do not edit.
`[1:],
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
