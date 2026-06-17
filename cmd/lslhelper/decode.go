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

// magicDirective reports whether line (after leading whitespace) is a
// "<marker> ..." directive and, if so, returns the text after the marker with
// surrounding spaces trimmed (e.g. "path: project/Greeter" or "lib").  An empty
// marker never matches.
func magicDirective(line, marker string) (rest string, ok bool) {
	s := strings.TrimLeft(line, " \t")
	if marker == "" || !strings.HasPrefix(s, marker) {
		return "", false
	}
	return strings.TrimSpace(s[len(marker):]), true
}

// hasLib reports whether any line carries a "<marker> lib" directive, which
// marks the script as a library: passed through verbatim, never transformed by
// lslparse, even under --always.  The path after "lib:" is optional and only
// names the script (see declaredName); "lib" alone is enough to opt out.
func hasLib(data []byte, marker string) bool {
	for _, line := range strings.Split(string(data), "\n") {
		rest, ok := magicDirective(line, marker)
		if ok && isLibDirective(rest) {
			return true
		}
	}
	return false
}

// isLibDirective reports whether the text after the marker is a "lib" directive
// ("lib" alone or "lib: NAME").
func isLibDirective(rest string) bool {
	return rest == "lib" || strings.HasPrefix(rest, "lib:")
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
