package script_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// The last row of the P1 plan's section 8: two literals that the LEXER used to
// turn into expressions before a node existed to hang a spelling on.
//
//   - a formatted string, `%"a%{x}b"`, expanded by getFormatted/addParts into
//     the token stream `( "a" + (string)( x ) + "b" )`;
//   - under #pragma escapes, a literal holding a tab or CR escape, split around
//     an `llChar(9)` call by llCharPart.
//
// Both were recorded as unfixable because the literal "becomes an expression".
// It only becomes one because the lexer lowers it, and under --pp the compiler
// is not lowering -- so the lexer stops lowering too (yyLex.ppWholeLiteral).
//
// These cases live here rather than in test_cases/test-source-text because that
// file's comparison collapses runs of whitespace, and half of what is at stake
// is bytes: a raw newline inside the literal, and the INDENTATION that must not
// appear beside it.  Everything here is at nesting depth three -- state, event,
// if -- so each literal passes through layout.indented three times.

// ppfmtDefs is the smallest definition set these cases need.  llChar has to be
// here because the NON-pp compile of every escape case calls it: that compile is
// the control, and it would fail CheckUndefined without a declaration.
func ppfmtDefs() *definitions.Definitions {
	return &definitions.Definitions{
		Functions: map[string]definitions.Function{
			"llOwnerSay": {Return: "void", Arguments: []map[string]definitions.Type{
				{"msg": {Type: "string"}},
			}},
			"llChar": {Return: "string", Arguments: []map[string]definitions.Type{
				{"index": {Type: "integer"}},
			}},
		},
		Events: map[string]definitions.Event{"state_entry": {}},
	}
}

// ppfmtCompile parses src and returns the emitted text plus every diagnostic,
// so a caller can compare two spellings of one program in full rather than just
// asking whether both compiled.  (crlfCompile with a different definition set.)
func ppfmtCompile(t *testing.T, path, src string) (string, []string) {
	t.Helper()
	p := script.New(nil)
	p.Definitions = ppfmtDefs()
	var out bytes.Buffer
	r := p.Parse(&out, path, []byte(src))
	var diag []string
	for _, e := range r.Errors {
		diag = append(diag, "error: "+e.String())
	}
	for _, w := range r.Warnings {
		diag = append(diag, "warning: "+w)
	}
	var text string
	if r.Script != nil {
		text = string(r.Script.Bytes())
	}
	return text, diag
}

