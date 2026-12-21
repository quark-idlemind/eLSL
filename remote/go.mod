// A module of its own, and not part of eLSL's, for the same reason elslrund
// was one: eLSL is a transpiler with five small dependencies, and a caller
// doing `go install .../cmd/elslc' should not drag gRPC, protobuf and half of
// golang.org/x behind it for a server it is not building.  Go leaves a
// directory holding its own go.mod out of the parent module entirely, so `go
// build ./...' at the top of the repository still builds eLSL alone.
//
// eLSL itself is replaced with the checkout above: the server is that
// checkout's compiler, and has to build against the working tree.
module github.com/quark-idlemind/elsl/remote

go 1.26.1

require (
	github.com/fsnotify/fsnotify v1.9.0
	github.com/pborman/getopt/v2 v2.1.0
	github.com/pborman/options v1.5.0
	github.com/quark-idlemind/elsl v0.0.0
	google.golang.org/grpc v1.83.0
	google.golang.org/protobuf v1.36.11
)

require (
	github.com/pborman/indent v1.2.1 // indirect
	golang.org/x/net v0.55.0 // indirect
	golang.org/x/sys v0.45.0 // indirect
	golang.org/x/text v0.37.0 // indirect
	google.golang.org/genproto v0.0.0-20210811021853-ddbe55d93216 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/quark-idlemind/elsl => ..
