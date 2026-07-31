package script_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// TestDeprecatedBuiltinWarns covers CheckDeprecated with INJECTED definitions
// rather than the shared cache, so the test says what it means regardless of
// what upstream marks this week.
func TestDeprecatedBuiltinWarns(t *testing.T) {
	defs := &definitions.Definitions{
		Functions: map[string]definitions.Function{
			"llOldThing": {Return: "void", Deprecated: true},
			"llNewThing": {Return: "void"},
		},
		Events: map[string]definitions.Event{"state_entry": {}},
	}
	run := func(src string) (string, []string) {
		p := script.New(nil)
		p.Definitions = defs
		var out bytes.Buffer
		r := p.Parse(&out, "dep.lsl", []byte(src))
		return out.String(), r.Warnings
	}

	_, warns := run(`default { state_entry() { llOldThing(); } }`)
	if len(warns) != 1 || !strings.Contains(warns[0], "llOldThing is deprecated") {
		t.Errorf("deprecated call: warnings = %v, want one naming llOldThing", warns)
	}

	_, warns = run(`default { state_entry() { llNewThing(); } }`)
	if len(warns) != 0 {
		t.Errorf("current builtin: warnings = %v, want none", warns)
	}

	// A call elision removed is not in the emitted script, so it must not warn.
	_, warns = run(`default { state_entry() { return; llOldThing(); } }`)
	if len(warns) != 0 {
		t.Errorf("dead call: warnings = %v, want none -- it is not in the output", warns)
	}

	// "One warning per call site" -- and a call site is a file:line, not a
	// call.  Two calls on ONE line are one site and warn once; the same two
	// calls on two lines warn twice.  This is the `seen[key]` arm of
	// CheckDeprecated (optimize-deprecated.go:41), and only a count can see
	// it: the warning text is identical either way, so a substring assertion
	// passes whether the second one is suppressed or not.
	_, warns = run("default { state_entry() { llOldThing(); llOldThing(); } }")
	if len(warns) != 1 {
		t.Errorf("two calls on one line: warnings = %v, want exactly one -- "+
			"the key is name@file:line, so the second call is the same site", warns)
	}

	_, warns = run("default { state_entry() {\nllOldThing();\nllOldThing();\n} }")
	if len(warns) != 2 {
		t.Errorf("two calls on two lines: warnings = %v, want exactly two -- "+
			"different lines are different sites and must each warn", warns)
	}
}
