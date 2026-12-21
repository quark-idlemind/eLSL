package elslc

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// definitionsCache is a minimal but functional definitions cache: enough events,
// functions, and constants to parse the small scripts these tests compile.  The
// leading "#" line mimics the comment the real cache format requires.
//
// The constants are eight rather than the one the scripts here need, because
// TestRunAttributeIsReproducible needs enough of them that Go's randomized map
// order would show.
//
// That randomization is a ROTATION, not a shuffle, so eight constants give
// eight orders and not 8! = 40320 of them: a map this small is one group of
// eight slots, and `range` starts at a randomly chosen slot and wraps.
// Measured with exactly these eight keys on go1.26.1 -- 200000 ranges produced
// 8 distinct orders, every one a rotation of the others, each drawn about an
// eighth of the time.  So an unsorted build has 1 chance in 8 of laying the
// constants out the way the first run did, and 1 in 8^4 = 4096 of doing it for
// all four comparisons TestRunAttributeIsReproducible makes.
//
// The start slot is drawn afresh at every `range`, not once per process, which
// is what lets a test that compiles five times IN ONE PROCESS see the
// randomization at all.
const definitionsCache = `#
constants:
  PI:
    type: float
    value: "3.14159"
  TWO_PI:
    type: float
    value: "6.28318"
  PI_BY_TWO:
    type: float
    value: "1.57079"
  DEG_TO_RAD:
    type: float
    value: "0.01745"
  RAD_TO_DEG:
    type: float
    value: "57.29578"
  SQRT2:
    type: float
    value: "1.41421"
  TRUE:
    type: integer
    value: "1"
  FALSE:
    type: integer
    value: "0"
events:
  state_entry:
    arguments: []
  touch_start:
    arguments: [{num_detected: {type: integer}}]
functions:
  llSay:
    arguments: [{channel: {type: integer}}, {msg: {type: string}}]
  llOwnerSay:
    arguments: [{msg: {type: string}}]
  llRemoteLoadScript:
    deprecated: true
    arguments: [{target: {type: key}}, {name: {type: string}}, {pin: {type: integer}}, {running: {type: integer}}]
`

// writeCache writes definitionsCache to a fresh temp file and returns its path.
// The file's modification time is "now" so CheckCache accepts it without any
// network access to the definitions source.
func writeCache(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lsl_definitions.yaml")
	if err := os.WriteFile(path, []byte(definitionsCache), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeScript writes src into a temp file and returns its path.
func writeScript(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script.lsl")
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

// runArgs runs the program with --norc and a private definitions cache injected,
// returning the exit code plus captured stdout/stderr.
func runArgs(t *testing.T, extra ...string) (int, string, string) {
	t.Helper()
	cache := writeCache(t)
	argv := append([]string{"--norc", "--defcache", cache}, extra...)
	var stdout, stderr bytes.Buffer
	code := run(argv, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunDecodeFromStdin(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	code := run([]string{"--norc", "--decode"}, strings.NewReader("default {}\n"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
	}
	if got := stdout.String(); got != "default {}\n" {
		t.Fatalf("stdout = %q, want input echoed by --decode", got)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunDeps(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	inc := filepath.Join(dir, "lib.h")
	if err := os.WriteFile(inc, []byte("integer libv = 1;\n"), 0644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "main.lsl")
	if err := os.WriteFile(src, []byte("#include \"lib.h\"\ndefault { state_entry() { } }\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// "-e" (errors as comments, exit 0) matches how elslhelper invokes elslc
	// and keeps the minimal test definitions cache -- which lacks most ll*
	// builtins the side-effect table names -- from failing the run; the depend
	// lines are emitted before any of that, at the top of stdout.
	code, stdout, stderr := runArgs(t, "--deps", "-e", "-I", dir, src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if want := "//# depend: " + inc + "\n"; !strings.Contains(stdout, want) {
		t.Errorf("stdout = %q, want it to contain %q", stdout, want)
	}

	// Without --deps there are no depend lines at all.
	_, stdout2, _ := runArgs(t, "-e", "-I", dir, src)
	if strings.Contains(stdout2, "//# depend:") {
		t.Errorf("stdout = %q, want no depend lines without --deps", stdout2)
	}
}

func TestRunTooManyInputs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	code := run([]string{"--norc", "a.lsl", "b.lsl"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "at most one source file may be given") {
		t.Fatalf("stderr = %q, want too-many-inputs message", stderr.String())
	}
}

func TestParseArgsUnknownFlag(t *testing.T) {
	var stderr bytes.Buffer
	_, _, _, code := parseArgs([]string{"--bogus"}, &stderr)
	if code != 1 {
		t.Fatalf("parseArgs exit = %d, want 1", code)
	}
	if stderr.Len() == 0 {
		t.Fatalf("parseArgs wrote no diagnostic for unknown flag")
	}
}

// TestRunStandardScript exercises the main compile path: file read, definitions
// load, parse, and final script printing.
func TestRunStandardScript(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { } }\n")
	code, stdout, stderr := runArgs(t, "--std", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "state_entry") {
		t.Fatalf("stdout = %q, want compiled script", stdout)
	}
}

func TestRunInfo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { } }\n")
	code, stdout, stderr := runArgs(t, "--std", "--info", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "Number of optimization 1 passes:") {
		t.Fatalf("stdout = %q, want optimization pass info", stdout)
	}
}

func TestRunComment(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { } }\n")
	code, stdout, stderr := runArgs(t, "--std", "--comment", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, string(start)) || !strings.Contains(stdout, string(stop)) {
		t.Fatalf("stdout = %q, want original-source comment markers", stdout)
	}
}

func TestRunEncodedComment(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { } }\n")
	code, stdout, stderr := runArgs(t, "--std", "--encode", "--comment", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	// The --encode comment path emits an encoded blob, not the plaintext
	// "Do not edit" markers.
	if strings.Contains(stdout, string(start)) {
		t.Fatalf("stdout = %q, want encoded comment, not plaintext markers", stdout)
	}
	if strings.TrimSpace(stdout) == "" {
		t.Fatalf("stdout empty, want encoded output")
	}
}

func TestRunNoCode(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { } }\n")
	code, stdout, stderr := runArgs(t, "--std", "-n", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "state_entry") {
		t.Fatalf("stdout = %q, want no code emitted under -n", stdout)
	}
}

func TestRunPrettyPrint(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	// --pp implies --std and --noopt, so the (otherwise dead) call survives.
	src := writeScript(t, "default { state_entry() { llOwnerSay(\"hi\"); } }\n")
	code, stdout, stderr := runArgs(t, "--pp", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "llOwnerSay") {
		t.Fatalf("stdout = %q, want call preserved under --pp/--noopt", stdout)
	}
}

func TestRunCXRef(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "integer g; default { state_entry() { g = 1; } }\n")
	code, stdout, stderr := runArgs(t, "--std", "--cxref", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "g") {
		t.Fatalf("stdout = %q, want cross-reference for g", stdout)
	}
}

func TestRunErrorsAsComments(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { )( } }\n")
	code, stdout, stderr := runArgs(t, "--std", "--errors", src)
	// With --errors the parse error is emitted to stdout as a comment and the
	// program does not fail fatally.
	if code != 0 {
		t.Fatalf("run exit = %d, want 0 with --errors; stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "syntax error") && !strings.Contains(stdout, "// ") {
		t.Fatalf("stdout = %q, want error emitted as comment", stdout)
	}
}

func TestRunFatalErrorToStderr(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { )( } }\n")
	code, _, stderr := runArgs(t, "--std", src)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1 on fatal parse error", code)
	}
	if !strings.Contains(stderr, "syntax error") {
		t.Fatalf("stderr = %q, want syntax error", stderr)
	}
}

func TestRunMissingPreamble(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { } }\n")
	missing := filepath.Join(t.TempDir(), "nope.lsl")
	code, _, stderr := runArgs(t, "--std", "--preamble", missing, src)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1 on missing preamble", code)
	}
	if stderr == "" {
		t.Fatalf("stderr empty, want preamble read error")
	}
}

// TestRunNoStates covers the three state-less shapes that used to print
// nothing and exit 0: a comment-only file, an empty file, and a header of
// globals and functions.  SL rejects all three, so elslc must too.
func TestRunNoStates(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, tc := range []struct{ name, src string }{
		{"comment only", "// just a comment\n"},
		{"empty", ""},
		{"functions only", "integer g = 1;\nadd() { g = g + 1; }\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := writeScript(t, tc.src)
			code, stdout, stderr := runArgs(t, "--std", src)
			if code != 1 {
				t.Fatalf("run exit = %d, want 1 for a script with no states", code)
			}
			if !strings.Contains(stderr, "no states defined") {
				t.Errorf("stderr = %q, want the no-states diagnostic", stderr)
			}
			if strings.TrimSpace(stdout) != "" {
				t.Errorf("stdout = %q, want no code emitted", stdout)
			}
		})
	}
}

