// The elslc program transcribes enhanced LSL (Linden Scripting Language)
// into standard LSL.  Enhanced LSL is desinged to make scripting for second
// life more efficient.  Ths elslc program also provide some level of
// optimization, such as dead code removal,
package main

import (
	"fmt"
	"io"
	"io/ioutil"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pborman/getopt/v2"
	"github.com/pborman/indent"
	"github.com/pborman/options"

	"github.com/quark-idlemind/elsl/code"
	"github.com/quark-idlemind/elsl/internal/buildinfo"
	"github.com/quark-idlemind/elsl/internal/paths"
	"github.com/quark-idlemind/elsl/script"
	"github.com/quark-idlemind/elsl/script/definitions"
)

type elslcFlags struct {
	Verbose     bool          `getopt:"-v display additional information"`
	Include     []string      `getopt:"--include -I=PATH[,...] include paths"`
	Preamble    []string      `getopt:"--preamble=PATH[,...] always parse PATH"`
	Define      []string      `getopt:"--define -D=NAME[=VAL][,...] predefine values"`
	Pragma      []string      `getopt:"--pragma -P=NAME[,...] predeclared pragmas"`
	NoCode      bool          `getopt:"-n do not display code, only errors"`
	Comment     bool          `getopt:"-c --comment include original source as a comment"`
	Errors      bool          `getopt:"-e --errors include errors as comments"`
	Elides      bool          `getopt:"--elides show all elides"`
	CXRef       bool          `getopt:"--cxref show identifier cross reference"`
	Encode      bool          `getopt:"--encode encode the --comment source blob instead of emitting it as plain text"`
	Decode      bool          `getopt:"--decode just decode the input"`
	Path        string        `getopt:"--path=PATH set source path to PATH"`
	DefAge      time.Duration `getopt:"--defage=DURATION how old the cache can get"`
	DefCache    string        `getopt:"--defcache=PATH location of the definitions cache"`
	DefSource   string        `getopt:"--defsource=URL location of the definitions"`
	NoRC        bool          `getopt:"--norc do not load any .elslrc"`
	RC          string        `getopt:"--rc=PATH use PATH as the .elslrc instead of searching"`
	Info        bool          `getopt:"--info show additional information"`
	Standard    bool          `getopt:"--std only accept standard LSL"`
	NoOpt       bool          `getopt:"--noopt do not optimize"`
	PrettyPrint bool          `getopt:"--pp pretty print the input without translating it"`
	Attribute   bool          `getopt:"--attribute -a annotate output with #path/#line source directives"`
	Walks       bool          `getopt:"--walks report on stderr how many AST walks reached each function, handler, state and block"`
	Deps        bool          `getopt:"--deps emit a '//# depend:' line for each included file"`
	Version     bool          `getopt:"--version show the version and exit"`
}

func defaultFlags() *elslcFlags {
	return &elslcFlags{
		DefCache:  definitions.Cache,
		DefSource: definitions.Source,
		DefAge:    time.Hour * 24,
	}
}

var (
	start    = []byte("//##-- Start of original code.  Do not edit.")
	stop     = []byte("//##-- End of original code.  Do not edit.")
	preMagic = []byte("// Code preprocessed")
)

func expandPath(path string) string {
	if path == "~" {
		path = "${HOME}"
	} else if strings.HasPrefix(path, "~/") {
		path = "${HOME}/" + path[2:]
	}
	return os.ExpandEnv(path)
}

