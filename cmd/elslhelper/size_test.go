package main

import (
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/codesize"
)

// A script small enough to size quickly and real enough to have both halves:
// code that rounds to blocks, and a global that does not.
const sizeTestScript = `string greeting = "hello";
default
{
    state_entry()
    {
        llOwnerSay(greeting);
    }
}
`

func sizeTestReport(t *testing.T) *codesize.Report {
	t.Helper()
	r, err := codesize.Predict("size_test.lsl", []byte(sizeTestScript), nil)
	if err != nil {
		t.Skipf("no definitions available: %v", err)
	}
	return r
}

// The comment has to be first, has to be a comment, and has to carry the
// number: everything else about it is presentation.
func TestSizeCommentIsAFirstLineComment(t *testing.T) {
	line := sizeComment(sizeTestReport(t))
	if !strings.HasPrefix(line, "//") {
		t.Fatalf("not a comment: %q", line)
	}
	if strings.Contains(line, "\n") {
		t.Fatalf("more than one line: %q", line)
	}
	out := string(withSizeComment([]byte(sizeTestScript), line))
	if !strings.HasPrefix(out, line+"\n") {
		t.Fatalf("comment is not the first line:\n%s", out)
	}
	if !strings.HasSuffix(out, sizeTestScript) {
		t.Fatal("the script did not survive annotation")
	}
}

// The helper rewrites the viewer file on every save, but a user who copies the
// uploaded script back into their editor would stack a comment a save.
func TestSizeCommentReplacesRatherThanStacks(t *testing.T) {
	line := sizeComment(sizeTestReport(t))
	out := withSizeComment([]byte(sizeTestScript), line)
	for i := 0; i < 5; i++ {
		out = withSizeComment(out, line)
	}
	if n := strings.Count(string(out), sizeMarker); n != 1 {
		t.Fatalf("stacked to %d comments", n)
	}
	if string(stripSizeComment(out)) != sizeTestScript {
		t.Fatal("stripping did not restore the original")
	}
}

// The obvious worry about a size annotation: that it changes the size.  It
// cannot -- Second Life's compiler drops comments before it counts anything --
// and this is the test that keeps it that way.
func TestSizeCommentDoesNotChangeTheSize(t *testing.T) {
	r := sizeTestReport(t)
	annotated := withSizeComment([]byte(sizeTestScript), sizeComment(r))
	r2, err := codesize.Predict("size_test.lsl", annotated, nil)
	if err != nil {
		t.Fatalf("sizing the annotated script: %v", err)
	}
	if r2.UsedMemory != r.UsedMemory {
		t.Fatalf("the comment moved the size: %d -> %d", r.UsedMemory, r2.UsedMemory)
	}
}

// A script that will not size is uploaded unannotated, not left unuploaded.
func TestSizeCommentEmptyForNoReport(t *testing.T) {
	if got := sizeComment(nil); got != "" {
		t.Fatalf("want empty, got %q", got)
	}
	if got := string(withSizeComment([]byte(sizeTestScript), "")); got != sizeTestScript {
		t.Fatalf("empty comment altered the script")
	}
}

func TestCommas(t *testing.T) {
	for _, c := range []struct {
		in   int
		want string
	}{{0, "0"}, {7, "7"}, {512, "512"}, {1024, "1,024"}, {65536, "65,536"}, {1048576, "1,048,576"}} {
		if got := commas(c.in); got != c.want {
			t.Errorf("commas(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}
