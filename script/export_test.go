package script

// Hooks that exist only in the test binary.  A file named *_test.go is not part
// of the shipped package, so nothing here widens the public API; it lets the
// external test package (script_test, where TestMain lives) reach package-level
// state that has no business being exported.

// ForceVerifyOutput turns the emitted-code guard on -- or off -- for every
// parse this process makes, as if every script carried #pragma verify-output.
// TestMain calls it so that a plain `go test ./...` exercises the guard: the
// pragma is opt-in for users and ON in the suite, which is where a miscompile
// should be caught and where a false positive costs only a red build.
func ForceVerifyOutput(on bool) { forceVerify = on }