func findRC(path string, flags *elslcFlags, set *getopt.Set, stderr io.Writer) {
	dir, err := filepath.Abs(path)
	if err != nil {
		panic(err)
	}
	dict := map[string][]string{}
	if !flags.NoRC {
		if flags.RC != "" {
			// An explicit --rc replaces the search: read exactly that file and,
			// unlike the search, report failure since the user named it.
			if data, err := ioutil.ReadFile(flags.RC); err == nil {
				processRC(flags.RC, string(data), dict, stderr)
			} else {
				fmt.Fprintln(stderr, err)
			}
		} else {
			// The user-level file first, then the project one layered over
			// it: a later processRC overwrites a key and appends to a "+=".
			if path, data := userRC(); path != "" {
				processRC(path, data, dict, stderr)
			}
			if path, data := projectRC(dir); path != "" {
				processRC(path, data, dict, stderr)
			}
		}
	}
	// Sorted, because two things this loop produces are ordered by it: the
	// "unknown directive" diagnostics, which came out in a different order on
	// every run, and flags.Define, which is built by PREPENDING.  Define's order
	// is harmless -- Parse folds the defines into a map keyed by name, and the
	// names are distinct here -- but it costs nothing to settle it too (H18).
	for _, k := range slices.Sorted(maps.Keys(dict)) {
		vs := dict[k]
		switch k {
		case ".verbose":
			for _, v := range vs {
				switch v {
				case "1":
					if !set.IsSet('v') {
						flags.Verbose = true
					}
				case "0":
					if !set.IsSet('v') {
						flags.Verbose = false
					}
				default:
					fmt.Fprintf(stderr, ".verbose must be assigned 1 or 0\n")
				}
			}
		case ".include":
			for i, v := range vs {
				vs[i] = expandPath(v)
			}
			flags.Include = vs
		case ".pragma":
			if set.IsSet("pragma") {
				flags.Pragma = append(vs, flags.Pragma...)
			} else {
				flags.Pragma = vs
			}
		case ".preamble":
			if set.IsSet("preamble") {
				flags.Preamble = append(vs, flags.Preamble...)
			} else {
				flags.Preamble = vs
			}
		default:
			if k[0] == '.' {
				fmt.Fprintf(stderr, "%s: unknown directive\n", k)
			}
			flags.Define = append([]string{k + "=" + strings.Join(vs, " ")}, flags.Define...)
		}
	}
}

// userRC returns the user-level rc file and its contents, or "" if there is
// none: $XDG_CONFIG_HOME/elsl/elslrc (else ~/.config/elsl/elslrc), and failing
// that ~/.lslrc, the name used before the rename.
func userRC() (string, string) {
	path := filepath.Join(paths.Config(), "elslrc")
	if data, err := ioutil.ReadFile(path); err == nil {
		return path, string(data)
	}
	path = filepath.Join(paths.Home(), ".lslrc")
	if data, err := ioutil.ReadFile(path); err == nil {
		return path, string(data)
	}
	return "", ""
}

