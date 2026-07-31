package script_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// TestCSEWhitelistedButNotPrimitive covers isNullaryPureBuiltin's final
// `return false` (optimize-cse.go:31), the arm that rejects a call whose name
// IS on the idempotent whitelist and which DOES take no parameters, but whose
// return type is not one of the seven primitives.
//
// It cannot be reached from test_cases/: all three whitelisted names
// (llGetOwner, llGetKey, llGetCreator) return `key` in the real definitions
// file, so the type switch always matches.  The guard exists precisely because
// the whitelist and the type are independent facts -- the whitelist is a
// hand-written map in this package, the type comes from upstream YAML -- so
// this test supplies definitions in which they disagree, the same technique
// TestDeprecatedBuiltinWarns uses for the deprecated flag.
//
// A void llGetOwner() has nothing to cache, and coalescing three calls into
// `void __v_00001 = llGetOwner();` would not even be legal LSL.  The
// assertion is therefore that NO temporary is introduced no matter how many
// times it is called -- three is the hoisting threshold, so a whitelist check
// that ignored the type would fire here.
func TestCSEWhitelistedButNotPrimitive(t *testing.T) {
	defs := &definitions.Definitions{
		Functions: map[string]definitions.Function{
			// Deliberately NOT `key`: the point of the case.
			"llGetOwner": {Return: "void"},
			"llOwnerSay": {Return: "void", Arguments: []map[string]definitions.Type{
				{"msg": {Type: "string"}},
			}},
		},
		Events: map[string]definitions.Event{"state_entry": {}},
	}
	p := script.New(nil)
	p.Definitions = defs
	var out bytes.Buffer
	r := p.Parse(&out, "cse.lsl", []byte(`$hasSideEffect(llGetOwner);
	default {
	    state_entry() {
	        llGetOwner();
	        llGetOwner();
	        llGetOwner();
	        llOwnerSay("done");
	    }
	}`))
	if len(r.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", r.Errors)
	}
	got := r.Script.String()
	if strings.Contains(got, "__v_") {
		t.Errorf("a void nullary builtin was coalesced into a temporary:\n%s", got)
	}
	if n := strings.Count(got, "llGetOwner()"); n != 3 {
		t.Errorf("llGetOwner() appears %d times, want 3 (all calls kept):\n%s", n, got)
	}
}
