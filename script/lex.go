package script

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	lindent "github.com/pborman/indent"
	"github.com/quark-idlemind/elsl/script/definitions"
	"github.com/quark-idlemind/elsl/script/lslmath"
)

// The "enhanced" pragma is shorthand for doing a #pragma on each of these
// identifiers (e.g., "#pragma $int" making "int" an identifier for INTEGER.
var enhancedIdentifiers = []string{
	"$alias",
	"$break",
	"$continue",
	"$case",
	"$const",
	"$enum",
	"$init",
	"$inline",
	"$no_fold",
	"$no_inline",
	"$int",
	"$len",
	"$deprecated",
	"$hasSideEffect",
	"$noSideEffect",
	"$reference",
	"$struct",
	"$switch",
}

var identifiers = map[string]int{
	"$alias":         ALIAS,
	"$break":         BREAK,
	"$continue":      CONTINUE,
	"$cap":           CAP,
	"$case":          CASE,
	"$char":          CHAR,
	"$const":         CONST,
	"$data":          DATA,
	"$_":             DISCARD,
	"$egnar":         REVRANGE,
	"$find":          FIND,
	"$keys":          KEYS,
	"$default":       DEFAULT,
	"$delete":        DELETE,
	"$deleteFound":   DELETEFOUND,
	"$enum":          ENUM,
	"$error":         ERROR,
	"$event":         EVENT_DECL,
	"$getPrimNames":  GETPRIMS,
	"$idempotent":    IDEMPOTENT,
	"$ifSwitch":      ISWITCH,
	"$init":          INIT,
	"$inline":        INLINE,
	"$no_fold":       NOFOLD,
	"$no_inline":     NOINLINE,
	"$deprecated":    DEPRECATED,
	"$hasSideEffect": HASSIDEEFFECT,
	"$noSideEffect":  NOSIDEEFFECT,
	"$range":         RANGE,
	"$reference":     REFERENCE,
	"$int":           INTEGER,
	"$len":           LEN,
	"$return":        IRETURN,
	"$returnSwitch":  RSWITCH,
	"$stencil":       STENCIL,
	"$struct":        STRUCT,
	"$switch":        SWITCH,
	"$used":          USED,
	"$warn":          WARN,
	"$void":          VOID,

	"__LINE__": LINE,
	"__PATH__": PATH,
	"__DATE__": DATE,

	// Standard LSL identifiers
	"default":    STATE_DEFAULT,
	"do":         DO,
	"else":       ELSE,
	"event":      EVENT,
	"float":      FLOAT,
	"for":        FOR,
	"if":         IF,
	"integer":    INTEGER,
	"jump":       JUMP,
	"goto":       JUMP,
	"key":        LLKEY,
	"list":       LIST,
	"print":      PRINT,
	"quaternion": QUATERNION,
	"return":     RETURN,
	"rotation":   QUATERNION,
	"state":      STATE,
	"string":     STRING,
	"vector":     VECTOR,
	"while":      WHILE,
}

var num2ident = map[int]string{
	integer:    "integer",
	float:      "float",
	text:       "text",
	openp:      "openp",
	closep:     "closep",
	plus:       "plus",
	minus:      "minus",
	lt:         "lt",
	gt:         "gt",
	or:         "or",
	and:        "and",
	xor:        "xor",
	mult:       "mult",
	divide:     "divide",
	not:        "not",
	invert:     "invert",
	mod:        "mod",
	eq:         "eq",
	mask:       "mask",
	quote:      "quote",
	backquote:  "backquote",
	backslash:  "backslash",
	leftshift:  "leftshift",
	rightshift: "rightshift",
	boolor:     "boolor",
	booland:    "booland",
	le:         "le",
	ge:         "ge",
	neq:        "neq",
	equal:      "equal",
	' ':        "space",
	'\t':       "tab",
	'\n':       "newline",
}

// keyWordName maps each token in the identifiers table back to a single
// preferred spelling, for KeyWord.String.  It is built at init by inverting
// identifiers: when several spellings lex to one token, a plain-LSL spelling
// beats a "$"-prefixed eLSL one, and any remaining tie must be pinned in
// keyWordCanonical -- emitted code depends on the choice (Binop prints its
// Op through KeyWord.String), so it can never be left to map iteration order.
var keyWordName = map[KeyWord]string{}

// keyWordCanonical pins the spelling for tokens keyWordName's preference
// rule cannot decide, plus any that must differ from their identifiers
// entry.  A new ambiguity panics at init until it is pinned here.
var keyWordCanonical = map[KeyWord]string{
	QUATERNION: "rotation", // not "quaternion"
	JUMP:       "jump",     // not "goto"
	CONST:      "const",    // error messages say "const", not "$const"
	FUNCTION:   "function", // has no identifiers entry
}

var assignment = map[KeyWord]bool{
	'=':           true,
	ADD_ASSIGN:    true,
	SUB_ASSIGN:    true,
	MUL_ASSIGN:    true,
	DIV_ASSIGN:    true,
	MOD_ASSIGN:    true,
	OR_ASSIGN:     true,
	AND_ASSIGN:    true,
	XOR_ASSIGN:    true,
	RSHIFT_ASSIGN: true,
	LSHIFT_ASSIGN: true,
}

// Debug controls verbose goyacc parser tracing.  Process-wide (because the
// generated parser keeps the trace level in a package-level yyDebug global).
// Set before the package init runs -- the init() wires it to yyDebug once at
// program start.  Debug mode is all-or-nothing for the process.
var Debug = false

func init() {
	for k, v := range identifiers {
		num2ident[v] = k
	}
	for k, v := range keyWordCanonical {
		keyWordName[k] = v
	}
	for name, tok := range identifiers {
		k := KeyWord(tok)
		if _, ok := keyWordCanonical[k]; ok {
			continue // pinned above
		}
		old, ok := keyWordName[k]
		switch {
		case !ok:
			keyWordName[k] = name
		case strings.HasPrefix(old, "$") == strings.HasPrefix(name, "$"):
			panic(fmt.Sprintf("token %d has ambiguous spellings %q and %q; pin one in keyWordCanonical", tok, old, name))
		case strings.HasPrefix(old, "$"):
			keyWordName[k] = name
		}
	}
	// yyErrorVerbose and yyDebug are package-level globals in the generated
	// grammar.go.  Setting them here (once, at program start) rather than on
	// every token fetch eliminates data races under -race when multiple
	// *yyLex instances run concurrently.
	yyErrorVerbose = true
	if Debug {
		yyDebug = 3
	}
}

func (x *yyLex) debugf(format string, v ...interface{}) {
	if x.showDebug {
		fmt.Fprintf(x.output, format, v...)
	}
}

const (
	isStarting = 1 << iota
	isMiddle   = 1 << iota
)

var bTypes = [256]int{
	'_': isStarting | isMiddle,
	'$': isStarting,
}

func init() {
	for i := 'a'; i <= 'z'; i++ {
		bTypes[i] = isStarting | isMiddle
	}
	for i := 'A'; i <= 'Z'; i++ {
		bTypes[i] = isStarting | isMiddle
	}
	for i := '0'; i <= '9'; i++ {
		bTypes[i] = isMiddle
	}
}

const (
	bad = iota
	integer
	float
	text

	openp     = '('
	closep    = ')'
	plus      = '+'
	minus     = '-'
	lt        = '<'
	gt        = '>'
	or        = '|'
	and       = '&'
	xor       = '^'
	mult      = '*'
	divide    = '/'
	not       = '!'
	invert    = '~'
	mod       = '%'
	eq        = '='
	mask      = '#'
	quote     = '"'
	squote    = '\''
	backquote = '`'
	backslash = '\\'

	leftshift  = lt + 0x100
	rightshift = gt + 0x100
	boolor     = or + 0x100
	booland    = and + 0x100

	le    = lt + 0x200
	ge    = gt + 0x200
	neq   = not + 0x200
	equal = eq + 0x100
)

type token struct {
	kind int
	err  string
	i    int
	f    float64
	s    string

	// text is the EXACT source excerpt this token was scanned from, quotes and
	// escapes and all: `0x8392015f`, `.5`, "`text`", `"a\tb"`.  It is what the
	// pretty-printer prints instead of the value's normalized spelling; see
	// IntConstant.Text and Script.ClearSourceText.  Empty for a SYNTHESIZED
	// token -- one that came out of pushedTokens rather than off the input --
	// because there is no source excerpt behind it to print.
	text string
	// synth records that this token was delivered from pushedTokens.  nextToken1
	// returns such a token from an inner frame, and the OUTER frame's defer
	// would otherwise stamp it with the whole `%"..."` or `"a\tb"` literal that
	// produced it.  See nextToken1.
	synth bool

	line int
	col  int
	path string
}

func (t *token) String() string {
	if t.kind == 0 {
		if t.err != "" {
			return fmt.Sprintf("%d:%d: %s", t.line, t.col, t.err)
		}
		return "EOF"
	}
	name, ok := num2ident[t.kind]
	if ok {
		name = fmt.Sprintf("%q", name)
	} else if t.kind >= INTEGER && t.kind <= INITIALIZER {
		name = yyToknames[3+t.kind-INTEGER]
	} else {
		name = fmt.Sprintf("%d", t.kind)
	}
	var text string
	if t.s != "" {
		text = fmt.Sprintf(" %q", t.s)
	} else if t.i != 0 {
		text = fmt.Sprintf(" %d", t.i)
	} else if t.f != 0 {
		text = fmt.Sprintf(" %f", t.f)
	}
	return fmt.Sprintf("%d:%d: %d: %s%s", t.line, t.col, t.kind, name, text)
}

type input struct {
	path    string
	data    []byte
	crmap   []byte // per byte of data: crNone/crLone/crCRLF, or nil (no CR in the source)
	i       int
	line    int
	col     int
	prevcol int // col before the last _get: the column of the byte it returned
	imports int // what to return imports to
	pop     func()
}

func (i input) String() string {
	return indentDiagnostic(fmt.Sprintf("%s:%d:%d[%d] %s\n", i.path, i.line, i.col, i.i, i.data[i.i:]))
}

const (
	ifNone = 0         // Normal mode
	ifToss = 1 << iota // We are tossing text right now
	ifElse             // We saw #else for this #if
)

type yyLex struct {
	input
	basePath     string      // original main-file path; provenance reports "" for it
	scope        *Scope      // current scope
	scopeId      int         // used to generate new scope IDs
	pushedTokens []*token    // results from a formatted string
	seen         []seenToken // every token handed to the parser; see syntaxhint.go
	inFormat     bool        // we are parsing a formatted string
	allScopes    []*Scope
	fatal        bool
	errors       []Error
	// warnings     []Error
	stack    []input
	comments []string
	warnings []string        // $warn messages that survived elision (CheckWarns)
	includes []string        // absolute paths of files pulled in by #include/#import, in first-seen order
	included map[string]bool // dedup set for includes
	defines  map[string][]byte
	// ignoring     []bool
	mode      int
	modes     []int // depth of #ifdefs
	newlines  bool
	lastToken *token
	// quick        bool
	script  *Script
	pragmas map[string]bool
	// srcPragmas and ppLost are --pp bookkeeping; see pp-source.go.
	srcPragmas []string
	ppLost     ppLostKinds
	codeSeen   bool // a token of the user's own source has been lexed
	// lexStopped is set when Lex ends the token stream early because of an
	// error it has already reported (a bad token, or too many errors).  The
	// parser then sees a premature end of input and would add "syntax
	// error: unexpected $end" -- noise after a real diagnostic -- so Error
	// drops what the parser says from then on.
	lexStopped  bool
	cxref       map[UniqueID][]Location
	cxorder     []UniqueID
	readXML     bool     // true if we should read the keywords XML file
	date        string   // key of when this was compiled.
	repcnt      int      // number of times to use repeat slice
	repuse      bool     // true while gathering tokens for a #repeat
	repeat      []*token // tokens in the last #repeat block
	repdex      int      // next index in the repeat slice to use
	replast     *token   // first token following a #endrepeat
	uid2source  map[UniqueID]*Source
	aliases     map[string]string
	definitions *definitions.Definitions
	trace       io.WriteCloser
	traceDepth  int
	output      io.Writer       // where parse-time output is written.
	passes1     int             // number of passes through the first optimizer loop
	passes2     int             // number of passes through the second optimizer loop
	reachEpoch  int             // current "reached" epoch; incremented per Sweep/WalkStates
	sealed      []*sealedRecord // every `${ }$` block SealBlocks hid; see optimize-sealed.go
	loopLimit   int             // per-compile override of optimizeLoopLimit; 0 = the constant

	// $used bookkeeping (optimize-used.go): hasUsed is set at parse time when
	// a $used() appears; usedInlined records functions whose bodies were
	// inlined into a call site, so $used(F) stays TRUE when F's definition
	// disappeared through inlining rather than elision.
	hasUsed     bool
	usedInlined map[string]bool

	// #pragma bounds-check bookkeeping (optimize-struct-bounds.go): non-nil
	// while ExpandStructs runs with the pragma on, and nil in every other
	// compile -- which is what keeps the pragma free for everybody else.
	structBounds *structBoundsState

	// show-inlines bookkeeping (optimize-autoinline.go).  The call-cycle
	// refusal is a property of the SOURCE, so it is the same on every one of
	// the many inlinePass runs a compile makes; report it once.
	cyclicShown bool

	// $NaN bookkeeping (nonfinite.go).  nanDecl is the one global declaration
	// `$NaN` is an alias for, built by nanToken the first time `$NaN` is lexed
	// and left nil in every script that never mentions it -- which is what
	// keeps the feature free for everybody else.  Script.AddNaNGlobal puts it
	// into Globals at the top of Translate.
	nanDecl  *VariableDecl
	nanAdded bool

	// Names whose DECLARATION was refused and dropped, and whose surviving
	// meaning is not something a variable reference can bind to (see
	// _addIdentifier).  newLValue consults it so that one refused declaration
	// reports once instead of once more per later use (U17).  Nil until the
	// first refusal, which is the common case.
	refused map[string]bool

	// $const initializer expressions a grammar action has already refused as
	// non-constant (E0008 / E0009).  newConst asks isConstExpr the same
	// question of the same node and consults this so that one initializer
	// earns one message (C53); see reportedNonConst.  Nil until the first
	// refusal, which is the common case.
	nonConstInits map[Expression]bool

	// #pragma no-warn bookkeeping (warnSuppressed).  warnAll is the whole-file
	// form the command line takes; warnOff holds the in-file regions, keyed by
	// the path they were opened in so that an unclosed one in an #include
	// cannot leak into the file that included it.
	warnAll    bool
	warnOff    map[string][]warnRegion
	lexStarted bool

	// Raw control bytes found inside string literals (noteControlByte).  They
	// are collapsed to one warning per file per byte value, so the count has to
	// outlive the literal that produced it; flushControlBytes turns them into
	// warnings once lexing is done.  ctlOrder keeps the report deterministic.
	ctlSeen  map[ctlKey]*ctlSite
	ctlOrder []ctlKey

	preCILCost  *ScriptCILCost
	postCILCost *ScriptCILCost

	// The emitted text Script.verifyGenerated already put through the front
	// end, or "" when the pre-rename guard did not run.  LSLParse.verify
	// compares the final text against it and re-checks only a change.
	verified string

	// How many frames on this compile's stack have promised to recover
	// panic(bail); see Script.guardBail and bailOnFailure.  A depth rather than
	// a flag, because Optimize runs inside a caller that also guards and the
	// two nest.
	bailGuard int

	// per-parse mutable state
	labelIndex    int
	varIndex      int
	labelNames    map[string]bool   // every label name declared so far; see nextLabel
	deprecated    map[string]bool   // builtins the definitions mark deprecated
	deprecatedBy  map[string]bool   // names marked by a $deprecated declaration
	deprecatedUse map[string]string // the replacement the definitions name, where there is one
	eventSources  map[string]*Source
	initialized   bool
	identifiers   map[string]int // per-parse copy of package identifiers
	num2ident     map[int]string // derived from identifiers; used by token.String

	// braces is the stack of open braces the lexer has produced, innermost
	// last: true for a `${`, false for a plain `{` (including the `%{` of a
	// format-string interpolation, whose `}` comes back through nextToken1).
	// It is what lets `}` decide whether a following `$` is the second half
	// of a `}$` closer or the start of a `$keyword`; see closeBrace.
	braces []bool

	stencilPending bool // saw $stencil; its body's '{' has not arrived yet
	stencilDepth   int  // brace depth inside a $stencil body (0 = outside)
	// .Name lexes as a MARKED_IDENTIFIER only inside a $stencil
	// declaration (stencilPending covers the formals, stencilDepth the
	// body); outside one, tokenization is completely unchanged.

	// per-parse configuration (copied from LSLParse by applyConfig)
	verbose     bool
	showDebug   bool
	importPaths []string
	files       Files // nil: the local file system; see LSLParse.Files

	// requireStates says this input is meant to be a whole script rather
	// than a fragment, so CheckStates may report a state-less one; see
	// LSLParse.RequireStates.  False by default, which is what keeps every
	// fragment this package is asked to parse -- test cases, headers,
	// include files -- parsing as it always has.
	requireStates bool

	// layout is the emitted-text shape for this compile.  Every String() in
	// the package reaches it through layoutOf, so it must not change once
	// lexing has begun; see emitLayout.
	layout emitLayout

	// yySymType the literal constructors below stamp their nodes with (see
	// True/One/ZeroInt/End64K/EmptyStr).
	builtinYY yySymType
}

