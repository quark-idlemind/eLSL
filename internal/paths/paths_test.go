package paths

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSubPrefersNew covers the whole rule: the new "elsl" directory is used
// whether or not it exists, except when it does not and the old "lslparse" one
// does.
func TestSubPrefersNew(t *testing.T) {
	for _, tt := range []struct {
		name             string
		makeNew, makeOld bool
		want             string
	}{
		{name: "neither exists", want: "elsl"},
		{name: "only new exists", makeNew: true, want: "elsl"},
		{name: "only old exists", makeOld: true, want: "lslparse"},
		{name: "both exist", makeNew: true, makeOld: true, want: "elsl"},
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
			if got, want := Config(), filepath.Join(base, tt.want); got != want {
				t.Errorf("Config() = %q, want %q", got, want)
			}
		})
	}
}

// TestSubIgnoresOldFile checks that the fallback needs a directory: a plain
// file named "lslparse" is not somewhere to keep a config in.
func TestSubIgnoresOldFile(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", base)
	if err := os.WriteFile(filepath.Join(base, "lslparse"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if got, want := Cache(), filepath.Join(base, "elsl"); got != want {
		t.Errorf("Cache() = %q, want %q", got, want)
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

	mkdir(t, filepath.Join(home, ".local", "share", "lslparse"))
	if got, want := Data(), filepath.Join(home, ".local", "share", "lslparse"); got != want {
		t.Errorf("Data() with only the old directory = %q, want %q", got, want)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatal(err)
	}
}
