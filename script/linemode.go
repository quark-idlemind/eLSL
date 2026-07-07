package script

import (
	"fmt"
	"io"
	"strings"
)

// lineDebug, when true, makes formatNode prefix every AST node rendered with
// the %v verb by a `#path`/`#line` directive pointing at the node's original
// source location.  Combined with the newline-heavy formatting locate() sets
// up, this puts each node on its own line preceded by its origin, so that
// re-parsing the generated code attributes a syntax error to the original line
// of source that produced it.  See (*LSLParse).locate.
//
// It is guarded by formatMu together with the Newline/Space/Indent package
// vars, since all four are read by String()/Format during rendering.
var lineDebug bool

// formatNode is the single rendering hook shared by every node's generated
// Format method (see generators/generate/generate.go).  Because the generated
// methods make each node satisfy fmt.Formatter, every %v/%s render of a node --
// including the recursive child renders inside each String() method -- routes
// through here without touching the hand-written String() bodies.  Go's fmt
// resolves %T and %p before consulting the Formatter interface, so those verbs
// keep their default (type/pointer) behaviour.
//
// In normal mode this is byte-for-byte equivalent to calling n.String()
// directly.  In lineDebug mode it additionally emits the node's source tag.
func formatNode(f fmt.State, verb rune, n Node) {
	s := n.String()
	// Only tag nodes that actually contribute text: elided globals and other
	// empty nodes would otherwise emit a directive with nothing after it.
	if lineDebug && verb == 'v' && strings.TrimSpace(s) != "" {
		io.WriteString(f, lineTag(n))
	}
	io.WriteString(f, s)
}

// lineTag returns the `#path`/`#line` directive block that must precede a node
// so a re-parse reports the node at its original source location, or "" for a
// synthetic node that has no source position (line 0).
//
// The emitted line number is origin-1 on purpose: the lexer treats `#line N`
// (on its own line) as naming the FOLLOWING physical line, so the node's token
// -- which sits on the next line -- lands on N+1.  Each directive starts on a
// fresh line because the lexer only recognizes `#` as a directive at the start
// of a line.
func lineTag(n Node) string {
	yy := n.YY()
	if yy.line == 0 {
		return ""
	}
	return fmt.Sprintf("%s#path %q%s#line %d%s",
		Newline, yy.file, Newline, yy.line-1, Newline)
}