// TestFormattedStringIsAPrettyPrintSpelling pins all three halves of the change
// for each shape:
//
//   - --pp emits the literal exactly as it was written (want);
//   - a compile WITHOUT --pp still lowers it, and to the shape it always did
//     (lowered) -- the negative control, since the whole feature is one pragma
//     wide and a leak into a compile would move the corpus;
//   - the pretty-printed text, re-compiled in ordinary mode, is BYTE-IDENTICAL
//     to an ordinary compile of the source.  That is what says a literal which
//     prints back still MEANS what the author wrote -- a `%"..."` that printed
//     back as valid-but-different LSL would satisfy the first check and the
//     forced verify-output re-parse alike, and only this one catches it.
func TestFormattedStringIsAPrettyPrintSpelling(t *testing.T) {
	// body wraps a statement in state -> event -> if, so anything it emits has
	// been through layout.indented three times.
	body := func(stmt string) string {
		return "default {\n state_entry() {\n  if (1) {\n   " + stmt + "\n  }\n }\n}\n"
	}
	const decl = "integer x = 3;\n   "
	for _, c := range []struct{ name, pragmas, src, want, lowered string }{{
		name: "plain",
		src:  decl + `llOwnerSay(%"a%{x}b");`,
		want: `llOwnerSay(%"a%{x}b");`,
		// The parenthesised concatenation is addParts' shape, and the (string)
		// cast on the interpolated value is what a formatted string IS.
		lowered: `llOwnerSay(("a" + (string)x + "b"));`,
	}, {
		// The interpolation holds a string literal, so the quotes inside the
		// token are UNBALANCED at its midpoint: a scan that counts quotes --
		// which is what layout.indentCode did -- thinks it has left the literal
		// after `%{"` and is back inside it after `"}`.
		name:    "nested literal",
		src:     `llOwnerSay(%"a%{"b"}c");`,
		want:    `llOwnerSay(%"a%{"b"}c");`,
		lowered: `llOwnerSay(("a" + (string)"b" + "c"));`,
	}, {
		// Why the lowering scan is reused rather than replaced by a search for
		// the closing quote: the literal inside the interpolation contains the
		// character that would end it.
		name:    "brace inside a nested literal",
		src:     `llOwnerSay(%"a%{"}"}c");`,
		want:    `llOwnerSay(%"a%{"}"}c");`,
		lowered: `llOwnerSay(("a" + (string)"}" + "c"));`,
	}, {
		name:    "backquoted form",
		src:     decl + "llOwnerSay(%`a%{x}b`);",
		want:    "llOwnerSay(%`a%{x}b`);",
		lowered: `llOwnerSay(("a" + (string)x + "b"));`,
	}, {
		// A raw newline in the literal's own text.  The indenter must add
		// nothing after it, exactly as for a plain literal (C85).
		name:    "spanning two lines",
		src:     decl + "llOwnerSay(%\"a%{x}b\nc\");",
		want:    "llOwnerSay(%\"a%{x}b\nc\");",
		lowered: "llOwnerSay((\"a\" + (string)x + \"b\\nc\"));",
	}, {
		// THE REGRESSION THIS FILE EXISTS FOR.  The newline is inside the
		// literal that is inside the interpolation, where quote-counting has
		// the state exactly backwards, so the block's indentation was inserted
		// into the inner string's VALUE -- eight bytes at this depth, valid LSL
		// either way, and invisible to verify-output.  C85 again, one nesting
		// level deeper, and only reachable now that such a token is emitted.
		name:    "nested literal spanning two lines",
		src:     "llOwnerSay(%\"a%{\"p\nq\"}c\");",
		want:    "llOwnerSay(%\"a%{\"p\nq\"}c\");",
		lowered: "llOwnerSay((\"a\" + (string)\"p\\nq\" + \"c\"));",
	}, {
		// The interpolation's CODE spanning two lines.  Losing the indent
		// inside it is the harmless direction and is what happens.
		name:    "interpolation spanning two lines",
		src:     decl + "llOwnerSay(%\"a%{\n  x\n }b\");",
		want:    "llOwnerSay(%\"a%{\n  x\n }b\");",
		lowered: `llOwnerSay(("a" + (string)x + "b"));`,
	}, {
		// Every intro form stringEscape can return a runtimeChar from --
		// \NNN, \xNN, \uNNNN, \UNNNNNNNN -- and both characters it returns one
		// for.  Each used to split the literal around an llChar call.
		name:    "escape needing llChar",
		pragmas: "#pragma escapes\n",
		src:     `llOwnerSay("a\x09b" + "c\x0Dd" + "e\011f" + "g\u0009h" + "i\U0000000Dj" + "\x09%\x0D");`,
		want:    `llOwnerSay("a\x09b" + "c\x0Dd" + "e\011f" + "g\u0009h" + "i\U0000000Dj" + "\x09%\x0D");`,
		lowered: `llOwnerSay(("a" + (string)llChar(9) + "b") + ("c" + (string)llChar(13) + "d") + ` +
			`("e" + (string)llChar(9) + "f") + ("g" + (string)llChar(9) + "h") + ` +
			`("i" + (string)llChar(13) + "j") + ((string)llChar(9) + "%" + (string)llChar(13)));`,
	}} {
		t.Run(c.name, func(t *testing.T) {
			// enhanced is what admits %"..."; escapes is per-case.  The
			// pragmas are re-supplied to every compile below because the
			// emitter cannot write a directive back -- see the note in
			// test_cases/test-source-text.
			pragmas := "#pragma enhanced\n" + c.pragmas
			src := body(c.src)

			p := script.New(nil)
			p.Definitions = ppfmtDefs()
			var out bytes.Buffer
			r := p.Parse(&out, "pp.lsl", []byte("#pragma pretty-print\n"+pragmas+src))
			if r.Fatal || r.Script == nil {
				t.Fatalf("compile failed: %v %s", r.Errors, out.String())
			}
			text := string(r.Script.Bytes())
			if !strings.Contains(text, c.want) {
				t.Errorf("emitted %q, want it to contain %q", text, c.want)
			}

			// The control: one pragma away, the lexer lowers exactly as before.
			// Read under no-optimize, because the OPTIMIZED build folds the
			// concatenation back into one literal and there is then nothing
			// left to tell a lowering from a preserved literal.
			low, lowDiag := ppfmtCompile(t, "v.lsl", "#pragma no-optimize\n"+pragmas+src)
			for _, d := range lowDiag {
				if !strings.HasPrefix(d, "warning: W920") {
					t.Fatalf("the source must compile cleanly, got %q", d)
				}
			}
			if !strings.Contains(low, c.lowered) {
				t.Errorf("a compile emitted %q, want it to contain the lowering %q", low, c.lowered)
			}

			want, wantDiag := ppfmtCompile(t, "v.lsl", pragmas+src)
			for _, d := range wantDiag {
				if !strings.HasPrefix(d, "warning: W920") {
					t.Fatalf("the source must compile cleanly, got %q", d)
				}
			}

			// And the round trip: re-compiling the pretty-printed text lands on
			// the same bytes as compiling the source did, so the two programs
			// are the same program.
			got, gotDiag := ppfmtCompile(t, "v.lsl", pragmas+text)
			for _, d := range gotDiag {
				if !strings.HasPrefix(d, "warning: W920") {
					t.Fatalf("the pretty-printed text must compile cleanly, got %q", d)
				}
			}
			if got != want {
				t.Errorf("the pretty-printed text does not mean what the source did\n got: %q\nwant: %q", got, want)
			}
		})
	}
}

