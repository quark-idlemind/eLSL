package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/quark-idlemind/elsl/script"
)

// runLSLParse is the indirection used to invoke lslparse.  It is a variable so
// tests can stub the external call.
var runLSLParse = script.EncodeDataExternal

// lookLSLParse finds the lslparse binary on PATH.
func lookLSLParse() (string, error) {
	return exec.LookPath("lslparse")
}

// encode runs the eLSL through lslparse, producing the comment-wrapped output
// that is uploaded to the viewer.  "-c" embeds the original source as a
// comment (so a failed compile still round-trips); "-e" emits errors as
// comments and makes lslparse exit zero on compile errors, so a non-nil error
// here means only that the lslparse binary itself could not be run.
func encode(content []byte, name string, cfg *Config) ([]byte, error) {
	// "--deps" makes lslparse list the files it pulled in via #include/#import
	// (as "//# depend:" lines) so the watcher can notice when one of them, not
	// just the scratch file, changes; splitDeps strips them before upload.
	flags := []string{"-c", "-e", "--deps"}
	if name != "" {
		flags = append(flags, "--path", name)
	}
	if cfg.Obs {
		flags = append(flags, "--obs")
	}
	flags = append(flags, cfg.Flags...)
	return runLSLParse(content, flags...)
}

// writeViewer writes data to the viewer's temp file.  By default it writes a
// sibling temp file and renames it over the target (atomic on POSIX, a single
// change event, no half-written reads).  With cfg.Inplace it truncates and
// rewrites the file in place, preserving the inode for viewers that watch it.
func writeViewer(path string, data []byte, cfg *Config) error {
	if cfg.Inplace {
		return os.WriteFile(path, data, 0644)
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".elslhelper-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// shQuote returns s safely single-quoted for a POSIX shell.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
