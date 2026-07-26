package main

import (
	"github.com/quark-idlemind/elsl/internal/store"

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

// TestProcessRerunsOnDepChange verifies that touching an included file -- one
// lslparse reported via a "//# depend:" line -- makes the watcher re-run even
// though the scratch file itself is unchanged, and that the marker never
// reaches the viewer.
func TestProcessRerunsOnDepChange(t *testing.T) {
	dir := t.TempDir()
	inc := filepath.Join(dir, "lib.h")
	if err := os.WriteFile(inc, []byte("integer v = 1;"), 0644); err != nil {
		t.Fatal(err)
	}

	var calls int
	saved := runLSLParse
	runLSLParse = func(data []byte, flags ...string) ([]byte, error) {
		calls++
		out := "//# depend: " + inc + "\nENC:" + string(data)
		return []byte(out), nil
	}
	defer func() { runLSLParse = saved }()

	w, scratch, viewer := newTestWatcher(t, true)
	if err := os.WriteFile(scratch, []byte("body"), 0644); err != nil {
		t.Fatal(err)
	}

	w.processIfChanged()
	if calls != 1 {
		t.Fatalf("first pass: runLSLParse called %d times, want 1", calls)
	}
	if got, _ := os.ReadFile(viewer); string(got) != "ENC:body" {
		t.Errorf("viewer = %q, want %q (depend marker must be stripped)", got, "ENC:body")
	}

	// Scratch is untouched; only the included file changes.  The hash guard
	// must not suppress the re-run.
	future := time.Now().Add(time.Second)
	if err := os.WriteFile(inc, []byte("integer v = 2;"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(inc, future, future); err != nil {
		t.Fatal(err)
	}
	w.processIfChanged()
	if calls != 2 {
		t.Fatalf("after dep change: runLSLParse called %d times, want 2", calls)
	}

	// Nothing changed since; no further re-run.
	w.processIfChanged()
	if calls != 2 {
		t.Errorf("steady state: runLSLParse called %d times, want 2", calls)
	}
}

// TestProcessElslRetention checks that the .elsl copy is recorded only for a
// real eLSL script (magic marker present and not a "//@ lib" library); plain
// and library scripts store just the .lsl entry, which already is the source.
func TestProcessElslRetention(t *testing.T) {
	saved := runLSLParse
	runLSLParse = func(data []byte, flags ...string) ([]byte, error) {
		return append([]byte("ENC:"), data...), nil
	}
	defer func() { runLSLParse = saved }()

	for _, tt := range []struct {
		label    string
		content  string
		wantElsl bool
	}{
		{"plain", "default{}", false},
		{"enhanced", "//@ pre:\ndefault{}", true},
		{"lib", "//@ lib\ndefault{}", false},
	} {
		w, scratch, _ := newTestWatcher(t, false)
		dataDir := t.TempDir()
		w.store = store.New(dataDir, []string{"elsl", "lsl"}, nil, true, false, w.log)
		if err := os.WriteFile(scratch, []byte(tt.content), 0644); err != nil {
			t.Fatal(err)
		}
		w.processIfChanged()

		if _, err := os.Stat(filepath.Join(dataDir, "mirror", "S.lsl")); err != nil {
			t.Errorf("%s: mirror/S.lsl missing: %v", tt.label, err)
		}
		_, err := os.Stat(filepath.Join(dataDir, "mirror", "S.elsl"))
		if gotElsl := err == nil; gotElsl != tt.wantElsl {
			t.Errorf("%s: mirror/S.elsl present = %v, want %v", tt.label, gotElsl, tt.wantElsl)
		}
	}
}
