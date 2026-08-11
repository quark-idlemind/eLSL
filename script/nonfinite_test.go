package script_test

import (
	"bytes"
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
