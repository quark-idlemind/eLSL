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
// The formatting settings below are copied INTO the parse at its start and
// travel with the resulting tree, so Result.Script.String() prints with the
// settings that Parse was given even if a peer goroutine is parsing something
// else with different ones.  (They used to be copied to package variables,
// which is why the rule was once "use identical settings or serialize"; see
// emitLayout for what replaced them.)
type LSLParse struct {
	// Definitions for built-in functions, events, and constants.
	// Set by New(); required.
	Definitions *definitions.Definitions

	// Per-parse configuration.  Mutate freely between Parse calls;
	// do not mutate during a Parse call.
	Pragmas     []string
	Defines     []Define
	ImportPaths []string

	// Output formatting.  applyConfig copies these into the lexer's
	// emitLayout at the start of each Parse call, and every AST String()
	// reads them back from the tree it is printing (layoutOf), so two
	// concurrent parses with different settings do not interfere.
	Indent  string // default "    "
	Newline string // default "\n"
	Space   string // default " "

	// Diagnostic output.
	Verbose   bool // print additional progress information
	ShowDebug bool // print internal debug() trace output

	// loopLimit lowers optimizeLoopLimit for this parse.  0, the zero value
	// every caller outside this package gets, means the shipped constant.
	//
	// It exists so the give-up arm of the fixpoint loops can be driven from a
	// test without a script that genuinely fails to converge.  Two such scripts
	// have been written and both were then FIXED (C64, C79), each time leaving
	// the arm uncovered until someone noticed; the arm is a permanent piece of
	// the compiler and its coverage should not depend on a defect surviving.
	// Unexported, so it is a seam for package script's own tests and not a
	// knob the CLI or any other consumer can reach: a user who lowers this gets
	// a refused compile and nothing else.  Per-parse rather than a package
	// variable so it obeys the same concurrency rule as every other field here.
	loopLimit int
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
	// A lex-time finding that cannot be reported until the whole file has been
	// read; see flushControlBytes.  Ahead of optimize() so the warnings come
	// out in source-then-analysis order, and unconditional because an invisible
	// byte is worth naming even in a file that failed to parse for some other
	// reason.
	lex.flushControlBytes()
	if code == 0 {
		lex.optimize()
	}
	r := lex.results(code)

	// Re-parse the generated code as a safety net against miscompiles that
	// emit syntactically or semantically invalid LSL (e.g. a `++expr` where
	// expr is not an lvalue).  Any failure is reported like an ordinary error.
	//
	// Opt-in: the guard is a self-check on the compiler, and a false positive
	// in it refuses a script that is perfectly good.  See verifyOutputEnabled.
	if lex.verifyOutputEnabled() {
		p.verify(&r, path, lex)
	}
	return r
}

