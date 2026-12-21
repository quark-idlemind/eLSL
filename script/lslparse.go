package script

import (
	"fmt"
	"io"
	"os"
	"regexp"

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

	// Files is where the files the source names (#include, #import) are
	// read from.  nil, the default, is the local file system.  A compile
	// server sets it to read them from its client instead, whose working
	// directory a relative name is relative to.
	Files Files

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

	// RequireStates says the input is a whole SCRIPT and not a fragment, so a
	// source that declares no state at all is an error (E3038): SL rejects such
	// a script, and it renders as the empty string, so a caller that emits the
	// result ships an empty file.
	//
	// Off by default, and it has to be, because this package is asked to parse
	// fragments constantly -- headers, include files, and 386 of its own suite's
	// INPUT blocks declare no state.  Nothing in the source distinguishes the
	// two, so only the caller knows which it handed over: set this when the
	// parse result is about to be emitted AS a script.  cmd/elslc sets it for
	// every mode that emits one, and leaves it clear for the query modes
	// (--cxref, --decode) and for --pp, which reformats its input rather than
	// compiling it.
	//
	// Until this existed the claim could only be made by cmd/elslc's driver,
	// where no library consumer could hear it: script.Parse handed back a clean
	// Result for a file that is not a whole script (T31, T33).
	RequireStates bool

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

// Files is a file system a parse reads its included files from; see
// LSLParse.Files.  A failed ReadFile only means the file is not there: the
// search moves on to the next directory, as it does for a missing local file.
type Files interface {
	// ReadFile returns the contents of the named file.
	ReadFile(path string) ([]byte, error)
	// Abs returns path made absolute, as filepath.Abs does for the local
	// file system.  It names the included files in Result.Includes.
	Abs(path string) (string, error)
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
// the output is neither -- it is eLSL, and it is not the optimizer's -- so the
// re-parse adopts the input's own language and drops both pragmas; see
// adoptLanguage and ppOutput.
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
	// attribution re-parse reproduced the failure, which is what passing errs in
	// asks it to check.  notes carries the report of an attribution that did not
	// -- see attribute.
	located, notes := p.locate(path, r.Script, from, errs)
	if len(located) > 0 {
		errs = located
	}

	// Report each sub-error under the wording that says whose fault it may be;
	// see reparseFailurePrefix.
	prefix := reparseFailurePrefix(from)
	r.Fatal = true
	for _, e := range errs {
		e.Message = prefix + e.Message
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
// never runs on the success path.  failed is that proof -- the errors the plain
// re-parse produced -- and the attribution is kept only if it REPRODUCES them
// (see attribute).  If it does not (e.g. the fault was a standard-only violation
// the enhanced grammar accepts, so the annotated parse sees nothing wrong) it
// returns no errors and the caller keeps the generated-text ones.
//
// It runs the same front end reparse does, for the same reason: a failure
// reported by a PASS rather than by a grammar action would otherwise never be
// reproduced here, and every such error would keep a position in the generated
// text.  Being on the failure path only, it costs nothing on a good compile.
//
// The second result is the attribution-failure report; see attribute.  It is
// never a substitute for the first -- when it is non-empty the first is empty,
// and the caller keeps the un-attributed errors it already had.
func (p *LSLParse) locate(path string, s *Script, from *yyLex, failed []Error) (located, notes []Error) {
	// FormatAttributed renders s in lineDebug mode (each node tagged with its
	// origin) under formatMu, restoring the layout globals afterward.
	lex := newLexer(io.Discard, path, []byte(FormatAttributed(s)), p.Definitions)
	lex.applyConfig(p)
	return attribute(lex, from, failed)
}

// locate is the yyLex-driven form of LSLParse.locate, for the pre-rename guard
// (Script.verifyGenerated), which runs inside Optimize and has no LSLParse to
// hand.  It attributes against the tree AS IT STANDS, which is the whole point
// of checking there: once ShrinkNames has run, the collision the pre-rename
// check just found no longer exists in the final tree and could not be located
// in it at all.
func (x *yyLex) locate(path string, s *Script, failed []Error) (located, notes []Error) {
	lex := newLexer(io.Discard, path, []byte(FormatAttributed(s)), x.definitions)
	lex.applyLexConfig(x)
	return attribute(lex, x, failed)
}

// attribute runs the annotated re-parse for either locate.  The directives are
// honored -- so no "standard" pragma here, which would forbid them.
//
// failed is what the plain re-parse of the same program reported, and the
// attribution is kept only if it REPRODUCES that -- see unusable.  It returns
// the attributed errors, or -- when the attribution is not usable -- no errors
// and a note saying so.  The two are never both non-empty: an attribution that
// did not find the failure it was called to position has nothing trustworthy to
// say, and the caller falls back to the un-attributed errors it already holds.
//
// # Why a directive complaint discards the whole attribution (T22)
//
// The only # directives in this text are the `#path`/`#line` pairs lineTag
// wrote, so a complaint about one is the compiler complaining about itself
// (selfInflicted).  Left alone it does not merely rank above the user's
// diagnostic, it ERASES it: the complaint sets lex.fatal, optimize() returns at
// once on a fatal lexer, and a diagnostic reported by a PASS -- E1037 for an
// undefined call, say -- is then never produced at all.  verify() preferred any
// non-empty attribution result -- it does not any more, which is T35 -- so what
// reached the user was a complaint about a directive elslc wrote, positioned in
// generated text, in a file they never created.  That is what [[T22]] is.
//
// Discarding is the whole result rather than just the self-inflicted entries
// because a rejected directive DESYNCHRONISES the mapping it exists to
// maintain: `#path "~"` is applied, the `#line` that should follow it is not,
// and every position reported after that point names some other node's file at
// some other node's line.  The messages are unaffected -- the fallback re-parse
// runs the same front end over the same program and produces the same ones --
// so the only thing lost is a position that was already wrong, and the only
// thing gained is that it is honestly wrong.
func attribute(lex *yyLex, from *yyLex, failed []Error) (located, notes []Error) {
	// The same mode the plain re-parse used, for the same reasons (ppOutput) and
	// for one more that is this function's alone: an attribution is kept only if
	// it REPRODUCES that re-parse's diagnostics, so a mode it did not use is a
	// mode in which it cannot reproduce anything.  Checked here rather than
	// inherited because the two runs are configured independently.
	if ppOutput(from) {
		// Copy the identifier table without "standard" (which forbids the
		// #path/#line directives FormatAttributed inserts) and do NOT adopt
		// events, matching recheck so that --pp attribution reproduces the
		// same diagnostics as the plain re-parse.
		lex.identifiers = make(map[string]int, len(from.identifiers))
		for k, v := range from.identifiers {
			lex.identifiers[k] = v
		}
	} else {
		lex.pragma("no-optimize")
		lex.adoptEvents(from)
	}

	// A panic costs only the attribution: the caller reports the generated-text
	// errors it already has.  It is one more way the attribution can turn out
	// unusable, so it is reported the same way and not silently -- the position
	// the user is about to read is a generated-text line either way, and the
	// note is the only thing that says so.
	why := func() (why string) {
		defer func() {
			if r := recover(); r != nil {
				why = fmt.Sprintf("the attribution re-parse panicked: %v", r)
			}
		}()
		if lex.parse() == 0 && !lex.fatal {
			lex.optimize()
		}
		return unusable(failed, lex.errors)
	}()

	if why != "" {
		// Reported after the real diagnostic, never in place of it, so the
		// compiler's own defect is not hidden either -- and so the position
		// the user is about to read is not mistaken for a source line.
		return nil, []Error{note(E7043, lex.basePath,
			"internal error: source attribution failed, so the position "+
				"reported above is in the generated code and not in your "+
				"source: %s", why)}
	}
	return lex.errors, nil
}

// unusable reports why the attributed errors `got` may not be shown in place of
// `failed`, the errors the plain re-parse of the same program produced, or ""
// when they may.  The string is the body of the E7043 note.
//
// # The rule: keep the attribution only when it REPRODUCES the failure (T35)
//
// locate() exists to supply a POSITION for a failure the plain re-parse has
// already found and named.  It is not a second opinion on the program: the
// annotated text it parses is not the text elslc emitted, it is that text with
// `#path`/`#line` directives interleaved, so any error it raises that the plain
// re-parse did not raise is a statement about the ANNOTATION and not about the
// program.  Such an error must never be shown, and showing it is [[T35]]: a
// `#line` directive landing inside a newline-delimited `$enum` member list ends
// the list, and the user was handed `syntax error: unexpected '=', expecting ')'`
// at a correct line of a correct construct, in place of the undefined call that
// actually failed.
//
// So the test is on the DIAGNOSTICS, not on their count -- the count was all the
// caller checked, and one error is all it takes.  Two lists reproduce each other
// when they hold the same codes and the same messages in the same order, ignoring
// POSITIONS: see sameDiagnostics for why positions are the one thing that may
// differ, and withoutPositions for the ones that live inside a message.
//
// The alternatives are all worse in the same direction, of accepting an
// attribution that does not describe the failure:
//
//   - COUNT alone is what the caller did, and is T35.
//   - CODES alone lets T35 straight back in for a syntactically invalid emission:
//     every syntax error carries code 0, so the annotation's own syntax error
//     matches the emitter's, and the user reads the wrong one of the two.
//   - A SUBSET relation ("the attribution found at least the plain errors")
//     accepts an extra diagnostic that only the annotation can produce, which is
//     T35 with the real error still present but no longer alone or first.
//   - The other subset ("the plain errors include everything the attribution
//     found") accepts an attribution that lost one of several failures, and the
//     user then fixes what they were shown and meets the rest one at a time.
//
// Strictness is cheap here and looseness is not.  A rejected attribution costs a
// POSITION -- the caller keeps the same messages with a generated-text line, and
// the note says so -- while a wrongly accepted one costs the MESSAGE, which is
// the thing being read.
func unusable(failed, got []Error) string {
	// Belt and braces, and NOT subsumed by the reproduction test below even
	// though today it always fails that test too (E6003/E6004 set lex.fatal, so
	// the front end never runs and `got` holds the complaint alone).  The two
	// check different things: reproduction asks whether the attribution found
	// the same FAILURE, this asks whether its POSITIONS can be trusted at all,
	// and a rejected directive desynchronises those for every node after it --
	// so an attribution that reproduced the failure exactly could still be
	// pointing at the wrong lines.  See selfInflicted.
	for _, e := range got {
		if selfInflicted(e) {
			return e.Message
		}
	}
	switch {
	case sameDiagnostics(failed, got):
		return ""
	case len(got) == 0:
		return "the attribution re-parse did not reproduce the failure"
	}
	return "the attribution re-parse reported a different failure: " + got[0].Message
}

// sameDiagnostics reports whether two error lists describe the same faults.
//
// POSITIONS are ignored, and they are the only thing ignored: the two re-parses
// read the same program from two different texts, so a position is exactly what
// they are expected to disagree about -- it is why one of them exists -- while
// every other difference means they did not see the same thing.  Nothing else is
// forgiven, and in particular the ORDER is not: both lists come from the same
// passes over the same program, so a reordering is one more thing that did not
// reproduce, and treating it as one costs a position and never a message.
func sameDiagnostics(a, b []Error) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Code != b[i].Code ||
			withoutPositions(a[i].Message) != withoutPositions(b[i].Message) {
			return false
		}
	}
	return true
}

// messagePosition matches a source position written INTO a diagnostic's text:
// `file.lsl:12` and `line 12`, the two spellings declaredAt and declaredWhere
// produce.  Both end in the line number, which is the part that differs between
// a generated-text position and a source one, so only the number is replaced --
// `foo:12` and `bar:13` stay distinct, and a message that differs by a NAME is
// still a message that differs.
var messagePosition = regexp.MustCompile(`(:|\bline )[0-9]+`)

// withoutPositions returns msg with any source position it quotes reduced to a
// placeholder, so two renderings of the same diagnostic compare equal.
//
// This is not an enumeration of the messages that quote one.  It is the message
// half of the same rule sameDiagnostics applies to the Error struct: compare
// what was said, not where.  A redeclaration says "; previously declared at
// collide.lsl:3" from the generated text and "; previously declared at
// collide.lsl:5" from the annotated one -- one fault, two positions, and it is
// the fault that decides whether the attribution is usable.
func withoutPositions(msg string) string {
	return messagePosition.ReplaceAllString(msg, "${1}N")
}

// reparseFailurePrefix is the wording a failed re-parse of the emitted text is
// reported under, and it says whose fault the failure may be (T24).
//
// A translating compile checks the INPUT before it emits anything, so by the
// time the guard runs, whatever the output does wrong the input did not: the
// failure is elslc's, and "internal error" is the whole truth.
//
// #pragma pretty-print (--pp) does not translate, and therefore does not run the
// semantic checks Translate runs -- "the trade --pp is asking for" -- but it
// FORCES this guard on (T21), and the guard runs those same checks over the
// emitted text.  So under --pp a fault in the user's own script reaches this
// point for the first time, wearing a prefix that blames the compiler and
// invites a bug report for a typo.  Measured on the corpus, the diagnosis is
// right and only the attribution is wrong.  The honest wording names both
// possibilities, because at this point the compiler genuinely cannot tell them
// apart: it never checked the input, so it cannot say whether the output is
// wrong because the input was.
func reparseFailurePrefix(from *yyLex) string {
	if ppOutput(from) {
		return "--pp does not type-check its input, so this is a fault in your " +
			"script or in elslc; the emitted text does not compile: "
	}
	return "internal error: generated code failed to re-parse: "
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
// The set is these two and no more, and [[T35]] is why it must not grow: an
// enumeration of the ways an attribution can hurt itself is never finished, and
// T35 is the entry that was missing from this one -- a plain syntax error, from
// a `#line` landing inside a newline-delimited `$enum`, which sails through any
// list of directive complaints.  What replaced the enumeration is unusable's
// reproduction test, which does not care HOW the attribution went wrong.  This
// stays for the narrower thing the reproduction test cannot see: a directive the
// lexer rejected desynchronises every position after it, so the attribution can
// be wrong about WHERE while being right about WHAT.
//
// E6021 (unknown directive) is excluded even though no user text can reach it
// either -- lineTag cannot emit a directive it does not name, so it is not
// something locate() can cause.  Anything else the attribution re-parse says is
// a statement about the program, which is precisely what locate() was called to
// report, and unusable is what decides whether to believe it.
//
// E6003 fires only for an unquoted #path argument (G3.13); lineTag always
// quotes with %q, so it should not reach here.  It is in the set anyway,
// because it is the `#path` arm's complaint and lineTag writes `#path` on every
// tagged node; a guard that ever did trip on one must not bring T22 back.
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
	if s == nil || s.lexer == nil {
		return New(nil).reparse(path, src, nil)
	}
	return s.lexer.reparse(path, src)
}

// reparse parses src as standard LSL, runs the front end over it, and returns
// any errors.  It drives the lexer directly (not the public Parse) so it never
// recurses into verify and never writes to the caller's output stream.
//
// "As standard LSL" holds for every compile that translates.  The one that does
// not is #pragma pretty-print, whose output is still eLSL; there the re-parse
// adopts the originating lexer's language instead -- see adoptLanguage -- and
// runs the whole pipeline rather than the front end alone, because that text is
// the user's program and not the optimizer's output -- see ppOutput.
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
//     path calls Parse or verify.  The one text that is not optimizer output is
//     --pp's, and it is not checked under the pragma -- see ppOutput.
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

// ppOutput reports whether the text being re-checked came out of a #pragma
// pretty-print compile, i.e. whether it is the user's own program reformatted
// rather than something elslc lowered.  Three parts of the guard turn on that
// one question -- which LANGUAGE to judge the text as (recheck ->
// adoptLanguage), in which OPTIMIZATION MODE to judge it (recheck and
// attribute), and WHOSE FAULT a failure may be (reparseFailurePrefix) -- and all
// three want the same answer, so they ask it once, here.
//
// # Why --pp output is not re-checked under "no-optimize" (C86)
//
// Every other compile hands the guard OPTIMIZER OUTPUT, and there "no-optimize"
// is not a judgement about the program but a rule about the guard: it must not
// re-run the machinery it is checking.  --pp emits no optimizer output at all --
// it returns before Translate -- so that rule has nothing to say about this text,
// and forcing the pragma on it silently re-checks the user's program in a mode
// they never asked for and would never compile in.
//
// That is not a cosmetic difference of mode.  eLSL has constructs whose lowering
// lives in the OPTIMIZER, so a program can be valid and yet not compile under
// --noopt:
//
//	$stencil S(float .t, string .n) { integer .f() { return .t && .n; } }
//	S(A, 300.0, "x");
//
// SL's && is integer-only, so both operands need a coercion; LowerBoolBinops
// supplies the string's and the constant fold supplies the float's, and with the
// optimizer off the fold does not happen and the front end refuses the program
// it produced -- "float && integer: invalid type combination".  $error is the
// same shape more explicitly: it is an assertion the optimizer discharges, so
// RejectErrorsNoOpt refuses it under the pragma outright (E4006).  In both cases
// --pp printed its input faithfully, the guard compiled that text in the wrong
// mode, and the user was told their script does not compile when it does.
//
// Two corpus scripts failed --pp that way (m/Vase_Script.lsl,
// m/Compassette_Scanner.lsl), emitting nothing at all, and both now round-trip
// byte-identically.  The E2005 arm has no corpus witness under the manifest's
// include resolution -- it is reachable there only through a $stencil no corpus
// script includes -- so the test above is its only guard.  Do not read that as
// "rare": it is one `$stencil` argument away in any script that has one.
//
// So --pp's text is checked the way the program it prints will actually be
// compiled: with the optimizer.  That is also the stronger contract -- "the
// output compiles the way the input does" rather than "the output compiles with
// half the pipeline".  It is not free: measured over the 341-script corpus a
// --pp run costs about 8% more than it did, and 27% more on the largest single
// script, which is the optimizer's own time on a program the guard now compiles
// in full.  --pp is the one mode that already accepts a whole extra front end
// for the guard (T21), and it is rare and explicit.
//
// It cannot instead adopt the originating lexer's setting, the way it adopts the
// language: `pretty-print` implies `no-optimize` in pragma(), so every --pp
// compile looks like a --noopt one and the flags are indistinguishable by the
// time the guard runs.
//
// The re-check does still terminate, and for the same reason as before: the
// inner compile's own guard (verifyGenerated) re-checks OPTIMIZER output, whose
// lexer is not a pretty-printing one -- --pp writes back the source's other
// pragmas but never `pretty-print` itself (recordSourcePragma), so no --pp text
// can carry it back in -- and that
// re-check therefore takes the "no-optimize" arm and stops.
func ppOutput(from *yyLex) bool {
	return from != nil && from.pragmas["pretty-print"]
}

// recheck is the body shared by both reparse entry points; see the comment on
// LSLParse.reparse for why it runs the front end and not just the parse.
func recheck(lex *yyLex, from *yyLex) (errs []Error) {
	if ppOutput(from) {
		lex.adoptLanguage(from)
	} else {
		lex.pragma("standard")
		lex.adoptEvents(from)
		lex.pragma("no-optimize")
	}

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
	x.files = p.Files
	x.loopLimit = p.loopLimit
	x.requireStates = p.RequireStates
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
//     "#pragma $keyword" mutate.  A pragma the SOURCE gave is now written back
//     at the top of the --pp text (P3, pp-source.go), but one given by -P is
//     not, and without the table a fresh lexer would lex a bare `len(...)`
//     from such a compile as a call to an undefined function.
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
	// Carried across, like everything else here: a re-check runs over code the
	// compile GENERATED, and if the input was a whole script its output has to
	// be one too.  It cannot fire on the way to this point -- a state-less input
	// with the flag set is already fatal, and neither guard site runs on a fatal
	// compile -- so this arm only ever catches a transformation that lost every
	// state, which is exactly the class the re-check exists for.
	x.requireStates = from.requireStates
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
	located, notes := x.locate(x.basePath, s, errs)
	if len(located) > 0 {
		errs = located
	}
	prefix := reparseFailurePrefix(x)
	for _, e := range errs {
		e.Message = prefix + e.Message
		x.errors = append(x.errors, e)
	}
	// Last, and never instead of the above; see attribute.
	x.errors = append(x.errors, notes...)
	x.fatal = true
	panic(bail) // recovered by Optimize, like any other fatal diagnostic
}
