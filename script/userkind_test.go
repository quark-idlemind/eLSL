package script

import (
	"io"
	"strings"
	"testing"
)

// Ten user-facing diagnostics formatted a type with "%T" and handed the author a
// Go implementation type -- "*script.Function", "*script.Binop",
// "*script.IntConstant" -- for a language that has no such thing.  One of them
// managed both halves at once: "$len *script.Binop does not support type 57346"
// printed a Go type AND an LSL type as a raw KeyWord integer in one sentence
// (U17).
//
// userKind replaced all of them (and E4049, an eleventh the survey missed).
// Each case below is one of those sites, reached by an input a user could
// plausibly write, and each asserts BOTH halves of the fix: the wording that
// should be there, and that no Go type is anywhere in the output.
//
// The negative half is the durable one.  The wording of any single message is a
// judgement call the maintainer may want to redo; "no diagnostic hands the author
// a *script.Something" is the property that must survive it, and it is what these
// sites kept re-losing -- three were fixed and seven left behind before.
//
// INTERNAL diagnostics (7xxx) are exempt by design: their reader is whoever is
// debugging the compiler, and there the Go type is the answer.  None of the
// inputs here reaches one, so the check can be unconditional.
func TestDiagnosticsNameKindsNotGoTypes(t *testing.T) {
	for _, tt := range []struct {
		name string
		code int
		src  string
		want string
	}{{
		// E1053, scope.go: the name resolves at PARSE time to a builtin.
		// "a built-in function" is the whole answer to "why can I not have a
		// variable called this"; the old message printed the declaration's own
		// text -- "// float llGetTime();" -- with a stray newline in it.
		name: "a builtin used as a variable",
		code: E1053,
		src:  "default { state_entry() { llGetTime = 3; llOwnerSay((string)llGetTime); } }",
		want: "llGetTime: not a variable, is a built-in function",
	}, {
		// The same site, a user function.  Here there IS a position worth
		// giving, and it replaces the old message's dump of the entire
		// function BODY into the diagnostic.
		name: "a function used as a variable",
		code: E1053,
		src:  "integer f() { return 1; }\ndefault { state_entry() { f = 3; llOwnerSay((string)f); } }",
		want: "f: not a variable, is a function; declared at test:1",
	}, {
		// E1004, optimize-check.go: the same mistake as a FORWARD reference,
		// which is why the location suffix cannot say "previously declared".
		name: "a forward reference to a function used as a variable",
		code: E1004,
		src:  "integer x = foo;\ninteger foo() { return 1; }\ndefault { state_entry() { llOwnerSay((string)x); } }",
		want: "foo: not a variable, is a function; declared at test:2",
	}, {
		// E1017, optimize-expand-struct.go: a field access on a name that is
		// not a variable, resolved after the parse.
		name: "a field access on a forward-declared function",
		code: E1017,
		src:  "float y = foo.x;\nvector foo() { return <1,2,3>; }\ndefault { state_entry() { llOwnerSay((string)y); } }",
		want: "foo: not a variable, is a function; declared at test:2",
	}, {
		// E1054, types.go: $range over a name that is not a list variable.
		name: "a range over a forward-declared function",
		code: E1054,
		src: `integer g() {
    integer i;
    integer n;
    for i = $range(foo) { n += i; }
    return n;
}
list foo() { return []; }
default { state_entry() { llOwnerSay((string)g()); } }`,
		want: "foo: not a variable, is a function; declared at test:7",
	}, {
		// E3002, optimize-check.go.  No kind word here: the "%T" sat directly
		// in front of the expression's own text, so a kind word would only
		// repeat it.  What was missing was what to do about it.
		name: "returning a void call",
		code: E3002,
		src:  "integer f() { return llOwnerSay(\"x\"); }\ndefault { state_entry() { llOwnerSay((string)f()); } }",
		want: `void expression llOwnerSay("x") has no value to return`,
	}, {
		// E4037, optimize-expand.go -- the worst of the ten.  "type 57346" was
		// INTEGER's token number.
		name: "$len of an integer",
		code: E4037,
		src:  "default { state_entry() { llOwnerSay((string)$len(1)); } }",
		want: "$len does not support integer; $len takes a string or a list",
	}, {
		// E1041, scope.go.  The old message ended in a bare, unlabelled "%T"
		// of the comparison constEval declined to fold -- which is always
		// "<nil>", and is about the compiler rather than the program.  What
		// the author is missing is that the two values are of different types,
		// which is exactly why they could not be compared.
		name: "a const redeclared with an incomparable value",
		code: E1041,
		src:  "$const A = 1;\n$const A = \"x\";\ndefault { state_entry() { llOwnerSay((string)A); } }",
		want: `const A changed value from integer 1 to string "x"; previously declared at test:1`,
	}, {
		// E0008, grammar.y.
		name: "a const initialized from a call",
		code: E0008,
		src:  "$const A = llGetTime();\ndefault { state_entry() { llOwnerSay((string)A); } }",
		want: "consts must be constants: llGetTime() is a function call",
	}, {
		// E0009, grammar.y: the "?=" form, a separate production with its own
		// copy of the same action.
		name: "a defaulting const initialized from a call",
		code: E0009,
		src:  "$const A ?= llGetTime();\ndefault { state_entry() { llOwnerSay((string)A); } }",
		want: "consts must be constants: llGetTime() is a function call",
	}, {
		// E4049, optimize-stencil.go.  Not in U17's list of ten -- the survey
		// missed it -- but the same defect, and it had a test asserting
		// "*script.Init" on the grounds that naming the construct is what
		// makes the message useful.  It is; "$init" is what the author typed.
		name: "an $init block in a stencil body",
		code: E4049,
		src: `#pragma no-optimize
$stencil d(integer .base = 1) {
    integer .Chan;
    $init { }
}
d(Magic);
default { state_entry() { llOwnerSay("hi"); } }`,
		want: "an $init block is not allowed in a stencil body",
	}} {
		t.Run(tt.name, func(t *testing.T) {
			p := New(nil)
			r := p.Parse(io.Discard, "test", []byte(tt.src))
			var got []string
			found := false
			for _, e := range r.Errors {
				got = append(got, e.String())
				if e.Code == tt.code && strings.Contains(e.Message, tt.want) {
					found = true
				}
			}
			all := strings.Join(got, "\n")
			if !found {
				t.Errorf("E%d did not say %q; got:\n%s", tt.code, tt.want, all)
			}
			if strings.Contains(all, "*script.") {
				t.Errorf("a Go type reached the author:\n%s", all)
			}
		})
	}
}

