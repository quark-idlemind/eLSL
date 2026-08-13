package script

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	yindent "github.com/pborman/indent"
)

// The layout tests.  All three are about the same property, from three sides:
// the emitted shape of a script belongs to the COMPILE that produced it, not to
// the process.  See emitLayout.

// TestLayoutIsPerParse is the behavioural one, and the one that fails without
// the fix.  It parses two scripts with DIFFERENT layouts and renders the first
// AFTERWARDS.
//
// While Indent/Newline/Space were package variables, the second Parse
// overwrote them, so the first script printed with the second script's layout
// -- squeezed onto one line here.  Nothing caught that in practice because
// every caller in the process asked for the same layout, which is also why
// `go test -race ./script` was the only thing complaining (I1).  Now the first
// script prints the way it was parsed, whatever anyone else is doing.
//
// No goroutines and no -race: this is a plain ordering bug once the two
// layouts differ, and a test that needed the race detector to fail would not
// run in the ordinary suite.
func TestLayoutIsPerParse(t *testing.T) {
	// llFrand keeps the initializer live: a folded-away constant would leave
	// nothing spaced to assert on.
	const src = "default { state_entry() { integer a = (integer)llFrand(2.0); " +
		"llOwnerSay((string)a); } }"

	pretty := New(nil)
	var out bytes.Buffer
	first := pretty.Parse(&out, "pretty.lsl", []byte(src))
	if first.Fatal || first.Script == nil {
		t.Fatalf("parse failed: %v", first.Errors)
	}

	squeezed := New(nil)
	squeezed.Indent, squeezed.Newline, squeezed.Space = "", "", ""
	second := squeezed.Parse(&out, "squeezed.lsl", []byte(src))
	if second.Fatal || second.Script == nil {
		t.Fatalf("parse failed: %v", second.Errors)
	}

	// Render the FIRST script after the second parse has been and gone.
	got := first.Script.String()
	if !strings.Contains(got, "\n") {
		t.Errorf("the default-layout script printed with no newlines -- it took the "+
			"other parse's layout:\n%q", got)
	}
	if !strings.Contains(got, "    ") {
		t.Errorf("the default-layout script printed with no indent -- it took the "+
			"other parse's layout:\n%q", got)
	}
	if !strings.Contains(got, "integer a = ") {
		t.Errorf("the default-layout script printed with no spaces around '=' -- it "+
			"took the other parse's layout:\n%q", got)
	}

	// And the other way round, so a fix that simply pinned everything to the
	// default would not pass: the squeezed script must still be squeezed.
	if got := second.Script.String(); strings.Contains(got, "integer a = ") {
		t.Errorf("the space-stripped script printed with spaces:\n%q", got)
	}

	// The same thing with the two renders genuinely concurrent.  This is what
	// -race reports on; the assertions are the backstop, since interleaving is
	// not guaranteed.
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := New(nil)
			var o bytes.Buffer
			r := p.Parse(&o, "peer.lsl", []byte(src))
			if r.Fatal || r.Script == nil {
				t.Errorf("peer parse failed: %v", r.Errors)
				return
			}
			if s := r.Script.String(); !strings.Contains(s, "integer a = ") {
				t.Errorf("a peer's default-layout render lost its spacing:\n%q", s)
			}
		}()
		wg.Add(1)
		go func() {
			p := New(nil)
			p.Indent, p.Newline, p.Space = "", "", ""
			defer wg.Done()
			var o bytes.Buffer
			r := p.Parse(&o, "peer-squeezed.lsl", []byte(src))
			if r.Fatal || r.Script == nil {
				t.Errorf("peer parse failed: %v", r.Errors)
				return
			}
			if s := r.Script.String(); strings.Contains(s, "integer a = ") {
				t.Errorf("a peer's space-stripped render gained spacing:\n%q", s)
			}
		}()
	}
	wg.Wait()
}

