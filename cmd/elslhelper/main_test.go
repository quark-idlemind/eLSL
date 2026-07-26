package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunUsageError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))
	t.Setenv("ELSL_HELPER_LOG", filepath.Join(dir, "helper.log"))
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := run(nil, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("run exit = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "usage: elslhelper") {
		t.Fatalf("stderr = %q, want usage", stderr.String())
	}
}

func TestRunViewerReadError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))
	t.Setenv("ELSL_HELPER_LOG", filepath.Join(dir, "helper.log"))
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	missing := filepath.Join(dir, "missing.lsl")
	code := run([]string{missing}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "cannot read "+missing) {
		t.Fatalf("stderr = %q, want cannot-read message", stderr.String())
	}
}

func TestRunHelp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))
	t.Setenv("ELSL_HELPER_LOG", filepath.Join(dir, "helper.log"))
	var stdout, stderr bytes.Buffer
	code := run([]string{"--help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "Usage: elslhelper") {
		t.Fatalf("stdout = %q, want usage", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}
