// Package paths locates the per-user directories eLSL keeps its configuration,
// cache and saved data in.
//
// Each lookup honors the corresponding XDG environment variable and otherwise
// falls back to the conventional location under the home directory.  Within
// that base the new directory name is "elsl", but when it does not exist and
// the old "lslparse" directory does, the old one is returned: the tools were
// renamed with files already on disk, and it is the user's job to migrate them,
// not the tools' job to move them.  Once the new directory exists it always
// wins, so migrating is a matter of moving the directory and nothing else.
package paths

import (
	"os"
	"os/user"
	"path/filepath"
)

// dirName is the current per-user directory name; oldDirName is the one used
// before the rename (see NAMING.md).
const (
	dirName    = "elsl"
	oldDirName = "lslparse"
)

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

// sub returns base/elsl, where base is $env when set and ~/rel... otherwise,
// falling back to base/lslparse when only the old directory exists.
func sub(env string, rel ...string) string {
	base := os.Getenv(env)
	if base == "" {
		base = filepath.Join(append([]string{Home()}, rel...)...)
	}
	dir := filepath.Join(base, dirName)
	if _, err := os.Stat(dir); err != nil {
		if old := filepath.Join(base, oldDirName); isDir(old) {
			return old
		}
	}
	return dir
}

func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}
