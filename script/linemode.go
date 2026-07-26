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

// FormatAttributed renders s with each text-emitting node prefixed by a
// `#path`/`#line` directive pointing at its original source location, and
// returns the result.  It is the shared implementation behind both the
// verify/locate attribution re-parse and the --attribute CLI flag: the emitted
// directives let a reader -- or a re-parse in enhanced (non-standard) mode --
// map every generated construct back to the source line it came from.
//
// The layout is forced to one node per line (Newline/Space "\n", no Indent)
// because the lexer only recognizes a `#` directive at the start of a line.
// The lineDebug flag and those layout vars are package-level and read by
// Format/String during rendering, so the swap is serialized under formatMu and
// restored via defer -- a panic inside String() on a malformed AST cannot leave
// the globals flipped or the mutex held.
func FormatAttributed(s *Script) string {
	formatMu.Lock()
	savedNewline, savedSpace, savedIndent, savedDebug := Newline, Space, Indent, lineDebug
	Newline, Space, Indent, lineDebug = "\n", "\n", "", true
	defer func() {
		Newline, Space, Indent, lineDebug = savedNewline, savedSpace, savedIndent, savedDebug
		formatMu.Unlock()
	}()
	// bytes(), not String(): formatMu is already held here and Script.Bytes
	// takes it too.
	return string(s.bytes())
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
