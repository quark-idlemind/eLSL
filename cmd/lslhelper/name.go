package main

import (
	"path/filepath"
	"strings"
)

// scriptName extracts the Second Life script name from the viewer's temporary
// file name, which looks like:
//
//	.../T/sl_script_<SCRIPT NAME>_<RANDOM_HEX>.lsl
//
// It returns "" when the name does not match that layout, in which case the
// caller omits --path (it only affects diagnostics, so a miss is harmless).
// A trailing all-hex "_<hex>" segment is treated as the random suffix; any
// underscores within the script name itself are preserved.
func scriptName(path string) string {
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