// The literal nodes lowering needs.  Each call returns a NEW node.
//
// These used to be per-parse singletons, and every lowering that wanted a 1
// stored the SAME *IntConstant into its slot -- so two `for(;;)` loops, or two
// `$range` expansions, gave one node two parents.  A node with two parents is a
// miscompile waiting to happen: a pass that rewrites or reparents it through one
// use silently changes the other, and one instance of exactly that was already
// found and fixed by hand.  Handing out a fresh node costs a few bytes at parse
// time and makes the whole class impossible.  See Documentation/OptimizerSafety.md.
func (x *yyLex) True() *IntConstant    { return &IntConstant{yy: x.builtinYY, Val: 1} }
func (x *yyLex) One() *IntConstant     { return &IntConstant{yy: x.builtinYY, Val: 1} }
func (x *yyLex) End64K() *IntConstant  { return &IntConstant{yy: x.builtinYY, Val: 65536} }
func (x *yyLex) ZeroInt() *IntConstant { return &IntConstant{yy: x.builtinYY, Val: 0} }
func (x *yyLex) EmptyStr() *StringConstant {
	return &StringConstant{yy: x.builtinYY, Val: ""}
}

type UniqueID struct {
	Scope string
	Name  string
	Param bool
}

var NullUniqueID UniqueID

type Location struct {
	File   string
	Line   int
	Column int
}

type Result struct {
	Errors        []Error
	Comments      []string
	Warnings      []string
	Includes      []string // absolute paths of files pulled in by #include/#import
	Script        *Script
	Code          int
	Fatal         bool
	CXRef         map[UniqueID][]Location
	CXRefIDs      []UniqueID
	PrintCallTree func()
	Pragmas       []string
	Passes1       int // number of passes through the optimizer
	Passes2       int // number of passes through the optimizer
	// WalkCount is how many times this compile traversed the whole program:
	// one per call to Script.Walk, the root of the AST.  It is a work metric,
	// reported so that a change in how much work a compile does is visible
	// without a profiler -- unlike wall time it is identical on every machine
	// and under any load, so it can be quoted, diffed and asserted on.
	//
	// Exactly what counts as one walk, because the number is worthless if two
	// readers count differently:
	//
	//   - One call to Script.Walk is one walk, whatever the walk mode and
	//     however many nodes the program has.  A 10-line script and a
	//     10000-line script running the same passes count the same: this
	//     measures the PIPELINE, not the program.
	//   - A walk a pass starts from somewhere other than the root -- the
	//     `body.Walk(...)` a callback does over one function -- is NOT a
	//     separate walk.  It is part of the traversal that reached it.
	//   - A nested walk that IS rooted at the script -- one pass calling
	//     s.Walk from inside another's callback -- counts once for each call,
	//     the inner one included.  Nothing collapses.
	//   - Only THIS tree's walks are counted, because the counter lives on the
	//     Script (see its WalkCount field).  The re-parse guards -- verify-output,
	//     and the source attribution behind a generated-code error -- build a
	//     tree of their own from the emitted text and count into that one, so
	//     this number does not move when the guard is turned on or off.
	//   - It is a snapshot taken when the Result is built.  Script.WalkCount
	//     keeps counting if a consumer walks the tree afterwards; the two are
	//     the same number until something does.
	//
	// THE BASELINE.  A number is only a metric next to a reference point, so
	// record measurements here with their date rather than replacing them.
	// All figures below are `go test ./script -run TestWalkCensus -walk-census
	// -verify-output=false -v`, which is the same compile a user gets.
	//
	//	                            2026-08-01  2026-08-01  2026-08-01
	//	                            before      after       +4th point
	//	representative script          210         132         133   CheckYY 83 -> 5 -> 6
	//	  same, #pragma no-optimize     57          34          34           24 -> 1 -> 1
	//	test_cases corpus, 2006      310837      191500      193142    126614 -> 7277 -> 8919
	//	  per compile                  154          95          96
	//	CheckYY's share of all walks   40.7%        3.8%        4.6%
	//
	// The "after" column is the CheckYY move described at verifyTreeEnabled,
	// and the arithmetic is worth stating rather than leaving to the reader:
	// 210 - 83 = 127, plus the five coarse checks that remain = 132.  Nothing
	// else changed.
	//
	// The third column adds the FOURTH coarse point, at the very end of Optimize
	// (see checkTree): one walk per compile that runs the optimizer, which is
	// why no-optimize does not move and why the corpus gains 1,642 rather than
	// 2,006 -- the difference is the cases that skip Optimize or fail before it.
	// It buys the eleven tail passes a check between them and the emitted
	// output, which until then had none.
	//
	// Two things had grown, and only their PRODUCT was ever going to be
	// noticed.  The corpus went from a few hundred scripts to 2,006 cases, each
	// compiled twice; walks per script went from a couple of dozen to 210.  A
	// test file being added is visible in a diff.  A pass that walks the tree
	// is not, and that is the half this field exists to expose.
	WalkCount   int
	PreCILCost  *ScriptCILCost
	PostCILCost *ScriptCILCost
}

type Error struct {
	File    string
	Line    int
	Column  int
	Code    int // diagnostic code; ENone for goyacc's own syntax errors
	Message string
}

type Define struct {
	Name  string
	Value string
}

// forceVerify turns the verify-output guard on for every parse in this process,
// whatever the source, the rc file or the command line asked for.  It is false
// in every shipped build and has exactly one writer: the test binary, from
// TestMain (script/grammar_test.go, flag -verify-output, DEFAULT TRUE).
//
// The asymmetry is deliberate.  For a user the guard is a debugging aid that
// can only cost them -- a false positive refuses a script that is fine -- so it
// is opt-in.  In the suite it costs a red build and nothing else, and it is the
// one place a miscompile should be caught, so it is on unless someone turns it
// off for a timing run or to isolate a failure.  See LOCAL/open/T21.md.
var forceVerify bool

// verifyOutputEnabled reports whether the emitted-code guard should run.  Both
// guard sites -- Script.verifyGenerated before renaming and LSLParse.verify at
// the end -- ask this one question, so the pragma means one thing: check what
// this compile produced.
//
// pretty-print FORCES it on, and this is deliberately not the same trade T21
// made for everything else.  T21 chose opt-in because the guard's
// false-positive population was unknown and a false positive refuses a script
// that is perfectly good, and because an ordinary compile paid for a self-check
// it did not ask for.  (The "~6%" this comment used to quote for that second
// half is stale: measured 2026-08-03 the guard costs +50% to +90% of compile
// time, the passes below it having got cheaper while the re-parse did not.  See
// Documentation/OptimizerSafety.md 7.5 for the table.)  Neither half of the
// trade applies here.  --pp is an explicit, rare, user-invoked operation whose ENTIRE
// contract is "the output is the input, reformatted": verification is not an
// extra check on top of that contract, it IS the contract, and the cost lands
// on someone who asked for one file to be reformatted.  The false-positive
// class that motivated opt-in -- faithfully printed eLSL judged as standard LSL
// -- is the one adoptLanguage removes.
//
// Without it the default `elslc --pp foo.lsl` corrupts silently at exit 0:
// $switch emits the literal text "Switch statement was found", a string slice
// emits a comment where an expression belongs, $continue emits `jump NO_LABEL`,
// and $event is dropped entirely.  A formatter that emits garbage and reports
// success is the worst failure mode available, so please do not "fix" the
// inconsistency with T21 by taking this clause out.
//
// Asked here rather than set in pragma() so that no ordering of pragmas -- an
// rc file, a later `#pragma -verify-output` in the source -- can turn it back
// off while pretty-print is still in force.
func (x *yyLex) verifyOutputEnabled() bool {
	return forceVerify || x.pragmas["verify-output"] || x.pragmas["pretty-print"]
}

// forceVerifyTree is to verify-tree what forceVerify is to verify-output: a
// process-wide override with exactly one writer, the test binary.  Like
// forceVerify it is set by default in the suite (TestMain's -verify-tree flag)
// since I17: the per-pass check is also what checks parent pointers, which the
// coarse points cannot see, and in the suite it costs about 4% of wall time.
// The tests that measure the default turn it off for themselves.
var forceVerifyTree bool

// verifyTreeEnabled reports whether the CheckYY invariant should run after
// EVERY pass rather than only at the coarse points Translate and Optimize check
// anyway.
//
// This is the ORIGINAL tool, not a fallback bolted on to excuse a removal.
// CheckYY was written per-pass, and written for one job: a panic whose origin
// had to be localised.  It still does that job and nothing else does -- the
// coarse check usually is not what notices first, because a later pass
// dereferences the missing lexer and the compile dies in a Go stack trace
// naming a pass that had nothing to do with it.  Turn this on and the first
// thing that fires is a diagnostic naming the pass that built the bad node.
//
// What changed is not the tool but the corpus.  Per-pass was the right default
// when there were a few hundred scripts to compile; at two thousand cases,
// compiled twice each, it is 41% of every whole-tree walk the compiler makes --
// paid on every compile, by everyone, to guard against a compiler bug rather
// than a user's mistake.  So the DEFAULT moved and the tool stayed one flag
// away.  The general lesson is that a cost which scales with the corpus is
// worth re-examining when the corpus grows: nothing was wrong when this was
// written, and Result.WalkCount exists so the next one shows up as a share of
// the work rather than as a few per cent of wall time nobody attributes.
func (x *yyLex) verifyTreeEnabled() bool {
	return forceVerifyTree || x.pragmas["verify-tree"]
}

// keepPrecision reports whether the optimizer must keep every float value
// exactly as the unoptimized script computes it (`#pragma keep-precision`,
// S29).
//
// SL evaluates float arithmetic in double and rounds to float32 at a store, and
// a float function's returned value comes back at either width, as Mono's JIT
// decides (S28): a script cannot know which.  So by default elslc does not care
// about the last bits of a value that is not float32-exact, and the passes that
// decline an optimization only to keep them (a fold, a substitution, an inline,
// a cached call, a kept assignment) make it anyway.  Under the pragma every one
// of those guards applies.  Folding that MODELS SL's rounding -- a constant
// narrowed at a float32 store -- is the same in both modes.
//
// no-optimize does not imply it.  The passes that round do not run there, and
// the one transformation that does, a forced `$inline`, must not start refusing
// a call site (E7004) only because optimization is off.  A nil lexer (a
// synthesized node with none) answers true, the safe direction.
func (x *yyLex) keepPrecision() bool {
	return x == nil || x.pragmas["keep-precision"]
}

func (x *yyLex) optimize() bool {
	lex := x
	if lex.fatal {
		return false
	}

	defer func() { lex.script.Failed = lex.fatal }()
	if lex.pragmas["print-tree-pre"] {
		lex.script.PrintTree(lex.output, "", 0)
	}

	if lex.pragmas["provenance"] {
		// Stamp before Translate so inlined clones (forced inlines run during
		// Translate) carry their callee's origin; the post-Translate pass fills
		// nodes that lowering creates.  InitProvenance is idempotent.
		lex.script.InitProvenance()
	}

	// #pragma pretty-print (--pp) reformats its input; it does not change it.
	// Translate is the eLSL -> LSL lowering -- it expands $struct / $switch /
	// $const / stencils / forced inlines, hoists non-constant global inits into
	// state_entry, and folds globals to literals -- so running any of it would
	// print something other than what was read.  Optimize is already off.
	//
	// This also drops the semantic checks Translate carries (undefined names,
	// return paths, type mismatches): they cannot be salvaged separately,
	// because each one runs on the LOWERED tree and would report nonsense
	// against eLSL constructs that have not been expanded.  A formatter that
	// does not type-check is the trade --pp is asking for.  Use --noopt for an
	// unoptimized but translated and checked compile.
	if lex.pragmas["pretty-print"] {
		// Refuse what the emitter cannot render rather than dropping it
		// silently -- see optimize-prettyprint.go.
		lex.script.CheckPrettyPrintable()
		// And say so when the preprocessor did something the output cannot
		// carry -- see pp-source.go.
		lex.warnPPLost()
		return !lex.fatal
	}

	// Count the $no_fold barriers before anything transforms the tree.  Translate
	// runs forced inlining and runs even under --noopt, so the count has to be
	// taken ahead of it rather than at Optimize's entry.
	noFoldBefore := lex.script.censusNoFold()

	if !lex.script.Translate() {
		return false
	}

	if lex.pragmas["provenance"] {
		lex.script.InitProvenance()
	}

	lex.preCILCost = lex.script.CILScriptCost()
	if !lex.pragmas["no-optimize"] {
		lex.script.Optimize()
		lex.postCILCost = lex.script.CILScriptCost()
		if lex.pragmas["provenance"] {
			// Fill nodes synthesized during Optimize (e.g. auto-inline temps);
			// merge-vars slots already carry their merged origins.
			lex.script.InitProvenance()
		}
	}
	// After both Translate and Optimize: every barrier that went in must still be
	// there.  Runs under --noopt too, since Translate can drop one.
	lex.script.CheckNoFold(noFoldBefore)
	// Also after both, and for the same reason: Translate folds a global
	// initializer to a constant on either path, so a value the emitter has no
	// literal for is only visible now -- and --noopt emits that global too.
	lex.script.CheckGlobalInitLiterals()
	if lex.fatal {
		return false
	}
	if lex.pragmas["show-refs"] {
		DisplayCounts(lex.output, lex.script.CountVars())
	}
	if lex.pragmas["print-tree-post"] {
		lex.script.PrintTree(lex.output, "", 0)
	}
	if lex.pragmas["show-elides"] && len(lex.script.Elided) > 0 {
		fmt.Fprintf(lex.output, "//:\n//: Elides:\n")
		for _, em := range lex.script.Elided {
			if em.Elided() {
				fmt.Fprintf(lex.output, "//:   %s\n", em.Message)
			}
		}
	}
	for _, comment := range lex.comments {
		fmt.Fprintln(lex.output, comment)
	}
	if lex.pragmas["show-savings"] {
		if lex.preCILCost != nil {
			fmt.Fprint(lex.output, "//:\n//: Pre Optimization Costs:\n")
			lex.preCILCost.Print(lindent.NewWriter(lex.output, "//:    "))
		}
		if lex.postCILCost != nil {
			fmt.Fprint(lex.output, "//:\n//: Post Optimization Costs:\n")
			lex.postCILCost.Print(lindent.NewWriter(lex.output, "//:    "))
		}
	}
	// Last, so that every walk this compile makes is in it: the report
	// comments above can walk too (show-refs does).  WalkReport discounts its
	// own walk, so the counts show-walks-inline puts on the code, and the
	// ones --walks prints afterwards, are these same numbers.
	if lex.pragmas["show-walks"] {
		fmt.Fprint(lex.output, "//:\n//: Walks:\n")
		WriteWalkReport(lindent.NewWriter(lex.output, "//: "), lex.script)
	}
	return lex.fatal
}

