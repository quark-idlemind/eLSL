// Command elslimport installs a file directly into the mirror/history
// retention tree that elslhelper maintains, without going through the
// viewer/editor pipeline.  It is useful for populating the mirror with
// #include sources and other files an eLSL script depends on, so elslc can
// resolve them when run from the helper's working directory.
//
// Usage: elslimport [--dst PATH] SRC
//
// --version prints the version and exits.
//
// SRC is read from disk and stored at --dst (default: SRC itself), relative
// to mirror/ and history/ under --data-dir.  It reads the same helper.conf as
// elslhelper, so --data-dir, --mirror, and --history default to the same
// settings (see Documentation/Helper-Design.md).
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/options"
	"github.com/quark-idlemind/elsl/internal/buildinfo"
	"github.com/quark-idlemind/elsl/internal/lslconfig"
	"github.com/quark-idlemind/elsl/internal/store"
)

var errHelp = errors.New("help requested")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// Config holds the resolved settings for one elslimport run.
type Config struct {
	Help    bool          `getopt:"--help -h        show this help and exit"`
	Version bool          `getopt:"--version        show the version and exit"`
	File    options.Flags `getopt:"--config=PATH    read settings from PATH (key = value)"`

	Dst     string `getopt:"--dst=PATH       destination path under mirror/history (default: SRC)"`
	DataDir string `getopt:"--data-dir=PATH  prefix for objects/, mirror/, history/"`
	Mirror  bool   `getopt:"--mirror         keep the file under mirror/"`
	History bool   `getopt:"--history        also keep a copy under history/"`
}

func run(argv []string, stdout, stderr io.Writer) int {
	cfg, args, err := loadConfigTo(argv, stdout)
	if errors.Is(err, errHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, "elslimport:", err)
		return 2
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: elslimport [options] SRC")
		return 2
	}
	src := args[0]

	dst := cfg.Dst
	if dst == "" {
		dst = src
	}

	content, err := os.ReadFile(src)
	if err != nil {
		fmt.Fprintln(stderr, "elslimport:", err)
		return 1
	}

	s := store.Open(cfg.DataDir, cfg.Mirror, cfg.History, nil)
	if s == nil {
		fmt.Fprintln(stderr, "elslimport: neither mirror nor history is enabled (set --mirror or --history)")
		return 1
	}

	rel, err := s.Put(dst, content)
	if err != nil {
		fmt.Fprintln(stderr, "elslimport:", err)
		return 1
	}

	if cfg.Mirror {
		fmt.Fprintf(stdout, "%s -> %s\n", src, filepath.Join(cfg.DataDir, "mirror", rel))
	} else {
		fmt.Fprintf(stdout, "%s -> %s (history only)\n", src, filepath.Join(cfg.DataDir, "history", rel))
	}
	return 0
}

// loadConfig resolves all settings and returns the config plus the remaining
// positional arguments (the SRC file).  It reads the same helper.conf as
// elslhelper (see internal/lslconfig), so --data-dir, --mirror, and --history
// default to the same settings; if neither --mirror nor --history ends up
// set, --mirror defaults on so a plain "elslimport SRC" works out of the box.
func loadConfig(argv []string) (*Config, []string, error) {
	cfg, args, err := loadConfigTo(argv, os.Stdout)
	if errors.Is(err, errHelp) {
		os.Exit(0)
	}
	return cfg, args, err
}

func loadConfigTo(argv []string, usage io.Writer) (*Config, []string, error) {
	// --version is answered BEFORE the flag machinery runs, because helper.conf
	// is read during parsing: a malformed config file would otherwise make
	// "which build is this?" fail, and a broken config is exactly when someone
	// asks.  Only a bare --version counts, and only before "--", so this cannot
	// swallow a filename or an option value.  Same reasoning as elslhelper.
	for _, a := range argv {
		if a == "--" {
			break
		}
		if a == "--version" {
			fmt.Fprintln(usage, buildinfo.VersionLine())
			return nil, nil, errHelp
		}
	}

	cfg := &Config{
		DataDir: lslconfig.FirstNonEmpty(os.Getenv("ELSL_HELPER_DATA"), lslconfig.DefaultDataDir()),
	}

	set := getopt.New()
	set.SetProgram("elslimport")
	set.SetParameters("SRC")
	if err := options.RegisterSet("", cfg, set); err != nil {
		return nil, nil, err
	}

	// Apply the same helper.conf elslhelper reads, before the command line so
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

	if err := set.Getopt(append([]string{"elslimport"}, argv...), nil); err != nil {
		return nil, nil, err
	}
	if cfg.Help {
		set.PrintUsage(usage)
		return cfg, nil, errHelp
	}

	cfg.DataDir = lslconfig.ExpandPath(cfg.DataDir)
	if !cfg.Mirror && !cfg.History {
		cfg.Mirror = true
	}
	return cfg, set.Args(), nil
}
