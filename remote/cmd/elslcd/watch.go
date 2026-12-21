package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// binaryWatcher notices a new binary installed where the running one was
// started from.  It is told by the system (inotify on Linux, kqueue on macOS
// and the BSDs) when the binary's directory changes, rather than looking.
type binaryWatcher struct {
	path string // the running binary
	// settle is how long the binary must go unchanged after a change before
	// it is looked at, so that one still being written is not taken for the
	// finished thing.
	settle time.Duration
	// validate says whether the binary at path is one to restart into.
	validate func(path string) error
	logf     func(format string, v ...any)
}

// sameFile reports whether a and b describe the same file in the same state:
// the same file (inode) with the same size and modification time.  An install
// that renames a new file into place changes the first; one that rewrites the
// file in place changes the others.
func sameFile(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// run watches until ctx is done or a new binary is found, which it reports by
// closing found.  running describes the binary as it was when this process
// started.  A new binary that fails validate is not tried again until it
// changes.
//
// It watches the directory and not the file.  An install usually removes or
// renames over the old file, and a watch on a file follows that file, which
// is then no longer the one at path: it would see the first install and none
// after it.
func (w *binaryWatcher) run(ctx context.Context, running os.FileInfo, found chan<- struct{}) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		w.logf("not watching for a new binary: %v", err)
		return
	}
	defer fw.Close()
	if err := fw.Add(filepath.Dir(w.path)); err != nil {
		w.logf("not watching for a new binary: %v", err)
		return
	}
	name := filepath.Base(w.path)
	settle := time.NewTimer(w.settle)
	settle.Stop()
	defer settle.Stop()
	var rejected os.FileInfo
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-fw.Events:
			if !ok {
				return
			}
			if filepath.Base(ev.Name) == name {
				settle.Reset(w.settle)
			}
			continue
		case err, ok := <-fw.Errors:
			if !ok {
				return
			}
			w.logf("watching for a new binary: %v", err)
			continue
		case <-settle.C:
		}
		fi, err := os.Stat(w.path)
		switch {
		case err != nil:
			// Removed and not (yet) replaced: nothing to restart into.  The
			// install's next step is another event.
			continue
		case sameFile(fi, running):
			continue
		case rejected != nil && sameFile(fi, rejected):
			continue
		}
		if err := w.validate(w.path); err != nil {
			w.logf("new binary %s will not be restarted into: %v", w.path, err)
			rejected = fi
			continue
		}
		close(found)
		return
	}
}

// runsVersion is the validate a server uses: the binary at path has to run and
// report its version, so that a broken install leaves the old server serving.
func runsVersion(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return fmt.Errorf("%s --version: %w", path, err)
	}
	if strings.TrimSpace(string(out)) == "" {
		return fmt.Errorf("%s --version printed nothing", path)
	}
	return nil
}
