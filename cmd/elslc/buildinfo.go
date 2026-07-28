package main

import (
	"fmt"
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/quark-idlemind/elsl/internal/sigcomment"
)

// stampFormat is the layout used for both timestamps in the provenance line.
// It matches the format used elsewhere in this command.
const stampFormat = "2006-01-02 15:04:05 MST"

// buildTime optionally records when this binary was linked.  It can be set at
// link time -- note the inner quotes, without which the shell splits the value
// at its spaces and the linker rejects it:
//
//	go build -ldflags "-X 'main.buildTime=$(date '+%Y-%m-%d %H:%M:%S %Z')'" ./cmd/elslc
//
// When it is empty -- which is the normal case, since neither `go build` nor
// the Makefile sets it -- buildStamp falls back to the executable's
// modification time.  That is the link time for a binary that has not been
// copied without preserving timestamps, which is good enough for telling two
// builds apart.
var buildTime string

// vcsInfo returns the short commit the binary was built from and whether the
// working tree was modified at build time.  Both come from the VCS stamping
// the Go toolchain applies automatically to a `go build` inside a repository;
// ok is false when that information is absent (`go run`, `-buildvcs=false`, or
// a build from outside the repository).
func vcsInfo() (rev string, modified, ok bool) {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "", false, false
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if rev == "" {
		return "", false, false
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	return rev, modified, true
}

// execModTime returns the modification time of the running executable.
func execModTime() (time.Time, bool) {
	path, err := os.Executable()
	if err != nil {
		return time.Time{}, false
	}
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	return fi.ModTime(), true
}

// buildStamp returns the comment recording which elslc produced this output:
// when it was built, from which commit, and whether that tree was modified.
//
// It is emitted as its own line, immediately above compileStamp's, and both sit
// BEFORE the "Start of original code" marker -- script.DecodeData locates that
// marker with an index scan rather than assuming it begins the file, so the
// decoders are unaffected.
//
// Both are signature comments (sigcomment.Prefix).  They reach the developer --
// elslhelper writes them to the viewer's temp file, which is the point: they
// say when that file was last written.  They are dropped from anything that
// archives or compares the script (internal/store), since a timestamp would
// otherwise make every recompile look like a change.
//
// Unknown fields degrade to "unknown" rather than being dropped, so the shape
// of the line is stable and greppable.
func buildStamp() string {
	built := "unknown"
	if buildTime != "" {
		built = buildTime
	} else if t, ok := execModTime(); ok {
		built = t.Local().Format(stampFormat)
	}
	from := "unknown"
	if rev, modified, ok := vcsInfo(); ok {
		state := "clean"
		if modified {
			state = "modified"
		}
		from = fmt.Sprintf("%s (%s)", rev, state)
	}
	return fmt.Sprintf("%s elslc built %s from %s", sigcomment.Prefix, built, from)
}

// compileStamp returns the comment recording when this compile ran.  now is
// passed in rather than read here so the caller controls it, and so this is
// testable.
func compileStamp(now time.Time) string {
	return fmt.Sprintf("%s compiled %s", sigcomment.Prefix, now.Local().Format(stampFormat))
}

// version is the release this binary claims.  The Makefile sets it at link
// time from the repository's tags:
//
//	go build -ldflags "-X main.version=$(git describe --tags --always --dirty)" ./cmd/elslc
//
// A plain `go build` leaves it empty, and versionLine falls back to the module
// version the toolchain records (a tagged `go install` fills that in), then to
// "devel".  A bug report has to be able to say which elslc produced the output,
// and "devel plus a commit" answers that as well as a tag does.
var version string

// pseudoVersion matches the vX.Y.Z-<timestamp>-<commit> form the toolchain
// synthesises for an untagged build.
var pseudoVersion = regexp.MustCompile(`-\d{14}-[0-9a-f]{12}`)

// isReleaseVersion reports whether v is a real tag rather than a synthesised
// pseudo-version or a placeholder.
func isReleaseVersion(v string) bool {
	switch {
	case v == "", v == "(devel)":
		return false
	case pseudoVersion.MatchString(v), strings.Contains(v, "+dirty"):
		return false
	}
	return true
}

// versionLine is what --version prints: the release, the commit it was built
// from, and when.  One greppable line, with unknown fields degrading to a word
// rather than vanishing, so its shape is stable.
func versionLine() string {
	v := version
	if v == "" {
		// A tagged `go install ...@v0.10.1` records the tag here, which is
		// worth using.  A local build records a PSEUDO-version instead
		// (v0.10.1-0.20260727233800-6965c07bd021+dirty) -- unreadable, and it
		// only repeats the commit printed below, so "devel" plus that commit
		// says the same thing better.
		if bi, ok := debug.ReadBuildInfo(); ok && isReleaseVersion(bi.Main.Version) {
			v = bi.Main.Version
		}
	}
	if v == "" {
		v = "devel"
	}
	from := "unknown commit"
	if rev, modified, ok := vcsInfo(); ok {
		from = rev
		if modified {
			from += " (modified)"
		}
	}
	built := "unknown build time"
	if buildTime != "" {
		built = buildTime
	} else if t, ok := execModTime(); ok {
		built = t.Local().Format(stampFormat)
	}
	return fmt.Sprintf("elslc %s, built from %s at %s", v, from, built)
}
