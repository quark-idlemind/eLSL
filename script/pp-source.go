package script

import (
	"fmt"
	"io"
	"strings"
)

// --pp (#pragma pretty-print) prints the PARSED program, and the parser never
// sees a directive: the lexer acts on every `#` line and hands on only what is
// left.  Two consequences follow, and this file handles both (P3).
//
//   - The `#pragma` lines a file gives change what the compiler DOES with it
//     (auto-inline, escapes, the opt-in optimizer passes...).  They are
//     recorded as they are read and written back at the top of the --pp
//     output, so that `elslc --pp f.elsl > g.elsl; elslc g.elsl` compiles the
//     program `elslc f.elsl` does.  See recordSourcePragma for which.
//
//   - The other directives are NOT written back: #include text arrives
//     inlined, a #define arrives substituted, an #ifdef arrives as the branch
//     it chose, a #repeat arrives expanded.  For a script that is still the
//     same program, but it is no longer the same source, and it used to be
//     lost without a word.  Each kind is now noted as it happens and reported
//     once, as a warning, by warnPPLost.  Writing the directives back would
//     need a lexer mode that does not evaluate them, which is what a HEADER
//     needs; --pp is scoped to scripts (maintainer, 2026-08-13).

// ppLostKinds is the set of preprocessor features whose effect a --pp output
// has baked in; see warnPPLost.
type ppLostKinds uint8

const (
	ppInclude      ppLostKinds = 1 << iota // #include or #import
	ppDefine                               // a #define (or -D) macro was substituted
	ppConditional                          // #ifdef / #ifndef / #else / #endif
	ppRepeat                               // #repeat ... #endrepeat
	ppMovedEscapes                         // #pragma [-]escapes after code; see recordSourcePragma
)

// internalPath reports whether path names one of the compiler's own built-in
// sources ("$internal constants$" and friends) rather than text the user wrote.
func internalPath(path string) bool {
	return strings.HasPrefix(path, "$")
}

// notePP records that the preprocessor used kind on the user's text.  A
// directive in a built-in source is the compiler's own business.
func (x *yyLex) notePP(kind ppLostKinds) {
	if internalPath(x.path) {
		return
	}
	x.ppLost |= kind
}

// recordSourcePragma notes one word of a `#pragma` line for --pp to write back.
//
// The rule is "every pragma the SOURCE gave, in the order it gave them" -- the
// file and anything it includes, since an included file's code is in the
// output too.  A pragma given by -P (or an .elslrc, which is the same thing)
// is not recorded: it is not part of the source, it applies to the --pp
// output exactly as it did to the input when it is given again, and baking it
// in would make the output compile differently under a different .elslrc.
// Source order is stable and is the only order that keeps an enable and a
// later disable of the same pragma meaning what they meant.
//
// Report-only pragmas (show-*, print-*, provenance, verify-*) ARE written back.
// They change nothing about the program, but the author asked for them in the
// file, and leaving them out would make the recompile's output differ in its
// report comments for no reason.
//
// Two are left out:
//
//   - pretty-print, either way round.  Writing it back would make the output
//     pretty-print itself instead of compiling, forever; it also keeps the
//     verify-output re-check of --pp text from being a --pp compile (see
//     ppOutput).
//   - no-warn, either way round.  It is POSITIONAL -- a region from one line to
//     another -- and at the top of the output a matched pair would cover
//     nothing while a lone one would cover the whole file.  Dropping it can
//     only make the recompile warn MORE, never hide a warning the author did not
//     silence.
//
// Every other pragma applies from where it appears to the end of the file, and
// all but one are read either for the whole compile (the optimizer pragmas) or
// in a way the printer makes position-independent (`enhanced` and `$name`:
// the output always spells the `$` form).  The exception is `escapes`, which
// changes how the LEXER reads a string literal: moved to the top, it would also
// govern the literals written before it.  That case is noted for warnPPLost
// rather than guessed at.
func (x *yyLex) recordSourcePragma(pragma string) {
	if internalPath(x.path) {
		return
	}
	switch pragma {
	case "", "-", "pretty-print", "-pretty-print", "no-warn", "-no-warn":
		return
	case "escapes", "-escapes":
		if x.codeSeen {
			x.ppLost |= ppMovedEscapes
		}
	}
	x.srcPragmas = append(x.srcPragmas, pragma)
}

// writeSourcePragmas writes the recorded source pragmas, one `#pragma` line
// each, ahead of the rest of a --pp rendering.
func (x *yyLex) writeSourcePragmas(w io.Writer, nl string) {
	for _, p := range x.srcPragmas {
		fmt.Fprintf(w, "#pragma %s%s", p, nl)
	}
}

// warnPPLost reports, once per kind, each preprocessor effect a --pp output has
// baked in.  One warning per kind and not per line: the news is that the output
// is not the same SOURCE, and the first #define tells the author that as well
// as the fiftieth would.
func (x *yyLex) warnPPLost() {
	if x.ppLost&ppInclude != 0 {
		x.Warnf(W9209, "--pp: #include / #import is not written back; the included text is inlined in the output")
	}
	if x.ppLost&ppDefine != 0 {
		x.Warnf(W9210, "--pp: #define is not written back; each macro is substituted in the output")
	}
	if x.ppLost&ppConditional != 0 {
		x.Warnf(W9211, "--pp: #ifdef / #ifndef / #else / #endif is not written back; the output keeps only the branch that was chosen")
	}
	if x.ppLost&ppRepeat != 0 {
		x.Warnf(W9212, "--pp: #repeat is not written back; the output holds the repeated text")
	}
	if x.ppLost&ppMovedEscapes != 0 {
		x.Warnf(W9213, "--pp: #pragma escapes follows code, and is written at the top of the output, "+
			"where it also governs the string literals before it")
	}
}
