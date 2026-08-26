// The elslsize program predicts what llGetUsedMemory() will report for a
// standard-LSL script, broken down by global variable, user-defined function
// and event handler.
//
// Usage:
//
//	elslsize [--sort] [--summary] [--json] <script.lsl> ...
//
// A path of "-" reads the script from standard input.
//
// Flags:
//
//	--sort      order each section largest first instead of by source position
//	--summary   print only the section subtotals and the prediction
//	--json      print the report as JSON instead of as text
//	--terms     with --json, break the overhead into its parts
//	--version   print the version and exit
//
// A reading has two halves that behave differently:
//
//	llGetUsedMemory() = 512 * ceil(code_bytes / 512) + heap_bytes
//
// Code is allocated in 512-byte blocks and the heap the globals occupy is not,
// which is why one integer global moves a reading by exactly eight bytes and a
// small function often moves it by nothing.  Both halves are reported.
//
// The prediction is for the reading at the top of state_entry.  It does not
// include the heap a script allocates once it runs.  See package codesize and
// Documentation/SLMemoryModel.md.
//
// The input must be standard LSL: the eLSL extensions are refused rather than
// lowered, and no optimization is applied, so what is measured is the script as
// written.  Use elslc for eLSL.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/options"

	"github.com/quark-idlemind/elsl/codesize"
	"github.com/quark-idlemind/elsl/internal/buildinfo"
	"github.com/quark-idlemind/elsl/script/definitions"
)

type elslsizeFlags struct {
	Sort      bool          `getopt:"--sort -s order each section largest first"`
	Summary   bool          `getopt:"--summary print only the section subtotals and the total"`
	JSON      bool          `getopt:"--json report as JSON"`
	Terms     bool          `getopt:"--terms with --json, break the overhead into its parts"`
	DefAge    time.Duration `getopt:"--defage=DURATION how old the cache can get"`
	DefCache  string        `getopt:"--defcache=PATH location of the definitions cache"`
	DefSource string        `getopt:"--defsource=URL location of the definitions"`
	Version   bool          `getopt:"--version show the version and exit"`
}

func defaultFlags() *elslsizeFlags {
	return &elslsizeFlags{
		DefCache:  definitions.Cache,
		DefSource: definitions.Source,
		DefAge:    time.Hour * 24,
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func parseArgs(argv []string, stderr io.Writer) (*elslsizeFlags, *getopt.Set, []string, int) {
	flags := defaultFlags()
	set := getopt.New()
	set.SetProgram("elslsize")
	set.SetParameters("<script.lsl> ...")
	if err := options.RegisterSet("", flags, set); err != nil {
		fmt.Fprintln(stderr, err)
		return nil, nil, nil, 2
	}
	if err := set.Getopt(append([]string{"elslsize"}, argv...), nil); err != nil {
		fmt.Fprintln(stderr, err)
		set.PrintUsage(stderr)
		return nil, nil, nil, 1
	}
	return flags, set, set.Args(), 0
}

func run(argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags, set, args, exitCode := parseArgs(argv, stderr)
	if exitCode != 0 {
		return exitCode
	}

	// Answered before the definitions are loaded, which reaches for a cache
	// file and can fall back to the network: "which build is this?" must not
	// depend on either being reachable.
	if flags.Version {
		fmt.Fprintln(stdout, buildinfo.VersionLine())
		return 0
	}

	if len(args) == 0 {
		set.PrintUsage(stderr)
		return 1
	}

	// Loaded once and passed to every prediction: loading is the slow step and
	// the only one that can touch the network, and all the scripts on one
	// command line are compiled against the same Second Life.
	defs, err := codesize.LoadDefinitions(flags.DefSource, flags.DefCache, flags.DefAge)
	if err != nil {
		fmt.Fprintf(stderr, "Failed to load definitions: %v\n", err)
		return 1
	}
	opts := &codesize.Options{Definitions: defs, Terms: flags.Terms}

	// A file that will not compile costs the run its exit status but not the
	// remaining files: a caller sizing a directory wants every answer that can
	// be given, and the diagnostics for the one that could not.
	status := 0
	printed := false
	var reports []*codesize.Report
	for _, path := range args {
		src, name, err := readSource(path, stdin)
		if err != nil {
			fmt.Fprintln(stderr, err)
			status = 1
			continue
		}
		report, err := codesize.Predict(name, src, opts)
		if err != nil {
			fmt.Fprintln(stderr, err)
			status = 1
			continue
		}
		for _, w := range report.Warnings {
			fmt.Fprintf(stderr, "%s: %s\n", name, w)
		}
		if flags.JSON {
			reports = append(reports, report)
			continue
		}
		// One blank line BETWEEN reports and none before the first, so a
		// single-file run -- the common one -- has no leading blank.  Keyed on
		// what was PRINTED rather than on the loop index, so a file that failed
		// does not leave a blank line standing in for it.
		if printed {
			fmt.Fprintln(stdout)
		}
		printed = true
		if err := report.Print(stdout, codesize.PrintOptions{
			SortBySize:  flags.Sort,
			SummaryOnly: flags.Summary,
		}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}

	if flags.JSON && len(reports) > 0 {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		// A single file yields the report itself rather than a one-element
		// array, so the common case has no wrapper to index past.
		var v any = reports
		if len(reports) == 1 {
			v = reports[0]
		}
		if err := enc.Encode(v); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	return status
}

// readSource reads one command-line argument, returning its bytes and the name
// to report it under.  "-" is standard input, named "stdin" so diagnostics say
// something a reader can act on.
func readSource(path string, stdin io.Reader) ([]byte, string, error) {
	if path == "-" {
		src, err := io.ReadAll(stdin)
		if err != nil {
			return nil, "", fmt.Errorf("error reading stdin: %w", err)
		}
		return src, "stdin", nil
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("error reading %s: %w", path, err)
	}
	return src, path, nil
}
