all: elslc elslhelper elslimport elslsim

install: elslc/install elslhelper/install elslimport/install elslsim/install
elslc:
	(cd script && make)
	go build -buildvcs=false ./cmd/elslc

elslc/install:
	(cd script && make)
	go install -buildvcs=false ./cmd/elslc

elslhelper:
	go build -buildvcs=false ./cmd/elslhelper

elslhelper/install:
	go install -buildvcs=false ./cmd/elslhelper

elslimport:
	go build -buildvcs=false ./cmd/elslimport

elslimport/install:
	go install -buildvcs=false ./cmd/elslimport

elslsim:
	go build -buildvcs=false ./cmd/elslsim

elslsim/install:
	go install -buildvcs=false ./cmd/elslsim
