package main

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
)

// Store optionally retains saved versions of a script under a data directory.
// All layout, naming, and link-type decisions are isolated here so they can be
// changed without touching the rest of the helper.  Three sibling trees live
// under the data dir:
//
//	objects/ab/cd/<sha256>   content-addressed, read-only (0444), deduplicated
//	mirror/<name>.<ext>      the latest version (hard link into objects)
//	history/<name>/<ts>.<ext> every version (symlink into objects)
//
// objects is NOT a disposable cache: history links into it, so it holds the
// only copy of each retained version.  That is why it lives under the data
// directory rather than a cache directory.
type Store struct {
	dir     string   // data directory prefix
	save    []string // content types to retain: "elsl" and/or "lsl"
	mirror  bool     // maintain mirror/
	history bool     // maintain history/
	log     *log.Logger
}

// newStore returns a Store, or nil if nothing would be retained.  Retention
// needs both a non-empty save set and at least one destination (mirror or
// history), since mirror hard-links into objects and history symlinks into it.
func newStore(cfg *Config, logger *log.Logger) *Store {
	if len(cfg.Save) == 0 || (!cfg.Mirror && !cfg.History) {
		return nil
	}
	return &Store{
		dir:     cfg.DataDir,
		save:    cfg.Save,
		mirror:  cfg.Mirror,
		history: cfg.History,
		log:     logger,
	}
}

func (s *Store) wants(ext string) bool {
	for _, t := range s.save {
		if t == ext {
			return true
		}
	}
	return false
}

// Record stores one save of a script.  elsl is the edited source; lsl is the
// bytes uploaded to the viewer (for a passthrough script the two are equal).
// Storage is best effort: errors are logged but never block the upload path.
func (s *Store) Record(name string, elsl, lsl []byte) {
	rel := nameToPath(name)
	if rel == "" {
		rel = "unnamed"
	}
	if s.wants("elsl") {
		s.one(rel, "elsl", elsl)
	}
	if s.wants("lsl") {
		s.one(rel, "lsl", lsl)
	}
}

func (s *Store) one(rel, ext string, content []byte) {
	// Without history there is nothing to deduplicate against, so there is no
	// objects store: the mirror file holds the only copy.  (newStore
	// guarantees mirror is on whenever history is off.)
	if !s.history {
		if err := s.writeMirrorFile(rel, ext, content); err != nil {
			s.log.Printf("store: mirror write failed: %v", err)
		}
		return
	}
	// With history, objects is the backing store; mirror and history link into
	// it (so a version exists once even when both are enabled).
	obj, err := s.putObject(content)
	if err != nil {
		s.log.Printf("store: object write failed: %v", err)
		return
	}
	if s.mirror {
		if err := s.linkMirror(rel, ext, obj); err != nil {
			s.log.Printf("store: mirror link failed: %v", err)
		}
	}
	if err := s.linkHistory(rel, ext, obj); err != nil {
		s.log.Printf("store: history link failed: %v", err)
	}
}

// putObject writes content to objects/ab/cd/<sha256> if not already present
// and returns its absolute path.  Blobs are read-only and deduplicated.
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

// writeMirrorFile writes mirror/<rel>.<ext> as a standalone read-only file.
// Used when history is off, so the mirror holds the only copy and no objects
// store exists.  os.Rename (inside writeReadonly) replaces any previous,
// read-only version in place.
func (s *Store) writeMirrorFile(rel, ext string, content []byte) error {
	return writeReadonly(filepath.Join(s.dir, "mirror", rel+"."+ext), content)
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

// linkMirror points mirror/<rel>.<ext> at the latest object.  It hard-links by
// default (no extra copy; the 0444 object cannot be edited through the link)
// and falls back to a symlink only when the destination is on a different
// filesystem.
func (s *Store) linkMirror(rel, ext, obj string) error {
	dst := filepath.Join(s.dir, "mirror", rel+"."+ext)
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

// linkHistory adds history/<rel>/<timestamp>.<ext> as a hard link into
// objects.  A "-NN" suffix is appended only on an actual timestamp collision.
//
// Hard links (not symlinks) are deliberate: they let pruning be a simple
// reference-count sweep -- delete any objects file whose link count is 1, i.e.
// no longer referenced by mirror or history -- instead of parsing every
// history entry's target to compute reachability.  objects and history are
// always on the same filesystem (siblings under data-dir), so the link cannot
// fail with EXDEV.
func (s *Store) linkHistory(rel, ext, obj string) error {
	dir := filepath.Join(s.dir, "history", rel)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	ts := timestamp()
	dst := filepath.Join(dir, ts+"."+ext)
	for n := 1; fileExists(dst); n++ {
		dst = filepath.Join(dir, fmt.Sprintf("%s-%02d.%s", ts, n, ext))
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

// nameToPath turns a (possibly multi-part) script name into a relative path
// under a store tree, trimming a trailing ".lsl", splitting on "/" into real
// subdirectories, and dropping empty or traversal ("." / "..") components.
func nameToPath(name string) string {
	name = strings.TrimSuffix(name, ".lsl")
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
// leading "." is also replaced with "_", so a script name like ".foo" does not
// turn into a hidden dotfile in mirror/ or history/; "." and ".." themselves
// are left alone so nameToPath's traversal filter still recognizes them.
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
