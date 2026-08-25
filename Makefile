# VERSION stamps the binaries so `--version` can name the build.  elslc and
# elslhelper both report it, from internal/buildinfo, so the two agree.  git
# describe gives the last tag plus the distance and commit ("v0.10.0-16-gf2b586"),
# and "-dirty" when the tree has uncommitted changes; a build from a tarball
# with no git falls back to the module version the toolchain records.
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null)
# BRANCH marks a binary built off main.  ~/bin is installed from whatever is
# checked out and then used for live testing, so "this did not come from main"
# is worth flagging; main and a detached HEAD print nothing.  Go's VCS stamping
# has no branch field, so this can only come from here.
BRANCH := $(shell git rev-parse --abbrev-ref HEAD 2>/dev/null)
LDFLAGS := -ldflags "-X github.com/quark-idlemind/elsl/internal/buildinfo.Version=$(VERSION) \
                     -X github.com/quark-idlemind/elsl/internal/buildinfo.Branch=$(BRANCH)"

# Every target here is a command, not a file -- and two of them (elslc,
# elslsim, ...) share a name with the binary `go build` drops in this
# directory, so without .PHONY make sees that file, decides the target is up to
# date, and hands back a STALE binary.
.PHONY: all install \
	elslc elslc/install \
	elslhelper elslhelper/install \
	elslimport elslimport/install \
	elslsim elslsim/install \
	elslsize elslsize/install \
	elslrund elslrund/install

# elslrund is deliberately not in `all'.  It is a module of its own, because
# it needs gRPC and a checkout of the slgo repository for script.proto and
# eLSL itself needs neither -- so a plain `make' on a machine without them
# still builds everything eLSL is.  Ask for elslrund by name.
all: elslc elslhelper elslimport elslsim elslsize

install: elslc/install elslhelper/install elslimport/install elslsim/install elslsize/install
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
	go build $(LDFLAGS) ./cmd/elslimport

elslimport/install:
	go install $(LDFLAGS) ./cmd/elslimport

elslsim:
	go build $(LDFLAGS) ./cmd/elslsim

elslsim/install:
	go install $(LDFLAGS) ./cmd/elslsim

elslsize:
	go build $(LDFLAGS) ./cmd/elslsize

elslsize/install:
	go install $(LDFLAGS) ./cmd/elslsize

# Built from its own directory, because it is its own module: `go build
# ./cmd/elslrund' from here would be building a path this module does not
# contain.  The version stamp is the same one, and reaches the same
# internal/buildinfo through the module's replace directive.
elslrund:
	(cd cmd/elslrund && go build $(LDFLAGS) .)

elslrund/install:
	(cd cmd/elslrund && go install $(LDFLAGS) .)