// TestRunNoStatesAsComment pins the --errors behaviour: elslhelper runs elslc
// with -e and expects diagnostics as comments and a zero exit.
func TestRunNoStatesAsComment(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "// just a comment\n")
	code, stdout, stderr := runArgs(t, "--std", "--errors", src)
	if code != 0 {
		t.Fatalf("run exit = %d, want 0 with --errors; stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "// ") || !strings.Contains(stdout, "no states defined") {
		t.Fatalf("stdout = %q, want the no-states diagnostic as a comment", stdout)
	}
}

// TestRunCXRefNoStates: --cxref is a query mode that emits no code, so it stays
// usable on a state-less fragment such as an include file.
func TestRunCXRefNoStates(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "integer g;\nadd() { g = g + 1; }\n")
	code, stdout, stderr := runArgs(t, "--std", "--cxref", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "g") {
		t.Fatalf("stdout = %q, want cross-reference for g", stdout)
	}
}

// TestRunPPNoStates pins the --pp side of T33, and it is a deliberate change of
// behaviour: --pp used to refuse a state-less file, because the old driver-side
// check ran on every mode that reached it and --pp reached it.
//
// It should not.  --pp emits no script -- it skips Translate entirely and its
// output is its input, reformatted -- so "an LSL script must have at least a
// default state" is not a claim it is making, and reformatting a header or an
// include file is a thing people want to do.  The requirement now belongs to
// script.CheckStates, which --pp does not reach, and elslc leaves
// LSLParse.RequireStates clear for it.
//
// The three shapes are TestRunNoStates', so the pair reads as the one decision
// it is: refused when compiling, reformatted when pretty-printing.
func TestRunPPNoStates(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, tc := range []struct{ name, src, want string }{
		{"comment only", "// just a comment\n", ""},
		{"empty", "", ""},
		{"functions only", "integer g = 1;\nadd() { g = g + 1; }\n", "add()"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := writeScript(t, tc.src)
			code, stdout, stderr := runArgs(t, "--std", "--pp", src)
			if code != 0 {
				t.Fatalf("run exit = %d, want 0: --pp reformats a fragment; stderr = %q", code, stderr)
			}
			if strings.Contains(stdout, "no states") || strings.Contains(stderr, "no states") {
				t.Errorf("--pp still reports the no-states diagnostic; stdout = %q stderr = %q",
					stdout, stderr)
			}
			if tc.want != "" && !strings.Contains(stdout, tc.want) {
				t.Errorf("stdout = %q, want the reformatted source containing %q", stdout, tc.want)
			}
		})
	}
}