func (x *yyLex) parse() int {
	// From here on a #pragma has a position, which is what makes `no-warn` a
	// region rather than a switch; see noWarnOpen.
	x.lexStarted = true
	code := yyParse(x)
	// The grammar actions build nodes without parent pointers, so the tree
	// the parse hands over is DIRTY in the needsReparent sense: the first
	// pass that reads Parent() has to repair it.  Translate marks it again
	// for itself; marking it here is what makes the promise true for anyone
	// who runs a pass on the parsed tree directly, and lets CheckYY tell a
	// parse-fresh tree (nil parents, flag set) from a pass that left one
	// stale (I17).
	if x.script != nil {
		x.script.needsReparent = true
	}
	return code
}

// pragmaList is what Result.Pragmas reports.  It is sorted because the field is
// exported and an external caller has no way to know the order it was given was
// a map's: no in-repo consumer reads it today, so the sort is there to keep the
// next one from being written against a random order (H18).
func (x *yyLex) pragmaList() []string {
	return sortedKeys(x.pragmas)
}

// Commentf records an informational comment for the CLI to print ahead of the
// generated code.
//
// It takes NO diagnostic code, and that asymmetry with Errorf and Warnf is
// deliberate (maintainer's ruling, 2026-07-31), not an oversight waiting to be
// corrected.  A comment says what the compiler DID -- what it inlined, what it
// declined, what it cost.  There is no judgement about the user's program in it
// to look up, argue with or suppress, and nothing a bug report would cite by
// number.  A warning is exactly the opposite on all three counts, which is why
// it is numbered.
func (x *yyLex) Commentf(format string, v ...any) {
	x.comments = append(x.comments, fmt.Sprintf(format, v...))
}

// Warnf records a warning; the CLI emits each one as a comment ahead of the
// generated code.  code identifies the ORIGIN exactly as Errorf's does, and must
// be a W92xx constant from diagnostics.go -- the block is reserved for warnings,
// so the number alone says a warning is what this is.
//
// The tag LEADS the text.  An Error carries its position structurally and prints
// as "file:line:col E1234: message"; a warning's position, where it has one, is
// part of the message its caller formats, so "W9204: file:line: message" is the
// same shape read as closely as a plain string allows.
//
// No negative-code wrapper convention here, unlike Errorf: every warning names
// its own number at the site that decided to warn, and nothing reports a warning
// on another site's behalf.
func (x *yyLex) Warnf(code int, format string, v ...any) {
	diagSeen(code, 2)
	x.warnings = append(x.warnings, codeTag(code)+fmt.Sprintf(format, v...))
}

func (x *yyLex) results(code int) Result {
	r := Result{
		Errors:        x.errors,
		Comments:      x.comments,
		Warnings:      x.warnings,
		Includes:      x.includes,
		Script:        x.script,
		Code:          code,
		Fatal:         x.fatal,
		CXRef:         map[UniqueID][]Location{},
		PrintCallTree: func() {},
		Pragmas:       x.pragmaList(),
		Passes1:       x.passes1,
		Passes2:       x.passes2,
		WalkCount:     walkCountOf(x.script),
		PreCILCost:    x.preCILCost,
		PostCILCost:   x.postCILCost,
	}
	if x.pragmas["print-call-tree"] {
		r.PrintCallTree = x.script.PrintCallTree
	}
	for _, uid := range x.cxorder {
		ref := x.cxref[uid]
		switch {
		case ref[0].File == "":
		case ref[0].File == "~":
			if len(ref) == 1 {
				continue
			}
			ref = ref[1:]
		case ref[0].File[0] == '$':
			if len(ref) == 1 {
				continue
			}
			ref = ref[1:]
		}
		r.CXRefIDs = append(r.CXRefIDs, uid)
		r.CXRef[uid] = ref
	}
	return r
}

// defaultDefinitions is the LSL definitions table used by a caller that
// supplied none -- newLexer's `defs == nil` case.  It is loaded ONCE per
// process.
//
// It has to be, because newLexer is not called once per compile: the main
// parse, the pre-rename guard's re-parse (Script.verifyGenerated) and the
// end-of-compile guard's (LSLParse.verify) each make one, as does every
// attribution re-parse.  Loading meant stat-ing, reading and YAML-decoding the
// whole 1MB-odd definitions cache every single time, which measured 17% of the
// CPU of `go test ./script` -- more than the grammar parse -- and the garbage it
// made cost considerably more than that again in allocator contention.  Two
// things follow from doing it once instead: nothing is recomputed, and a stale
// cache no longer means a network fetch PER LEXER.
//
// Sharing one table between compiles is what the commands already do -- elslc
// and elslsim call definitions.Load themselves and pass the result to every
// compile in the run -- and it is safe for the same reason: the table is
// read-only after load (scope.go and optimize-shrink.go only range over it), and
// TestConcurrentParse exercises exactly this sharing under -race.
//
// Once per process, not once per cache mtime: a compile that read one
// definitions table for its main parse and a different one for the guard that
// re-checks its output would be comparing two languages.  definitions.Source and
// definitions.Cache are set at init and never written, so there is no second
// answer to give.
var defaultDefinitions = sync.OnceValues(func() (*definitions.Definitions, error) {
	return definitions.Load(definitions.Source, definitions.Cache, time.Hour*24)
})

// What normalizeLineEndings recorded about one byte of the folded buffer: see
// NormalizeLineEndings, and lastCR, which is how a literal scanner asks.
const (
	crNone byte = 0 // this byte is the source's own
	crLone byte = 1 // a lone CR, folded to '\n'
	crCRLF byte = 2 // a CRLF pair, folded to one '\n'
)

// NormalizeLineEndings folds CRLF and lone-CR line endings to LF.  Every source
// buffer passes through it before the lexer looks at a single byte of it, so no
// part of the compiler downstream of here ever sees a CR in the buffer it
// walks.  (A literal scanner can still recover one; see the crmap paragraph
// below.)
//
// This is the ONLY place carriage returns are handled, and it is deliberately
// not the lexer.  _get used to do the fold as it read, consuming TWO bytes for a
// CRLF while unget stepped back ONE; peek is get-then-unget, so peeking at a
// CRLF moved the cursor.  That was invisible to the readers that consume what
// get RETURNS, and wrong for the ones that slice x.data between two cursor
// positions -- getIdentifier, cppLine, eatTo, the number scanners.  A CRLF file
// therefore lexed `default` as `default\r`, an unknown identifier, and failed
// with a syntax error on the NEXT line (C54).  A lone-CR file lexed correctly
// but counted its lines twice, because unget tested the byte it stepped back
// onto for '\n' and a CR is not one.
//
// Normalizing the buffer instead of repairing unget kills the whole class:
// after this, _get advances by exactly one byte for every character it returns,
// which is precisely what unget assumes.  It costs the ability to map a lexer
// index back to an offset in the original file -- nothing does that; Error.Index
// exists but its only consumer is a source-excerpt branch in Error.String that
// is overwritten before it is printed, and line and column are counted as the
// lexer walks rather than derived from an offset.
//
// A raw CR is a line ending everywhere the LEXER is concerned -- but NOT inside
// a string literal, where it is a character.  Measured in world 2026-08-09
// (C56): SL's compiler keeps a raw 0x0D inside a literal byte for byte
// ("a<CR>b" is three characters, base64 YQ1i) and keeps BOTH bytes of a CRLF
// (four characters), and the stored asset round-trips them.  Folding one to a
// newline is a silent miscompile, so the fold cannot simply be undone here: the
// buffer this returns is what every other reader wants, and only the two string
// scanners want the source bytes back.
//
// normalizeLineEndings therefore returns the folded buffer AND a parallel map
// saying which of its bytes were a CR in the source.  The buffer keeps the
// property the paragraph above rests on -- one byte in, one byte forward, no CR
// downstream -- while the literal scanners consult the map for the character
// they have just read and re-emit the source's own bytes.  See lastCR.
func NormalizeLineEndings(data []byte) []byte {
	out, _ := normalizeLineEndings(data)
	return out
}

// normalizeLineEndings folds the line endings and reports what it folded.  The
// second result is either nil (the source held no CR at all, the common case,
// and no reader need ask again) or a byte per byte of the FOLDED buffer holding
// crNone, crLone or crCRLF.
func normalizeLineEndings(data []byte) ([]byte, []byte) {
	if bytes.IndexByte(data, '\r') < 0 {
		return data, nil
	}
	out := make([]byte, 0, len(data))
	crmap := make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		if data[i] == '\r' {
			kind := crLone
			if i+1 < len(data) && data[i+1] == '\n' {
				i++
				kind = crCRLF
			}
			out = append(out, '\n')
			crmap = append(crmap, kind)
			continue
		}
		out = append(out, data[i])
		crmap = append(crmap, crNone)
	}
	return out, crmap
}

// lastCR reports whether the character get() has just returned came from a
// carriage return in the source, and if so whether it was alone or half of a
// CRLF.  It is only meaningful immediately after a get() that returned a '\n',
// and only the string scanners ask: everywhere else the folded buffer is the
// right answer.
func (x *yyLex) lastCR() byte {
	if x.crmap == nil || x.i <= 0 || x.i > len(x.crmap) {
		return crNone
	}
	return x.crmap[x.i-1]
}

// setSourceText stamps t with the source excerpt the token was scanned from --
// x.data[start:x.i] with the line endings normalizeLineEndings folded put back,
// so a CRLF inside a string literal is the two bytes the author wrote and not
// the one byte the scanner walked (C56).  Undoing the fold HERE, once, is what
// lets every scanner stay unaware of it: getString and getStringLit reconstruct
// the VALUE and would otherwise each need a second reconstruction for the text.
//
// It declines in three cases, each of which would produce a text that is not the
// token's source:
//
//   - the token is synthesized (see token.synth): it has no source excerpt, and
//     the range this frame captured belongs to whatever produced it.
//   - a scanner already set text: it knows something this does not.  Nothing in
//     the tree does today; the check is what makes adding one safe.
//   - the input frame changed under the token.  settle runs inside _get, so a
//     token whose last character is the last character of an #include'd buffer
//     can leave x.i indexing the PARENT file, where start names an unrelated
//     byte.  Comparing the buffers catches it; giving up a spelling is the
//     correct answer, since the excerpt genuinely spans two files.
//
// There used to be a fourth, applied by a setSourceTextTo helper: a text holding
// a RAW LINE FEED was refused outright, so a literal spanning two lines -- LF,
// CRLF or a backslash continuation -- kept no spelling and fell back to the
// escaped form.  That was never a fact about the lexer.  It stood in for a
// defect in the EMITTER (C85): layout.indented prefixed every line of a rendered
// body by splitting the text on '\n', which is blind to string literals, so a
// raw newline emitted inside one came back with the block's indentation inserted
// into the string's VALUE.  indentCode now scans for literals and skips them,
// the refusal is gone with the defect it guarded, and a raw newline round-trips
// through --pp exactly as a raw tab already did.
func (t *token) setSourceText(x *yyLex, start int, startData []byte) {
	if t.synth || t.text != "" {
		return
	}
	if src, ok := x.sourceExcerpt(start, startData); ok {
		t.text = src
	}
}

// sourceExcerpt is the body of setSourceText: it returns x.data[start:x.i] with
// the CR fold undone, and reports false for a range that is not the caller's
// source (a changed input frame, or an index outside the buffer -- see
// setSourceText for what those mean).
//
// It is separate because a scanner that LOWERS a literal needs the same excerpt
// before nextToken1's defer can stamp it: see ppWholeLiteral.
func (x *yyLex) sourceExcerpt(start int, startData []byte) (string, bool) {
	if !sameBuffer(startData, x.data) {
		return "", false
	}
	if start < 0 || x.i < start || x.i > len(x.data) {
		return "", false
	}
	src := x.data[start:x.i]
	if x.crmap == nil {
		return string(src), true
	}
	var b strings.Builder
	b.Grow(len(src))
	for i, c := range src {
		switch {
		case c != '\n':
			b.WriteByte(c)
		case x.crmap[start+i] == crLone:
			b.WriteByte('\r')
		case x.crmap[start+i] == crCRLF:
			b.WriteString("\r\n")
		default:
			b.WriteByte('\n')
		}
	}
	return b.String(), true
}

// ppWholeLiteral is what a lowering literal scanner returns under #pragma
// pretty-print instead of pushing an expansion: one ordinary STRING_CONSTANT
// token spanning the literal exactly as it was written, from the token's first
// byte (start) to the cursor.  It returns nil in every other mode, and nil when
// the excerpt cannot be trusted, in which case the caller lowers as before.
//
// UNDER --pp THE COMPILER IS NOT LOWERING, SO THE LEXER MUST NOT LOWER EITHER.
// Two literals used to stop being literals in the scanner: a formatted string
// `%"a%{x}b"`, expanded into the token stream `( "a" + (string)( x ) + "b" )`,
// and -- under #pragma escapes -- a literal holding a tab or CR escape, split
// around an `llChar(9)` call (see llCharPart).  Both then printed as their
// expansion, which is a translation, not a reformat.  Keeping them whole is the
// last row of script/plans/p1-faithful-ast.md section 8, and it is only
// possible because the parts are DISCARDED here: the scan that produced them
// still runs, because that scan is what finds the literal's true end.
//
// The token is NOT delivered through x.pushedTokens, deliberately.  A token
// handed out of there is marked synth, which suppresses the source-text stamp
// (see token.synth); returning an ordinary token through the normal path is
// what lets nextToken1's defer stamp it for free.  The stamp is set here as
// well so that a caller does not depend on which frame does it, and because
// setSourceText declines a token that already carries a text.
//
// Val (the token's s, which becomes StringConstant.Val) is deliberately the
// SOURCE EXCERPT and not a reconstruction of the string's value.  Nothing under
// --pp reads it -- nothing type-checks, nothing folds, and StringConstant.String
// returns Text -- so the choice is only about what happens if such a node ever
// escaped --pp into a real compile.  A value that spelled itself `%"a%{x}b"`
// fails LOUDLY there: it prints the literal `%"a%{x}b"` and the verify-output
// re-parse rejects it.  A plausible reconstruction ("ab", say) would ship a
// quietly wrong string instead.
//
// WHEN THE PRAGMA IS READ, since it decides per literal: here, as the literal is
// SCANNED.  --pp sets it in LSLParse.Parse before lex.parse() runs, so on the
// flag path -- the only way most users reach pretty-print -- it is in force for
// the whole file and there is nothing to think about.  A `#pragma pretty-print`
// written INSIDE the file affects only the literals after it: one above it
// lowers, and the pretty-print then shows its expansion.  That is exactly how
// `#pragma escapes` already behaves, and for the same reason.  The pragma must
// precede the first formatted string.  Measured, not assumed.
func (x *yyLex) ppWholeLiteral(start int, startData []byte) *token {
	if !x.pragmas["pretty-print"] {
		return nil
	}
	text, ok := x.sourceExcerpt(start, startData)
	if !ok {
		return nil
	}
	return &token{kind: STRING_CONSTANT, s: text, text: text}
}

