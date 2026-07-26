package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfigPrecedence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "helper.conf")
	if err := os.WriteFile(path, []byte("editor = configed\nsave = both\nobs = true\nmirror = on\n"), 0644); err != nil {
		t.Fatal(err)
	}
	// Isolate from any real default config; --config supplies the test file.
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))

	// Config provides the values; positional arg is the viewer file.
	cfg, args, err := loadConfig([]string{"--config", path, "viewer.lsl"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Editor != "configed" {
		t.Errorf("Editor = %q, want %q (from config)", cfg.Editor, "configed")
	}
	if !reflect.DeepEqual(cfg.Save, []string{"elsl", "lsl"}) {
		t.Errorf("Save = %v, want [elsl lsl] (from save=both)", cfg.Save)
	}
	if !cfg.Mirror {
		t.Errorf("Mirror = false, want true (from config)")
	}
	if !cfg.Obs {
		t.Errorf("Obs = false, want true (from config)")
	}
	if len(args) != 1 || args[0] != "viewer.lsl" {
		t.Errorf("args = %v, want [viewer.lsl]", args)
	}

	// An explicit flag overrides the config file.
	cfg, _, err = loadConfig([]string{"--config", path, "--editor", "flagged", "viewer.lsl"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Editor != "flagged" {
		t.Errorf("Editor = %q, want %q (flag overrides config)", cfg.Editor, "flagged")
	}
}

// TestLoadConfigUnknownKey verifies a stray key in the config file is tolerated
// (the marker is fixed and has no flag, so older configs may still mention it).
func TestLoadConfigUnknownKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "helper.conf")
	if err := os.WriteFile(path, []byte("magic = //@\neditor = ok\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))
	cfg, _, err := loadConfig([]string{"--config", path, "viewer.lsl"})
	if err != nil {
		t.Fatalf("unexpected error for unknown key: %v", err)
	}
	if cfg.Editor != "ok" {
		t.Errorf("Editor = %q, want %q", cfg.Editor, "ok")
	}
}

// TestSaveSliceForms checks that --save accepts both a comma list and repeated
// flags, and that the result is normalized and deduplicated.
func TestSaveSliceForms(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want []string
	}{
		{[]string{"--save", "lsl,elsl", "v.lsl"}, []string{"lsl", "elsl"}},
		{[]string{"--save", "lsl", "--save", "elsl", "v.lsl"}, []string{"lsl", "elsl"}},
		{[]string{"--save", "both", "v.lsl"}, []string{"elsl", "lsl"}},
		{[]string{"--save", "none", "v.lsl"}, nil},
	} {
		// Point at a non-existent config so no helper.conf interferes.
		t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(t.TempDir(), "absent.conf"))
		cfg, _, err := loadConfig(tt.argv)
		if err != nil {
			t.Fatalf("loadConfig(%v): %v", tt.argv, err)
		}
		if !reflect.DeepEqual(cfg.Save, tt.want) {
			t.Errorf("loadConfig(%v).Save = %v, want %v", tt.argv, cfg.Save, tt.want)
		}
	}
}

// TestHistorySaveDefault checks that --history-save defaults to --save when
// unset, but an explicit value -- including "none" -- overrides it
// independently.
func TestHistorySaveDefault(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want []string
	}{
		// Unset: history-save mirrors save.
		{[]string{"--save", "both", "v.lsl"}, []string{"elsl", "lsl"}},
		{[]string{"--save", "lsl", "v.lsl"}, []string{"lsl"}},
		{[]string{"--save", "none", "v.lsl"}, nil},
		// Explicit history-save overrides save independently.
		{[]string{"--save", "both", "--history-save", "lsl", "v.lsl"}, []string{"lsl"}},
		{[]string{"--save", "both", "--history-save", "none", "v.lsl"}, nil},
	} {
		t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(t.TempDir(), "absent.conf"))
		cfg, _, err := loadConfig(tt.argv)
		if err != nil {
			t.Fatalf("loadConfig(%v): %v", tt.argv, err)
		}
		if !reflect.DeepEqual(cfg.HistorySave, tt.want) {
			t.Errorf("loadConfig(%v).HistorySave = %v, want %v", tt.argv, cfg.HistorySave, tt.want)
		}
	}
}

// TestPathSepDefault checks --path-sep's optional-value handling: absent
// leaves the feature off, bare enables it with the default ";", and an
// explicit value (flag or config file) is kept as given.
func TestPathSepDefault(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want string
	}{
		{[]string{"v.lsl"}, ""},
		{[]string{"--path-sep", "v.lsl"}, ";"},
		{[]string{"--path-sep=:", "v.lsl"}, ":"},
	} {
		t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(t.TempDir(), "absent.conf"))
		cfg, _, err := loadConfig(tt.argv)
		if err != nil {
			t.Fatalf("loadConfig(%v): %v", tt.argv, err)
		}
		if cfg.PathSep != tt.want {
			t.Errorf("loadConfig(%v).PathSep = %q, want %q", tt.argv, cfg.PathSep, tt.want)
		}
	}

	// A config-file value is kept even without --path-sep on the command line.
	dir := t.TempDir()
	path := filepath.Join(dir, "helper.conf")
	if err := os.WriteFile(path, []byte("path-sep = :\n"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))
	cfg, _, err := loadConfig([]string{"--config", path, "v.lsl"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PathSep != ":" {
		t.Errorf("PathSep = %q, want %q (from config file)", cfg.PathSep, ":")
	}
}

// TestFlattenFlags checks that a single --flags carrying several whitespace-
// separated arguments is split into individual arguments.
func TestFlattenFlags(t *testing.T) {
	t.Setenv("ELSL_HELPER_CONFIG", filepath.Join(t.TempDir(), "absent.conf"))
	cfg, _, err := loadConfig([]string{"--flags", "--norc -D NAME=1", "v.lsl"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--norc", "-D", "NAME=1"}
	if !reflect.DeepEqual(cfg.Flags, want) {
		t.Errorf("Flags = %v, want %v", cfg.Flags, want)
	}
}
