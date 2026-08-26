package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/options"
	"github.com/quark-idlemind/elsl/internal/buildinfo"
	"github.com/quark-idlemind/elsl/internal/lslconfig"
	"github.com/quark-idlemind/elsl/internal/paths"
	"github.com/quark-idlemind/elsl/script"
)

var errHelp = errors.New("help requested")

// Config holds the resolved settings for one helper run and doubles as the
// command-line option set parsed by the pborman/options package.  Each field's
// value before parsing is its lowest-precedence default (a built-in or an
// environment variable); the config file overrides those, and an explicit
// command-line flag overrides the config file.  A few fields are normalized
// after parsing (see loadConfig): paths are tilde/$VAR expanded, Flags is
// flattened into individual arguments, and Save is reduced to its content set.
type Config struct {
	Help    bool          `getopt:"--help -h          show this help and exit"`
	Version bool          `getopt:"--version         show the version and exit"`
	File    options.Flags `getopt:"--config=PATH      read settings from PATH (key = value)"`

	Editor    string        `getopt:"--editor=CMD       editor command"`
	Terminal  string        `getopt:"--terminal=NAME    terminal emulator (Linux)"`
	Title     string        `getopt:"--title=FMT        terminal title; %s = script name, empty disables"`
	Profile   string        `getopt:"--term-profile=NAME  terminal profile / macOS settings-set to apply"`
	Bg        string        `getopt:"--bg=COLOR         terminal background color (OSC; not Terminal.app)"`
	Fg        string        `getopt:"--fg=COLOR         terminal foreground color (OSC; not Terminal.app)"`
	WorkDir   string        `getopt:"--workdir=PATH     run elslc and the editor here (default: mirror dir)"`
	GUI       bool          `getopt:"--gui              launch the editor directly (no terminal)"`
	ELSLC     string        `getopt:"--elslc=PATH       path to the elslc binary"`
	NameRegex string        `getopt:"--name-regex=RE    regex whose group 1 is the script name"`
	PathSep   string        `getopt:"--path-sep?=CHAR   split the script name into directories on CHAR"`
	Always    bool          `getopt:"--always           transform even without the magic marker"`
	Obs       bool          `getopt:"--obs              encode the uploaded source blob (elslc --encode)"`
	Flags     []string      `getopt:"--flags=ARGS       extra flags passed through to elslc"`
	Poll      time.Duration `getopt:"--poll=DURATION    file-watch poll interval"`
	Log       string        `getopt:"--log=PATH         log file (- means stderr)"`
	Launcher  string        `getopt:"--launcher=PATH    custom launcher script/AppleScript"`
	Keep      bool          `getopt:"--keep             keep the scratch file on exit"`
	Inplace   bool          `getopt:"--inplace          write the viewer file in place"`
	Size      bool          `getopt:"--size             prefix the uploaded script with a size comment"`
	NewScript string        `getopt:"--new_script=PATH  script to replace the standard LSL script with"`

	// Version retention (see internal/store).
	Save        []string `getopt:"--save=TYPES         mirror versions: lsl, elsl, both, or none"`
	HistorySave []string `getopt:"--history-save=TYPES history versions: lsl, elsl, both, or none (default: same as --save)"`
	Mirror      bool     `getopt:"--mirror             keep the latest version under mirror/"`
	History     bool     `getopt:"--history            keep every version under history/"`
	DataDir     string   `getopt:"--data-dir=PATH      prefix for objects/, mirror/, history/"`
}

// flattenFlags re-splits each parsed --flags value so a single occurrence
// carrying several whitespace-separated arguments (as a config file's
// "flags = --norc -D NAME=1" line yields) becomes individual arguments.
func flattenFlags(in []string) []string {
	return lslconfig.SplitFlags(strings.Join(in, ","))
}

// defaultLogPath is the shared diagnostics log, $XDG_CACHE_HOME/elsl/
// elslhelper.log falling back to ~/.cache/elsl/elslhelper.log.  It is named
// per tool (not just "log") so elslc itself could log alongside it later.
// All helper instances append to this one file, so a user can watch every
// session live with "tail -F".
func defaultLogPath() string {
	return filepath.Join(paths.Cache(), "elslhelper.log")
}