// sameBuffer reports whether two input buffers are the same slice.  Identity,
// not equality: the question is whether an index taken against one still names
// the same byte of the other.
func sameBuffer(a, b []byte) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// keepLiteralCR is called by a literal scanner that has just read a '\n' the
// fold made from a CR and is about to keep the source's byte instead.  It fixes
// the position and raises the control-byte warning; the caller writes the
// bytes, because the three scanners store them differently.
//
// A kept lone CR is a character, so the line _get counted for it is put back:
// the fold made it a '\n' in the buffer, and the buffer is what the line
// counter walks.  That is right for the shape C56 is about -- an embedded CR in
// a file whose line endings are LF, where the literal does not span two lines
// and an author sent to the next one finds nothing there.  A file whose line
// endings ARE lone CRs loses a line per literal that spans two of them; such a
// file has to predate OS X to exist.  A CRLF is left counted, because there the
// literal really does span two lines.
func (x *yyLex) keepLiteralCR(escaped bool) {
	x.uncountLoneCR()
	x.noteControlByte('\r', escaped)
}

// uncountLoneCR is the position half of keepLiteralCR, for the one literal that
// gets no warning: a character constant is not a string, and W9205's text says
// string.  See keepLiteralCR for why only a lone CR is put back.
func (x *yyLex) uncountLoneCR() {
	if x.lastCR() == crLone {
		x.line--
		// The CR is a character, so the position after it is its own column
		// plus one for itself; x.prevcol is the column _get took it from,
		// sampled before the fold's '\n' zeroed x.col.  The plus one is real
		// -- syncCol would answer 0, the column after a line ending, which is
		// exactly what this call exists to deny.
		//
		// The column cannot be recomputed from the buffer, which was U21: the
		// fold leaves a '\n' behind for every kept CR, so a second CR in the
		// same literal would measure from the first.  The old form searched it
		// with findCol, which also counted the newline it found and so was one
		// column too many on every line of a file but the first.
		x.col = x.prevcol + 1
	}
}

// literalLineEnding appends to s the ESCAPED SOURCE FORM of a line ending that
// get() has just returned from inside a string literal.  A CR is written raw,
// because that is the only spelling that survives -- LSL's \r decodes to the
// letter 'r' -- and it gets the control-byte warning any other invisible byte
// in a literal gets, which is why noteControlByte no longer exempts CR (C56).
func (x *yyLex) literalLineEnding(s *strings.Builder, escaped bool) {
	switch x.lastCR() {
	case crLone:
		x.keepLiteralCR(escaped)
		s.WriteByte('\r')
		return
	case crCRLF:
		x.keepLiteralCR(escaped)
		s.WriteByte('\r')
	}
	if escaped {
		// The source's own backslash is already in s, and LSL drops it: the
		// newline after it is the value, so it stays raw rather than becoming
		// an escape that would re-read as a backslash and an 'n'.
		s.WriteByte('\n')
		return
	}
	s.WriteByte(byte(backslash))
	s.WriteByte('n')
}

func newLexer(output io.Writer, path string, data []byte, defs *definitions.Definitions) *yyLex {
	if defs == nil {
		var err error
		defs, err = defaultDefinitions()
		if err != nil {
			fmt.Fprintf(os.Stderr,
				"elsl: cannot load LSL definitions: %v\n"+
					"No cached definitions are available at %s and the source could not be fetched.\n",
				err, definitions.Cache)
			os.Exit(1)
		}
	}
	folded, crmap := normalizeLineEndings(data)
	x := &yyLex{
		input:        input{path: path, data: folded, crmap: crmap, line: 1},
		basePath:     path,
		usedInlined:  map[string]bool{},
		defines:      map[string][]byte{},
		included:     map[string]bool{},
		pragmas:      map[string]bool{},
		aliases:      map[string]string{},
		cxref:        map[UniqueID][]Location{},
		uid2source:   map[UniqueID]*Source{},
		date:         time.Now().Format("2006:01:02-15:04:05"),
		definitions:  defs,
		eventSources: map[string]*Source{},
		output:       output,
		// applyConfig/applyLexConfig overwrite this the moment a caller has
		// settings to copy in.  It is set here so that a lexer built without
		// either -- internal EncodeData, and the direct newLexer calls in
		// tests -- still prints ordinary LSL rather than one unbroken line.
		layout: defaultLayout,
	}
	// Copy the package-level keyword tables so that per-parse pragma
	// mutations ("enhanced", "$keyword", "-$keyword") do not bleed across
	// parse calls.
	x.identifiers = make(map[string]int, len(identifiers))
	for k, v := range identifiers {
		x.identifiers[k] = v
	}
	x.num2ident = make(map[int]string, len(num2ident))
	for k, v := range num2ident {
		x.num2ident[k] = v
	}
	x.initScope()
	x.builtinYY = yySymType{
		lex:   x,
		scope: x.scope,
		file:  "builtin",
		line:  0,
	}
	return x
}

func (x *yyLex) popScope() {
	if s := x.scope.parent; s != nil {
		x.scope = s
	}
}

func (x *yyLex) newScope() *Scope {
	x.scope = x.freshScope(x.scope)
	return x.scope
}

// freshScope creates a scope under parent without touching the lexer's
// current scope stack.  ExpandStencils uses it to give each stamped stencil
// instance its own copy of the stencil's parse-time scope tree.
func (x *yyLex) freshScope(parent *Scope) *Scope {
	s := &Scope{
		id:          fmt.Sprintf("_%d", x.scopeId),
		parent:      parent,
		lex:         x,
		Identifiers: map[string]*Source{},
	}
	x.allScopes = append(x.allScopes, s)
	x.scopeId++
	return s
}

func (x *yyLex) addRef(uid UniqueID, loc Location) {
	// If n is not nil then this is a declaration.
	// If the uid passed isn't found, check to see if it is a
	// parameter.  The scope:name is unique, the Param is just
	// tagging along for the client.
	var ref []Location
	if ref = x.cxref[uid]; ref == nil {
		uid2 := uid
		uid2.Param = true
		if ref = x.cxref[uid2]; ref != nil {
			uid = uid2
		}
	}

	if len(ref) == 0 {
		x.cxorder = append(x.cxorder, uid)
	}
	for _, eloc := range ref {
		if eloc == loc {
			return
		}
	}
	x.cxref[uid] = append(x.cxref[uid], loc)
}

// expandingDefine reports whether the #define named s is already being
// expanded -- i.e. its replacement text (pushed under the import path "#"+s) is
// the current input or a suspended parent in the active nesting.  A macro whose
// body names itself (`#define X X`) or a mutually recursive pair (`#define A B`
// / `#define B A`) would otherwise re-expand forever and hang the compiler.
// This is the preprocessor "blue paint" rule: a name is not re-expanded inside
// its own expansion; once that expansion is popped it becomes available again,
// so a macro used twice in sequence still expands both times.
func (x *yyLex) expandingDefine(s string) bool {
	name := "#" + s
	if x.input.path == name {
		return true
	}
	for i := range x.stack {
		if x.stack[i].path == name {
			return true
		}
	}
	return false
}

// pushImport suspends the current input and reads from data instead.  Every
// caller's bytes go through NormalizeLineEndings here rather than at each call
// site: a #include'd header written on Windows arrives raw from os.ReadFile, and
// a #define body is sliced out of a buffer that is already normalized, so the
// check costs one scan and cannot be forgotten.
func (x *yyLex) pushImport(name string, data []byte) {
	folded, crmap := normalizeLineEndings(data)
	x.stack = append(x.stack, x.input)
	x.input = input{
		path:    name,
		line:    1,
		data:    folded,
		crmap:   crmap,
		imports: x.input.imports,
	}
}

// Trace records a trace of what is happening if x.trace is not nil
func (x *yyLex) Trace(format string, v ...any) {
	if x.trace == nil {
		return
	}

	path := "Line "
	if x.path != "" {
		path = x.path + ":"
	}
	where := fmt.Sprintf("%s %s%d:%d", strings.TrimSpace(callStackN(2, 2)), path, x.line, x.col)
	what := strings.TrimSpace(fmt.Sprintf(format, v...))
	fmt.Fprintf(x.trace, "%*s%s %s\n", x.traceDepth, "", where, what)
}

// TraceIn increases the depth of the trace.  It returns a function to set the depth back.
// Normally this is called as: defer TraceIn(0)()
func (x *yyLex) TraceIn(depth int) func() {
	if x.trace == nil {
		return func() {}
	}
	odepth := x.traceDepth
	x.traceDepth += 2
	fmt.Fprintf(x.trace, "%*s%s\n", x.traceDepth, "", strings.TrimSpace(callStackN(depth+2, depth+2)))
	return func() {
		x.traceDepth = odepth
	}
}

// Error is called by the parser on a parse error.
func (x *yyLex) Error(s string) {
	if x.lexStopped {
		x.fatal = true
		return
	}
	// goyacc's only call: say what is wrong in the author's terms.
	if strings.HasPrefix(s, "syntax error") {
		s = x.explainSyntaxError(s)
	}
	// goyacc names a token by its grammar name; these two are spelled.
	s = sealedTokenNames.Replace(s)
	e := Error{
		File:    x.path,
		Line:    x.line,
		Column:  x.col,
		Message: s,
	}
	x.Trace("%s", s)
	x.fatal = true
	x.newlines = false
	x.errors = append(x.errors, e)
}

// codeTag renders a diagnostic code as the prefix it wears in output -- "E1234:
// " for an error, "W9204: " for a warning -- or "" when there is none.  The
// letter comes from the number alone, because the 92xx block is reserved for
// warnings; see diagnostics.go.
func codeTag(code int) string {
	if code == ENone {
		return ""
	}
	return diagName(code) + ": "
}

// CodeTag renders the diagnostic code as a prefix, or "" when there is none
// (goyacc's own syntax errors).  Kept here so every consumer formats it the same
// way -- cmd/elslsim prints file:line itself and would otherwise drop the code.
func (e Error) CodeTag() string {
	return codeTag(e.Code)
}

func (e Error) String() string {
	path := "Line "
	if e.File != "" {
		path = e.File + ":"
	}
	if e.Code == ENone {
		// goyacc's own syntax errors carry no code; see Diagnostic-origins.md.
		return fmt.Sprintf("%s%d:%d %s", path, e.Line, e.Column, e.Message)
	}
	return fmt.Sprintf("%s%d:%d %s%s", path, e.Line, e.Column, e.CodeTag(), e.Message)
}

// Errorf records a diagnostic.  code identifies the ORIGIN -- the place that
// decided to report -- and is unique across the compiler; see
// LOCAL/Diagnostic-origins.md and diagnostics.go.  A helper that reports on its
// caller's behalf takes the code as a parameter rather than naming one itself.
func (yy *yySymType) Errorf(code int, format string, v ...interface{}) {
	// A NEGATIVE code means a wrapper is reporting for its caller: the origin
	// is one stack frame further up.  The stored and printed code is always
	// positive.  This matters for the clash check -- if two callers were given
	// the SAME code by mistake, attributing both to the wrapper's own line
	// would hide it, while attributing them to the callers exposes it.
	depth := 2
	if code < 0 {
		code, depth = -code, 3
	}
	if yy == nil {
		fmt.Fprintf(os.Stdout, "FATAL yy:"+format+"\n", v...)
		return
	}
	if yy.lex == nil {
		fmt.Fprintf(os.Stdout, "FATAL lex:"+format+"\n", v...)
		return
	}
	diagSeen(code, depth)
	yy.lex.fatal = true
	// A node stamped from a $stencil body keeps the STENCIL's position, so N
	// instances report the same file:line:col N times.  Say which stamp this
	// one is -- the position alone cannot (C33).  Appended to the message
	// rather than carried beside it so that every consumer shows it: elslc's
	// comment output and elslsim both print Message and not String().
	yy.lex.errors = append(yy.lex.errors, Error{
		File:    yy.file,
		Line:    yy.line,
		Column:  yy.column,
		Code:    code,
		Message: stencilNoted(fmt.Sprintf(format, v...), yy.scope.stencilInstance()),
	})
}

// Errorf records a diagnostic from the lexer, where there is no yySymType to
// carry the position.  Mirrors yyLex.Warnf.  yyLex.Error survives only because
// goyacc's yyLexer interface requires it.
func (x *yyLex) Errorf(code int, format string, v ...any) {
	depth := 2
	if code < 0 {
		code, depth = -code, 3
	}
	diagSeen(code, depth)
	x.errors = append(x.errors, Error{
		File:    x.path,
		Line:    x.line,
		Column:  x.col,
		Code:    code,
		Message: fmt.Sprintf(format, v...),
	})
	x.fatal = true
	x.newlines = false
}

// Lex returns the next token for the parser, or 0 if EOF is hit, and records
// it for the syntax-error replay (syntaxhint.go).
func (x *yyLex) Lex(yylval *yySymType) int {
	kind := x.lex(yylval)
	x.recordToken(kind, yylval)
	return kind
}

// lex is Lex without the recording.
func (x *yyLex) lex(yylval *yySymType) (kind int) {
	if len(x.errors) >= 8 {
		yylval.lex = x
		yylval.Errorf(E9001, "too many errors")
		x.lexStopped = true
		return 0
	}
	t := x.nextToken()
	if t == nil {
		return 0
	}
	if !x.codeSeen && !internalPath(t.path) {
		x.codeSeen = true
	}
	yylval.lex = x
	yylval.line = t.line
	yylval.column = t.col
	yylval.file = t.path
	// Carried for EVERY token, not just the literals: the parser is where the
	// decision about which symbols may keep a spelling is made, and it can only
	// make it for symbols it can see.  See yySymType.text for the rule.
	yylval.text = t.text
	switch t.kind {
	case bad:
		yylval.Errorf(E9002, "%v", t.err)
		x.lexStopped = true
		return 0
	case integer:
		// SL saturates an integer literal whose magnitude exceeds 0xFFFFFFFF to
		// 0xFFFFFFFF (= -1) rather than wrapping mod 2^32 (explore Round 146:
		// `integer a = 9999999999;` -> -1 in SL).
		yylval.ival = int32(clampUint32(t.i))
		return INTEGER_CONSTANT
	case float:
		// A float literal denotes a float32: SL's compiler emits ldc.r4, so
		// the stored value is the float32 nearest the source text (D46 model;
		// bit-proven via `16777217.0 + 1.0` -> 16777216).  Narrow here so
		// every FloatConstant in the AST is float32-exact.
		yylval.fval = f32Store(t.f)
		return FP_CONSTANT
	case IDENTIFIER:
		yylval.sval = t.s
		return IDENTIFIER
	case MARKED_IDENTIFIER:
		yylval.sval = t.s
		return MARKED_IDENTIFIER
	case MAGIC:
		yylval.sval = t.s
		return MAGIC
	case STRING_CONSTANT:
		yylval.sval = t.s
		return STRING_CONSTANT
	case leftshift:
		return SHIFT_LEFT
	case rightshift:
		return SHIFT_RIGHT
	case boolor:
		return BOOLEAN_OR
	case booland:
		return BOOLEAN_AND
	case le:
		return LEQ
	case ge:
		return GEQ
	case neq:
		return NEQ
	case equal:
		return EQ
	case mask:
		return '#'
	case ';':
		return t.kind
	default:
		return t.kind
	}
}

type part struct {
	s string
	t []*token
}

