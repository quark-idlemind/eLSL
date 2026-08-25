package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// minimalDefinitionsCache is enough for definitions.Load to succeed and for the
// small scripts these tests size to parse.  The leading "#" line mimics the
// real cache's comment header.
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

const sample = `integer count;

integer add(integer a, integer b)
{
    return a + b;
}

default
{
    state_entry()
    {
        count = add(count, 1);
        llOwnerSay("hi");
    }
}
`

func writeDefinitionsCache(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lsl_definitions.yaml")
	if err := os.WriteFile(path, []byte(minimalDefinitionsCache), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeScript(t *testing.T, name, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

// runSize runs the command with the definitions cache already pointed at a
// temporary file, so no test reaches the network.
func runSize(t *testing.T, stdin string, argv ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	argv = append([]string{"--defcache", writeDefinitionsCache(t)}, argv...)
	code := run(argv, strings.NewReader(stdin), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunPrintsABreakdown(t *testing.T) {
	code, stdout, stderr := runSize(t, "", writeScript(t, "s.lsl", sample))
	if code != 0 {
		t.Fatalf("exit = %d (stderr %q), want 0", code, stderr)
	}
	for _, want := range []string{"Globals:", "count", "Functions:", "add", "Events:", "default.state_entry", "llGetUsedMemory"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestRunReadsStdin(t *testing.T) {
	code, stdout, stderr := runSize(t, sample, "-")
	if code != 0 {
		t.Fatalf("exit = %d (stderr %q), want 0", code, stderr)
	}
	if !strings.Contains(stdout, "stdin") {
		t.Errorf("stdout does not name the source:\n%s", stdout)
	}
	if !strings.Contains(stdout, "llGetUsedMemory") {
		t.Errorf("stdout has no total:\n%s", stdout)
	}
}

// One file gives the report itself and not a one-element array, so the common
// case has no wrapper to index past.
func TestRunJSONSingleFileIsAnObject(t *testing.T) {
	code, stdout, stderr := runSize(t, "", "--json", writeScript(t, "s.lsl", sample))
	if code != 0 {
		t.Fatalf("exit = %d (stderr %q), want 0", code, stderr)
	}
	var r struct {
		Path      string `json:"path"`
		Functions []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Bytes int    `json:"bytes"`
		} `json:"functions"`
		Total      int `json:"total"`
		UsedMemory int `json:"usedmemory"`
	}
	if err := json.Unmarshal([]byte(stdout), &r); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if len(r.Functions) != 1 || r.Functions[0].Name != "add" || r.Functions[0].Kind != "function" {
		t.Errorf("functions = %+v, want one function named add", r.Functions)
	}
	if r.Total <= 0 {
		t.Errorf("total = %d, want positive", r.Total)
	}
	if r.UsedMemory <= r.Total {
		t.Errorf("usedmemory = %d, total = %d -- the prediction adds the "+
			"per-script overhead and the heap", r.UsedMemory, r.Total)
	}
}

func TestRunJSONManyFilesIsAnArray(t *testing.T) {
	a := writeScript(t, "a.lsl", sample)
	b := writeScript(t, "b.lsl", sample)
	code, stdout, stderr := runSize(t, "", "--json", a, b)
	if code != 0 {
		t.Fatalf("exit = %d (stderr %q), want 0", code, stderr)
	}
	var reports []struct {
		Path       string `json:"path"`
		UsedMemory int    `json:"usedmemory"`
	}
	if err := json.Unmarshal([]byte(stdout), &reports); err != nil {
		t.Fatalf("json: %v\n%s", err, stdout)
	}
	if len(reports) != 2 {
		t.Fatalf("got %d reports, want 2:\n%s", len(reports), stdout)
	}
	if reports[0].UsedMemory != reports[1].UsedMemory {
		t.Errorf("the same script predicted %d and %d",
			reports[0].UsedMemory, reports[1].UsedMemory)
	}
}

// A file that will not compile costs the run its exit status but not the files
// after it: sizing a directory should give every answer that can be given.
func TestRunKeepsGoingAfterABadFile(t *testing.T) {
	bad := writeScript(t, "bad.lsl", "$const integer X = 3;\ndefault { state_entry() { } }\n")
	good := writeScript(t, "good.lsl", sample)
	code, stdout, stderr := runSize(t, "", bad, good)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr, "standard mode") {
		t.Errorf("stderr = %q, want the eLSL diagnostic", stderr)
	}
	if !strings.Contains(stdout, "llGetUsedMemory") {
		t.Errorf("the good file was not sized:\n%s", stdout)
	}
	// The failed file must not leave a blank line standing in for it.
	if strings.HasPrefix(stdout, "\n") {
		t.Errorf("stdout starts with a blank line:\n%q", stdout)
	}
}

func TestRunReportsAReadError(t *testing.T) {
	code, stdout, stderr := runSize(t, "", filepath.Join(t.TempDir(), "missing.lsl"))
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "error reading") {
		t.Errorf("stderr = %q, want a read error", stderr)
	}
}

func TestRunWithNoFilesPrintsUsage(t *testing.T) {
	code, stdout, stderr := runSize(t, "")
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "elslsize") {
		t.Errorf("stderr = %q, want usage", stderr)
	}
}

// --version is answered before the definitions are loaded, so it works with no
// cache and no network.
func TestRunVersionNeedsNoDefinitions(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--defcache", filepath.Join(t.TempDir(), "absent.yaml"), "--version"},
		strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d (stderr %q), want 0", code, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Error("--version printed nothing")
	}
}
