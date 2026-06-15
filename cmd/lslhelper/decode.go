package main

import (
	"strings"

	"github.com/quark-idlemind/elsl/code"
	"github.com/quark-idlemind/elsl/script"
)

// magicMarker is the opt-in comment marker.  It is fixed (not configurable)
// because it must match lslparse's lexer, which treats "//@" at the start of a
// line as a MAGIC token (see script/lex.go); a divergent value here would make
// the helper and lslparse disagree about which scripts are enhanced.
const magicMarker = "//@"

// decodePipeline recovers the original eLSL from the bytes of a viewer temp
// file and reports whether the script is "enhanced" (should be transformed by
// lslparse rather than passed through verbatim).
//
// The two decode steps are each pass-through on input they do not recognize,
// so the call is always safe:
//
//  1. code.Decode peels the obfuscated "//64..." upload form (base64 + AES +
//     zlib); on any other input it returns the bytes unchanged.
//  2. script.DecodeData peels the "//##-- Start ... End" comment wrapper and
//     strips the "// " line prefix; on unwrapped input it passes through.
//
// A script counts as enhanced if it was wrapped by lslparse (so it round-trips
// after a failed compile) or its source carries the opt-in magic marker.
func decodePipeline(fileData []byte, magic string) (elsl []byte, enhanced bool) {
	decoded, _ := code.Decode(fileData)
	elsl, wrapped := script.DecodeData(decoded)
	enhanced = wrapped || hasMagic(elsl, magic)
	return elsl, enhanced
}

// hasMagic reports whether any line of data, after leading whitespace, begins
// with the marker.  An empty marker never matches.
func hasMagic(data []byte, marker string) bool {
	if marker == "" {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), marker) {
			return true
		}
	}
	return false
}

// firstLineHasMagic reports whether the first line of data, after leading
// whitespace, begins with the marker.  An empty marker never matches.
func firstLineHasMagic(data []byte, marker string) bool {
	if marker == "" {
		return false
	}
	line, _, _ := strings.Cut(string(data), "\n")
	return strings.HasPrefix(strings.TrimLeft(line, " \t"), marker)
}
