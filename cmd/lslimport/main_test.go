package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadConfigDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))

	cfg, args, err := loadConfig([]string{"src.lsl"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(args, []string{"src.lsl"}) {
		t.Errorf("args = %v, want [src.lsl]", args)
	}
	// With nothing configured, --mirror defaults on so a plain "lslimport SRC"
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
	t.Setenv("LSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))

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
	t.Setenv("LSL_HELPER_CONFIG", filepath.Join(dir, "absent.conf"))

	cfg, _, err := loadConfig([]string{"--config", confPath, "src.lsl"})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "data"); cfg.DataDir != want {
		t.Errorf("DataDir = %q, want %q (from config)", cfg.DataDir, want)
	}
}
