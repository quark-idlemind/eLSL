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
// The scan has three states and tracks exactly what the emitter can write:
//
//   - code: `"` opens a quoted literal, a backquote opens a format literal, and
//     a '\n' is layout, so the next line gets the prefix.
//   - inside `"..."`: a backslash escapes the NEXT byte, whatever it is, so
//     `"a\"b"` does not end at the middle quote and `"a\\"` does; `"` ends it.
//     Consuming the escaped byte is what makes a backslash-continuation
//     spelling (`"p\<LF>q"`) safe -- the LF is data, not a line start.
//   - inside a backquoted literal: there are NO escapes (getStringLit treats a
//     backslash as data and terminates only on a backquote), so a backquote and
//     nothing else ends it.
//
// A raw tab and a raw CR are ordinary bytes in every state; neither starts a
// line, so neither has ever needed a rule here.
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
		code = iota
		inQuote
		inBackquote
	)
	var b strings.Builder
	b.Grow(len(text) + len(prefix))
	b.WriteString(prefix)
	state := code
	for i := 0; i < len(text); i++ {
		c := text[i]
		b.WriteByte(c)
		switch state {
		case code:
			switch c {
			case '"':
				state = inQuote
			case '`':
				state = inBackquote
			case '\n':
				if i != len(text)-1 {
					b.WriteString(prefix)
				}
			}
		case inQuote:
			switch c {
			case '\\':
				if i+1 < len(text) {
					i++
					b.WriteByte(text[i])
				}
			case '"':
				state = code
			}
		case inBackquote:
			if c == '`' {
				state = code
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