// getFormatted lexes a formatted string -- `%"..."` (lit false) or the
// backquoted form (lit true), the `%` and the opening quote already consumed --
// and lowers it into the token stream that spells its expansion, via addParts.
// start and startData are nextToken1's capture of where the token began, used
// only under #pragma pretty-print: there the parts are discarded and the whole
// literal is returned as ONE token, which the caller hands to the parser in
// place of the expansion.  See ppWholeLiteral.  Every other mode gets nil back
// and reads the pushed tokens exactly as before.
func (x *yyLex) getFormatted(lit bool, start int, startData []byte) (whole *token) {

	var parts []part
	var errString string
	defer func() {
		if len(x.pushedTokens) != 0 {
			return
		}
		if errString == "" {
			// The scan above found the literal's end -- including a %{...}
			// interpolation holding braces or a nested string -- which is the
			// only reason it runs under --pp at all.  What it BUILT is dropped.
			if whole = x.ppWholeLiteral(start, startData); whole != nil {
				return
			}
			x.addParts(parts)
			return
		}
		t := &token{
			kind: bad,
			err:  errString,
			line: x.line,
			col:  x.col,
			path: x.path,
		}
		if x.lastToken != nil {
			t.line = x.lastToken.line
			t.col = x.lastToken.col
			t.path = x.lastToken.path
		}
		x.pushedTokens = []*token{t}

	}()
	if x.inFormat {
		errString = "format strings do not nest"
		return
	}
	x.inFormat = true
	defer func() { x.inFormat = false }()

	var s strings.Builder
	for {
		b := x.get()
		switch {
		default:
			s.WriteByte(byte(b))
		case b == '\n' && x.lastCR() != crNone:
			// A raw CR inside a literal is a character SL keeps, not a line
			// ending (C56).  Unlike getString this scanner stores the VALUE
			// and not the escaped source form -- StringConstant.String
			// re-escapes a raw newline when it prints -- so the source's own
			// bytes go straight in.
			x.keepLiteralCR(false)
			s.WriteByte('\r')
			if x.lastCR() == crCRLF {
				s.WriteByte('\n')
			}
		case b == 0:
			errString = "unterminated string 1"
			return
		case !lit && b == quote || lit && b == backquote:
			if s.Len() > 0 || len(parts) == 0 {
				parts = append(parts, part{s: s.String()})
			}
			return
		case lit && b == quote:
			s.WriteByte(byte(backslash))
			s.WriteByte(byte(b))
		case lit && b == backslash:
			s.WriteByte(byte(b))
			s.WriteByte(byte(b))
		case !lit && b == backslash:
			if x.pragmas["escapes"] {
				handled, runtimeChar, errs := x.stringEscape(&s)
				if errs != "" {
					errString = errs
					return
				}
				if handled {
					if runtimeChar != 0 {
						if s.Len() > 0 {
							parts = append(parts, part{s: s.String()})
							s.Reset()
						}
						parts = append(parts, x.llCharPart(runtimeChar))
					}
					continue
				}
			}
			s.WriteByte(byte(b))
			b = x.get()
			if b == 0 {
				errString = "unterminated string 2"
				return
			}
			if b == '\n' {
				x.literalLineEnding(&s, true)
				continue
			}
			s.WriteByte(byte(b))
		case b == mod && x.peek() == '{': // } make % happy
			x.get()
			// The interpolation's closing `}` is lexed by nextToken1, which
			// pops x.braces; give it the plain entry it pops.
			x.braces = append(x.braces, false)
			if s.Len() > 0 {
				parts = append(parts, part{s: s.String()})
			}
			s.Reset()
			depth := 1
			var p part
			start := x.i - 2
			startData := x.data
		loop:
			for {
				t := x.nextToken1()
				if t == nil {
					var frag []byte
					if start >= 0 && start <= len(startData) {
						if len(startData) > 0 && len(x.data) > 0 && &startData[0] == &x.data[0] && x.i >= start && x.i <= len(x.data) {
							frag = x.data[start:x.i]
						} else {
							frag = startData[start:]
						}
					}
					errString = fmt.Sprintf("unclosed format string: %q", frag)
					return
				}
				switch t.kind {
				case bad:
					errString = t.err
					return
				case '{':
					depth++
				case '}':
					depth--
					if depth == 0 {
						break loop
					}
				}
				p.t = append(p.t, t)
			}
			if msg := typeNameInSlot(p.t); msg != "" {
				errString = msg
				return
			}
			parts = append(parts, p)
		}
	}
}

// typeNameInSlot reports why the tokens of a `%{...}` slot are not an
// expression, when they are just a type name such as `key` or `float`: a type
// is not a value, and a slot is an expression.  It returns "" otherwise.
//
// Without it the parser reports the slot's expansion, `(string)(key)`, as a
// cast with no operand -- "syntax error: unexpected ')', expecting '('" --
// which never mentions the type or the formatted string.  Only a slot that is
// the type name alone is caught; `%{key + 1}` still reaches the parser, which
// says the same as it would for `key + 1` outside a formatted string.
func typeNameInSlot(toks []*token) string {
	if len(toks) != 1 {
		return ""
	}
	t := toks[0]
	switch t.kind {
	case INTEGER, FLOAT, STRING, LLKEY, LIST, VECTOR, QUATERNION:
	default:
		return ""
	}
	// The spelling the author wrote (`quaternion`), or for a token with no
	// source text -- one a macro produced -- the type's canonical name.
	name := t.text
	if name == "" {
		name = keyWordName[KeyWord(t.kind)]
	}
	return fmt.Sprintf("%s is a type, not a value: a formatted string %%{...} takes an expression", name)
}

func (x *yyLex) addParts(parts []part) {
	// last is used to fill in file location for inserted tokens.
	last := x.lastToken
	if last == nil {
		last = &token{col: x.col, line: x.line, path: x.path}
	}

	newKind := func(kind int) *token {
		return &token{kind: kind, col: last.col, line: last.line, path: last.path}
	}

	newString := func(s string) *token {
		t := newKind(STRING_CONSTANT)
		t.s = s
		return t
	}

	var pushed []*token
	defer func() {
		x.pushedTokens = pushed
	}()
	addToken := func(t *token) {
		pushed = append(pushed, t)
		last = t
	}

	// Need to do this here otherwise down below we will elide empty strings
	if len(parts) == 1 && len(parts[0].t) == 0 {
		addToken(newString(parts[0].s))
		return
	}

	needPlus := false
	if len(parts) > 1 {
		addToken(newKind(openp))
	}
	for _, p := range parts {
		if needPlus {
			addToken(newKind(plus))
		}
		if p.s != "" {
			addToken(newString(p.s))
			needPlus = true
		} else if len(p.t) == 0 {
			needPlus = false
		} else {
			addToken(newKind(STRING))
			addToken(newKind(openp))
			for _, t := range p.t {
				addToken(t)
			}
			addToken(newKind(closep))
			needPlus = true
		}
	}
	if len(parts) > 1 {
		addToken(newKind(closep))
	}
}

func (x *yyLex) eatSpace() {
	defer func() {
		if r := recover(); r != nil {
			return
		}
	}()
	for {
		b := x.peek()
		if b != ' ' && b != '\t' {
			return
		}
		x.get()
	}
}

// syncCol recomputes x.col from x.i, for a reader that has jumped over a run of
// bytes instead of calling get() for each of them.  A column is the number of
// bytes of the current line already consumed -- the 0-based column of the next
// character -- which is the invariant _get maintains one byte at a time and
// what a token's reported position is taken from.  It degrades correctly with
// no newline in the buffer yet, where LastIndexByte returns -1 and the
// expression is x.i.
//
// The trailing minus one is the whole of U19 and U21: a search that COUNTS the
// newline it finds -- findCol, which both bugs used and which no longer exists
// -- answers one more than the column on every line of a file but the first,
// which is why both looked right in the probe everybody writes.
//
// A bulk move used to reset x.col from the WHOLE buffer, which is the column at
// EOF -- 1 for any file ending in a newline -- so every diagnostic on a line
// following a comment came out short by the width of everything before it on
// that line (U19).
func (x *yyLex) syncCol() {
	x.col = x.i - bytes.LastIndexByte(x.data[:x.i], '\n') - 1
}

// returns everthing up to s and then moves the pointer past s.
func (x *yyLex) eatTo(s string) (string, bool) {
	start := x.i
	i := bytes.Index(x.data[x.i:], []byte(s))
	if i < 0 {
		r := x.data[x.i:]
		x.line += bytes.Count(x.data[:x.i], []byte{'\n'})
		x.i = len(x.data)
		x.syncCol()
		return string(r), false
	}
	x.line += bytes.Count(x.data[start:x.i+i], []byte{'\n'})
	x.i += i
	r := string(x.data[start:x.i])
	for range []byte(s) {
		x.get()
	}
	x.syncCol()
	return r, true
}

// peek returns the next character without consuming it.  It is get-then-unget,
// which is only non-destructive because _get advances by exactly one byte per
// character; see NormalizeLineEndings.
// sealedTokenNames respells the `${ }$` tokens in goyacc's syntax errors.
var sealedTokenNames = strings.NewReplacer("SEALED_OPEN", "`${`", "SEALED_CLOSE", "`}$`")

// closeBrace lexes a `}`, which closes the innermost open brace.  When that
// brace was a `${`, the `}` must be followed by `$`, and the two are one
// SEALED_CLOSE token.  When it was a plain `{`, a `$` that follows is NOT
// consumed: `}$switch`, `}$const` and `}${` are a `}` and then whatever the
// `$` starts.  That is the whole reason the lexer tracks the braces -- with no
// stack, `}$` would have to mean the same thing everywhere, and it would
// swallow the `$` of a keyword written against a closing brace.
//
// Two mistakes are refused here rather than left to the parser, whose message
// would be a bare syntax error: a `${` block closed by a plain `}`, and a `}$`
// that closes a plain block (or none).  The second is recognized only when the
// `$` cannot begin anything else -- it is followed by neither a name, nor `{`
// (a `${`), nor `(` (a `$(`) -- and never inside a format string, where the
// `}` of a `%{...}` may be followed by a literal `$`.
func (x *yyLex) closeBrace() *token {
	sealed := false
	if n := len(x.braces); n > 0 {
		sealed = x.braces[n-1]
		x.braces = x.braces[:n-1]
	}
	// The next byte is read in place rather than with peek: a peek at a
	// newline moves the column the parser's own syntax errors report.
	dollar := x.i < len(x.data) && x.data[x.i] == '$'
	if sealed {
		if dollar {
			x.get()
			return &token{kind: SEALED_CLOSE}
		}
		return &token{kind: bad, err: "a block opened with `${` must be closed with `}$`, not `}`"}
	}
	if dollar && !x.inFormat && !x.standard() {
		c := 0
		if x.i+1 < len(x.data) {
			c = int(x.data[x.i+1])
		}
		if c == 0 || (bTypes[c]&isMiddle) == 0 && c != '{' && c != '(' {
			return &token{kind: bad, err: "`}$` closes a block opened with `${`, and no `${` block is open here"}
		}
	}
	return &token{kind: '}'}
}

func (x *yyLex) peek() int {
	b := x.get()
	if b != 0 {
		x.unget()
	}
	return b
}

func (x *yyLex) last() int {
	if x.i > 1 {
		return int(x.data[x.i-2])
	}
	return 0
}

func (x *yyLex) get() (r int) {
	if x.mode&ifToss == 0 {
		return x._get()
	}
	// While tossing an inactive #if region we skip everything up to the next
	// directive, which is a '#' at the start of a line.  Track whether we are
	// at the beginning of a line rather than peeking one character past each
	// newline: the old look-ahead consumed the byte after every '\n', so a
	// blank line right before a directive swallowed that directive's '#' and
	// the toss ran on past it (dropping a nested #if but honoring its #endif,
	// which then closed the wrong region).
	//
	// A '#' inside a comment is not a directive, here any more than in active
	// text (CodeReview G3.13): an `#endif` on its own line inside /* */ used to
	// end the region early.  So block and line comments are skipped, and so
	// are string and character literals, so that a "/*" or "//" inside one
	// does not open a comment.  A character literal cannot span a line, so a
	// stray apostrophe stops at the newline rather than hiding the rest of
	// the region.
	atBOL := true
	var quote int
	for {
		b := x._get()
		if b == 0 {
			return 0
		}
		if quote != 0 {
			switch {
			case b == '\\':
				if x._get() == 0 {
					return 0
				}
			case b == quote:
				quote = 0
			case b == '\n' && quote == '\'':
				quote = 0
				atBOL = true
			}
			continue
		}
		switch b {
		case '\n':
			atBOL = true
		case '#':
			if atBOL {
				return '#'
			}
		case '/':
			atBOL = false
			switch x._get() {
			case 0:
				return 0
			case '*':
				if !x.tossBlockComment() {
					return 0
				}
			case '/':
				for {
					c := x._get()
					if c == 0 {
						return 0
					}
					if c == '\n' {
						atBOL = true
						break
					}
				}
			default:
				x.unget()
			}
		case '"', '\'':
			atBOL = false
			quote = b
		default:
			atBOL = false
		}
	}
}

// tossBlockComment skips the rest of a /* */ comment in an inactive #if
// region, returning false at the end of the input.
func (x *yyLex) tossBlockComment() bool {
	for {
		switch x._get() {
		case 0:
			return false
		case '*':
			if x.peekRaw() == '/' {
				x._get()
				return true
			}
		}
	}
}

// peekRaw is peek without the #if toss filter.
func (x *yyLex) peekRaw() int {
	b := x._get()
	if b != 0 {
		x.unget()
	}
	return b
}

// settle advances past any input frames that have been fully consumed so that
// x.line/x.col/x.path reflect the frame the next character actually comes from.
// It returns false only at the true end of all input.
//
// This matters because nextToken records a token's position before reading its
// first character: without settling first, a token whose first character is the
// first character of a freshly entered frame -- most importantly the user's
// script, entered once the internal constant imports are exhausted -- would
// inherit the previous (import) frame's line number.  Settling before the
// capture lets the user's script be numbered from its own start (line 1)
// instead of continuing the imports' accumulated line count.
func (x *yyLex) settle() bool {
	for x.i >= len(x.data) {
		for x.pop != nil {
			x.pop()
		}
		if len(x.stack) == 0 {
			return false
		}
		x.input = x.stack[len(x.stack)-1]
		x.stack = x.stack[:len(x.stack)-1]
		if len(x.stack) == 0 {
			x.initialized = true
		}
	}
	return true
}

func (x *yyLex) _get() int {
	if !x.settle() {
		return 0
	}
	// One byte in, one byte forward -- see NormalizeLineEndings, which has
	// already turned every CRLF and every lone CR in x.data into a single '\n'.
	// _get must keep that property: unget steps back exactly one byte, so any
	// character that consumed two would make peek() move the cursor and every
	// reader that slices x.data between two positions would pick up the extra
	// byte.  That was C54.
	b := x.data[x.i]
	// x.col is the column b sits in -- see syncCol -- so keep it before the
	// byte moves it on.  uncountLoneCR is the only reader, and only in the
	// instant after the get() that returned the byte.
	x.prevcol = x.col
	if b == '\n' {
		x.line++
		x.col = 0
	} else {
		x.col++
	}
	x.i++
	return int(b)
}

func (x *yyLex) unget() {
	if x.i == 0 {
		return
	}
	x.i--
	if x.data[x.i] == '\n' {
		x.line--
		x.col = 1
	}
	x.col--
}

func (x *yyLex) nextToken() (t *token) {
	// Just return tokens from the #repeat block after seeing #endrepeat
	if x.repuse {
		// We finished the last repeat.
		if x.repcnt == 0 {
			x.repuse = false
			t = x.replast
			x.replast = nil
			return t
		}

		// We finished the current repeat
		if x.repdex >= len(x.repeat) {
			x.repdex = 0
			x.repcnt--
			return x.nextToken()
		}

		x.repdex++
		return x.repeat[x.repdex-1]
	}

	// If we finished our repeat then return the token that #endrepeat
	// ate up.
	if t = x.replast; t != nil {
		x.replast = nil
		return t
	}

	for {
		t = x.nextToken1()
		if x.repcnt == 0 {
			return t
		}
		// x.repuse is set if the token we were given is the first
		// token following the #endrepeat (it could be nil)

		if x.repuse {
			// Ignore an empty repeat
			if len(x.repeat) == 0 {
				x.repcnt = 0
				x.repuse = false
				return t
			}
			x.replast = t
			// Recurse so we start pulling from x.repeat
			return x.nextToken()
		}
		if t == nil {
			x.Errorf(E6001, "#repeat missing #endrepeat")
			return nil
		}
		x.repeat = append(x.repeat, t)
	}
}

