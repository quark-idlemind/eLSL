all: lslparse lslhelper lslimport

install: lslparse/install lslhelper/install lslimport/install
lslparse:
	(cd script && make)
	go build -buildvcs=false ./cmd/lslparse

lslparse/install:
	(cd script && make)
	go install -buildvcs=false ./cmd/lslparse

lslhelper:
	go build -buildvcs=false ./cmd/lslhelper

lslhelper/install:
	go install -buildvcs=false ./cmd/lslhelper

lslimport:
	go build -buildvcs=false ./cmd/lslimport

lslimport/install:
	go install -buildvcs=false ./cmd/lslimport
