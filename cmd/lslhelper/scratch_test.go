package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScratchPathDeterministic(t *testing.T) {
	a := scratchPath("Greeter", "/tmp/T/sl_script_Greeter_1a2b3c.lsl")
	b := scratchPath("Greeter", "/tmp/T/sl_script_Greeter_1a2b3c.lsl")
	if a != b {
		t.Fatalf("same script, same viewer file: %q != %q", a, b)
	}
	c := scratchPath("Greeter", "/tmp/T/sl_script_Greeter_9f8e7d.lsl")
	if a == c {
		t.Fatalf("different viewer files must not share a scratch path: %q", a)
	}
	if !strings.HasSuffix(a, ".elsl") || !strings.Contains(filepath.Base(a), "Greeter-") {
		t.Fatalf("scratch path %q does not carry name and .elsl suffix", a)
	}
}

func TestScratchPathFallbackAndSanitize(t *testing.T) {
	p := filepath.Base(scratchPath("", "/tmp/x.lsl"))
	if !strings.HasPrefix(p, "script-") {
		t.Fatalf("empty name: base = %q, want script- prefix", p)
	}
	q := filepath.Base(scratchPath("a b/c", "/tmp/x.lsl"))
	if !strings.HasPrefix(q, "a_b_c-") {
		t.Fatalf("sanitize: base = %q, want a_b_c- prefix", q)
	}
}

// A second session on the same viewer file must reuse the first session's
// scratch file without overwriting it.  The "first session" is simulated with
// a marker for the test's parent process, which is certainly alive.
func TestWriteScratchSharedKeepsContent(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	viewer := "/tmp/T/sl_script_Twice_abc123.lsl"

	path, shared, err := writeScratch("Twice", viewer, []byte("original"))
	if err != nil {
		t.Fatal(err)
	}
	if shared {
		t.Fatal("first session reported shared")
	}
	// The first session's editor saves newer content; then the marker of a
	// live foreign session appears (the test's parent stands in for it).
	if err := os.WriteFile(path, []byte("edited in session 1"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sessionMarker(path, os.Getppid()), nil, 0644); err != nil {
		t.Fatal(err)
	}

	path2, shared2, err := writeScratch("Twice", viewer, []byte("stale viewer copy"))
	if err != nil {
		t.Fatal(err)
	}
	if path2 != path {
		t.Fatalf("second session scratch = %q, want %q", path2, path)
	}
	if !shared2 {
		t.Fatal("second session did not report shared")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "edited in session 1" {
		t.Fatalf("shared scratch overwritten: %q", got)
	}
}

func TestWriteScratchStaleMarkerOverwrites(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	viewer := "/tmp/T/sl_script_Stale_abc123.lsl"
	path := scratchPath("Stale", viewer)
	if err := os.WriteFile(path, []byte("leftover"), 0644); err != nil {
		t.Fatal(err)
	}
	// A marker from a crashed session: no such PID.
	stale := sessionMarker(path, 999999999)
	if err := os.WriteFile(stale, nil, 0644); err != nil {
		t.Fatal(err)
	}

	_, shared, err := writeScratch("Stale", viewer, []byte("fresh"))
	if err != nil {
		t.Fatal(err)
	}
	if shared {
		t.Fatal("dead session counted as live")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "fresh" {
		t.Fatalf("scratch = %q, want fresh content", got)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("stale marker not swept")
	}
}

func TestReleaseScratch(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	viewer := "/tmp/T/sl_script_Rel_abc123.lsl"

	path, _, err := writeScratch("Rel", viewer, []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	other := sessionMarker(path, os.Getppid())
	if err := os.WriteFile(other, nil, 0644); err != nil {
		t.Fatal(err)
	}

	// Another live session shares the file: release must keep it.
	releaseScratch(path, false)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("scratch removed while another session is live")
	}
	if _, err := os.Stat(sessionMarker(path, os.Getpid())); !os.IsNotExist(err) {
		t.Fatal("own marker not removed")
	}

	// Last one out turns off the lights.
	os.Remove(other)
	_ = os.WriteFile(sessionMarker(path, os.Getpid()), nil, 0644)
	releaseScratch(path, false)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("scratch not removed by the last session")
	}
}

func TestReleaseScratchKeep(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	path, _, err := writeScratch("Keep", "/tmp/T/sl_script_Keep_1.lsl", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	releaseScratch(path, true)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("--keep did not preserve the scratch file")
	}
	if _, err := os.Stat(sessionMarker(path, os.Getpid())); !os.IsNotExist(err) {
		t.Fatal("--keep must still remove the session marker")
	}
}