func TestRunPathOverride(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { } }\n")
	code, stdout, stderr := runArgs(t, "--std", "--path", "custom.lsl", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "state_entry") {
		t.Fatalf("stdout = %q, want compiled script", stdout)
	}
}

// TestRunAttributeIsReproducible pins that two --attribute runs of one source
// agree byte for byte.
//
// The builtin constants are substituted from a buffer elslc synthesizes, and
// the loop that built it ranged over a map, so every constant landed on a
// different LINE of that buffer on each run and the `#line` --attribute prints
// for a substituted constant changed run to run (C45).  Nothing else prints a
// builtin's origin, so this was the one output mode that could not be
// regression-tested by comparing bytes -- which is what this test does.
func TestRunAttributeIsReproducible(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	// The constants have to reach the OUTPUT to carry a #path, so they are
	// mixed with a runtime value rather than folded away into one string.
	src := writeScript(t, "default { touch_start(integer n) { llOwnerSay((string)(PI * (float)n + DEG_TO_RAD + SQRT2)); llSay(TRUE, \"x\"); } }\n")
	code, first, stderr := runArgs(t, "--attribute", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(first, "$internal constants$") {
		t.Fatalf("stdout = %q, want a #path for the substituted constants", first)
	}
	for i := 0; i < 4; i++ {
		_, again, _ := runArgs(t, "--attribute", src)
		if again != first {
			t.Fatalf("--attribute run %d differs from the first:\n%s\nwant:\n%s", i+2, again, first)
		}
	}
}

// callTree returns the "// Call Tree" block of a compile, ending at the blank
// line that closes it.
func callTree(out string) string {
	i := strings.Index(out, "// Call Tree")
	if i < 0 {
		return ""
	}
	rest := out[i:]
	if j := strings.Index(rest, "\n\n"); j >= 0 {
		return rest[:j]
	}
	return rest
}

// TestRunCallTreeOrderIsStable pins the order #pragma print-call-tree prints
// its callers in.
//
// The tree is sorted case-insensitively, so two names differing only in case
// compare EQUAL, and the tie was settled by whatever order a map handed the
// names over -- different per process.  Three files in the reference corpus
// print two different call trees run to run because of it (H18).
//
// The fix has two halves and this test fails without either.  Collecting the
// names with sortedKeys is what makes the base order not the map's: with the
// map-order collection restored, the test failed 40 times out of 40 separate
// `go test` processes.  Sorting them STABLY is what makes the tie fall to byte
// order rather than to an artifact of the unstable sort's partitioning: with
// sort.Slice restored and sortedKeys kept, `a` comes out ahead of `A` -- but
// only once the caller count passes Go's insertion-sort cutoff, which is why
// this script has twelve pairs rather than the two the corpus files have.
//
// Go re-randomizes map iteration on every execution of a range statement, so
// eight compiles in ONE process are eight independent orders and an in-process
// test can see this.
func TestRunCallTreeOrderIsStable(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	const letters = "ABCDEFGHIJKL"
	var src, want strings.Builder
	for _, u := range letters {
		l := u + 'a' - 'A'
		fmt.Fprintf(&src, "%c() { llOwnerSay(\"x\"); }\n%c() { llOwnerSay(\"x\"); }\n", u, l)
	}
	src.WriteString("default { state_entry() {")
	for _, u := range letters {
		fmt.Fprintf(&src, " %c(); %c();", u, u+'a'-'A')
	}
	src.WriteString(" } }\n")

	// The default state first with its callees sorted by byte, then every
	// caller case-insensitively by name, the tie broken by byte.
	want.WriteString("// Call Tree\n//\n//   default-state_entry\n")
	for _, u := range letters {
		fmt.Fprintf(&want, "//     %c\n", u)
	}
	for _, u := range letters {
		fmt.Fprintf(&want, "//     %c\n", u+'a'-'A')
	}
	for _, u := range letters {
		fmt.Fprintf(&want, "//   %c\n//   %c\n", u, u+'a'-'A')
	}
	want.WriteString("//")

	path := writeScript(t, src.String())
	for i := 0; i < 8; i++ {
		code, out, stderr := runArgs(t, "-P", "print-call-tree", path)
		if code != 0 {
			t.Fatalf("run exit = %d, stderr = %q", code, stderr)
		}
		if got := callTree(out); got != want.String() {
			t.Fatalf("call tree of run %d:\n%s\nwant:\n%s", i+1, got, want.String())
		}
	}
}

// TestRunRCUnknownDirectivesAreReportedInOrder pins the order the rc-file
// diagnostics come out in.  processRC collects the directives into a map and
// the loop that acts on them ranged over it, so a file with several unknown
// directives reported them in a rotation chosen per process (H18).
//
// The assertion is that eight runs agree AND that they agree on the SORTED
// order: eight runs of the unfixed build agreeing with each other is what a
// bare self-comparison would miss.  Eight directives rather than the two that
// make the point, because map iteration starts at a random slot of a bucket and
// not at a random KEY -- with four directives in an eight-slot bucket the
// unfixed build already printed them sorted 62% of the time, and eight runs
// agreeing by chance was measured at 1 in 20.  With eight it is 11% a run.
func TestRunRCUnknownDirectivesAreReportedInOrder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	names := []string{".aaa", ".bbb", ".ccc", ".ddd", ".eee", ".fff", ".ggg", ".hhh"}
	var rc, want strings.Builder
	for i, n := range names {
		fmt.Fprintf(&rc, "%s=%d\n", n, i)
		fmt.Fprintf(&want, "%s: unknown directive\n", n)
	}
	if err := os.WriteFile(filepath.Join(dir, ".elslrc"), []byte(rc.String()), 0644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "script.lsl")
	if err := os.WriteFile(src, []byte("default { state_entry() { llOwnerSay(\"x\"); } }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	cache := writeCache(t)
	for i := 0; i < 8; i++ {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"--defcache", cache, src}, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
		}
		if got := stderr.String(); got != want.String() {
			t.Fatalf("stderr of run %d = %q, want %q", i+1, got, want.String())
		}
	}
}

