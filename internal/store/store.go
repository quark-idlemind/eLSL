// Package store implements the on-disk retention layout shared by elslhelper
// (which records every saved script) and elslimport (which installs a single
// file, such as a #include source, directly).
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/quark-idlemind/elsl/internal/sigcomment"
)

// Store optionally retains files under a data directory.  All layout, naming,
// and link-type decisions are isolated here.  Three sibling trees live under
// the data dir:
//
//	objects/ab/cd/<sha256>   content-addressed, read-only (0444), deduplicated
//	mirror/<rel>             the latest version (hard link into objects)
//	history/<rel>/<ts><ext>  every version (hard link into objects)
//
// objects is NOT a disposable cache: history links into it, so it holds the
// only copy of each retained version.  That is why it lives under the data
// directory rather than a cache directory.
type Store struct {
	dir         string   // data directory prefix
	save        []string // content types Record mirrors: "elsl" and/or "lsl"
	historySave []string // content types Record retains in history/
	mirror      bool     // maintain mirror/
	history     bool     // maintain history/
	log         *log.Logger
}

// New returns a Store for Record, or nil if nothing would be retained.
// Mirror retention needs mirror on and a non-empty save set; history
// retention needs history on and a non-empty historySave set.  If neither
// would retain anything, New returns nil.
func New(dataDir string, save, historySave []string, mirror, history bool, logger *log.Logger) *Store {
	mirror = mirror && len(save) > 0
	history = history && len(historySave) > 0
	if !mirror && !history {
		return nil
	}
	return &Store{dir: dataDir, save: save, historySave: historySave, mirror: mirror, history: history, log: logger}
}

// Open returns a Store for Put, or nil if neither mirror nor history is
// enabled (so there would be nowhere to put the file).  Unlike New, an empty
// save/historySave set does not disable it: Put writes regardless of save,
// since save only governs Record's retention policy.
func Open(dataDir string, mirror, history bool, logger *log.Logger) *Store {
	if !mirror && !history {
		return nil
	}
	return &Store{dir: dataDir, mirror: mirror, history: history, log: logger}
}

func contains(set []string, ext string) bool {
	for _, t := range set {
		if t == ext {
			return true
		}
	}
	return false
}

func (s *Store) wantsMirror(ext string) bool  { return s.mirror && contains(s.save, ext) }
func (s *Store) wantsHistory(ext string) bool { return s.history && contains(s.historySave, ext) }

// Record stores one save of a script.  elsl is the edited source; lsl is the
// bytes uploaded to the viewer.  A nil slice means the save has no content of
// that type (e.g. a passthrough script, whose upload already is the source)
// and records nothing for it, independent of save/historySave.  Each non-nil
// content is mirrored, recorded in history, both, or neither, per
// save/historySave.  Storage is best effort: errors are logged but never
// block the upload path.
//
// exact reports that the script declared the name for itself ("//@ path:" or
// "//@ lib:"): the uploaded bytes are then stored at the name exactly as
// written -- no ".lsl" trimmed or appended, extension or not -- so the file
// lands precisely where the directive says (e.g. where an #include can
// reference it), and the source copy at name + ".elsl".  A derived name
// (from the viewer's temp filename) keeps the default scheme -- a trailing
// ".lsl" is trimmed and the two copies get ".lsl" / ".elsl" -- unless it
// carries a plausible foreign extension of its own (say a script renamed
// "Magic;Include;lib.h" in inventory), in which case it is stored exactly
// like a declared name, no directive needed.
func (s *Store) Record(name string, exact bool, elsl, lsl []byte) {
	exact = exact || (!strings.HasSuffix(name, ".lsl") && hasOwnExt(name))
	var rel string
	if exact {
		rel = SanitizePath(name)
	} else {
		rel = NameToPath(name)
	}
	if rel == "" {
		rel, exact = "unnamed", false
	}
	lslRel := rel + ".lsl"
	if exact {
		lslRel = rel
	}
	for _, c := range []struct {
		relPath string
		ext     string
		content []byte
	}{
		{rel + ".elsl", "elsl", elsl},
		{lslRel, "lsl", lsl},
	} {
		mirror, history := s.wantsMirror(c.ext), s.wantsHistory(c.ext)
		if c.content == nil || (!mirror && !history) {
			continue
		}
		if err := s.one(c.relPath, c.content, mirror, history); err != nil {
			s.log.Printf("store: %v", err)
		}
	}
}

