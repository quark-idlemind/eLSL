package script

import (
	"fmt"
	"strings"

	yindent "github.com/pborman/indent"
)

// emitLayout is the shape of the text one compile emits: what goes between
// statements, what goes between tokens, and what a nested line is prefixed
// with.  It is settled once, from the LSLParse the caller configured, before
// the first token is read, and is read-only for the rest of the compile.
//
// It is a VALUE hung off the yyLex that ran the compile, not a package
// variable, and that is the entire point of the type.  These three strings
// used to be the package-level Newline/Space/Indent: written by every Parse
// and read by every String(), so two goroutines compiling different scripts
// raced on them on every render.  The race was benign only by accident --
// every caller in the process happened to want the same layout -- and
// `go test -race ./script` reported it regardless (I1).  Reaching the layout
// through the tree makes "which layout" a property of the SCRIPT BEING
// PRINTED rather than of the process, so two concurrent compiles that want
// DIFFERENT layouts are now correct as well as race-free.
//
// Two rules follow from that and are worth stating because neither is
// enforced by the type system:
//
//   - Nothing may assign to yyLex.layout except the two places that configure
//     a lexer (applyConfig, applyLexConfig) and FormatAttributed, which swaps
//     in the attribution layout for one render and restores it by defer.  In
//     particular a lex-time PRAGMA must never write it: pragmas run while the
//     tree is being built, and a layout that changes halfway through a parse
//     would print the first half of a script differently from the second.
//     TestLayoutHasNoOtherWriters holds that line.
//
//   - A printer reads the layout of the node it is printing (layoutOf), never
//     of some other node and never a stashed copy.  Otherwise the property
//     above is only true of the root.
type emitLayout struct {
	indent  string // one nesting level of a statement body
	newline string // after a statement, and after a closing brace
	space   string // between tokens where LSL permits but does not require one

	// lineDebug makes every text-emitting node print a `#path`/`#line`
	// directive naming where it came from.  It lives here, rather than beside
	// the strings as a fourth package variable, because it is switched on by
	// the same swap that forces the one-node-per-line layout it depends on --
	// see FormatAttributed -- and so has exactly the same lifetime and exactly
	// the same race if left at package scope.
	lineDebug bool
}

// defaultLayout is the layout of a node that cannot name a compile: a bare AST
// node built in Go by a test, or -- in a tree damaged enough that CheckYY would
// report it -- one whose lexer went missing.  It matches what New sets on a
// fresh LSLParse, so such a node prints the way it always has.
var defaultLayout = emitLayout{indent: "    ", newline: "\n", space: " "}

// layoutOf returns the layout of the compile n belongs to.
//
// Every node in a tree that is about to be emitted carries a lexer: CheckYY
// reports a node without one as E7005, and it runs on the tree that gets
// emitted (TestCheckYYRunsOnTheTreeThatGetsEMITTED).  The parent walk is for
// the trees CheckYY has already condemned -- locate() re-renders a broken tree
// to attribute the diagnostic that condemned it, and asking the parent gets
// that render the right layout instead of silently reverting to the default
// partway down.  defaultLayout is the last resort, for a node with no ancestor
// that knows either.
func layoutOf(n Node) emitLayout {
	for p := n; p != nil; p = p.Parent() {
		if lex := p.YYp().lex; lex != nil {
			return lex.layout
		}
	}
	return defaultLayout
}

// prettyPrinting reports whether n belongs to a compile that is pretty-printing
// (--pp / #pragma pretty-print).  It is found the same way layoutOf finds the
// layout, and for the same reason: the answer is a property of the SCRIPT being
// printed, not of the process.
//
// WHY A MODE FLAG AT ALL, since the source-spelling work next door (see
// sourcetext.go) needed none.  A literal's spelling is dropped by
// ClearSourceText, the first thing Translate does, so after Translate no node
// carries one and there is nothing for a later pass to observe; the flag would
// have had nothing to guard.  The eLSL DECLARATIONS are the opposite case.  They
// survive Translate -- a $const still prints `/* const x = 1 */` under -v after
// it has been expanded away, an $inline function is still in the tree after
// inlineForced() substituted its call sites -- so a source form printed
// unconditionally would appear in ORDINARY output, where the declaration has
// already been lowered and printing it again is a duplicate or a redeclaration.
// Asking whether this compile is pretty-printing is the honest test, not a
// simplification waiting to be removed.
func prettyPrinting(n Node) bool {
	for p := n; p != nil; p = p.Parent() {
		if lex := p.YYp().lex; lex != nil {
			return lex.pragmas["pretty-print"]
		}
	}
	return false
}

