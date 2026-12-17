// Package paths locates the per-user directories eLSL keeps its configuration,
// cache and saved data in.
//
// Each lookup honors the corresponding XDG environment variable and otherwise
// falls back to the conventional location under the home directory.  Within
// that base the directory is named "elsl".  The pre-rename "lslparse"
// directory is no longer looked at (dropped 2026-12-16); a user who still has
// one moves it to "elsl".
package paths

import (
	"os"
	"os/user"
	"path/filepath"
)

// dirName is the per-user directory name.
const dirName = "elsl"

// Home is the user's home directory, $HOME if it is set and the OS's idea of
// it otherwise.
func Home() string {
	if h := os.Getenv("HOME"); h != "" {
		return h
	}
	if u, err := user.Current(); err == nil {
		return u.HomeDir
	}
	return ""
}

// Config is the configuration directory, $XDG_CONFIG_HOME/elsl or ~/.config/elsl.
func Config() string {
	return sub("XDG_CONFIG_HOME", ".config")
}

// Cache is the cache directory, $XDG_CACHE_HOME/elsl or ~/.cache/elsl.
func Cache() string {
	return sub("XDG_CACHE_HOME", ".cache")
}

// Data is the data directory, $XDG_DATA_HOME/elsl or ~/.local/share/elsl.
func Data() string {
	return sub("XDG_DATA_HOME", ".local", "share")
}

// sub returns base/elsl, where base is $env when set and ~/rel... otherwise.
func sub(env string, rel ...string) string {
	base := os.Getenv(env)
	if base == "" {
		base = filepath.Join(append([]string{Home()}, rel...)...)
	}
	return filepath.Join(base, dirName)
}
