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

// Config holds the resolved settings for one helper run.  Each field is filled
// from, in decreasing precedence: an explicit command-line flag, the config
// file, an environment variable, then a built-in default.
type Config struct {
	Editor    string        // editor command, e.g. "vi" or "code -w"
	Terminal  string        // terminal emulator (Linux); "" means autodetect
	GUI       bool          // run the editor directly (no terminal window)
	LSLParse  string        // path to the lslparse binary
	NameRegex string        // override for extracting the script name from the path
	Always    bool          // transform even without the magic marker
	Obs       bool          // pass --obs to lslparse (obfuscated upload)
	Flags     []string      // extra flags passed through to lslparse
	Poll      time.Duration // file-watch poll interval
	Log       string        // diagnostics log file ("-" means stderr)
	Launcher  string        // custom launcher script/AppleScript (overrides openTerminal)
	Keep      bool          // keep the scratch .elsl file on exit (debugging)
	Inplace   bool          // write the viewer file in place instead of temp+rename

	// Version retention (see store.go).
	Save    []string // content types to keep: "elsl" and/or "lsl" (empty = none)
	Mirror  bool     // maintain mirror/ (latest version of each script)
	History bool     // maintain history/ (every version)
	DataDir string   // prefix for objects/, mirror/, history/
}

// configPath returns the path to the helper config file, honoring (in order)
// $LSL_HELPER_CONFIG, a --config argument, then the XDG default
// $XDG_CONFIG_HOME/lslparse/helper.conf (falling back to ~/.config/...).
func configPath(argv []string) string {
	if p := os.Getenv("LSL_HELPER_CONFIG"); p != "" {
		return expandPath(p)
	}
	if p := scanArg(argv, "config"); p != "" {
		return expandPath(p)
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(script.Home, ".config")
	}
	return filepath.Join(base, "lslparse", "helper.conf")
}

// scanArg returns the value of --name / --name=VALUE / -name from argv, or ""
// if absent.  Used to find --config before the full flag set is built.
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

// loadConfigFile parses a simple "key = value" file.  Blank lines and lines
// beginning with '#' are ignored.  A missing file yields an empty map.
func loadConfigFile(path string) map[string]string {
	m := map[string]string{}
	data, err := os.ReadFile(path)
	if err != nil {
		return m
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			fmt.Fprintf(os.Stderr, "%s: ignoring invalid line: %s\n", path, line)
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		m[key] = val
	}
	return m
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// splitFlags splits a config "flags" value on commas or whitespace.
func splitFlags(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t'
	})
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

// defaultDataDir is $XDG_DATA_HOME/lslparse, falling back to
// ~/.local/share/lslparse.
func defaultDataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "lslparse")
	}
	return filepath.Join(script.Home, ".local", "share", "lslparse")
}

// cliOptions mirrors Config for command-line parsing via the pborman/options
// package (the same package main.go uses).  Each field's pre-set value is the
// getopt default, so an explicit flag overrides it while an absent flag keeps
// the config/env-resolved value.  Flags is a single string here (split into
// Config.Flags); Config is the --config path, consumed earlier by configPath.
type cliOptions struct {
	Help      bool          `getopt:"--help -h          show this help and exit"`
	Config    string        `getopt:"--config=PATH      path to the config file"`
	Editor    string        `getopt:"--editor=CMD       editor command"`
	Terminal  string        `getopt:"--terminal=NAME    terminal emulator (Linux)"`
	GUI       bool          `getopt:"--gui              launch the editor directly (no terminal)"`
	LSLParse  string        `getopt:"--lslparse=PATH    path to the lslparse binary"`
	NameRegex string        `getopt:"--name-regex=RE    regex whose group 1 is the script name"`
	Always    bool          `getopt:"--always           transform even without the magic marker"`
	Obs       bool          `getopt:"--obs              obfuscate the upload (lslparse --obs)"`
	Flags     string        `getopt:"--flags=ARGS       extra flags passed through to lslparse"`
	Poll      time.Duration `getopt:"--poll=DURATION    file-watch poll interval"`
	Log       string        `getopt:"--log=PATH         log file (- means stderr)"`
	Launcher  string        `getopt:"--launcher=PATH    custom launcher script/AppleScript"`
	Keep      bool          `getopt:"--keep             keep the scratch file on exit"`
	Inplace   bool          `getopt:"--inplace          write the viewer file in place"`
	Save      string        `getopt:"--save=TYPES       retain versions: lsl, elsl, both, or none"`
	Mirror    bool          `getopt:"--mirror           keep the latest version under mirror/"`
	History   bool          `getopt:"--history          keep every version under history/"`
	DataDir   string        `getopt:"--data-dir=PATH    prefix for objects/, mirror/, history/"`
}

