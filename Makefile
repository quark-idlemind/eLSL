# VERSION stamps the binaries so `--version` can name the build.  elslc and
# elslhelper both report it, from internal/buildinfo, so the two agree.  git
# describe gives the last tag plus the distance and commit ("v0.10.0-16-gf2b586"),
# and "-dirty" when the tree has uncommitted changes; a build from a tarball
# with no git falls back to the module version the toolchain records.
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null)
LDFLAGS := -ldflags "-X github.com/quark-idlemind/elsl/internal/buildinfo.Version=$(VERSION)"

# Every target here is a command, not a file -- and two of them (elslc,
# elslsim, ...) share a name with the binary `go build` drops in this
# directory, so without .PHONY make sees that file, decides the target is up to
# date, and hands back a STALE binary.
.PHONY: all install \
	elslc elslc/install \
	elslhelper elslhelper/install \
	elslimport elslimport/install \
	elslsim elslsim/install

all: elslc elslhelper elslimport elslsim

install: elslc/install elslhelper/install elslimport/install elslsim/install
elslc:
	(cd script && make)
	go build $(LDFLAGS) ./cmd/elslc

elslc/install:
	(cd script && make)
	go install $(LDFLAGS) ./cmd/elslc

elslhelper:
	go build $(LDFLAGS) ./cmd/elslhelper

elslhelper/install:
	go install $(LDFLAGS) ./cmd/elslhelper

elslimport:
	go build ./cmd/elslimport

elslimport/install:
	go install ./cmd/elslimport

elslsim:
	go build ./cmd/elslsim

elslsim/install:
	go install ./cmd/elslsim
