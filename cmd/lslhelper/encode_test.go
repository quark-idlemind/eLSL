package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestEncodeFlags(t *testing.T) {
	var gotFlags []string
	saved := runLSLParse
	runLSLParse = func(data []byte, flags ...string) ([]byte, error) {
		gotFlags = flags
		return data, nil
	}
	defer func() { runLSLParse = saved }()

	cfg := &Config{Obs: true, Flags: []string{"--norc"}}
	if _, err := encode([]byte("x"), "Greeter", cfg); err != nil {
		t.Fatal(err)
	}
	want := []string{"-c", "-e", "--deps", "--path", "Greeter", "--obs", "--norc"}
	if !reflect.DeepEqual(gotFlags, want) {
		t.Errorf("flags = %v, want %v", gotFlags, want)
	}

	// No name -> no --path.
	cfg = &Config{}
	if _, err := encode([]byte("x"), "", cfg); err != nil {
		t.Fatal(err)
	}
	want = []string{"-c", "-e", "--deps"}
	if !reflect.DeepEqual(gotFlags, want) {
		t.Errorf("flags = %v, want %v", gotFlags, want)
	}
}

func TestWriteViewerRename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "v.lsl")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := writeViewer(path, []byte("new"), &Config{}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "new" {
		t.Errorf("rename mode: viewer = %q, want %q", got, "new")
	}
	// No leftover temp files in the directory.
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Errorf("leftover files: %v", ents)
	}
}

func TestWriteViewerInplace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "v.lsl")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := writeViewer(path, []byte("new"), &Config{Inplace: true}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "new" {
		t.Errorf("inplace mode: viewer = %q, want %q", got, "new")
	}
}

func TestShQuote(t *testing.T) {
	for _, tt := range []struct {
		in, want string
	}{
		{"/tmp/x.elsl", `'/tmp/x.elsl'`},
		{"a b", `'a b'`},
		{"it's", `'it'\''s'`},
	} {
		if got := shQuote(tt.in); got != tt.want {
			t.Errorf("shQuote(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
