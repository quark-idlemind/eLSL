package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quark-idlemind/elsl/simulator"
)

// minimalDefinitionsCache is enough for definitions.Load to succeed and for the
// small scripts these tests run to parse: a constant, the two events they use,
// and llOwnerSay.  The leading "#" line mimics the real cache's comment header.
const minimalDefinitionsCache = `#
constants:
  TRUE:
    type: integer
    value: "1"
events:
  state_entry:
    arguments: []
  touch_start:
    arguments: [{num_detected: {type: integer}}]
functions:
  llOwnerSay:
    arguments: [{msg: {type: string}}]
`

func writeDefinitionsCache(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lsl_definitions.yaml")
	if err := os.WriteFile(path, []byte(minimalDefinitionsCache), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeScript(t *testing.T, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script.lsl")
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunReportsReadError(t *testing.T) {
	cache := writeDefinitionsCache(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"--defcache", cache, filepath.Join(t.TempDir(), "missing.lsl")}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "error reading") {
		t.Fatalf("stderr = %q, want read error", stderr.String())
	}
}

func TestRunWorldFlagsAreMutuallyExclusive(t *testing.T) {
	cache := writeDefinitionsCache(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"--defcache", cache, "--world", "world.json", "--new"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "--new and --world are mutually exclusive") {
		t.Fatalf("stderr = %q, want mutual-exclusion message", stderr.String())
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

func TestRunNoArgsPrintsUsage(t *testing.T) {
	cache := writeDefinitionsCache(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"--defcache", cache}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1 when no script given", code)
	}
	if !strings.Contains(stderr.String(), "Usage") {
		t.Fatalf("stderr = %q, want usage message", stderr.String())
	}
}

func TestRunSingleScript(t *testing.T) {
	cache := writeDefinitionsCache(t)
	src := writeScript(t, "default { state_entry() { llOwnerSay(\"hi\"); } }\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{"--std", "--defcache", cache, src}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "hi") {
		t.Fatalf("stdout = %q, want state_entry output", stdout.String())
	}
}

func TestRunEventDispatch(t *testing.T) {
	cache := writeDefinitionsCache(t)
	src := writeScript(t, "default { state_entry() { } touch_start(integer n) { llOwnerSay(\"touched\"); } }\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{"--std", "--defcache", cache, src, "touch_start", "1"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "touched") {
		t.Fatalf("stdout = %q, want touch_start output", stdout.String())
	}
}

func TestRunScriptFromStdin(t *testing.T) {
	cache := writeDefinitionsCache(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{"--std", "--defcache", cache, "-"},
		strings.NewReader("default { state_entry() { llOwnerSay(\"fromstdin\"); } }\n"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "fromstdin") {
		t.Fatalf("stdout = %q, want stdin script output", stdout.String())
	}
}

func TestRunParseError(t *testing.T) {
	cache := writeDefinitionsCache(t)
	src := writeScript(t, "default { state_entry() { )( } }\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{"--std", "--defcache", cache, src}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1 on parse error", code)
	}
	if stderr.Len() == 0 {
		t.Fatalf("stderr empty, want parse error report")
	}
}

func TestRunLoadFailure(t *testing.T) {
	src := writeScript(t, "default { state_entry() { } }\n")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--std", "--defcache", "",
		"--defsource", "https://lsl-definitions.invalid/x.yaml",
		src,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1 on load failure", code)
	}
	if !strings.Contains(stderr.String(), "Failed to load definitions") {
		t.Fatalf("stderr = %q, want load failure message", stderr.String())
	}
}

func TestRunWorldNew(t *testing.T) {
	cache := writeDefinitionsCache(t)
	var stdout, stderr bytes.Buffer
	// Empty stdin ends the interactive session immediately (EOF == quit).
	code := run([]string{"--std", "--defcache", cache, "--new"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "starting an empty world") {
		t.Fatalf("stderr = %q, want empty-world notice", stderr.String())
	}
}

func TestRunWorldLoad(t *testing.T) {
	cache := writeDefinitionsCache(t)
	wf := filepath.Join(t.TempDir(), "world.json")
	world := `[{"prims":[{"type":"box","name":"Root","pos":[128,128,25],"size":[1,1,0.5]}]}]`
	if err := os.WriteFile(wf, []byte(world), 0644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"--std", "--defcache", cache, "--world", wf}, strings.NewReader("quit\n"), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
	}
}

func TestRunWorldLoadError(t *testing.T) {
	cache := writeDefinitionsCache(t)
	missing := filepath.Join(t.TempDir(), "nope.json")
	var stdout, stderr bytes.Buffer
	code := run([]string{"--std", "--defcache", cache, "--world", missing}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1 on missing world", code)
	}
	if !strings.Contains(stderr.String(), "error loading world") {
		t.Fatalf("stderr = %q, want world load error", stderr.String())
	}
}

func TestParseArg(t *testing.T) {
	if v := parseArg("42"); v.Kind() != simulator.KInt || v.IVal() != 42 {
		t.Errorf("parseArg(42) = %v, want int 42", v)
	}
	if v := parseArg("3.5"); v.Kind() != simulator.KFloat || v.FVal() != 3.5 {
		t.Errorf("parseArg(3.5) = %v, want float 3.5", v)
	}
	if v := parseArg("hello"); v.Kind() != simulator.KString || v.SVal() != "hello" {
		t.Errorf("parseArg(hello) = %v, want string", v)
	}
	if v := parseArg("<1,2,3>"); v.Kind() != simulator.KVector || v.VVal() != [3]float64{1, 2, 3} {
		t.Errorf("parseArg(<1,2,3>) = %v, want vector", v)
	}
	if v := parseArg("<1,2,3,4>"); v.Kind() != simulator.KRotation || v.RVal() != [4]float64{1, 2, 3, 4} {
		t.Errorf("parseArg(<1,2,3,4>) = %v, want rotation", v)
	}
	// A malformed angle bracket value (wrong component count) falls through to
	// string.
	if v := parseArg("<1,2>"); v.Kind() != simulator.KString || v.SVal() != "<1,2>" {
		t.Errorf("parseArg(<1,2>) = %v, want string fallback", v)
	}
}

func TestParseEventArgs(t *testing.T) {
	vals := parseEventArgs([]string{"1", "2.0", "x"})
	if len(vals) != 3 {
		t.Fatalf("len = %d, want 3", len(vals))
	}
	if vals[0].Kind() != simulator.KInt || vals[0].IVal() != 1 {
		t.Errorf("vals[0] = %v, want int 1", vals[0])
	}
	if vals[1].Kind() != simulator.KFloat || vals[1].FVal() != 2.0 {
		t.Errorf("vals[1] = %v, want float 2.0", vals[1])
	}
	if vals[2].Kind() != simulator.KString || vals[2].SVal() != "x" {
		t.Errorf("vals[2] = %v, want string x", vals[2])
	}
}

func TestParseFloat(t *testing.T) {
	if got := parseFloat("  2.5 "); got != 2.5 {
		t.Errorf("parseFloat = %v, want 2.5", got)
	}
	if got := parseFloat("notanumber"); got != 0 {
		t.Errorf("parseFloat(notanumber) = %v, want 0", got)
	}
}

// TestRunVersion checks --version, and specifically that it is answered
// WITHOUT loading the definitions: the source below refuses connections and the
// cache path does not exist, so a --version handled after definitions.Load
// would fail here instead of printing.  That ordering is the point of the flag
// -- "which build is this?" gets asked precisely when the cache is suspect.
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
	// Prefix, not an exact "elslsim ": buildinfo.cmdName reads os.Executable,
	// which under `go test` is "elslsim.test".  The assertion that matters
	// still holds -- the binary names ITSELF rather than claiming to be elslc,
	// which is the whole reason cmdName exists.
	if !strings.HasPrefix(stdout.String(), "elslsim") {
		t.Fatalf("stdout = %q, want it to start with the command name", stdout.String())
	}

	// Guard the ordering directly: the same run without --version must fail on
	// the definitions, proving the case above was not simply reachable anyway.
	var out2, err2 bytes.Buffer
	if code := run([]string{"--defcache", missing, "--defsource", unreachable, "x.lsl"},
		strings.NewReader(""), &out2, &err2); code == 0 {
		t.Fatalf("run without --version exit = 0, want failure; the --version case proves nothing")
	}
}

// TestDefSourceAlias covers --defsours, elslsim's original spelling of
// --defsource.  elslc has only ever spelled it in full, so the two commands
// disagreed; the alias stays so anything scripted against the old name keeps
// working.  Both must reach the same field, and the later one must win.
func TestDefSourceAlias(t *testing.T) {
	for _, tt := range []struct {
		name string
		argv []string
		want string
	}{
		{"canonical", []string{"--defsource", "https://canonical.invalid/x.yaml"}, "canonical.invalid"},
		{"alias", []string{"--defsours", "https://alias.invalid/x.yaml"}, "alias.invalid"},
		{
			"alias after canonical wins",
			[]string{"--defsource", "https://first.invalid/x.yaml", "--defsours", "https://last.invalid/x.yaml"},
			"last.invalid",
		},
		{
			"canonical after alias wins",
			[]string{"--defsours", "https://first.invalid/x.yaml", "--defsource", "https://last.invalid/x.yaml"},
			"last.invalid",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			flags, _, _, code := parseArgs(tt.argv, &stderr)
			if code != 0 {
				t.Fatalf("parseArgs exit = %d, want 0 (stderr = %q)", code, stderr.String())
			}
			if !strings.Contains(flags.DefSource, tt.want) {
				t.Fatalf("DefSource = %q, want it to contain %q", flags.DefSource, tt.want)
			}
		})
	}
}
