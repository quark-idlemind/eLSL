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
}
