package store

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestNameToPath(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"Greeter", "Greeter"},
		{"project/main.lsl", filepath.Join("project", "main")},
		{"New Script.lsl", "New Script"},
		{"../../etc/passwd", filepath.Join("etc", "passwd")}, // traversal stripped
		{"a/./b/.lsl", filepath.Join("a", "b")},
		{"", ""},
		{".foo", "_foo"},   // leading "." would hide the mirror file
		{"..foo", "_.foo"}, // only the leading "." is replaced
		{"project/.hidden.lsl", filepath.Join("project", "_hidden")},
	} {
		if got := NameToPath(tt.in); got != tt.want {
			t.Errorf("NameToPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSanitizePath(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"include/utils.lsl", filepath.Join("include", "utils.lsl")},
		{"/etc/passwd", filepath.Join("etc", "passwd")},
		{"../../etc/passwd", filepath.Join("etc", "passwd")},
		{"data.json", "data.json"},
		{".hidden", "_hidden"},
	} {
		if got := SanitizePath(tt.in); got != tt.want {
			t.Errorf("SanitizePath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func newTestStore(t *testing.T, save, historySave []string, mirror, history bool) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s := New(dir, save, historySave, mirror, history, log.New(io.Discard, "", 0))
	if s == nil {
		t.Fatal("New returned nil")
	}
	return s, dir
}

func TestStoreObjectsAndLinks(t *testing.T) {
	s, dir := newTestStore(t, []string{"elsl", "lsl"}, []string{"elsl", "lsl"}, true, true)

	s.Record("project/Greeter.lsl", false, []byte("source-v1"), []byte("upload-v1"))

	// Object exists, read-only, and content matches.
	objs := findFiles(t, filepath.Join(dir, "objects"))
	if len(objs) != 2 { // one for elsl, one for lsl (distinct content)
		t.Fatalf("objects = %d, want 2: %v", len(objs), objs)
	}
	for _, o := range objs {
		fi, err := os.Stat(o)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm()&0222 != 0 {
			t.Errorf("object %s is writable (mode %v), want read-only", o, fi.Mode())
		}
	}

	// Mirror holds the latest, named under the multi-part path, .lsl trimmed.
	mElsl := filepath.Join(dir, "mirror", "project", "Greeter.elsl")
	mLsl := filepath.Join(dir, "mirror", "project", "Greeter.lsl")
	if got, _ := os.ReadFile(mElsl); string(got) != "source-v1" {
		t.Errorf("mirror elsl = %q, want %q", got, "source-v1")
	}
	if got, _ := os.ReadFile(mLsl); string(got) != "upload-v1" {
		t.Errorf("mirror lsl = %q, want %q", got, "upload-v1")
	}

	// Mirror is a hard link to the object (same inode), not a copy.
	objElsl := objectFor(t, dir, []byte("source-v1"))
	if fa, _ := os.Stat(mElsl); fa != nil {
		fb, _ := os.Stat(objElsl)
		if !os.SameFile(fa, fb) {
			t.Errorf("mirror elsl is not hard-linked to its object")
		}
	}

	// History entries are hard links into objects (not symlinks): same inode
	// as the object, and read-only.  Each save type gets its own history
	// directory, named with its extension (Greeter.elsl/, Greeter.lsl/), so
	// unrelated files that share a base name before their last extension
	// (e.g. "foo.helper" and "foo.main") never collide on one directory.
	histElsl := findFiles(t, filepath.Join(dir, "history", "project", "Greeter.elsl"))
	histLsl := findFiles(t, filepath.Join(dir, "history", "project", "Greeter.lsl"))
	if len(histElsl) != 1 || len(histLsl) != 1 {
		t.Fatalf("history entries = elsl:%v lsl:%v, want one each", histElsl, histLsl)
	}
	for _, h := range append(histElsl, histLsl...) {
		fi, _ := os.Lstat(h)
		if fi.Mode()&os.ModeSymlink != 0 {
			t.Errorf("history entry %s is a symlink, want a hard link", h)
		}
	}
	if fa, _ := os.Stat(histElsl[0]); fa != nil {
		fb, _ := os.Stat(objElsl)
		if !os.SameFile(fa, fb) {
			t.Errorf("history elsl entry is not hard-linked to its object")
		}
	}
}

func TestStoreRefcountForPruning(t *testing.T) {
	s, dir := newTestStore(t, []string{"elsl"}, []string{"elsl"}, true, true) // mirror + history

	// First save: object referenced by its own name + history + mirror = 3.
	s.Record("Foo", false, []byte("v1"), nil)
	objV1 := objectFor(t, dir, []byte("v1"))
	if n := linkCount(t, objV1); n != 3 {
		t.Errorf("after v1: nlink(objV1) = %d, want 3 (object + history + mirror)", n)
	}

	// Second save: mirror moves to v2, so v1 keeps only object + history = 2,
	// and v2 has object + history + mirror = 3.
	s.Record("Foo", false, []byte("v2"), nil)
	objV2 := objectFor(t, dir, []byte("v2"))
	if n := linkCount(t, objV1); n != 2 {
		t.Errorf("after v2: nlink(objV1) = %d, want 2 (object + history)", n)
	}
	if n := linkCount(t, objV2); n != 3 {
		t.Errorf("after v2: nlink(objV2) = %d, want 3", n)
	}

	// Pruning premise: trimming v1's history entry drops its object to nlink 1,
	// which a reference-count sweep can then delete.
	for _, h := range findFiles(t, filepath.Join(dir, "history", "Foo.elsl")) {
		if fi, _ := os.Stat(h); fi != nil {
			if o, _ := os.Stat(objV1); o != nil && os.SameFile(fi, o) {
				os.Remove(h)
			}
		}
	}
	if n := linkCount(t, objV1); n != 1 {
		t.Errorf("after trimming v1 history: nlink(objV1) = %d, want 1 (collectable)", n)
	}
}

func TestStoreMirrorOnly(t *testing.T) {
	s, dir := newTestStore(t, []string{"elsl"}, []string{"elsl"}, true, false) // mirror on, history off

	s.Record("Greeter", false, []byte("only-copy"), nil)

	// No objects directory: the mirror file holds the only copy.
	if _, err := os.Stat(filepath.Join(dir, "objects")); !os.IsNotExist(err) {
		t.Errorf("objects/ exists in mirror-only mode (err=%v), want absent", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "history")); !os.IsNotExist(err) {
		t.Errorf("history/ exists in mirror-only mode (err=%v), want absent", err)
	}

	m := filepath.Join(dir, "mirror", "Greeter.elsl")
	fi, err := os.Lstat(m)
	if err != nil {
		t.Fatalf("mirror file missing: %v", err)
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		t.Errorf("mirror entry is a symlink in mirror-only mode, want a real file")
	}
	if fi.Mode().Perm()&0222 != 0 {
		t.Errorf("mirror file is writable (mode %v), want read-only", fi.Mode())
	}
	if got, _ := os.ReadFile(m); string(got) != "only-copy" {
		t.Errorf("mirror content = %q, want %q", got, "only-copy")
	}

	// A second save replaces the (read-only) mirror file in place.
	s.Record("Greeter", false, []byte("v2"), nil)
	if got, _ := os.ReadFile(m); string(got) != "v2" {
		t.Errorf("mirror content after rewrite = %q, want %q", got, "v2")
	}
}

func TestStoreDedup(t *testing.T) {
	s, dir := newTestStore(t, []string{"elsl"}, []string{"elsl"}, false, true)

	// Same content twice -> one object, two history entries.
	s.Record("Foo", false, []byte("same"), nil)
	s.Record("Foo", false, []byte("same"), nil)

	if objs := findFiles(t, filepath.Join(dir, "objects")); len(objs) != 1 {
		t.Errorf("objects = %d, want 1 (dedup)", len(objs))
	}
	if hist := findFiles(t, filepath.Join(dir, "history", "Foo.elsl")); len(hist) != 2 {
		t.Errorf("history entries = %d, want 2", len(hist))
	}
}

// TestStoreIndependentHistorySave covers the common preference: keep both
// .lsl and .elsl in the mirror (for readability), but only .lsl in history
// (it already has all the information needed for looking back).
func TestStoreIndependentHistorySave(t *testing.T) {
	s, dir := newTestStore(t, []string{"elsl", "lsl"}, []string{"lsl"}, true, true)

	s.Record("Foo", false, []byte("source"), []byte("upload"))

	// Mirror has both.
	if got, _ := os.ReadFile(filepath.Join(dir, "mirror", "Foo.elsl")); string(got) != "source" {
		t.Errorf("mirror elsl = %q, want %q", got, "source")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "mirror", "Foo.lsl")); string(got) != "upload" {
		t.Errorf("mirror lsl = %q, want %q", got, "upload")
	}

	// History has only .lsl.
	if hist := findFiles(t, filepath.Join(dir, "history", "Foo.lsl")); len(hist) != 1 {
		t.Errorf("history Foo.lsl entries = %d, want 1: %v", len(hist), hist)
	}
	if _, err := os.Stat(filepath.Join(dir, "history", "Foo.elsl")); !os.IsNotExist(err) {
		t.Errorf("history/Foo.elsl exists (err=%v), want absent", err)
	}
}

// TestRecordExactName covers a declared ("//@ path:"/"//@ lib:") name, which
// is preserved exactly: the uploaded bytes are stored at the name as-is (no
// ".lsl" appended, extension or not); the source copy appends ".elsl".
func TestRecordExactName(t *testing.T) {
	s, dir := newTestStore(t, []string{"elsl", "lsl"}, []string{"lsl"}, true, true)

	s.Record("Shared/Include/util.h", true, []byte("source"), []byte("upload"))

	mLsl := filepath.Join(dir, "mirror", "Shared", "Include", "util.h")
	if got, _ := os.ReadFile(mLsl); string(got) != "upload" {
		t.Errorf("mirror util.h = %q, want %q", got, "upload")
	}
	if _, err := os.Stat(mLsl + ".lsl"); !os.IsNotExist(err) {
		t.Errorf("mirror util.h.lsl exists (err=%v), want absent", err)
	}
	if got, _ := os.ReadFile(mLsl + ".elsl"); string(got) != "source" {
		t.Errorf("mirror util.h.elsl = %q, want %q", got, "source")
	}
	// The history directory is the full stored path; entries keep its ".h".
	hist := findFiles(t, filepath.Join(dir, "history", "Shared", "Include", "util.h"))
	if len(hist) != 1 || filepath.Ext(hist[0]) != ".h" {
		t.Errorf("history entries for util.h = %v, want one *.h", hist)
	}
}

// TestRecordNaming pins down the exact-vs-derived naming scheme: a declared
// name is stored verbatim (even with no extension, or with ".lsl"); a derived
// name has a trailing ".lsl" trimmed and ".lsl" appended, unless it carries a
// plausible foreign extension of its own, which promotes it to verbatim.
func TestRecordNaming(t *testing.T) {
	s, dir := newTestStore(t, []string{"lsl"}, nil, true, false)

	for _, tt := range []struct {
		name  string
		exact bool
		want  string
	}{
		{"some/path", true, filepath.Join("some", "path")}, // no extension: still verbatim
		{"notes.txt", true, "notes.txt"},                   // foreign extension: verbatim
		{"Greeter.lsl", true, "Greeter.lsl"},               // .lsl kept, not doubled
		{"Greeter", false, "Greeter.lsl"},                  // derived: default applies
		{"Greeter.lsl", false, "Greeter.lsl"},              // derived: trimmed, re-appended
		{"Thing v2.0", false, "Thing v2.0.lsl"},            // version number, not an extension
		{"Shared/Include/util.h", false,
			filepath.Join("Shared", "Include", "util.h")}, // derived foreign ext: verbatim
		{"lib.h.lsl", false, "lib.h.lsl"},                         // explicit .lsl wins over .h
		{"inc/x.tar.gz", false, filepath.Join("inc", "x.tar.gz")}, // last extension decides
		{"a.b/c", false, filepath.Join("a.b", "c.lsl")},           // dot in a directory, not the file
		{"", true, "unnamed.lsl"},                                 // empty falls back to the default
	} {
		s.Record(tt.name, tt.exact, nil, []byte("u-"+tt.want))
		p := filepath.Join(dir, "mirror", tt.want)
		if got, _ := os.ReadFile(p); string(got) != "u-"+tt.want {
			t.Errorf("Record(%q, exact=%v): mirror/%s = %q, want %q", tt.name, tt.exact, tt.want, got, "u-"+tt.want)
		}
	}
}

// TestRecordNilContent: a nil slice records nothing for that type even when
// save wants it -- the caller signals the save has no content of that type
// (e.g. a passthrough script, whose upload already is the source).
func TestRecordNilContent(t *testing.T) {
	s, dir := newTestStore(t, []string{"elsl", "lsl"}, nil, true, false)

	s.Record("Foo", false, nil, []byte("upload"))

	if _, err := os.Stat(filepath.Join(dir, "mirror", "Foo.elsl")); !os.IsNotExist(err) {
		t.Errorf("mirror/Foo.elsl exists (err=%v), want absent for nil elsl", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "mirror", "Foo.lsl")); string(got) != "upload" {
		t.Errorf("mirror lsl = %q, want %q", got, "upload")
	}
}

func TestNewStoreDisabled(t *testing.T) {
	// Nothing to save.
	if s := New("/tmp", nil, nil, true, true, nil); s != nil {
		t.Errorf("New with empty save/historySave = non-nil, want nil")
	}
	// No destination.
	if s := New("/tmp", []string{"elsl"}, []string{"elsl"}, false, false, nil); s != nil {
		t.Errorf("New with no mirror/history = non-nil, want nil")
	}
	// Mirror wants content but history has nothing to save: mirror still works.
	if s := New("/tmp", []string{"elsl"}, nil, true, true, nil); s == nil {
		t.Errorf("New with save but no historySave = nil, want non-nil (mirror-only)")
	}
	// History wants content but mirror has nothing to save: history still works.
	if s := New("/tmp", nil, []string{"elsl"}, true, true, nil); s == nil {
		t.Errorf("New with historySave but no save = nil, want non-nil (history-only)")
	}
}

func TestOpenAndPut(t *testing.T) {
	dir := t.TempDir()

	// Neither mirror nor history: Open returns nil.
	if s := Open(dir, false, false, nil); s != nil {
		t.Errorf("Open with no mirror/history = non-nil, want nil")
	}

	// Mirror only, save unset: Put still writes (unlike Record).
	s := Open(dir, true, false, log.New(io.Discard, "", 0))
	if s == nil {
		t.Fatal("Open returned nil")
	}
	rel, err := s.Put("include/utils.lsl", []byte("content"))
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join("include", "utils.lsl")
	if rel != want {
		t.Errorf("Put returned rel = %q, want %q", rel, want)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "mirror", rel)); string(got) != "content" {
		t.Errorf("mirror content = %q, want %q", got, "content")
	}

	// History too: an object and a history entry appear alongside the mirror
	// link, with the original extension preserved.
	s = Open(dir, true, true, log.New(io.Discard, "", 0))
	rel, err = s.Put("data.json", []byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if rel != "data.json" {
		t.Errorf("Put returned rel = %q, want %q", rel, "data.json")
	}
	hist := findFiles(t, filepath.Join(dir, "history", "data.json"))
	if len(hist) != 1 || filepath.Ext(hist[0]) != ".json" {
		t.Errorf("history entries for data.json = %v, want one *.json", hist)
	}
}

func TestPutEmptyDst(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir, true, false, log.New(io.Discard, "", 0))
	if _, err := s.Put("../..", []byte("x")); err == nil {
		t.Error("Put with a destination that sanitizes to empty: got nil error, want one")
	}
}

// findFiles returns the regular files and symlinks (not dirs) under root.
func findFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		out = append(out, p)
		return nil
	})
	return out
}

// objectFor returns the object path for given content.
func objectFor(t *testing.T, dir string, content []byte) string {
	t.Helper()
	s := &Store{dir: dir}
	p, err := s.putObject(content)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// linkCount returns the hard-link count of path (the value a refcount-based
// prune sweep keys off).
func linkCount(t *testing.T, path string) int {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		t.Skip("link count not available on this platform")
	}
	return int(st.Nlink)
}
