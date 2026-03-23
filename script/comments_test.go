package script

import (
	"os"
	"strings"
	"testing"
)

func TestDecodeTest(t *testing.T) {
	// Non-test files should return nil, nil without any error output.
	nonTests := []string{
		"default {\n\tstate_entry() { }\n}\n",
		"foo() { }\n",
		"// just a comment\n",
		"$noSideEffect(llAbs);\n",
		"\n\nfoo() { }\n",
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
		input    string
		nTests   int
	}{
		{"NAME:\n\tmy-test\nINPUT:\n\tfoo\nOUTPUT:\n\tbar\n", 1},
		{"INPUT:\n\tfoo\nOUTPUT:\n\tbar\n", 1},
		{"INPUT: foo()\nOUTPUT:\n\tbar\n", 1},
		{"\n\nNAME:\n\tmy-test\nINPUT:\n\tfoo\n", 1},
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
// Line 1:0 syntax error: unexpected $end, expecting '('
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

func TestNewExternalData(t *testing.T) {
	if _, err := os.Stat(Home + "/bin/lslparse"); err != nil {
		return
	}
	for i, tt := range []struct {
		in  string
		out string
	}{
		{
			in: `
//@ pre: something
$int foo() { return 1; }
`[1:],
			out: `
//##-- Start of original code.  Do not edit.
// //@ pre: something
// $int foo() { return 1; }
//##-- End of original code.  Do not edit.
//@ pre: something
integer foo() {
    return 1;
}
`[1:],
		},
		{
			in: `
//@ pre: something
bint foo() { return 1; }
`[1:],
			out: `
// Line 2:9 syntax error: unexpected IDENTIFIER, expecting '('
//##-- Start of original code.  Do not edit.
// //@ pre: something
// bint foo() { return 1; }
//##-- End of original code.  Do not edit.
`[1:],
		},
	} {
		out := string(EncodeDataExternal([]byte(tt.in), "-c", "-e"))
		if out != tt.out {
			t.Errorf("#%d: Got :\n%s:::\nWant:\n %s:::", i, out, tt.out)
		}
	}
	out := string(EncodeDataExternal([]byte(""), "-c", "-e", "-x"))
	want := "Failed: exit status 1\n"
	if !strings.HasPrefix(out, want) {
		t.Errorf("With error: Got:\n%s\nWant: %s", out, want)
	}
}