// TestRunAttributeAttributesACaseToItsOwnLine pins where --attribute says a
// switch case came from.
//
// A `$case` is lowered to an `if` and a block, both stamped with the case's
// position, and --attribute emits that position as `#line`.  Before C44 a
// `$case`/`$default` took its position from the empty production that opens its
// scope, so every case in a switch reported the switch body's `{` -- which was
// visible as a wrong E3005 and, silently, as a wrong `#line` for every case
// body in every script with a switch.  The improvement was unrecorded and
// unpinned (H17); this is the pin.
//
// `#line` is 0-based, so source line 5 is `#line 4`.  The assertions are on the
// `if` and the `{` because those are the two tokens that moved: the calls
// inside the case bodies already carried their own line.
func TestRunAttributeAttributesACaseToItsOwnLine(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "#pragma enhanced\n"+ // line 1
		"default { touch_start(integer n) {\n"+ // line 2
		"    integer a = n;\n"+ // line 3
		"    $switch (a) {\n"+ // line 4
		"    $case 1: llOwnerSay(\"1\");\n"+ // line 5
		"    $case 2: llOwnerSay(\"2\");\n"+ // line 6
		"    }\n} }\n")
	code, out, stderr := runArgs(t, "--attribute", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	// The `$switch` line is 4, so `#line 3` is what the old behavior printed.
	// It still appears for the switch SUBJECT, which really is on that line,
	// so the tokens have to be part of the assertion.
	for _, want := range []string{"#line 4\nif\n", "#line 4\n{\n", "#line 5\nif\n", "#line 5\n{\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout does not contain %q, want each case attributed to its own line:\n%s", want, out)
		}
	}
	for _, bad := range []string{"#line 3\nif\n", "#line 3\n{\n"} {
		if strings.Contains(out, bad) {
			t.Errorf("stdout contains %q, want no case attributed to the switch body's `{`:\n%s", bad, out)
		}
	}
}

