package script

import (
	"bytes"
	"strings"
	"testing"
)

// TestLexErrorIsTheOnlyError pins that a token the lexer refuses (E9002) is
// reported alone.  Lex ends the token stream there, so the parser sees a
// premature end of input; its "syntax error: unexpected $end" used to follow
// every lexer error as noise (U28).
func TestLexErrorIsTheOnlyError(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"bad hex digit", `default { state_entry() { integer x = 0xZ; } }`, "invalid hex digit"},
		{"sealed block closed by }", `default { state_entry() ${ llOwnerSay("a"); } $ }`, "must be closed with `}$`"},
		{"stray }$", `default { state_entry() { llOwnerSay("a"); }$ }`, "no `${` block is open"},
		{"unterminated string", "default { state_entry() { llOwnerSay(\"a); } }", "unterminated string"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := New(nil).Parse(&bytes.Buffer{}, "lexstop.lsl", []byte(tc.src))
			if !r.Fatal {
				t.Fatalf("compiled; want E9002 %q", tc.want)
			}
			if len(r.Errors) != 1 || r.Errors[0].Code != E9002 ||
				!strings.Contains(r.Errors[0].Message, tc.want) {
				t.Fatalf("errors %v; want exactly one E9002 containing %q", r.Errors, tc.want)
			}
		})
	}
}
