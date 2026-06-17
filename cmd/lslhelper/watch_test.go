package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newTestWatcher(t *testing.T, transform bool) (*watcher, string, string) {
	t.Helper()
	dir := t.TempDir()
	scratch := filepath.Join(dir, "s.elsl")
	viewer := filepath.Join(dir, "v.lsl")
	if err := os.WriteFile(viewer, []byte("seed"), 0644); err != nil {
		t.Fatal(err)
	}
	w := &watcher{
		cfg:       &Config{Poll: 10 * time.Millisecond},
		scratch:   scratch,
		viewer:    viewer,
		name:      "S",
		transform: transform,
		log:       log.New(io.Discard, "", 0),
	}
	return w, scratch, viewer
}

func TestProcessTransform(t *testing.T) {
	saved := runLSLParse
	runLSLParse = func(data []byte, flags ...string) ([]byte, error) {
		return append([]byte("ENC:"), data...), nil
	}
	defer func() { runLSLParse = saved }()

	w, scratch, viewer := newTestWatcher(t, true)
	if err := os.WriteFile(scratch, []byte("body"), 0644); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()

	got, _ := os.ReadFile(viewer)
	if string(got) != "ENC:body" {
		t.Errorf("viewer = %q, want %q", got, "ENC:body")
	}
}

func TestProcessPassthrough(t *testing.T) {
	w, scratch, viewer := newTestWatcher(t, false)
	if err := os.WriteFile(scratch, []byte("verbatim"), 0644); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()

	got, _ := os.ReadFile(viewer)
	if string(got) != "verbatim" {
		t.Errorf("viewer = %q, want %q", got, "verbatim")
	}
}

func TestProcessSkipsOnLSLParseFailure(t *testing.T) {
	saved := runLSLParse
	runLSLParse = func(data []byte, flags ...string) ([]byte, error) {
		return []byte("Failed: boom"), os.ErrNotExist
	}
	defer func() { runLSLParse = saved }()

	w, scratch, viewer := newTestWatcher(t, true)
	if err := os.WriteFile(scratch, []byte("body"), 0644); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()

	// The viewer file must be left untouched (still the seed), never the
	// "Failed:" block, so the last recoverable upload is preserved.
	got, _ := os.ReadFile(viewer)
	if string(got) != "seed" {
		t.Errorf("viewer = %q, want it left as %q", got, "seed")
	}
}

func TestProcessAdoptsMagicMidSession(t *testing.T) {
	saved := runLSLParse
	runLSLParse = func(data []byte, flags ...string) ([]byte, error) {
		return append([]byte("ENC:"), data...), nil
	}
	defer func() { runLSLParse = saved }()

	// Started without the magic marker (passthrough).
	w, scratch, viewer := newTestWatcher(t, false)
	if err := os.WriteFile(scratch, []byte("body"), 0644); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()
	got, _ := os.ReadFile(viewer)
	if string(got) != "body" {
		t.Errorf("viewer = %q, want %q (passthrough)", got, "body")
	}

	// Adding the marker to the first line on a later save switches to
	// transform mode for that save, even though w.transform is still false.
	future := time.Now().Add(time.Second)
	if err := os.WriteFile(scratch, []byte("//@ pre:\nbody"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(scratch, future, future); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()
	got, _ = os.ReadFile(viewer)
	if string(got) != "ENC://@ pre:\nbody" {
		t.Errorf("viewer = %q, want %q (transform)", got, "ENC://@ pre:\nbody")
	}
}

func TestProcessLibVetoesTransform(t *testing.T) {
	saved := runLSLParse
	runLSLParse = func(data []byte, flags ...string) ([]byte, error) {
		return append([]byte("ENC:"), data...), nil
	}
	defer func() { runLSLParse = saved }()

	// Started in transform mode, but a "//@ lib" directive marks the script as
	// a library: the save is copied verbatim, never run through lslparse.
	w, scratch, viewer := newTestWatcher(t, true)
	if err := os.WriteFile(scratch, []byte("//@ lib: util/Math\ndefault{}"), 0644); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()

	got, _ := os.ReadFile(viewer)
	if want := "//@ lib: util/Math\ndefault{}"; string(got) != want {
		t.Errorf("viewer = %q, want %q (lib passthrough)", got, want)
	}
}

func TestProcessUsesDeclaredName(t *testing.T) {
	var gotFlags []string
	saved := runLSLParse
	runLSLParse = func(data []byte, flags ...string) ([]byte, error) {
		gotFlags = flags
		return data, nil
	}
	defer func() { runLSLParse = saved }()

	w, scratch, _ := newTestWatcher(t, true) // startup name is "S"
	if err := os.WriteFile(scratch, []byte("//@ path: Declared\ndefault{}"), 0644); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()

	// The directive in the edited content overrides the startup name.
	var path string
	for i, f := range gotFlags {
		if f == "--path" && i+1 < len(gotFlags) {
			path = gotFlags[i+1]
		}
	}
	if path != "Declared" {
		t.Errorf("--path = %q, want %q", path, "Declared")
	}
}

func TestProcessHashGuard(t *testing.T) {
	var calls int
	saved := runLSLParse
	runLSLParse = func(data []byte, flags ...string) ([]byte, error) {
		calls++
		return data, nil
	}
	defer func() { runLSLParse = saved }()

	w, scratch, _ := newTestWatcher(t, true)
	if err := os.WriteFile(scratch, []byte("body"), 0644); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()
	// Rewrite identical content with a bumped mtime; the hash guard must
	// prevent a second encode.
	future := time.Now().Add(time.Second)
	if err := os.Chtimes(scratch, future, future); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()
	if calls != 1 {
		t.Errorf("runLSLParse called %d times, want 1 (hash guard)", calls)
	}
}