// TestRunStdinIsNamed pins what a piped compile calls its input.  Every
// diagnostic renders as "file:line[:column]", and with no name at all the
// deprecation warning came out as "(:3)" -- an empty name and a bare colon --
// while errors fell back to a bare "Line 3:20" that reads like prose (U9).
// "<stdin>" is the name, which is what the no-states message already called the
// same input, and --path still overrides it (elslhelper passes the real script
// name that way).
func TestRunStdinIsNamed(t *testing.T) {
	// A deprecated call for the warning, and a type error for the error: the
	// two diagnostics render the position differently ("(%s:%d)" vs
	// "%s:%d:%d"), and only the first is what U9 reported.
	const warns = "default\n{\n    state_entry() { llRemoteLoadScript(\"a\", \"b\", 1, 2); }\n}\n"
	const errs = "default\n{\n    state_entry() { integer x = \"a\"; }\n}\n"

	for _, tt := range []struct {
		name string
		src  string
		args []string
		want string
	}{
		{"warning", warns, nil, "(<stdin>:3)"},
		{"error", errs, nil, "<stdin>:3:20"},
		{"--path still wins", warns, []string{"--path", "real.lsl"}, "(real.lsl:3)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			cache := writeCache(t)
			argv := append([]string{"--norc", "--defcache", cache}, tt.args...)
			var stdout, stderr bytes.Buffer
			run(argv, strings.NewReader(tt.src), &stdout, &stderr)
			got := stdout.String() + stderr.String()
			if !strings.Contains(got, tt.want) {
				t.Fatalf("output = %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

// TestRunCRLFInputMatchesLF covers the one thing the parser's own line-ending
// normalization does not reach: the copy of the source that -c embeds in the
// output.  The compiler normalizes its input regardless, so a CRLF file
// compiled without -c was already byte-identical to the LF form once C54 was
// fixed -- but -c writes `data` straight into the "original code" comment
// block, and a Windows-saved file put a raw CR on every line of it.
//
// Asserted against the LF form rather than against a literal, so the test says
// "these two are the same compile" and not "the output looks like this".
func TestRunCRLFInputMatchesLF(t *testing.T) {
	// A keyword flush against the line ending is the shape C54 broke on; -c
	// carries the whole file through, so the rest of it is covered too.
	const lf = "default\n{\n    state_entry()\n    {\n        llOwnerSay(\"hi\");\n    }\n}\n"

	compile := func(src string, args ...string) string {
		t.Helper()
		t.Setenv("HOME", t.TempDir())
		cache := writeCache(t)
		// --path fixes the reported name, so the two runs cannot differ
		// merely by which temp file they read.
		argv := append([]string{"--norc", "--defcache", cache, "--std", "--path", "x.lsl"}, args...)
		var stdout, stderr bytes.Buffer
		if code := run(argv, strings.NewReader(src), &stdout, &stderr); code != 0 {
			t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
		}
		return stdout.String()
	}

	for _, mode := range []struct {
		name string
		args []string
	}{
		{"plain", nil},
		{"--comment", []string{"--comment"}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			want := compile(lf, mode.args...)
			for _, form := range []struct{ name, src string }{
				{"CRLF", strings.ReplaceAll(lf, "\n", "\r\n")},
				{"CR", strings.ReplaceAll(lf, "\n", "\r")},
			} {
				got := compile(form.src, mode.args...)
				if strings.ContainsRune(got, '\r') {
					t.Errorf("%s: output holds a raw CR: %q", form.name, got)
				}
				if got != want {
					t.Errorf("%s output differs from LF\n got: %q\nwant: %q", form.name, got, want)
				}
			}
		})
	}
}

// TestRunTestFileDecodeErrorIsReported is the legibility half of T30.
//
// elslc compiles a test-case file as its first case's INPUT:, and it used to
// swallow the decode error while doing it (`err == nil && len(tests) > 0`).  So
// a fixture with a mis-typed keyword -- or one whose line endings had been
// rewritten, which is the defect T30 is about -- was compiled as though the
// whole file were LSL, and what came out was a syntax error naming the LINE OF
// THE PROGRAM: "Invalid line: OUTPUT" on stderr followed by "2:0 syntax error:
// unexpected IDENTIFIER", neither of which says the file is malformed.
//
// The three cases below are the three answers DecodeTest can give, and the point
// is that the command distinguishes them.  The last one is the reason the
// (nil, nil) contract for a non-test file matters here rather than only in the
// harness: elslc calls DecodeTest on EVERY file it is handed.
func TestRunTestFileDecodeErrorIsReported(t *testing.T) {
	const good = "NAME:\tone\nINPUT:\n\tdefault { state_entry() { llOwnerSay(\"hi\"); } }\n"

	for _, c := range []struct {
		name     string
		src      string
		wantCode int
		wantErr  string // a substring stderr must contain, "" for none
		wantOut  string // a substring stdout must contain, "" for none
	}{{
		// A well-formed fixture still compiles as its first case's INPUT:.
		name:     "a fixture compiles as its INPUT",
		src:      good,
		wantCode: 0,
		wantOut:  "llOwnerSay(\"hi\")",
	}, {
		// OUTPUT without its colon: the error names the LINE OF THE FIXTURE and
		// the text it could not read, and no compile is attempted.
		name:     "a malformed fixture is reported as one",
		src:      good + "OUTPUT\n\tbar\n",
		wantCode: 1,
		wantErr:  `line 4: not a section keyword, a comment, or indented content: "OUTPUT"`,
	}, {
		// The same file with bare-CR endings: still a fixture, still refused,
		// and the message says what is wrong with it.
		name:     "a fixture with bare-CR endings says so",
		src:      strings.ReplaceAll(good, "\n", "\r"),
		wantCode: 1,
		wantErr:  "line endings are bare CRs",
	}, {
		// And a SOURCE file with the same endings is not a fixture at all: it
		// compiles, exactly as its LF spelling does.  A bare-CR check that ran
		// before the "is this a test file?" pass refused this one.
		name: "a bare-CR source file is not a fixture",
		src: strings.ReplaceAll(
			"default { state_entry() { llOwnerSay(\"hi\"); } }\n", "\n", "\r"),
		wantCode: 0,
		wantOut:  "llOwnerSay(\"hi\")",
	}} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			code, stdout, stderr := runArgs(t, writeScript(t, c.src))
			if code != c.wantCode {
				t.Errorf("exit = %d, want %d\nstdout: %s\nstderr: %s",
					code, c.wantCode, stdout, stderr)
			}
			if c.wantErr == "" {
				if stderr != "" {
					t.Errorf("stderr = %q, want empty", stderr)
				}
			} else if !strings.Contains(stderr, c.wantErr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr, c.wantErr)
			}
			if c.wantOut != "" && !strings.Contains(stdout, c.wantOut) {
				t.Errorf("stdout = %q, want it to contain %q", stdout, c.wantOut)
			}
		})
	}
}

// TestRunCRInLiteralReachesTheOutput is the command-level half of C56.  The
// lexer keeping a raw CR inside a string literal is worth nothing if main folds
// the byte away before the parser is called, which is exactly what it used to
// do: the fold that exists for the -c comment block ran over the buffer that
// was then handed to Parse.  Second Life keeps the byte (measured in world
// 2026-08-09: "a<0x0D>b" is three characters, base64 YQ1i), so elslc must emit
// it.
//
// The -c form is checked in the same run because that fold is still there, on
// the COPY: the comment block must stay CR-free -- that is C54, and
// TestRunCRLFInputMatchesLF pins it -- while the code above it keeps the byte.
func TestRunCRInLiteralReachesTheOutput(t *testing.T) {
	const src = "default\n{\n    state_entry()\n    {\n        llOwnerSay(\"a\rb\");\n    }\n}\n"

	compile := func(args ...string) string {
		t.Helper()
		t.Setenv("HOME", t.TempDir())
		cache := writeCache(t)
		argv := append([]string{"--norc", "--defcache", cache, "--std", "--path", "x.lsl"}, args...)
		var stdout, stderr bytes.Buffer
		if code := run(argv, strings.NewReader(src), &stdout, &stderr); code != 0 {
			t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
		}
		return stdout.String()
	}

	for _, mode := range []struct {
		name string
		args []string
	}{
		{"plain", nil},
		{"--comment", []string{"--comment"}},
	} {
		t.Run(mode.name, func(t *testing.T) {
			got := compile(mode.args...)
			if !strings.Contains(got, "llOwnerSay(\"a\rb\")") {
				t.Errorf("the raw CR did not survive into the emitted code: %q", got)
			}
			if strings.Contains(got, `\r`) {
				t.Errorf("emitted the \\r escape, which LSL decodes to the letter r: %q", got)
			}
		})
	}
}

