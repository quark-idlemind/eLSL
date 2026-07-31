package script_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// TestCheckUndefinedSynthesizedCall covers CheckUndefined's four "the name does
// not resolve to a function" arms (optimize-check.go E1006/E1007/E1008/E1009),
// none of which any case file can reach.
//
// SetTypes makes the same two checks (E1037/E1038) in Translate and bails, so a
// call the USER wrote can never arrive at CheckUndefined unresolved.  What can is
// a call the COMPILER renamed afterwards:
//
//	Optimize1 (optimize-const.go)   llLinksetDataWrite(k, "")     -> llLinksetDataDelete
//	Rewrite   (optimize-rewrite.go) llListReplaceList(L, [], a, b) -> llDeleteSubList
//	CheckUndefined itself           _ListIndex(L, x)              -> llListFindList
//
// All three run inside the optimize loop, ahead of (or, for the third, within)
// the CheckUndefined call at optimize.go:228.  The name each substitutes is a
// builtin taken on faith from the definitions file, which is DATA: it is fetched
// from upstream and cached, and a build against an older or trimmed file simply
// will not have the entry.  These four arms are what turns that into a diagnostic
// naming the missing builtin instead of an unresolved identifier leaking into the
// emitted LSL.
//
// Injected definitions are the only way to express that, for the same reason
// TestDeprecatedBuiltinWarns injects them: the test has to say what it means
// regardless of what upstream ships this week.
func TestCheckUndefinedSynthesizedCall(t *testing.T) {
	fn := func(ret string, args ...map[string]definitions.Type) definitions.Function {
		return definitions.Function{Return: ret, Arguments: args}
	}
	arg := func(name, typ string) map[string]definitions.Type {
		return map[string]definitions.Type{name: {Type: typ}}
	}
	// The smallest definition set the sources below need, MINUS the three
	// builtins the compiler substitutes.  Each case puts back exactly what it
	// wants to talk about.
	base := func() *definitions.Definitions {
		return &definitions.Definitions{
			Functions: map[string]definitions.Function{
				"llOwnerSay":         fn("void", arg("msg", "string")),
				"llList2CSV":         fn("string", arg("src", "list")),
				"llListReplaceList":  fn("list", arg("dest", "list"), arg("src", "list"), arg("start", "integer"), arg("end", "integer")),
				"llLinksetDataWrite": fn("integer", arg("name", "string"), arg("value", "string")),
			},
			Constants: map[string]definitions.Constant{},
			Events:    map[string]definitions.Event{"state_entry": {}},
		}
	}
	// llListReplaceList with an EMPTY replacement list is what Rewrite turns
	// into llDeleteSubList; a non-empty one is left alone.
	deleteSubList := `default { state_entry() { list l = [1, 2, 3];` +
		` llOwnerSay(llList2CSV(llListReplaceList(l, [], 0, 1))); } }`
	// _ListIndex is declared in scope.go, not in the definitions, so it
	// resolves whatever the definitions contain -- and CheckUndefined then
	// re-looks-up the llListFindList it renames it to.
	listIndex := `default { state_entry() { llOwnerSay((string)_ListIndex([1, 2, 3], 2)); } }`
	// The empty-value llLinksetDataWrite that Optimize1 turns into a delete.
	lsdDelete := `default { state_entry() { llLinksetDataWrite("k", ""); } }`

	asFunction := func(name string) func(*definitions.Definitions) {
		return func(d *definitions.Definitions) {
			switch name {
			case "llDeleteSubList":
				d.Functions[name] = fn("list", arg("src", "list"), arg("start", "integer"), arg("end", "integer"))
			case "llListFindList":
				d.Functions[name] = fn("integer", arg("src", "list"), arg("test", "list"))
			case "llLinksetDataDelete":
				d.Functions[name] = fn("integer", arg("name", "string"))
			}
		}
	}
	asConstant := func(name string) func(*definitions.Definitions) {
		return func(d *definitions.Definitions) {
			d.Constants[name] = definitions.Constant{Type: "integer", Value: "7"}
		}
	}

	for _, tc := range []struct {
		name string
		src  string
		mut  func(*definitions.Definitions)
		code int    // 0 means: must compile without errors
		msg  string // substring of that diagnostic's message
	}{
		{"llDeleteSubList absent", deleteSubList, nil, 1006, "llDeleteSubList: undefined"},
		{"llDeleteSubList is a constant", deleteSubList, asConstant("llDeleteSubList"), 1007, "call of non-function llDeleteSubList"},
		{"llDeleteSubList present", deleteSubList, asFunction("llDeleteSubList"), 0, ""},

		{"llListFindList absent", listIndex, nil, 1008, "llListFindList: undefined"},
		{"llListFindList is a constant", listIndex, asConstant("llListFindList"), 1009, "call of non-function llListFindList"},
		{"llListFindList present", listIndex, asFunction("llListFindList"), 0, ""},

		// The third renaming site, to show E1006 is not specific to one caller.
		{"llLinksetDataDelete absent", lsdDelete, nil, 1006, "llLinksetDataDelete: undefined"},
		{"llLinksetDataDelete present", lsdDelete, asFunction("llLinksetDataDelete"), 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defs := base()
			if tc.mut != nil {
				tc.mut(defs)
			}
			p := script.New(nil)
			p.Definitions = defs
			var out bytes.Buffer
			r := p.Parse(&out, "synth.lsl", []byte(tc.src))

			if tc.code == 0 {
				if len(r.Errors) != 0 {
					t.Fatalf("with the builtin defined the source must compile, got %v", r.Errors)
				}
				return
			}
			// The CODE is the assertion: several of these messages are
			// word-for-word duplicates of SetTypes', and only the code says
			// which site reported.
			n := 0
			for _, e := range r.Errors {
				if e.Code == tc.code && strings.Contains(e.Message, tc.msg) {
					n++
				}
			}
			if n != 1 {
				t.Fatalf("want exactly one E%d %q, got %d in %v", tc.code, tc.msg, n, r.Errors)
			}
		})
	}
}