// TestLayoutOfFallsBackThroughTheParent covers the two answers layoutOf gives
// for a node that cannot name a compile itself.
//
// This is the one place the design is weaker than threading the layout through
// every String() would be: a node with NEITHER a lexer nor a parent is printed
// under defaultLayout, not under the layout of the render it is part of.  Such
// a node is already a reported defect -- CheckYY calls it E7005 -- but the
// parent walk means a merely lexer-less one, which is the shape a careless
// splice actually leaves behind, still prints correctly.
func TestLayoutOfFallsBackThroughTheParent(t *testing.T) {
	p := New(nil)
	p.Indent, p.Newline, p.Space = "\t", "\r\n", "  "
	var out bytes.Buffer
	r := p.Parse(&out, "host.lsl", []byte("integer g = 1;\ndefault { state_entry() { g = 2; } }"))
	if r.Fatal || r.Script == nil {
		t.Fatalf("parse failed: %v", r.Errors)
	}
	want := r.Script.yy.lex.layout

	// Attached to the tree but never stamped with a lexer: the parent knows.
	orphan := &IntConstant{Val: 1}
	orphan.SetParent(r.Script)
	if got := layoutOf(orphan); got != want {
		t.Errorf("a lexer-less node under a parent must take the parent's layout, got %+v want %+v",
			got, want)
	}

	// Attached to nothing at all: the default, and no panic.
	if got := layoutOf(&IntConstant{Val: 1}); got != defaultLayout {
		t.Errorf("a node with no lexer and no parent must take defaultLayout, got %+v", got)
	}
}

// The indentCode tests.  indentCode replaced pborman/indent inside
// layout.indented for C85: the library splits on '\n' and nothing else, so a
// raw newline inside a string literal came back with the block's indentation
// inserted into the string's VALUE.  Two properties have to hold together, and
// each of the tests below owns one of them.

// TestIndentCodeMatchesTheLibraryOutsideLiterals is the compatibility half.
// indentCode runs on EVERY emitted nested body in every mode, so its behaviour
// on text with no literal in it has to be pborman/indent's, byte for byte --
// including the corners nobody thinks about: a blank line in the middle IS
// prefixed (and so left holding trailing whitespace), a trailing newline is NOT
// followed by a dangling prefix, and empty input or an empty prefix comes back
// untouched.  The library itself is the oracle rather than a written-out
// expectation, because the property is "unchanged", not "correct".
func TestIndentCodeMatchesTheLibraryOutsideLiterals(t *testing.T) {
	for _, c := range []struct{ name, prefix, text string }{
		{"one line", "    ", "g = 1;\n"},
		{"two lines", "    ", "g = 1;\nh = 2;\n"},
		{"no trailing newline", "    ", "g = 1;\nh = 2;"},
		{"blank line in the middle", "    ", "g = 1;\n\nh = 2;\n"},
		{"blank line at the end", "    ", "g = 1;\n\n"},
		{"leading blank line", "    ", "\ng = 1;\n"},
		{"only a newline", "    ", "\n"},
		{"empty text", "    ", ""},
		{"empty prefix", "", "g = 1;\nh = 2;\n"},
		{"tab prefix", "\t", "g = 1;\nh = 2;\n"},
		{"nested body already indented", "    ", "if (a) {\n    g = 1;\n}\n"},
		{"a literal with no newline in it", "    ", "f(\"a\\nb\");\ng();\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			want := yindent.String(c.prefix, c.text)
			if got := indentCode(c.prefix, c.text); got != want {
				t.Errorf("indentCode(%q, %q) = %q, pborman/indent gives %q",
					c.prefix, c.text, got, want)
			}
		})
	}
}