// A declaration the compiler REFUSED is not added, so the name goes on meaning
// whatever it collided with, and every later USE of it resolved to that and was
// reported again.  The real error came first and was then buried under messages
// describing its own consequences (U17, folded in from C41):
//
//	integer llGetTime;
//	default { state_entry() { llGetTime = 3; llOwnerSay((string)llGetTime); } }
//
//	1:0   E1044: redeclaration ...          <- the mistake
//	2:26  E1053: ... is *script.Function    <- a consequence
//	2:60  E1053: ... is *script.Function    <- a consequence
//
// The consequences tell the author nothing the refusal did not, and fixing the
// declaration removes all of them at once, so they are suppressed.
//
// This has to count rather than match text: `ERROR:` lines in test_cases are
// substring assertions, so a case there cannot say a message is ABSENT, and
// absence is the whole claim.
func TestRefusedDeclarationReportedOnce(t *testing.T) {
	for _, tt := range []struct {
		name string
		src  string
		want map[int]int
	}{{
		// C41's repro.  Two uses, and before the fix two follow-ons.
		name: "a variable redeclaring a builtin",
		src:  "integer llGetTime;\ndefault { state_entry() { llGetTime = 3; llOwnerSay((string)llGetTime); } }",
		want: map[int]int{E1044: 1},
	}, {
		// The same shape against an EVENT name, which is a different arm of
		// _addIdentifier (E1042) reaching the same suppression.
		name: "a variable redeclaring an event",
		src:  "integer touch_start;\ndefault { state_entry() { touch_start = 3; llOwnerSay((string)touch_start); } }",
		want: map[int]int{E1042: 1},
	}, {
		// The CONTROL, and the reason the suppression is not simply "this name
		// was reported once already".  Nothing was refused here -- there is no
		// declaration at all -- so there is no single place to fix and each use
		// is reported on its own.
		name: "a builtin used as a variable with no declaration to refuse",
		src:  "default { state_entry() { llGetTime = 3; llOwnerSay((string)llGetTime); } }",
		want: map[int]int{E1053: 2},
	}, {
		// The second control: a refused declaration whose surviving meaning IS
		// bindable ($const here) is deliberately NOT recorded.  `A.x` earns
		// E1052 on its own account -- it is a second, unrelated mistake, not a
		// consequence of the redeclaration -- and recording every refused name
		// would hide it behind the first message.
		name: "a const redeclaration does not silence a later misuse of the const",
		src: `#pragma enhanced
$const A = 1;
$const A = 2;
default { state_entry() { A.x = 3; llOwnerSay("x"); } }`,
		want: map[int]int{E1040: 1, E1052: 1},
	}} {
		t.Run(tt.name, func(t *testing.T) {
			got := diagCounts(t, tt.src)
			for code, want := range tt.want {
				if got[code] != want {
					t.Errorf("E%d reported %d times, want %d (all codes: %v)", code, got[code], want, got)
				}
			}
			for code, n := range got {
				if _, ok := tt.want[code]; !ok {
					t.Errorf("unexpected E%d, reported %d times", code, n)
				}
			}
		})
	}
}