// verify re-parses the code elslc just produced, using the "standard" and
// "no-optimize" pragmas, to guarantee the output is legal LSL.  The generated
// code is standard LSL by construction, so a re-parse failure means elslc
// miscompiled the input; such failures are surfaced as fatal errors on r so
// callers report them exactly like any other error.  Under #pragma pretty-print
// the output is eLSL rather than standard LSL and the re-parse adopts the
// input's own language instead -- see adoptLanguage.
//
// Verification is skipped when the primary parse already failed (there is no
// trustworthy output to check).  The re-parse drives the lexer directly rather
// than calling Parse again, so it neither recurses into verify nor writes to
// the caller's output stream.
//
// This is the SECOND of the two guard sites, and usually there is nothing left
// for it to do: Script.verifyGenerated has already checked the program as it
// stood before ShrinkNames, and only ShrinkNames and ShieldStateChanges can
// CHANGE THE TEXT after that point.  Seven calls follow verifyGenerated in
// Optimize; the other five -- CheckStates, CheckDeprecated,
// CheckStateAfterCall, reparent and the final checkTree -- do not transform.
// When neither of the two changed the emitted text -- the normal case, since
// ShrinkNames is itself opt-in -- re-running the front end over the same
// bytes would buy nothing, so it is skipped.  It is NOT skipped when the text
// did change, because renaming is a transform like any other and has had a
// collision bug before; the check that covers it is this one.
//
// Pretty-print is the exception, and there this site does the whole job: the
// pre-rename guard runs from Optimize, which --pp never reaches, so `verified`
// is always "" and the skip below cannot fire.  The two early returns are
// disjoint -- that one is T21's, this is the only guard --pp has.
func (p *LSLParse) verify(r *Result, path string, from *yyLex) {
	if r.Fatal || r.Script == nil {
		return
	}
	src := r.Script.String()
	if from != nil && from.verified != "" && from.verified == src {
		return
	}
	errs := p.reparse(path, []byte(src), from)
	if len(errs) == 0 {
		return
	}

	// The re-parse failed: elslc emitted invalid code.  The errors above
	// locate the fault in the *generated* text.  Re-emit the script with a
	// per-node #path/#line tag and re-parse that so the fault is attributed to
	// the original source line that produced it; prefer those errors when the
	// attribution re-parse reproduced the failure.  notes carries the report of
	// an attribution that failed on its own directives -- see attribute.
	located, notes := p.locate(path, r.Script, from)
	if len(located) > 0 {
		errs = located
	}

	// Report each sub-error, tagged so it is obviously an elslc defect
	// rather than a fault in the user's source.
	r.Fatal = true
	for _, e := range errs {
		e.Message = "internal error: generated code failed to re-parse: " + e.Message
		r.Errors = append(r.Errors, e)
	}
	// Last, and never instead of the above: the user's diagnostic comes first.
	r.Errors = append(r.Errors, notes...)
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
//
// The second result is the attribution-failure report; see attribute.  It is
// never a substitute for the first -- when it is non-empty the first is empty,
// and the caller keeps the un-attributed errors it already had.
func (p *LSLParse) locate(path string, s *Script, from *yyLex) (located, notes []Error) {
	// FormatAttributed renders s in lineDebug mode (each node tagged with its
	// origin) under formatMu, restoring the layout globals afterward.
	lex := newLexer(io.Discard, path, []byte(FormatAttributed(s)), p.Definitions)
	lex.applyConfig(p)
	return attribute(lex, from)
}

// locate is the yyLex-driven form of LSLParse.locate, for the pre-rename guard
// (Script.verifyGenerated), which runs inside Optimize and has no LSLParse to
// hand.  It attributes against the tree AS IT STANDS, which is the whole point
// of checking there: once ShrinkNames has run, the collision the pre-rename
// check just found no longer exists in the final tree and could not be located
// in it at all.
func (x *yyLex) locate(path string, s *Script) (located, notes []Error) {
	lex := newLexer(io.Discard, path, []byte(FormatAttributed(s)), x.definitions)
	lex.applyLexConfig(x)
	return attribute(lex, x)
}

// attribute runs the annotated re-parse for either locate.  The directives are
// honored -- so no "standard" pragma here, which would forbid them.
//
// It returns the attributed errors, or -- when the attribution itself failed --
// no errors and a note saying so.  The two are never both non-empty: an
// attribution that cannot read its own directives has nothing trustworthy to
// say, and the caller falls back to the un-attributed errors it already holds.
//
// # Why a directive complaint discards the whole attribution (T22)
//
// The only # directives in this text are the `#path`/`#line` pairs lineTag
// wrote, so a complaint about one is the compiler complaining about itself
// (selfInflicted).  Left alone it does not merely rank above the user's
// diagnostic, it ERASES it: the complaint sets lex.fatal, optimize() returns at
// once on a fatal lexer, and a diagnostic reported by a PASS -- E1037 for an
// undefined call, say -- is then never produced at all.  verify() prefers any
// non-empty attribution result, so what reached the user was a complaint about
// a directive elslc wrote, positioned in generated text, in a file they never
// created.  That is what [[T22]] is.
//
// Discarding is the whole result rather than just the self-inflicted entries
// because a rejected directive DESYNCHRONISES the mapping it exists to
// maintain: `#path "~"` is applied, the `#line` that should follow it is not,
// and every position reported after that point names some other node's file at
// some other node's line.  The messages are unaffected -- the fallback re-parse
// runs the same front end over the same program and produces the same ones --
// so the only thing lost is a position that was already wrong, and the only
// thing gained is that it is honestly wrong.
func attribute(lex *yyLex, from *yyLex) (located, notes []Error) {
	lex.pragma("no-optimize")
	lex.adoptEvents(from)

	// A panic here costs only the attribution: locate returns nil and the
	// caller reports the generated-text errors it already has.
	defer func() { _ = recover() }()

	if lex.parse() == 0 && !lex.fatal {
		lex.optimize()
	}
	for _, e := range lex.errors {
		if !selfInflicted(e) {
			continue
		}
		// Reported after the real diagnostic, never in place of it, so the
		// compiler's own defect is not hidden either -- and so the position
		// the user is about to read is not mistaken for a source line.
		return nil, []Error{note(E7043, lex.basePath,
			"internal error: source attribution failed, so the position "+
				"reported above is in the generated code and not in your "+
				"source: %s", e.Message)}
	}
	return lex.errors, nil
}

// selfInflicted reports whether e is the lexer complaining about a directive
// the attribution pass itself wrote.
//
// FormatAttributed puts exactly two directives in the text -- `#path` and
// `#line`, and lineTag is their only writer -- and nothing else in emitted code
// can start a line with `#`: a directive in the USER's source is consumed by
// the lexer that read it and never becomes part of the tree, and the emitter
// writes none of its own.  So the complaints those two arms of cpp() raise can
// only ever be about text this compiler generated.
//
// The set is these two and no more.  Every other diagnostic the attribution
// re-parse can produce is a statement about the program, which is precisely
// what locate() was called to report; discarding one of those would re-create
// T22 pointing the other way, with the compiler eating a real error instead of
// a real position.  E6021 (unknown directive) is excluded on that rule even
// though no user text can reach it either -- lineTag cannot emit a directive it
// does not name.
//
// E6003 cannot fire today: its guard in cpp() is disabled with `&& false`, so
// an unquoted or empty #path is accepted silently.  It is in the set anyway,
// because it is the `#path` arm's complaint and lineTag writes `#path` on every
// tagged node; re-enabling that guard must not bring T22 back with it.
func selfInflicted(e Error) bool {
	return e.Code == E6003 || e.Code == E6004
}

// note returns a positionless diagnostic attributed to file.
//
// It exists because the lexer's own Errorf cannot be used for this one: Errorf
// stamps the CURRENT lexer position, and the note's whole subject is that that
// position is not to be trusted -- reporting it would repeat the `~:150:0` the
// note is warning about.  The file is the one the user compiled.
func note(code int, file, format string, v ...any) Error {
	diagSeen(code, 2)
	return Error{File: file, Code: code, Message: fmt.Sprintf(format, v...)}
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
// $event must not be checked this way (see reparse's `from` parameter).  It
// also cannot know whether the compile was a #pragma pretty-print one, so a --pp
// output judged here is judged as standard LSL and its eLSL reported back as a
// generated-code error.
//
// Prefer Script.VerifyOutput, which has both those things and needs neither
// from its caller.  This form stays because its signature is public API.
func (p *LSLParse) VerifyOutput(path string, src []byte) []Error {
	return p.reparse(path, src, nil)
}

// VerifyOutput re-parses src -- text emitted from THIS script -- and returns any
// errors, exactly as LSLParse.VerifyOutput does but with the compile's own lexer
// behind it.  That is the whole difference, and it fixes two false positives the
// LSLParse form cannot avoid (T19):
//
//   - $event.  A declared event extends the event namespace for one compile and
//     is not emitted, so a re-check that does not adopt it reports the emitted
//     handler as an unknown event (E1039) on a script that is fine.  See
//     adoptEvents; lslparse_verify_test.go pins that exact failure as the
//     negative control for the internal guard.
//
//   - #pragma pretty-print.  --pp output is the INPUT reformatted, so it is eLSL
//     and not standard LSL; recheck asks the originating lexer which of the two
//     to judge it as.  See adoptLanguage.
//
// The caller already holds a *Script -- it is the thing whose emitted text is
// being checked -- so this is no harder to call, and it is the same re-parse the
// internal pre-rename guard makes (verifyGenerated).
func (s *Script) VerifyOutput(path string, src []byte) []Error {
	return s.lexer.reparse(path, src)
}

// reparse parses src as standard LSL, runs the front end over it, and returns
// any errors.  It drives the lexer directly (not the public Parse) so it never
// recurses into verify and never writes to the caller's output stream.
//
// "As standard LSL" holds for every compile that translates.  The one that does
// not is #pragma pretty-print, whose output is still eLSL; there the re-parse
// adopts the originating lexer's language instead -- see adoptLanguage.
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
func (p *LSLParse) reparse(path string, src []byte, from *yyLex) []Error {
	lex := newLexer(io.Discard, path, src, p.Definitions)
	lex.applyConfig(p)
	return recheck(lex, from)
}

// reparse is the yyLex-driven form, for the pre-rename guard
// (Script.verifyGenerated): it runs inside Optimize, where the LSLParse that
// configured this compile is out of reach but the lexer holds every setting it
// copied in.  `from` is that lexer, so the event namespace comes across too.
func (x *yyLex) reparse(path string, src []byte) []Error {
	lex := newLexer(io.Discard, path, src, x.definitions)
	lex.applyLexConfig(x)
	return recheck(lex, x)
}

// recheck is the body shared by both reparse entry points; see the comment on
// LSLParse.reparse for why it runs the front end and not just the parse.
func recheck(lex *yyLex, from *yyLex) (errs []Error) {
	if from != nil && from.pragmas["pretty-print"] {
		lex.adoptLanguage(from)
	} else {
		lex.pragma("standard")
		lex.adoptEvents(from)
	}
	lex.pragma("no-optimize")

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
	x.loopLimit = p.loopLimit
	// The one write of x.layout that a compile makes; see emitLayout for why
	// nothing after this point may make another.
	x.layout = emitLayout{indent: p.Indent, newline: p.Newline, space: p.Space}
}

// adoptLanguage configures lex to re-check text that `from` produced under
// #pragma pretty-print, where "is this legal LSL" is the wrong question.
//
// Every other compile lowers eLSL away, so its output is standard LSL by
// construction and recheck forces the "standard" pragma.  --pp does not
// translate: its output is the INPUT, reformatted, and the contract it asserts
// is that the output is the same LANGUAGE as the input.  Judging that against
// "standard" reports the user's own $len or $struct back as a generated-code
// error -- the compiler blaming itself for a feature the user asked for.  So the
// honest re-parse is the one the originating lexer would have done:
//
//   - "standard" only if the input was compiled under it (--std --pp), where the
//     output being standard LSL IS the contract.
//   - the originating identifier table, which is what "#pragma enhanced" and
//     "#pragma $keyword" mutate.  Those pragmas are not emitted -- they cannot
//     be, they are directives, not code -- so a fresh lexer would lex a bare
//     `len(...)` as a call to an undefined function.
//
// The identifier table is BELT AND BRACES today and is kept because it is what
// "the same language" means, not because anything depends on it: the emitter
// always prints the canonical `$` spelling, so `#pragma enhanced` plus `len(L)`
// comes back out as `$len(L)` and re-parses either way.  It stops being
// belt-and-braces the moment --pp is made faithful about that, which it is not
// yet and arguably should be.
//
// Events are deliberately NOT adopted here, which is the one place this differs
// from a translating compile.  adoptEvents exists because a `$event` declaration
// legitimately cannot appear in lowered output; under --pp it legitimately MUST,
// since the output is meant to be the input.  Adopting the declaration across
// would hide the fact that the emitter dropped it -- see unprintable's *EventDecl
// arm, which does not catch it either.
func (x *yyLex) adoptLanguage(from *yyLex) {
	if from.pragmas["standard"] {
		x.pragma("standard")
	}
	x.identifiers = make(map[string]int, len(from.identifiers))
	for k, v := range from.identifiers {
		x.identifiers[k] = v
	}
}

// applyLexConfig is applyConfig for a re-check driven from inside the compiler:
// it copies the same per-parse configuration from the lexer that already has
// it.  Kept beside applyConfig so the two lists stay in step -- a field added
// to one belongs in the other.
func (x *yyLex) applyLexConfig(from *yyLex) {
	x.verbose = from.verbose
	x.showDebug = from.showDebug
	x.importPaths = from.importPaths
	// The whole layout, so a re-check prints its own tree the way the compile
	// that produced the text printed it.  The lineDebug flag inside it is
	// always false here: FormatAttributed restores it before its result is
	// handed to newLexer, so an attribution re-parse is configured from a
	// lexer that is no longer in line-debug mode -- which is what it wants,
	// since it is READING directives, not writing them.
	x.layout = from.layout
}

// verifyGenerated is the emitted-code guard, run from Optimize immediately
// BEFORE ShrinkNames -- see LSLParse.verify for the second, usually skipped,
// site at the end of the compile.
//
// Checking here rather than only at the end is what makes the guard able to see
// a scope collision.  ShrinkNames renames every user identifier apart, so a
// pass that widens a declaration's scope into a name that is already taken
// emits, after renaming, two DIFFERENT names and a re-parse that passes: right
// output, wrong reason, and the defect ships to anyone using that pragma.  That
// is exactly how M1 would have escaped in a script compiled with
// `#pragma shrink-names`.  The program as it stands here still carries the
// user's names, so the collision is still visible.
//
// The check is skipped -- and this is the normal case -- unless the
// verify-output pragma asks for it; see verifyOutputEnabled.
//
// On failure this reports and bails rather than returning: the remaining passes
// would be transforming a program already known to be broken, and the errors
// recorded here make the compile fatal, which is also what suppresses the
// end-of-compile check (verify runs only on a non-fatal Result).  So one defect
// is reported once, from the earliest point that can see it.
func (s *Script) verifyGenerated() {
	x := s.lexer
	if !x.verifyOutputEnabled() {
		return
	}
	src := s.String()

	// Remember what was checked: if ShrinkNames and ShieldStateChanges leave
	// the emitted text identical, verify has nothing left to do.
	x.verified = src

	errs := x.reparse(x.basePath, []byte(src))
	if len(errs) == 0 {
		return
	}
	located, notes := x.locate(x.basePath, s)
	if len(located) > 0 {
		errs = located
	}
	for _, e := range errs {
		e.Message = "internal error: generated code failed to re-parse: " + e.Message
		x.errors = append(x.errors, e)
	}
	// Last, and never instead of the above; see attribute.
	x.errors = append(x.errors, notes...)
	x.fatal = true
	panic(bail) // recovered by Optimize, like any other fatal diagnostic
}
