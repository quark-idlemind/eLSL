all: elslc elslhelper elslimport elslsim

install: elslc/install elslhelper/install elslimport/install elslsim/install
elslc:
	(cd script && make)
	go build ./cmd/elslc

elslc/install:
	(cd script && make)
	go install ./cmd/elslc

elslhelper:
	go build ./cmd/elslhelper

elslhelper/install:
	go install ./cmd/elslhelper

elslimport:
	go build ./cmd/elslimport

elslimport/install:
	go install ./cmd/elslimport

elslsim:
	go build ./cmd/elslsim

elslsim/install:
	go install ./cmd/elslsim
