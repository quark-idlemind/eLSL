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

// TestDeprecatedNamesTheReplacement covers what the message is allowed to claim.
//
// The definitions carry a replacement for some deprecated builtins and nothing
// at all for the rest, and they do NOT anywhere distinguish "deprecated and
// still works" from "deprecated and fails at runtime".  So the message may name
// the replacement where the data has one and must say nothing about runtime
// behaviour, which the compiler cannot know.  The upstream field is spelled in
// SLua ("ll.NewThing"); LSL's spelling of the same builtin drops the dot.
func TestDeprecatedNamesTheReplacement(t *testing.T) {
	defs := &definitions.Definitions{
		Functions: map[string]definitions.Function{
			"llWithUse":  {Return: "void", Deprecated: map[string]any{"use": "ll.NewThing"}},
			"llNoUse":    {Return: "void", Deprecated: true},
			"llBadUse":   {Return: "void", Deprecated: map[string]any{"use": "ll.NotABuiltin"}},
			"llNewThing": {Return: "void"},
		},
		Events: map[string]definitions.Event{"state_entry": {}},
	}
	run := func(src string) []string {
		p := script.New(nil)
		p.Definitions = defs
		var out bytes.Buffer
		return p.Parse(&out, "dep.lsl", []byte(src)).Warnings
	}

	warns := run(`default { state_entry() { llWithUse(); } }`)
	if len(warns) != 1 || !strings.Contains(warns[0], "use llNewThing instead") {
		t.Errorf("warnings = %v, want one naming llNewThing in LSL spelling", warns)
	}

	warns = run(`default { state_entry() { llNoUse(); } }`)
	if len(warns) != 1 || !strings.Contains(warns[0], "name no replacement") {
		t.Errorf("warnings = %v, want one saying no replacement is named", warns)
	}

	// A replacement elslc cannot resolve would send the author to a name that
	// does not compile, so it is dropped rather than repeated.
	warns = run(`default { state_entry() { llBadUse(); } }`)
	if len(warns) != 1 || strings.Contains(warns[0], "llNotABuiltin") {
		t.Errorf("warnings = %v, want one that does NOT name an unknown builtin", warns)
	}

	// The claim the entry objected to: true of the class, unknowable for the
	// call, and loudest on the calls it was least true of.
	for _, w := range run(`default { state_entry() { llWithUse(); llNoUse(); } }`) {
		if strings.Contains(w, "runtime") {
			t.Errorf("warning %q still claims to know about runtime behaviour", w)
		}
	}
}

// TestDeprecatedRespectsNoWarn: the opt-out is one mechanism, not one per
// warning.  The same #pragma that silences a raw control byte silences the call
// the author has already decided to keep.
func TestDeprecatedRespectsNoWarn(t *testing.T) {
	defs := &definitions.Definitions{
		Functions: map[string]definitions.Function{"llOldThing": {Return: "void", Deprecated: true}},
		Events:    map[string]definitions.Event{"state_entry": {}},
	}
	p := script.New(nil)
	p.Definitions = defs
	var out bytes.Buffer
	r := p.Parse(&out, "dep.lsl", []byte(
		"default { state_entry() {\nllOldThing();\n#pragma no-warn\nllOldThing();\n} }"))
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "dep.lsl:2") {
		t.Errorf("warnings = %v, want only the call above the pragma", r.Warnings)
	}
}
