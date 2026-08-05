package script

import (
	"fmt"
	"io"
	"strings"
)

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
	if verb == 'v' && layoutOf(n).lineDebug && strings.TrimSpace(s) != "" {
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
// The layout is forced to one node per line, no indent, every node tagged --
// the lexer only recognizes a `#` directive at the start of a line, so a
// directive can only be emitted by a layout that gives each node a line of its
// own.  (lineDebug rode along beside Newline/Space/Indent as a fourth package
// variable, with the same race and the same lock.  It is a field of emitLayout
// now, because it is switched on by the same swap as the layout it depends on
// and has exactly the same lifetime.)
//
// Forcing it writes THIS COMPILE's layout, not a package variable -- a
// concurrent render of another script is unaffected, which is the whole reason
// emitLayout exists -- but it is still a write to state the tree being printed
// reads, so it is restored by defer: a panic inside String() on a malformed
// AST (and locate calls this on trees already known to be malformed) must not
// leave the compile stuck in line-debug mode.
//
// formatMu is still taken, for emitGlobalInit and nothing else; see the
// comment on that variable.  bytes(), not String(), because Script.Bytes takes
// the same lock and would deadlock.
func FormatAttributed(s *Script) string {
	if s == nil {
		return ""
	}
	formatMu.Lock()
	defer formatMu.Unlock()
	if lex := s.yy.lex; lex != nil {
		saved := lex.layout
		lex.layout = emitLayout{indent: "", newline: "\n", space: "\n", lineDebug: true}
		defer func() { lex.layout = saved }()
	}
	return string(s.bytes())
}

// lineTag returns the `#path`/`#line` directive block that must precede a node
// so a re-parse reports the node at its original source location, or "" for a
// node that has no source position to report.
//
// The emitted line number is origin-1 on purpose: the lexer treats `#line N`
// (on its own line) as naming the FOLLOWING physical line, so the node's token
// -- which sits on the next line -- lands on N+1.  Each directive starts on a
// fresh line because the lexer only recognizes `#` as a directive at the start
// of a line.
//
// "No source position" means line <= 0, not just line 0.  A synthesized node
// carries line 0, but initScope stamps every symbol it manufactures in Go --
// notably the builtinConstants (SEPARATOR and friends) -- with the pseudo-
// position `~`:-1, and constant substitution can plant such a node in the
// emitted text.  Subtracting one from that yields `#line -2`, which the lexer
// rejects with E6004; the attribution re-parse then reported ITS OWN complaint
// about a directive it had just written, at a bogus position, in place of the
// real diagnostic.  A line that is not positive is not a source line, so no
// directive is emitted and the node inherits the enclosing tag.
func lineTag(n Node) string {
	yy := n.YY()
	if yy.line <= 0 {
		return ""
	}
	nl := layoutOf(n).newline
	return fmt.Sprintf("%s#path %q%s#line %d%s",
		nl, yy.file, nl, yy.line-1, nl)
}
