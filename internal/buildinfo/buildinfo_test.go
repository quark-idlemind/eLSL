package buildinfo

import "testing"

// trimDescribeHash drops the commit from a `git describe` string because
// VersionLine prints the commit separately.  The distance must survive --
// "v0.10.1-14" and "v0.10.1" are different claims -- and so must "-dirty",
// which git appends AFTER the hash (the first version of the regex was
// end-anchored and silently did nothing on a dirty tree).
func TestTrimDescribeHash(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"v0.10.1-14-gf33f2dd", "v0.10.1-14"},
		{"v0.10.1-14-gf33f2dd-dirty", "v0.10.1-14-dirty"},
		{"v0.10.1", "v0.10.1"}, // exactly on a tag
		{"v0.10.1-dirty", "v0.10.1-dirty"},
		{"v1.0.0-1-gabcdef1234567", "v1.0.0-1"}, // longer abbreviation
		{"devel", "devel"},
		{"", ""},
		{"f33f2dd", "f33f2dd"},                                     // --always with no tag in history
		{"v0.10.1-14-gf33f2dd-extra", "v0.10.1-14-gf33f2dd-extra"}, // not a describe suffix
	} {
		if got := trimDescribeHash(c.in); got != c.want {
			t.Errorf("trimDescribeHash(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The version line must never lose the fields it promises, whatever is unknown:
// a bug report has to be able to name the build.
func TestVersionLineShape(t *testing.T) {
	saved := Version
	defer func() { Version = saved }()
	Version = "v0.10.1-14-gf33f2dd"
	got := VersionLine()
	for _, want := range []string{"v0.10.1-14", "built from", " at "} {
		if !contains(got, want) {
			t.Errorf("VersionLine() = %q, missing %q", got, want)
		}
	}
	if contains(got, "gf33f2dd") {
		t.Errorf("VersionLine() = %q still repeats the commit inside the version", got)
	}
}

// A pseudo-version must never reach the output: it is unreadable and only
// repeats the commit printed next to it.  The original pattern assumed a bare
// "-" before the timestamp and so matched none of the forms the toolchain
// actually emits when a base tag exists -- which is every build of this repo.
func TestPseudoVersionRejected(t *testing.T) {
	for _, v := range []string{
		"v0.0.0-20260728230447-70cb91a6450b",
		"v0.10.2-0.20260728230447-70cb91a6450b",
		"v1.2.3-rc.1.0.20260728230447-70cb91a6450b",
		"(devel)", "",
	} {
		if isReleaseVersion(v) {
			t.Errorf("isReleaseVersion(%q) = true, want false", v)
		}
	}
	for _, v := range []string{"v0.10.1", "v1.0.0", "v0.10.1-14"} {
		if !isReleaseVersion(v) {
			t.Errorf("isReleaseVersion(%q) = false, want true", v)
		}
	}
}

// buildTags flags only UNUSUAL builds.  The ordinary case -- main, clean tree --
// must cost nothing, since the whole point of the marker is that it stands out.
func TestBuildTags(t *testing.T) {
	for _, c := range []struct {
		branch   string
		version  string
		modified bool
		want     string
	}{
		{"main", "v0.10.1-14", false, ""},            // the common case: silent
		{"master", "v0.10.1-14", false, ""},          // ditto, other convention
		{"", "v0.10.1-14", false, ""},                // unstamped (plain go build)
		{"HEAD", "v0.10.1-14", false, " (detached)"}, // detached IS worth reporting
		{"main", "v0.10.1-14", true, " (modified)"},
		{"", "v0.10.1-14", true, " (modified)"},
		{"HEAD", "v0.10.1-14", true, " (detached, modified)"},
		{"no-fold-euler2rot", "v0.10.1-14", false, " (no-fold-euler2rot)"},
		{"no-fold-euler2rot", "v0.10.1-14", true, " (no-fold-euler2rot, modified)"},
		// A release is built by checking the tag out DETACHED, so the marker
		// must stay silent there or it would read "suspect" on the least
		// suspect binary there is.  Anywhere else detached still says so.
		{"HEAD", "v0.10.1", false, ""},
		{"HEAD", "v1.0.0-rc1", false, ""},
		{"HEAD", "v0.10.1", true, " (modified)"},
		{"HEAD", "v0.10.1-14", false, " (detached)"},
		{"HEAD", "v0.10.1-14-dirty", false, " (detached)"},
		{"HEAD", "devel", false, " (detached)"},
	} {
		if got := buildTags(c.branch, c.version, c.modified); got != c.want {
			t.Errorf("buildTags(%q, %q, %v) = %q, want %q", c.branch, c.version, c.modified, got, c.want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