// TestRunElidesAfterParseError pins that --elides survives a source that does
// not parse.  A failed parse hands back no script, and the elides loop walked
// r.Script.Elided with no nil check, so `elslc --elides -e broken.lsl` printed
// the syntax error and then a Go stack trace -- on 189 of the 348 corpus files
// (U20).  -e is what reaches it: without it the fatal-error return above fires
// first.
//
// The panic is recovered here rather than left to crash the test binary, so an
// unguarded build reports this one test failing instead of taking the package
// down with it.
func TestRunElidesAfterParseError(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		code int
	}{
		// -e: diagnostics as comments on stdout, exit 0, as elslhelper drives it.
		{"errors as comments", []string{"--elides", "-e"}, 0},
		// Without -e the parse error is fatal and elslc exits non-zero.
		{"fatal", []string{"--elides"}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			src := writeScript(t, "default { state_entry() { integer x = ; } }\n")
			cache := writeCache(t)
			argv := append([]string{"--norc", "--defcache", cache}, tt.args...)
			argv = append(argv, src)

			var stdout, stderr bytes.Buffer
			code := func() (code int) {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("--elides panicked on a source that does not parse: %v", r)
					}
				}()
				return run(argv, strings.NewReader(""), &stdout, &stderr)
			}()

			if code != tt.code {
				t.Errorf("run exit = %d, want %d", code, tt.code)
			}
			if got := stdout.String() + stderr.String(); !strings.Contains(got, "syntax error") {
				t.Errorf("output = %q, want the parse error reported", got)
			}
		})
	}
}

// TestRunElides is the other half: the guard added for U20 must not silence the
// report on a script that does parse.
func TestRunElides(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "integer f() { if (1) { return 1; } return 2; }\ndefault { state_entry() { llOwnerSay((string)f()); } }\n")
	code, stdout, stderr := runArgs(t, "--std", "--elides", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "elided") {
		t.Fatalf("stdout = %q, want an elide reported for the unreachable call", stdout)
	}
}

func TestRunLoadFailure(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, "default { state_entry() { } }\n")
	// An empty cache path plus an unreachable source forces definitions.Load
	// to fail.
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--norc", "--std",
		"--defcache", "",
		"--defsource", "https://lsl-definitions.invalid/x.yaml",
		src,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1 on load failure", code)
	}
	if stderr.Len() == 0 {
		t.Fatalf("stderr empty, want load error")
	}
}

func TestExpandPath(t *testing.T) {
	t.Setenv("HOME", "/home/test")
	for _, tc := range []struct {
		in, want string
	}{
		{"~", "/home/test"},
		{"~/sub", "/home/test/sub"},
		{"${HOME}/x", "/home/test/x"},
		{"/abs/path", "/abs/path"},
		{"~tilde-not-home", "~tilde-not-home"},
	} {
		if got := expandPath(tc.in); got != tc.want {
			t.Errorf("expandPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestProcessRC(t *testing.T) {
	dict := map[string][]string{}
	var stderr bytes.Buffer
	data := strings.Join([]string{
		"# a comment",
		"",
		"NAME = value",
		"LIST += one",
		"LIST += two",
		"noeq line",
		"= novalue",
	}, "\n")
	processRC("rc", data, dict, &stderr)

	if got := dict["NAME"]; len(got) != 1 || got[0] != "value" {
		t.Errorf("NAME = %v, want [value]", got)
	}
	if got := dict["LIST"]; len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Errorf("LIST = %v, want [one two]", got)
	}
	if !strings.Contains(stderr.String(), "invalid line") {
		t.Errorf("stderr = %q, want invalid-line diagnostic", stderr.String())
	}
}

// writeUserRC writes the user-level rc file, $XDG_CONFIG_HOME/elsl/elslrc,
// and points $XDG_CONFIG_HOME at a temporary tree so the real one is never
// consulted.  It returns the path written.
func writeUserRC(t *testing.T, contents string) string {
	t.Helper()
	base := filepath.Join(t.TempDir(), "config")
	t.Setenv("XDG_CONFIG_HOME", base)
	dir := filepath.Join(base, "elsl")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "elslrc")
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFindRCFromUserConfig(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	writeUserRC(t, "# config\n.verbose = 1\n.pragma = mypragma\nMYDEF = 42\n.bad = x\n")

	flags := DefaultFlags()
	_, set, _, code := parseArgs(nil, io.Discard)
	if code != 0 {
		t.Fatalf("parseArgs setup failed: %d", code)
	}
	var stderr bytes.Buffer
	// Use a path in a separate temp tree so no project rc file is found and
	// the user-level one is what gets read.
	FindRC(t.TempDir(), flags, set, &stderr)

	if !flags.Verbose {
		t.Errorf("flags.Verbose = false, want true from .verbose = 1")
	}
	if len(flags.Pragma) != 1 || flags.Pragma[0] != "mypragma" {
		t.Errorf("flags.Pragma = %v, want [mypragma]", flags.Pragma)
	}
	foundDef := false
	for _, d := range flags.Define {
		if d == "MYDEF=42" {
			foundDef = true
		}
	}
	if !foundDef {
		t.Errorf("flags.Define = %v, want to contain MYDEF=42", flags.Define)
	}
	if !strings.Contains(stderr.String(), "unknown directive") {
		t.Errorf("stderr = %q, want unknown-directive diagnostic for .bad", stderr.String())
	}
}

func TestFindRCExplicitFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	// A user-level rc that would set .verbose = 0; --rc must bypass it entirely.
	writeUserRC(t, ".verbose = 0\n")
	rcDir := t.TempDir()
	rc := filepath.Join(rcDir, "custom.elslrc")
	if err := os.WriteFile(rc, []byte(".verbose = 1\n.pragma = mypragma\n"), 0644); err != nil {
		t.Fatal(err)
	}

	flags, set, _, code := parseArgs([]string{"--rc", rc}, io.Discard)
	if code != 0 {
		t.Fatalf("parseArgs setup failed: %d", code)
	}
	var stderr bytes.Buffer
	FindRC(t.TempDir(), flags, set, &stderr)

	if !flags.Verbose {
		t.Errorf("flags.Verbose = false, want true from --rc file's .verbose = 1")
	}
	if len(flags.Pragma) != 1 || flags.Pragma[0] != "mypragma" {
		t.Errorf("flags.Pragma = %v, want [mypragma] from --rc file", flags.Pragma)
	}
}

func TestFindRCExplicitMissing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	missing := filepath.Join(t.TempDir(), "does-not-exist.elslrc")

	flags, set, _, code := parseArgs([]string{"--rc", missing}, io.Discard)
	if code != 0 {
		t.Fatalf("parseArgs setup failed: %d", code)
	}
	var stderr bytes.Buffer
	FindRC(t.TempDir(), flags, set, &stderr)
	if !strings.Contains(stderr.String(), "no such file") {
		t.Errorf("stderr = %q, want a missing-file diagnostic for an explicit --rc", stderr.String())
	}
}

