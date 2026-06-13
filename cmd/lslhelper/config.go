package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/quark-idlemind/elsl/script"
)

// Config holds the resolved settings for one helper run.  Each field is filled
// from, in decreasing precedence: an explicit command-line flag, the config
// file, an environment variable, then a built-in default.
type Config struct {
	Editor   string        // editor command, e.g. "vi" or "code -w"
	Terminal string        // terminal emulator (Linux); "" means autodetect
	GUI      bool          // run the editor directly (no terminal window)
	LSLParse string        // path to the lslparse binary
	Magic    string        // opt-in marker prefix, e.g. "//@"
	Always   bool          // transform even without the magic marker
	Obs      bool          // pass --obs to lslparse (obfuscated upload)
	Flags    []string      // extra flags passed through to lslparse
	Poll     time.Duration // file-watch poll interval
	Log      string        // diagnostics log file ("-" means stderr)
	Launcher string        // custom launcher script/AppleScript (overrides openTerminal)
	Keep     bool          // keep the scratch .elsl file on exit (debugging)
	Inplace  bool          // write the viewer file in place instead of temp+rename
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

// loadConfig resolves all settings and returns the config plus the remaining
// positional arguments (the viewer temp-file path).
func loadConfig(argv []string) (*Config, []string, error) {
	file := loadConfigFile(configPath(argv))

	// Defaults from (config > env > built-in), used as the flag defaults so
	// that an explicit flag overrides them and an absent flag does not.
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

	cfg := &Config{
		Editor:   firstNonEmpty(file["editor"], os.Getenv("VISUAL"), os.Getenv("EDITOR"), "vi"),
		Terminal: firstNonEmpty(file["terminal"], os.Getenv("LSL_HELPER_TERMINAL")),
		GUI:      truthy(file["gui"]),
		LSLParse: firstNonEmpty(file["lslparse"], os.Getenv("LSLPARSE"), lslDef),
		Magic:    firstNonEmpty(file["magic"], os.Getenv("LSL_HELPER_MAGIC"), "//@"),
		Always:   truthy(file["always"]),
		Obs:      truthy(file["obs"]),
		Flags:    splitFlags(file["flags"]),
		Poll:     poll,
		Log:      firstNonEmpty(file["log"], os.Getenv("LSL_HELPER_LOG")),
		Launcher: firstNonEmpty(file["launcher"], os.Getenv("LSL_HELPER_LAUNCHER")),
		Keep:     truthy(file["keep"]),
		Inplace:  truthy(file["inplace"]),
	}

	fs := flag.NewFlagSet("lslhelper", flag.ContinueOnError)
	var extra string
	fs.String("config", "", "path to the config file")
	fs.StringVar(&cfg.Editor, "editor", cfg.Editor, "editor command")
	fs.StringVar(&cfg.Terminal, "terminal", cfg.Terminal, "terminal emulator (Linux)")
	fs.BoolVar(&cfg.GUI, "gui", cfg.GUI, "launch the editor directly (no terminal)")
	fs.StringVar(&cfg.LSLParse, "lslparse", cfg.LSLParse, "path to the lslparse binary")
	fs.StringVar(&cfg.Magic, "magic", cfg.Magic, "opt-in comment marker")
	fs.BoolVar(&cfg.Always, "always", cfg.Always, "transform even without the magic marker")
	fs.BoolVar(&cfg.Obs, "obs", cfg.Obs, "obfuscate the upload (lslparse --obs)")
	fs.StringVar(&extra, "flags", "", "extra flags passed through to lslparse")
	fs.DurationVar(&cfg.Poll, "poll", cfg.Poll, "file-watch poll interval")
	fs.StringVar(&cfg.Log, "log", cfg.Log, "log file (\"-\" for stderr)")
	fs.StringVar(&cfg.Launcher, "launcher", cfg.Launcher, "custom launcher script/AppleScript")
	fs.BoolVar(&cfg.Keep, "keep", cfg.Keep, "keep the scratch file on exit")
	fs.BoolVar(&cfg.Inplace, "inplace", cfg.Inplace, "write the viewer file in place")

	if err := fs.Parse(argv); err != nil {
		return nil, nil, err
	}
	if extra != "" {
		cfg.Flags = splitFlags(extra)
	}

	// Expand "~" and $VARS in path-valued settings.
	cfg.LSLParse = expandPath(cfg.LSLParse)
	cfg.Launcher = expandPath(cfg.Launcher)
	if cfg.Log != "" && cfg.Log != "-" {
		cfg.Log = expandPath(cfg.Log)
	}
	return cfg, fs.Args(), nil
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