// projectRC returns the project rc file and its contents, or "" if there is
// none.  Walking up from dir, each directory is checked for .elslrc and then
// for .lslrc, and the walk stops at the first directory holding either: the
// nearest file wins, and the new name wins within a directory.
func projectRC(dir string) (string, string) {
	for {
		for _, name := range []string{".elslrc", ".lslrc"} {
			path := filepath.Join(dir, name)
			if data, err := ioutil.ReadFile(path); err == nil {
				return path, string(data)
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ""
		}
		dir = parent
	}
}

func processRC(path, data string, dict map[string][]string, stderr io.Writer) {
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}

		eq := strings.Index(line, "=")
		if eq <= 0 {
			fmt.Fprintf(stderr, "%s: invalid line: %s\n", path, line)
			continue
		}
		value := strings.TrimSpace(line[eq+1:])
		if line[eq-1] == '+' {
			name := strings.TrimSpace(line[:eq-1])
			if name != "" {
				dict[name] = append(dict[name], value)
			}
		} else {
			name := strings.TrimSpace(line[:eq])
			if name != "" {
				dict[name] = []string{value}
			}
		}
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func parseArgs(argv []string, stderr io.Writer) (*elslcFlags, *getopt.Set, []string, int) {
	flags := defaultFlags()
	set := getopt.New()
	set.SetProgram("elslc")
	if err := options.RegisterSet("", flags, set); err != nil {
		fmt.Fprintln(stderr, err)
		return nil, nil, nil, 2
	}
	if err := set.Getopt(append([]string{"elslc"}, argv...), nil); err != nil {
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
	// Before anything that can fail (rc files, definitions, the source itself):
	// asking a broken installation for its version is exactly when the answer
	// matters most.
	if flags.Version {
		fmt.Fprintln(stdout, buildinfo.VersionLine())
		return 0
	}
	if len(args) == 0 {
		if flags.Path != "" {
			findRC(flags.Path, flags, set, stderr)
		} else {
			findRC(".", flags, set, stderr)
		}
	} else {
		findRC(args[0], flags, set, stderr)
	}

	// p is constructed here and populated before the data is read so that
	// all configuration is set before Parse is called.
	p := script.New(nil) // defs loaded later; overwritten below after Load
	p.Verbose = flags.Verbose
	p.ImportPaths = append(p.ImportPaths, flags.Include...)

	var data []byte
	var path string
	var err error
	switch len(args) {
	case 0:
		// A piped compile still has to call its input something: every
		// diagnostic renders as "file:line[:column]", so with no name the
		// deprecation warning came out as "(:3)" -- an empty name and a bare
		// colon -- and errors fell back to a bare "Line 3:20" (U9).
		//
		// "<stdin>" and not "-": it is what this program already calls the
		// same input in the no-states message below, it is what gcc and clang
		// print for a piped compile, and the angle brackets cannot be mistaken
		// for a path the author could open.  ("-" also is not spelled that way
		// here: elslc has no "-" argument, only the no-argument form.)
		// --path still overrides it, which is how elslhelper supplies the real
		// script name.
		path = "<stdin>"
		data, err = ioutil.ReadAll(stdin)
	case 1:
		path = args[0]
		data, err = ioutil.ReadFile(path)
	default:
		fmt.Fprintln(stderr, "at most one source file may be given")
		return 1
	}
	if flags.Path != "" {
		path = flags.Path
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	var defines []script.Define
	for _, d := range flags.Define {
		var v string
		if x := strings.Index(d, "="); x > 0 {
			v = d[x+1:]
			d = d[:x]
		}
		defines = append(defines, script.Define{
			Name:  d,
			Value: v,
		})
	}

	// A test-case file compiles as its first case's INPUT:.  A file that is not
	// one at all decodes as (nil, nil) and falls straight through -- see
	// script.recognitionLines for how that answer is kept true of a source file
	// whatever its line endings are.
	//
	// A decode error is REPORTED rather than swallowed.  It used to be dropped on
	// the floor (`err == nil && len(tests) > 0`), so a fixture with a mis-typed
	// keyword or rewritten line endings was compiled as though the whole file
	// were LSL, and what the author saw was a syntax error about the word OUTPUT
	// -- a diagnostic that points at the section keyword and says nothing about
	// the file being malformed (T30).
	tests, err := script.DecodeTest(data)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", path, err)
		return 1
	}
	if len(tests) > 0 {
		if len(tests[0].Input) > 0 {
			data = []byte(tests[0].Input)
		}
		if len(tests) > 1 {
			fmt.Fprintf(stderr, "Skipping all but the first test in the file.")
		}
	}

	data, err = code.Decode(data)
	if err != nil {
		fmt.Fprintf(stderr, "%s\n", err)
		return 1
	}
	if flags.Decode {
		stdout.Write(data)
		return 0
	}
	var preamble []byte

	for _, pre := range flags.Preamble {
		predata, err := ioutil.ReadFile(expandPath(pre))
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if len(predata) > 0 {
			preamble = append(preamble, []byte(fmt.Sprintf("#path \"%s\"\n#line 0\n", pre))...)
			preamble = append(preamble, predata...)
		}
	}
	if len(preamble) > 0 {
		data = append(append(preamble, []byte(fmt.Sprintf("#path \"%s\"\n#line 0\n", path))...), data...)
	}
	// Fold the source's line endings to LF for the OTHER thing the source bytes
	// are used for: under -c they are copied into the output as the "original
	// code" comment block.  A file saved on Windows would otherwise put a raw CR
	// on every line of that block, so the same script compiled from a CRLF file
	// and from an LF file produced different bytes even though both compiled.
	// --decode returns above this point on purpose: that flag exists to hand
	// back exactly what was stored.
	//
	// The PARSER gets the file's own bytes, unfolded.  It normalizes its own
	// input (see script.NormalizeLineEndings) and can tell a line ending from a
	// character: a raw CR inside a string literal is a character SL keeps (C56),
	// and folding it here would destroy it before the lexer ever saw it.
	commentSource := script.NormalizeLineEndings(data)
	defs, err := definitions.Load(flags.DefSource, flags.DefCache, flags.DefAge)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	p.Definitions = defs
	p.Pragmas = flags.Pragma
	p.Defines = defines
	// --pp does NOT imply "standard".  It pretty-prints the source it was
	// given, which is eLSL; standard mode refuses eLSL enhancements outright.
	if flags.Standard {
		p.Pragmas = append(p.Pragmas, "standard")
	}
	if flags.NoOpt {
		p.Pragmas = append(p.Pragmas, "no-optimize")
	}
	// "pretty-print" sets "no-optimize" itself and goes further: it also skips
	// Translate, so the input is reformatted rather than lowered.
	if flags.PrettyPrint {
		p.Pragmas = append(p.Pragmas, "pretty-print")
	}
	// An LSL script must define at least one state; SL rejects one that does
	// not, and a state-less source -- everything commented out, or a header of
	// globals and functions -- renders as the empty string, so without this the
	// compiler printed nothing, exited 0, and a build script shipped an empty
	// file.  The check itself lives in script.CheckStates (E3038) so that a
	// library consumer hears it too; only the caller can say whether the input
	// was meant to BE a script, which is what this flag says.  See
	// LSLParse.RequireStates.
	//
	// It is set for every mode that emits a script, which is every mode not
	// named here:
	//
	//   - --cxref is a query mode.  It prints a cross reference and returns
	//     before any code is emitted, and running it over a state-less include
	//     file is the point of it (TestRunCXRefNoStates).
	//   - --decode is a query mode too, and returns further up still -- before
	//     Parse is even reached -- so this could not reach it in any case; it is
	//     named because it belongs in the list of things elslc does that are not
	//     compiling a script.
	//   - --pp emits no script.  It is a reformatter: it skips Translate
	//     entirely, its output is its input, and reformatting a header or an
	//     include file is a thing people do.  "This is not a whole script" is
	//     not its business, so it accepts one that is not.
	//
	// (--pp is the one behaviour change here.  It used to be refused, because
	// the old driver-side check did not exempt it; --pp does not reach
	// CheckStates at all, so leaving the flag clear is also the only way it
	// could still have been refused.)
	p.RequireStates = !flags.CXRef && !flags.Decode && !flags.PrettyPrint
	r := p.Parse(stdout, path, data)
	if flags.Deps {
		// One line per included file, emitted before any code so a consumer
		// (elslhelper) can find and strip them regardless of --comment/--encode.
		// These name local files; they are for tooling, not for the script.
		for _, dep := range r.Includes {
			fmt.Fprintf(stdout, "//# depend: %s\n", dep)
		}
		// The show-size pragma is likewise for the tooling: elslhelper reads
		// this marker and prepends the predicted-size comment to the upload,
		// exactly as its --size flag would.  Rides the --deps gate because
		// both are "//# " tool lines for the same consumer, which strips
		// every such line before anything reaches the viewer.
		for _, pr := range r.Pragmas {
			if pr == "show-size" {
				fmt.Fprintf(stdout, "//# show-size\n")
			}
		}
	}
	if flags.Info {
		fmt.Fprintf(stdout, "//: Number of optimization 1 passes: %d\n", r.Passes1)
		fmt.Fprintf(stdout, "//: Number of optimization 2 passes: %d\n", r.Passes2)
	}
	if len(r.Errors) > 0 {
		var w io.Writer = stderr
		if flags.Errors {
			w = indent.NewWriter(stdout, "// ")
		}
		for _, err := range r.Errors {
			fmt.Fprintf(w, "%s\n", err)
		}
		if !flags.Errors && r.Fatal {
			return 1
		}
	}
	if flags.CXRef {
		for _, uid := range r.CXRefIDs {
			var mark string
			if uid.Param {
				mark = "*"
			}
			fmt.Fprintf(stdout, "%s%s%s[%d]", mark, uid.Name, uid.Scope, len(r.CXRef[uid]))
			for _, l := range r.CXRef[uid] {
				if l.File == path || l.File == "" {
					fmt.Fprintf(stdout, " %d:%d", l.Line, l.Column)
				} else {
					fmt.Fprintf(stdout, " %s:%d:%d", l.File, l.Line, l.Column)
				}
			}
			fmt.Fprintln(stdout)
		}
		return 0
	}
	// A parse that failed hands back no script, and then there is nothing to
	// report elides from; the errors above are the news.  Without the nil check
	// --elides turned every syntax error into a Go panic, which is the one
	// diagnostic outcome worse than a wrong message (U20).  The other paths that
	// touch r.Script are already nil-safe: the states check tests it, Bytes and
	// FormatAttributed return empty for a nil script, and PrintCallTree is a
	// no-op unless the pragma is set and returns early on nil besides.
	if flags.Elides && r.Script != nil {
		for _, em := range r.Script.Elided {
			if em.Elided() {
				fmt.Fprintf(stdout, "%s\n", em.Message)
			}
		}

	}
	r.PrintCallTree()
	if false && flags.Comment {
		fmt.Fprintf(stdout, "%s at %s\n", preMagic, time.Now().Local().Format("2006-01-02 15:04:05 MST"))
	}
	if len(r.Comments) > 0 {
		fmt.Fprintln(stdout, strings.Join(r.Comments, "\n"))
	}
	if len(commentSource) > 0 && commentSource[len(commentSource)-1] != '\n' {
		commentSource = append(commentSource, '\n')
	}
	if flags.Comment {
		if flags.Encode {
			data, err := code.Encode(commentSource)
			if err != nil {
				fmt.Fprintf(stderr, "%s\n", err)
				return 1
			}
			stdout.Write(data)
			fmt.Fprintln(stdout)
		} else {
			fmt.Fprintf(stdout, "%s\n", buildinfo.BuildStamp())
			fmt.Fprintf(stdout, "%s\n", buildinfo.CompileStamp(time.Now()))
			fmt.Fprintf(stdout, "%s\n", start)
			stdout.Write(indent.Bytes([]byte("// "), commentSource))
			fmt.Fprintf(stdout, "%s\n", stop)
		}
	}
	// $warn directives that survived dead-code elimination lead the
	// generated code as comments (to stderr under -n, which emits no code).
	if len(r.Warnings) > 0 {
		w := io.Writer(stdout)
		if flags.NoCode {
			w = stderr
		}
		for _, warn := range r.Warnings {
			fmt.Fprintf(w, "// warning: %s\n", warn)
		}
	}
	// --walks reports per-node walk counts (T28).  On stderr, so the code on
	// stdout is the same with or without it; and after Parse, so it describes
	// the whole compile.  WalkReport discounts its own walk.
	if flags.Walks && r.Script != nil {
		script.WriteWalkReport(stderr, r.Script)
	}
	if len(r.Errors) == 0 && !flags.NoCode {
		if flags.Attribute {
			fmt.Fprint(stdout, script.FormatAttributed(r.Script))
		} else {
			fmt.Fprintf(stdout, "%v", r.Script)
		}
	}
	return 0
}
