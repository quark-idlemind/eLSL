package script

import (
	"fmt"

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
func (l emitLayout) indented(v interface{}) string {
	return yindent.String(l.indent, fmt.Sprintf("%v", v))
}

// indentDiagnostic indents text that is shown to a person -- an error's source
// excerpt, an input-stack dump -- rather than emitted as code.  Those used to
// share the emit indent, which made a diagnostic's shape depend on a printing
// option that has nothing to do with it (and, under --squeeze-style settings,
// removed the indentation entirely).  Four spaces, always.
func indentDiagnostic(v interface{}) string {
	return yindent.String("    ", fmt.Sprintf("%v", v))
}
