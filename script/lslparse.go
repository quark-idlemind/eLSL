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

	// Re-parse the generated code as a safety net against miscompiles that
	// emit syntactically or semantically invalid LSL (e.g. a `++expr` where
	// expr is not an lvalue).  Any failure is reported like an ordinary error.
	p.verify(&r, path, lex)
	return r
}

// verify re-parses the code elslc just produced, using the "standard" and
// "no-optimize" pragmas, to guarantee the output is legal LSL.  The generated
// code is standard LSL by construction, so a re-parse failure means elslc
// miscompiled the input; such failures are surfaced as fatal errors on r so
// callers report them exactly like any other error.
//
// Verification is skipped when the primary parse already failed (there is no
// trustworthy output to check).  The re-parse drives the lexer directly rather
// than calling Parse again, so it neither recurses into verify nor writes to
// the caller's output stream.
func (p *LSLParse) verify(r *Result, path string, from *yyLex) {
	if r.Fatal || r.Script == nil {
		return
	}
	errs := p.reparse(path, []byte(r.Script.String()), from)
	if len(errs) == 0 {
		return
	}

	// The re-parse failed: elslc emitted invalid code.  The errors above
	// locate the fault in the *generated* text.  Re-emit the script with a
	// per-node #path/#line tag and re-parse that so the fault is attributed to
	// the original source line that produced it; prefer those errors when the
	// attribution re-parse reproduced the failure.
	if located := p.locate(path, r.Script, from); len(located) > 0 {
		errs = located
	}

	// Report each sub-error, tagged so it is obviously an elslc defect
	// rather than a fault in the user's source.
	r.Fatal = true
	for _, e := range errs {
		e.Message = "internal error: generated code failed to re-parse: " + e.Message
		r.Errors = append(r.Errors, e)
	}
}

// locate re-emits s with a per-node #path/#line directive (lineDebug mode) and
// re-parses the annotated code.  The directives are honored -- so the parse
// runs WITHOUT the "standard" pragma, which forbids # directives -- and any
// error therefore carries the ORIGINAL source location of the offending node
// rather than a position in the generated text.
//
// It is only called after reparse has already proven the output invalid, so it
// never runs on the success path.  If the attribution parse does not reproduce
// the failure (e.g. it was a standard-only violation the enhanced grammar
// accepts) it returns no errors and the caller keeps the generated-text ones.
//
// It runs the same front end reparse does, for the same reason: a failure
// reported by a PASS rather than by a grammar action would otherwise never be
// reproduced here, and every such error would keep a position in the generated
// text.  Being on the failure path only, it costs nothing on a good compile.
func (p *LSLParse) locate(path string, s *Script, from *yyLex) []Error {
	// FormatAttributed renders s in lineDebug mode (each node tagged with its
	// origin) under formatMu, restoring the layout globals afterward.
	annotated := FormatAttributed(s)

	lex := newLexer(io.Discard, path, []byte(annotated), p.Definitions)
	lex.applyConfig(p)
	lex.pragma("no-optimize")
	lex.adoptEvents(from)

	// A panic here costs only the attribution: locate returns nil and the
	// caller reports the generated-text errors it already has.
	defer func() { _ = recover() }()

	if lex.parse() != 0 || lex.fatal {
		return lex.errors
	}
	lex.optimize()
	return lex.errors
}

// VerifyOutput re-parses src -- text that elslc already emitted -- as
// standard LSL and returns any errors.  A non-empty result means the emitted
// text is not legal LSL, i.e. an elslc defect.
//
// Parse's own verify() covers the normal pipeline, but a transform a caller
// applies to r.Script *after* Parse returns is outside that net.  This lets
// such a caller extend the same re-parse guarantee across its transform.
//
// The caller has no access to the lexer that produced src, so the re-check sees
// only the built-in event namespace: a script that declared an event with
// $event must not be checked this way (see reparse's `from` parameter).
func (p *LSLParse) VerifyOutput(path string, src []byte) []Error {
	return p.reparse(path, src, nil)
}

// reparse parses src as standard LSL, runs the front end over it, and returns
// any errors.  It drives the lexer directly (not the public Parse) so it never
// recurses into verify and never writes to the caller's output stream.
//
// The grammar parse alone is NOT enough, and believing it was is what let a
// script that calls an undefined function ship at exit 0.  A diagnostic reaches
// this guard only if the pass that reports it runs here, and the two miscompiles
// found on the same day divided exactly on that line: a redeclaration is
// reported from a GRAMMAR ACTION and was caught, an undefined call is reported by
// CheckUndefined -- a pass -- and was missed.  So after a clean parse we run
// lex.optimize(), which is Translate plus the semantic checks Translate runs
// under "no-optimize": CheckUndefined, CheckReturnTypes, CheckReturns,
// CheckStates, CheckStateAfterCall and the rest.  That is precisely the work
// `elslc --std --noopt` does on the emitted text, which is how these
// miscompiles were confirmed by hand.
//
// Three things make this safe rather than merely fuller:
//
//   - No recursion.  optimize() calls Translate() and, only when "no-optimize"
//     is absent, Optimize().  The pragma is set here, so the OPTIMIZER never
//     runs on optimizer output; the guard checks the emitted program with the
//     front end, it does not re-run the machinery under test.  Nothing on this
//     path calls Parse or verify.
//
//   - No double reporting.  Every diagnostic path sets lex.fatal (yySymType.Errorf,
//     yyLex.Errorf, yyLex.Error all do), and verify runs only when !r.Fatal --
//     so the user's compile emitted no error at all before we get here, and any
//     error from this lexer is necessarily new.  Warnings and comments are
//     discarded: they belong to the user's source, were already reported from it,
//     and the throwaway lexer's copies are not returned.
//
//   - No crash.  Translate recovers its own bail, but a pass that panics on
//     generated code would otherwise take the process down while reporting
//     nothing -- and a compiler panic prints two header lines by default, so
//     the user would not even learn it happened in the re-check.  Convert it to
//     the same internal-error report as any other re-parse failure.  Nothing is
//     swallowed: the panic value is in the message and the compile still exits
//     1.  The recover body is uncovered by design; reaching it means breaking a
//     pass on purpose.
//
// from is the lexer that produced src, or nil.  It supplies the one piece of
// context the generated text cannot carry -- see adoptEvents.
func (p *LSLParse) reparse(path string, src []byte, from *yyLex) (errs []Error) {
	lex := newLexer(io.Discard, path, src, p.Definitions)
	lex.applyConfig(p)
	lex.pragma("standard")
	lex.pragma("no-optimize")
	lex.adoptEvents(from)

	defer func() {
		if r := recover(); r != nil {
			lex.Errorf(E7042, "panic while re-checking generated code: %v", r)
			errs = lex.errors
		}
	}()

	if lex.parse() != 0 || lex.fatal {
		return lex.errors
	}
	// Semantic pass over the generated tree.  See the comment above for why
	// this is not a second optimization.
	lex.optimize()
	return lex.errors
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
}
