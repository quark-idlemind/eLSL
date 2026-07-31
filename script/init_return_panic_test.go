package script_test

import (
	"bytes"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
)

// TestInitBlockReturnPanics pins CURRENT, UNDESIRABLE behaviour.
//
// `return` or `$return` inside a global $init block crashes elslc with a nil
// pointer dereference in BasicChecks (optimize-check.go): Script.Walk descends
// into $init blocks, so the Return/IReturn arrives with neither an enclosing
// Function nor an enclosing Event, and both arms dereference one of them --
// `f.Return` for Return, `e.Name` for IReturn.
//
// The behaviour that is WANTED is a diagnostic, and it is written as two SKIP
// cases in test_cases/test-pending-fixes ("a plain return in a global init block
// must be an error" and its $return twin).  This test exists only so the crash
// cannot get worse or spread unnoticed while those sit inert.
//
// WHEN THE BUG IS FIXED: delete this file and remove the two SKIP: lines.  This
// test failing with "expected a panic" is the intended signal, not a regression.
func TestInitBlockReturnPanics(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"return", "$init { return; }\ndefault { state_entry() { llOwnerSay(\"a\"); } }\n"},
		{"return with a value", "$init { return 1; }\ndefault { state_entry() { llOwnerSay(\"a\"); } }\n"},
		{"inline return", "$init { $return; }\ndefault { state_entry() { llOwnerSay(\"a\"); } }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			panicked, stack := parseCatchingPanic(tc.src)
			if !panicked {
				t.Fatalf("expected a panic -- if this is now a clean diagnostic the bug " +
					"is fixed: delete this file and un-SKIP the two cases in test-pending-fixes")
			}
			if !strings.Contains(stack, "script.(*Script).BasicChecks") {
				t.Errorf("panic did not come from BasicChecks; stack was:\n%s", stack)
			}
		})
	}
}

func parseCatchingPanic(src string) (panicked bool, stack string) {
	defer func() {
		if r := recover(); r != nil {
			panicked, stack = true, string(debug.Stack())
		}
	}()
	var out bytes.Buffer
	script.New(nil).Parse(&out, "init.lsl", []byte(src))
	return false, ""
}
