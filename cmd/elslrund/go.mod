// A module of its own, and not part of eLSL's.
//
// eLSL is a transpiler with five small dependencies, and a caller doing `go
// install .../cmd/elslc' should not drag gRPC, protobuf and half of
// golang.org/x behind it for a daemon it is not building.  Go leaves a
// directory holding its own go.mod out of the parent module entirely, which
// is exactly the boundary wanted here: `go build ./...' at the top of the
// repository still builds eLSL, and this is built from this directory.
//
// slgo is where script.proto lives and is the single source of truth for
// the contract, so it is required by version like any other dependency.
// Copying the generated stubs in here would buy independence and pay for
// it with two contracts that can drift, which is the one failure this
// daemon cannot detect in itself.
//
// eLSL itself is replaced with the checkout above, and that one stays.
// This daemon is part of that repository and has to build against the
// working tree: a released eLSL is a version of the simulator without
// whatever the branch in hand is changing about it -- v0.10.2 has no
// Sim.Abort, and a daemon built against it could not stop a runaway
// script at all.
module github.com/quark-idlemind/elsl/cmd/elslrund

go 1.26.1

require (
	github.com/pborman/getopt/v2 v2.1.0
	github.com/pborman/options v1.5.0
	github.com/quark-idlemind/elsl v0.10.2
	github.com/quark-idlemind/slgo v0.1.0
	google.golang.org/grpc v1.83.0
)

require (
	github.com/pborman/indent v1.2.1 // indirect
	golang.org/x/net v0.55.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
	golang.org/x/text v0.40.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect
	google.golang.org/protobuf v1.36.11 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/quark-idlemind/elsl => ../..