// trackStencil watches the produced token stream for a $stencil body so the
// '.' case in nextToken1 knows when `.Name` is a marked identifier.  It runs
// at token-production time (not at parser-consumption time) because that is
// when the '.' classification decision is made; #repeat replay re-delivers
// already-classified tokens, so production-time counting stays consistent.
func (x *yyLex) trackStencil(kind int) {
	switch kind {
	case STENCIL:
		x.stencilPending = true
	case '{', SEALED_OPEN:
		if x.stencilPending {
			x.stencilPending = false
			x.stencilDepth = 1
		} else if x.stencilDepth > 0 {
			x.stencilDepth++
		}
	case '}', SEALED_CLOSE:
		if x.stencilDepth > 0 {
			x.stencilDepth--
		}
	case ';':
		// A ';' before the body's '{' means the $stencil was not followed
		// by a body (malformed source); don't let the pending flag turn a
		// later unrelated '{' into a phantom stencil body.
		x.stencilPending = false
	}
}

func (x *yyLex) nextToken1() (t *token) {
	defer func() {
		if t != nil {
			x.lastToken = t
			x.trackStencil(t.kind)
		}
	}()
	line, col := 0, 0
	if len(x.pushedTokens) > 0 {
		t := x.pushedTokens[0]
		x.pushedTokens = x.pushedTokens[1:]
		// Marked here rather than where the slice is filled so that EVERY
		// producer is covered by the one line that hands the token out.
		t.synth = true
		return t
	}
	// start is the index of the token's first byte and startData is the buffer
	// it indexes, both re-taken at the top of every loop pass (see below).
	start, startData := 0, []byte(nil)
	defer func() {
		x.lastToken = t
		if t != nil {
			t.line = line
			t.col = col
			t.path = x.path
			t.setSourceText(x, start, startData)
			x.debugf("--Token: %v\n", t)
		}
	}()
	for {
		x.settle()
		line, col = x.line, x.col
		// Alongside the position, and for the same reason: settle has just
		// made x.data/x.i the frame the next character actually comes from,
		// and a pass that consumed no token (a comment, a #directive, a
		// #define that switched inputs) comes back here to re-take both.
		start, startData = x.i, x.data
		switch b := x.get(); b {
		case '\n':
			// Compress multiple newlines into a single newline
			// when we are passing newlines back
			if x.newlines && x.lastToken.kind != '\n' {
				return &token{kind: b}
			}
			continue
		case ' ', '\t':
			continue
		case 0:
			return nil
		case divide:
			switch x.peek() {
			case divide:
				x.get()
				// Look for "//@" at the start of a line.
				// If // was at the start of the line then the
				// current column must be 2.
				if x.col != 2 || x.peek() != '@' || x.standard() {
					x.eatTo("\n")
					if x.newlines {
						// don't eat the newline when
						// we are returning them
						x.unget()
					}
					continue
				}
				x.unget()
				x.unget()
				c, _ := x.eatTo("\n")
				return &token{kind: MAGIC, s: c}
			case '*':
				x.get()
				_, ok := x.eatTo("*/")
				if !ok {
					return &token{kind: bad, err: "missing closing */"}
				}
				continue
			case eq:
				x.get()
				return &token{kind: DIV_ASSIGN}
			default:
				return &token{kind: b}
			}
		case ',':
			// We cheat for lists, looking forward to see if the
			// next non-whitepaces is a ']' or not.
			for {
				x.eatSpace()
				if x.peek() != '\n' {
					break
				}
				x.get()
			}
			if x.peek() == ']' {
				// A trailing comma, `[1, 2,]`, is an eLSL extension: SL
				// refuses it with a syntax error (measured 2026-12-13).
				if x.standard() {
					return &token{kind: bad, err: "trailing comma in a list not allowed in standard mode"}
				}
				b = x.get()
			}
			return &token{kind: b}
		case '{':
			x.braces = append(x.braces, false)
			return &token{kind: b}
		case '}':
			return x.closeBrace()
		case '[', ']', ';', '@', '?':
			return &token{kind: b}
		case ':':
			if x.peek() == '=' {
				if x.standard() {
					x.get()
					return &token{kind: bad, err: ":= not allowed in standard mode"}
				}
				x.get()
				return &token{kind: VAR_ASSIGN}
			}
			return &token{kind: b}
		case openp, closep, invert:
			return &token{kind: b}
		case mask:
			// Process lines that start with # internally.
			if p := x.last(); p == 0 || p == '\n' {
				if x.standard() {
					x.cppLine()
					return &token{kind: bad, err: "# directives not allowed in standard mode"}
				}
				x.cpp()
				continue
			}
			if x.standard() {
				return &token{kind: bad, err: "# operator not allowed in standard mode"}
			}
			return &token{kind: b}
		case xor:
			switch x.peek() {
			case eq:
				x.get()
				return &token{kind: XOR_ASSIGN}
			default:
				return &token{kind: b}
			}
		case mult:
			switch x.peek() {
			case eq:
				x.get()
				return &token{kind: MUL_ASSIGN}
			default:
				return &token{kind: b}
			}
		case mod:
			switch x.peek() {
			case eq:
				x.get()
				return &token{kind: MOD_ASSIGN}
			case backquote:
				if x.standard() {
					return &token{kind: bad, err: "formatted strings not allowed in standard mode"}
				}
				x.get()
				if t := x.getFormatted(true, start, startData); t != nil {
					return t
				}
				return x.nextToken1()
			case quote:
				if x.standard() {
					return &token{kind: bad, err: "formatted strings not allowed in standard mode"}
				}
				x.get()
				if t := x.getFormatted(false, start, startData); t != nil {
					return t
				}
				return x.nextToken1()
			default:
				return &token{kind: b}
			}
		case plus:
			switch x.peek() {
			case plus:
				x.get()
				return &token{kind: INC_OP}
			case eq:
				x.get()
				return &token{kind: ADD_ASSIGN}
			default:
				return &token{kind: b}
			}
		case minus:
			switch x.peek() {
			case minus:
				x.get()
				return &token{kind: DEC_OP}
			case eq:
				x.get()
				return &token{kind: SUB_ASSIGN}
			default:
				return &token{kind: b}
			}
		case or:
			switch x.peek() {
			case b:
				x.get()
				return &token{kind: b + 0x100}
			case eq:
				x.get()
				return &token{kind: OR_ASSIGN}
			}
			return &token{kind: b}
		case and:
			switch x.peek() {
			case b:
				x.get()
				return &token{kind: b + 0x100}
			case eq:
				x.get()
				return &token{kind: AND_ASSIGN}
			}
			return &token{kind: b}
		case lt, gt:
			switch x.peek() {
			case b:
				x.get()
				if x.peek() != eq {
					return &token{kind: b + 0x100}
				}
				x.get()
				if b == lt {
					return &token{kind: LSHIFT_ASSIGN}
				}
				return &token{kind: RSHIFT_ASSIGN}
			case eq:
				x.get()
				return &token{kind: b + 0x200}
			}
			return &token{kind: b}
		case not:
			if x.peek() == eq {
				x.get()
				return &token{kind: neq}
			}
			return &token{kind: b}
		case eq:
			if x.peek() == b {
				x.get()
				return &token{kind: b + 0x100}
			}
			return &token{kind: b}
		case '0':
			switch c := x.peek(); c {
			case 'x', 'X':
				x.get()
				return x.getHex()
			case 'o', 'O':
				x.get()
				if x.standard() {
					return &token{kind: bad, err: "octal literals not allowed in standard mode"}
				}
				return x.getOctal()
			case 'b', 'B':
				x.get()
				if x.standard() {
					return &token{kind: bad, err: "binary literals not allowed in standard mode"}
				}
				return x.getBinary()
			default:
				x.unget()
				return x.getNumber()
			}
		case '.':
			if c := x.peek(); c >= '0' && c <= '9' {
				x.unget()
				return x.getNumber()
			}
			// Inside a $stencil declaration -- the formals after the
			// keyword and the whole body -- `.Name` is a marked
			// identifier (a per-instance member; see
			// Documentation/Stencil-Design.md).  Only when the '.' is
			// not glued to a preceding identifier or ']' -- `v.x` and
			// `arr[0].y` keep their PERIOD reading (component / field
			// access) even inside a stencil body.  A ')' does NOT glue:
			// no valid construct puts PERIOD after one, and a cast
			// followed by a member reference (`(string).x`) must stay a
			// marked identifier.  `$` is not allowed after the marker
			// ($keywords are never members).
			if (x.stencilDepth > 0 || x.stencilPending) && (bTypes[x.peek()]&isStarting) != 0 && x.peek() != '$' {
				if p := x.last() & 0xff; (bTypes[p]&isMiddle) == 0 && p != ']' {
					start := x.i
					for (bTypes[x.peek()] & isMiddle) != 0 {
						x.get()
					}
					return &token{kind: MARKED_IDENTIFIER, s: "." + string(x.data[start:x.i])}
				}
			}
			return &token{kind: PERIOD}
		case '1', '2', '3', '4', '5', '6', '7', '8', '9':
			x.unget()
			return x.getNumber()
		case quote:
			if t := x.getString(start, startData); t != nil {
				return t
			}
			// A tab/CR escape lowered the literal into pushed tokens.
			return x.nextToken1()
		case squote:
			if x.standard() {
				return &token{kind: bad, err: "character literals not allowed in standard mode"}
			}
			return x.getChar()
		case backquote:
			if x.standard() {
				return &token{kind: bad, err: "backtick strings not allowed in standard mode"}
			}
			return x.getStringLit()
		default:
			if (bTypes[b] & isStarting) != 0 {
				if t := x.getIdentifier(); t != nil {
					return t
				}
				continue
			}
			if b >= 0x80 {
				return &token{kind: bad, err: "a non-ASCII character can only appear in a string or a comment"}
			}
			return &token{kind: bad, err: fmt.Sprintf("unexpected character %q: it can only appear in a string or a comment", rune(b))}
		}
	}
}

func (x *yyLex) getHex() *token {
	var v int
	digits := 0
	for {
		b := x.get()
		switch {
		case b == '_':
			if x.standard() {
				x.unget()
				if digits == 0 {
					return &token{kind: bad, err: "invalid hex literal"}
				}
				return &token{kind: integer, i: v}
			}
		case b == 0:
			if digits == 0 {
				return &token{kind: bad, err: "invalid hex literal"}
			}
			return &token{kind: integer, i: v}
		case b >= '0' && b <= '9':
			v = clampUint32((v << 4) | int(b-'0'))
			digits++
		case b >= 'a' && b <= 'f':
			v = clampUint32((v << 4) | int(10+b-'a'))
			digits++
		case b >= 'A' && b <= 'F':
			v = clampUint32((v << 4) | int(10+b-'A'))
			digits++
		case bTypes[b]&isStarting != 0:
			return &token{kind: bad, err: fmt.Sprintf("invalid hex digit: %c", b)}

		default:
			x.unget()
			if digits == 0 {
				return &token{kind: bad, err: "invalid hex literal"}
			}
			return &token{kind: integer, i: v}
		}
	}
}

func (x *yyLex) getOctal() *token {
	var v int
	digits := 0
	for {
		b := x.get()
		switch {
		case b == '_':
		case b == 0:
			if digits == 0 {
				return &token{kind: bad, err: "invalid octal literal"}
			}
			return &token{kind: integer, i: v}
		case b >= '0' && b <= '7':
			v = clampUint32(v<<3 + int(b-'0'))
			digits++
		case b == '8' || b == '9' || bTypes[b]&isStarting != 0:
			return &token{kind: bad, err: fmt.Sprintf("invalid octal digit: %c", b)}
		default:
			x.unget()
			if digits == 0 {
				return &token{kind: bad, err: "invalid octal literal"}
			}
			return &token{kind: integer, i: v}
		}
	}
}

func (x *yyLex) getBinary() *token {
	var v int
	digits := 0
	for {
		b := x.get()
		switch {
		case b == '_':
		case b == 0:
			if digits == 0 {
				return &token{kind: bad, err: "invalid binary literal"}
			}
			return &token{kind: integer, i: v}
		case b == '0':
			v = clampUint32(v << 1)
			digits++
		case b == '1':
			v = clampUint32(v<<1 + 1)
			digits++
		case b >= '2' && b <= '9' || bTypes[b]&isStarting != 0:
			return &token{kind: bad, err: fmt.Sprintf("invalid binary digit: %c", b)}
		default:
			x.unget()
			if digits == 0 {
				return &token{kind: bad, err: "invalid binary literal"}
			}
			return &token{kind: integer, i: v}
		}
	}
}

func (x *yyLex) getNumber() *token {
	var v int // integer-token value, saturated to 0xFFFFFFFF
	var buf []byte
	for {
		b := x.get()
		switch {
		case b == '_':
			if x.standard() {
				x.unget()
				return &token{kind: integer, i: v}
			}
		case b == 0:
			return &token{kind: integer, i: v}
		case b >= '0' && b <= '9':
			// Saturate the integer accumulator at 0xFFFFFFFF as we go: SL parses
			// an integer literal as a 32-bit value and clamps any larger
			// magnitude to 0xFFFFFFFF (= -1 signed).  Accumulating raw in a Go
			// int overflowed int64 for a >=19-digit literal and wrapped -- e.g.
			// 18446744073709551616 (2^64) wrapped to 0, which the consumption-
			// point clamp then left as 0 instead of -1.  The raw decimal digits
			// are buffered separately for getFloat so float literals parse with
			// exact IEEE-754 rounding via strconv.ParseFloat.
			v = clampUint32(v*10 + int(b-'0'))
			buf = append(buf, byte(b))
		case b == '.':
			buf = append(buf, '.')
			return x.getFloat(buf)
		case b == 'e' || b == 'E':
			x.unget()
			return x.getFloat(buf)
		case bTypes[b]&isStarting != 0:
			return &token{kind: bad, err: fmt.Sprintf("invalid digit: %c", b)}
		default:
			x.unget()
			return &token{kind: integer, i: v}
		}
	}
}

func parseFloatToken(buf []byte) *token {
	f, err := strconv.ParseFloat(string(buf), 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return &token{kind: bad, err: fmt.Sprintf("invalid float literal: %s", string(buf))}
	}
	return &token{kind: float, f: f}
}

// floatSuffixOK reports whether buf, the float literal scanned so far, has the
// shape `digits.digits` that SL lets an f or F follow.  getFloat reaches its
// suffix case only before any exponent (an exponent is consumed by its own
// loop), so the exponent needs no check here.
func floatSuffixOK(buf []byte) bool {
	dot := bytes.IndexByte(buf, '.')
	return dot > 0 && dot < len(buf)-1
}

func (x *yyLex) getFloat(buf []byte) *token {
	for {
		b := x.get()
		switch {
		case b == 0:
			return parseFloatToken(buf)
		case b == '_':
			if x.standard() {
				x.unget()
				return parseFloatToken(buf)
			}
		case b >= '0' && b <= '9':
			buf = append(buf, byte(b))
		case (b == 'f' || b == 'F') && floatSuffixOK(buf):
			// SL accepts a trailing f or F on `digits.digits` (`1.0f`,
			// `2.5F`; measured, C118) and the value is the same as without
			// it.  Nothing else is accepted: the other places a C lexer
			// would take the suffix -- `1f`, `1.f`, `.5f`, `1e3f` -- were
			// not measured, so they stay errors.  The suffix ends the
			// literal; a letter or digit after it is the same error as one
			// after any other literal.
			if c := x.peek(); bTypes[c]&(isStarting|isMiddle) != 0 {
				return &token{kind: bad, err: fmt.Sprintf("invalid digit: %c", c)}
			}
			return parseFloatToken(buf)
		case b == 'e' || b == 'E':
			buf = append(buf, 'e')
			b := x.peek()
			switch b {
			case '-', '+':
				buf = append(buf, byte(b))
				x.get()
			}
			expDigits := 0
			for {
				b := x.get()
				if bTypes[b]&isStarting != 0 {
					return &token{kind: bad, err: fmt.Sprintf("invalid digit: %c", b)}
				}
				if b < '0' || b > '9' {
					if b != 0 {
						x.unget()
					}
					if expDigits == 0 {
						return &token{kind: bad, err: "invalid float exponent"}
					}
					return parseFloatToken(buf)
				}
				buf = append(buf, byte(b))
				expDigits++
			}
		case bTypes[b]&isStarting != 0:
			return &token{kind: bad, err: fmt.Sprintf("invalid digit: %c", b)}

		default:
			x.unget()
			return parseFloatToken(buf)
		}
	}
}

