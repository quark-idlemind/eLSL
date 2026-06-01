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
