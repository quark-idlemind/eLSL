package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/options"
	"github.com/quark-idlemind/elsl/script"
)

// Config holds the resolved settings for one helper run and doubles as the
// command-line option set parsed by the pborman/options package.  Each field's
// value before parsing is its lowest-precedence default (a built-in or an
// environment variable); the config file overrides those, and an explicit
// command-line flag overrides the config file.  A few fields are normalized
// after parsing (see loadConfig): paths are tilde/$VAR expanded, Flags is
// flattened into individual arguments, and Save is reduced to its content set.
type Config struct {
	Help bool          `getopt:"--help -h          show this help and exit"`
	File options.Flags `getopt:"--config=PATH      read settings from PATH (key = value)"`

	Editor    string        `getopt:"--editor=CMD       editor command"`
	Terminal  string        `getopt:"--terminal=NAME    terminal emulator (Linux)"`
	Title     string        `getopt:"--title=FMT        terminal title; %s = script name, empty disables"`
	Profile   string        `getopt:"--term-profile=NAME  terminal profile / macOS settings-set to apply"`
	Bg        string        `getopt:"--bg=COLOR         terminal background color (OSC; not Terminal.app)"`
	Fg        string        `getopt:"--fg=COLOR         terminal foreground color (OSC; not Terminal.app)"`
	WorkDir   string        `getopt:"--workdir=PATH     run lslparse and the editor here (default: mirror dir)"`
	GUI       bool          `getopt:"--gui              launch the editor directly (no terminal)"`
	LSLParse  string        `getopt:"--lslparse=PATH    path to the lslparse binary"`
	NameRegex string        `getopt:"--name-regex=RE    regex whose group 1 is the script name"`
	PathSep   string        `getopt:"--path-sep?=CHAR   split the script name into directories on CHAR"`
	Always    bool          `getopt:"--always           transform even without the magic marker"`
	Obs       bool          `getopt:"--obs              obfuscate the upload (lslparse --obs)"`
	Flags     []string      `getopt:"--flags=ARGS       extra flags passed through to lslparse"`
	Poll      time.Duration `getopt:"--poll=DURATION    file-watch poll interval"`
	Log       string        `getopt:"--log=PATH         log file (- means stderr)"`
	Launcher  string        `getopt:"--launcher=PATH    custom launcher script/AppleScript"`
	Keep      bool          `getopt:"--keep             keep the scratch file on exit"`
	Inplace   bool          `getopt:"--inplace          write the viewer file in place"`
	NewScript string        `getopt:"--new_script=PATH  script to replace the standard LSL script with"`

	// Version retention (see store.go).
	Save    []string `getopt:"--save=TYPES       retain versions: lsl, elsl, both, or none"`
	Mirror  bool     `getopt:"--mirror           keep the latest version under mirror/"`
	History bool     `getopt:"--history          keep every version under history/"`
	DataDir string   `getopt:"--data-dir=PATH    prefix for objects/, mirror/, history/"`
}

// configPath returns the default helper config file, honoring $LSL_HELPER_CONFIG
// and otherwise using $XDG_CONFIG_HOME/lslparse/helper.conf (falling back to
// ~/.config/...).  An explicit --config flag, found by scanArg, layers another
// file over this one.
func configPath() string {
	if p := os.Getenv("LSL_HELPER_CONFIG"); p != "" {
		return expandPath(p)
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(script.Home, ".config")
	}
	return filepath.Join(base, "lslparse", "helper.conf")
}

// scanArg returns the value of --name / --name=VALUE / -name from argv, or ""
// if absent.  The options package's Flags reader applies a file's contents only
// when set before command-line parsing, so we must find --config in argv
// ourselves rather than letting getopt resolve it.
func scanArg(argv []string, name string) string {
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		for _, pfx := range []string{"--" + name, "-" + name} {
			if a == pfx {
				if i+1 < len(argv) {
					return argv[i+1]
				}
				return ""
			}
			if strings.HasPrefix(a, pfx+"=") {
				return a[len(pfx)+1:]
			}
		}
	}
	return ""
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// splitFlags splits a "flags" value on commas or whitespace.
func splitFlags(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
}

// flattenFlags re-splits each parsed --flags value so a single occurrence
// carrying several whitespace-separated arguments (as a config file's
// "flags = --norc -D NAME=1" line yields) becomes individual arguments.
func flattenFlags(in []string) []string {
	return splitFlags(strings.Join(in, ","))
}

// parseSave normalizes a "save" value into the set of content types to retain.
// Recognized tokens are "lsl", "elsl", "both" (= lsl+elsl), and "none"/empty
// (= nothing); unknown tokens are reported and ignored.
func parseSave(s string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for _, t := range splitFlags(s) {
		switch strings.ToLower(t) {
		case "both":
			add("elsl")
			add("lsl")
		case "none", "":
		case "lsl", "elsl":
			add(strings.ToLower(t))
		default:
			fmt.Fprintf(os.Stderr, "ignoring unknown save type %q\n", t)
		}
	}
	return out
}

// normalizeSave reduces the raw --save values (each possibly a comma- or
// space-separated list, repeatable on the command line) to the deduplicated
// content set.
func normalizeSave(in []string) []string {
	return parseSave(strings.Join(in, ","))
}

