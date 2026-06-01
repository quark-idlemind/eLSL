package script

import (
	"fmt"
	"strings"
)

// provMarker prefixes every provenance comment emitted under #pragma provenance.
// Defined once here so it is never hardcoded at a call site and can be changed
// in one place.
const provMarker = "//#"

// Provenance records where a generated line of code originated: the source file
// (empty for the main file), the 1-based line, the original function or event
// the line was written in, and -- for variable declarations -- the original
// identifier name.  Line-emitting AST nodes carry a []Provenance: normally one
// entry, but several when merge-vars folds multiple originals into one slot.
//
// This type lives outside types.go on purpose: the type-list and fake code
// generators read types.go and would otherwise register Provenance as an AST
// node (emitting YY/Parent/Clone methods that reference fields it does not
// have).  The []Provenance *field* lives on the nodes in types.go and is handled
// by adding "Provenance" to the generator's specials set.
type Provenance struct {
	File     string // include path; "" for the main file
	Line     int    // 1-based source line
	Function string // original function/event this node was written in
	Name     string // original identifier; "" except on variable declarations
}

// provComment renders the provenance comment for a node's []Provenance, or the
// empty string when the provenance pragma is off, the lexer is unavailable, or
// there is nothing to report.  The generated per-type ProvComment wrappers call
// it so String() methods can append it unconditionally without on/off checks.
func (lex *yyLex) provComment(p []Provenance) string {
	if lex == nil || !lex.pragmas["provenance"] || len(p) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(" ")
	b.WriteString(provMarker)
	for i, e := range p {
		if i == 0 {
			b.WriteString(" ")
		} else {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s:%d:%s", e.File, e.Line, e.Function)
		if e.Name != "" {
			fmt.Fprintf(&b, ":%s", e.Name)
		}
	}
	return b.String()
}

// InitProvenance stamps a one-entry Provenance slice onto every line-emitting
// node, recording where it originated in the source: file (empty for the main
// file), 1-based line, the enclosing function/event, and -- for variable
// declarations -- the declared name.  It runs after Translate and before
// Optimize (only under #pragma provenance), so the un-optimized tree is already
// annotated and later passes (Clone through inlining, merge-vars appends, other
// synthesizers) can carry or extend it.
func (s *Script) InitProvenance() {
	base := s.lexer.basePath
	s.Walk(SelfFirst, nil, func(n Node, chain []Node, _ int) bool {
		fn := enclosingFunc(n, chain)
		switch t := n.(type) {
		case *AStatement:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *Block:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *VariableDecl:
			t.Provenance = oneProv(base, &t.yy, fn, t.Name)
		case *If:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *While:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *For:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *Do:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *Return:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *Jump:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *Label:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *State:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *Function:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		case *Event:
			t.Provenance = oneProv(base, &t.yy, fn, "")
		}
		return true
	})
}

// enclosingFunc returns the name of the function or event a node was written
// in.  A *Function/*Event node names itself; any other node uses the nearest
// such ancestor; a node outside every function (a global or state header)
// returns "".
func enclosingFunc(n Node, chain []Node) string {
	if name, ok := funcName(n); ok {
		return name
	}
	for i := len(chain) - 1; i >= 0; i-- {
		if name, ok := funcName(chain[i]); ok {
			return name
		}
	}
	return ""
}

// funcName returns the name and true if n is a function or event handler.
func funcName(n Node) (string, bool) {
	switch t := n.(type) {
	case *Function:
		return t.Name, true
	case *Event:
		return t.Name, true
	}
	return "", false
}

// oneProv builds the single-entry slice for a node from its yy location, with
// File blanked when the node came from the main file.
func oneProv(base string, yy *yySymType, fn, name string) []Provenance {
	file := yy.file
	if file == base {
		file = ""
	}
	return []Provenance{{File: file, Line: yy.line, Function: fn, Name: name}}
}
