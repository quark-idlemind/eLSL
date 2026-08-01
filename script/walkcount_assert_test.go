package script

// Script counts its walks; if that ever stops being true this says so.
//
// This assertion lives in a TEST file, not beside the type, and that placement is
// load-bearing.  types_generated.go is built in two phases (see script/Makefile):
// generators/fake writes a STUB so the package compiles, then generators/generate
// runs AGAINST that package to emit the real methods.  The stub deliberately has
// no GetWalkCount, so a compile-time assertion in a non-test file makes the stub
// phase fail to build -- which makes `go run ${GENERATE}` fail, leaves an empty
// types_generated.gox, and silently regenerates types_generated.go as the stub.
// `make install` then fails to build the compiler at all.
//
// Test files are not part of that build, so the check still fires on every
// `go test` and costs nothing at generation time.
var _ WalkCounter = (*Script)(nil)
