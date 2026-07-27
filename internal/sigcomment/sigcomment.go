// Package sigcomment defines the signature comment, a reserved comment form
// for tool-generated metadata that is ABOUT a script rather than part of it.
//
// elslc writes its build provenance this way (see cmd/elslc/buildinfo.go):
//
//	//:: elslc built 2026-07-27 16:16:54 CDT from b93b8ea (clean)
//	//:: compiled 2026-07-27 16:16:54 CDT
//
// Such a line carries a timestamp, so it differs between two compiles of
// identical source.  The rule that follows: a signature comment travels with
// the script to the DEVELOPER, and is dropped from anything that ARCHIVES or
// COMPARES it.
//
// Concretely -- elslhelper writes the full text, stamp and all, to the viewer's
// temp file, which is where a developer looks to see when it was last written;
// internal/store strips signature comments from everything it keeps, so
// objects/ deduplicates on code alone and mirror/ is not churned by a recompile
// that changed nothing.  Anything else deciding whether two outputs are "the
// same script" (change detection, a diff) should strip them for the same
// reason.
//
// The prefix is RESERVED: eLSL will not emit an ordinary comment starting with
// it, and a script should not use it for its own comments, because tools are
// entitled to discard these lines.
package sigcomment

import "bytes"

// Prefix introduces a signature comment.  It is a valid LSL comment, so a
// signature line is harmless if it does reach the viewer.
const Prefix = "//::"

var prefix = []byte(Prefix)
var newline = []byte("\n")

// Strip removes every signature-comment line from content, leaving everything
// else byte-for-byte unchanged.  A line qualifies when its first non-blank
// characters are Prefix, so an indented signature is stripped too.
//
// Strip does not modify content; it returns content itself when there is
// nothing to remove, so the common case costs one scan and no allocation.
func Strip(content []byte) []byte {
	if !bytes.Contains(content, prefix) {
		return content
	}
	lines := bytes.Split(content, newline)
	keep := lines[:0] // filters the [][]byte from Split; content is untouched
	for _, line := range lines {
		if bytes.HasPrefix(bytes.TrimLeft(line, " \t"), prefix) {
			continue
		}
		keep = append(keep, line)
	}
	return bytes.Join(keep, newline)
}