func TestFindRCVerboseFlagOverridesRC(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	writeUserRC(t, ".verbose = 0\n")

	flags := DefaultFlags()
	// -v on the command line sets the 'v' flag; the RC's .verbose = 0 must not
	// override an explicitly-set command-line flag.
	flags, set, _, code := parseArgs([]string{"-v"}, io.Discard)
	if code != 0 {
		t.Fatalf("parseArgs setup failed: %d", code)
	}
	FindRC(t.TempDir(), flags, set, io.Discard)
	if !flags.Verbose {
		t.Errorf("flags.Verbose = false, want true (command-line -v wins over RC)")
	}
}

func TestRunNorcSkipsRC(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	// A malformed rc file would normally produce a diagnostic; --norc must skip
	// it entirely.
	writeUserRC(t, "garbage line\n")
	src := writeScript(t, "default { state_entry() { } }\n")
	code, _, stderr := runArgs(t, "--std", src)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stderr, "invalid line") {
		t.Fatalf("stderr = %q, --norc should not process the rc file", stderr)
	}
}

// defines runs FindRC over dir and returns the value of a define, or "" if it
// was never set.
func defines(t *testing.T, dir, name string) string {
	t.Helper()
	flags, set, _, code := parseArgs(nil, io.Discard)
	if code != 0 {
		t.Fatalf("parseArgs setup failed: %d", code)
	}
	FindRC(dir, flags, set, io.Discard)
	for _, d := range flags.Define {
		if strings.HasPrefix(d, name+"=") {
			return strings.TrimPrefix(d, name+"=")
		}
	}
	return ""
}

// TestFindRCSearchOrder covers the whole search: a user-level file and a
// project file are both read, the project one layered over the user one.
func TestFindRCSearchOrder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	writeUserRC(t, "WHICH = user\nONLY_USER = yes\n")

	dir := t.TempDir()
	write := func(name, contents string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Nothing local: the user-level file is used on its own.
	if got := defines(t, dir, "WHICH"); got != "user" {
		t.Errorf("with only the user-level file, WHICH = %q, want %q", got, "user")
	}

	// A project file overrides the keys it names...
	write(".elslrc", "WHICH = project\n")
	if got := defines(t, dir, "WHICH"); got != "project" {
		t.Errorf("with a project .elslrc, WHICH = %q, want %q", got, "project")
	}
	// ...and leaves the rest of the user-level file in place.
	if got := defines(t, dir, "ONLY_USER"); got != "yes" {
		t.Errorf("ONLY_USER = %q, want %q: the project file must layer over the user one, not replace it", got, "yes")
	}
}

// TestFindRCNearestWins checks the shape of the upward walk: it stops at the
// first directory holding an .elslrc, so a nearer one beats a farther one.
func TestFindRCNearestWins(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "empty"))

	top := t.TempDir()
	sub := filepath.Join(top, "project")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	write := func(dir, name, contents string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// A far .elslrc is used when the near directory has nothing.
	write(top, ".elslrc", "WHICH = far\n")
	if got := defines(t, sub, "WHICH"); got != "far" {
		t.Errorf("WHICH = %q, want %q", got, "far")
	}

	// A near one outranks it: the walk never reaches the parent.
	write(sub, ".elslrc", "WHICH = near\n")
	if got := defines(t, sub, "WHICH"); got != "near" {
		t.Errorf("WHICH = %q, want %q: the nearest file wins", got, "near")
	}
}

// TestFindRCIgnoresOldNames checks that the pre-rename names are not read at
// either level (the fallback was dropped 2026-12-16): ~/.lslrc and a project
// .lslrc are ignored, and an .lslrc does not stop the upward walk.
func TestFindRCIgnoresOldNames(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "empty"))
	if err := os.WriteFile(filepath.Join(home, ".lslrc"), []byte("WHICH = home-old\n"), 0644); err != nil {
		t.Fatal(err)
	}
	top := t.TempDir()
	sub := filepath.Join(top, "project")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if got := defines(t, sub, "WHICH"); got != "" {
		t.Errorf("WHICH = %q, want none: ~/.lslrc must not be read", got)
	}

	if err := os.WriteFile(filepath.Join(sub, ".lslrc"), []byte("WHICH = near-old\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(top, ".elslrc"), []byte("WHICH = far-new\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := defines(t, sub, "WHICH"); got != "far-new" {
		t.Errorf("WHICH = %q, want %q: a project .lslrc must be ignored and not stop the walk", got, "far-new")
	}
}

// TestRunVersion covers --version, which shipped untested.  As in elslsim, the
// point is the ORDERING: the rc-file search and the definitions load both come
// after, so pointing the definitions at an unreachable source must not stop
// the version from printing.
func TestRunVersion(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.yaml")
	unreachable := "http://127.0.0.1:1/definitions.yaml"

	var stdout, stderr bytes.Buffer
	code := run([]string{"--defcache", missing, "--defsource", unreachable, "--version"},
		strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run --version exit = %d, want 0 (stderr = %q)", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty; --version is not a diagnostic", stderr.String())
	}
	// Prefix: under `go test` os.Executable is "elslc.test".
	if !strings.HasPrefix(stdout.String(), "elslc") {
		t.Fatalf("stdout = %q, want it to start with the command name", stdout.String())
	}
}

