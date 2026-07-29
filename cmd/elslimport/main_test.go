package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadConfigDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))

	cfg, args, err := loadConfig([]string{"src.lsl"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(args, []string{"src.lsl"}) {
		t.Errorf("args = %v, want [src.lsl]", args)
	}
	// With nothing configured, --mirror defaults on so a plain "elslimport SRC"
	// works out of the box.
	if !cfg.Mirror {
		t.Errorf("Mirror = false, want true (default)")
	}
	if cfg.History {
		t.Errorf("History = true, want false (default)")
	}
}

func TestLoadConfigHistoryOnly(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))

	// An explicit --history alone does not also turn on --mirror.
	cfg, _, err := loadConfig([]string{"--history", "src.lsl"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mirror {
		t.Errorf("Mirror = true, want false (explicit --history only)")
	}
	if !cfg.History {
		t.Errorf("History = false, want true")
	}
}

func TestLoadConfigDataDirFromConfig(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "helper.conf")
	if err := os.WriteFile(confPath, []byte("data-dir = "+filepath.Join(dir, "data")+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))

	cfg, _, err := loadConfig([]string{"--config", confPath, "src.lsl"})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "data"); cfg.DataDir != want {
		t.Errorf("DataDir = %q, want %q (from config)", cfg.DataDir, want)
	}
}

func TestRunImportsToMirror(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))
	src := filepath.Join(dir, "src.lsl")
	if err := os.WriteFile(src, []byte("// include\n"), 0644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{"--data-dir", filepath.Join(dir, "data"), "--dst", "lib/src.lsl", src}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, stderr = %q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	wantPath := filepath.Join(dir, "data", "mirror", "lib", "src.lsl")
	got, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("reading mirror file: %v", err)
	}
	if string(got) != "// include\n" {
		t.Fatalf("mirror content = %q", got)
	}
	if !strings.Contains(stdout.String(), wantPath) {
		t.Fatalf("stdout = %q, want mirror path %q", stdout.String(), wantPath)
	}
}

func TestRunUsageError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))
	var stdout, stderr bytes.Buffer
	code := run(nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("run exit = %d, want 2", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if !strings.Contains(stderr.String(), "usage: elslimport") {
		t.Fatalf("stderr = %q, want usage", stderr.String())
	}
}

func TestRunHelp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))
	var stdout, stderr bytes.Buffer
	code := run([]string{"--help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Usage: elslimport") {
		t.Fatalf("stdout = %q, want usage", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

// TestRunVersion checks --version, and specifically that it is answered BEFORE
// helper.conf is parsed: the config written below is malformed, so a --version
// handled after the config load would report the config error instead of the
// version.  A broken config is exactly when someone asks which build this is.
func TestRunVersion(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "helper.conf")
	if err := os.WriteFile(conf, []byte("this is not a valid config line {{{\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ELSL_HELPER_CONFIG", conf)

	var stdout, stderr bytes.Buffer
	if code := run([]string{"--version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("run --version exit = %d, want 0 (stderr = %q)", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty; --version is not a diagnostic", stderr.String())
	}
	// Prefix rather than an exact "elslimport ": under `go test` os.Executable
	// is "elslimport.test".  The point stands -- it names itself, not elslc.
	if !strings.HasPrefix(stdout.String(), "elslimport") {
		t.Fatalf("stdout = %q, want it to start with the command name", stdout.String())
	}

	// Guard the ordering: the same malformed config must actually break a run
	// that does not ask for the version, or the case above proves nothing.
	var out2, err2 bytes.Buffer
	if code := run([]string{filepath.Join(dir, "src.lsl")}, &out2, &err2); code == 0 {
		t.Fatalf("run with a malformed config exit = 0, want failure")
	}
}

// TestVersionAfterDashDash checks that the pre-scan stops at "--", so a file
// literally named "--version" is still treated as the SRC operand.
func TestVersionAfterDashDash(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))

	// The SRC operand must be the BARE string "--version" for this to test
	// anything: an absolute path means the literal never appears in argv and
	// the pre-scan is never tempted, which is how the first version of this
	// test passed with the "--" check deleted.  So run from the temp directory
	// and name the file relatively.
	t.Chdir(dir)
	if err := os.WriteFile("--version", []byte("integer x;\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := run([]string{"--data-dir", filepath.Join(dir, "data"), "--", "--version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, want 0 (stderr = %q)", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "built from") {
		t.Fatalf("stdout = %q, want an import; the pre-scan crossed a \"--\"", stdout.String())
	}
}
