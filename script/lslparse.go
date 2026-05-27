package script

import (
	"fmt"
	"io"
	"os"

	"github.com/quark-idlemind/elsl/script/definitions"
)

// LSLParse is a configured parser instance.  Construct one via New(),
// optionally populate the per-parse fields, then call Parse(path, input).
//
// An LSLParse instance is single-use-friendly but reusable: call Parse
// multiple times if desired.
//
// Safe to call Parse concurrently on different *LSLParse instances.
// Not safe to call Parse concurrently on the same instance.
//
// Note: Result.Script.String() reads the package-level Newline, Indent,
// and Space variables.  When a single goroutine calls Parse and then
// immediately stringifies the result, no race occurs.  Concurrent parses
// with different formatting settings may race on these variables; see
// LSLParse.Newline/Indent/Space for details.
type LSLParse struct {
	// Definitions for built-in functions, events, and constants.
	// Set by New(); required.
	Definitions *definitions.Definitions

	// Per-parse configuration.  Mutate freely between Parse calls;
	// do not mutate during a Parse call.
	Pragmas     []string
	Defines     []Define
	ImportPaths []string

	// Output formatting.  These values are also written to the package-level
	// Newline, Indent, and Space variables at the start of each Parse call
	// so that AST String() methods (called after Parse returns) can read
	// them.  Two concurrent Parse calls with different formatting settings
	// may race on those package-level vars; use identical settings or
	// serialize such calls.
	Indent  string // default "    "
	Newline string // default "\n"
	Space   string // default " "

	// Diagnostic output.
	Verbose   bool // print additional progress information
	ShowDebug bool // print internal debug() trace output

	// Obfuscate is set by Parse to true if the parsed script contained
	// "#pragma obfuscate".  Callers may also set it before Parse to
	// request obfuscated output; in that case set Newline/Space/Indent
	// to "" as well.
	Obfuscate bool
}

// New returns an LSLParse configured with the given Definitions and
// sensible formatting defaults.
func New(defs *definitions.Definitions) *LSLParse {
	return &LSLParse{
		Definitions: defs,
		ImportPaths: []string{"."},
		Indent:      "    ",
		Newline:     "\n",
		Space:       " ",
	}
}

// Parse parses input as LSL source.  See LSLParse for concurrency rules.
// On return, p.Obfuscate reflects whether the parsed script contained
// "#pragma obfuscate".
func (p *LSLParse) Parse(output io.Writer, path string, input []byte) Result {
	// Write formatting settings to package-level vars so that AST
	// String() methods (called after Parse returns) can read them.
	// formatMu serializes concurrent writes from different goroutines.
	// See the concurrency note in the LSLParse doc comment.
	formatMu.Lock()
	Newline = p.Newline
	Indent = p.Indent
	Space = p.Space
	formatMu.Unlock()

	// newLexer loads defs from cache when nil, preserving the old behaviour
	// for callers that pass nil Definitions (e.g. internal EncodeData).
	lex := newLexer(output, path, input, p.Definitions)
	lex.applyConfig(p)

	for _, d := range p.Defines {
		if d.Name == "TRACE_FILE" && lex.trace == nil {
			fp, err := os.Create(d.Value)
			if err == nil {
				lex.trace = fp
				defer fp.Close()
			} else {
				fmt.Fprintf(lex.output, "// failed to open trace file: %v\n", err)
			}
		}
		lex.defines[d.Name] = []byte(d.Value)
	}
	for _, pragma := range p.Pragmas {
		lex.pragma(pragma)
	}
	code := lex.parse()
	if code == 0 {
		lex.optimize()
	}
	r := lex.results(code)
	// Surface post-parse obfuscate state back to the caller.
	p.Obfuscate = lex.obfuscate
	r.Obfuscate = lex.obfuscate
	return r
}

// applyConfig copies LSLParse fields into the yyLex.  This is the single
// place where LSLParse crosses into yyLex; once Parse is running, all
// reads come from yyLex fields.
func (x *yyLex) applyConfig(p *LSLParse) {
	x.verbose = p.Verbose
	x.showDebug = p.ShowDebug
	x.importPaths = p.ImportPaths
	x.indent = p.Indent
	x.newline = p.Newline
	x.space = p.Space
	x.obfuscate = p.Obfuscate
}
