// Package buildinfo answers "which build is this?" for every eLSL command.
//
// It lives here rather than in one command because elslc and elslhelper both
// need it and must agree: a bug report quoting one has to be comparable with
// the other.  The ldflags path is
// github.com/quark-idlemind/elsl/internal/buildinfo.Version -- see the Makefile.
package buildinfo

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"time"

	"github.com/quark-idlemind/elsl/internal/sigcomment"
)

// stampFormat is the layout used for both timestamps in the provenance line.
// It matches the format used elsewhere in this command.
const stampFormat = "2006-01-02 15:04:05 MST"

// BuildTime optionally records when this binary was linked.  It can be set at
// link time -- note the inner quotes, without which the shell splits the value
// at its spaces and the linker rejects it:
//
//	go build -ldflags "-X 'main.BuildTime=$(date '+%Y-%m-%d %H:%M:%S %Z')'" ./cmd/elslc
//
// When it is empty -- which is the normal case, since neither `go build` nor
// the Makefile sets it -- buildStamp falls back to the executable's
// modification time.  That is the link time for a binary that has not been
// copied without preserving timestamps, which is good enough for telling two
// builds apart.
var BuildTime string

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
func BuildStamp() string {
	built := "unknown"
	if BuildTime != "" {
		built = BuildTime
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
func CompileStamp(now time.Time) string {
	return fmt.Sprintf("%s compiled %s", sigcomment.Prefix, now.Local().Format(stampFormat))
}

// Branch is the git branch the binary was built from.  Like Version it comes
// from the Makefile at link time:
//
//	go build -ldflags "-X ...buildinfo.Branch=$(git rev-parse --abbrev-ref HEAD)"
//
// Go's own VCS stamping cannot supply it -- debug.ReadBuildInfo records
// vcs.revision, vcs.modified and vcs.time, and there is no branch field -- so a
// plain `go build` leaves this empty and the marker is simply omitted.
//
// It is deliberately confined to --version: CompileStamp does not call
// buildTags, so the `//::` signature comment in emitted scripts is unaffected.
// Had the marker leaked there, every corpus diff and golden test would shift
// per-branch and the sweeps used to catch miscompiles would fill with spurious
// differences.  See buildTags for which states are shown.  Note it describes the CHECKOUT, not the commit -- the same
// commit can sit on several branches or none, and after a merge the name may
// refer to a branch that no longer exists.  The commit is what gets you back to
// the code; this only says where it was built.
var Branch string

// Version is the release this binary claims.  The Makefile sets it at link
// time from the repository's tags:
//
//	go build -ldflags "-X buildinfo.Version=$(git describe --tags --always --dirty)" ./cmd/elslc
//
// A plain `go build` leaves it empty, and versionLine falls back to the module
// version the toolchain records (a tagged `go install` fills that in), then to
// "devel".  A bug report has to be able to say which elslc produced the output,
// and "devel plus a commit" answers that as well as a tag does.
var Version string

// pseudoVersion matches the version the toolchain synthesises for an untagged
// build.  Anchor on the TAIL -- a 14-digit timestamp, a dash, a 12-hex commit --
// because what precedes it varies with the base tag and an earlier pattern that
// assumed a bare "-" before the timestamp matched none of the real forms:
//
//	v0.0.0-20260728230447-70cb91a6450b            (no base tag)
//	v0.10.2-0.20260728230447-70cb91a6450b         (base is a release)
//	v1.2.3-rc.1.0.20260728230447-70cb91a6450b     (base is a pre-release)
//
// Missing these is not cosmetic: the whole point of rejecting them is that a
// pseudo-version is unreadable AND only repeats the commit printed beside it.
var pseudoVersion = regexp.MustCompile(`\d{14}-[0-9a-f]{12}$`)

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

// describeHash matches the "-g<abbrev>" that `git describe` appends after the
// commit distance -- the "g" there is literally "git".
var describeHash = regexp.MustCompile(`-g[0-9a-f]{7,}(-dirty)?$`)

// trimDescribeHash drops the commit out of a `git describe` string, because
// VersionLine prints the commit separately and printing it twice was noise:
//
//	v0.10.1-14-gf33f2dd  ->  v0.10.1-14
//	v0.10.1              ->  v0.10.1      (exactly on a tag: unchanged)
//
// The DISTANCE is deliberately kept.  "v0.10.1-14" says "fourteen commits past
// the release", which is a different claim from "v0.10.1", and a bug report
// that blurs the two sends someone to the wrong tree.  On a real tagged build
// there is no distance, so the line reads "elslc v0.10.1 built from ...".
//
// A "-dirty" suffix survives: git puts it after the hash, and it matters.
func trimDescribeHash(v string) string {
	// $1 keeps a trailing "-dirty", which git appends AFTER the hash.
	return describeHash.ReplaceAllString(v, "$1")
}

// cmdName is the running binary's name, so each command names itself in its
// own --version output instead of every one of them claiming to be elslc.
func cmdName() string {
	path, err := os.Executable()
	if err != nil {
		return "elsl"
	}
	return filepath.Base(path)
}

// describeDistance matches the "-<n>" commit distance that `git describe`
// reports, with an optional "-dirty" after it (trimDescribeHash has already
// removed the "-g<hash>" between them).
var describeDistance = regexp.MustCompile(`-\d+(-dirty)?$`)

// exactReleaseTag reports whether v names a release EXACTLY: a real tag, with
// no commits on top and no uncommitted changes.
//
//	v0.10.1          yes
//	v1.0.0-rc1       yes -- a pre-release tag is still exactly a tag
//	v0.10.1-14       no  -- fourteen commits past it
//	v0.10.1-14-dirty no
//	devel, ""        no
func exactReleaseTag(v string) bool {
	// Must LOOK like a tag.  Checking the shape rather than enumerating
	// placeholders is what stops "devel" slipping through: isReleaseVersion
	// rejects Go's "(devel)" but not our own bare "devel" fallback, and relying
	// on it alone made a detached devel build claim to be a release.
	if !releaseTagShape.MatchString(v) {
		return false
	}
	if strings.HasSuffix(v, "-dirty") || describeDistance.MatchString(v) {
		return false
	}
	return isReleaseVersion(v)
}

// releaseTagShape matches a semver-ish tag: "v" then MAJOR.MINOR.PATCH, with an
// optional pre-release suffix ("v1.0.0-rc1").
var releaseTagShape = regexp.MustCompile(`^v\d+\.\d+\.\d+`)

// buildTags is the parenthetical after the commit.  It flags a build that is
// UNUSUAL and stays empty otherwise, so the ordinary case costs nothing:
//
//	(none)                        main, clean tree
//	(modified)                    uncommitted changes
//	(some-branch)                 built off main
//	(detached)                    built from a detached HEAD
//	(some-branch, modified)       both
//
// The suppression rules are deliberately SEPARATE, because an earlier version
// lumped them into one list and thereby hid a case worth reporting:
//
//   - "main"/"master" are suppressed because they are the EXPECTED state.
//     There is nothing to warn about, and the point of the marker is to stand
//     out.
//   - "" is suppressed because the branch is UNKNOWN, not because it is
//     ordinary -- a build without the Makefile's ldflags cannot know it.  The
//     version field already reads "devel" there, so the build is flagged
//     anyway and a second marker would add nothing.
//   - "HEAD" -- a detached checkout -- is NOT suppressed.  It was, and that was
//     wrong: detached is the state you are in mid-bisect, mid-rebase, or in a
//     worktree, so a binary built there is MORE suspect than one from a named
//     branch, not less.  Silently rendering it as if it were main defeated the
//     whole purpose.
//
// The point is the same as the modified flag: ~/bin is installed from whatever
// is checked out and then used for live testing, so "this did not come from
// main" is worth a warning and "this did" is not worth a character.
func buildTags(branch, version string, modified bool) string {
	var tags []string
	switch branch {
	case "main", "master": // the expected state: say nothing
	case "": // unknown; the version already reads "devel"
	case "HEAD":
		// Detached.  Normally worth saying -- but NOT when the version is an
		// exact release tag, because "detached at a tag" is how a release is
		// built (CI checks the tag out detached), so the marker would read
		// "suspect" on precisely the binary that is least so.  A detached build
		// anywhere else, including 14 commits past a tag, still says so.
		if !exactReleaseTag(version) {
			tags = append(tags, "detached")
		}
	default:
		tags = append(tags, branch)
	}
	if modified {
		tags = append(tags, "modified")
	}
	if len(tags) == 0 {
		return ""
	}
	return " (" + strings.Join(tags, ", ") + ")"
}

// VersionLine is what --version prints: the release, the commit it was built
// from, and when.  One greppable line, with unknown fields degrading to a word
// rather than vanishing, so its shape is stable.
func VersionLine() string {
	v := Version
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
	v = trimDescribeHash(v)
	from := "unknown commit"
	if rev, modified, ok := vcsInfo(); ok {
		from = rev + buildTags(Branch, v, modified)
	}
	built := "unknown build time"
	if BuildTime != "" {
		built = BuildTime
	} else if t, ok := execModTime(); ok {
		built = t.Local().Format(stampFormat)
	}
	return fmt.Sprintf("%s %s built from %s at %s", cmdName(), v, from, built)
}