func (x *yyLex) getChar() *token {
	var s strings.Builder
	for {
		b := x.get()
		switch {
		case b == 0:
			return &token{kind: bad, err: "unterminated character constant"}
		case b == squote:
			v := s.String()
			if len(v) == 0 {
				return &token{kind: bad, err: "empty character constant"}
			}
			var i int
			var r rune
			for i, r = range v {
				if i != 0 {
					return &token{kind: bad, err: "invalid character constant"}
				}
			}
			return &token{kind: integer, i: int(r)}
		case b == backslash:
			b = x.get()
			if b == 0 {
				return &token{kind: bad, err: "unterminated character constant"}
			}
			switch b {
			case 't':
				s.WriteByte('\t')
			case 'n':
				s.WriteByte('\n')
			case squote, backslash:
				s.WriteByte(byte(b))
			default:
				s.WriteByte(byte(b))
			}
			continue
		case b == '\n' && x.lastCR() != crNone:
			// '<CR>' is 13, not 10, and '<CR><LF>' is two characters and
			// therefore the error below -- the same C56 reading as a string
			// literal, since the line ending never got here on its own.
			x.uncountLoneCR()
			s.WriteByte('\r')
			if x.lastCR() == crCRLF {
				s.WriteByte('\n')
			}
			continue
		}
		s.WriteByte(byte(b))
	}
}

// stringEscape handles the #pragma escapes numeric escapes at a point where
// the lexer has just consumed a backslash inside a "..." string: \NNN (three
// octal digits), \xNN, \uNNNN, and \UNNNNNNNN, each with a strict digit
// count, naming a Unicode code point.  It appends the code point to s in the
// token's escaped-source form and reports handled=true.  A backslash before
// anything else reports handled=false, leaving the standard LSL behavior to
// the caller.  errs is non-empty for a malformed or unrepresentable escape.
func (x *yyLex) stringEscape(s *strings.Builder) (handled bool, runtimeChar rune, errs string) {
	var digits, base int
	var intro string
	switch b := x.peek(); {
	case b >= '0' && b <= '7':
		digits, base, intro = 3, 8, "\\NNN"
	case b == 'x':
		x.get()
		digits, base, intro = 2, 16, "\\x"
	case b == 'u':
		x.get()
		digits, base, intro = 4, 16, "\\u"
	case b == 'U':
		x.get()
		digits, base, intro = 8, 16, "\\U"
	default:
		return false, 0, ""
	}
	v := 0
	for i := 0; i < digits; i++ {
		d := digitVal(x.peek())
		if d < 0 || d >= base {
			return true, 0, fmt.Sprintf("%s escape needs exactly %d base-%d digits", intro, digits, base)
		}
		x.get()
		v = v*base + d
	}
	r := rune(v)
	switch {
	case r == 0:
		return true, 0, "escape yields NUL (U+0000), which an LSL string cannot hold"
	case r == '\t' || r == '\r':
		// See stringLiteralSafe: a tab has no literal spelling that reaches SL
		// intact, and a CR has only the raw byte, which elslc declines to
		// write on the author's behalf.  Either way the value is fine at
		// runtime, so signal the caller to lower the literal into a
		// concatenation with llChar(r).
		return true, r, ""
	case r >= 0xD800 && r <= 0xDFFF:
		return true, 0, fmt.Sprintf("U+%04X is a UTF-16 surrogate, not a character", v)
	case r > 0x10FFFF:
		return true, 0, fmt.Sprintf("U+%X is beyond the last Unicode code point U+10FFFF", v)
	}
	// Store in the token's escaped-source form so emission and re-parsing
	// round-trip: newline, quote, and backslash need their escapes; anything
	// else is stored (and later emitted) as raw UTF-8, which both elslc
	// and the SL compiler accept.
	switch r {
	case '\n':
		s.WriteString("\\n")
	case '"':
		s.WriteString("\\\"")
	case '\\':
		s.WriteString("\\\\")
	default:
		s.WriteRune(r)
	}
	return true, 0, ""
}

// digitVal returns the value of a hex digit, or -1.
func digitVal(b int) int {
	switch {
	case b >= '0' && b <= '9':
		return b - '0'
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10
	}
	return -1
}

// llCharPart is a formatted-string part whose tokens spell llChar(r), for
// escape characters that no LSL string literal can carry (tab, CR).
func (x *yyLex) llCharPart(r rune) part {
	tok := func(kind int) *token {
		return &token{kind: kind, col: x.col, line: x.line, path: x.path}
	}
	name := tok(IDENTIFIER)
	name.s = "llChar"
	num := tok(integer)
	num.i = int(r)
	return part{t: []*token{name, tok(openp), num, tok(closep)}}
}

// getString lexes a "..." string.  Under #pragma escapes a literal containing
// a tab or CR ESCAPE does not stay a single literal (see stringLiteralSafe); it
// is lowered into a parenthesized concatenation with llChar(...) pieces via the
// formatted-string part machinery, in which case getString returns nil after
// pushing the tokens and the caller re-enters the token loop.  A RAW CR is a
// different matter: it stays in the literal, as the byte the source held, which
// is what SL does with it (C56, literalLineEnding).
//
// Under #pragma pretty-print the lowering does not happen: start and startData
// are nextToken1's capture of where the token began, and the literal comes back
// whole, escape and all.  See ppWholeLiteral.
func (x *yyLex) getString(start int, startData []byte) *token {
	var s strings.Builder
	var parts []part
	for {
		b := x.get()
		switch {
		case b == 0:
			return &token{kind: bad, err: "unterminated string"}
		case b == quote:
			if parts == nil {
				return &token{kind: STRING_CONSTANT, s: s.String()}
			}
			// A tab/CR escape asked for an llChar part.  Under --pp the
			// literal stays a literal instead; the parts are dropped.
			if t := x.ppWholeLiteral(start, startData); t != nil {
				return t
			}
			if s.Len() > 0 {
				parts = append(parts, part{s: s.String()})
			}
			x.addParts(parts)
			return nil
		case b == backslash:
			if x.pragmas["escapes"] {
				handled, runtimeChar, errs := x.stringEscape(&s)
				if errs != "" {
					return &token{kind: bad, err: errs}
				}
				if handled {
					if runtimeChar != 0 {
						if s.Len() > 0 {
							parts = append(parts, part{s: s.String()})
							s.Reset()
						}
						parts = append(parts, x.llCharPart(runtimeChar))
					}
					continue
				}
			}
			s.WriteByte(byte(b))
			b = x.get()
			if b == 0 {
				return &token{kind: bad, err: "unterminated string"}
			}
			if b == '\n' {
				x.literalLineEnding(&s, true)
				continue
			}
			x.noteControlByte(b, true)
		case b == '\t':
			s.WriteByte(byte(backslash))
			b = 't'
		case b == '\n':
			x.literalLineEnding(&s, false)
			continue
		default:
			x.noteControlByte(b, false)
		}
		s.WriteByte(byte(b))
	}
}

func (x *yyLex) getStringLit() *token {
	var s strings.Builder
	for {
		b := x.get()
		switch b {
		case 0:
			return &token{kind: bad, err: "unterminated string"}
		case backquote:
			return &token{kind: STRING_CONSTANT, s: s.String()}
		case backslash, quote:
			s.WriteByte(backslash)
		case '\n':
			x.literalLineEnding(&s, false)
			continue
		case '\t':
			s.WriteByte(backslash)
			b = 't'
		default:
			x.noteControlByte(b, false)
		}
		s.WriteByte(byte(b))
	}
}

func (x *yyLex) getIdentifier() *token {
	start := x.i - 1
	if x.data[start] == '$' {
		if x.standard() {
			for (bTypes[x.peek()] & isMiddle) != 0 {
				x.get()
			}
			return &token{kind: bad, err: "$ keywords not allowed in standard mode"}
		}
		if x.peek() == '(' {
			x.get()
			return &token{kind: L2R}
		}
		if x.peek() == '{' {
			// `${` opens a block the optimizer leaves alone; see Sealed.
			x.get()
			x.braces = append(x.braces, true)
			return &token{kind: SEALED_OPEN}
		}
	}

	for (bTypes[x.peek()] & isMiddle) != 0 {
		x.get()
	}
	if x.i < len(x.data) && x.data[x.i] == '\n' {
		x.col = 0
	}
	s := string(x.data[start:x.i])
	if line, ok := x.defines[s]; ok && !x.expandingDefine(s) {
		x.notePP(ppDefine)
		x.pushImport("#"+s, line)
		return nil
	}
	// The two non-finite float constants.  Neither is a keyword: each stands
	// where a float literal stands, so each is answered with the token a float
	// literal produces rather than with a grammar rule of its own.  Standard
	// mode never reaches here -- the '$' was refused at the top of this
	// function -- so no mode test is needed.  See nonfinite.go.
	switch s {
	case infKeyword:
		return &token{kind: float, f: math.Inf(1)}
	case nanKeyword:
		return x.nanToken()
	}

	t := &token{s: s, kind: x.identifiers[s]}
	if t.kind == 0 {
		if s[0] == '$' {
			return &token{kind: bad, err: "invalid special keyword"}
		}
		t.kind = IDENTIFIER
	}
	if x.standard() {
		switch t.kind {
		case LINE, PATH, DATE:
			t.kind = IDENTIFIER
		}
		// `goto` is an eLSL spelling of `jump`.  Both lex to JUMP, so the
		// grammar cannot tell them apart -- the spelling has to be refused
		// here.  Every other standard-mode restriction lives in grammar.y.
		if s == "goto" {
			return &token{kind: bad, err: "goto not allowed in standard mode (use jump)"}
		}
	}
	return t
}

// recordInclude notes a file pulled in by #include/#import so callers (via
// Result.Includes) can watch it for changes.  The path is made absolute so a
// consumer with a different working directory still resolves it, and repeats
// (a header guarded against multiple inclusion is opened once per #include) are
// collapsed to a single first-seen entry.
func (x *yyLex) recordInclude(path string) {
	if abs, err := x.absPath(path); err == nil {
		path = abs
	}
	if x.included[path] {
		return
	}
	x.included[path] = true
	x.includes = append(x.includes, path)
}

// readFile reads a file the source names, from x.files when the caller gave
// one and from the local file system otherwise.
func (x *yyLex) readFile(path string) ([]byte, error) {
	if x.files != nil {
		return x.files.ReadFile(path)
	}
	return os.ReadFile(path)
}

// absPath makes path absolute in the file system readFile reads.
func (x *yyLex) absPath(path string) (string, error) {
	if x.files != nil {
		return x.files.Abs(path)
	}
	return filepath.Abs(path)
}

func (x *yyLex) doImport(name string, decode bool) {
	// An absolute name is the file, not something to look for: joining it onto
	// a search directory would turn "/abs/lib.h" into "<dir>/abs/lib.h" and the
	// include would be reported missing however the search paths are set.
	searchPaths := []string{""}
	if !filepath.IsAbs(name) {
		searchPaths = append([]string{filepath.Dir(x.path)}, x.importPaths...)
	}
	for _, dir := range searchPaths {
		path := name
		if dir != "" {
			path = filepath.Join(dir, name)
		}
		if data, err := x.readFile(path); err == nil {
			x.recordInclude(path)
			if !decode {
				// This is a #include and not a #import
				x.pushImport(path, data)
				return
			}
			data, _ = DecodeData(data)
			needDefine := x.input.imports == 0

			if needDefine {
				x.pushImport("import-done", []byte("\n#undef IMPORTED\n"))
			}
			x.pushImport(path, data)
			x.input.imports++

			// If nothing above us is imported then #define
			// IMPORTED before we include this data and then
			// #undef it when we are done with this data.
			if needDefine {
				x.pushImport("import-start", []byte("\n#define IMPORTED 1\n"))
			}
			return
		}
	}
	yy := &yySymType{
		lex:    x,
		line:   x.line,
		column: x.col,
		file:   x.path,
	}

	yy.Errorf(E9003, "%s: include not found", name)
}

// cppLine returns the next line of text, honoring \ newline.
func (x *yyLex) cppLine() []byte {
	start := x.i
	for {
		b := x._get()
		switch b {
		case 0, '\n':
			if b != 0 && x.i != 0 {
				// backup so the newline is processed again.
				// needed for adjacent # directives.
				x.i--
				x.line--
			}
			// Turn \<NL> into <NL>
			return bytes.Replace(x.data[start:x.i], []byte("\\\n"), []byte{'\n'}, -1)
		case '\\':
			x._get()
		}
	}
}

func getWord(line []byte) ([]byte, []byte) {
	x := bytes.IndexAny(line, " \t\n")
	if x < 0 {
		x = len(line)
	}
	return line[:x], bytes.TrimSpace(line[x:])
}

func getQuotedWord(line []byte) (string, []byte) {
	if len(line) < 2 || line[0] != '"' {
		return "", line
	}
	x := bytes.IndexAny(line[1:], `"`)
	if x < 0 {
		return "", line
	}
	return string(line[1 : x+1]), bytes.TrimSpace(line[x+2:])
}

func validIdentifier(name []byte) string {
	if (bTypes[name[0]] & isStarting) == 0 {
		return string(name) + " invalid name"
	}
	for _, b := range []byte(name[1:]) {
		if (bTypes[b] & isMiddle) == 0 {
			return string(name) + " invalid name"
		}
	}
	return ""
}

func (x *yyLex) standard() bool {
	if !x.pragmas["standard"] {
		return false
	}
	// Internal source files (paths starting with $) contain built-in
	// definitions that use extended syntax.  Exempt them from standard
	// mode restrictions so the parser can always initialize correctly.
	if len(x.path) > 0 && x.path[0] == '$' {
		return false
	}
	return true
}

func (x *yyLex) pragma(pragma string) {
	if pragma == "" || pragma == "-" {
		return
	}
	if pragma[0] == '-' {
		delete(x.pragmas, pragma[1:])
	} else {
		x.pragmas[pragma] = true
	}
	switch pragma {
	case "":
	case "auto-inline":
	case "bounds-check":
	case "elide-assignments":
	case "full-float":
	case "keep-precision":
	case "hoist":
	case "merge-vars":
	case "escapes":
	case "no-elide":
	case "no-optimize":
	case "print-call-tree":
	case "print-tree-post":
	case "print-tree-pre":
	case "provenance":
	case "reorder-decls":
	case "show-elides":
	case "show-inlines":
	case "show-refs":
	case "show-savings":
	// show-size asks the TOOLING (elslhelper --size does the same job from
	// the command line) to prepend the predicted-size comment to the script
	// it sends to the viewer.  The compiler's whole part is to accept it and
	// report it in Result.Pragmas; elslc forwards it as a "//# show-size"
	// marker under --deps, and elslhelper acts on it.
	case "show-size":
	case "show-source":
	// show-walks and show-walks-inline report the per-node walk counts
	// elslc --walks prints on stderr, in the output instead: as a //: table
	// after the other report comments, or as a trailing comment on each
	// function, handler, state and block.  See walkcount.go.
	case "show-walks":
	case "show-walks-inline":
	case "shrink-names":
	case "standard":
	case "unused-params":
	case "verify-output":
	case "verify-tree":

	case "-auto-inline":
	case "-bounds-check":
	case "-elide-assignments":
	case "-full-float":
	case "-keep-precision":
	case "-hoist":
	case "-merge-vars":
	case "-escapes":
	case "-no-elide":
	case "-no-optimize":
	case "-print-call-tree":
	case "-print-tree-post":
	case "-print-tree-pre":
	case "-provenance":
	case "-reorder-decls":
	case "-show-elides":
	case "-show-inlines":
	case "-show-refs":
	case "-show-savings":
	case "-show-size":
	case "-show-source":
	case "-show-walks":
	case "-show-walks-inline":
	case "-shrink-names":
	case "-standard":
	case "-unused-params":
	case "-verify-output":
	case "-verify-tree":

	case "enhanced":
		for _, pragma := range enhancedIdentifiers {
			x.identifiers[pragma[1:]] = x.identifiers[pragma]
		}
	case "-enhanced":
		// Undo #pragma enhanced: drop the non-$ spellings it made available.
		// Like every disable form of a lex-time pragma, this is only
		// well-defined at the start of the script -- before any enhanced
		// keyword has been lexed; mid-script use is undefined (documented).
		for _, pragma := range enhancedIdentifiers {
			delete(x.identifiers, pragma[1:])
		}
	case "pretty-print":
		// Reformat the input, do not translate it.  Implies no-optimize (which
		// is what suppresses the parser's constant fold in doBinop); optimize()
		// additionally skips Translate, so no eLSL lowering runs either.
		x.pragmas["no-optimize"] = true
	case "-pretty-print":
		delete(x.pragmas, "no-optimize")
	case "show-debug":
		x.showDebug = true
	case "-show-debug":
		x.showDebug = false
	case "no-warn":
		x.noWarnOpen()
	case "-no-warn":
		x.noWarnClose()
	default:
		if pragma[0] == '$' && x.identifiers[pragma] != 0 {
			x.identifiers[pragma[1:]] = x.identifiers[pragma]
			return
		}
		if len(pragma) > 2 && pragma[0] == '-' && pragma[1] == '$' && x.identifiers[pragma[1:]] != 0 {
			delete(x.identifiers, pragma[2:])
			return
		}
		x.Errorf(E6002, "Unknown pragma: %s", pragma)
	}
}

