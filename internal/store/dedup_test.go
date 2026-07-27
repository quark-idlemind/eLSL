package store

import (
	"bytes"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
)

// Two compiles of identical source differ only in their signature comments
// (elslc stamps each with its own compile time).  They must deduplicate to one
// object, or the store grows an object per save forever.
func TestPutObjectIgnoresSignatureComments(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, []string{"lsl"}, []string{"lsl"}, true, true, log.New(io.Discard, "", 0))

	v1 := []byte("//:: elslc built A from abc1234 (clean)\n//:: compiled A\ndefault { }\n")
	v2 := []byte("//:: elslc built B from abc1234 (clean)\n//:: compiled B\ndefault { }\n")
	s.Record("Greeter", false, nil, v1)
	s.Record("Greeter", false, nil, v2)

	var objs []string
	filepath.Walk(filepath.Join(dir, "objects"), func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			objs = append(objs, p)
		}
		return nil
	})
	if len(objs) != 1 {
		t.Errorf("objects = %d, want 1 (the two differ only in signature comments): %v", len(objs), objs)
	}

	// What is archived is the code alone: no signature comment reaches the
	// object, so its name is the hash of exactly the bytes it holds, and the
	// mirror (a hard link to it) is not churned by a recompile.
	if len(objs) == 1 {
		got, err := os.ReadFile(objs[0])
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(got, []byte("//::")) {
			t.Errorf("stored object still carries a signature comment: %q", got)
		}
		if want := "default { }\n"; string(got) != want {
			t.Errorf("stored object = %q, want %q", got, want)
		}
	}
	mirror := filepath.Join(dir, "mirror", "Greeter.lsl")
	if got, err := os.ReadFile(mirror); err != nil {
		t.Errorf("read mirror: %v", err)
	} else if bytes.Contains(got, []byte("//::")) {
		t.Errorf("mirror still carries a signature comment: %q", got)
	}

	// A real code change must still produce a second object.
	s.Record("Greeter", false, nil, []byte("//:: compiled C\ndefault { integer x; }\n"))
	objs = nil
	filepath.Walk(filepath.Join(dir, "objects"), func(p string, fi os.FileInfo, err error) error {
		if err == nil && !fi.IsDir() {
			objs = append(objs, p)
		}
		return nil
	})
	if len(objs) != 2 {
		t.Errorf("after a real edit objects = %d, want 2: %v", len(objs), objs)
	}
}