// TestFormattedStringPragmaIsReadWhenTheLiteralIsScanned pins the ordering rule,
// because this feature is decided per literal rather than per compile.  --pp
// sets the pragma before the parse starts, so the flag path is uniform; a
// `#pragma pretty-print` written inside the file reaches only the literals after
// it, exactly as `#pragma escapes` does.  The pragma must precede the first
// formatted string, and this is the case that says so.
func TestFormattedStringPragmaIsReadWhenTheLiteralIsScanned(t *testing.T) {
	src := "#pragma enhanced\ndefault {\n state_entry() {\n  integer x = 1;\n" +
		"  string before = %\"a%{x}b\";\n" +
		"#pragma pretty-print\n" +
		"  string after = %\"c%{x}d\";\n" +
		"  llOwnerSay(before + after);\n }\n}\n"
	text, diag := ppfmtCompile(t, "order.lsl", src)
	for _, d := range diag {
		if !strings.HasPrefix(d, "warning: W920") {
			t.Fatalf("compile failed: %q", d)
		}
	}
	if want := `string before = ("a" + (string)x + "b");`; !strings.Contains(text, want) {
		t.Errorf("a literal ahead of the pragma should still lower; emitted %q", text)
	}
	if want := `string after = %"c%{x}d";`; !strings.Contains(text, want) {
		t.Errorf("a literal after the pragma should be kept whole; emitted %q", text)
	}
}

// TestFormattedStringDiagnosticsAreUnchanged: --pp discards the parts the scan
// built, and nothing else about the scan moved -- so every error getFormatted
// can report has to read exactly as it did, in both modes.  The nesting rule is
// the one worth pinning: x.inFormat is set and cleared around the same scan,
// and a pp path that skipped the scan would have lost it.
func TestFormattedStringDiagnosticsAreUnchanged(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{{
		name: "nested",
		src:  `string s = %"a%{ %"b%{1}c" }d";`,
		want: "format strings do not nest",
	}, {
		name: "unterminated",
		src:  `string s = %"a%{x}b;`,
		want: "unterminated string 1",
	}, {
		name: "unterminated in the backquoted form",
		src:  "string s = %`a%{x}b;",
		want: "unterminated string 1",
	}} {
		t.Run(c.name, func(t *testing.T) {
			src := "#pragma enhanced\ndefault {\n state_entry() {\n  " + c.src + "\n }\n}\n"
			_, ppDiag := ppfmtCompile(t, "pp.lsl", "#pragma pretty-print\n"+src)
			_, diag := ppfmtCompile(t, "v.lsl", src)
			for _, d := range []struct {
				mode string
				got  []string
			}{{"pretty-print", ppDiag}, {"a compile", diag}} {
				found := false
				for _, g := range d.got {
					if strings.Contains(g, c.want) {
						found = true
					}
				}
				if !found {
					t.Errorf("%s reported %q, want one mentioning %q", d.mode, d.got, c.want)
				}
			}
		})
	}
}