// Put installs a single file at dst, a path relative to the data directory
// (e.g. "include/utils.lsl"), into mirror/ and/or history/ per Open's mirror
// and history settings (independent of save/historySave).  Unlike Record,
// errors are returned rather than logged.  It returns the sanitized relative
// path actually used.
func (s *Store) Put(dst string, content []byte) (string, error) {
	rel := SanitizePath(dst)
	if rel == "" {
		return "", fmt.Errorf("store: empty destination")
	}
	if err := s.one(rel, content, s.mirror, s.history); err != nil {
		return "", err
	}
	return rel, nil
}

// one stores content at the relative path relPath (including its extension),
// linking it into mirror and/or history as requested.  mirror and history
// must not both be false.
func (s *Store) one(relPath string, content []byte, mirror, history bool) error {
	// The store archives CODE, not the circumstances of a compile, so signature
	// comments are dropped before anything is written -- objects, mirror and
	// history alike.  elslc stamps its output with a compile time
	// (sigcomment.Prefix); archiving that would make every save a distinct
	// object even when the code is unchanged.  The caller's copy is untouched:
	// elslhelper writes the FULL text, stamp and all, to the viewer's temp
	// file, which is where a developer looks to see when it was last written.
	content = sigcomment.Strip(content)

	// With history off globally there is no objects store to deduplicate
	// against, so the mirror file holds the only copy.  (Callers guarantee
	// mirror is wanted whenever the store's history is off.)
	if !s.history {
		if err := s.writeMirrorFile(relPath, content); err != nil {
			return fmt.Errorf("mirror write failed: %w", err)
		}
		return nil
	}
	// With history on, objects is the backing store; mirror and/or history
	// link into it (so a version exists once even when both want it).
	obj, err := s.putObject(content)
	if err != nil {
		return fmt.Errorf("object write failed: %w", err)
	}
	if mirror {
		if err := s.linkMirror(relPath, obj); err != nil {
			return fmt.Errorf("mirror link failed: %w", err)
		}
	}
	if history {
		if err := s.linkHistory(relPath, obj); err != nil {
			return fmt.Errorf("history link failed: %w", err)
		}
	}
	return nil
}