// ppSourceForm reports whether n should print itself as eLSL SOURCE: this
// compile is pretty-printing, and n is the author's text.
//
// The second half is not a nicety.  Every compile injects "$"-named pseudo-files
// -- "$side effects$" alone is some 700 `$noSideEffect(llAbs);` annotations, and
// "$internal constants$" a wall of `$const VISUAL_HEIGHT = 33;` -- and their
// declarations reach Script.Globals like any others.  You can watch them arrive
// today: -v prints `/* const VISUAL_HEIGHT = 33 */` into the output of a script
// that touches one.  A source form printed without this test puts all of them at
// the top of every --pp run, which is not the input by any reading.
//
// It is the same exemption CheckPrettyPrintable's report() makes, for the same
// reason, and deliberately spelled the same way.
func ppSourceForm(n Node) bool {
	return prettyPrinting(n) && !isInternalName(n.YYp().file)
}

// emitNameIn spells name for the emitted output of n's compile.
//
// Outside pretty-print it is emitName, which respells a stencil member's dotted
// identifier (Magic.Chan) as Magic__Chan because LSL cannot spell a dot.  Under
// --pp the dot must SURVIVE: nothing is expanded, so a dotted name is either a
// formal of a $stencil that is being printed as source or a marked reference
// inside its body, and `.Chan` is what the author wrote and what re-parses.
func emitNameIn(n Node, name string) string {
	if prettyPrinting(n) {
		return name
	}
	return emitName(name)
}

// indented returns v rendered and then prefixed with one level of l's indent.
//
// It does NOT use pborman/indent, and that is the point: indent splits on '\n'
// and nothing else, so it is blind to string literals.  A raw newline inside
// one came back with the block's indentation inserted after it -- `"p<LF>q"` in
// a state_entry printed as `"p<LF>        q"`, an eight-character change to the
// string's VALUE, which #pragma verify-output cannot catch because the result
// is valid LSL that re-parses cleanly, just a different program (C85).  See
// indentCode for the scan that replaces it.
func (l emitLayout) indented(v interface{}) string {
	return indentCode(l.indent, fmt.Sprintf("%v", v))
}