// TestIndentCodeSkipsStringLiterals is the C85 half: a line that BEGINS inside
// a string literal gets no prefix, because the bytes after that newline are the
// string's value and not the program's layout.
//
// Every case here also proves that the scan RESUMES: each one ends with a
// statement on a line of its own that must still be indented.  A scanner that
// entered a literal and never left would corrupt nothing, but it would silently
// stop indenting the rest of the block, and the corpus byte-identity gate is
// the only thing that would notice.
func TestIndentCodeSkipsStringLiterals(t *testing.T) {
	const p = "  "
	for _, c := range []struct{ name, text, want string }{{
		// The defect itself.
		name: "a raw newline in a literal",
		text: "f(\"a\nb\");\ng();\n",
		want: p + "f(\"a\nb\");\n" + p + "g();\n",
	}, {
		// A backslash escapes the NEXT byte, so the middle quote is data and
		// the literal runs on to the newline.
		name: "an escaped quote does not end the literal",
		text: "f(\"a\\\"b\nc\");\ng();\n",
		want: p + "f(\"a\\\"b\nc\");\n" + p + "g();\n",
	}, {
		// The other half of that rule: the backslash run is counted, so
		// `"a\\"` DOES end and the newline after it is layout.
		name: "an escaped backslash does end the literal",
		text: "f(\"a\\\\\");\ng();\n",
		want: p + "f(\"a\\\\\");\n" + p + "g();\n",
	}, {
		// A backquote inside a quoted literal is data, not the start of a
		// format literal.
		name: "a backquote inside a quoted literal",
		text: "f(\"a`b\nc\");\ng();\n",
		want: p + "f(\"a`b\nc\");\n" + p + "g();\n",
	}, {
		// --pp can emit a backquoted literal, because the source spelling
		// preserves the form the author wrote.
		name: "a backquoted literal",
		text: "f(`a\nb`);\ng();\n",
		want: p + "f(`a\nb`);\n" + p + "g();\n",
	}, {
		// getStringLit treats a backslash as DATA and terminates only on a
		// backquote, so `a\` is a complete literal and the newline after the
		// statement is layout.  Applying the quoted-literal escape rule here
		// would swallow the closing backquote and lose the indent.
		name: "a backslash in a backquoted literal is not an escape",
		text: "f(`a\\`);\ng();\n",
		want: p + "f(`a\\`);\n" + p + "g();\n",
	}, {
		// A quote inside a backquoted literal does not open a quoted one.
		name: "a quote inside a backquoted literal",
		text: "f(`a\"b\nc`);\ng();\n",
		want: p + "f(`a\"b\nc`);\n" + p + "g();\n",
	}, {
		// The backslash-continuation spelling: the escaped byte is the
		// newline itself, which is exactly why the escape has to consume it.
		name: "a backslash before the raw newline",
		text: "f(\"a\\\nb\");\ng();\n",
		want: p + "f(\"a\\\nb\");\n" + p + "g();\n",
	}, {
		// A CRLF inside a literal is two characters SL stores (C56); neither
		// of them starts a line here.
		name: "a raw CRLF in a literal",
		text: "f(\"a\r\nb\");\ng();\n",
		want: p + "f(\"a\r\nb\");\n" + p + "g();\n",
	}, {
		// Several literals on one line, and one of them spanning two.
		name: "two literals, the second spanning a line",
		text: "f(\"a\", \"b\nc\");\ng();\n",
		want: p + "f(\"a\", \"b\nc\");\n" + p + "g();\n",
	}, {
		// Three lines of value inside one literal: none of the interior line
		// starts is a line start of the program.
		name: "a literal spanning three lines",
		text: "f(\"a\nb\nc\");\ng();\n",
		want: p + "f(\"a\nb\nc\");\n" + p + "g();\n",
	}, {
		// A blank line INSIDE a literal must not be prefixed either -- that
		// is the case where the library's "prefix every line, even an empty
		// one" rule does the most damage, since it adds whitespace to a value
		// that has none.
		name: "a blank line inside a literal",
		text: "f(\"a\n\nb\");\ng();\n",
		want: p + "f(\"a\n\nb\");\n" + p + "g();\n",
	}} {
		t.Run(c.name, func(t *testing.T) {
			if got := indentCode(p, c.text); got != c.want {
				t.Errorf("indentCode(%q, %q)\n got %q\nwant %q", p, c.text, got, c.want)
			}
		})
	}
}

// TestIndentCodeIsIdempotentThroughNesting is the property indentCode cannot do
// without: indented runs once per nesting level, and the inner level renders
// first, so text arriving at depth N has already been through it N-1 times.  A
// scan whose answer changed when it re-read its own output would indent a
// literal on the second pass that it correctly skipped on the first.
//
// Three levels, because two would not distinguish "stable" from "alternating".
// The check is stated two ways on purpose: the whole result is compared against
// the prefix applied three times to the program's lines, and the literal's own
// bytes are compared against the source's, so a failure says which of the two
// went wrong.
func TestIndentCodeIsIdempotentThroughNesting(t *testing.T) {
	const p = "    "
	const lit = "p\nq\n\nr"
	text := "llOwnerSay(\"" + lit + "\");\nllSleep(1);\n"

	got := text
	for i := 0; i < 3; i++ {
		got = indentCode(p, got)
	}
	want := p + p + p + "llOwnerSay(\"" + lit + "\");\n" + p + p + p + "llSleep(1);\n"
	if got != want {
		t.Errorf("three levels of indent\n got %q\nwant %q", got, want)
	}

	// And the literal came through byte for byte, which is the value the
	// defect changed.
	i := strings.Index(got, "\"")
	j := strings.LastIndex(got, "\"")
	if i < 0 || j <= i {
		t.Fatalf("no literal in %q", got)
	}
	if inner := got[i+1 : j]; inner != lit {
		t.Errorf("the literal's value changed\n got %q\nwant %q", inner, lit)
	}
}
