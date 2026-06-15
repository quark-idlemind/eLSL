// Package lslconfig holds small configuration helpers shared by lslhelper and
// lslimport: locating the helper config file, expanding paths, and reducing a
// "save" option into the set of content types to retain.
package lslconfig

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/quark-idlemind/elsl/script"
)

// ConfigPath returns the default helper config file, honoring
// $LSL_HELPER_CONFIG and otherwise using $XDG_CONFIG_HOME/lslparse/helper.conf
// (falling back to ~/.config/...).
func ConfigPath() string {
	if p := os.Getenv("LSL_HELPER_CONFIG"); p != "" {
		return ExpandPath(p)
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(script.Home, ".config")
	}
	return filepath.Join(base, "lslparse", "helper.conf")
}

// ScanArg returns the value of --name / --name=VALUE / -name from argv, or ""
// if absent.  The options package's Flags reader applies a file's contents
// only when set before command-line parsing, so callers must find --config in
// argv themselves rather than letting getopt resolve it.
func ScanArg(argv []string, name string) string {
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		for _, pfx := range []string{"--" + name, "-" + name} {
			if a == pfx {
				if i+1 < len(argv) {
					return argv[i+1]
				}
				return ""
			}
			if strings.HasPrefix(a, pfx+"=") {
				return a[len(pfx)+1:]
			}
		}
	}
	return ""
}

// FirstNonEmpty returns the first non-empty string in vs, or "".
func FirstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// SplitFlags splits a "flags" value on commas or whitespace.
func SplitFlags(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
}

// ParseSave normalizes a "save" value into the set of content types to retain.
// Recognized tokens are "lsl", "elsl", "both" (= lsl+elsl), and "none"/empty
// (= nothing); unknown tokens are reported and ignored.
func ParseSave(s string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for _, t := range SplitFlags(s) {
		switch strings.ToLower(t) {
		case "both":
			add("elsl")
			add("lsl")
		case "none", "":
		case "lsl", "elsl":
			add(strings.ToLower(t))
		default:
			fmt.Fprintf(os.Stderr, "ignoring unknown save type %q\n", t)
		}
	}
	return out
}

// NormalizeSave reduces the raw --save values (each possibly a comma- or
// space-separated list, repeatable on the command line) to the deduplicated
// content set.
func NormalizeSave(in []string) []string {
	return ParseSave(strings.Join(in, ","))
}

// DefaultDataDir is $XDG_DATA_HOME/lslparse, falling back to
// ~/.local/share/lslparse.
func DefaultDataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "lslparse")
	}
	return filepath.Join(script.Home, ".local", "share", "lslparse")
}

// ExpandPath expands a leading "~" and any $VARS in a path.
func ExpandPath(p string) string {
	if p == "" {
		return p
	}
	if p == "~" {
		return script.Home
	}
	if strings.HasPrefix(p, "~/") {
		p = filepath.Join(script.Home, p[2:])
	}
	return os.ExpandEnv(p)
}
