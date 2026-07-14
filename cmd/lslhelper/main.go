// Command lslhelper bridges lslparse into the Second Life viewer's external
// editor feature.  The viewer is configured (via the ExternalEditor debug
// setting) to launch this program with the path of a temporary .lsl file.
//
// The helper decodes that file back to the original eLSL, opens the user's
// editor on a scratch copy, and on every save runs the scratch file through
// "lslparse -c -e" and writes the result back to the viewer's temp file (which
// the viewer then re-uploads and compiles).  See Documentation/Helper-Design.md
// for the full design and Helper.md for the requirements.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/quark-idlemind/elsl/script"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(argv []string, stdout, stderr io.Writer) int {
	cfg, args, err := loadConfigTo(argv, stdout)
	if errors.Is(err, errHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}

	logger, closeLog := setupLog(cfg)
	defer closeLog()
	logger.Printf("Args: '%s'", strings.Join(args, "', '"))

	if len(args) != 1 {
		return fail(logger, stderr, 2, "usage: lslhelper [options] <viewer-temp-file>")
	}
	viewer := args[0]

	// Point script.EncodeDataExternal at the resolved lslparse binary.
	script.LSLParsePath = cfg.LSLParse

	fileData, err := os.ReadFile(viewer)
	if err != nil {
		return fail(logger, stderr, 1, "cannot read %s: %v", viewer, err)
	}
	if cfg.NewScript != "" && bytes.Equal(fileData, defaultScript) {
		newData, err := os.ReadFile(cfg.NewScript)
		if err != nil {
			var buf bytes.Buffer
			fmt.Fprintf(&buf, "// %v\n", err)
			buf.Write(fileData)
			fileData = buf.Bytes()
		} else {
			fileData = newData
		}
	}

	// Resolve the viewer path before changing directory so later writes still
	// target it, then run in the working directory so lslparse (a child of this
	// process) resolves #include and .lslrc deterministically there.
	if abs, err := filepath.Abs(viewer); err == nil {
		viewer = abs
	}
	enterWorkDir(cfg, logger)

	elsl, enhanced := decodePipeline(fileData, magicMarker)
	// A "//@ lib" directive marks a library: always passed through verbatim,
	// even under --always or after a wrapper round trip.
	transform := !hasLib(elsl, magicMarker) && (enhanced || cfg.Always)

	name, declared := resolveName(elsl, viewer, magicMarker, cfg.NameRegex, cfg.PathSep)
	scratch, err := writeScratch(name, elsl)
	if err != nil {
		return fail(logger, stderr, 1, "cannot create scratch file: %v", err)
	}

	sess, err := startSession(cfg, scratch, name)
	if err != nil {
		if !cfg.Keep {
			os.Remove(scratch)
		}
		return fail(logger, stderr, 1, "cannot launch editor: %v", err)
	}

	logger.Printf("editing %q (transform=%v) scratch=%s editor-pid=%d", name, transform, scratch, sess.pid)

	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGINT, syscall.SIGTERM)

	w := &watcher{
		cfg:       cfg,
		scratch:   scratch,
		viewer:    viewer,
		name:      name,
		declared:  declared,
		transform: transform,
		log:       logger,
		store:     newStore(cfg, logger),
	}
	w.run(sess.Done(), sigc)

	sess.cleanup(cfg.Keep)
	if !cfg.Keep {
		os.Remove(scratch)
	}
	return 0
}

// enterWorkDir changes into cfg.WorkDir so that lslparse -- spawned as a child
// of this process and fed source on stdin (no file path) -- resolves relative
// #include and .lslrc against a known directory rather than whatever directory
// the viewer happened to launch the helper in.  A --gui editor, also a child,
// inherits it too; a terminal editor gets it from the wrapper's own "cd"
// (session.go).  The directory is created if missing; any failure is logged and
// non-fatal (the helper just stays where it is).
func enterWorkDir(cfg *Config, logger *log.Logger) {
	if cfg.WorkDir == "" {
		return
	}
	if err := os.MkdirAll(cfg.WorkDir, 0755); err != nil {
		logger.Printf("workdir %s: %v (staying in the current directory)", cfg.WorkDir, err)
		return
	}
	if err := os.Chdir(cfg.WorkDir); err != nil {
		logger.Printf("workdir %s: %v (staying in the current directory)", cfg.WorkDir, err)
		return
	}
	logger.Printf("working directory: %s", cfg.WorkDir)
}

// fatal logs a startup failure to both the log and stderr (so an interactive
// run sees it even though routine logging goes to a file), then exits.
func fatal(logger *log.Logger, code int, format string, a ...any) {
	os.Exit(fail(logger, os.Stderr, code, format, a...))
}

func fail(logger *log.Logger, stderr io.Writer, code int, format string, a ...any) int {
	msg := fmt.Sprintf(format, a...)
	logger.Print(msg)
	fmt.Fprintln(stderr, "lslhelper: "+msg)
	return code
}

// writeScratch writes the eLSL to a temp .elsl file named after the script.
func writeScratch(name string, elsl []byte) (string, error) {
	base := name
	if base == "" {
		base = "script"
	}
	base = sanitize(base)
	path := filepath.Join(os.TempDir(), fmt.Sprintf("%s-%d.elsl", base, os.Getpid()))
	if err := os.WriteFile(path, elsl, 0644); err != nil {
		return "", err
	}
	return path, nil
}

// sanitize makes a script name safe for use as a filename component.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		case r == '-', r == '_', r == '.':
			return r
		default:
			return '_'
		}
	}, s)
}

// setupLog returns a logger and a close function.  The helper has no
// controlling terminal, so by default diagnostics go to a single shared file
// (cfg.Log defaults to ~/.cache/lslparse/lslhelper.log) opened O_APPEND, which
// every concurrent instance shares so a user can follow them all with
// "tail -F"; "-" selects stderr instead.  The PID in the prefix attributes each
// interleaved line to its session.  Any failure to open the file falls back to
// stderr rather than losing diagnostics.
func setupLog(cfg *Config) (*log.Logger, func()) {
	prefix := fmt.Sprintf("lslhelper[%d]: ", os.Getpid())
	if cfg.Log == "-" {
		return log.New(os.Stderr, prefix, log.LstdFlags), func() {}
	}
	if err := os.MkdirAll(filepath.Dir(cfg.Log), 0755); err != nil {
		return log.New(os.Stderr, prefix, log.LstdFlags), func() {}
	}
	f, err := os.OpenFile(cfg.Log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return log.New(os.Stderr, prefix, log.LstdFlags), func() {}
	}
	return log.New(f, prefix, log.LstdFlags), func() { f.Close() }
}
