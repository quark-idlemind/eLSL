package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfigFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "helper.conf")
	body := `
# comment line
editor = code -w
magic = //#
obs = true

bad-line-without-equals
poll = 500ms
`
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	m := loadConfigFile(path)
	want := map[string]string{
		"editor": "code -w",
		"magic":  "//#",
		"obs":    "true",
		"poll":   "500ms",
	}
	if !reflect.DeepEqual(m, want) {
		t.Errorf("loadConfigFile = %#v, want %#v", m, want)
	}
}

func TestScanArg(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want string
	}{
		{[]string{"--config", "x", "f.lsl"}, "x"},
		{[]string{"--config=y"}, "y"},
		{[]string{"-config", "z"}, "z"},
		{[]string{"f.lsl"}, ""},
		{[]string{"--config"}, ""}, // trailing, no value
	} {
		if got := scanArg(tt.argv, "config"); got != tt.want {
			t.Errorf("scanArg(%v) = %q, want %q", tt.argv, got, tt.want)
		}
	}
}

func TestLoadConfigPrecedence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "helper.conf")
	if err := os.WriteFile(path, []byte("editor = configed\nsave = both\nobs = true\nmirror = on\n"), 0644); err != nil {
		t.Fatal(err)
	}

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

func TestTruthyAndSplit(t *testing.T) {
	for _, s := range []string{"1", "true", "TRUE", "yes", "on"} {
		if !truthy(s) {
			t.Errorf("truthy(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"", "0", "false", "no", "maybe"} {
		if truthy(s) {
			t.Errorf("truthy(%q) = true, want false", s)
		}
	}
	got := splitFlags("--norc, -D NAME=1")
	want := []string{"--norc", "-D", "NAME=1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("splitFlags = %v, want %v", got, want)
	}
}
