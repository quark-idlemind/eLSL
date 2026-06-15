// Command lslimport installs a file directly into the mirror/history
// retention tree that lslhelper maintains, without going through the
// viewer/editor pipeline.  It is useful for populating the mirror with
// #include sources and other files an eLSL script depends on, so lslparse can
// resolve them when run from the helper's working directory.
//
// Usage: lslimport [--dst PATH] SRC
//
// SRC is read from disk and stored at --dst (default: SRC itself), relative
// to mirror/ and history/ under --data-dir.  It reads the same helper.conf as
// lslhelper, so --data-dir, --mirror, and --history default to the same
// settings (see Documentation/Helper-Design.md).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/options"
	"github.com/quark-idlemind/elsl/internal/lslconfig"
	"github.com/quark-idlemind/elsl/internal/store"
)

// Config holds the resolved settings for one lslimport run.
type Config struct {
	Help bool          `getopt:"--help -h        show this help and exit"`
	File options.Flags `getopt:"--config=PATH    read settings from PATH (key = value)"`

	Dst     string `getopt:"--dst=PATH       destination path under mirror/history (default: SRC)"`
	DataDir string `getopt:"--data-dir=PATH  prefix for objects/, mirror/, history/"`
	Mirror  bool   `getopt:"--mirror         keep the file under mirror/"`
	History bool   `getopt:"--history        also keep a copy under history/"`
}

func main() {
	cfg, args, err := loadConfig(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "lslimport:", err)
		os.Exit(2)
	}
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: lslimport [options] SRC")
		os.Exit(2)
	}
	src := args[0]

	dst := cfg.Dst
	if dst == "" {
		dst = src
	}

	content, err := os.ReadFile(src)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lslimport:", err)
		os.Exit(1)
	}

	s := store.Open(cfg.DataDir, cfg.Mirror, cfg.History, nil)
	if s == nil {
		fmt.Fprintln(os.Stderr, "lslimport: neither mirror nor history is enabled (set --mirror or --history)")
		os.Exit(1)
	}

	rel, err := s.Put(dst, content)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lslimport:", err)
		os.Exit(1)
	}

	if cfg.Mirror {
		fmt.Printf("%s -> %s\n", src, filepath.Join(cfg.DataDir, "mirror", rel))
	} else {
		fmt.Printf("%s -> %s (history only)\n", src, filepath.Join(cfg.DataDir, "history", rel))
	}
}

// loadConfig resolves all settings and returns the config plus the remaining
// positional arguments (the SRC file).  It reads the same helper.conf as
// lslhelper (see internal/lslconfig), so --data-dir, --mirror, and --history
// default to the same settings; if neither --mirror nor --history ends up
// set, --mirror defaults on so a plain "lslimport SRC" works out of the box.
func loadConfig(argv []string) (*Config, []string, error) {
	cfg := &Config{
		DataDir: lslconfig.FirstNonEmpty(os.Getenv("LSL_HELPER_DATA"), lslconfig.DefaultDataDir()),
	}

	set := getopt.New()
	set.SetProgram("lslimport")
	set.SetParameters("SRC")
	if err := options.RegisterSet("", cfg, set); err != nil {
		return nil, nil, err
	}

	// Apply the same helper.conf lslhelper reads, before the command line so
	// an explicit flag wins.  See lslconfig.ScanArg for why --config must be
	// found in argv directly.
	cfg.File.IgnoreUnknown = true
	files := []string{lslconfig.ConfigPath()}
	if p := lslconfig.ScanArg(argv, "config"); p != "" {
		files = append(files, lslconfig.ExpandPath(p))
	}
	for _, p := range files {
		if err := cfg.File.Set("?"+p, nil); err != nil {
			return nil, nil, err
		}
	}

	if err := set.Getopt(append([]string{"lslimport"}, argv...), nil); err != nil {
		return nil, nil, err
	}
	if cfg.Help {
		set.PrintUsage(os.Stdout)
		os.Exit(0)
	}

	cfg.DataDir = lslconfig.ExpandPath(cfg.DataDir)
	if !cfg.Mirror && !cfg.History {
		cfg.Mirror = true
	}
	return cfg, set.Args(), nil
}
