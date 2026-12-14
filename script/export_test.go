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

// ForcedVerifyOutput reports the current setting.  A test that has to turn the
// force OFF -- to prove that something ELSE turns the guard on, which is what
// pretty-print does -- uses this to put it back exactly as it found it rather
// than assuming the default.
func ForcedVerifyOutput() bool { return forceVerify }

// ForceVerifyTree turns the per-pass AST invariant check on -- or off -- for
// every parse this process makes, as if every script carried #pragma
// verify-tree.
//
// TestMain sets it, like ForceVerifyOutput (flag -verify-tree, default true):
// the per-pass check is the only one that sees a stale parent pointer (I17),
// and in the suite it costs about 4% of wall time even though it is 41% of the
// WALKS a compile makes.  The tests that measure the default turn it off for
// themselves and put it back (withoutVerifyTree).
func ForceVerifyTree(on bool) { forceVerifyTree = on }

// ForcedVerifyTree reports the current setting, so a test can restore what it
// found rather than assuming the default.
func ForcedVerifyTree() bool { return forceVerifyTree }