func (x *yyLex) cpp() {
	line := bytes.TrimSpace(x.cppLine())
	cmd, line := getWord(line)
	if x.mode&ifToss != 0 {
		// Inside an inactive #ifdef region only the directives that track
		// the nesting -- and so decide where the region ends -- are acted on.
		// Everything else is tossed text like the code around it: #path and
		// #line used to rename the file and renumber lines, #repeat and
		// #endrepeat to start a repeat (a lone #endrepeat then broke the
		// parse), and an unknown directive to report E6021 (CodeReview G3.5).
		switch string(cmd) {
		case "ifdef", "ifndef", "else", "endif":
		default:
			return
		}
	}
	switch string(cmd) {
	case "include", "import":
		x.notePP(ppInclude)
	case "ifdef", "ifndef", "else", "endif":
		x.notePP(ppConditional)
	case "repeat":
		x.notePP(ppRepeat)
	}
	switch string(cmd) {
	case "pragma":
		if x.mode&ifToss != 0 {
			return
		}
		for _, pragma := range strings.Fields(string(line)) {
			x.recordSourcePragma(pragma)
			x.pragma(pragma)
		}
	case "path":
		// The argument must be a quoted string.  The empty one, `#path ""`,
		// is allowed: lineTag writes `#path %q` of a node's file, which may be
		// empty.  An unquoted argument used to clear the file name silently,
		// the check having been disabled with `&& false` (CodeReview G3.13).
		name, _ := getQuotedWord(line)
		if name == "" && !bytes.HasPrefix(line, []byte(`""`)) {
			x.Errorf(E6003, "invalid #path %s", string(line))
			return
		}
		x.path = name
	case "line":
		sno, _ := getWord(line)
		no, err := strconv.Atoi(string(sno))
		if err != nil || no < 0 {
			x.Errorf(E6004, "invalid #line line number %s", string(line))
			return
		}
		x.line = no
	case "include":
		if x.mode&ifToss != 0 {
			return
		}
		name, _ := getQuotedWord(line)
		if name == "" {
			x.Errorf(E6005, "invalid #include path %s", string(line))
			return
		}
		x.doImport(name, false)
	case "import":
		if x.mode&ifToss != 0 {
			return
		}
		name, _ := getQuotedWord(line)
		if name == "" {
			x.Errorf(E6006, "invalid #import path %s", string(line))
			return
		}
		x.doImport(name, true)
	case "define":
		if x.mode&ifToss != 0 {
			return
		}
		name, line := getWord(line)
		if len(name) == 0 {
			x.Errorf(E6007, "#define requires a name")
			return
		}
		if _, ok := x.identifiers[string(name)]; ok {
			x.Errorf(E6008, "#define %s invalid name", string(name))
			return
		}
		if e := validIdentifier(name); e != "" {
			x.Errorf(E6009, "#define %s", e)
			return
		}
		for _, b := range []byte(name[1:]) {
			if (bTypes[b] & isMiddle) == 0 {
				x.Errorf(E6010, "#define %s invalid name", string(name))
				return
			}
		}
		if _, ok := x.defines[string(name)]; ok {
			x.Errorf(E6011, "redefined %s", string(name))
			return
		}
		val := make([]byte, len(line)+1)
		copy(val, line)
		// val[len(line)] = '\n'
		val[len(line)] = ' '
		x.defines[string(name)] = val
	case "undef":
		if x.mode&ifToss != 0 {
			return
		}
		name, line := getWord(line)
		if len(line) > 0 || len(name) == 0 {
			x.Errorf(E6012, "Usage: #undef NAME")
			return
		}
		if e := validIdentifier(name); e != "" {
			x.Errorf(E6013, "#undef %s", e)
			return
		}
		delete(x.defines, string(name))
	case "ifdef", "ifndef":
		if x.mode&ifToss != 0 {
			x.modes = append(x.modes, x.mode)
			return
		}
		name, _ := getWord(line)
		if len(name) == 0 {
			x.Errorf(E6014, "#ifdef requires a name")
			return
		}
		x.modes = append(x.modes, x.mode)
		if _, ok := x.defines[string(name)]; ok != (string(cmd) == "ifdef") {
			x.mode = ifToss
		}
	case "else":
		if len(x.modes) == 0 {
			x.Errorf(E6015, "#else with no #ifdef")
			return
		}
		if (x.mode & ifElse) != 0 {
			x.Errorf(E6016, "#else already seen")
			return
		}
		x.mode |= ifElse
		x.mode ^= ifToss
		x.mode |= (x.modes[len(x.modes)-1] & ifToss)
		return
	case "endif":
		if len(x.modes) == 0 {
			x.Errorf(E6017, "#endif with no #ifdef")
			return
		}
		x.mode = x.modes[len(x.modes)-1]
		x.modes = x.modes[:len(x.modes)-1]
	case "error":
		if x.mode&ifToss == 0 {
			x.Errorf(E6018, "ERROR: %s", string(line))
		}
	case "repeat":
		if x.repcnt > 0 {
			x.Errorf(E6019, "#repeat within a #repeat")
			return
		}
		w, _ := getWord(line)
		ntimes, err := strconv.Atoi(string(w))
		if err != nil || ntimes <= 0 {
			x.Errorf(E6020, "#repeat: invalid count: %s", string(w))
			return
		}
		x.repdex = 0
		x.repeat = nil
		x.repcnt = ntimes
		x.repuse = false
	case "endrepeat":
		x.repuse = true
	default:
		x.Errorf(E6021, "unknown directive: #%s", string(cmd))
	}
}

// clampUint32 saturates a non-negative accumulated literal value to 0xFFFFFFFF.
// SL parses an integer literal as a 32-bit value and saturates any magnitude
// beyond 0xFFFFFFFF (= -1 once reinterpreted signed) instead of wrapping it
// mod 2^32; clamping keeps a pinned accumulator pinned across further digits.
func clampUint32(v int) int {
	if v > 0xFFFFFFFF {
		return 0xFFFFFFFF
	}
	return v
}

// isASCIISpace reports whether b is one of the ASCII whitespace bytes that
// LSL's runtime (integer)/(float) string casts skip when they appear as a
// leading prefix (matching C strtol's isspace).
func isASCIISpace(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	return false
}

// trimLeadingASCIISpace drops the leading run of ASCII whitespace from s,
// which LSL's runtime string-to-number casts ignore.
func trimLeadingASCIISpace(s string) string {
	i := 0
	for i < len(s) && isASCIISpace(s[i]) {
		i++
	}
	return s[i:]
}

// castStringToInt parses s exactly the way LSL's RUNTIME `(integer)"..."` cast
// does, which differs from the source lexer (convertIntPart) in several ways
// confirmed against live SL (explore Round 146):
//   - leading ASCII whitespace is skipped (" 42" -> 42);
//   - an optional single sign is honoured for DECIMAL only -- a sign forces the
//     decimal path, so "0x" after a sign is not hex ("-0x10" reads "-0" -> 0,
//     "+0x10" -> 0);
//   - "0x"/"0X" is hex only when it is the START of the string -- no sign AND
//     no leading whitespace ("0x10" -> 16 but " 0x10" -> 0); there is no
//     octal/binary/underscore form ("0b101" reads "0" then stops -> 0);
//   - a magnitude exceeding 0xFFFFFFFF saturates to 0xFFFFFFFF (= -1), and on
//     that overflow the sign is ignored ("9999999999" and "-9999999999" -> -1);
//   - a value within 32 bits wraps two's-complement ("3000000000" -> -1294967296).
func castStringToInt(s string) int32 {
	raw := s
	s = trimLeadingASCIISpace(s)
	// The hex form is recognised ONLY when the string BEGINS with "0x"/"0X":
	// leading whitespace disables it exactly as a sign does, even though
	// whitespace is still skipped for the decimal path.  Confirmed in world
	// (2026-07-25): "0x10" -> 16, "0X10" -> 16, "0x10 " -> 16, but
	// " 0x10" -> 0 and "  0x1F" -> 0, while "  12" -> 12 still parses.
	hexAllowed := len(s) == len(raw)
	neg := false
	signed := false
	if len(s) > 0 && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		signed = true
		s = s[1:]
	}
	var mag uint64
	overflow := false
	if hexAllowed && !signed && len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		for _, c := range []byte(s[2:]) {
			var d uint64
			switch {
			case c >= '0' && c <= '9':
				d = uint64(c - '0')
			case c >= 'a' && c <= 'f':
				d = uint64(10 + c - 'a')
			case c >= 'A' && c <= 'F':
				d = uint64(10 + c - 'A')
			default:
				d = 0x10 // sentinel: not a hex digit, stop scanning
			}
			if d == 0x10 {
				break
			}
			mag = mag<<4 | d
			if mag > 0xFFFFFFFF {
				overflow = true
			}
		}
	} else {
		for _, c := range []byte(s) {
			if c < '0' || c > '9' {
				break
			}
			mag = mag*10 + uint64(c-'0')
			if mag > 0xFFFFFFFF {
				overflow = true
			}
		}
	}
	if overflow {
		return -1 // 0xFFFFFFFF; the sign is discarded on overflow
	}
	v := int32(uint32(mag))
	if neg {
		v = -v
	}
	return v
}

const (
	maxFloat = 3.402823466e+38 //lint:ignore U1000 Good to keep this around
	minFloat = 1.401298464e-45 //lint:ignore U1000 Good to keep this around
)

func (x *yyLex) float2str(f float64, prec int) string {
	if s := nonFiniteLSLString(f); s != "" {
		return s
	}
	if x.pragmas["full-float"] {
		// The programmer opted out of SL's lossy (string) display: emit the
		// full float32 value at extra precision rather than the rounded value.
		return strconv.FormatFloat(float64(f), 'f', 7, 32)
	}
	// LSL's (string) cast renders a float through Mono's float.ToString(),
	// which keeps only 7 significant digits, and then to prec decimal places
	// (6 for a lone float, 5 for a vector/rotation component).  Round to 7
	// significant digits first so a large-magnitude value folds to what SL
	// would print at runtime -- e.g. (string)16777216.0 is "16777220.000000",
	// not "16777216.000000".  An exact tie at the 7th digit rounds half up,
	// not half to even (B-F5); lslmath.FormatG7, which elslsim shares.
	//
	// The prec rounding is then applied to the EXACT DECIMAL the G7 step
	// produced, half away from zero -- Mono rounds the decimal digits
	// directly.  Going back through a binary float double-rounds: float32
	// 0.6096305251's G7 form "0.6096305" must print as "0.609631", but the
	// nearest binary value to 0.6096305 is 0.60963049999... which would
	// round DOWN (D48; in-world 2026-07-09).  Exact-decimal handling also
	// keeps "1e+38" printing as 1 followed by 38 zeros rather than the
	// float64-exact 999999...568 form.  simulator/lsl's fixedFromG7 carries
	// the same logic for the runtime.
	return lexFixedFromG7(lslmath.FormatG7(float32(f)), prec)
}

// lexFixedFromG7 converts a 'g'-format decimal string (the G7 rendering of a
// float32) to fixed notation with prec decimal places, rounding the exact
// decimal half away from zero.  Twin of simulator/lsl.fixedFromG7 (D48).
func lexFixedFromG7(g7 string, prec int) string {
	neg := strings.HasPrefix(g7, "-")
	if neg {
		g7 = g7[1:]
	}
	r, ok := new(big.Rat).SetString(g7)
	if !ok {
		return g7
	}
	trueZero := r.Sign() == 0 // distinguishes -0.0 from a tiny negative
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(prec)), nil)
	r.Mul(r, new(big.Rat).SetInt(scale))
	q, rem := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	rem.Abs(rem).Lsh(rem, 1) // 2*|rem| >= denom -> round away from zero
	if rem.Cmp(r.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	digits := q.String()
	if prec > 0 {
		if len(digits) <= prec {
			digits = strings.Repeat("0", prec-len(digits)+1) + digits
		}
		digits = digits[:len(digits)-prec] + "." + digits[len(digits)-prec:]
	}
	if neg {
		// SL drops the sign when a NON-ZERO negative magnitude rounds away to
		// nothing at this precision -- (string)(-1e-7) is "0.000000" -- but
		// keeps it for true negative zero: (string)(-0.0) is "-0.000000".
		// Both confirmed in world 2026-07-25, along with the boundary:
		// -0.0000004 -> "0.000000" but -0.0000006 -> "-0.000001".
		// (llList2CSV uses a different formatter and keeps the sign in both
		// cases, so this rule belongs here and not in the CSV path.)
		if trueZero || strings.Trim(digits, "0.") != "" {
			digits = "-" + digits
		}
	}
	return digits
}

// convertFloat parses s the way LSL's (float) string cast does: skips leading
// ASCII whitespace, recognizes non-finite prefixes (inf/infinity/nan), optional
// sign, a C hex float (0x1.8p1, of which a 0x hex integer is the simplest
// case; see lslmath.ParseHexFloatPrefix), or a decimal prefix with optional exponent
// (requiring at least one digit after e/E and optional sign).  eLSL-only forms
// (0b/0o prefixes, '_' separators) are not accepted in runtime string casts,
// matching elslsim's strtod-based model.
func convertFloat(s string) float64 {
	// LSL's runtime (float) cast skips leading ASCII whitespace ("  3.14" ->
	// 3.14), confirmed live (explore Round 146).
	s = trimLeadingASCIISpace(s)
	if v, ok := nonFiniteFloatValue(s); ok {
		return v
	}
	i := 0
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	// A C hex float, "0x1.8p1" (A-F2); a hex integer is its simplest case.
	// "0x" with no following hex digits falls through to decimal "0".
	if v, _, ok := lslmath.ParseHexFloatPrefix(s[i:], 64); ok {
		if neg {
			v = -v
		}
		return v
	}
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j < len(s) && s[j] == '.' {
		j++
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
	}
	if j == i || (j == i+1 && s[i] == '.') {
		return 0
	}
	end := j
	if j < len(s) && (s[j] == 'e' || s[j] == 'E') {
		k := j + 1
		if k < len(s) && (s[k] == '+' || s[k] == '-') {
			k++
		}
		if k < len(s) && s[k] >= '0' && s[k] <= '9' {
			for k < len(s) && s[k] >= '0' && s[k] <= '9' {
				k++
			}
			end = k
		}
	}
	v, err := strconv.ParseFloat(s[:end], 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return v
		}
		return 0
	}
	return v
}
