package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The scratch file's name is a pure function of the script name and the
// viewer's temp file path -- NOT of the helper's own PID -- so editing the
// same script a second time (the viewer re-launches the external editor on
// the same temp file) lands both editors on the SAME scratch file.  The
// editor's own already-in-use warning (vi's swap file, etc.) then tells the
// user what happened, instead of two editors silently diverging on two
// private copies and the later save clobbering the earlier one.
//
// Concurrent sessions coordinate through per-PID marker files next to the
// scratch file (<scratch>.<pid>.lock): a helper that finds another live
// session leaves the existing scratch content alone, and the last session
// out removes the scratch file.  Markers whose PID is no longer alive are
// swept whenever they are scanned, so a crashed helper cannot wedge the
// scheme.

// scratchPath returns the scratch file path for a script.  The viewer path is
// folded in as a short hash so distinct scripts that share a display name
// (every "New Script") cannot collide, while repeat edits of the same viewer
// temp file always map to the same path.
func scratchPath(name, viewer string) string {
	base := name
	if base == "" {
		base = "script"
	}
	base = sanitize(base)
	sum := sha256.Sum256([]byte(viewer))
	return filepath.Join(os.TempDir(), fmt.Sprintf("%s-%x.elsl", base, sum[:4]))
}

// sessionMarker is the lock file a helper drops next to the scratch file for
// the lifetime of its session.
func sessionMarker(scratch string, pid int) string {
	return fmt.Sprintf("%s.%d.lock", scratch, pid)
}

// otherSessions returns the PIDs of other live helpers sharing scratch,
// removing any stale markers left behind by dead ones.  The caller's own
// marker (pid self) is skipped and never removed here.
func otherSessions(scratch string, self int) []int {
	dir, base := filepath.Split(scratch)
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var live []int
	prefix, suffix := base+".", ".lock"
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, prefix) || !strings.HasSuffix(n, suffix) {
			continue
		}
		pid, err := strconv.Atoi(n[len(prefix) : len(n)-len(suffix)])
		if err != nil || pid == self {
			continue
		}
		if pidAlive(pid) {
			live = append(live, pid)
		} else {
			os.Remove(filepath.Join(dir, n))
		}
	}
	return live
}

// writeScratch materializes the scratch file for this session and registers
// the session's marker.  When no other live session holds the file, the
// decoded eLSL is (re)written -- the viewer file is the source of truth at
// edit start.  When one does, the existing content is kept: the live editor
// may hold saved work the viewer file has not caught up with yet, and both
// editors are meant to see one file.  shared reports that case so the caller
// can log it.
func writeScratch(name, viewer string, elsl []byte) (path string, shared bool, err error) {
	path = scratchPath(name, viewer)
	self := os.Getpid()
	shared = len(otherSessions(path, self)) > 0
	fresh := true
	if shared {
		_, statErr := os.Stat(path)
		fresh = statErr != nil // shared but missing: restore it
	}
	if fresh {
		if err := os.WriteFile(path, elsl, 0644); err != nil {
			return "", false, err
		}
	}
	// The marker is best effort: without it the only cost is that scratch
	// removal at exit may not see this session, which is the pre-marker
	// behavior anyway.
	_ = os.WriteFile(sessionMarker(path, self), nil, 0644)
	return path, shared, nil
}

// releaseScratch ends this session's claim: it drops the session marker and
// removes the scratch file unless another live session still shares it or
// keep asks for it to survive.
func releaseScratch(scratch string, keep bool) {
	self := os.Getpid()
	os.Remove(sessionMarker(scratch, self))
	if keep || len(otherSessions(scratch, self)) > 0 {
		return
	}
	os.Remove(scratch)
}
