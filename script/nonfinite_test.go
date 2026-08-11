package script_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// TestElideNamesNaNAsWritten covers the show-elides channel for U18.
//
// It is a Go test and not a test_cases entry because the elide report is
// written straight to Parse's output writer -- it is not an Error, not a
// Warning and not a Comment, so ERROR:/WARN:/COMMENTS: cannot see it.  That is
// exactly why it was the one channel C68's message-level rewrite never reached:
// nothing in the suite could have noticed.
func TestElideNamesNaNAsWritten(t *testing.T) {
	const src = `#pragma show-elides
default {
    state_entry() {
        float f = $NaN;
    }
}
`
	var out bytes.Buffer
	r := script.New(nil).Parse(&out, "elide.lsl", []byte(src))
	for _, e := range r.Errors {
		t.Fatalf("unexpected error: %v", e)
	}
	got := out.String()
	if !strings.Contains(got, "elided (*script.VariableDecl) variable $NaN") {
		t.Errorf("elide report does not name $NaN; got:\n%s", got)
	}
	// The report cites the author's `$NaN` line, so it may not name a variable
	// that line does not contain.
	if strings.Contains(got, "variable __NaN") {
		t.Errorf("elide report names the internal global; got:\n%s", got)
	}
}

// TestNaNConstReasonOnlyOnTheBareRead pins where the C67 explanation goes and,
// more importantly, where it does not.
//
// A bare `$NaN` initializer is refused FOR being `$NaN` and for nothing else, so
// the message can name the reason and the remedy.  A compound one is refused for
// being an expression, and `$NaN` may not be why -- `llGetTime() + $NaN` is
// refused with the $NaN taken out -- so it keeps the unadorned sentence rather
// than asserting a cause it has not established.
//
// This is a Go test because the claim is ABSENCE, and `ERROR:` lines in
// test_cases are substring assertions: a case there cannot say the clause is
// missing.  Hence the exact comparison here.
func TestNaNConstReasonOnlyOnTheBareRead(t *testing.T) {
	const hint = " -- LSL has no NaN literal for a $const to expand to; write float X = $NaN; instead"
	for _, tt := range []struct {
		name string
		src  string
		want string
	}{{
		name: "the bare read explains itself",
		src:  "$const X = $NaN;",
		want: "consts must be constants: $NaN is a variable" + hint,
	}, {
		name: "an arithmetic initializer does not",
		src:  "$const X = $NaN + 1.0;",
		want: "consts must be constants: $NaN + 1.0 is a float expression",
	}, {
		name: "nor does an aggregate one",
		src:  "$const X = <$NaN, 0.0, 0.0>;",
		want: "consts must be constants: <$NaN, 0.0, 0.0> is a vector expression",
	}, {
		// The control for the whole rule: nothing here is the alias, so the
		// message is what it has always been.
		name: "and a call initializer is untouched",
		src:  "$const X = llGetTime();",
		want: "consts must be constants: llGetTime() is a function call",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.src + "\ndefault { state_entry() { llOwnerSay((string)X); } }\n"
			r := script.New(nil).Parse(io.Discard, "const.lsl", []byte(src))
			var got []string
			for _, e := range r.Errors {
				if e.Code == script.E0008 {
					got = append(got, e.Message)
				}
			}
			if len(got) != 1 {
				t.Fatalf("want one E0008, got %d: %v", len(got), got)
			}
			if got[0] != tt.want {
				t.Errorf("E0008 says\n %q\nwant\n %q", got[0], tt.want)
			}
		})
	}
}

// TestElideKeepsAScriptsOwnName is the other side of the identity rule: with no
// `$NaN` in the script there is no alias, and `__NaN` is an ordinary global that
// must be elided under its own name.
func TestElideKeepsAScriptsOwnName(t *testing.T) {
	const src = `#pragma show-elides
float __NaN = 1.0;
default {
    state_entry() {
        llOwnerSay("x");
    }
}
`
	var out bytes.Buffer
	r := script.New(nil).Parse(&out, "elide2.lsl", []byte(src))
	for _, e := range r.Errors {
		t.Fatalf("unexpected error: %v", e)
	}
	got := out.String()
	if !strings.Contains(got, "variable __NaN") {
		t.Errorf("elide report does not name __NaN; got:\n%s", got)
	}
	if strings.Contains(got, "$NaN") {
		t.Errorf("elide report invented a $NaN; got:\n%s", got)
	}
}