// hasOwnExt reports whether name's final component ends in a plausible file
// extension: a dot followed by 1-10 letters and digits, at least one of them
// a letter (".h", ".inc", ".txt").  A digits-only tail as in "Thing v2.0" is
// a version number, not an extension, so such a derived name still receives
// the default ".lsl" in Record.
func hasOwnExt(name string) bool {
	ext := filepath.Ext(name)
	if len(ext) < 2 || len(ext) > 11 {
		return false
	}
	letter := false
	for _, r := range ext[1:] {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letter = true
		case r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return letter
}

// putObject writes content to objects/ab/cd/<sha256> if not already present
// and returns its absolute path.  Blobs are read-only and deduplicated.
//
// An object's name is the hash of exactly the bytes it holds: one() has already
// removed signature comments, so two compiles of identical source arrive here
// identical and deduplicate.
func (s *Store) putObject(content []byte) (string, error) {
	sum := sha256.Sum256(content)
	hash := hex.EncodeToString(sum[:])
	path := filepath.Join(s.dir, "objects", hash[0:2], hash[2:4], hash)
	if _, err := os.Stat(path); err == nil {
		return path, nil // already stored (dedup)
	}
	if err := writeReadonly(path, content); err != nil {
		return "", err
	}
	return path, nil
}

// writeMirrorFile writes mirror/<relPath> as a standalone read-only file.
// Used when history is off, so the mirror holds the only copy and no objects
// store exists.  os.Rename (inside writeReadonly) replaces any previous,
// read-only version in place.
func (s *Store) writeMirrorFile(relPath string, content []byte) error {
	return writeReadonly(filepath.Join(s.dir, "mirror", relPath), content)
}

// writeReadonly writes content to dst as a read-only file (0444), creating
// parent directories and using a temp file + rename so a reader never sees a
// partial file and an existing read-only file is replaced atomically.
func writeReadonly(dst string, content []byte) error {
	dir := filepath.Dir(dst)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, 0444); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// linkMirror points mirror/<relPath> at the latest object.  It hard-links by
// default (no extra copy; the 0444 object cannot be edited through the link)
// and falls back to a symlink only when the destination is on a different
// filesystem.
func (s *Store) linkMirror(relPath, obj string) error {
	dst := filepath.Join(s.dir, "mirror", relPath)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	os.Remove(dst) // drop any previous version's link
	if err := os.Link(obj, dst); err != nil {
		if errors.Is(err, syscall.EXDEV) {
			return symlinkRel(obj, dst)
		}
		return err
	}
	return nil
}

// linkHistory adds history/<relPath>/<timestamp><ext> as a hard link into
// objects, where ext is relPath's extension.  A "-NN" suffix is appended only
// on an actual timestamp collision.
//
// The directory is the full relPath, extension included, so that e.g.
// "foo.helper" and "foo.main" get separate history directories rather than
// colliding on a shared "foo".  (A script's "Name.lsl" and "Name.elsl" saves
// likewise each get their own history directory.)
//
// Hard links (not symlinks) are deliberate: they let pruning be a simple
// reference-count sweep -- delete any objects file whose link count is 1, i.e.
// no longer referenced by mirror or history -- instead of parsing every
// history entry's target to compute reachability.  objects and history are
// always on the same filesystem (siblings under data-dir), so the link cannot
// fail with EXDEV.
func (s *Store) linkHistory(relPath, obj string) error {
	dir := filepath.Join(s.dir, "history", relPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	ext := filepath.Ext(relPath)
	ts := timestamp()
	dst := filepath.Join(dir, ts+ext)
	for n := 1; fileExists(dst); n++ {
		dst = filepath.Join(dir, fmt.Sprintf("%s-%02d%s", ts, n, ext))
	}
	return os.Link(obj, dst)
}

// timestamp formats the current local time for a history entry.  Isolated here
// so the format is a single-line change.
func timestamp() string {
	return time.Now().Format("2006-01-02-15:04:05")
}

// symlinkRel creates a symlink at dst pointing at target via a relative path,
// so the tree survives being moved.
func symlinkRel(target, dst string) error {
	rel, err := filepath.Rel(filepath.Dir(dst), target)
	if err != nil {
		rel = target
	}
	return os.Symlink(rel, dst)
}

// NameToPath turns a (possibly multi-part) script name into a relative path
// under a store tree, trimming a trailing ".lsl", splitting on "/" into real
// subdirectories, and dropping empty or traversal ("." / "..") components.
func NameToPath(name string) string {
	return SanitizePath(strings.TrimSuffix(name, ".lsl"))
}

// SanitizePath turns a (possibly multi-part, possibly absolute) path into a
// safe relative path under a store tree: splitting on "/" into real
// subdirectories, dropping empty or traversal ("." / "..") components, and
// sanitizing each remaining component.  Unlike NameToPath, it does not trim
// any extension, so it suits a destination with an arbitrary extension (e.g.
// elslimport's --dst).
func SanitizePath(name string) string {
	var parts []string
	for _, p := range strings.Split(name, "/") {
		p = sanitizeComponent(p)
		if p == "" || p == "." || p == ".." {
			continue
		}
		parts = append(parts, p)
	}
	return filepath.Join(parts...)
}

// sanitizeComponent keeps a single path component usable and non-malicious: it
// replaces NUL and control characters (and any stray separator) with "_" but
// preserves spaces and ordinary punctuation, so "New Script" stays intact. A
// leading "." is also replaced with "_", so a name like ".foo" does not turn
// into a hidden dotfile in mirror/ or history/; "." and ".." themselves are
// left alone so the traversal filter in SanitizePath still recognizes them.
func sanitizeComponent(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '/' || r == filepath.Separator {
			return '_'
		}
		return r
	}, s)
	if s != "." && s != ".." && strings.HasPrefix(s, ".") {
		s = "_" + s[1:]
	}
	return s
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}
