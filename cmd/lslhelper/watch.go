package main

import (
	"crypto/sha256"
	"log"
	"os"
	"time"

	"github.com/quark-idlemind/elsl/internal/store"
)

// watcher polls the scratch file and pushes each saved version back to the
// viewer's temp file (transformed by lslparse, or verbatim in passthrough
// mode).  Polling is used rather than fsnotify so that the rename-style saves
// performed by vi and similar editors are handled uniformly, with no extra
// dependency.
type watcher struct {
	cfg       *Config
	scratch   string
	viewer    string
	name      string
	declared  bool // name came from a "//@ path:"/"//@ lib:" directive
	transform bool
	log       *log.Logger
	store     *store.Store

	lastMod  time.Time
	lastSize int64
	lastHash [sha256.Size]byte
	haveHash bool
}

// run drives the poll loop until the editing session ends (done) or a shutdown
// signal arrives.  A final pass on done captures a save that landed in the
// last interval.
func (w *watcher) run(done <-chan struct{}, sig <-chan os.Signal) {
	ticker := time.NewTicker(w.cfg.Poll)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			w.processIfChanged()
			return
		case <-sig:
			w.log.Printf("shutting down on signal")
			return
		case <-ticker.C:
			w.processIfChanged()
		}
	}
}

// processIfChanged re-encodes the scratch file if its content has changed
// since the last successful pass.  A short settle (re-stat after Poll/2) lets
// multi-step saves finish before reading; a content hash suppresses spurious
// re-encodes when the file is touched without a real edit.
func (w *watcher) processIfChanged() {
	fi, err := os.Stat(w.scratch)
	if err != nil {
		return
	}
	if w.haveHash && fi.ModTime().Equal(w.lastMod) && fi.Size() == w.lastSize {
		return
	}
	time.Sleep(w.cfg.Poll / 2)
	fi2, err := os.Stat(w.scratch)
	if err != nil {
		return
	}
	if !fi2.ModTime().Equal(fi.ModTime()) || fi2.Size() != fi.Size() {
		return // still changing; catch it on the next tick
	}
	content, err := os.ReadFile(w.scratch)
	if err != nil {
		w.log.Printf("read scratch: %v", err)
		return
	}
	h := sha256.Sum256(content)
	if w.haveHash && h == w.lastHash {
		w.lastMod, w.lastSize = fi2.ModTime(), fi2.Size()
		return
	}
	w.process(content)
	w.lastMod, w.lastSize, w.lastHash, w.haveHash = fi2.ModTime(), fi2.Size(), h, true
}

// process writes one saved version back to the viewer file and, if enabled,
// records it in the store.
func (w *watcher) process(content []byte) {
	// A "//@ path:" directive the user adds while editing takes effect on the
	// next save; otherwise fall back to the startup name (and whether that one
	// was declared).
	name, declared := w.name, w.declared
	if d := declaredName(content, magicMarker); d != "" {
		name, declared = d, true
	}

	// A magic marker added to the first line takes effect on this save, even
	// if the script was not enhanced at startup; a "//@ lib" directive added
	// anywhere vetoes the transform on this save (and every later one).
	transform := !hasLib(content, magicMarker) && (w.transform || firstLineHasMagic(content, magicMarker))

	upload := content
	if transform {
		out, err := encode(content, name, w.cfg)
		if err != nil {
			// The lslparse binary could not be run; its output carries no
			// wrapped source, so leave the last recoverable upload in place.
			// Compile errors are NOT failures: "-e" makes lslparse exit zero
			// and emit them as comments, which flow to the viewer below.
			w.log.Printf("lslparse could not run; viewer file left unchanged:\n%s", out)
			return
		}
		upload = out
	}
	if err := writeViewer(w.viewer, upload, w.cfg); err != nil {
		w.log.Printf("write viewer: %v", err)
		return
	}
	if w.store != nil {
		// The .elsl copy is only recorded for a real eLSL script: one that
		// carries the magic marker and is not a "//@ lib" library.  Anything
		// else is uploaded verbatim, so the .lsl entry already is the source
		// and an .elsl twin would only clutter the mirror.
		src := content
		if !hasMagic(content, magicMarker) || hasLib(content, magicMarker) {
			src = nil
		}
		w.store.Record(name, declared, src, upload)
	}
}
