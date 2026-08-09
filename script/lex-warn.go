package script

import "fmt"

// This file holds the two halves of "a warning the author has already answered
// should stop asking": the #pragma no-warn region machinery, and the lint for
// raw control bytes inside string literals that is its first heavy user.

// warnRegion is one `#pragma no-warn` ... `#pragma -no-warn` span, in lines of
// the file that opened it.  end == 0 means the region was never closed and runs
// to the end of that file.
type warnRegion struct {
	start int
	end   int
}

// noWarnOpen and noWarnClose implement `#pragma no-warn` and its `-` form.
//
// The pragma is POSITIONAL, unlike every other one in the table: `no-warn` says
// "not about this code", so where it appears is the whole point.  x.pragmas
// still records it, because pragma() sets that map for everything, but nothing
// reads the flag -- warnSuppressed reads the regions instead.
//
// Before lexing starts there is no position to record, so a `no-warn` handed in
// from the command line (--pragma no-warn) becomes the whole-compile form.
func (x *yyLex) noWarnOpen() {
	if !x.lexStarted {
		x.warnAll = true
		return
	}
	if x.warnOff == nil {
		x.warnOff = map[string][]warnRegion{}
	}
	x.warnOff[x.path] = append(x.warnOff[x.path], warnRegion{start: x.line})
}

func (x *yyLex) noWarnClose() {
	if !x.lexStarted {
		x.warnAll = false
		return
	}
	r := x.warnOff[x.path]
	// Close the innermost open region.  A `-no-warn` with nothing open is not
	// an error: it is what a file gets when it closes a region an #include
	// opened, and refusing it would make the two files' pragmas a matched pair
	// the author has no way to see.
	for i := len(r) - 1; i >= 0; i-- {
		if r[i].end == 0 {
			r[i].end = x.line
			return
		}
	}
}

// warnSuppressed reports whether a diagnostic about file:line is inside a
// `#pragma no-warn` region.
//
// It governs the warnings the compiler RAISES about the author's program -- the
// ones they may have already considered and decided to keep.  It deliberately
// does not govern W9201, the text of the author's own $warn: silencing a
// warning someone asked for is not suppression, it is losing it.
func (x *yyLex) warnSuppressed(file string, line int) bool {
	if x == nil {
		return false
	}
	if x.warnAll {
		return true
	}
	for _, r := range x.warnOff[file] {
		if line >= r.start && (r.end == 0 || line <= r.end) {
			return true
		}
	}
	return false
}

// ctlKey names one invisible byte in one file.  A raw control byte used on
// purpose is used a LOT -- the separator idiom in the corpus runs to 76 in a
// single script -- so the warning is collapsed to one line per file per byte
// value, with the count on it.  The count is what tells an author which of the
// two cases they are in: 1 is a paste, 76 is a design.
type ctlKey struct {
	file    string
	b       byte
	escaped bool // a backslash preceded it in the source (U3)
}

type ctlSite struct {
	line  int // where the first one was
	count int
}

// noteControlByte records a raw C0 control byte or DEL read from inside a
// string literal.  b is the byte as the lexer read it, escaped says a backslash
// came immediately before it.
//
// Second Life accepts every one of these and hands them back unchanged --
// measured in world 2026-08-05, "A\x01B", "A\x0fB", "A\x1bB" and "A\x7fB" all
// round-trip through llStringToBase64 byte for byte -- so this is a warning and
// must never become a refusal.  What it costs the author is not correctness but
// sight: the byte shows as nothing in every editor, and one 0x14 hiding in a
// string cost this project a review and a day.
//
// Tab and newline are exempt: getString rewrites them to \t and \n, they are
// what a multi-line literal is made of, and nobody pastes one by accident.  CR
// is NOT exempt any more.  It used to be unreachable -- NormalizeLineEndings
// folded every one in the source buffer to a '\n' before the lexer started --
// and that fold WAS the C56 miscompile: SL keeps the byte (measured in world
// 2026-08-09), so the lexer keeps it now and hands it here.  It earns the
// warning on exactly the ground the warning exists for: it shows as nothing in
// an editor, and a CR inside a literal is far more often a Windows-edited file
// than a decision.  NUL is not reachable: the lexer reads 0 as end of input, so
// a NUL inside a literal is already the "unterminated string" error.
func (x *yyLex) noteControlByte(b int, escaped bool) {
	if b == 0 || b == '\t' || b == '\n' {
		return
	}
	if b >= 0x20 && b != 0x7f {
		return
	}
	// Internal sources ($-prefixed paths, the same test standard() makes) are
	// not the author's to fix: the definitions' NOTECARD_NAK is literally a raw
	// 0x15, and warning about it would put a line on EVERY compile that no user
	// could act on.
	if len(x.path) > 0 && x.path[0] == '$' {
		return
	}
	if x.warnSuppressed(x.path, x.line) {
		return
	}
	k := ctlKey{file: x.path, b: byte(b), escaped: escaped}
	if s := x.ctlSeen[k]; s != nil {
		s.count++
		return
	}
	if x.ctlSeen == nil {
		x.ctlSeen = map[ctlKey]*ctlSite{}
	}
	x.ctlSeen[k] = &ctlSite{line: x.line, count: 1}
	x.ctlOrder = append(x.ctlOrder, k)
}

// flushControlBytes turns what noteControlByte collected into warnings.  It runs
// once, after lexing, because the count in the message is not known until the
// file has been read to the end.
func (x *yyLex) flushControlBytes() {
	for _, k := range x.ctlOrder {
		s := x.ctlSeen[k]
		more := ""
		if s.count > 1 {
			more = fmt.Sprintf(" (%d in this file, first here)", s.count)
		}
		if k.escaped {
			x.Warnf(W9206, "%s:%d: string literal holds a backslash before a raw 0x%02X (%s) byte%s -- "+
				"Second Life drops the backslash and keeps the byte; write $char(%d) instead, or "+
				"bracket the code with #pragma no-warn / #pragma -no-warn to keep it as it is",
				k.file, s.line, k.b, ctlName(k.b), more, k.b)
			continue
		}
		x.Warnf(W9205, "%s:%d: string literal holds a raw 0x%02X (%s) byte%s -- it is invisible in an "+
			"editor; write $char(%d) instead, or bracket the code with #pragma no-warn / "+
			"#pragma -no-warn to keep it as it is",
			k.file, s.line, k.b, ctlName(k.b), more, k.b)
	}
	x.ctlSeen, x.ctlOrder = nil, nil
}

// ctlNames are the ASCII names of the C0 controls, indexed by value.
var ctlNames = [0x20]string{
	"NUL", "SOH", "STX", "ETX", "EOT", "ENQ", "ACK", "BEL",
	"BS", "HT", "LF", "VT", "FF", "CR", "SO", "SI",
	"DLE", "DC1", "DC2", "DC3", "DC4", "NAK", "SYN", "ETB",
	"CAN", "EM", "SUB", "ESC", "FS", "GS", "RS", "US",
}

// ctlName spells a control byte the way a hex dump legend does, so that an
// author who pasted one has a term to search for.
func ctlName(b byte) string {
	if b < 0x20 {
		return ctlNames[b]
	}
	if b == 0x7f {
		return "DEL"
	}
	return "?"
}
