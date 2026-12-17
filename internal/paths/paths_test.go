package paths

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSubIgnoresOld covers the rule: the "elsl" directory is used whether or
// not it exists, and a pre-rename "lslparse" directory beside it is ignored
// (the fallback to it was dropped 2026-12-16).
func TestSubIgnoresOld(t *testing.T) {
	for _, tt := range []struct {
		name             string
		makeNew, makeOld bool
	}{
		{name: "neither exists"},
		{name: "only new exists", makeNew: true},
		{name: "only old exists", makeOld: true},
		{name: "both exist", makeNew: true, makeOld: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			base := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", base)
			if tt.makeNew {
				mkdir(t, filepath.Join(base, "elsl"))
			}
			if tt.makeOld {
				mkdir(t, filepath.Join(base, "lslparse"))
			}
			if got, want := Config(), filepath.Join(base, "elsl"); got != want {
				t.Errorf("Config() = %q, want %q", got, want)
			}
		})
	}
}

// TestDataFallsBackToHome checks the non-XDG branch, where the base is built
// from the home directory instead of an environment variable.
func TestDataFallsBackToHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", "")
	if got, want := Data(), filepath.Join(home, ".local", "share", "elsl"); got != want {
		t.Errorf("Data() = %q, want %q", got, want)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatal(err)
	}
}