// loadConfig resolves all settings and returns the config plus the remaining
// positional arguments (the viewer temp-file path).
func loadConfig(argv []string) (*Config, []string, error) {
	file := loadConfigFile(configPath(argv))

	lslDef := script.LSLParsePath
	if p, err := lookLSLParse(); err == nil {
		lslDef = p
	}
	poll := 250 * time.Millisecond
	if v := file["poll"]; v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			poll = d
		} else {
			fmt.Fprintf(os.Stderr, "config: bad poll %q: %v\n", v, err)
		}
	}

	// Pre-populate from (config file > environment > built-in default); these
	// become the getopt defaults below.
	o := &cliOptions{
		Editor:    firstNonEmpty(file["editor"], os.Getenv("VISUAL"), os.Getenv("EDITOR"), "vi"),
		Terminal:  firstNonEmpty(file["terminal"], os.Getenv("LSL_HELPER_TERMINAL")),
		GUI:       truthy(file["gui"]),
		LSLParse:  firstNonEmpty(file["lslparse"], os.Getenv("LSLPARSE"), lslDef),
		NameRegex: file["name-regex"],
		Always:    truthy(file["always"]),
		Obs:       truthy(file["obs"]),
		Flags:     file["flags"],
		Poll:      poll,
		Log:       firstNonEmpty(file["log"], os.Getenv("LSL_HELPER_LOG")),
		Launcher:  firstNonEmpty(file["launcher"], os.Getenv("LSL_HELPER_LAUNCHER")),
		Keep:      truthy(file["keep"]),
		Inplace:   truthy(file["inplace"]),
		Save:      file["save"],
		Mirror:    truthy(file["mirror"]),
		History:   truthy(file["history"]),
		DataDir:   firstNonEmpty(file["data-dir"], os.Getenv("LSL_HELPER_DATA"), defaultDataDir()),
	}

	// Use an explicit getopt.Set so we can print usage for --help.  getopt
	// expects argv[0] to be the program name.
	set := getopt.New()
	set.SetProgram("lslhelper")
	set.SetParameters("<viewer-temp-file>")
	if err := options.RegisterSet("lslhelper", o, set); err != nil {
		return nil, nil, err
	}
	if err := set.Getopt(append([]string{"lslhelper"}, argv...), nil); err != nil {
		return nil, nil, err
	}
	if o.Help {
		set.PrintUsage(os.Stdout)
		os.Exit(0)
	}
	args := set.Args()

	cfg := &Config{
		Editor:    o.Editor,
		Terminal:  o.Terminal,
		GUI:       o.GUI,
		LSLParse:  expandPath(o.LSLParse),
		NameRegex: o.NameRegex,
		Always:    o.Always,
		Obs:       o.Obs,
		Flags:     splitFlags(o.Flags),
		Poll:      o.Poll,
		Log:       o.Log,
		Launcher:  expandPath(o.Launcher),
		Keep:      o.Keep,
		Inplace:   o.Inplace,
		Save:      parseSave(o.Save),
		Mirror:    o.Mirror,
		History:   o.History,
		DataDir:   expandPath(o.DataDir),
	}
	if cfg.Log != "" && cfg.Log != "-" {
		cfg.Log = expandPath(cfg.Log)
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