// defaultDataDir is $XDG_DATA_HOME/lslparse, falling back to
// ~/.local/share/lslparse.
func defaultDataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "lslparse")
	}
	return filepath.Join(script.Home, ".local", "share", "lslparse")
}

// defaultLogPath is the shared diagnostics log, $XDG_CACHE_HOME/lslparse/
// lslhelper.log falling back to ~/.cache/lslparse/lslhelper.log.  It is named
// per tool (not just "log") so lslparse itself could log alongside it later.
// All helper instances append to this one file, so a user can watch every
// session live with "tail -F".
func defaultLogPath() string {
	base := os.Getenv("XDG_CACHE_HOME")
	if base == "" {
		base = filepath.Join(script.Home, ".cache")
	}
	return filepath.Join(base, "lslparse", "lslhelper.log")
}

// loadConfig resolves all settings and returns the config plus the remaining
// positional arguments (the viewer temp-file path).
func loadConfig(argv []string) (*Config, []string, error) {
	lslDef := script.LSLParsePath
	if p, err := lookLSLParse(); err == nil {
		lslDef = p
	}

	// Lowest-precedence layer: built-in defaults overlaid with environment
	// variables.  The config file and then the command line override these.
	cfg := &Config{
		Editor:   firstNonEmpty(os.Getenv("VISUAL"), os.Getenv("EDITOR"), "vi"),
		Terminal: os.Getenv("LSL_HELPER_TERMINAL"),
		Title:    "%s", // default: the bare script name; "" disables titling
		LSLParse: firstNonEmpty(os.Getenv("LSLPARSE"), lslDef),
		Poll:     250 * time.Millisecond,
		Log:      firstNonEmpty(os.Getenv("LSL_HELPER_LOG"), defaultLogPath()),
		Launcher: os.Getenv("LSL_HELPER_LAUNCHER"),
		DataDir:  firstNonEmpty(os.Getenv("LSL_HELPER_DATA"), defaultDataDir()),
	}

	// Use an explicit getopt.Set so we can print usage for --help.  getopt
	// expects argv[0] to be the program name.
	set := getopt.New()
	set.SetProgram("lslhelper")
	set.SetParameters("<viewer-temp-file>")
	// The empty set name keeps config-file keys at top level (a non-empty name
	// would require them under a "name." sub-map); the program name is set
	// separately above.
	if err := options.RegisterSet("", cfg, set); err != nil {
		return nil, nil, err
	}

	// Apply the config files before parsing the command line so that an explicit
	// flag wins.  The default file is applied first, then any --config file on
	// top of it.  Unknown keys are tolerated (as the old hand-rolled reader
	// was), and a missing file is not an error (the "?" prefix).  These manual
	// Set calls are required: getopt marks --config seen only after invoking the
	// reader, which then declines to apply the file (see scanArg).
	cfg.File.IgnoreUnknown = true
	files := []string{configPath()}
	if p := scanArg(argv, "config"); p != "" {
		files = append(files, expandPath(p))
	}
	for _, p := range files {
		if err := cfg.File.Set("?"+p, nil); err != nil {
			return nil, nil, err
		}
	}

	if err := set.Getopt(append([]string{"lslhelper"}, argv...), nil); err != nil {
		return nil, nil, err
	}
	if cfg.Help {
		set.PrintUsage(os.Stdout)
		os.Exit(0)
	}
	args := set.Args()

	// Normalize the resolved values.
	cfg.LSLParse = expandPath(cfg.LSLParse)
	cfg.Launcher = expandPath(cfg.Launcher)
	cfg.DataDir = expandPath(cfg.DataDir)
	cfg.WorkDir = expandPath(cfg.WorkDir)
	if cfg.WorkDir == "" {
		// Default the working directory to the mirror tree so a relative
		// "#include" (and project ".lslrc") resolves against the scripts the
		// helper itself mirrors there.
		cfg.WorkDir = filepath.Join(cfg.DataDir, "mirror")
	}
	cfg.Flags = flattenFlags(cfg.Flags)
	cfg.Save = normalizeSave(cfg.Save)
	if cfg.Log != "" && cfg.Log != "-" {
		cfg.Log = expandPath(cfg.Log)
	}

	// --path-sep takes an optional value: "--path-sep" alone enables the
	// feature with the default separator ";"; "--path-sep=X" (or a config-file
	// "path-sep = X") picks X.  Without the flag at all, PathSep stays "" and
	// the feature is off.
	if cfg.PathSep == "" && set.IsSet("path-sep") {
		cfg.PathSep = ";"
	}

	// Validate the name regex up front so a bad pattern is reported once,
	// rather than silently falling back per call.
	if cfg.NameRegex != "" {
		if _, err := regexp.Compile(cfg.NameRegex); err != nil {
			fmt.Fprintf(os.Stderr, "ignoring invalid name-regex %q: %v\n", cfg.NameRegex, err)
			cfg.NameRegex = ""
		}
	}
	return cfg, args, nil
}

// expandPath expands a leading "~" and any $VARS in a path.
func expandPath(p string) string {
	if p == "" {
		return p
	}
	if p == "~" {
		return script.Home
	}
	if strings.HasPrefix(p, "~/") {
		p = filepath.Join(script.Home, p[2:])
	}
	return os.ExpandEnv(p)
}