// indentCode prefixes every line of emitted LSL with prefix, EXCEPT a line that
// begins inside a string literal.
//
// Outside literals it is byte-for-byte pborman/indent's String: the prefix goes
// in at offset 0 and after every '\n' that is not the input's last byte, so a
// blank line in the middle is prefixed (and left with trailing whitespace) and
// a trailing newline gains no dangling prefix.  Empty input, or an empty
// prefix, is returned untouched.  Those are load-bearing -- the whole corpus is
// byte-identical across this change -- and are why the boundaries are spelled
// out here rather than described as "the same idea".
//
// The scan tracks exactly what the emitter can write.  It is a STACK rather
// than a single state, because a formatted string nests: the prefix goes in
// only when the stack is empty, which is the old `code` state by another name.
//
//   - code (empty stack): `"` opens a quoted literal, a backquote opens a
//     backquoted one, `%"` or a `%` and a backquote opens a FORMATTED string,
//     and a '\n' is layout, so the next line gets the prefix.
//   - inside `"..."`: a backslash escapes the NEXT byte, whatever it is, so
//     `"a\"b"` does not end at the middle quote and `"a\\"` does; `"` ends it.
//     Consuming the escaped byte is what makes a backslash-continuation
//     spelling (`"p\<LF>q"`) safe -- the LF is data, not a line start.
//   - inside a backquoted literal: there are NO escapes (getStringLit treats a
//     backslash as data and terminates only on a backquote), so a backquote and
//     nothing else ends it.
//   - inside a formatted string: the same escape rule as the literal of that
//     quote (getFormatted's lit flag), the matching quote ends it, and `%{`
//     opens an interpolation.
//   - inside an interpolation: `}` closes it, `{` opens a nested brace that a
//     `}` closes first, and a literal inside it is scanned as a literal.
//
// The formatted-string states are what --pp needs and what nothing else can
// produce: since 2026-08-13 the lexer hands a `%"..."` to the parser WHOLE
// under #pragma pretty-print (ppWholeLiteral) instead of lowering it, so the
// emitter can now write one.  Quote-counting alone gets it wrong the dangerous
// way: in `%"a%{"b"}c"` the quotes around the interpolated `"b"` FLIP the
// parity, so a raw newline between them was classified as code and the indent
// went into the inner literal's value -- C85 again, with the same silence from
// verify-output, and this is where it was found.  A newline inside an
// interpolation now loses its indentation instead, which is the harmless
// direction.
//
// A raw tab and a raw CR are ordinary bytes in every state; neither starts a
// line, so neither has ever needed a rule here.
//
// A `%` that is MODULO is not a false start: `a % "x"` has the space the
// emitter writes between operands, and even squeezed to `a%"x"` the scan ends
// the run at the same closing quote a quote-counting scan would, so the corpus
// is unaffected either way.  Such a program is a type error in any case -- LSL
// has no string modulo -- and the worst a mis-start can do here is lose an
// indent, never write one into a value.
//
// WHY THIS IS IDEMPOTENT, which it must be: indented runs once per nesting
// level, so text that reaches it at depth N has already been through it at
// depth N+1 (the inner block renders first).  The prefix is whitespace, it is
// only ever inserted at a line start the scan already called code, and neither
// it nor the newline it follows changes the state machine's answer for any
// later byte.  So re-scanning the same text reaches the same state at every
// offset, and a literal that was skipped once is skipped every time.
//
// WHY COMMENTS ARE NOT A STATE.  Four kinds of comment reach the emitter --
// `/* const x = v */` and `/* $enum (...) */` under -v, `/* s[1:3] */` for an
// unexpanded slice, and the `//#` provenance tag -- and every one of them is
// built from a node's own String(), so a quote inside one is a literal the scan
// tracks correctly and, being a literal, is balanced.  The one comment whose
// text is copied verbatim from the source, and could therefore carry an odd
// number of quotes, is the `//@` magic comment -- and it cannot reach here at
// all: grammar.y admits MAGIC only as a `global`, while this function indents
// the body of a state or a block.
//
// Adding a comment state would cost more than it buys in any case.  The two
// mistakes a scan can make are not symmetric.  Leaving literal state too LATE
// loses an indent; leaving it too EARLY writes indentation into a value, which
// is the defect itself.  A comment state would have to be right about a `//` or
// a `/*` INSIDE a literal -- an easy thing to get wrong, and wrong in exactly
// the direction that corrupts.
func indentCode(prefix, text string) string {
	if len(text) == 0 || len(prefix) == 0 {
		return text
	}
	const (
		inQuote = iota
		inBackquote
		inFormatQuote
		inFormatBackquote
		inInterp
	)
	var b strings.Builder
	b.Grow(len(text) + len(prefix))
	b.WriteString(prefix)
	// stack is empty in the code state; see the comment above.
	var stack []int
	push := func(s int) { stack = append(stack, s) }
	pop := func() { stack = stack[:len(stack)-1] }
	state := func() int {
		if len(stack) == 0 {
			return -1
		}
		return stack[len(stack)-1]
	}
	// eat consumes the byte after text[i] as data, for a backslash escape and
	// for the second byte of a `%"` or `%{` opener.
	eat := func(i *int) {
		if *i+1 >= len(text) {
			return
		}
		*i++
		b.WriteByte(text[*i])
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		b.WriteByte(c)
		switch state() {
		case -1, inInterp:
			switch c {
			case '"':
				push(inQuote)
			case '`':
				push(inBackquote)
			case '%':
				switch {
				case i+1 < len(text) && text[i+1] == '"':
					eat(&i)
					push(inFormatQuote)
				case i+1 < len(text) && text[i+1] == '`':
					eat(&i)
					push(inFormatBackquote)
				}
			case '{':
				if state() == inInterp {
					push(inInterp)
				}
			case '}':
				if state() == inInterp {
					pop()
				}
			case '\n':
				if len(stack) == 0 && i != len(text)-1 {
					b.WriteString(prefix)
				}
			}
		case inQuote, inFormatQuote:
			switch c {
			case '\\':
				eat(&i)
			case '"':
				pop()
			case '%':
				if state() == inFormatQuote && i+1 < len(text) && text[i+1] == '{' {
					eat(&i)
					push(inInterp)
				}
			}
		case inBackquote, inFormatBackquote:
			switch c {
			case '`':
				pop()
			case '%':
				if state() == inFormatBackquote && i+1 < len(text) && text[i+1] == '{' {
					eat(&i)
					push(inInterp)
				}
			}
		}
	}
	return b.String()
}

// indentDiagnostic indents text that is shown to a person -- an error's source
// excerpt, an input-stack dump -- rather than emitted as code.  Those used to
// share the emit indent, which made a diagnostic's shape depend on a printing
// option that has nothing to do with it (and, under --squeeze-style settings,
// removed the indentation entirely).  Four spaces, always.
func indentDiagnostic(v interface{}) string {
	return yindent.String("    ", fmt.Sprintf("%v", v))
}