// loadConfig resolves all settings and returns the config plus the remaining
// positional arguments (the viewer temp-file path).
func loadConfig(argv []string) (*Config, []string, error) {
	cfg, args, err := loadConfigTo(argv, os.Stdout)
	if errors.Is(err, errHelp) {
		os.Exit(0)
	}
	return cfg, args, err
}

func loadConfigTo(argv []string, usage io.Writer) (*Config, []string, error) {
	// --version is answered BEFORE the flag machinery runs, because --config is
	// read during parsing: a missing or malformed config file would otherwise
	// make "which build is this?" fail, and a broken config is exactly when
	// someone asks.  Only a bare --version counts, and only before "--", so
	// this cannot swallow a filename or an option value.
	for _, a := range argv {
		if a == "--" {
			break
		}
		if a == "--version" {
			fmt.Fprintln(usage, buildinfo.VersionLine())
			return nil, nil, errHelp
		}
	}

	elslcDef := script.ELSLCPath
	if p, err := lookELSLC(); err == nil {
		elslcDef = p
	}

	// Lowest-precedence layer: built-in defaults overlaid with environment
	// variables.  The config file and then the command line override these.
	cfg := &Config{
		Editor:   lslconfig.FirstNonEmpty(os.Getenv("VISUAL"), os.Getenv("EDITOR"), "vi"),
		Terminal: os.Getenv("ELSL_HELPER_TERMINAL"),
		Title:    "%s", // default: the bare script name; "" disables titling
		ELSLC:    lslconfig.FirstNonEmpty(os.Getenv("ELSLC"), elslcDef),
		Poll:     250 * time.Millisecond,
		Log:      lslconfig.FirstNonEmpty(os.Getenv("ELSL_HELPER_LOG"), defaultLogPath()),
		Launcher: os.Getenv("ELSL_HELPER_LAUNCHER"),
		DataDir:  lslconfig.FirstNonEmpty(os.Getenv("ELSL_HELPER_DATA"), lslconfig.DefaultDataDir()),
	}

	// Use an explicit getopt.Set so we can print usage for --help.  getopt
	// expects argv[0] to be the program name.
	set := getopt.New()
	set.SetProgram("elslhelper")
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
	// reader, which then declines to apply the file (see lslconfig.ScanArg).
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

	if err := set.Getopt(append([]string{"elslhelper"}, argv...), nil); err != nil {
		return nil, nil, err
	}
	if cfg.Help {
		set.PrintUsage(usage)
		return cfg, nil, errHelp
	}
	if cfg.Version {
		fmt.Fprintln(usage, buildinfo.VersionLine())
		return cfg, nil, errHelp
	}
	args := set.Args()

	// Normalize the resolved values.
	cfg.ELSLC = lslconfig.ExpandPath(cfg.ELSLC)
	cfg.Launcher = lslconfig.ExpandPath(cfg.Launcher)
	cfg.DataDir = lslconfig.ExpandPath(cfg.DataDir)
	cfg.WorkDir = lslconfig.ExpandPath(cfg.WorkDir)
	if cfg.WorkDir == "" {
		// Default the working directory to the mirror tree so a relative
		// "#include" (and project ".elslrc") resolves against the scripts the
		// helper itself mirrors there.
		cfg.WorkDir = filepath.Join(cfg.DataDir, "mirror")
	}
	cfg.Flags = flattenFlags(cfg.Flags)
	cfg.Save = lslconfig.NormalizeSave(cfg.Save)
	// history-save defaults to the same set as save; an explicit value (flag
	// or config file, even "none") overrides it independently.
	if len(cfg.HistorySave) == 0 {
		cfg.HistorySave = cfg.Save
	} else {
		cfg.HistorySave = lslconfig.NormalizeSave(cfg.HistorySave)
	}
	if cfg.Log != "" && cfg.Log != "-" {
		cfg.Log = lslconfig.ExpandPath(cfg.Log)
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
