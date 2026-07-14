package main

import (
	"path/filepath"
	"regexp"
	"strings"
)

// resolveName decides the script's name (used for --path and the scratch file
// name).  A name the source declares for itself wins; otherwise it is derived
// from the viewer's temp file name and, if pathSep is set, split into
// directories on pathSep (Section 4.2-style "//@ path:" names can already
// contain "/" directly and are left alone).  declared reports which source
// won: a declared name is preserved exactly when stored (store.Record's exact
// flag).  Returns "" when nothing can be determined, in which case the caller
// omits --path (it only affects diagnostics, so a miss is harmless).
func resolveName(elsl []byte, viewerPath, magic, nameRegex, pathSep string) (name string, declared bool) {
	if n := declaredName(elsl, magic); n != "" {
		return n, true
	}
	return applyPathSep(scriptName(viewerPath, nameRegex), pathSep), false
}

// applyPathSep splits name into "/"-separated path components on each
// occurrence of sep, trimming surrounding spaces from every component (so
// "a ; file" becomes "a/file"), and rejoins them with "/".  An empty sep
// disables the feature and returns name unchanged.
func applyPathSep(name, sep string) string {
	if sep == "" {
		return name
	}
	parts := strings.Split(name, sep)
	for i, p := range parts {
		parts[i] = strings.TrimSpace(p)
	}
	return strings.Join(parts, "/")
}

// declaredName returns a name the source declares via a "<magic> path: NAME" or
// "<magic> lib: NAME" directive line, or "" if none.  NAME may be quoted (to
// allow spaces) and may contain '/' (e.g. "project/main.lsl").  The two
// directives name the script identically; "lib" additionally suppresses the
// lslparse transform (see hasLib) and may omit the name entirely.  lslparse
// preserves "//@" lines as comments, so the directive survives a round trip;
// the helper reads it here directly from the eLSL.
func declaredName(elsl []byte, magic string) string {
	for _, line := range strings.Split(string(elsl), "\n") {
		rest, ok := magicDirective(line, magic)
		if !ok {
			continue
		}
		for _, key := range []string{"path:", "lib:"} {
			if !strings.HasPrefix(rest, key) {
				continue
			}
			v := strings.TrimSpace(rest[len(key):])
			v = strings.Trim(v, `"'`)
			if v != "" {
				return v
			}
		}
	}
	return ""
}

// scriptName extracts the script name from the viewer's temporary file name,
// which by default looks like:
//
//	.../T/sl_script_<SCRIPT NAME>_<RANDOM_HEX>.lsl
//
// If pattern is non-empty it is used instead: the first capture group of the
// regular expression applied to the full path is the name (and a non-match
// yields ""), letting the user adapt to a future viewer naming change.  With
// no pattern, a trailing all-hex "_<hex>" segment is treated as the random
// suffix; underscores within the script name itself are preserved.
func scriptName(path, pattern string) string {
	if pattern != "" {
		re, err := regexp.Compile(pattern)
		if err != nil {
			return "" // invalid patterns are reported at config load
		}
		if m := re.FindStringSubmatch(path); len(m) > 1 {
			return m[1]
		}
		return ""
	}
	b := filepath.Base(path)
	b = strings.TrimSuffix(b, ".lsl")
	if !strings.HasPrefix(b, "sl_script_") {
		return ""
	}
	b = strings.TrimPrefix(b, "sl_script_")
	if i := strings.LastIndexByte(b, '_'); i >= 0 && i+1 < len(b) && isHex(b[i+1:]) {
		b = b[:i]
	}
	return b
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'f':
		case r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}