// TestRunWalks pins --walks (T28): the per-node walk report goes to stderr,
// most walked first, one row per function, handler, state and block, and the
// code on stdout is byte for byte what it is without the flag -- with and
// without --attribute, whose output the guard re-parses and so must not grow.
func TestRunWalks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, `integer twice(integer n) { return n + n; }
default {
    touch_start(integer k) {
        if (k > 1) { llOwnerSay((string)twice(k)); } else { llSay(0, "one"); }
    }
}
`)
	for _, mode := range [][]string{nil, {"--attribute"}} {
		code, plain, stderr := runArgs(t, append(mode, src)...)
		if code != 0 || stderr != "" {
			t.Fatalf("%v: exit = %d, stderr = %q", mode, code, stderr)
		}
		code, walked, report := runArgs(t, append(append([]string{}, mode...), "--walks", src)...)
		if code != 0 {
			t.Fatalf("%v --walks: exit = %d, stderr = %q", mode, code, report)
		}
		if walked != plain {
			t.Errorf("%v: --walks changed stdout:\n%s\nwant:\n%s", mode, walked, plain)
		}
		lines := strings.Split(strings.TrimSuffix(report, "\n"), "\n")
		if len(lines) < 2 || !strings.HasPrefix(strings.TrimSpace(lines[0]), "walks") {
			t.Fatalf("%v: stderr is not a walk report:\n%s", mode, report)
		}
		for _, want := range []string{
			"  script    -",
			"  function  " + src + ":1:0",
			"  state     " + src + ":2:0",
			"default.touch_start\n",
			"default.touch_start: if\n",
			"default.touch_start: else\n",
			"twice: body\n",
		} {
			if !strings.Contains(report, want) {
				t.Errorf("%v: the report has no %q:\n%s", mode, want, report)
			}
		}
		prev := -1
		for _, l := range lines[1:] {
			var n int
			if _, err := fmt.Sscan(l, &n); err != nil || n <= 0 {
				t.Errorf("%v: row %q does not start with a positive count", mode, l)
			}
			if prev >= 0 && n > prev {
				t.Errorf("%v: rows are not most walked first:\n%s", mode, report)
			}
			prev = n
		}
	}
}

// TestRunShowWalks: the pragmas put the --walks report in the output -- the
// table as //: lines ahead of the code, the counts as notes on it -- with the
// same numbers --walks prints on stderr, which it prints after the compile.
// So the pragma forms read the counts when they are final.  Asked for with -P
// here; #pragma in the source and an .elslrc .pragma line reach the same map.
func TestRunShowWalks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	src := writeScript(t, `integer twice(integer n) { return n + n; }
default {
    touch_start(integer k) {
        if (k > 1) { llOwnerSay((string)twice(k)); } else { llSay(0, "one"); }
    }
}
`)
	for _, mode := range [][]string{nil, {"--attribute"}} {
		_, plain, _ := runArgs(t, append(mode, src)...)
		args := append(append([]string{}, mode...),
			"-P", "show-walks", "-P", "show-walks-inline", "-P", "verify-output", "--walks", src)
		code, stdout, report := runArgs(t, args...)
		if code != 0 {
			t.Fatalf("%v: exit = %d, stderr = %q", mode, code, report)
		}
		head := "//:\n//: Walks:\n"
		if !strings.HasPrefix(stdout, head) {
			t.Fatalf("%v: stdout does not open with the walks table:\n%s", mode, stdout)
		}
		var table strings.Builder
		rest := stdout[len(head):]
		for strings.HasPrefix(rest, "//: ") {
			nl := strings.IndexByte(rest, '\n') + 1
			table.WriteString(strings.TrimPrefix(rest[:nl], "//: "))
			rest = rest[nl:]
		}
		if table.String() != report {
			t.Errorf("%v: the show-walks table is not the --walks report.\ntable:\n%s\nstderr:\n%s",
				mode, table.String(), report)
		}
		var functionRow, bodyRow int
		for _, l := range strings.Split(report, "\n") {
			f := strings.Fields(l)
			switch {
			case len(f) == 4 && f[1] == "function" && f[3] == "twice":
				fmt.Sscan(f[0], &functionRow)
			case len(f) == 5 && f[3] == "twice:" && f[4] == "body":
				fmt.Sscan(f[0], &bodyRow)
			}
		}
		note := fmt.Sprintf("{ // walks: function %d, body %d\n", functionRow, bodyRow)
		if functionRow == 0 || !strings.Contains(rest, note) {
			t.Errorf("%v: no %q on the code:\n%s", mode, note, rest)
		}
		if got := regexp.MustCompile(` // walks: [^\n]*`).ReplaceAllString(rest, ""); got != plain {
			t.Errorf("%v: with the notes taken out the code is not the plain compile's:\n%s\nwant:\n%s",
				mode, got, plain)
		}
	}
}
