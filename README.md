# eLSL

There is an [Introduction guide](Documentation/Introduction.md), which walks through
installing the tools and setting things up for use with Second Life.

**eLSL** is a transpiler, optimizer, simulator and editing environment for
Second Life scripting.  It transforms **eLSL** (extended LSL) into standard,
runnable LSL: you write
with modern language features -- constants, switch statements, structs,
formatted strings, list slicing -- and a multi-pass optimizer emits plain
LSL that is usually *smaller* than what you would write by hand.

```lsl
$const CHANNEL = 7;
$enum (
    MODE_IDLE = 0
    MODE_ACTIVE
)

integer mode = MODE_IDLE;

$inline say(string msg) { llOwnerSay(msg); }

default {
    state_entry() {
        llListen(CHANNEL, "", NULL_KEY, "");
        say(%"listening on %{CHANNEL}");
    }

    listen(integer chan, string name, key id, string msg) {
        $switch (msg) {
        $case "start":
            mode = MODE_ACTIVE;
        $case "stop":
            mode = MODE_IDLE;
        $case "status":
            say(%"mode is %{mode}");
        }
    }
}
```

compiles to:

```lsl
integer mode = 0;

default {
    state_entry() {
        llListen(7, "", "00000000-0000-0000-0000-000000000000", "");
        llOwnerSay("listening on 7");
    }
    listen(integer chan, string name, key id, string msg) {
        if (msg == "start")
            mode = 1;
        else if (msg == "stop")
            mode = 0;
        else if (msg == "status")
            llOwnerSay("mode is " + (string)mode);
    }
}
```

## Why use eLSL?

- **Write cleaner, more maintainable code** with constants, enums, switch
  statements, inline functions, structs, string/list slicing, formatted
  strings, and more.
- **Ship smaller scripts** -- the optimizer reduces bytecode size through
  constant folding, dead-code elimination, strength reductions, and name
  shrinking, routinely saving hundreds of bytes.
- **Zero runtime overhead and no lock-in** -- every extension is compiled
  away.  The output is readable, standard LSL that runs exactly like
  hand-written code, and `-c` embeds your original eLSL source in the
  output so it is never lost (see
  [Round-Tripping eLSL Source](#round-tripping-elsl-source)).

## At a glance

- `$const` / `$enum` compile-time constants with full constant folding
- `$switch`, `$ifSwitch`, `$returnSwitch` -- no more giant `if/else` chains
- `$struct` record types over plain lists, with `$find` searching
- `$range` / `$egnar` list iteration (forward, reverse, and strided)
- Go-style string and list slicing: `str[i:j]`, `list[i:j] = sub`
- Formatted strings (`%"Value: %{var}"`) and raw backtick strings
- `$inline` functions, `$init` run-once blocks, `$break` / `$continue`
- `state` changes anywhere in a global function -- SL accepts them only in
  certain positions, and elslc emits a form it accepts
- Concise Linkset Data syntax: `$data[key]`, `$data[key] = value`, `$keys($data)`
- C-style preprocessor: `#include`, `#define`, `#ifdef`, `#repeat`
- Automatic optimization pipeline, plus opt-in passes (`shrink-names`,
  `auto-inline`, `merge-vars`, ...)
- Configuration via `.elslrc` files and a rich command-line interface

## Table of Contents

- [Getting Started](#getting-started)
  - [Building and Installing](#building-and-installing)
  - [Basic Usage](#basic-usage)
  - [Round-Tripping eLSL Source](#round-tripping-elsl-source)
  - [Viewer Integration](#viewer-integration)
  - [Command-Line Flags](#command-line-flags)
  - [Configuration Files](#configuration-files)
- [Language Extensions](#language-extensions)
  - [New Keywords](#new-keywords)
  - [Constants and Enumerations](#constants-and-enumerations)
  - [Multiple Variable Declarations](#multiple-variable-declarations)
  - [Trailing Comma in a List](#trailing-comma-in-a-list)
  - [Type Shorthands](#type-shorthands)
  - [Numeric Literal Separators](#numeric-literal-separators)
  - [Extended Assignment Operators](#extended-assignment-operators)
  - [Conditional Assignment](#conditional-assignment)
  - [Modern Typecast Syntax](#modern-typecast-syntax)
  - [Character Literals](#character-literals)
  - [Function Forward Declarations](#function-forward-declarations)
  - [Declaration Order](#declaration-order)
  - [A Local's Own Initializer](#a-locals-own-initializer)
- [Control Flow](#control-flow)
  - [if Without Parentheses](#if-without-parentheses)
  - [Switch Statement](#switch-statement)
  - [$break and $continue](#break-and-continue)
  - [for Loop Simplification](#for-loop-simplification)
  - [$range -- Strided List Iteration](#range----strided-list-iteration)
  - [goto and Labels](#goto-and-labels)
  - [Missing Returns](#missing-returns)
- [Inline Functions](#inline-functions)
- [Blocks the Optimizer Leaves Alone](#blocks-the-optimizer-leaves-alone)
- [Initialization Blocks](#initialization-blocks)
- [String and List Slicing](#string-and-list-slicing)
- [Structures](#structures)
  - [Type Declaration (global only)](#type-declaration-global-only)
  - [Singleton variable](#singleton-variable)
  - [Array variable](#array-variable)
  - [Searching arrays with $find](#searching-arrays-with-find)
- [Stencils](#stencils)
- [Formatted and Raw Strings](#formatted-and-raw-strings)
- [Linkset Data Native Syntax](#linkset-data-native-syntax)
  - [Pattern matching semantics](#pattern-matching-semantics)
- [Preprocessor and Metaprogramming](#preprocessor-and-metaprogramming)
  - [Pre-Processor Directives](#pre-processor-directives)
  - [Pragmas](#pragmas)
  - [Compile-Time Builtins](#compile-time-builtins)
- [Optimization Pipeline](#optimization-pipeline)
  - [The Value of integer *= float Is Left Alone](#the-value-of-integer--float-is-left-alone)
  - [A Math Error Is Not Preserved](#a-math-error-is-not-preserved)
  - [Run-Time Floats Are Assumed to Be of Sane Magnitude](#run-time-floats-are-assumed-to-be-of-sane-magnitude)
  - [Float Precision Is Not Kept by Default](#float-precision-is-not-kept-by-default)
    - [Floats in LSL and elslc](Documentation/Floats.md) (a separate guide)
- [Developer Tools and Annotations](#developer-tools-and-annotations)
  - [Side-Effect Annotations](#side-effect-annotations)
  - [Elidable Event Handlers](#elidable-event-handlers)
  - [Preserved Comment Lines](#preserved-comment-lines)
  - [L2R Evaluation Marker](#l2r-evaluation-marker)
  - [Predefined Constants](#predefined-constants)
  - [Reserved Identifier Prefix](#reserved-identifier-prefix)
  - [Function Aliasing](#function-aliasing)
  - [Custom Event Declarations](#custom-event-declarations)
- [The elslsize Size Predictor](#the-elslsize-size-predictor)
- [The Compile Server](#the-compile-server)
- [Syntax Errors](#syntax-errors)
- [Semantic Checks](#semantic-checks)
- [Development and Credits](#development-and-credits)
- [See Also](#see-also)

## Getting Started

New to the tools?  Start with the
[Introduction guide](Documentation/Introduction.md), which walks through
installing elslc and elslhelper, wiring up the Second Life viewer's external
editor, and setting up your `.elslrc` and `helper.conf`.

### Building and Installing

eLSL is written in [Go](https://go.dev).  With a Go toolchain installed:

```sh
git clone https://github.com/quark-idlemind/eLSL
cd eLSL
make            # builds the elslc binary in the repo root
make install    # or: install it with `go install`
```

The repository and the language are **eLSL**; the commands it builds are
`elslc` (the compiler), `elslhelper`, `elslimport`, `elslsim` and `elslsize`,
and, with `make remote`, the compile server `elslcd` and its client `elslcr`
(see [The Compile Server](#the-compile-server)).

### Basic Usage

`elslc` reads one eLSL source file (or standard input when no file is
given) and writes standard LSL to standard output:

```sh
elslc script.lsl > script.out.lsl
elslc < script.lsl
```

Line endings do not matter.  LF, CRLF and lone-CR input all compile, to the
same bytes and with the same diagnostics on the same line numbers, so a script
saved by a Windows editor -- or one that arrived through a zip, a web download
or a viewer copy-paste -- needs no conversion first.  The output always uses LF.

The one place a carriage return is not a line ending is INSIDE a string
literal, where it is a character: Second Life keeps a raw 0x0D there (measured
in world), so elslc keeps it too rather than folding it to a newline, and a
CRLF inside a literal is two characters.  A literal that spans two lines
therefore says something slightly different in a CRLF file than in an LF one --
which is what the file says -- and the raw byte gets the invisible-character
warning below.

Errors go to standard error.  Useful variations:

```sh
elslc -n script.lsl            # check only: no output, errors only
elslc -c script.lsl            # embed the eLSL source in the output
elslc --noopt script.lsl       # transpile without optimizing
elslc --pp script.lsl          # reformat the input, do not translate it
elslc -P shrink-names script.lsl   # enable a pragma from the command line
```

### Round-Tripping eLSL Source

The generated LSL is what you paste into Second Life -- but you keep editing
the eLSL.  `-c` / `--comment` preserves the original source inside the output
so it is never lost, even when the only copy of a script lives in-world:

```sh
elslc -c widget.lsl > widget.out.lsl   # ship this to SL
```

The output begins with the complete eLSL source as a readable comment block
(`//##-- Start of original code` ... `//##-- End of original code`, each line
prefixed `// `), followed by the compiled LSL.  The script compiles and runs
normally in SL.  To recover the source, copy it out of the comment block --
or let the tools do it: `#import "PATH"` includes a file in this form by
extracting the embedded eLSL, which is how a compiled library keeps working
as an include file.

With `--encode` the embedded source is instead compressed and encoded into a
single opaque comment line; `--decode` recovers it:

```sh
elslc -c --encode widget.lsl > widget.out.lsl  # source embedded, encoded
elslc --decode widget.out.lsl                  # prints the original eLSL
```

### Pretty-Printing: `--pp` Keeps the Literal You Wrote

`--pp` reformats its input and does not translate it, so it prints every literal
back in the spelling the source used.  A hex, octal or binary integer stays in
its base; a float keeps its leading dot, trailing dot or exponent; a backquoted
string stays backquoted; an escape stays unexpanded; a raw tab stays a raw tab;
a string literal that spans lines keeps the line breaks the author typed; and a
`%"..."` formatted string stays a formatted string:

```lsl
integer chan = 0x80000;    float scale = 1.6;    string s = `hello`;
```

comes back out exactly as written, where every other mode prints `524288`,
`1.60000002` and `"hello"`.

The spelling is dropped at the start of translation, so it reaches `--pp` and
nothing else -- `--noopt`, `--std` and the default optimizing compile all emit
the normalized form they always emitted, byte for byte.

The two shapes the lexer used to LOWER -- a `%"..."` formatted string, expanded
into `("a" + (string)x + "b")` during the scan, and (under `#pragma escapes`) a
tab or CR escape, split around an `llChar(9)` call -- are kept whole too:

```lsl
string s = %"a%{x}b";      string t = "col\x09sep";
```

`--pp` prints both back as written; every other mode still emits the expansion,
which is what SL has to be given.  The source's `#pragma escapes` is written
back at the top of the output (see below), so the pretty-printed text means the
same thing when it is recompiled.

#### The eLSL declarations print themselves

`--pp` also prints the eLSL *declarations* back rather than refusing them.
`$const` (including the defaulting `?=` form), `$enum`, `$alias`, `$struct`,
`$init`, `$stencil` and its instantiations, `$inline` and `$no_inline`, and the
`$noSideEffect` / `$hasSideEffect` / `$deprecated` / `$reference` /
`$idempotent` annotations all come back as the declaration that was read.  So do
the statement forms that are lowered rather than declared -- `$switch`, a string
or list slice, `$break`, `$continue`, `$return`, `$range` / `$egnar`, `for ()`,
and the `%` event prefix.  Each of these used to be reported as
`E4065: ... has no source form the pretty-printer can emit`; that error now
covers only `$NaN`.

#### Pragmas come back; other directives are reported

`--pp` is meant for *scripts*: `elslc --pp f.elsl > g.elsl; elslc g.elsl`
compiles the same program as `elslc f.elsl`.

- **Every `#pragma` the source gave is written back**, one per line at the top
  of the output, in the order the source gave them -- the file's own and those
  of any file it includes.  That covers the ones that change what the compiler
  does (`auto-inline`, `escapes`, `enhanced`, `$name`, `no-optimize`,
  `shrink-names` and the other opt-in passes) and the report-only ones
  (`show-*`, `print-*`, `provenance`, `verify-*`), since the author asked for
  those in the file too.  Two are not: `pretty-print` itself (the output would
  pretty-print itself instead of compiling), and `no-warn` / `-no-warn`, which
  mark a region of lines that has no equivalent at the top of the file --
  dropping them can only make the recompile warn more, never less.
- **A pragma given by `-P` (or an `.elslrc`) is not written back.**  It is not
  part of the source; give it again when compiling the output, as for the input.
- A pragma that follows code is moved to the top.  Only `escapes` changes how
  the code *before* it is read, so that case draws `W9213`.
- **The other preprocessor directives are not written back**, and `--pp` says
  so with one warning per kind (a `// warning:` comment at the top of the
  output, so it still compiles): `W9209` an `#include` / `#import` (the text is
  inlined), `W9210` a `#define` (or `-D`) macro that was substituted, `W9211`
  an `#ifdef` / `#ifndef` / `#else` / `#endif` (only the chosen branch is
  kept), `W9212` a `#repeat` (the text is repeated).  For a script the output is
  still the same program, but no longer the same source.  A *header* -- whose
  include guard and macros ARE its point -- does not round-trip, and `--pp` is
  not meant to format one.

Report comments name a file and line, so a `show-inlines` or `show-elides`
block in the recompiled output cites `g.elsl` and its lines rather than the
original's.

One more thing is lost:

- A `#define` macro used inside a `%"..."` interpolation is **not** expanded
  under `--pp` (the formatted string is kept whole), while the same macro used
  in ordinary code is.  Such a script does not re-compile from its `--pp` output.

Formatting is preserved as *meaning*, not as layout: a `$const ( ... )` group
comes back as one `$const NAME = VALUE;` per member, since the grouping says
nothing the compiler records.

### Viewer Integration

The `elslc` program cannot be used directly with a Second Life viewer.
Set the `EDITOR` environment variable to a program or script that calls
`elslc` to transpile eLSL into standard LSL before the viewer receives
the output.

### Command-Line Flags

| Flag                   | Meaning                                                  |
|------------------------|----------------------------------------------------------|
| `-a`, `--attribute`    | Annotate the output with `#path`/`#line` directives naming each construct's source |
| `-c`, `--comment`      | Embed the original eLSL source as a comment in the output |
| `--cxref`              | Print an identifier cross-reference and exit             |
| `--decode`             | Decode a previously encoded (commented) script and exit  |
| `-D`, `--define=K[=V]` | Pre-define macros before parsing                         |
| `--deps`               | Emit a `//# depend:` line for each `#include`/`#import` file |
| `-e`, `--errors`       | Embed parse errors as comments rather than stopping      |
| `--elides`             | Print all elided (removed) items to stderr               |
| `--walks`              | Print to stderr how many AST walks reached each function, handler, state and block |
| `-I`, `--include=PATH` | Add a directory to the include search path               |
| `-n`                   | Suppress output; print errors only                       |
| `--encode`             | With `--comment`, encode the embedded source blob instead of emitting it as plain text |
| `--path=PATH`          | Override the source path used in diagnostic messages     |
| `-P`, `--pragma=NAME`  | Pre-declare pragmas before parsing begins                |
| `--preamble=PATH`      | Parse additional files before the main source            |
| `-v`                   | Verbose diagnostic output                                |
| `--norc`               | Do not load any rc file                                  |
| `--rc=PATH`            | Load `PATH` as the rc file instead of searching for one  |
| `--info`               | Print the number of optimizer passes to stdout           |
| `--std`                | Accept only standard LSL syntax; reject all eLSL extensions |
| `--noopt`              | Disable all optimizations (shortcut for `-P no-optimize`) |
| `--pp`                 | Pretty-print mode: reformats the input in its own language -- no translation, no optimization.  Forces `verify-output` on |
| `--defage=DURATION`    | Maximum age of the built-in function definition cache    |
| `--defcache=PATH`      | Path to the definition cache file                        |
| `--defsource=URL`      | URL of the remote function definitions source            |

Where `--attribute` annotates a value substituted from a built-in constant, the
`#path` is the pseudo-file `$internal constants$` and the `#line` is that
constant's line in a buffer **elslc** builds from the definitions file.  Those
line numbers are fixed for a given definitions file, but a definitions update
that adds a constant shifts every later one, so two `--attribute` outputs are
comparable only if both were produced from the same definitions.  Directives
naming your own source are unaffected.

`--walks` is a diagnostic for the compiler itself, not for scripts: it shows
which parts of the tree the optimizer traverses repeatedly.  It prints a table
on stderr, most walked first, and leaves stdout exactly as it is without the
flag (with or without `--attribute`):

```
  walks  kind      position                   node
    472  block     optimizer-test.lsl:34:24   result: else
    467  block     optimizer-test.lsl:33:24   result: if
    283  function  optimizer-test.lsl:31:0    result
    ...
    192  script    -                          -
```

A walk is one traversal that reached the node.  The `script` row is the number
of whole-tree walks; a node above it is one some pass also walks on its own.  A
block is named by the function or handler it is in (`state.event` for a
handler) and what holds it (`body`, `if`, `else`, `for`, ...).  The position is
where the node came from, so a body an inline function contributed shows the
inline function's line.  A function the optimizer elided is still listed,
marked `(elided)`, with the count it had when it was dropped; one removed as
unreachable is gone from the tree and is not.

`#pragma show-walks` puts the same table in the output as `//:` comments, and
`#pragma show-walks-inline` puts each count on the code next to its node; see
"`#pragma show-walks`" under Pragmas.

### Configuration Files

**elslc** automatically reads configuration from an rc file. This allows you to set project-wide or user-wide defaults without having to specify the same flags every time you run the tool.

#### Search Order

The tool reads up to two files -- your user-wide settings, then a project's, layered over them:

1. **User-wide:** `$XDG_CONFIG_HOME/elsl/elslrc` (else `~/.config/elsl/elslrc`).
2. **Project:** walking upward from the current directory (or source file's directory) toward the root, the first directory that holds a `.elslrc`.  The walk stops there, so the nearest file wins.

The pre-rename names `~/.lslrc` and `.lslrc` are no longer read; rename such a file to the new name.  The project file overrides the user-wide file key by key, and `+=` appends to what the user-wide file set, so a project only has to name what it wants to change.

If you specify a source file on the command line, it starts searching from that file's directory.  
You can disable RC loading entirely with `--norc`, or point at a specific file with `--rc PATH` -- which loads exactly that file and skips the search above (a missing `--rc` file is reported, since you named it explicitly).

#### File Format

The rc file is a simple line-based text file. Blank lines and lines starting with `#` are ignored.

Each line has the form:

```
key = value
```

or (for append-style):

```
key += value
```

**Supported keys:**

| Key              | Meaning                                                                 | Example |
|------------------|-------------------------------------------------------------------------|---------|
| `.verbose`       | Enable verbose output (1 = on, 0 = off)                                 | `.verbose = 1` |
| `.include`       | Add include search path(s)                                              | `.include = /path/to/libs` |
| `.pragma`        | Activate a pragma                                                       | `.pragma = shrink-names` |
| `.preamble`      | Always parse this file before the main source                           | `.preamble = common.eLSL` |
| `NAME`           | Define a macro (any key that doesn't start with `.`)                    | `DEBUG = 1`<br>`MAX_ITEMS = 64` |

You can define multiple values for the same key by using `+=`:

```ini
.include = /usr/local/lsl/lib
.include += ./vendor
.pragma = shrink-names
.pragma += shrink-names
```

#### Examples

**Global user config** (`~/.config/elsl/elslrc`):

```ini
# Always include my common library
.preamble = ~/lsl/common.eLSL

# Default include paths
.include = ~/lsl/include
.include += ./lib

# Enable useful optimizations by default
.pragma = shrink-names
.pragma += elide-assignments
.pragma += auto-inline

# Debugging
.verbose = 0
DEBUG = 1
```

**Project-specific config** (`.elslrc` in your script folder):

```ini
# Project-wide settings override global ones
.pragma = -shrink-names
MAX_VERSION = 2026.1
```

#### Notes

- Command-line flags always take precedence over rc-file settings.
- Macro definitions from the rc file are treated like `-D` flags and are available to `#ifdef`, `$const`, etc.
- The file supports the same syntax as command-line `--define`, `--pragma`, etc.

This makes it easy to maintain consistent build settings across an entire LSL project.

#### `~/.cache/elsl/lsl_definitions.yaml`

This file is automatically created and updated by **elslc** from
[raw.githubusercontent.com](https://raw.githubusercontent.com/secondlife/lsl-definitions/refs/heads/main/lsl_definitions.yaml).
The cached copy is updated by **elslc** when it is over one day
old.

## Language Extensions

### New Keywords

All new keywords are delineated by a leading `$`, preventing any name conflicts.
The need for a `$` can be removed by using a `#pragma` statement.  For example,
`#pragma $int` makes `int` into an alias for `$int`.

### Constants and Enumerations

LSL has no compile-time constants.  eLSL provides them:

```
$const MAX_ITEMS = 64;
$const PREFIX = "item_";

// Block form -- values separated by newlines
$const (
    RED   = 1
    GREEN = 2
    BLUE  = 4
)

// Enumeration -- values auto-increment from the starting point
$enum (
    STATE_IDLE  = 0
    STATE_BUSY      // 1
    STATE_ERROR     // 2
)
```

Every use of a constant is replaced by its value at compile time.  Arithmetic
on constants is folded, so `$const PAGE = 4 * 1024;` produces the literal
`4096` wherever `PAGE` appears.  What the AST holds is the EXPRESSION the
declaration was written with, and the folding is a pass; under
`#pragma no-optimize` there is no pass, so a use in a function body emits
`4 * 1024` (a global initializer still folds -- see the pragma table).

An initializer has to be CONSTANT -- built from literals, operators, casts and
folds -- but does not have to reduce to a literal.  Some constants have no
literal spelling, and those are substituted as the expression that was written:

```c
$const RATIO = 512.0 / 303.0;                       // no float32 literal for it
$const TAN   = <210.0/255.0, 180.0/255.0, 0.55>;    // nor for two components
$const OWNER = (key)"a2e76fcd-9360-4f6d-a924-000000000001";
$const HALF  = TAN.y;                               // a component of a constant
$const START = (vector)"<1.5, 2.5, 3.5>";           // folds to <1.5, 2.5, 3.5>
$const SY    = START.y;                             // so it has components too
```

`RATIO` is a name for `512.0 / 303.0`, so it means at each use what writing the
division there would mean: narrowed to a `float` wherever Second Life narrows
one (a store, a list element, a vector component, `(string)`) and, under
`#pragma keep-precision`, evaluated at double precision wherever SL evaluates at
double precision.  (By default a use in live arithmetic rounds to the float
literal: see "Float Precision Is Not Kept by Default".)  A `key` constant
keeps its cast, since dropping it would drop the type that `llListFindList` and
`==` compare on.

A cast of a constant is a constant.  `(integer)`, `(float)` and `(string)` of
a constant fold as at run time, and so do `(vector)"..."` and
`(rotation)"..."` of a constant string, to the vector or rotation SL's cast
would produce: the components the string parses to, read as SL reads them (a
`<` first, each component like `(float)"..."`, a `,` straight after it, the
rest of the string ignored), or `<0,0,0>` / `<0,0,0,1>` when the string is
malformed.  A string whose component is infinite or NaN is still accepted as a
`$const` but keeps the cast, since a vector literal cannot spell it.  Only
`(key)` is never folded: `(key)"..."` stays a `key` in every use, a list
entry included.

What is refused is what is not constant -- a variable, or a call that is not
folded at compile time:

```c
$const NOW = llGetTime();   // consts must be constants: llGetTime() is a function call
```

A `$const` initializer may also call these, with constant arguments; they are
folded at parse time and nothing else is accepted as a call:

- `llChar` and `llOrd`.
- `$len`, `llStringLength` and `llGetListLength` of a constant string or list:
  a string or list literal, or a `$const` holding one.  `llStringLength` and
  `$len` of a string count characters (code points), not bytes, so
  `$len("héllo")` is 5.  The operand must itself be constant; `$len` of a
  variable, or of a list holding a call such as `llGetTime()`, is refused like
  any other non-constant.

```c
const SEP = llChar(1);        // an invisible separator, spelled visibly
const Q   = llOrd("Q", 0);    // 81
$const N  = $len("abc");      // 3
$const M  = $len([1, 2, N]);  // 3
```

Other builtins that the optimizer folds in a function body (`llToUpper`,
`llAbs`, ...) are not accepted in a `$const` initializer.

(`llChar(9)` and `llChar(13)` cannot fold -- no LSL literal can hold a
tab or CR -- so use a computed global, which lowers to a runtime
`llChar` call.)

### Multiple Variable Declarations

Several variables of the same type may be declared on one line:

```
integer a, b, c;
```

### Trailing Comma in a List

A list literal may end in a comma, which is dropped -- handy for one element
per line:

```
list colors = [
    "red",
    "green",
];
```

Second Life refuses the trailing comma as a syntax error, so standard mode does
too.

### Type Shorthands

`$int` is an alias for `integer`.

`$void` may be used in place of no return type to make it explicit that a
function returns no value:

```
$void doSomething() {
    llOwnerSay("done");
}
```

Both `$void funcName(...)` and `funcName(...)` declare a void function;
`$void` is purely for readability.

### Numeric Literal Separators

Underscores may appear inside integer and float literals as visual separators
and are ignored by the compiler.  All integer bases support them:

```
integer decimal = 1_000_000;
integer hex     = 0xFF_00_FF;
integer binary  = 0b1010_0011;
integer octal   = 0o77_77;
float   number  = 1_234.567_89;
```

The base prefixes are case-insensitive: `0x`/`0X`, `0o`/`0O`, and `0b`/`0B`
are all accepted.

### Float Literal Suffix

A float literal written as digits, a point and digits may end in `f` or `F`
(`1.0f`, `2.5F`), as Second Life itself accepts.  The suffix changes nothing:
the compiler drops it, and `--pp` keeps it.  No other form takes a suffix --
`1f`, `1.f`, `.5f` and `1e3f` are errors, because SL's treatment of them was not
measured.

### Extended Assignment Operators

LSL provides `+=`, `-=`, `*=`, `/=`, and `%=`.  eLSL adds:

```
x &=  mask;     // bitwise AND
x ^=  bits;     // bitwise XOR
x |=  bits;     // bitwise OR
x <<= n;        // left shift
x >>= n;        // right shift
```

### Conditional Assignment

```
$const DEFAULT ?= 10;
```

Assigns the constant only if it has not already been assigned, making
`?=` useful for providing default values in shared header files.

### Modern Typecast Syntax

LSL uses the old C-style cast form `(type)expr`.  eLSL also accepts the
function-call style common in modern languages:

```
string s = string(myInteger);
integer n = integer(myFloat);
```

Both forms are accepted; the output always uses LSL's `(type)` form.

Only the casts Second Life accepts are accepted: anything casts to `string` and
to `list`; `integer`, `float` and `string` cast among themselves; `key`,
`vector` and `rotation` cast from themselves and from `string`.  Any other, such
as `(key)5`, `(vector)1`, `(integer)v` or `(integer)someList`, is refused with
`E2031` (SL answers `Type mismatch`).

A local variable or parameter named after a builtin constant (`integer PI`,
`TRUE`, `EOF`) is refused with `E1044`, as a global of that name already was;
SL answers `Syntax error`.

### Character Literals

A single character enclosed in single quotes is an integer constant equal to
the Unicode code point of that character:

```
integer tab     = '\t';
integer newline = '\n';
integer space   = ' ';
```

Escape sequences `\t`, `\n`, `\'`, and `\\` are recognized.  Character literals are
compile-time constants and may appear anywhere an integer constant is valid.

### Function Forward Declarations

A function declaration with `;` in place of a body declares a function without
defining it.  This is used to declare built-in functions that elslc does not
yet recognize (it is an extension, so `--std` / `#pragma standard` refuses it):

```
// Declare a newly-added built-in function
integer llMyNewFunction(string arg);

default {
    state_entry() {
        llMyNewFunction("test");
    }
}
```

### Declaration Order

Declaration order does not matter.  A function may call a function defined
later in the file, and may reference globals -- including `$const` values,
struct variables, and struct arrays -- that are declared below it:

```
show() {
    llOwnerSay((string)(LIMIT - count));   // both declared later
}

$const LIMIT = 10;
integer count;

default { state_entry() { show(); } }
```

This applies to all forms of reference: plain reads and writes, slices
(`g[i:j]`), `$range` / `$egnar` loops, `var.field` accesses, `arr[i].field`,
and `$find`.

It applies to GLOBAL names only.  A local -- including a local `$const` -- is in
scope from the end of its declaration, as in SL, so a use above it is
`E1005: q: undefined` (SL: "Name not defined within scope"), and a use above a
local that shadows a global reads the global:

```
integer g = 1;
default {
    state_entry() {
        llOwnerSay((string)g);      // the global: 1
        integer g = 5;
        llOwnerSay((string)g);      // the local: 5
        llOwnerSay((string)q);      // E1005: q is declared below
        integer q = 2;
    }
}
```

A use above a local looks past it for a global of the same name, declared
before or after the function.  (elslc used to bind such a use to the later
local -- C119.)

### A Local's Own Initializer

Inside a function or event, the order is the one SL uses: a local is in scope
from the END of its declaration, so its initializer is resolved first.  A name
in the initializer that matches the local being declared means the OUTER
variable -- a global (declared before or after the function), a parameter, or
a local of an enclosing block:

```
integer x = 10;
default {
    state_entry() {
        integer x = x + 1;          // reads the global: x is 11
        llOwnerSay((string)x);      // 11
    }
}
```

With no outer variable of that name, `integer q = q + 1;` is `E1005: q:
undefined`, as SL refuses it with "Name not defined within scope".  Every pass
that renames, merges, reorders or inlines locals keeps the initializer bound to
the outer variable.  (elslc used to enter the name first, binding the
initializer to the local itself -- C106.)

## Control Flow

### if Without Parentheses

When the body is a braced block, the parentheses around the condition may be
omitted (Go style):

```
if count > 0 {
    llOwnerSay("positive");
} else {
    llOwnerSay("not positive");
}
```

The traditional `if (expr) statement` form is still accepted.

### Switch Statement

LSL has no switch statement.  eLSL provides three variants.

**$switch** -- compiled to a chain of `if/else if` statements.  The expression
is evaluated once (stored in a temporary variable when not a plain variable
reference) and each case is tested in order.  Runtime performance is identical
to a hand-written `if/else if` chain.

```
$switch (channel) {
$case 10:
    handleChat();
$case 20, 30:
    handleRemote();
default:
    ignore();
}
```

**$ifSwitch** -- compiled as a sequence of independent if statements.  Every
case is tested regardless of whether an earlier case matched.  Useful when
multiple cases can apply to the same value and each must execute.  Note: `default`
is not compatible with `$ifSwitch`.

```
$ifSwitch (flags) {
$case FLAG_A:
    doA();
$case FLAG_B:
    doB();
}
```

**$returnSwitch** -- each case executes and then returns.  Useful for
functions that dispatch on a value and return early.

Because every case ends in a bare `return`, `$returnSwitch` is only valid
where a bare `return;` is: an **event handler or a `void` (return-type-less)
function**.  In a value-returning function each case would have to supply the
return value itself, which the construct does not express, so eLSL rejects it
with *"$returnSwitch is not valid in a value-returning function; use $switch"*.

The `#pragma $switch $case` directive enables `switch` and `case` as aliases
so the `$` prefix is not required, matching the style of other languages.

**No fall-through:** unlike C, execution does not fall through from one case
to the next.

**A case test that needs a temporary is refused (E3033).**  A few constructs are
lowered by evaluating a sub-expression into a synthesized local first -- a slice
assignment whose index may have a side effect (`s[bump():2] = "Z"`), and the same
index in a struct-array field write.  That local has to be declared in front of
the whole `$switch`, where it would run even when an earlier case matched, so
one of them in the test of a case other than the FIRST is refused rather than
compiled:

```
$case llStringLength(gs[bump():2] = "Z") - 5:      <- E3033
```

Compute the value into a local before the `$switch` and use that local in the
test.  It applies to all three switch variants, and only to the handful of
expressions that hoist -- an ordinary call in a case test is evaluated in the
arm where it was written, as always.

**Boolean switch:** omitting the parenthesized expression (or passing `TRUE`)
tests each case condition as a full boolean expression:

```
$switch {
$case str == "one": handleOne();
$case str == "two": handleTwo();
}
```

### $break and $continue

`$break` exits the IMMEDIATELY enclosing LOOP -- `for`, `do` or `while`.
`$continue` skips the rest of the current loop body and advances to the next
iteration.  Both are compiled to `jump` and labels, and both report an error
(`E4040`, `E4007`) when there is no loop to apply to.

Neither applies to a `$switch`.  A `$switch` is a Go-style switch: it does not
fall through, so a case ends by itself and a `$break` at the end of one would be
redundant.  Capturing `$break` would buy only the ability to skip the rest of a
case -- which an `if` already expresses -- and would cost the ability to leave
the enclosing loop from inside a switch, which eLSL, having no labelled break,
could then not express at all.  So a `$break` in a case leaves the loop AROUND
the switch:

```
for (i = 0; i < n; ++i) {
    $switch (a[i]) {
    $case QUIT: $break;         // leaves the for
    $default:   handle(a[i]);
    }
    tick();                     // not reached when the $break is taken
}
```

Because that is not what the same code does in C, elslc says so both ways.  A
case `$break` that DOES reach a loop compiles and warns (`W9208`) that it leaves
the loop and not the switch; the same `$break` with no loop around it is an
error (`E4040`) whose text names the switch and the remedy -- a case ends by
itself, so delete the `$break`.  `#pragma no-warn` silences the warning where
leaving the loop is what you meant, which is the only way to say it: eLSL has no
labelled break.

A `$break` inside a `for` inside a `$case` leaves that `for`, as it would
anywhere else, and warns about nothing: it is neither surprising nor the C
idiom.

### for Loop Simplification

A `for` loop with no init and no increment is simplified to `while`:

```
for (; condition; ) { body }
// becomes:
while (condition) { body }
```

For-loop init and increment expressions with no side effects are removed.
This cleans up output when, for example, `elide-assignments` reduces a
redundant `i = 0` init to the bare constant `0`:

```
for (0; i < n; i++) { ... }
// becomes:
for (; i < n; i++) { ... }
```

Two additional short forms are accepted:

```
for () { ... }      // infinite loop: while (1) { ... }
for (expr) { ... }  // condition-only: while (expr) { ... }
```

### $range -- Strided List Iteration

LSL has no foreach construct.  `$range` generates the iteration boilerplate
for both simple lists and strided lists (where each record spans N elements):

```
string item;
for item = $range(words) {
    llOwnerSay(item);
}
```

```
list people;    // layout: name, age, height, name, age, height, ...
integer index;
string name;

for index, name = $range(people, 3) {
    integer age    = llList2Integer(people, index + 1);
    float   height = llList2Float  (people, index + 2);
}
```

The two-target form also works without a stride (stride 1), binding each
element's index and value:

```
integer i;
string s;
for i, s = $range(words) { ... }
```

Either target may be discarded with `$_` (or bare `_` under `#pragma $_`)
when only the index or only the value is needed:

```
for i, $_ = $range(words) { ... }   // index only
for $_, s = $range(words) { ... }   // value only
```

The stride and start-index arguments above describe a **flat** list, where the
loop index is a raw element index you advance by the record width yourself.  A
`$struct` array is different: it already knows its record width, so the loop
index is a *struct* index and the value target is a whole struct.  Iterate one
with the plain `$range(arr)` form -- it visits every struct in order:

```
$struct Point []pts;
integer i;
$struct Point p;
for i, p = $range(pts) {
    llOwnerSay((string)i + ": " + (string)p.X);
}
```

Passing an explicit stride or start index to a struct-array `$range`/`$egnar`
(for example `$range(pts, 2)`) is a **compile error**: a stride there would be a
struct stride and silently skip whole structs, and a start index would be in the
wrong units.  Use `$range(arr)` / `$egnar(arr)`.

The list is evaluated ONCE, and its length is fixed when the loop is entered.
The stride is not: it is part of the loop's increment, so an expression there is
re-evaluated every iteration (`$range(L, nx() + 2)` over seven elements calls
`nx()` three times).  Keep a stride that matters to you free of side effects, or
compute it into a variable first.

`$egnar` (`$range` reversed) iterates a list in reverse with a stride of 1:

```
string s;
for s = $egnar(words) {
    llOwnerSay(s);    // last element first
}
```

### goto and Labels

`goto` is an alias for LSL's `jump`.  Labels may be written either as
`@label;` (LSL style) or `label:` (C style).

A label name is scoped to the whole event or function, not to the block that
holds it: two labels of one name anywhere in one body are an error, even in
disjoint blocks, and elslc reports `duplicate label L in one event or function`.
The same name in a DIFFERENT body -- one function and one event, say -- is fine.
This matches Second Life, which refuses to compile a script with the duplicate
(verified in-world 2026-07-27).  A `jump` may target a label in its own or an
enclosing block, never one nested inside a block it is not in.

Labels the compiler mints for itself (`$break`, `$continue`, inlining) are named
`L_00001`, `L_00002`, ... and skip any name the script already uses, so writing
`@L_00001` yourself is safe.

### Missing Returns

A value-returning function that can reach its closing brace is refused with
`E3006: f: missing return statement`.  elslc asks what can happen at RUNTIME,
which is a little more generous than Second Life's purely syntactic "Not all
code paths return a value" check: a function that ends in a `jump` back to an
earlier label, a `do`-`while` whose body returns, or a `while (TRUE)` / `for`
loop with a constant-true condition whose body returns is accepted, and elslc
appends the unreachable `return 0;` (or the type's zero) that SL needs to see.
A `while` or `for` loop with any other condition can run zero times, so a
`return` inside it does not count -- `integer f(integer x) { while (x) { return
1; } }` is refused, as SL refuses it -- and neither does a loop body that can
`$break` out.  Under `--std` / `#pragma standard` the rule is SL's own and none
of the extra shapes is accepted.

### State Changes

`state X;` must name a state the script defines -- Second Life refuses to
compile a script that switches to a state that is not there, so elslc reports it
rather than letting the upload do it:

```
state nosuchstate;              // error: state nosuchstate is not defined
```

Changing state from a global function works, and you do not have to do anything
special.  The story behind that is worth knowing, because the emitted code shows
it.

SL says "Global functions can't change state", and it does refuse some of them
-- but its checker only walks statement lists, bare blocks, and both branches of
an `if`/`else`.  It never looks inside an `if` WITHOUT an else, or inside a
`while`/`do`/`for` body, so a state change under one of those compiles and runs.
Measured in-world 2026-07-27:

```
f() { state two; }                          // refused
f() { { state two; } }                      // refused
f(integer i) { if (i) { state two; } }      // compiles and runs
f(integer i) { while (i) { state two; } }   // compiles and runs
f(integer i) { if (i) { state two; } else { .. } }    // refused
f(integer i) { if (i) { .. } else { state two; } }    // refused
```

One shielding ancestor anywhere on the path is enough, at any depth, and a
constant condition shields as well as a variable one.  Adding a single `else` to
the innermost `if` is enough to flip a working script to one that will not
compile.

So elslc wraps a state change SL would refuse in `if (1) { ... }` -- the
smallest transparent change that works -- and leaves the ones it accepts alone:

```
f() { llOwnerSay("bye"); state two; }
```
```
f() { llOwnerSay("bye"); if (1) { state two; } }      // emitted
```

Only the STATEMENT is wrapped, never the function body.  Wrapping the body of a
value-returning function makes SL's all-paths-return check fail, and it would
move declarations into an inner scope; wrapping just the state change leaves
declarations and returns exactly where they were:

```
integer f(integer expr) {
    integer i = 7;
    if (expr) { llOwnerSay("expr"); } else { if (1) { state new; } }
    return i;                                    // still the last statement
}
```

The optimizer will not fold that `if (1)` away, for the same reason it is there.

This leans on a quirk of SL's checker rather than a documented feature, but a
durable one: thousands of scripts in the world already change state from a
function this way, so tightening the check would break them -- and Linden Lab's
stated position on LSL is that any deviation from how it works on Mono today,
even on the new SLua engine, is treated as a bug to fix.

If you would rather not rely on it at all, `$inline` changes state without the
quirk: the call site is replaced by the body, and a state change in an EVENT is
legal by design.

```
$inline go() { state two; }
default { state_entry() { go(); } }   // emits: state_entry() { state two; }
```

Note what that does to WHEN the state change happens.  A state change inside a
function is **deferred**: it ends THAT FUNCTION on the spot, the caller carries
on, and the switch happens when the handler ends.  One executed directly in an
event **aborts the whole handler** immediately.

Because the function ends there, a value-returning one yields its return type's
zero value to the caller -- `"got " + f()` prints `got ` when f changes state,
not the value f would have returned.  Statements after the state change in that
function never run.

Inlining moves the statement from the first case to the second:

```
f() { if (1) { state two; } }
default { state_entry() { llOwnerSay("start"); f(); llOwnerSay("after"); } }
```

says `start after` as a call, and only `start` once inlined.  `$inline` is the
author asking for that, so elslc obeys; `auto-inline` never makes the choice on
its own and leaves a state-changing function alone.  If several functions leave
a state change pending in one handler, the LAST one wins -- except that a
`state` naming the state the script is already in is ignored and leaves the
pending change alone (`setthree(); settwo();` in state two still ends in
three) -- and an event-level `state` overrides all of them.

Code after a state change is kept, not elided.  Nothing after one runs, but SL's
all-paths-return check is syntactic and does not know that -- eliding it would
remove the very `return` the check looks for, and a value-returning function
would stop compiling.  The cost is a few dead bytes in the rare function that
writes code after a state change.

The checks look at the FINAL script, so a state change in code that was elided
for other reasons is neither shielded nor reported -- it is not in the output.

## Inline Functions

Mark a function `$inline` and every call site is replaced by the function
body.  This eliminates function-call overhead and allows the optimizer to see
through the body.

```
$inline say(string msg) { llOwnerSay(msg); }
$inline integer max(integer a, integer b) {
    if (a > b) return a;
    return b;
}
```

Inside a void `$inline` function, `$return;` returns from the **enclosing
function or event handler** -- the caller into which the body was expanded --
not merely from the inlined body.  It lets an inline act as a guard that can
abort its caller, e.g. `$inline require(integer ok) { if (!ok) $return; }`.
This is distinct from a plain void `return;`, which exits only the inlined body
and lets the caller continue after the call site (it expands to a jump past the
rest of the expanded code).  (`$return` is only valid in a void `$inline`
function; a value-returning `$inline` function uses plain `return expr;` as the
`max` example above does.)

`$inline` is a *forced* directive: the function is always expanded, regardless
of cost, and its definition emits nothing.  It is implemented by the same
inliner as `auto-inline` (below), so it gets the same argument handling --
side-effecting or written-through arguments are bound to a temporary so they
evaluate exactly once -- and the same label rewriting.  A `$inline` function
that cannot be expanded (it is recursive, or it returns `void` yet is used as
an expression) is a compile error, since its definition is not emitted.
"Recursive" here means *can reach itself*: a function that calls itself, and
equally a mutually recursive pair or any longer cycle -- `f` calls `g` calls
`f`.  The message says which of the two it found.

Every such refusal names its own cause and the rewrite that fits it.  A
value-returning `$inline` with no `return` statement at all says so -- the
missing-return error the function would otherwise get, which comes too late for
a definition that is never emitted.  A call in a position the inliner has no
rule for, such as inside `$no_fold(...)`, is reported as an unsupported call
site: assign the call to a variable in a statement of its own and use that.

A `$inline` whose body reduces to a single expression can be expanded anywhere,
including in a loop condition or a `for` init or post clause -- the expression
is substituted where the call stood, so it is re-evaluated exactly as the call
was.  A body that needs *statements* (more than one `return`, or a local
declaration, or an argument that has to be bound to a temporary) needs somewhere
to put them, and in a repeatedly-evaluated slot there is nowhere that runs each
time.  That is refused, and the message names the slot it found -- a while
condition, a do-while condition, a `for` condition, or a `for` post expression
-- along with the rewrite that fits it.

The two `for` clauses are the only places besides a statement of its own where
LSL evaluates an expression and discards its value, so a *void* `$inline` may be
called there: `for (bump(); g < 3; bump())` inlines, as does a call in a
comma-separated clause.  A void body that needs statements can only put them in
front of the whole loop, which is right for the init clause (it runs once, and
first) and wrong for the post clause (it runs every iteration) -- so the init
clause gets them hoisted and the clause left empty, and the post clause is
refused with the end of the loop body named as the place the call can go
instead.

A `float` function's returned value may or may not be rounded to single
precision in Second Life: the caller can see the returned expression's full
double-precision value (measured -- `float third() { return 1.0 / 3; }` gives
`third() * 3.0 == 1.0`), or the rounded one (a tiny `return a + 1.0;` came back
rounded), and an INTEGER return is no different.  A float variable, parameter,
list element or vector component always rounds.  By default the inliner does
not keep the difference (see "Float Precision Is Not Kept by Default"): a body
that is one `return expr;` is substituted as the expression, and a body that
needs statements holds its result in a float variable, which rounds.

Under `#pragma keep-precision` it is kept.  Either expansion is made only where
the width of the return cannot matter: the call's result is about to be
rounded anyway (stored in a float variable, passed as an argument, put in a
list or vector, cast to `string`), or every returned value is already exactly
single precision, as a float variable, a literal or `5` is and `n` or `a + 1.0`
is not.  Anywhere else -- `f() * 3.0` -- a `$inline` float function is a compile
error that says so; store the result in a float variable first, or drop
`$inline`.  An `auto-inline` candidate in that position is simply left a call.

A `$inline` in a *global initializer* is expanded there when its body reduces to
an expression.  One that needs statements is refused: a global initializer is
not inside any function or event, so there is no block to hold them.  Do the
initialization from a `$init` block instead.

Mark a function `$no_inline` to do the opposite: it is never inlined, even when
the `auto-inline` pragma would otherwise find it profitable.  Use this when the
optimizer's cost estimate is incorrect and inlining would actually increase
script size.

```
$no_inline log(string m) { llOwnerSay(m); }   // kept as a real function
```

Both attributes go on the *definition*.  Written in front of a bodyless form --
a forward declaration (`$inline f(integer n);`) or `$getPrimNames` -- they are
refused, because they describe how a body is compiled and there is none there.
They are not carried over to a definition further down: declaration order does
not matter in eLSL, so nothing needs a forward declaration to call a function
defined later, and the form's documented use is announcing a built-in elslc
does not know about -- which never has a definition here at all.

The `auto-inline` pragma (see Pragmas) automatically inlines small functions
using a CIL byte-cost break-even formula.  A function is inlined at all its
call sites when `N * (C - I) < D`, where N is the number of call sites, C is
the estimated CIL code-size of the function body, I is the per-call-site cost
removed by inlining (a Mono function call is expensive: ~48 bytes, plus ~13
more for a value-returning function), and D is the estimated Mono heap size of
the function method object.  Simple wrappers (body <= call overhead) are always
inlined regardless of call count.  The cost model (`script/cilcost.go`) is
calibrated against real in-world `llGetUsedMemory()` measurements; see that
file for the per-construct constants.  `$inline` forces inlining and
`$no_inline` forbids it; both override the cost formula.

A call to a function that can reach itself through the call graph is never
inlined, by either route.  Direct self-recursion has always been excluded; a
cycle through a second function is too, because one inlined step of a cycle
leaves the copy holding the *callee's* parameter bindings, and the next step
overwrites them and loses the argument.  `#pragma show-inlines` lists the
functions skipped for this reason.  A chain of calls with no way back to its
own caller is unaffected and inlines as usual.

Nor is a call in a loop inlined when the function can `jump` past the declaration
of a local and then read it.  Each call starts with its locals zeroed, but in a
loop the skipped variable would still hold its value from the pass before.  With
`$inline` such a call is a compile error that names the variable; declare it
ahead of the jump.  `#pragma show-inlines` lists these calls too.

Any label inside an inlined body (a user `@label`, a `$continue` label, or an
end-label left by an earlier inline) is given a fresh, unique name at each
inline site.  Without this, inlining a callee at two call sites in one
event/function would emit the same label twice -- which Second Life rejects.

## Suppressing Constant Folding

`$no_fold(expr)` is an expression whose value the optimizer will not fold,
propagate, or treat as constant.  It exists so that tests (and the occasional
benchmark) can have a value the optimizer cannot see through:

```lsl
integer i = $no_fold(5);
if (i > 100) { big(); } else { small(); }   // both arms survive
```

Without the wrapper the branch would be resolved at compile time and only one arm
emitted.  The obvious hand-rolled alternative does not work -- `llGetUnixTime() *
0 + 5` folds away completely, because multiplying a side-effect-free operand by
zero is a legal fold.

What is guaranteed is that the value does not escape the wrapper: a variable
initialized from a `$no_fold` is non-constant from then on, so branches, loops
and arithmetic that consume it are emitted rather than evaluated.

What is sealed is the VALUE, not the STATEMENT.  `$no_fold` says nothing about
whether an expression is worth evaluating, so a bare `$no_fold(expr);` on a line
of its own is still dead code and is still deleted: nothing consumes the value,
and a pure expression is unobservable in SL.  To force an evaluation, consume
the result -- assign it to something the program reads, or pass it to a call.

**Wrap the leaves, not the composite.**  Write `$no_fold(2) + $no_fold(3)` rather
than `$no_fold(2 + 3)`; a binary operator with a non-constant operand cannot fold,
so wrapping each leaf leaves the whole expression standing and gives exact control
over what survives:

```lsl
llOwnerSay((string)($no_fold(2) * $no_fold(3) + $no_fold(4)));  // emits 2 * 3 + 4
```

Only the boundary is sealed, so the interior of a composite may still be
simplified -- `$no_fold(2 + 3)` emits `5`.  Wrapping the leaves is both clearer
and strictly more precise, so there is no reason to write the composite form.

The type is inherited from the operand, so one spelling serves every type; there
is no `$no_fold_integer`.  Side-effect status also passes through unchanged, so a
call inside a `$no_fold` still runs exactly once and is never hoisted or
duplicated.

The wrapper itself is erased at emission, leaving the expression in place.
Standard LSL performs no constant folding at all, so suppressing elslc's folding
is the entire barrier -- what runs in-world is simply an unfolded program.

`$no_fold` is rejected in standard mode, like every other `$` keyword.

## Blocks the Optimizer Leaves Alone

`${ statement; ... }$` is a block in every way like `{ ... }` -- it opens a
scope, and it may stand anywhere a block may: as a statement, as the body of an
`if`, `else`, `while`, `for`, `do` or `$range`, as a handler's or a `$init`'s
body, and as a function's body -- except that the optimizer leaves everything
between the markers alone.  Where `$no_fold` seals one value, `${ }$` seals
code:

```lsl
default {
    state_entry() {
        integer a = 2 + 3;
        llOwnerSay((string)(a * 1));     // emits llOwnerSay("5");
        ${
            integer b = 2 + 3;           // emitted as written
            llOwnerSay((string)(b * 1));
        }$
    }
}
```

Nothing inside is optimized: no folding, no propagation, no caching of repeated
calls, no inlining of the calls made inside, no dead-code removal, no merging of
variables, no reordering, no strength reduction.  The statements come out as
written.  What still happens inside is what `--noopt` does: eLSL constructs are
**lowered** (`$switch`, `$struct`, `$const`, `$len`, `$range`, stencils,
`$break`/`$continue`, string interpolation), because the output has to be LSL,
and so are the coercions SL needs (`!s`, `s && t`, `"n=" + n`).  The rule is
that the code of a `${ }$` block is the code `--noopt` produces for it.  Three
consequences of that rule are worth knowing:

*  A call to a `$inline` function inside the block is still expanded.  `$inline`
   is the author's request at the function, and `--noopt` honours it too.
*  A global constant is not folded into its uses inside the block, since that
   is the optimizer's work and not translation's -- `--noopt` does not do it
   either.
*  `$used(f)` inside the block is TRUE, as under `--noopt`, and a `$warn` inside
   the block fires whenever the block survives.  `$error` inside the block fires
   whenever the block survives, too: nothing in it is ever elided.

The block is an **opaque barrier**.  Nothing moves or propagates across the
markers in either direction: no value known outside is propagated in, no code is
moved in or out, and the code outside assumes the block may read and write every
variable it names and that the calls inside have the side effects they have.  So
a store before the block that the block reads is kept, a variable used only
inside the block is still declared, and a variable the block names is not
treated as a constant anywhere -- not even outside the block, where `integer K
= 5;` read inside a `${ }$` stays a variable.  The block itself is kept whenever
it can run; an unreachable one (`if (0) ${ ... }$`, or one after a `return`) is
removed whole, like any other dead statement.  Renaming still applies: under
`#pragma shrink-names` the names inside are renamed with the ones outside, since
they have to match.

A function whose body is written `${ ... }$` is left alone in the same way, and
more:

```lsl
integer twice(integer n) ${ return n * 2; }$
```

its body is emitted as written, it is never inlined into a caller (`$inline` on
such a function is an error, E0021), a call to it is never cached (it stays a
real call), and its parameters are kept even under `#pragma unused-params`.  It
is still removed when nothing calls it.  That makes it the way to keep a
`float` function's result as plain LSL gives it, since SL's choice of precision
for a return can change when the optimizer changes the body's size (see
[Documentation/Floats.md](Documentation/Floats.md)).  A function that merely
*contains* a `${ }$` block is not inlined either, automatically or otherwise,
since the inliner cannot rename the names inside.

Control does not cross the boundary either.  A `jump`, `$break` or `$continue`
whose target is outside the block is refused (E4080) -- write the loop inside
the block, or use an ordinary block.  (A jump from outside to a label inside is
already refused by LSL's scoping.)  A `return` inside the block is fine.

The emitted LSL uses ordinary `{` and `}`; LSL has no `${`.  `--pp`, which
reprints the source, writes the markers back, so a round trip keeps them.

**Lexing.**  `${` is one token, as `$(` is.  `}$` is one token only when the
innermost open block was opened with `${`: after an ordinary `{ ... }`, a `$`
that follows is the start of whatever comes next, so `}$switch`, `}$const` and
`}${` all mean what they look like.  Inside a `${` block, the `}` that closes it
must be followed by `$` (a plain `}` there is an error), and a `}$` with no `${`
open is an error too.  A `$` after the `}` of a `%"...%{expr}..."` interpolation
stays in the string.

`${ }$` is rejected in standard mode, like every other `$` keyword.

## Initialization Blocks

`$init` blocks run exactly once when the script first starts, guarded by a flag
so they never execute again, even if the script re-enters `state_entry`.

```
$init {
    llListen(PUBLIC_CHANNEL, "", NULL_KEY, "");
    setupMap();
}
```

Named `$init` blocks can be associated with a specific function: a named
`$init name { ... }` block is emitted in `state_entry` if and only if
function `name` was not eliminated as dead code.  If `name` is reachable
anywhere in the script, the block always runs at startup; if the optimizer
removes `name` as unreachable, the block is silently dropped with it.

A `return;` inside an `$init` block leaves **that block**, not `state_entry`.
The blocks are spliced into `state_entry` one after another, so a `return`
that abandoned the whole event would drop every later initializer; instead it
behaves exactly as a `return` inside a void `$inline` function body does, and
is compiled the same way -- as a jump to the end of the block.  Everything
after the block still runs.

```
$init {
    if (!llGetInventoryNumber(INVENTORY_NOTECARD)) return;  // skip the rest
    readConfig();                                           // of THIS block
}
$init { llListen(PUBLIC_CHANNEL, "", NULL_KEY, ""); }       // still runs
```

`return expr;` is an error there -- an `$init` block yields no value -- and so
is `$return`, which means "return from the caller of this `$inline` function"
and has no caller to return from.

`$returnSwitch` is an error there too.  Its cases return from the enclosing
function or event, and inside an `$init` block that event is `state_entry` --
so it would abandon every later `$init` block and the rest of `state_entry`,
which is the opposite of what a plain `return;` does there.  Use a plain
`$switch` and let the block fall off its end.  (A `$returnSwitch` inside an
`$inline` function *called* from an `$init` block is fine: it returns from that
function, and the rest of the initialization still runs.)

### Computed Global Initializers

Standard LSL requires global initializers to be constants.  In eLSL, a
global whose initializer does not fold to a compile-time constant is
declared bare and assigned from a synthesized unnamed `$init` block --
so it is set once at `state_entry`, before any user `$init` code runs,
in declaration order:

```c
string tag = llChar(9) + "x";   // becomes: string tag;  +  $init { tag = llChar(9) + "x"; }
integer n = 40 + 2;             // still folds: integer n = 42;
```

The usual `$init` machinery applies: the once-only guard is added when
the default state can be re-entered, and everything is optimized after
injection.

One such initializer may read another: they are assigned in **dependency
order**, so a global is set before anything that reads it, whatever order the
declarations are in.  (Reading a global declared BELOW is an eLSL extension: SL
refuses `integer a = b; integer b = 1;` with "Name not defined within scope".
elslc hoists such an initializer, so what it emits is valid.)

```c
string greeting = "hi " + who;   // assigned second, and sees who
string who = llKey2Name(llGetOwner());
```

Only these hoisted globals need the ordering -- one whose initializer folds to a
constant is a real LSL global and is set before `state_entry` runs, and one with
no initializer is zero.  Two limits are worth knowing:

- A **cycle** (`a` reads `b`, `b` reads `a`) has no valid order and is an error.
- A global's initializer cannot name the global itself: `integer x = x + 1;` at
  global scope is `E1005: x: undefined`, as SL refuses `integer x = x;` (see
  [A Local's Own Initializer](#a-locals-own-initializer); a global, like a local,
  is in scope from the end of its declaration).  It used to read the type's
  default and compile (C119).
- Reordering moves side effects with it, so if an initializer that must move has
  side effects, elslc reports the forward reference instead of guessing and asks
  you to order those two declarations yourself.

A dependency that runs through a function call (`integer a = f();` where `f`
reads a global assigned later) is not visible to this analysis.

## String and List Slicing

eLSL provides Go-style slice syntax for strings and lists.  The transpiler
expands these to the appropriate `ll` function calls.

| eLSL expression    | LSL equivalent                             |
|--------------------|--------------------------------------------|
| `str[i]`           | `llGetSubString(str, i, i)`                |
| `str[i:j]`         | `llGetSubString(str, i, j)`                |
| `str[:j]`          | `llGetSubString(str, 0, j)`                |
| `str[i:]`          | `llGetSubString(str, i, -1)`               |
| `str[i:j] = s`     | `llInsertString(llDeleteSubString(str,i,j), i, s)` (`llStringLength(str) + i` for a negative `i`) |
| `list[i]`          | `llList2String(list, i)` (string context)  |
| `Type(list[i])`    | `llList2Type(list, i)`                     |
| `list[i:j]`        | `llList2List(list, i, j)`                  |
| `list[i] = v`      | `llListReplaceList(list, (list)v, i, i)`   |
| `list[i:j] = sub`  | `llListReplaceList(list, sub, i, j)`       |

When a slice is used in an assignment context with a typed target variable,
the correct `llList2X` function is chosen automatically based on the variable
type.

**Note:** eLSL slice ranges are inclusive on both ends.  `str[1:2]` on
`"abcd"` yields `"bc"`, whereas Go's `s[1:2]` yields `"b"`.  Negative indices
count from the end: `str[-1:]` is the last character.

A negative START in a string replace counts from the end too:
`s[-3:-1] = "ZZ"` on `"hello"` gives `heZZ`.  `llInsertString` itself clamps a
negative position to 0 (so the bare formula above would give `ZZhe`), and the
compiler passes `llStringLength(s) + i` instead when `i` is a negative constant,
and `i + (i < 0) * llStringLength(s)` when `i` is only known at runtime.

**Side-effect indices:** the string replace form `str[i:j] = s` expands to
`str = llInsertString(llDeleteSubString(str,i,j), i, s)` which references
`i` twice, and the single-index list assignment `list[i] = v` expands to
`llListReplaceList(list, (list)v, i, i)` -- `i` twice again.  If `i` is a
pure "simple math" expression (a constant, a variable read, or any
combination of them under arithmetic/comparison operators, e.g. `i + 1`),
it is left duplicated; evaluating it twice is harmless.  If `i` could have a
side effect (a function call, `++`/`--`), the compiler hoists it into a
synthesized temporary so it is evaluated exactly once.

**Order of evaluation in an element or slice assignment:** the target index
runs BEFORE the value, and the start index before the stop index.  This holds
for `L[i] = v`, `L[i:j] = v`, `s[i] = v` and `s[i:j] = v`, whatever `v` is -- a
call, another element read, a slice:

```c
L[a()] = L[b()];    // a, then b
L[a()] = b();       // a, then b
L[a():c()] = [b()]; // a, c, then b
```

The same rule holds for a variable the value changes: after `L[i] = i++;` the
element written is the one `i` named BEFORE the increment, and a global index
is read before a value call that changes it.  It is the rule struct-array
element writes follow (see [The index is evaluated before the right-hand
side](#the-index-is-evaluated-before-the-right-hand-side)).  (The lowered `llListReplaceList(L, v, i, j)` runs `v`
first, so the compiler lifts the index into a temporary local when the index
and the value could affect each other; an index and a value that cannot --
`L[i] = L[j]`, `L[i] = f(x)` with a local `i` -- compile with no temporary.)
One shape is refused: a LIST assignment in a loop's condition or step
(`while ((L[a()] = b()) != [])`) whose index and value interact is `E3041`,
because the temporary cannot be declared in front of the value there; assign
the index to a local inside the loop and use that.

## Structures

The `$struct` keyword declares a compile-time record type.  Each struct is a
fixed-width collection of primitive LSL fields (integer, float, string, key,
vector, rotation).  The compiler maps every struct variable to a plain LSL
`list`; field accesses become `llList2X` and `llListReplaceList` calls.  No
struct construct survives into the generated output.

### Type Declaration (global only)

```
$struct Point {
    X integer
    Y integer
}
```

Field types must be primitive.  `list` and nested `$struct` are not allowed.
Field names must be unique within a struct; struct names must be unique across
all globals.

### Singleton variable

Struct variables may be declared at global scope or inside any block:

```
$struct Point p;                              // list p = [0, 0];
$struct Point p = $struct Point{X: 3, Y: 4}; // list p = [3, 4];
$struct Point q = p;                          // list q = p;  (copy)
```

Field initializers may be in any order.  Omitted fields receive the zero value
for their type (`""`, `0`, `0.0`, `(key)""`, `ZERO_VECTOR`, `ZERO_ROTATION`).

Reading and writing fields:

```
integer x = p.X;   // integer x = llList2Integer(p, 0);
p.Y = 10;          // p = llListReplaceList(p, [10], 1, 1);
p.X++;             // p = llListReplaceList(p, [llList2Integer(p, 0) + 1], 0, 0);
```

`++` and `--` on an integer or float field are the compound assignment
`p.X += 1`, written the short way; a field of any other type refuses them, as
Second Life refuses them on a variable of that type.  Their VALUE is not
available -- `x = p.X++`, `f(p.X++)` and `while (p.X++)` are refused -- because
what the increment becomes is an assignment to the backing list, whose value is
the list.  Read the field into a local, change that, and assign it back.

A vector or rotation field may be used one component at a time.  A field read
lowers to `llList2Vector(...)`, and LSL will not take a component of a call, so
the compiler declares the local that component needs:

```
$struct Body { Pos vector }
$struct Body b;

float y = b.Pos.y;     // vector __v = llList2Vector(b, 0);  float y = __v.y;
b.Pos.x = 3.0;         // vector __v = llList2Vector(b, 0);  __v.x = 3.0;
                       // b = llListReplaceList(b, [__v], 0, 0);
b.Pos.z++;             // the same read / set / write-back
```

An array field works the same way, index and all:

```
$struct Body []bs;

float y = bs[i].Pos.y;
bs[i].Pos.x = 3.0;
```

An index that may have a side effect -- `bs[next()].Pos.x = 3.0` -- is evaluated
once, into a local of its own, because the write-back needs that same index a
second time.  That local goes in front of the enclosing statement as well, so an
array write or element extraction with such an index is refused in a loop
condition or a `for` clause, where it would be evaluated once for the whole loop
and every iteration would then address the entry the first one named.

That local goes in front of the enclosing statement, so a few positions cannot
have one and are refused rather than guessed at: a loop condition or `for` post
clause (the local would be evaluated once and the clause once per iteration), a
global initializer (there is no block to declare it in), a read that would have
to move ahead of a call in the same statement, a write (`=`, `+=`, `++`, `--`)
that is not a statement of its own, and a read whose side-effecting index would
be carried ahead of something the same statement evaluates first.  Each refusal
names the remedy, which is always the same local written by hand.

### Array variable

An array variable holds a sequence of struct instances packed end-to-end in
one flat list.  Array variables may also be declared inside a block.

```
$struct Point []points;                       // list points = [];

// Initialiser with literal elements:
$struct Point []pts = {
    $struct Point{X: 1, Y: 2},
    $struct Point{X: 3, Y: 4}
};                                            // list pts = [1, 2, 3, 4];

// Append one element at runtime:
points += $struct Point{X: n, Y: m};         // points += [n, m];

// Read element i (0-based):
integer x = points[i].X;                     // llList2Integer(points, 2*i + 0)
integer y = points[i].Y;                     // llList2Integer(points, 2*i + 1)
```

The element count is `$len(points)`: applied to a struct array, `$len`
already divides the underlying list length by the number of fields, so it
yields the number of struct elements directly (`llGetListLength(points) / 2`
for this two-field `Point`).

### Extracting elements and slicing

A single struct element can be extracted from an array into a singleton
variable, and a contiguous range of elements can be extracted into a new array
variable.  Index arithmetic (multiplying by the field count) is emitted
automatically.

```
$struct Point e = points[i];        // list e = llList2List(points, i*2, i*2+1);
$struct Point []sub = points[i:j];  // list sub = llList2List(points, i*2, (j+1)*2-1);
```

The slice bounds follow LSL's inclusive convention: `points[i:j]` includes
elements `i` through `j`.  The extracted singleton or array can be used with
all normal struct field-access syntax.

A whole element may also be **assigned** from a struct value of the same type:

```
points[i] = e;                       // list: llListReplaceList(points, e, i*2, i*2+1)
points[i] = $struct Point{X: 3, Y: 4};
```

The right-hand side must be a single struct of the array's element type -- a
struct literal or a struct singleton variable.  A struct-array value, a
different struct type, or a plain list is rejected at compile time (assign the
fields individually with `points[i].Field = ...` for anything else).  Range
writes (`points[i:j] = sub`) are not supported.

#### An index out of range

By default an index past the end of a struct array is not checked.  Reading
`$struct E e = arr[k]` yields `[]` (so `e.F` reads as the field type's zero
value), and a field write `arr[k].F = v` is an `llListReplaceList` past the end
of the list, which APPENDS the single value `v` to the flat list.  The list's
length is then no longer a multiple of the record width and every later element
is misread, so guard an index that may be out of range with `$len(arr)`.
(A negative index in range counts from the end and does name the right
field, since the arithmetic is on the flat list.)

#### `#pragma bounds-check` -- checking indexes while you develop

`#pragma bounds-check` (or `-P bounds-check`) makes every single-element
access to a struct array check its index at run time: field reads and writes
(`arr[k].F`, `arr[k].F = v`, `+=` and the other compound forms, `++`/`--`,
`arr[k].V.x = e`), element extraction (`$struct E e = arr[k]`) and
whole-element writes (`arr[k] = e`).  An index outside `0 <= k < $len(arr)` is
reported to the owner and the access is made harmless:

```
bounds-check: line 12: pts[5] is out of range (2 elements); write skipped
bounds-check: line 14: pts[-1] is out of range (2 elements); read as empty
```

A failed write is skipped, so the array keeps its shape; a failed read gives the
field type's zero value (an extracted element is `[]`), which is what an
unchecked read past the end gives anyway.  The script carries on rather than
halting, so one run shows every bad access, not just the first.  An index in
an `#include`d file is reported as `file:line`.

- **A negative index is reported**, even one that unchecked would name an
  element counted from the end.  The usual way to get one is a `$find` that
  found nothing: `idx, $_ = $find(arr, ...)` binds `-1`, and unchecked
  `arr[idx].F = v` silently writes the LAST element.  Write `$len(arr) - 1` for
  the last element.
- **A constant index is checked too.**  A struct array's length is a run-time
  property (`arr += ...` grows it), so the compiler cannot tell a constant
  index is in range, and it does not warn about one.
- A read-modify-write (`arr[k].F += v`, `arr[k].F++`, `arr[k].V.x = e`) checks
  its index once, and reports once.
- A range read (`arr[i:j]`) is not checked: `llList2List` clamps it, and it
  cannot break the array.

**Use it while developing and testing, and turn it off for production.**  It
costs memory: the checking goes through two small helper functions, each about
1 KB and emitted only if used, and every checked access becomes a call to one
of them with the array name and line as a string -- roughly 35 bytes more per
field write and 50-100 bytes more per read than the unchecked code.  Without the
pragma none of this is emitted and the generated code is exactly what it would
otherwise be.

#### The index is evaluated before the right-hand side

When a struct-array write has side effects on BOTH sides, the **index runs
first**:

```
arr[k()].V = <f(), 0.0, 0.0>;      // k() runs, then f()
```

`arr[i].F = e` has no LSL counterpart -- LSL has no assignable indexed
expression -- so this is a rule eLSL chooses rather than one Second Life can be
asked about.  The index is what says WHICH element the assignment names, and
settling the target before computing the value is both plain left-to-right
source order and what every language with an indexed assignment does.  SL's own
measured rule (call arguments left to right, binary operands right to left) is
about operands that are both values, and cannot answer a question its grammar
cannot pose.

The rule holds for every spelling of the write -- `arr[k()].V = e`,
`arr[k()].V.x = e`, the `+=` forms, `arr[k()].F++`, and the whole-element
`arr[k()] = e` -- and the full order for the component form is: index, then
right-hand side, then the field read, then the write-back.

### Searching arrays with $find

`$find(arr, Field: value)` locates the first entry in a struct array `arr`
whose `Field` equals `value`.  As an expression it yields the matched entry
(or `[]` if no entry matches):

```
$struct Person *match = $find(people, ID: who);
if (match != []) {
    llOwnerSay(match.Name);
}
```

A two-target statement form binds the matched element's index and entry in
one search:

```
integer idx;
$struct Person *e;
idx, e = $find(people, ID: who);
if (idx != -1) {
    people[idx].Age = e.Age + 1;
}
```

Either target may be discarded with `$_` (or bare `_` under `#pragma $_`,
see [`$range`](#range----strided-list-iteration)) when only the index or only
the entry is needed:

```
idx, $_ = $find(people, ID: who);  // index only
$_, e   = $find(people, ID: who);  // entry only
```

Apart from `$_`, each target must be a plain variable name: a component or a
field cannot be bound, and `v.x, e = $find(...)` is refused (E3030) rather
than -- as it once was -- accepted with the `v.x` target silently dropped.
Bind a plain variable and copy from it.  The same rule holds for the
`$range`/`$egnar` loop targets, and `:=` likewise declares a plain name only.

Both forms lower to a single `llListFindStrided` call; the expression form
additionally shares one generated helper function across all `$find` uses in
the script.

**Caveat:** `llListFindStrided` is type-sensitive (`key != string`), and a
`key`-typed field initialized from a global struct literal is stored as a
plain `string` (see Limitations above).  Populate any struct array you intend
to `$find` on a `key` field via runtime appends/assignments
(`arr += $struct T{...}`), not global literal initializers.

A field *assignment* converts like a literal does: `p.Id = s` (string into a
`key` field) stores a key entry, and `p.Name = k` (key into a `string` field)
stores a string entry, so `$find` by key finds an element whose `Id` was
assigned from a string.

### Keyword spelling

`$struct` is always available.  The bare keyword `struct` is enabled with
`#pragma $struct`.

Without the pragma, `struct` remains a valid user identifier and any existing
scripts that use it as a function or variable name continue to compile.

### Struct function parameters

Singleton and array struct types may be used as function parameters.  The
parameter is treated as a plain `list` in the generated code, but field access
syntax works inside the function body:

```
show($struct Point p) {
    llOwnerSay(string(p.X));      // llList2Integer(p, 0)
}

sumX($struct Point []pts) {
    llOwnerSay(string(pts[0].X)); // llList2Integer(pts, 0)
    llOwnerSay(string($len(pts)));
}
```

Lists in LSL are passed by value, so modifying a parameter does not affect
the caller's variable.

### Limitations

- No struct-typed function return values (planned as future work).
- Variable-index array access (`points[i].X`) emits a multiplication at
  runtime (`2*i + 0`).  For small structs in tight loops this is cheap; wide
  structs with many fields incur proportionally more work.
- Range writes on struct arrays (`arr[i:j] = sub`) are not supported; they are
  rejected at compile time.  Single-element writes (`arr[i] = e`) are supported
  when the right-hand side is a struct of the array's element type.
- Single-element array access (`arr[i].X`, `arr[i].X = v`, `arr[i].X += v`,
  `arr[i] = e`, and singleton extraction `Point e = arr[i]`) duplicates the
  index `i` in the
  lowered list calls.  A pure "simple math" index (a constant, a variable
  read, or an arithmetic combination such as `i + 1`) is left duplicated --
  evaluating it twice is harmless.  An index that could have a side effect
  (e.g. `arr[bump()]`) is hoisted into a synthesized temporary so it is
  evaluated exactly once.

## Stencils

A `$stencil` writes a bundle of per-instance state and functions once and
stamps it out per instance at compile time -- LSL has no closures or
references, so "an instance of something" can otherwise only be made by
copying code with different names.  Each instantiation compiles to exactly
the code that would have been written by hand: there is no runtime
representation at all.

Members are declared and referenced with a leading-dot marker inside the
body; unmarked names refer to the enclosing global scope as usual, so a
member `.Foo` and a global `Foo` are distinct and both stay accessible
(there is no shadowing).

```
$stencil newDialog(integer .base = 0x80000) {
    integer .Chan;
    integer .Handle = -1;

    integer .NewChan() {
        .Chan = ((integer)llFrand(0x7000000) + .base);
        if (.Handle != -1)
            llListenRemove(.Handle);
        .Handle = llListen(.Chan, "", llGetOwner(), "");
        return .Chan;
    }

    .CloseChan() {
        if (.Handle != -1) {
            llListenRemove(.Handle);
            .Handle = -1;
        }
    }
}

newDialog(Magic);             // instance Magic; .base = 0x80000
newDialog(Wizard, 0x100000);  // instance Wizard; .base = 0x100000
```

An instantiation is `stencilName(Instance, args...);` at global scope.  The
stencil must be declared before it is instantiated, and the instance name
becomes fully reserved -- it cannot be declared or referenced as anything
else at any scope.  Members are then reached as `Instance.Member`:

```
integer c = Magic.NewChan();  // member call
Magic.CloseChan();
llOwnerSay((string)Wizard.Chan);   // member variable
llOwnerSay((string)Wizard.base);   // const formal, folds per instance
```

`Magic.Chan` is a single flat global identifier (its base can never be
confused with a vector or struct access: if `Magic` names an instance there
is no fallback).  Stamped members are ordinary globals in every respect:
they may be forward-referenced, unreferenced members are removed by dead
code elimination exactly like unreferenced hand-written code (so a stencil
library may over-provide), `shrink-names` renames them, and
member functions are auto-inline candidates.  Member vectors and lists work
too: `P.Pos.x`, `K.Items[1]`, `K.Items[0] = "z"`.

**Formals are constants.**  Every instantiation parameter is a typed
compile-time constant member fixed at instantiation (`integer .base =
0x80000` declares `.base` with a default); it folds away like a `$const`
and may also be read from outside (`Magic.base`).  Assigning to a formal is
a compile error.  Anything runtime-varying should be an ordinary function
argument.

A stencil body may contain global variables, functions, and `$const`
declarations -- all marked.  It may not contain states, event handlers,
`$event`, `$getPrimNames`, unmarked top-level declarations, or another
stencil declaration or instantiation.  Marked names are only meaningful for
members: a marked local, parameter, or label is a compile error.  The body
is checked once, at the declaration, so errors point at the stencil itself.

**Output naming.**  Emitted LSL cannot spell a dot in an identifier, so a
member is written out as `Magic__Chan` (dot becomes `__`).  This is purely
an output spelling: `Magic__Chan` is never a declared identifier inside the
compiler, so a user identifier that happens to spell `Magic__Chan` is NOT
detected as a conflict -- the emitted script would fail to compile in
Second Life with a duplicate-identifier error.  `__` in your own
identifiers remains allowed, but be aware it can collide with stencil
output naming and cause difficult-to-diagnose errors.  (Under
`shrink-names` members are renamed and the `__` spelling
never appears.)

The event-side idiom: a stencil cannot contribute clauses into an event
handler, so export a consume-style member and dispatch in one line per
instance:

```
default {
    listen(integer chan, string name, key id, string msg) {
        if (chan == Magic.Chan)  { /* ... */ }
        if (chan == Wizard.Chan) { /* ... */ }
    }
}
```

See `Documentation/Stencil-Design.md` for the full design, including the
deliberately deferred extensions (shared members, instance-as-parameter,
`string(.)`).

## Formatted and Raw Strings

**Formatted strings** embed expressions directly into a string literal,
eliminating the repetitive casting and concatenation that LSL requires:

```
// eLSL
llOwnerSay(%"The value of num: %{num}.  Label: %{label}");

// LSL equivalent
llOwnerSay("The value of num: " + (string)num + ".  Label: " + label);
```

The parts of a formatted string are evaluated RIGHT to left, like the operands
of the `+` chain it becomes, so `%"%{x} %{x = 5} %{x}"` with `x` at 1 reads
`5 5 1`: the last `%{x}` is read before the assignment runs.  A part with a side
effect therefore sees the parts to its right already done.  `%%` is not an
escape: `%"100%% %{x}"` yields `100%% ` followed by the value.

**Raw strings** are delimited by backticks and require no escaping of
embedded double quotes.  Note: raw strings cannot contain backticks, as they
have no escape syntax:

```
string json = `{"key": "value"}`;
```

Formatted and raw strings can be combined:

```
llOwnerSay(%`Result: "%{value}"`);
```

## Linkset Data Native Syntax

LSL's Linkset Data API requires long function-call syntax.  eLSL provides
concise native syntax:

| eLSL                        | LSL equivalent                                    |
|-----------------------------|---------------------------------------------------|
| `$data[k]`                  | `llLinksetDataRead(k)`                            |
| `$data[k] = v`              | `llLinksetDataWrite(k, v)`                        |
| `$data[k, p]`               | `llLinksetDataReadProtected(k, p)`                |
| `$data[k, p] = v`           | `llLinksetDataWriteProtected(k, v, p)`            |
| `$delete($data, k)`         | `llLinksetDataDelete(k)`                          |
| `$delete($data, k, p)`      | `llLinksetDataDeleteProtected(k, p)`              |
| `$deleteFound($data, pat)`  | `llLinksetDataDeleteFound(pat, "")`               |
| `$deleteFound($data, pat, p)` | `llLinksetDataDeleteFound(pat, p)`              |
| `$find($data, pat)`         | `llLinksetDataFindKeys(pat, 0, 65536)`            |
| `$find($data, pat, s)`      | `llLinksetDataFindKeys(pat, s, 65536)`            |
| `$find($data, pat, s, c)`   | `llLinksetDataFindKeys(pat, s, c)`                |
| `$keys($data)`              | `llLinksetDataListKeys(0, 65536)`                 |
| `$keys($data, s)`           | `llLinksetDataListKeys(s, 65536)`                 |
| `$keys($data, s, c)`        | `llLinksetDataListKeys(s, c)`                     |
| `$cap($data)`               | `llLinksetDataAvailable()`                        |
| `$len($data)`               | `llLinksetDataCountKeys()`                        |

The reads (`$data[k]`, `$data[k, p]`, `$find`, `$keys`, `$cap`, `$len`) are
primaries: a cast may stand directly in front of one, as in
`(integer)$data["count"]` or `(integer)$len($data)`.  The writes and deletes
(`$data[k] = v`, `$delete`, `$deleteFound`) are expressions of their own and
take no cast.

### Pattern matching semantics

`$find` compiles to `llLinksetDataFindKeys`; that function, along with
`llLinksetDataDeleteFound` and `llLinksetDataCountFound`, takes a regular
expression `pat`.  Second Life matches it with
Boost.Regex in POSIX-Extended mode over the raw UTF-8 **bytes** of each key,
with ASCII-only character classes and case folding.  The `elslsim` simulator
reproduces this behaviour (byte-oriented matching, the Boost escapes `\l \u \e
\< \>`, `match_not_null` -- a pattern that can only match the empty string
selects nothing -- leftmost-longest alternation, and SL's grammar rejections),
verified against live SL by a differential fuzzer.

**Known limitation:** `\<` and `\>` are *directional* word-start and word-end
boundaries in Boost, but the simulator's RE2 engine has only the bidirectional
`\b` and no lookaround to distinguish them.  The simulator therefore approximates
both as `\b`, which is slightly **too loose** -- a `\<` (or `\>`) may match at the
wrong end of a word.  This affects only patterns that use `\<`/`\>`; every other
construct matches live SL exactly.

### Password semantics of `$deleteFound`

The second argument to `$deleteFound` (the `llLinksetDataDeleteFound` pass) is
matched **exactly** against each key's protection, and it defaults to `""`.
A key matching `pat` is deleted only when the supplied pass equals the password
the key was written with; an unprotected (open) key counts as having the empty
password.  So `$deleteFound($data, pat)` deletes only *open* keys matching `pat`
and leaves every protected key alone, while `$deleteFound($data, pat, "pw")`
deletes only keys protected with exactly `"pw"` and does **not** touch open keys.
There is no "delete everything I can reach" pass value.  The returned list is
`[deleted, matched-but-skipped]`: the number of keys removed, followed by the
number that matched `pat` but were left because their password did not match.
(Live-confirmed on Agni; see `sl_bench/verify-lsddf.lsl`.)

## Preprocessor and Metaprogramming

### Pre-Processor Directives

eLSL has a C-inspired pre-processor.  Pre-processor lines begin with `#` in
column 0.

| Directive              | Meaning                                         |
|------------------------|-------------------------------------------------|
| `#include "PATH"`      | Insert the contents of PATH as input            |
| `#import "PATH"`       | Like `#include` but unwraps eLSL source stored in a compiled output file |
| `#define ID [VALUE]`   | Define a macro                                  |
| `#undef ID`            | Remove a macro definition                       |
| `#ifdef ID` / `#ifndef ID` | Conditional compilation                    |
| `#else` / `#endif`     | Conditional compilation delimiters             |
| `#error MSG`           | Emit a compile-time error                       |
| `#repeat N` / `#endrepeat` | Repeat the enclosed code N times          |
| `#pragma NAME ...`     | Set a pragma (see Pragmas below)                |
| `#path "PATH"`         | Override the path used in diagnostic messages   |
| `#line NUMBER`         | Override the current line number                |

### Pragmas

Pragmas are set with `#pragma NAME` in source or with `-P NAME` on the
command line.  A pragma applies from the point it appears to the end of the
file.

| Pragma              | Effect                                                   |
|---------------------|----------------------------------------------------------|
| `auto-inline`       | (Experimental) Automatically inline functions whose CIL body-size cost breaks even against inlining at all call sites |
| `bounds-check`      | Check every struct-array element index at run time and report a bad one with `llOwnerSay`, skipping the write (see "`#pragma bounds-check`" under Structures).  For development: it costs about 1 KB per helper plus a call per access, so turn it off for production |
| `escapes`           | Enable numeric string escapes: `"\007"` (three octal digits), `"\x07"`, `"\u0007"`, `"\U00000007"` -- each with a strict digit count, naming a Unicode code point (see String Escapes below) |
| `elide-assignments` | Remove assignments that are overwritten before being read |
| `full-float`        | When constant-folding a `(string)` float cast, write the full-precision value instead of Second Life's lossy 7-significant-digit form |
| `keep-precision`    | Never change the precision of a float value: keep every guard that declines an optimization only to keep the last bits of a value that is not exactly a float32, and refuse to splice, cache or inline a `float` function's result where the width SL returns it at could matter (see "Float Precision Is Not Kept by Default" and [Documentation/Floats.md](Documentation/Floats.md)) |
| `no-elide`          | Disable dead-VARIABLE and dead-global elision.  Unreachable code is still removed |
| `no-optimize`       | Disable the entire optimization pipeline.  The output is then closer to the source you wrote: a negative numeric literal keeps its minus (`integer q = -3;`, `integer r = -7;`) instead of being printed as the unsigned 32-bit form an optimized build uses (`4294967293`), at global and local scope alike; parentheses written around a literal survive (`integer a = (5);`) instead of being dropped by the parser; and a `$const` or `$enum` start value reaches its uses as the expression it was declared with rather than as the value that expression folds to (`$const DAY = 60 * 60 * 24;` used in a body emits `60 * 60 * 24`).  Every binary operator over constants survives too (`"" + "MBD" + "access"`, `1 << 9`) -- as it always did in this mode, but since P1/U7 that is because the parser folds nothing in ANY mode rather than because this pragma suppressed it.  A global initializer is the exception: SL's grammar admits no parenthesis and no operator there, so an initializer that will fold is still folded in every mode |
| `no-warn`           | Stop warning about the code from here to `#pragma -no-warn` (see "Silencing a warning" below); from the command line, `-P no-warn` silences the whole compile |
| `standard`          | Accept only standard LSL syntax; reject all eLSL extensions (set by `--std`).  Since P1/U7 this also refuses a COMPUTED global initializer (`integer X = 3 + 4;`, `list X = [1 + 1];`) with `E5002`, which SL refuses too; it used to slip through because the parser had folded the arithmetic before the check ran |
| `shrink-names`       | Rename all user-defined identifiers to the shortest possible names: names that cost code bytes (globals, functions, parameters, states) first, by usage frequency, then locals; parameters and locals reuse names across functions |
| `unused-params`      | Remove function parameters that are never read (warns)   |
| `verify-output`      | Re-check the generated code with elslc's own front end and report anything wrong with it as an internal error (see The output guard below) |
| `verify-tree`        | Check the internal AST invariant after every optimizer pass instead of only at the coarse points, and name the pass that broke it (see The tree guard below) |
| `hoist`             | (Experimental) Promote frequently-repeated float constants to global variables |
| `merge-vars`         | Merge sibling-scope locals of the same type into one slot, and reuse parameter slots for body-level locals declared after the parameter's last read |
| `reorder-decls`      | Reorder the leading run of body-level declarations by usage frequency so the most-used locals land in the cheap 1-4 fast-slot window |
| `print-call-tree`   | Dump the function call tree as a comment in the output   |
| `print-tree-pre`    | Dump the AST before optimization as a comment            |
| `print-tree-post`   | Dump the AST after optimization as a comment             |
| `show-debug`        | Enable verbose internal debug output                     |
| `show-savings`      | Add comments showing the savings                         |
| `show-size`         | Ask elslhelper to prepend the predicted-size comment to the uploaded script, as its `--size` flag does; the compiler only records the request |
| `show-inline`       | Add comments showing what was inlined                         |
| `show-elides`       | Add comments listing every eliminated statement or variable |
| `show-source`       | Add comments showing the source file and line for each output statement |
| `show-walks`        | Add a comment table of how many AST walks reached each function, handler, state and block -- the `--walks` report in the output (see "`#pragma show-walks`" below) |
| `show-walks-inline` | Add each function's, handler's, state's and block's walk count as a trailing `// walks:` comment on the line that opens it |
| `provenance`        | Append a trailing `//# file:line:function[:name]` to every output line tracing it to its original source -- inlined lines name the inlined function, and a merged-variable slot lists all its origins |
| `show-refs`         | Add a cross-reference tree to the output                 |
| `enhanced`          | Enable aliases for the most common `$` keywords          |
| `$IDENTIFIER`       | Make `IDENTIFIER` an alias for `$IDENTIFIER`             |
| `-$IDENTIFIER`      | Remove the alias                                         |
| `-name`             | Disable form of a lex-time pragma (`-enhanced`, `-show-debug`, ...) -- see "Disabling a pragma" below; only well-defined at the top of the script |

#### `#pragma no-warn` -- silencing a warning

A warning is a question, and once you have answered it the compiler should stop
asking.  `#pragma no-warn` suppresses the warnings elslc raises about your
program from where it appears until `#pragma -no-warn`:

```lsl
#pragma no-warn
llSetPrimitiveParams(rules);      // yes, I know; the Fast variant is not what
#pragma -no-warn                  // this prim needs
```

Unlike every other pragma this one is POSITIONAL -- where you put it is the
whole point -- so the same call warns above the region and below it.  A region
left open runs to the end of the file it was opened in and does not leak into a
file that `#include`d it.  From the command line (`-P no-warn`) there is no
position to anchor to, so it silences the whole compile.

It covers the warnings the compiler raises about your code: deprecated calls
(`W9202`, `W9203`), a state change that will not end the handler (`W9200`,
`W9204`), raw control bytes in a string literal (`W9205`, `W9206`), a
`$break` in a `$case` that leaves the enclosing loop (`W9208`), and a use of
the value of `integer *= float` (`W9214`, `W9215`).  It
deliberately does NOT cover `$warn("...")`: that message is one you asked for,
and dropping it would be losing it rather than suppressing it.  Nor does it
cover `--pp`'s `W9209`-`W9213`, which are about the output rather than your
code.

#### `#pragma verify-output` -- the output guard

Set this when you suspect the compiler rather than your script.  elslc takes the
LSL it just generated and puts it back through its own front end -- the parse
plus every semantic check, which is exactly what `elslc --std --noopt` does to a
file -- and if the result is not a legal program it says so:

```
myscript.lsl:14:0 E1037: internal error: generated code failed to re-parse: f: undefined
```

The position is a line in *your* source, not in the generated text: the guard
re-emits the program annotated with each statement's origin to work out which
line produced the fault.  Any such message is a bug in elslc.  Please report it.

That attribution is kept only when it reproduces the failure -- the annotated
re-parse is not the text elslc emitted, and an error only *it* can produce would
name a construct that is perfectly correct.  When it does not reproduce it, the
message is unchanged and the position falls back to a line in the generated
text, with a note saying so:

```
myscript.lsl:0:0 E7043: internal error: source attribution failed, so the
position reported above is in the generated code and not in your source: ...
```

Keep it on permanently by putting `.pragma += verify-output` in your `.elslrc`.

It is **off by default**, and the reason is worth stating.  The guard checks the
compiler, not your script, so its failure mode is refusing a program that is
perfectly good -- and a compiler that will not compile a correct script is a
worse thing to ship than one that misses a rare self-check.  Off by default
makes that trade yours to make.  eLSL's own test suite compiles every one of its
cases with the guard on.

**`--pp` is the exception: it forces the guard on, and you cannot turn it off.**
Verification is not an extra check there, it *is* the contract -- `--pp` promises
the output is the input, reformatted, and the guard is what checks that promise.
Without it a construct the pretty-printer cannot render is dropped or mangled
and the compile still reports success, which is worse than any false positive.
Note the consequence: `--pp` does not type-check its input, so if your script
has an error the guard is where you first meet it -- in the output, where elslc
cannot tell your fault from its own.  It says so rather than guessing:

```
myscript.lsl:63:0 E1037: --pp does not type-check its input, so this is a fault
in your script or in elslc; the emitted text does not compile: llGetListLerngth:
undefined
```

Compile the same file without `--pp` to find out which: a fault in your script
is reported there by the front end, in the ordinary way, at its real position.

The `--pp` re-check compiles the emitted text the way you would compile it --
with the optimizer.  Every other compile hands the guard the *optimizer's*
output, which is re-checked with the front end alone so that the optimizer never
runs on its own output; `--pp` does not translate, so there is no optimizer
output to protect and that rule does not apply.  It matters because some eLSL is
lowered by the optimizer rather than by the front end -- a `$stencil` argument
that a constant fold makes well-typed, or a `$error` the optimizer is expected to
elide -- so re-checking `--pp` output without it reported `E2005` or `E4006`
against scripts that compile cleanly.

What it does and does not tell you:

- it answers "is this a legal program", never "is it the same program".  A fold
  that changes a value, or an elision that drops a side effect, is a legal
  program and passes.
- the optimizer is not re-run on the output, deliberately: the guard checks
  emitted code with the front end, it does not re-run the machinery under test.
- the check runs before `shrink-names` does its renaming, and again on the final
  text if the renaming changed it.  Renaming every identifier apart would
  otherwise hide the scope-collision defects the guard is best at catching.

#### `#pragma verify-tree` -- the tree guard

Set this when **elslc crashes**.  It is the other half of `verify-output`: that
one checks the code elslc emitted, this one checks elslc's own working tree
between passes.

Every node in the AST is supposed to carry a lexer and a scope -- that is what
gives a diagnostic its source position and what makes a name lookup through the
node find anything.  A pass that builds a node out of nothing leaves one that
carries neither, and the damage surfaces much later, usually as elslc
dereferencing the missing lexer and dying with a Go stack trace that names a
pass which had nothing to do with it.

By default the check runs at the coarse points only -- once at the end of
translation, and once per optimizer round.  With this pragma it runs after
*every* pass, so the first thing you see is the pass that actually did it:

```
$ elslc -P verify-tree myscript.lsl
$test functions$:2:2 E7005: Missing lex in *script.IntConstant after (*Script).Rewrite
$test functions$:2:2 E7006: Missing scope in *script.IntConstant after (*Script).Rewrite
```

The position is elslc's own preamble, not a line in your script, and it will be
the same one every time -- a node with no lexer has no position, so there is
nothing better to report.  The two useful parts are the node type and the pass.

With this pragma the check also compares every node's parent pointer with the
node that actually holds it (`E7045`), whenever no pass has marked the tree for
repair.  A node left pointing at the place it was moved FROM is the dangerous
kind of broken: a later rewrite through it edits the discarded copy and leaves
your program unchanged, without a crash.  That half runs only under
`verify-tree`, not in an ordinary compile, and the message carries a real
position, the node's own.

Any such message is a bug in elslc, not in your script.  Please report it, with
the pass name -- that is the part that saves the time.

It is **off by default** because it is not free: the per-pass check was 41% of
every whole-tree traversal elslc made, and paying that on every compile to guard
against a compiler bug that a re-run will diagnose anyway is the wrong trade.
Turn it on for the re-run.  Keep it on permanently with
`.pragma += verify-tree` in your `.elslrc` if you would rather have the
diagnostic than the speed.

#### `#pragma provenance`

A debugging aid that appends a trailing `//#` comment to every output line,
tracing it back to the original source: the file (empty for the main file), the
line, the function or event it was written in, and -- for variable
declarations -- the original name(s):

```lsl
    llOwnerSay("hello"); //# :3:say
    integer __ZZ0; //# :4:foo:x, :10:foo:found
```

Because the comment records the *original* function, an inlined statement names
the function it was written in (`say` above) rather than the one it now lives
in, and a `merge-vars` slot lists every variable merged into it.  Lines with no
source origin (purely synthetic ones) are left uncommented.  This is a
finer-grained companion to `show-source`, which prefixes only globals,
functions, and states with a `// file:line` line.

#### `#pragma show-walks` and `#pragma show-walks-inline`

The `--walks` report, in the output rather than on stderr, so it can be asked
for at the top of a script (or with `.pragma +=` in an `.elslrc`, or `-P`) --
including when the script is built inside Second Life, where stderr goes
nowhere.  Like `--walks` they are a diagnostic for the compiler, not for the
script: the counts show which parts of the tree the optimizer traverses
repeatedly.

`show-walks` puts the table after the other report comments, ahead of the code:

```
//:
//: Walks:
//:   walks  kind      position                   node
//:     472  block     optimizer-test.lsl:34:24   result: else
//:     467  block     optimizer-test.lsl:33:24   result: if
//:     ...
//:     192  script    -                          -
```

`show-walks-inline` puts each count on the line that opens its node, after the
brace, for reading the output in an editor:

```lsl
result(integer index, integer pass, string msg) { // walks: function 283, body 450
    if (index >= 0) { // walks: 461
        if (index < 32) { // walks: 467
            passedBits0 = passedBits0 | 1 << index;
        } else { // walks: 472
...
default { // walks: state 196
    state_entry() { // walks: event 197, body 220
```

A function or handler shares its opening line with its body, so that line names
both.  A block whose only statement is another block prints one pair of braces,
and its note adds the inner block's count (`// walks: 12, nested 14`).  With
`provenance` on, the walk note comes first and the `//#` comment stays the end
of the line.  Under a layout configured with no line breaks the note is a
`/* walks: ... */` comment instead.

The numbers are the ones `--walks` prints: both read the counts when the compile
is over, and neither reading adds to them.  Turning a report pragma on can add
walks of its own (`provenance` and `show-refs` walk the tree), so compare counts
only between compiles with the same pragmas.  Nodes with nowhere to put a note
are in the table only: a function the optimizer elided (it is not printed), and
a braceless body holding a label, such as `if (n) @L;`, which is printed without
braces.  Under `--pp` neither pragma prints anything -- nothing is optimized, so
there are no counts worth reading -- but both are written back with the other
source pragmas.

#### `#pragma enhanced`

The `enhanced` pragma is the same as the following pragmas:

*  `$alias`
*  `$break`
*  `$case`
*  `$const`
*  `$continue`
*  `$deprecated`
*  `$enum`
*  `$hasSideEffect`
*  `$init`
*  `$inline`
*  `$int`
*  `$len`
*  `$no_fold`
*  `$no_inline`
*  `$noSideEffect`
*  `$reference`
*  `$struct`
*  `$switch`

#### Disabling a pragma (`#pragma -name`)

Several lex-time pragmas have a **disable form** written with a leading `-`:
`-enhanced` and `-show-debug` (and the `-` form of the identifier-alias
pragmas).  The intended use is turning off something set in an `.elslrc` --
e.g. a project `.elslrc` that enables `enhanced` can be overridden for one
script:

```
#pragma -enhanced
```

Note the spelling is `-enhanced`, not `no-enhanced` (which is an unknown
pragma).

**Only well-defined at the top of the script.**  A lex-time pragma affects how
the lexer reads the text that follows it, so disabling one mid-script (after the
affected tokens have already been lexed, identifiers renamed, etc.) is undefined
behaviour -- put the disable at the very top, before any code.

### String Escapes (`#pragma escapes`)

Standard LSL recognizes only `\t` (which decodes to FOUR SPACES), `\n`,
`\"`, and `\\`; a backslash before anything else is dropped.  With
`#pragma escapes`, string literals (including `%"..."` formatted strings,
but not raw backtick strings) additionally accept:

| Escape         | Meaning                                    |
|----------------|--------------------------------------------|
| `\NNN`         | Code point from exactly three octal digits (`"\007"` is BEL) |
| `\xNN`         | Code point from exactly two hex digits     |
| `\uNNNN`       | Code point from exactly four hex digits    |
| `\UNNNNNNNN`   | Code point from exactly eight hex digits (`"\U0001F600"` is an emoji) |

Escapes are decoded at compile time and emitted as raw UTF-8 in the
generated LSL, which the Second Life compiler accepts (verified
in-world).  This gives invisible characters a reviewable spelling:

```c
const CmdPrefix = "\024";   // CTRL-T, previously a raw invisible byte
```

Wrong digit counts are compile errors, as are NUL, UTF-16 surrogates,
and code points beyond U+10FFFF.  Tab (U+0009) has no LSL literal
spelling at all (`\t` decodes to four spaces, and so does a raw tab), and
CR (U+000D) has only the raw byte (`\r` decodes to the letter `r`), which
elslc declines to write into generated source, so a literal containing
either is automatically lowered into a concatenation:
`"a\x09b"` compiles as `("a" + llChar(9) + "b")`, valid in any
expression context.  In a global initializer the assignment is hoisted
into a synthesized `$init` (see Computed Global Initializers).  Without
the pragma, string lexing is unchanged.

### Raw control bytes in a string literal

A string literal may contain a raw C0 control byte or DEL.  Second Life
accepts them and hands them back unchanged (measured in-world: `"A\x01B"`,
`"A\x0fB"`, `"A\x1bB"` and `"A\x7fB"` all round-trip byte for byte through
`llStringToBase64`), so elslc emits them unchanged too -- but it warns,
because such a byte shows as nothing in every editor:

```
W9205: cfg.lsl:12: string literal holds a raw 0x14 (DC4) byte -- it is
invisible in an editor; write $char(20) instead, or bracket the code with
#pragma no-warn / #pragma -no-warn to keep it as it is
```

Tab and newline are exempt: they are what a multi-line literal is made of.
CR is not exempt, and used to be: the lexer folded every `\r` into `\n`
before the warning could see one, which was itself a miscompile -- SL keeps
the byte.  NUL is already the "unterminated string" error.

A backslash immediately before such a byte gets its own warning (`W9206`).
Second Life DROPS the backslash and keeps the byte -- `"A\<0x0F>B"` is three
characters, not four -- so the backslash means nothing and only makes the
literal harder to read.

The warning is collapsed to one line per file per byte value, carrying the
count, because a control byte used deliberately is used a lot: a separator
byte can appear hundreds of times in one script, and the count is what tells
an author whether they are looking at a stray paste or their own design.

### Compile-Time Builtins

| Builtin              | Meaning                                              |
|----------------------|------------------------------------------------------|
| `$len(expr)`         | Length of a string, list, or `$data` key count; folded to a constant when the argument is constant |
| `$char(N)`           | Code point `N` as a single-character string literal; exactly `llChar(N)` (see below).  `N` may not be 0 |
| `$Inf`, `$NaN`       | +Infinity and NaN as float constants, usable anywhere a float literal is (see "`$Inf` and `$NaN`" below).  `-$Inf` is negative infinity |
| `__LINE__`           | Current source line number as an integer constant.  The number is substituted by the translation step rather than by the parser, so it appears in every compiled output (including `--noopt` and `--std`) while `--pp`, which does not translate, prints `__LINE__` back |
| `__PATH__`           | Current source file path as a string constant        |
| `__DATE__`           | Build date/time as a string (`YYYY:MM:DD-HH:MM:SS`) |
| `$error("msg")`      | Emit a compile-time error and stop compilation (an optimizer-reachability assertion; requires optimization, so it is rejected under `#pragma no-optimize`) |
| `$getPrimNames(...)` | Generate prim-detection helper functions             |
| `$used(func)`        | Weak function reference: TRUE if `func` survives dead-code elimination, FALSE if it was elided (see below) |
| `$warn("msg")`       | Emit "msg" as a `// warning:` comment ahead of the generated code if the directive survives dead-code elimination; the directive itself is removed.  Deprecation notices: a library function containing `$warn(...)` warns exactly when a script actually uses it.  Duplicates (e.g. from inlining) are reported once; under `#pragma no-optimize` nothing is elided, so every `$warn` fires |

`$char(N)` predates `llChar` existing in LSL, and the two must agree: it
folds to the UTF-8 encoding of code point `N`, yielding U+FFFD for a
surrogate, an out-of-range value, or U+FFFE or U+FFFF, exactly as `llChar`
does.  (Those last two are the only non-characters SL rewrites: `$char(0xFDD0)`
and `$char(0x1FFFF)` come back unchanged.)

Character zero is a compile error, in both spellings and in every mode:

```c
llOwnerSay("[" + $char(0) + "]");    // error: asks for character zero
llOwnerSay("[" + llChar(0) + "]");   // error: same
```

An LSL string cannot hold a NUL, so SL's own `llChar(0)` returns the empty
string.  Both used to fold to `""` silently, which left a script that asked
for a NUL with nothing to show for it and no diagnostic anywhere -- in the
source, in the emitted text, or at runtime.  Write `""` if an empty string
is what you want.  Only a *compile-time* zero is refused: `llChar(n)` for a
runtime `n` is ordinary LSL and still returns `""` when `n` is 0.

> **Changed 2026-07:** `$char` used to pack `N`'s bytes big-endian, which
> agreed with `llChar` only below 128 -- `$char(0x2123)` produced the two
> characters `"!#"` rather than U+2123, and `$char(233)` produced a lone
> 0xE9 byte, not valid UTF-8.  Code that relied on the packing to build a
> multi-byte string needs `$char` per character, or arithmetic of its own.

A value elslc will not write into a literal -- tab, whose four-space
decoding loses it outright, or CR, whose only spelling is an invisible raw
byte -- falls back to a runtime `llChar` call rather than corrupting the
literal or inventing a character no editor shows.  (NUL is the one that has no runtime spelling
either, which is why it is refused outright rather than deferred.)

### `$getPrimNames`

`$getPrimNames` declares an integer global per entry and fills each with the
link number of the prim of that name, at startup:

```c
$getPrimNames("Face" facePrim, ! "Back" backPrim, "Face" facePrim2);
```

It lowers to a `_getPrimNames()` function, called first thing from the
`default` state's `state_entry` (an `$init`), that walks the linkset once.  An
entry whose prim is not found stays 0.  Two entries naming the same prim name
get the first and the second prim of that name.  A `!` marks an entry as
required: if it is not found the script says `Required prim 'Back' is missing`
on `llOwnerSay`.

When at least one entry is required, the integer global `missingPrims` is
also declared, and holds the number of ENTRIES (required or not) that were not
found.  It counts names, not prims: a 45-prim linkset in which three requested
names are all found has `missingPrims == 0`.  With no `!` entry there is no
`missingPrims`, and naming it is an undefined-variable error.

The walk asks `llGetLinkName(1)` through `llGetNumberOfPrims()`, and a
single-prim worn attachment answers `NULL_KEY` for link 1 (the prim is link
number 0, as `llGetLinkNumber()` says), so there every variable stays 0 and a
required one is reported missing.  Only one `$getPrimNames` statement per
script is supported, and it is not allowed in a `$stencil` body.

### `$Inf` and `$NaN`

Both values LSL can hold and standard LSL cannot write down, given spellings.
Each is usable anywhere a float literal is, **including a global initializer**;
each is refused in standard mode, like every other `$` keyword; and `-$Inf` is
negative infinity, folded at compile time (IEEE negation of an infinity is
exact).

```c
float LIMIT   = $Inf;            // no reading yet: nothing compares greater
float LOWEST  = -$Inf;
float NOT_SET = $NaN;            // a sentinel no real reading can collide with

default {
    state_entry() {
        if (NOT_SET != NOT_SET) llOwnerSay("still unset");   // the NaN test
    }
}
```

They exist because the alternatives are folklore: a magic number a real reading
could collide with, or one of the two spellings above, which the next reader
will not recognise and which `1e3000` in particular reads like a typo.

`$Inf` is a float literal and nothing more; it lowers to the same `1e3000`
described above, in every position, and `-$Inf` to the `-1e3000` /
`((float)-1e3000)` pair described with it.  `$NaN` is not a
literal, because there is no NaN literal to lower to.  It is an alias for one
global elslc declares and assigns at init time:

```c
float G = $NaN;              float __NaN;
                        ->   float G;
default { ... }              default {
                                 state_entry() {
                                     __NaN = (float)"nan";
                                     G = __NaN;
                                     ...
```

The assignment is ordered ahead of every global initializer that reads it, and
ahead of any `$init` block.  If `default` has no `state_entry`, one is
synthesized.  Re-entering `default` runs the assignment again, harmlessly: the
value cannot change.

What this costs, exactly:

  - **Nothing, in a script that does not use `$NaN`.**  The declaration is
    created only when `$NaN` is lexed, so such a script emits exactly the bytes
    it emitted before the feature existed -- including under `--noopt`, where
    there is no elision to fall back on.
  - **Nothing, when every use is elided.**  The declaration and its assignment
    are ordinary globals and go the way of any other dead one.
  - **One global and one assignment otherwise**, and `$NaN` does not fold: a
    read of it survives to runtime, so `(string)$NaN` emits a cast rather than
    the constant `"NaN"`.  That is deliberate -- a folded NaN would land back in
    a global initializer, which is the thing SL will not compile.

In a script that uses `$NaN`, the name `__NaN` is the compiler's: declaring it
(at any scope, including as a parameter) or assigning it is an error, because
either would silently change what every `$NaN` in the script means.  In a script
that does not use `$NaN` it is an ordinary identifier and nothing is checked --
which is also what lets elslc recompile its own output.

A diagnostic about a `$NaN` says `$NaN`, not `__NaN`, whenever the name it is
reporting is the alias -- decided by which variable the name resolves to, so
your own text is never rewritten.  A `__NaN` you wrote yourself, in a string, in
an `#include` name or in the path of the file being compiled, is quoted back
exactly as you wrote it.  The two messages about the collision itself, E1058 and
E4066, name both spellings on purpose.

`#pragma enhanced` does not give either constant an unprefixed form; `Inf` and
`NaN` remain available as ordinary identifiers.

`--pp` (pretty-print) refuses a script using `$NaN` rather than emitting one.
It stops before the pass that declares `__NaN`, so its output would name a
global nothing declares.  Use `--noopt` to compile without optimizing.


### $used -- Weak Function References

`$used(func)` is an integer expression that resolves, after all other
optimization has converged, to `TRUE` if the named user function is still
in use (called from reachable code, or inlined into it) and `FALSE` if it
was removed as unused.  The reference is *weak*: it does not itself keep
the function alive.

This lets a library make a support feature pay for itself only when a
caller actually uses its entry point.  For example, a timer library whose
repeating timers are recognized by a `+` name prefix can guard the
repeat-handling machinery:

```c
if ($used(timerRepeat) && name[0] == "+") {
    // reschedule the repeating timer ...
}
```

A script that never calls `timerRepeat` compiles with the guard resolved
to `FALSE`; the block and every helper only it called disappear.  A script
that does call it gets the guard folded away to nothing.

Resolution computes a least fixpoint: a branch guarded by `$used(F)`
conjuncts only counts as *using* the functions it calls once `F` is live
through some other path.  So a function whose only call sites sit inside
its own guard resolves `FALSE`, and one guard resolving `FALSE` can starve
another guard's function (the cascade converges before anything is
substituted).  Guards only form from top-level `&&` conjuncts of an `if`
condition; a `$used` under `||` or `!` is still resolved but does not
gate the branch.

Rules and caveats:

* The argument must name a user-defined function; a typo or a builtin is a
  compile error.
* `$used` is an unchecked assertion by the author: `if ($used(F) && cond)`
  preserves semantics only if `cond` can never be true in a program that
  never calls `F`.  The compiler does not verify this.
* Under `#pragma no-optimize` nothing is ever elided, so every `$used`
  resolves to `TRUE`.
* A function that was inlined into a live call site counts as used even
  though its definition no longer exists.

`$error` and `$warn` fire only after `$used` resolution, so an assertion
or deprecation notice inside an unused guarded feature stays silent.

## Optimization Pipeline

elslc runs a structured multi-pass pipeline.  Most optimization passes
iterate until no further changes occur, typically converging in a small number
of passes.  The pipeline covers constant folding and propagation, dead code
elimination, arithmetic and boolean strength reductions, list encoding
rewrites, negative literal encoding, name shrinking, and more.  Each pass is
described in detail below.

All bytecode sizes cited below are approximate Mono runtime values.

### The Value of integer *= float Is Left Alone

`i *= f`, with `i` an integer and `f` a float, is the one compound assignment
SL takes with those types; `i /= f`, `i += f`, `i -= f` and `i %= f` are type
errors there and in elslc.  As a statement it does what it says: `i` becomes
the product converted the way `(integer)` converts it, so 7 * 1.5 gives 10,
-7 * 1.5 gives -10, and a product out of range gives -2147483648.

Its value is another matter.  SL types `(i *= f)` as a float, so `integer k =
(i *= f);` does not compile, but SL does not run code that uses that value: the
function or event handler that uses it anywhere -- in a `(string)`, in
arithmetic, in a condition, in a list, as an argument, even in a branch that is
never taken -- stops with `System.InvalidProgramException: Invalid IL code` as
soon as it is called, before its first statement.  A `float` function that
returns it runs, and its caller gets NaN.  All of this was measured in SL.

elslc warns about each such use (`W9214`, and `W9215` for the return) and
leaves the whole function or handler exactly as written, as if it were inside
`${ ... }$`: no pass may drop the use as dead code, inline the function, or
splice the returned value into a caller, since each of those would change what
SL does with the script.  Write `i *= f;` as a statement and read `i` after it.

### A Math Error Is Not Preserved

A Math Error -- a division or modulo by zero, or a float division whose result
is NaN -- stops the script, and LSL has no way to catch one.  A script that
raises one has already failed, so elslc does not promise to keep the failure
as it was:

- **Where and when it happens can change.**  A call can be computed earlier or
  later than the source puts it, so the side effects that run before the script
  stops can differ from those of the unoptimized script.
- **It can go away.**  A division whose result is never used can be deleted
  with the error it would have raised.

What the compiler can prove is still reported: a divisor that is the constant
`0`, written or reached by constant propagation, is a compile-time error
(`divide by 0`).  Several passes do leave a possible Math Error where it was
(the `0 / x` note below is one); that is caution, not a promise.  A script
that never raises a Math Error behaves the same optimized or not.

### Run-Time Floats Are Assumed to Be of Sane Magnitude

When SL stores a float -- in a variable, a parameter, a list element -- a value
past single precision's range does more than round: above about 3.4e38 it
becomes `Infinity`, and below about 1e-38 it becomes a denormal with fewer bits
or 0 (measured).  Several optimizations remove a store, so elslc makes them
only where the value cannot leave that range.  For values it cannot see,
because the script computes them at run time, it makes an assumption by
default: every float the script reads at run time -- a variable, a parameter,
a vector or rotation component, a built-in's result -- is 0 or between 2^-60
and 2^60 in magnitude (about 8.7e-19 to 1.2e18), and so is a difference of such
values that nearly cancels.  Under that assumption `x * y`, `x * 0.5`,
`x / 3.0` and `x + 1.0` stay in range and their stores can go.  A constant is
known exactly, so `float t = a * 1e30;` and `float u = b * 1e-30;` keep their
stores whatever `a` and `b` are.  A user function's result is not covered,
since it may be any double, and a product of three run-time values is beyond
what the assumption bounds.

A script whose own values come near single precision's limits can therefore see
`Infinity` or 0 where SL would compute a finite number, or the reverse.  With
`a` equal to 3e38 at run time, `float t = a + a; llOwnerSay((string)(t - a));`
says `Infinity` in SL, because `t` overflows when it is stored; elslc
substitutes `t`, and `(a + a) - a` says 3e38.  Scripts that work near 1e38 or
1e-38 are as rare as scripts that depend on a Math Error, and refusing every
`x * y` for their sake would cost ordinary scripts their optimizations.

`#pragma keep-precision` does not make this assumption: it keeps every store
that could change a value at all.  A `${ }$` block is left as written in every
mode.

### Float Precision Is Not Kept by Default

Second Life evaluates float arithmetic in double precision and rounds to single
precision (float32) only when a value is stored -- in a variable, a parameter, a
list element, a vector or rotation component, or by `(string)`.  A float literal
is single precision, and a `(float)` cast is not a store.  What a `float`
function returns is neither reliably: both have been measured in plain LSL, and
which one a call gets depends on things the script cannot see -- often, but not
always, on how big the function's body is.  (`lslcomp`, a port of a Linden
compiler more than ten years old, hands back the double and leaves the choice
to Mono's JIT, which would explain this; the compiler SL runs today may
differ.)  A script cannot know the last bits of a value that is
not exactly a float32, so by default elslc does not keep them either.  Where an
optimization used to be declined only to keep those bits, it is now made:

- a constant operand of live arithmetic folds to the literal it rounds to
  (`x * (1.0 / 3)` becomes `x * 0.33333334`), and so does a returned constant
  (`return 1.0 / 3;` becomes `return 0.33333334;`);
- a float variable written once and read once is replaced by its value, and
  `elide-assignments` drops a float store whose value is used;
- an inlined float parameter needs no temporary to round its argument, a
  `$inline` float function whose body needs statements holds its result in a
  float variable wherever it is called, and a call to a deterministic `float`
  function is cached whatever it returns;
- `llList2Float` of a literal list folds to the element;
- a constant right side of a float assignment folds as a store even where the
  assignment's value is used, which SL does not round when the target is a
  local variable or a parameter (`(f = 1.0 / 3) * 3.0` becomes
  `(f = 0.33333334) * 3.0`; for a global or a component SL rounds the value
  too, and the fold is exact).

Replacing a variable by its value, dropping a parameter's temporary and
folding `llList2Float` each remove a store, and a store does more than round a
value past single precision's range: SL makes it Infinity, or, below about
1e-38, a denormal with fewer bits or 0 (measured).  So those three are made
only where the value stays in range, taking a run-time float to be of sane
magnitude (see "Run-Time Floats Are Assumed to Be of Sane Magnitude"):
`x + 1.0`, `x * y`, `x * 0.5` and `n / 3.0` go; `float t = a * 1e30;` keeps
its store, and so does a user function's result.

The output can then differ from the unoptimized script in the last bits of
such values, and through them in anything computed from them, such as a
comparison that falls the other way.  A fold that only reproduces what SL does
is unaffected: a constant stored into a float is narrowed as SL narrows it, two
constants are compared at full precision, and a rounding that would overflow to
an infinity or underflow to zero is not made.

Only a value that is not exactly a float32 has bits to lose.  A float literal;
a float variable, parameter, list element or vector component; a built-in
function's float result, which is float32 (measured); and an integer of
magnitude up to 2^24 (16777216) are all exact, and nothing above changes them.
What can move is the last bits of an intermediate result, such as `1.0 / 3` or
`a * b`, or of a user `float` function's return.  Through them it can change an
exact `==` or `!=`, an `(integer)` of a value above 2^24, or a value printed at
full precision (`llList2CSV`, `#pragma full-float`).  A plain `(string)` prints
seven significant digits, which almost always hides the difference.

#### `#pragma keep-precision`

`#pragma keep-precision` (or `-P keep-precision`) restores every one of those
guards: under it elslc tries never to change a value's precision, up or down.
It also refuses what it cannot prove keeps precision either way: a call to a
`float` function is spliced in as its return expression, cached, or held in an
inlined float variable only where the width of the return cannot matter -- the
expression is exactly a float32, or the call's value is about to be stored
anyway.  Elsewhere the call stays a call, and a `$inline` call is a compile
error that says why.

The pragma covers what elslc's own transformations can see.  It does not cover
SL changing the width of a function's return because the function's body
changed size: any optimization that shrinks or grows a body can do that, and
when SL does it cannot be predicted.  To pin a return, store the value in a
float variable before returning it (`float r = ...; return r;`: the variable
holds a float32, which is the same number at either width), under
`keep-precision` or inside a `${ }$` block (below).  By default the optimizer
sees a variable written once and read once and returns the expression instead,
which unpins the return:
`float f(float a) { float r = a / 3; return r; }` is emitted as `return a / 3;`.

#### `${ }$` blocks

`#pragma keep-precision` applies to the whole script, and costs size wherever
one of its guards declines an optimization.  To keep the precision of one piece
of code, write it in a `${ }$` block instead (see "Blocks the Optimizer Leaves
Alone").  Nothing inside the block is folded, propagated, cached, substituted
or inlined, so the float arithmetic SL does there is the arithmetic you wrote.
A `float r = ...; return r;` inside it keeps its variable in every mode:

```lsl
float third(float a) ${ float r = a / 3; return r; }$   // emitted as written
```

A function whose body is written `${ ... }$` goes further.  It is never
inlined, and a call to it is never cached, so every call is a real call to the
body `--noopt` would emit.  The block controls only what elslc does: SL still
rounds at every store inside it, and still chooses the width of a return that
was not stored first.

The measurements behind these rules, with examples, are in section 4 of
[The LSL Nobody Told You About](Documentation/LSL-Oddities.md#4-floats-single-on-paper-double-in-flight).
[Documentation/Floats.md](Documentation/Floats.md) is a guide to all of this for
script authors: what SL is measured to do and what is only inferred, what elslc
does in each mode, and how to write comparisons that do not depend on the last
bits.

elslsim cannot show a difference in a returned float: it hands back a float
result unrounded and an integer one rounded, every time, and SL does neither
consistently.  A script that agrees in elslsim optimized and unoptimized can
still differ in SL in the last bits of a returned float.  See
[section 7 of Floats.md](Documentation/Floats.md#7-the-simulator-cannot-show-these-differences).

### Emitted Code Is Explicitly Grouped

Whatever the passes below do to the tree, the LSL that comes out is printed so
that reading it back yields the same tree:

- Every `if` arm and every `while`, `for` and `do` body is wrapped in braces,
  even when it holds a single statement.  (`else if` chains stay flat -- the
  `else` is already spoken for, so the nested `if` cannot capture it.)
- Every operand is parenthesized whenever the bare spelling would regroup
  under its surrounding operator.

Both are free: braces and parentheses exist only in the source text and
compile to nothing, so the emitted script is a few percent larger and costs
exactly the same memory to run.  The alternative -- printing the shortest text
that *usually* means the right thing -- produced a string of bugs where the
tree was correct and only the emitted text was wrong, which the simulator
cannot catch because it runs the tree.  See
`Documentation/OptimizerSafety.md`.

### Constant Folding

Arithmetic, string concatenation, and comparison operations on compile-time
constants are evaluated at compile time.  This works for all numeric types
(integer, float, vector, rotation) and strings.

```
integer BUFSIZE = 16 * 1024;   // output: integer BUFSIZE = 16384;
string PREFIX = "item_" + "x"; // output: string PREFIX = "item_x";
```

Constant folding also applies to:
- Typecast expressions: `(integer)3.7` -> `3`
- Unary minus: `-(5)` -> `-5`, and over a vector or rotation literal
  componentwise: `-<1,2,3>` -> `<-1.0, -2.0, -3.0>`.  The sign of zero is kept,
  so `-<0,1,2>` folds to a NEGATIVE zero x -- SL prints it `-0.00000` and
  `llAtan2` reads it as negative, so it is a value and not a spelling
- Compound expressions: `((3 + 4))` -> `7`
- A vector divided by a scalar, which folds the way SL computes it: as the
  vector times the float32 reciprocal of the divisor, not component by
  component.  `<49,0,0> / 7.0` has an x of `7.0000005` in SL, and so does the
  fold.  A zero divisor is a Math Error in SL and is refused at compile time
  (E9101).

In a function or event body, a string concatenation folds only when that does
not make the script bigger.  Second Life stores each distinct string literal
once per script, at 2 bytes a character plus 2, so `"abc" + " 1"` -> `"abc 1"`
saves 10 bytes of code but adds a literal, and removes `"abc"` only if nothing
else uses it.  A string used bare and in several concatenations -- typically a
global string constant, propagated into each use -- would otherwise be stored
once whole and once more inside every folded copy:

```
string G = "some long prefix";
llOwnerSay(G);
llOwnerSay(G + " 1");   // output: llOwnerSay("some long prefix" + " 1");
llOwnerSay(G + " 2");   // output: llOwnerSay("some long prefix" + " 2");
```

Used only in `G + " 1"`, the same constant does fold, to `"some long prefix
1"`.  Identical concatenations are priced together, so two copies of `G + " 1"`
fold as one.  A global initializer always folds: LSL requires a literal there.

### Constant Propagation

Variables that are assigned exactly once and never modified are treated as
constants.  Their value is substituted at every use site and the variable
declaration is removed.

```
integer limit = 100;
// ... (limit is never modified) ...
if (count < limit) { ... }
// output: if (count < 100) { ... }  -- declaration removed
```

### Write Chain Folding

When a local variable starts with a constant value and is only modified by
constant operations before its single read point, the entire sequence is
evaluated at compile time.  The variable and all intermediate writes are
removed.

```
integer n = 10;
n += 5;
n *= 2;
llOwnerSay((string)n);
// output: llOwnerSay("30");  -- n and all assignments removed
```

This works for all types including vectors and rotations, including field
assignments like `v.x = 1.0`.

An assignment whose right-hand side READS the variable being assigned folds
too, so `n = n * 2 + 1` reduces exactly as `n *= 2; n += 1` does.  That is what
makes the bitwise and shift compound assignments (`&=`, `|=`, `^=`, `<<=`,
`>>=`) fold: they are written as compound assignments but reach the optimizer
as `n = n | 2`, and both spellings now reduce to the same constant.  A
right-hand side that writes the variable a second time (`n = n | (n = 3)`) or
calls a function is left alone.

A global variable with a constant initializer that is used in only one
function is folded the same way, but only when that function never WRITES
it: unlike a local, a global keeps its value across calls, so a written
global is stateful and is left alone.

### Dead Code Elimination

**Unreachable functions and states:** The optimizer performs a reachability
analysis starting from the `default` state.  Functions and states that can
#### `$deprecated(name);`

Marks one of your own functions as deprecated.  Every surviving call to it then
warns, the same way a call to a builtin Linden Lab has deprecated does:

```lsl
$deprecated(oldWay);
oldWay(string m) { ... }        // still compiles, still works

default { state_entry() { oldWay("x"); } }
// warning: oldWay is deprecated (script.lsl:4): marked by a $deprecated
// declaration in this script
```

It is for a shared library: mark the old entry point, keep it working, and let
every script that still calls it say so at compile time.  The declaration emits
nothing and changes no code, so callers that ignore the warning are unaffected.

Naming an identifier that does not exist is an error, not a silent no-op --
`$deprecated` is something you wrote about a function you believe exists, so a
typo is worth catching.

Like the builtin warning it is reported per call site and runs late, so a call
that dead-code elimination removed is not reported: warning about a call that
will not be emitted is noise.

The builtin form takes its list, and the replacement it names, from the LSL
definitions file, so it tracks upstream rather than drifting:

```
W9203: hud.lsl:31: llSetPrimitiveParams is deprecated: use
       llSetLinkPrimitiveParamsFast instead
W9203: hud.lsl:44: llRemoteLoadScript is deprecated: the definitions name no
       replacement
```

Nothing in the definitions distinguishes a builtin that still works from one
that only fails at runtime, so the message does not claim to know which this is;
the replacement, where there is one, is upstream's own recommendation and is not
always signature-compatible.  Both forms are silenced by `#pragma no-warn`.

never be reached are removed entirely.  Use `$reference(name)` to prevent a
function from being elided.

**Dead branches:** `if(TRUE)`, `if(1)`, `if(FALSE)`, `if(0)` are resolved at
compile time and the untaken branch is removed.

**Dead loops:** `while(FALSE)` bodies are removed.

**Unreachable statements:** Code after an unconditional `return`, `jump`, or
`state` change is removed.  A local declaration in that code is kept when a
statement after a later label still names the variable -- SL needs the name in
scope there -- but it stays where it was, still skipped, and loses its
initializer, which never ran.  A skipped integer reads as 0 in SL, and a
skipped string or list is NULL and stops the script on its first use; leaving
the declaration in place keeps both behaviours exactly.

**Unused variables:** Local and global variables that are never read are
removed, along with their declarations and any writes.  A compound assignment
whose value is used, such as `integer r = (p += 1);`, reads `p`, so the stores
to `p` before it stay.  The right-hand
side of any dropped assignment is preserved as a standalone statement when
it has side effects (a function call, increment, or compound assignment),
so that observable behaviour is unchanged.  `$reference(name)` pins a
variable so its writes are preserved even when no in-script reader exists
(intended for variables observed by external tooling).

**Unused function parameters:** With `#pragma unused-params`, function
parameters that are never read inside the function body are removed from both
the function declaration and all call sites (provided no call site passes a
side-effect-producing argument at that position).

**Dead expressions:** Expressions with no side effects whose result is
discarded are removed.  Two things count as side effects here beyond the
obvious ones, because both are observable in SL: a `/` or `%` whose divisor
the compiler cannot prove non-zero (division by zero is a runtime error that
stops the script, for floats as well as integers) -- including the compound
`x /= z` and `x %= z`, which stay even when nothing reads `x` -- and a loop
that provably never exits -- so a call to `hang() { while (TRUE) { } }` is
kept.  A busy-wait whose end the compiler cannot see, such as
`while (llGetTime() < 5.0) { }`, is NOT in that set and is still removed;
elapsed time is not modelled as observable.  See
`Documentation/OptimizerSafety.md` section 16.

**Unused assignments:** With `#pragma elide-assignments`, assignments to a
variable that are overwritten before the variable is ever read are removed.
Side effects on the right-hand side are preserved the same way as for
unused-variable elision.  Inside a loop, or under a jump that can go back, a
right-hand side that is kept and reads the variable reads the store on the next
pass, so `for (...) { c = (g = c + 1); }` keeps its store to `c`.  A store
whose value is used, as in `(f = e) * 2`, is removed by keeping `e`: for a
local variable or a parameter SL does not round the value of `(f = e)`, so that
is the same value under `#pragma keep-precision` too.

### Nested Block Flattening

The eLSL expansions wrap their lowerings in a block so any temporaries they
need are scoped (`$range`'s counters, `$find`'s index arithmetic, the
slice-assign index temps).  When an expansion needs no temporaries -- or the
optimizer elides the ones it made -- what is left is a block that only groups
statements.  LSL gives it no meaning, but it hides its contents from every
pass that reasons over a single statement list, so a store followed by an
unconditional overwrite is not seen as dead and a declaration cannot merge
with its initializer.

A bare nested block that declares nothing is therefore spliced into its
parent.  A block that *does* declare is left alone: merging its names into
the parent scope can collide with another declaration of the same name.

This is why compiling elslc's own output used to produce smaller code than
the first compile did -- re-parsing flattens nothing, but the second compile
sees one statement list.

### Identity Simplifications

Calls that are equivalent to a no-op are replaced with the argument directly:

| Original                       | Optimized |
|--------------------------------|-----------|
| `llGetSubString(s, 0, -1)`     | `s`       |
| `llList2List(a, 0, -1)`        | `a`       |

### Typecast Removal

A typecast to the same type the expression already has is removed.

```
integer n;
integer x = (integer)n;  // output: integer x = n;
```

### Float-to-Integer Promotion

Whole-valued float literals are replaced by their integer equivalents,
saving bytes in the bytecode, except in contexts where the float-ness is
observable: list elements, `(string)` casts, `(list)` casts, `_new_float`
arguments, and `float`-typed global initializers.  Vector and rotation
components are stored as floats at runtime regardless, so integer literals
in those positions are auto-promoted and the substitution is safe.

```
float x = 2.0;  // 2.0 -> 2 where safe
```

### Float-to-String Folding Precision

When a `(string)` cast of a constant float is folded, the resulting literal
matches what Second Life prints at runtime.  SL renders a float through Mono's
`float.ToString()`, which keeps only 7 significant digits, and then to 6 decimal
places (5 for a vector/rotation component).  A large-magnitude value is
therefore rounded -- e.g. `(string)16777217.0` folds to `"16777220.000000"`
(the float32 value is `16777216`, displayed at 7 significant digits), not
`"16777216.000000"`.  A value exactly halfway at the 7th digit rounds up, away
from zero, as Mono does: `(string)123456.25` is `"123456.300000"`.  The `full-float` pragma opts out, emitting the full
unrounded value (`"16777216.0000000"`) for programmers who want the precise
number rather than SL's lossy display.

### Boolean Expression Optimization

Several patterns in boolean (condition) contexts are rewritten to shorter
equivalents:

| Original          | Optimized | Byte savings | Notes                        |
|-------------------|-----------|--------------|------------------------------|
| `n == 0`          | `!n`      | ~4 bytes     | integer operand              |
| `n != 0`          | `n`       | ~10 bytes    | boolean context only         |
| `0 != n`          | `n`       | ~10 bytes    | boolean context only, integer operand |
| `n != m`          | `n ^ m`   | ~4 bytes     | integer, boolean context, no side effects; not under a `!` |
| `x \|\| 0`, `0 \|\| x` | `x`  | ~12 bytes    | boolean context only         |
| `x && c`, `c && x` | `x`      | ~16 bytes    | boolean context only, `c` a non-zero integer constant, `x` an integer |
| `a == a`          | `1`       | --           | same variable both sides, INTEGER/STRING/KEY/LIST only |
| `a != a`          | `0`       | --           | same variable both sides, INTEGER/STRING/KEY/LIST only |
| `1 == (a == b)`   | `a == b`  | ~4 bytes     | 1 compared to any comparison/boolean op |
| `(a == b) == 1`   | `a == b`  | ~4 bytes     | symmetric form               |

A *boolean context* is one that reads only the truthiness of a value: an
`if` / `while` / `do` / `for` condition, the operand of `!`, and either
operand of `&&` or `||`.  The last of those holds no matter what encloses the
`&&`/`||` itself, because those operators always yield 0 or 1.

`x || 0` and `x && 1` are boolean-context-only for the same reason: `||` and
`&&` yield 0 or 1, so `0 || 5` and `5 && 1` are both `1`, not `5`, and the
rewrite would change the value anywhere the value is actually used.  LSL's
`||` and `&&` do not short-circuit, so the surviving operand is evaluated
either way and no side effect is lost.  The `&&` rule waits until `x` is an
integer: a string, list, vector or rotation operand is compared against its
zero first (see below), and a key or float operand stays an error.

Two identities hold in **every** context, since zero is the identity element
for both operators and the value is unchanged rather than merely the
truthiness:

| Original                | Optimized |
|-------------------------|-----------|
| `x ^ 0`, `0 ^ x`        | `x`       |
| `x \| 0`, `0 \| x`      | `x`       |

`!` applied to an integer constant is folded to a constant.  That is the
residue `!$used(F)` leaves once `$used` resolves, so without the fold a
guarded-out feature shipped as dead code -- in the one construct whose whole
purpose is to remove unused features.

The `a == a` / `a != a` self-compare fold is **not** applied to FLOAT,
VECTOR, or QUATERNION operands: a FLOAT (or a vector/quaternion holding one)
can be NaN at runtime, and IEEE NaN compares unequal to itself --
`if (x != x)` is the standard LSL NaN test, and folding it away would
remove it.

The `!` operator applied to non-integer types is rewritten to an explicit
equality comparison so LSL sees only valid syntax:

| Original | Optimized              |
|----------|------------------------|
| `!str`   | `str == ""`            |
| `!list`  | `list == []`           |
| `!vec`   | `vec == <0,0,0>`       |
| `!rot`   | `rot == <0,0,0,1>`     |

Negated comparisons (`!(a < b)`) are simplified to their complement
(`a >= b`), for float operands as well as integer ones.  That is exact even
for a NaN, because Second Life does not compare floats the IEEE way: its
`a >= b` is `!(a < b)` and its `a <= b` is `!(a > b)`, so with a NaN operand
`<` and `>` are false and `<=` and `>=` are TRUE (measured; `NaN >= NaN` is
TRUE too).  The folder and elslsim compare the same way.  `!(a == b)` becomes
`a != b` for every type but `list`, whose `!=` is a length difference rather
than a 0/1 value.  Where the complement is refused the `!` is simply kept.

When an `if/else` has a negated condition, the branches are swapped and the
`!` is dropped, saving one bytecode instruction:

| Original                              | Optimized                             |
|---------------------------------------|---------------------------------------|
| `if (!a) { T } else { F }`            | `if (a) { F } else { T }`             |

An `if` whose condition is a chain of `&&` is split into nested `if`s, one
per operand, which saves about 4 bytes per `&&`:

| Original                      | Optimized                          |
|-------------------------------|------------------------------------|
| `if (a && b) { T }`           | `if (a) { if (b) { T } }`          |

The nested form short-circuits where `&&` does not, so it is only done when
evaluating fewer operands cannot be noticed: the condition has no side
effects (a call to a user function counts as one), it contains no `||`, and
the `if` has no `else`.

The operands of `&&` and `||` are coerced to integer boolean form when
needed, so non-integer types work correctly in logical expressions:

| Original       | Emitted (`--noopt`)                        | Optimized                    |
|----------------|--------------------------------------------|------------------------------|
| `if (s && 1)`  | `if ((s != "") && 1)`                      | `if (s != "")`               |
| `if (l && 1)`  | `if ((l != []) && 1)`                      | `if (l != [])`               |
| `if (v && 1)`  | `if ((v != <0.0, 0.0, 0.0>) && 1)`         | `if (v != <0, 0, 0>)`        |
| `if (r && 1)`  | `if ((r != <0.0, 0.0, 0.0, 1.0>) && 1)`    | `if (r != <0, 0, 0, 1>)`     |

That is a *required* lowering and not an optimization -- Second Life's `&&` and
`||` are integer-only, so the comparison has to reach the emitted source or the
script will not upload -- and it is performed with the optimizer off as well.

`!` gets the same treatment, with the comparison reversed (`==` where the
binary operators produce `!=`).  It too is a *required* rewrite: Second Life's
`!` is integer-only, so the comparison has to reach the emitted source.  It is
performed with the optimizer off as well.

| Original | Emitted             |
|----------|---------------------|
| `!s`     | `s == ""`           |
| `!l`     | `l == []`           |
| `!v`     | `v == <0,0,0>`      |
| `!r`     | `r == <0,0,0,1>`    |
| `!(!f)`  | `f != 0`            |

A rotation's zero is `ZERO_ROTATION` `<0,0,0,1>`, not all-zeros: SL treats
`<0,0,0,0>` as TRUE, and the table above matches it.

There is no `!float` and no `!key` row.  A single `!` on a `float` is refused
rather than lowered, so that `!` and `&&`/`||` accept the same operand types --
`f && 1` has always been a type error.  A `key` cannot be lowered at all: a
key's truth in SL is "is a valid non-null UUID", so `"not-a-key"` is FALSE
while both `k != NULL_KEY` and `k != ""` are TRUE.  Test a key with the bare
condition `if (k)`, which is legal LSL and which eLSL passes through untouched.

Both coercions are eLSL extensions, so `--std` refuses them rather than
performing them, and names the comparison to write by hand:

```
E3018: || with a list operand is an eLSL extension: standard LSL's && and ||
       are integer-only; write (l != []) instead
E3018: ! with a list operand is an eLSL extension: standard LSL's ! is
       integer-only; write (l == []) instead
```

The refusal does not depend on the optimizer: it is made before anything is
folded or elided, so a violation in a branch that is never taken or a function
that is never called is refused too, as Second Life's own compiler refuses it.
The same is true of the implicit `(string)` conversion in a concatenation.

### List Literal Encoding

Non-empty list literals are rewritten to the typecast-and-add form, which
the LSL Mono compiler usually encodes more compactly than the bracket form.
This optimization is only applied when the elements have no side effects, as
the transformation changes the evaluation order.  This pass runs after all
constant folding so that lists reducible at compile time are fully eliminated
first.

The two forms evaluate their elements in opposite orders -- a literal left to
right, a `+` chain right to left -- so a call in an element is reached with the
elements BEFORE it live in one form and the elements AFTER it live in the
other, and each live value costs about 40 bytes to spill across the call.  A
call near the front of a long list therefore makes the rewrite a large
pessimisation: on a 39-element `llParticleSystem` list whose element 6 is a
call it converts 6 spills into 32.  The pass costs both spellings and keeps the
cheaper, so a literal with an early call is left alone while the same list with
the call in its LAST element -- where the chain spills nothing -- is still
rewritten.

| Original          | Optimized              |
|-------------------|------------------------|
| `[a]`             | `(list)a`              |
| `[a, b]`          | `(list)a + b`          |
| `[a, b, c]`       | `(list)a + b + c`      |

Empty lists (`[]`) and lists in global variable initializers are not
transformed.

When the literal is appended to another list the leading `(list)` cast is
redundant -- `L + x` appends `x` as one element just as `L + (list)x` does --
so the chain is flattened into the append rather than nested inside it.

| Original          | Optimized              |
|-------------------|------------------------|
| `L + [a]`         | `L + a`                |
| `L + [a, b]`      | `L + a + b`            |

A global initializer written in the typecast-and-add form is recognized as the
constant list it is -- `list L = (list)20 + 30;` is `list L = [20, 30];` -- so
recompiling emitted output does not demote the global to a runtime assignment
in `state_entry`.  That recognition requires every element to be constant: the
bracket form evaluates left-to-right and the chain right-to-left, so the two
spellings are interchangeable only when there are no side effects to reorder.

### List Append Splitting

When appending 1-3 elements to a list variable with `+=`, a single-element
append is cheaper than a list-to-list append.  The optimizer splits short
list literals on the right-hand side into separate per-element statements.
At 4+ elements the typecast-and-add form (from List Literal Encoding) is
already optimal and the list is left intact.

| Original               | Optimized                        |
|------------------------|----------------------------------|
| `a += [x]`             | `a += x`                         |
| `a += [x, y]`          | `a += x; a += y`                 |
| `a += [x, y, z]`       | `a += x; a += y; a += z`         |
| `a += [w, x, y, z]`    | `a += (list)w + x + y + z`       |

### List-Chain Variable Inlining

A local list variable written once and read once is inlined at its sole
read site when all variables in its initializer are not modified between
the declaration and the use.  This eliminates the temporary variable and
often enables further constant-folding downstream.

```
list p = (list)x + y;
llOwnerSay(llList2String(p, 0));
// becomes:
llOwnerSay((string)x);
```

When a constant list is prepended the chains are merged:

```
list a = [1, 2];
list p = (list)x + y;
return a + p;
// becomes:
return (list)1 + 2 + x + y;
```

Several supporting rewrites produce the canonical flat form:

| Original            | Optimized       | Notes                                   |
|---------------------|-----------------|-----------------------------------------|
| `[] + list_expr`    | `list_expr`     | only when right operand is LIST type    |
| `list_expr + []`    | `list_expr`     | only when left operand is LIST type     |
| `A + (B + C)`       | `(A + B) + C`   | left-rotation to flatten right-heavy chains |
| `list + (list)T`    | `list + T`      | redundant cast in list-append position  |

### Known-Structure List Function Folding

When a list function's first argument is a known-structure
`(list)e0 + e1 + e2 + ...` chain whose elements are individually
identifiable, the call is resolved at compile time even when the elements
are runtime variables.

| Function                           | Condition           | Result                        |
|------------------------------------|---------------------|-------------------------------|
| `llGetListLength(chain)`           | known-length chain  | exact element count           |
| `llList2String(chain, i)`          | constant in-range i | element i cast to string      |
| `llList2Integer/Float/Vector/Rot/Key(chain, i)` | constant i | element i (with cast if needed) |
| `llList2List(chain, s, e)`         | constant s, e       | sub-chain as list             |
| `llDeleteSubList(chain, s, e)`     | constant s, e       | chain with range removed      |
| `llListInsertList(dst, src, p)`    | constant p, src decomposable | merged chain        |
| `llListReplaceList(dst, src, s, e)` | constant s, e, src decomposable | merged chain  |

Combined with list-chain inlining, entire build-then-access patterns
collapse:

```
list a = [0];
list b = a + (list)x + y;
list c = b + z;
llOwnerSay(llList2String(c, 3));
// becomes:
llOwnerSay((string)z);
```

### List and String Length Shortcuts

| Original                          | Optimized       | Byte savings |
|-----------------------------------|-----------------|--------------|
| `llGetListLength(x) > 0`          | `x != []`       | ~26 bytes    |
| `llGetListLength(x) != 0`         | `x != []`       | ~26 bytes    |
| `llStringLength(s) == 0`          | `s == ""`       | --           |
| `llStringLength(s) != 0`          | `s != ""`       | --           |
| `llStringLength(s) > 0`           | `s != ""`       | --           |

### Arithmetic Strength Reductions

Operations that are semantically equivalent but cheaper in bytecode are
substituted automatically.  Note: some transformations depend on whether the
variable is global or local, as global variables are more expensive to access
and the savings calculation differs.

| Original         | Optimized          | Byte savings | Notes                   |
|------------------|--------------------|--------------|-------------------------|
| `x++`            | `++x`              | ~2 bytes     | statement context       |
| `x--`            | `--x`              | ~2 bytes     | statement context       |
| `x += 1`         | `++x`              | ~4 bytes     |                         |
| `x -= 1`         | `--x`              | ~4 bytes     |                         |
| `x *= -1`        | `x = -x`           | ~6 bytes     |                         |
| `x *= 2`         | `x += x`           | ~4 bytes     | integer variable        |
| `x * 2`          | `x + x`            | ~4 bytes     | integer variable        |
| `x * 3`          | `(x+x)+x`          | --           | integer variable        |
| `x * 4`          | `(x+x)+(x+x)`      | --           | integer variable        |
| `x * 0`          | `0`                | --           | when x has no side effect |
| `x * 1`          | `x`                | --           |                         |
| `x / 1`          | `x`                | --           | integer                 |
| `x / c`          | `x * (1/c)`        | --           | float/vector, power-of-two divisor (any other reciprocal rounds and could drift the result by 1 ulp) |
| `x + 0`, `0 + x` | `x`                | --           | integer only -- FLOAT excludes -0.0 normalization (`-0.0 + 0` is `+0.0`), and `list + 0` appends 0 |
| `x - 0`          | `x`                | --           | any type -- `(-0.0) - 0` is still `-0.0` |
| `x << 0`         | `x`                | --           | side-effect-free only   |
| `x << 1`         | `x + x`            | ~10 bytes    | integer variable        |
| `x << 2`         | `(x+x)+(x+x)`      | ~6 bytes     | integer variable        |
| `x << n`         | `x * (2^n)`        | ~2 bytes     | n >= 3, cheaper than shift call |

LSL's left-shift operator compiles to a function call (~13 bytes); addition
and multiplication are shorter.

Note: `0 / x -> 0` is **not** folded when `x` is non-constant.  `0 / 0` is a
runtime Math Error that kills the script in SL; since a non-constant
divisor's zero-ness can't be proven at compile time, folding to `0` would
silently remove that crash.  A constant nonzero divisor is still handled by
the ordinary both-operands-constant fold.  (This is caution rather than a
promise; see [A Math Error Is Not Preserved](#a-math-error-is-not-preserved).)
If the optimizer can determine
that a divisor *is* the constant `0` -- whether written literally or
arrived at via constant propagation -- it raises a `divide by 0` compile
error instead of emitting code it knows will crash.

### Associative Integer Chain Constant Folding

LSL parses `+` and `*` left-associative, so `e * 24 * 60 * 60 * 10` is
`(((e * 24) * 60) * 60) * 10` -- the literals are never adjacent, so the
ordinary both-operands-constant folder cannot combine them.  This pass gathers
the constant operands of an associative integer chain into a single literal,
for both `+` and `*`, and sees through redundant parentheses:

```
e * 24 * 60 * 60 * 10   ->   e * 864000
e + 1 + 2 + 3 + 4       ->   e + 10
(e * 2) * 3 * 4         ->   e * 24        // parens do not block the fold
```

It is restricted to **integer** `+` and `*`, where it is exact: both are
associative in Z/2^32 and LSL integers wrap on overflow (they never trap), so
the folded constant -- computed with the same 32-bit wraparound -- gives a
bit-identical result.  The single non-constant operand keeps its place, so a
side-effecting operand is still evaluated once, in order.  Float `+`/`*` are
**not** folded (neither is associative under rounding).  Measured saving: 18
bytes for the four-operand chains above (43 -> 25 bytes), plus 6 bytes recovered
when redundant parentheses previously blocked a full fold (31 -> 25 bytes).

### Negative Integer Literals

Negative integer constants are emitted as their unsigned 32-bit (two's
complement) representation.  For example, `-1` is output as `4294967295`
and `-2` as `4294967294`.  LSL's Mono runtime encodes large positive
integer literals in fewer bytes than a negative literal preceded by a
unary-minus operator, saving one byte per occurrence.  The saving is
measured, not assumed -- `sl_bench/Raw Results.md`, Operators table, 512
copies each in live SL: `g = g + 1;` is 5 bytes and `g = g + -1;` is 6,
and a positive literal's cost does not depend on its magnitude.

A unary minus over an integer constant is folded into that spelling
wherever it appears, including a minus over a name the optimizer has just
replaced with its value: `integer c = 12345; llListen(-c, ...)` emits
`llListen(4294954951, ...)`.

### Negative Float Literals

Negative float literals are emitted as `((float)-x)` rather than `-x`.
In Mono bytecode, this form saves one byte per occurrence because the Mono
runtime encodes the typecast form more compactly than the unary-minus form.

A NEGATIVE ZERO counts as negative here -- the test is the sign bit, not
`x < 0` -- so `-0.0` gets the same spelling and the same saving.  The cast
preserves the sign: `((float)-0.0)` prints `-0.000000`, and `llAtan2` against
it returns `-3.141593` where `+0.0` returns `3.141593`.  A global initializer
keeps the plain `-0.0`, since a cast is a syntax error there.

### Linkset Data Write Optimization

| Original                              | Optimized                         |
|---------------------------------------|-----------------------------------|
| `llLinksetDataWrite(key, "")`         | `llLinksetDataDelete(key)`        |
| `llLinksetDataWriteProtected(key, "", pass)` | `llLinksetDataDeleteProtected(key, pass)` |

Writing an empty string to a Linkset Data key is equivalent to deleting it,
and `llLinksetDataDelete` is shorter.

### Builtin Function Constant Folding

When arguments to LSL built-in functions are all compile-time constants, the
call is evaluated at compile time and replaced with the result:

| Functions folded |
|------------------|
| `llAbs`, `llFabs` |
| `llSqrt`, `llPow`, `llLog`, `llLog10` |
| `llSin`, `llCos`, `llTan`, `llAsin`, `llAtan2` |
| `llFloor`, `llCeil`, `llRound` |
| `llEuler2Rot` (when argument vector is constant) |
| `llModPow` |
| `llStringLength`, `llGetSubString`, `llSubStringIndex` |
| `llToUpper`, `llToLower` (pure-ASCII constant strings only) |
| `llInsertString`, `llDeleteSubString` |
| `llChar`, `llOrd` |
| `llList2String`, `llList2Key`, `llList2Integer`, `llList2Float`, `llList2Vector`, `llList2Rot` |
| `llList2List` |

Trigonometric functions use LSL's actual float32 math library so that the
folded result exactly matches what the viewer would produce at runtime.

A fold that would produce a NaN is never emitted: LSL has no source token for
that value, so the call or expression is left in its original form instead.
The same goes for an INFINITY out of a builtin -- what a builtin answers for an
infinite argument is a fact about that builtin, and `llPow(1.0, Infinity)` is
`NaN` in SL where C's `pow()` answers `1.0`.

But an infinity that arrives at a float32 STORE -- a variable initializer or
assignment, a list element, a vector or rotation component, a call argument --
does fold.  (A `return` is not a store: SL may return a float unrounded, so a
returned expression that would round to an infinity does not fold, and
`return 1.0e30 * 1.0e30;` stays as written.  Under `#pragma keep-precision` a
returned expression folds only when its exact value is a float32.)  A store is where SL narrows a float, an infinity is
one of the values that narrowing produces, and both signs have a literal
spelling, so the constant that replaces the expression is the value the script
held anyway:

```
was:  float f = 1.0e30 * 1.0e30;    a global hoisted into state_entry
now:  float f = 1e3000;             an ordinary constant initializer
```

A non-finite value that arrives from the SOURCE rather than from a fold still
has to be printed.  An infinity is spelled as an overflowing decimal literal --
`1e3000`, which SL saturates to `+Infinity` -- in every position: it is the only
spelling SL's global-initializer grammar admits, which has no cast, and in a
function body it is a compile-time constant where the `(float)"inf"` cast is a
string load and a runtime conversion.  A NEGATIVE infinity is `-1e3000` in a
global initializer and `((float)-1e3000)` in a function body, the same
cast-and-parens form every other negative float gets there: it is a Mono byte
cheaper than the bare literal, and a spelling that opens with `-` would paste
onto a preceding unary minus and emit `--1e3000`, a decrement token.  A NaN has no
literal, so it is spelled `(float)"nan"` / `(float)"-nan"`, the cast SL's
runtime evaluates to that value -- and in a global initializer, where a cast
cannot go, it is refused with a diagnostic naming `$Inf` and `$NaN` (see
"Compile-Time Builtins"), the eLSL spellings that work in either position.

`llFloor`, `llCeil`, `llRound`, and `(integer)` casts of a float saturate to
`-2147483648` (`INT_MIN`) for NaN or any value outside the 32-bit integer
range, matching SL's Mono VM (and unlike Go's host-arch-dependent
out-of-range float->int conversion).  `llRound(x)` folds the way SL computes
it, as `floor(x + 0.5)` with the addition done in float32, which itself
rounds: `llRound(0.49999997)` is `1` and `llRound(8388609.0)` is `8388610`
(measured in SL).

`llModPow(base, exponent, modulus)` is folded by treating all three
arguments as **unsigned 32-bit** integers, matching SL's Mono
implementation -- including a negative `base` (e.g. `llModPow(-2, 2, 5)`
folds to `1`, not `4`).  A `modulus` of `0` is left unfolded.

`llToUpper`/`llToLower` are folded only when the constant string is pure
ASCII.  Mono's invariant-culture casing keeps several non-ASCII code points
unchanged where Go's Unicode tables would map them (e.g. `i` with dot above,
micro sign, sharp S); a non-ASCII constant is left as a runtime call so its
casing matches SL exactly.

### Redundant Self-Assignment Removal

```
a = a;  // removed entirely
```

### Jump-Label Pair Elision

A `jump` whose target label is the next statement *executed* is removed: falling
through reaches exactly where the jump went, so the jump is redundant regardless
of how many other jumps target that label.  The "next statement executed" is the
jump's true fall-through successor, found by walking outward through the parent
chain: past the end of any enclosing blocks, and out of an `if`'s then- or
else-branch to the statement after the whole `if` (a sibling branch is never the
fall-through successor).  The walk stops -- and the jump is kept -- when
fall-through would loop back through an enclosing `for`/`while`/`do` or return
from the function or event body.  This handles a `jump X` directly before `@X`, a
`jump X` ending an arbitrarily nested block, and the common case of a `jump X`
ending each arm of an `if`/`else` cascade whose successor is `@X` (e.g. the
multi-return tail an inlined function leaves behind).  The label itself is left
to Dead Label Elimination (below), which drops it once no jump targets it; both
run inside the optimization loop, so a label freed by removing its last jump is
reaped promptly and the emptied body is visible to the remaining passes.

### Jump-to-Return Conversion

A `jump L` is rewritten to `return;` when reaching `L` is equivalent to
returning -- that is, when `@L` sits at the tail of the enclosing function or
event body, with nothing executable between the label and the body's end.  This
is the companion to Jump-Label Pair Elision: that pass removes a jump whose
target immediately follows it, but deliberately keeps a jump to the body's
*end*-label (where there is code between the jump and the label, or the jump is
buried in an `if` branch); this pass converts those to `return`.  The freed
label is then dropped by Dead Label Elimination.  The conversion is restricted
to void context (events, and functions with no return type): a bare `return;`
is invalid in a value-returning function, and falling off the end of one yields
a default value rather than an explicit return.  Saves ~4 bytes per converted
jump (the jump and the orphaned label, minus the return).

```
foo(integer x) {
    if (x)
        jump done;          // output: if (x) return;
    llOwnerSay("work");
    @ done;                 // output: label removed
}
```

### Tail-Return Elision

A bare `return;` that sits at the tail of a void function or event body --
nothing executable between it and the body's end -- is removed: control falls
off the end, which returns, so the explicit return is a no-op that only wastes
bytes.  The tail test is the same walk Jump-to-Return Conversion uses for its
target label, so the return may end the body directly, end an arbitrarily
nested block, or be an arm of a trailing `if`/`else` (an `else` branch reduced
to just `return;` is dropped entirely).  Such returns come from user code and
from lowering -- e.g. a `switch` whose `case` body is just `return` lowers to
an if/else cascade with `return;` in one arm.  Like Jump-to-Return Conversion
this is void-only; a value-returning function's tail `return expr;` is
required and untouched.

```
sendNext() {
    llOwnerSay("work");
    if (!busy)
        busy = TRUE;
    else
        return;             // output: return and the whole else branch removed
}
```

(A tail return in a *then*-branch works too: the emptied branch is folded
away by negating the condition, so `if (busy) return; else busy = TRUE;`
becomes `if (!busy) busy = TRUE;`.  The negation is only synthesized for
integer conditions -- non-integer truthiness, notably key, has no simple
complement.)

### Dead Label Elimination

A label that no `jump` targets is removed.  A label is purely a jump target,
so one nothing jumps to is a no-op that only wastes bytes.  Such labels are
left behind by lowering -- for example the end-label of an inlined value-
returning function whose only return was the tail return (the trailing jump
falls through and is dropped, orphaning the label), or a loop break-label
whose `$break` became unreachable.  Labels are scoped per event/function, so
the analysis is done per body.

### Tail-Recursion Elimination

A self-call in tail position -- the whole expression of a `return f(...)`, or a
`f(...)` statement that is the last thing `f` does on its path -- is rewritten
into a loop: the call arguments are assigned back to the parameters and control
jumps to a label at the top of the body.  This reuses a single stack frame
instead of recursing.

Each argument is evaluated exactly once.  When an argument reads a parameter
that an earlier assignment would overwrite, the parameters are assigned in a
different order instead -- `f(n - 1, acc + n)` assigns `acc` before `n`, and
needs no temporaries at all:

```
integer f(integer n, integer acc) {    integer f(integer n, integer acc) {
    if (n <= 0) return acc;                @top;
    return f(n - 1, acc + n);     ->       if (n <= 0) return acc;
}                                          acc = acc + n;
                                           --n;
                                           jump top;
                                       }
```

Reordering the assignments reorders argument evaluation, which SL performs left
to right, so it is done only when every argument of the call is a read or an
arithmetic operator: no call of any kind, no assignment or `++`/`--`, and no `/`
or `%` whose divisor is not known to be non-zero.  Otherwise -- and for a
genuine cycle such as `f(b, a)`, where no order works -- every argument is
captured in a temporary first, left to right, and the parameters are written
afterwards.

```
countDown(integer n) {                 countDown(integer n) {
    if (n <= 0) return;                    @top;
    llOwnerSay((string)n);        ->       if (n <= 0) {
    countDown(n - 1);                          return;
}                                          }
                                           llOwnerSay((string)n);
                                           --n;
                                           jump top;
                                       }
```

A self-call that is not in tail position (its result feeds an enclosing
operator, or code runs after it) is left as ordinary recursion.  So is every
self-call of a function that can `jump` past the declaration of a local and then
read it: a new call finds the local zeroed, the next pass of a loop would not.

### Empty Statement and Block Cleanup

- Empty statements are removed.
- Redundant nested blocks are collapsed to a single pair of braces.
- Nested blocks with no variable declarations are merged.

### Side-Effect-Free AND Expansion

`if (a && b && c) { body }` where the entire condition contains only AND
operators and no side effects is rewritten as nested `if` statements:

```
if (a) {
    if (b) {
        if (c) {
            body
        }
    }
}
```

This reduces bytecode because each inner `if` compiles more compactly than
the combined boolean expression.  The braces are free -- they exist only in
the source text, not in the compiled script.

### Common Subexpression Elimination for Idempotent Built-ins

When a nullary built-in function whose return value is invariant for the
script's entire run appears three or more times in a single basic block, it is
called once and the result is cached in a local variable.  All subsequent uses
within the block are replaced with reads of the cache.

The idempotent whitelist:

| Function       | Why invariant                                              |
|----------------|------------------------------------------------------------|
| `llGetOwner`   | Owner only changes on transfer/deed, both reset the script |
| `llGetKey`     | Prim UUID is stable from rez to delete                     |
| `llGetCreator` | Never changes                                              |

Break-even: N=3 calls (3x52=156 bytes without CSE vs 56+52+3x14=150
bytes with CSE; costs from bench-cache and bench-frame, 2026-05-22).
A basic block ends at any branch statement (`if`, `while`, `for`, `do`,
`switch`, `state`, `jump`, `label`, `return`, `break`, `continue`).

Functions with `NoSideEffect` but state-dependent return values (e.g.
`llGetScale`, `llGetPos`) are deliberately excluded from the whitelist.

### Local Variable Slot Merging (opt-in)

With `#pragma merge-vars`, local variables in non-overlapping (sibling) scopes
of the same type are merged into a single slot, reducing per-call memory.
Phase 1 collapses sibling-scope locals into a synthetic `__ZZ*` slot so the
second scope reuses the first slot's allocation instead of declaring a new one.
Two locals are treated as conflicting (and kept apart) when one's declaring
block lexically encloses the other's; this nesting is read from the AST block
structure rather than the scope tree, so it stays correct after passes such as
auto-inline synthesize new nested blocks without rebuilding scopes.
Phase 2 reuses parameter slots for body-level locals that are first declared
after the parameter's last read.  Bodies containing `jump` statements are
skipped because a `goto` can bypass a declaration.

The pass runs last of all the transforms, immediately above name shrinking and
the emitted-code guard, with declaration reordering directly behind it.  That
placement is what lets it see the final set of locals -- including bodies whose
only `jump` was a `$break` the earlier passes have since converted -- and what
puts its renaming in front of the re-parse guard.

### Dead Init Elimination

When a body-level variable's first use is an unconditional simple write with a
side-effect-free RHS, the write is folded into the declaration and the separate
assignment is removed.  The declaration's own initializer -- whether it was
written, or is the implicit zero -- is dead at that point, so it is discarded,
unless it has a side effect of its own.

```
// before
integer x;
x = n + 1;

// after
integer x = n + 1;
```

A run of dead stores collapses in a single compile, not one store per compile:

```
// before
string b;
b = "\n ";
b = "";

// after
string b = "";
```

### Declaration Reordering for Fast-Slot Promotion (opt-in)

With `#pragma reorder-decls`, the leading run of body-level variable
declarations is reordered by usage frequency so the most-used locals land
in the fast-access window (slots 1-4, 14 bytes/access vs 15 bytes for
slot 5+).  Dependency edges between initializers are respected; when a
high-frequency declaration's initializer references a lower-frequency
variable, the initializer may be separated out as a standalone assignment
if the byte saving exceeds the zero-init overhead.  A local whose name an
earlier initializer uses for an OUTER variable stays below that initializer,
and an initializer that reads such an outer name is never separated (see
[A Local's Own Initializer](#a-locals-own-initializer)).

The pass runs immediately after slot merging (see above), so the synthetic
`__ZZ*` slots merging creates compete for the fast window on their real,
post-merge access counts.  The two are one unit: separating them costs bytes.

### Constant Hoisting (opt-in)

With `#pragma hoist`, frequently-repeated float constants are promoted to
global variables.  A single global variable reference costs fewer bytes than
repeating the same float literal at every use site.  The pass runs late, after
the optimize loops, so that constants consolidated by earlier passes are
visible.  Nothing that propagates a write-once constant back to its read sites
may run after it -- that would undo the hoist -- which is why slot merging's
follow-up below it recounts variables without checking them.

### Repeated Calls

A call repeated with the same arguments in one block -- typically an else-if
chain testing `llList2String(L, i)` -- is computed once into a local when that
makes the script smaller:

```lsl
if (llList2String(L, i) == "a") ...
else if (llList2String(L, i) == "b") ...
// ->
string __v_00001 = llList2String(L, i);
if (__v_00001 == "a") ...
else if (__v_00001 == "b") ...
```

Only functions whose result depends on nothing but their arguments
(`llList2*`, `llGetSubString`, `llSubStringIndex`, the math functions, ...)
are cached, and only while nothing can change those arguments.  A local is not
free, so a cheap call used twice (`llAbs(n)`) is left alone; the cost model
decides each case.  A three-way chain like the one above measures 96 bytes
smaller in Second Life.  A two-way chain is closer to even: it is cached when
the model says so, which can depend on the rest of the function.

Your own functions are cached the same way when the compiler can see from the
body that a call's result depends only on its arguments and on globals that
nothing changes in between.  Such a function, and every function it calls:

- assigns to no global and changes no state;
- calls only the built-ins above and other such functions -- so a function
  that calls `llFrand`, `llGetTime`, `llGetPos` or `llOwnerSay` is never
  cached, however deep the call;
- is not recursive.

A function with a loop, a `jump`, or a `/` or `%` by a value that might be zero
might never return (or might stop the script with a Math Error), so it is
cached only from a statement that does nothing else observable around the
call -- `if (f(x) == 1)`, `string s = f(x);`, `llOwnerSay(f(x))` -- and not
from `n = bump() + f(x)`.

A function that reads a global is cached only while no statement between the
uses assigns to that global or calls a function that might.  Under `#pragma
keep-precision` a `float` function is cached only when every value it returns
is already exact as a float32 (a float variable or literal, a built-in's float
result, or an integer small enough, such as `5`): SL can pass a returned value
back at full precision -- even an integer one, as in `return n;` -- and a
cached copy would round it.  By default that is not kept (see "Float Precision
Is Not Kept by Default").

`$noSideEffect(f)` does not make `f` cacheable: it says an unused call may be
dropped, not that two calls give the same answer, and the body is there to
check.  `$hasSideEffect(f)` stops it, for `f` and everything that calls it.

### Zero-Value Declarations

A declaration that starts at its type's zero value is printed in whichever of
its two equivalent spellings SL compiles smaller.  SL compiles a bare
`integer x;` 4 bytes smaller than `integer x = 0;`, but a bare `vector v;` 8-10
bytes LARGER than `vector v = <0, 0, 0>;`, and a bare `rotation r;` 12 bytes
larger than `rotation r = <0, 0, 0, 1>;`.  So:

```lsl
integer x = 0;     // ->  integer x;
vector v;          // ->  vector v = <0, 0, 0>;
rotation r;        // ->  rotation r = <0, 0, 0, 1>;
```

This applies to globals and locals.  A local declaration re-runs every time
control reaches it, with or without an initializer, so the value is the same
at every point.  `float`, `string`, `list` and `key` declarations are left as
written: they measured the same both ways, or (for `key`) the two spellings
are not the same value.

### Name Shrinking (opt-in)

With `#pragma shrink-names`, every user-defined identifier (variables,
functions, states) is renamed to the shortest available name.  Names are
assigned in order of usage frequency: the most-used identifier gets a
single-letter name, the next most-used gets the next letter, and so on.
Names that would collide with LSL keywords, built-in functions, or event
names are skipped, as is every name that survives renaming --
`$reference`-protected identifiers, event handlers, and user labels (labels
are never renamed, and SL rejects a variable that shares a label's name).

What a name costs in SL decides the order.  A local variable's name costs
nothing in compiled Mono code, so locals are named last.  A parameter's name
costs once per DISTINCT spelling in the whole script, so the k-th parameter of
every function and event shares one name.  Locals in different functions share
names the same way.  Globals, functions, parameters and states get the
single-letter names first; when there are more of them than single letters,
states come first, because a state's name is paid again for each of its event
handlers.

This typically saves hundreds of bytes on large scripts.

### Unused Parameter Removal (opt-in)

With `#pragma unused-params`, parameters that are declared in a function
signature but never mentioned inside the body are removed from both the
declaration and all call sites.  Arguments at removed positions are dropped
from every call as long as none of them has side effects.  A parameter the body
only WRITES (a dead store) is mentioned, and is kept: dropping it would leave
the write with nothing declaring it.  A `$reference(p);` of the parameter inside
the body keeps it; a global `$reference(f);` keeps the function `f` from being
elided, not its signature, so `f`'s unread parameters still go.

Each removal is reported as a warning (`W9207`), because it changes the
signature a *separate* script would have to call this one with, which nothing
in this compile can see.  `#pragma no-warn` silences the report without
turning the removal off.

## Developer Tools and Annotations

### Side-Effect Annotations

```
$noSideEffect(myFunc);    // tell the optimizer myFunc has no side effects
$hasSideEffect(myFunc);   // tell the optimizer myFunc has side effects
$reference(myFunc);       // prevent myFunc from being removed as dead code
```

`$noSideEffect` allows the optimizer to eliminate calls to `myFunc` when the
return value is not used.  This is useful for wrapper functions that simply
read state.

`$hasSideEffect` is the counterpart: it explicitly marks a function as having
side effects, preventing the optimizer from removing calls to it even when
their return value is discarded.

Neither is needed for a repeated call to be computed once (see
[Repeated Calls](#repeated-calls)): that is decided from the function's body,
which has to show that the result depends only on the arguments and on
globals.  `$noSideEffect` does not promise that -- a function that reads
`llGetTime` has no side effect and a different answer every time -- so it does
not make a function cacheable.  `$hasSideEffect` does stop it, on the function
named and on any function that calls it, and on a built-in too.

`$reference` prevents a function from being eliminated even when no call site
is visible, which is necessary for functions called through reflection or
registered as callbacks in ways the optimizer cannot trace.

`$idempotent(funcName, state)` is reserved for a future optimization and is
currently a no-op.  The `state` argument is a bare identifier -- one of
`always`, `never`, or `rezzed` (not a quoted string); any other identifier is
rejected with "invalid idempotent type".  Declarations are accepted and parsed
but have no effect on the optimizer.

### Elidable Event Handlers

Prefixing an event handler with `%` marks it as elidable: if the body is
empty after optimization, the handler is omitted from the output entirely.
Without `%`, an empty handler is always emitted.

```
%timer() {
    // omitted when body is empty after optimization
}

state_entry() {
    // always emitted, even when empty
}
```

This is useful in library files that provide a default handler which may
reduce to nothing after inlining or constant folding.

A state cannot be left with no handlers.  Second Life has no such form --
`default { }` and `state two { }` are both a syntax error there -- so eliding
the last handler out of a state is refused:

```
default { %state_entry() { } }
    default has no handlers left: state_entry was elided because its body is
    empty, and SL refuses a state with no handler in it; drop the `%' from a
    handler default should keep
```

Any handler satisfies the rule, not just `state_entry`: `default { timer() { }
}` is a legal script.  Note also that eliding an empty `touch_start`, `touch`,
`touch_end` or `money` handler is not behaviour-preserving -- their presence is
what sets the object's touch cursor and Pay option -- which is why `%` is opt-in
per handler.

### Preserved Comment Lines

A comment line that begins with `//@` at column 1 is passed through to the
output unchanged.  All other `//` and `/* */` comments are discarded during
compilation.

```
//@ This line appears verbatim in the compiled output.
// This line is removed.
```

### L2R Evaluation Marker

The token `$(` introduces an `if` condition that requests strict
left-to-right evaluation order for the boolean expression:

```
if $( a() && b() ) {
    doSomething();
}
```

Normally the LSL VM evaluates operands in an implementation-defined order
for some operators.  The `$(` form guarantees that each sub-expression is
evaluated strictly left to right, which matters when the sub-expressions have
observable side effects.  The closing `)` ends the condition as normal.

### Predefined Constants

The following constants are injected automatically without any declaration:

| Identifier      | Value                                    |
|-----------------|------------------------------------------|
| `SEPARATOR`     | Non-printable string separator character |
| `SEPARATOR1`-`SEPARATOR4` | Additional separator characters |

### Reserved Identifier Prefix

Identifiers beginning with `__ZZ` are reserved for use by the optimizer
itself.  Internal passes (currently variable-slot merging) synthesize
fresh names using this prefix.  User code must not declare any
identifier (variable, parameter, function, state, or label) whose name
starts with `__ZZ`; if such a name appears in user source it may be
shadowed or renamed unpredictably by later passes.

### Function Aliasing

At global scope, `$alias NewName = ExistingName;` makes `NewName` a synonym
for `ExistingName` everywhere in the script:

```
$alias say = llOwnerSay;
// all calls to say(...) are replaced by llOwnerSay(...)
```

`$alias` renames the IDENTIFIER, so a *declaration* spelled `NewName` is
renamed along with every use of it -- a global, a local, a parameter or a
function.  That is what makes an alias whose name is also a parameter name
work: every `V` in

```
integer myVar;
$alias V = myVar;
integer twice(integer V) { return V * 2; }
```

becomes `myVar`, the parameter included, so the body still reads its argument
rather than the global.

It follows that `NewName` and `ExistingName` cannot both end up declared in one
scope, and elslc refuses an alias that would do so rather than emitting two
declarations with the same name -- which is not eLSL that Second Life would
reject for being eLSL, it is plain LSL that SL rejects for being wrong.  Two
aliases sharing one target are refused for the same reason.  Aliasing onto a
name declared in an *enclosing* scope is ordinary shadowing, which LSL allows,
and is allowed here too.

`$alias` does not reach state names or `$struct` type names; only the
identifier kinds listed above are renamed.

### Custom Event Declarations

`$event name(params);` declares a custom event type for use with the
internal event dispatch system.  All standard LSL events are declared this
way internally; if Second Life introduces a new event not yet known to the
compiler it can be declared with this syntax.

### The elslsim Simulator

The repository includes `elslsim`, a Second Life script simulator used to
validate the optimizer (every `RESULT:` test case dual-runs unoptimized
and optimized code through it) and to test scripts deterministically.
Scripts run against a **virtual wall clock**: `llGetTimestamp`,
`llGetUnixTime`, `llGetDate`, `llGetWallclock`, `llGetGMTclock`, and
`llGetTime` never read the host clock, `llSleep` advances simulated time
instantly, and `llSetTimerEvent` fires on the virtual clock.  Time passes as
it does in Second Life: a script gets one event a frame, 45 a second, and a
library function that makes its caller sleep there does so here.  Two
simulator-only builtins control the clock:

```c
simSetTime("2026-12-31T23:59:55.000000Z");  // reposition the wall clock
simAutoAdvance(0.05);  // advance the clock after every event; 0 disables
```

They are registered only inside elslsim; plain elslc rejects them
unless the script declares bodyless prototypes
(`simSetTime(string timestamp);`), which compile to nothing.  Setting
the clock to just before midnight Dec 31 and sleeping across it runs
instantly, 365/366-day year-length change included.  See
`simulator/Functions.md` for the full implementation-status table and
`simulator/CLI.md` for the interactive world mode (including the
`time [TIMESTAMP]` command).

Give it `--std` for a script written for Second Life: what SL's compiler
refuses is then refused.  The simulator is held to answers recorded in Second
Life, some 4000 expressions and 50 scripts, by its own tests.  Vector and
rotation arithmetic and the library's float functions, `llEuler2Rot`
included, agree with the grid bit for bit.  What was found that way and what
still differs -- memory above all, which it does not limit -- is in
`simulator/SL-Differences.md`.

## The elslsize Size Predictor

`elslsize` predicts what `llGetUsedMemory()` will report for a **standard LSL**
script, and says where the memory goes: one figure per global variable, per
user-defined function and per event handler, then the per-script overhead, the
block rounding and the heap.

```sh
$ cat trivial.lsl
default { state_entry() { llOwnerSay("hi"); } }

$ elslsize trivial.lsl

Events:
   356  default.state_entry
  ----
   356  events

     6  strings
  ----
   362  code, by element
     0  globals, measured
  2407  per-script overhead
  ----
  2769  code

  3072  code in 6 blocks of 512
   292  heap (292 base + 0 globals)
  ----
  3364  llGetUsedMemory
```

That script reads **3364** in world.

A script with globals shows two figures for them, and they answer different
questions.  The `Globals:` section itemizes what each declaration costs by the
element model, which is the view for "which global is expensive"; its subtotal
is labelled `globals, by element` and does **not** feed the total, because the
element model was superseded for globals by the whole-declaration one.  The
figure that does feed it is `globals, measured`.  The three lines above the
rule always sum to `code`.

`--sort` orders each section largest first -- the view for finding where the
space went.  `--summary` keeps only the subtotals.  `--json` emits the same
breakdown for a script to read.  A path of `-` reads the script from standard
input, and several files may be given at once; as with the other commands, the
flags come before the file names.

### Why a reading has two halves

```
llGetUsedMemory() = 512 * ceil(code_bytes / 512)  +  heap_bytes
```

Code is allocated in 512-byte **blocks**; the heap the globals occupy is not.
That single fact explains the two things that surprise people about SL script
memory, and `elslsize` models both halves separately because of it:

- **One integer global moves a reading by exactly 8 bytes.**  It is heap.
- **A small function often moves a reading by nothing.**  It is code, and until
  the code crosses a block boundary the reading cannot see it.

### How good it is

Against 46 live readings from Agni -- 44 single-feature probes plus two whole
scripts the constants were not fitted to -- the prediction is **exact on 36**
and **one block (512 bytes) out on 10**, in both directions.  It is never out by
more than one block.

The `llGetUsedMemory` line is the number to trust.  `code` is its input and
carries a few hundred bytes of unexplained scatter, most of which the block
rounding hides.  [Documentation/SLMemoryModel.md](Documentation/SLMemoryModel.md)
records every measurement behind the model, including the dozen constructs that
measured at **zero** -- the CIL element model already prices them correctly.

### What is still not predicted

The heap a script allocates once it **runs**: values built at run time, a list
that grows, the event queue.  The prediction is for the reading at the top of
`state_entry`.  A reading taken later is larger by whatever the script has since
allocated.

### Standard LSL only

The input is parsed under `#pragma standard` and `#pragma no-optimize`, so the
eLSL extensions are refused rather than lowered and no optimization is applied:
what is measured is the script *as written*, the program Second Life is handed.
Use `elslc --std --pragma show-savings` when you want the sizes of the
*optimized* program instead.

The library behind the command is `package codesize`; the model itself is
`script.SLMemory`, alongside the CIL cost model it extends.

## The Compile Server

`elslcd` is elslc as a gRPC service, and `elslcr` is its client.  `elslcr`
takes exactly elslc's options and writes exactly what elslc would -- the same
stdout, stderr and exit code -- but the compile runs in the server:

```sh
make remote                       # builds remote/elslcd and remote/elslcr
elslcd &                          # listens on localhost:7651
elslcr -I lib script.lsl > script.out.lsl
elslcd --listen unix:/run/elslc.sock &
ELSLC_SERVER=unix:/run/elslc.sock elslcr script.lsl
```

The source, the rc files and every file the source includes stay on the
client's side.  `elslcr` reads its rc files and the source and sends the
source with its options.  The server then answers either with the result or
with the name of a file it needs -- an `#include` or `#import` file, or a
`--preamble` -- and `elslcr` sends that file's contents back, until the result
comes.  Names are resolved as a local elslc resolves them, relative to the
client's working directory.  `remote/elslcpb/elslc.proto` is the protocol.

Some of elslc's options do not reach the server: `--defsource`, `--defcache`
and `--defage` are elslcd's own (the server's definitions are what it compiles
against; elslcr warns that they are ignored), and the `TRACE_FILE` define,
which would make the server write a file, is dropped with a note.  `elslcr
--version` reports both the client's version and the server's.  The
connection is not encrypted or authenticated, and the client hands the server
any file it asks for, as a local compile hands the compiler any file the source
`#include`s: run elslcd on a socket only trusted clients can reach, and point
elslcr only at a server you trust.  elslhelper can use elslcr in place of
elslc with `--elslc=PATH`, `--server` going in `--flags` or `$ELSLC_SERVER`.

When a new `elslcd` is installed over the running one, the server notices --
the system tells it (inotify on Linux, kqueue on macOS), it does not poll -- and
checks that the new binary runs (`--version`).  At the first moment no compile
is in progress it stops and exits with status 75, for launchd (or systemd, or
any supervisor) to start the new binary.  It never exits in the middle of a
compile.  `--norestart` turns this off.  The job must restart a server that
exits, which with launchd is `KeepAlive`:

```xml
<key>ProgramArguments</key>
<array><string>/path/to/elslcd</string></array>
<key>KeepAlive</key>
<true/>
```

`KeepAlive` given as `{SuccessfulExit: false}` restarts it too, since 75 is not a
successful exit.  A client that starts while the server is gone waits for it
-- up to `--wait` (10s by default) -- rather than failing.

`remote/` is a Go module of its own, so that building eLSL does not need gRPC;
`make remote/proto` regenerates the stubs after a change to the `.proto`.

## Syntax Errors

A syntax error says what is wrong in the terms you wrote it in, and why when
the compiler can tell, rather than naming the parser's tokens:

```
s.lsl:7:43 syntax error: unexpected `+` after `key`: a type is not a value (a cast is written `(key)x`)
s.lsl:2:11 syntax error: missing `;` after `1` at the end of line 1
s.lsl:6:17 syntax error: `str` is not a type; did you mean `string`?
s.lsl:9:5 syntax error: `switch` is a keyword only under `#pragma enhanced`; without it, write `$switch`
s.lsl:3:9 syntax error: a `for` header cannot declare a variable: declare `i` before the loop
```

The position is still where the parser stopped, which for a missing `;` is
the start of the next line; the message names the line the `;` belongs on.

The `#pragma enhanced` message is given only when the statement would parse
with the pragma on: `switch (x) {` gets it, but `const;` or a function named
`const` does not, since those are ordinary names without the pragma.

A brace left out or doubled shows up far from the mistake -- at the end of the
file, or at the next function -- so for those the message also says which
brace it was, going by the indentation:

```
s.lsl:11:0 syntax error: unexpected end of file: a `}` is missing, going by the indentation for the `{` on line 6
s.lsl:7:11 syntax error: a statement outside any function or event -- going by the indentation, the `}` on line 6 is one too many
```

That part is a guess: it assumes each `}` is indented like the line its `{` is
on, and a file indented some other way can mislead it.  Where nothing more
specific applies, the message lists what the parser would have accepted, in
words where a list would be long: `expecting an expression`,
``expecting a type or `)` ``.

## Semantic Checks

Beyond optimization, elslc validates the script and reports:

- Type mismatches in expressions and assignments
- A unary operator applied to an operand type Second Life refuses.  SL takes
  `++` and `--` on `integer` and `float` only, `~` on `integer` only, and unary
  `-` on `integer`, `float`, `vector` and `rotation`.  `!` is `integer`-only in
  SL and eLSL extends it -- see *Boolean Expression Optimization* -- but a `!`
  on a `float` or a `key` is refused, because neither has a lowering that is
  both legal LSL and correct
- Undefined identifiers
- Missing or mismatched return types
- Use of undefined variables (before assignment)
- Global variable initializers that are not compile-time constants
- Incorrect argument counts to built-in functions
- Jumps to labels that do not exist or are only visible in a nested or
  sibling scope (Second Life requires the target in the same or an
  enclosing scope)
- Duplicate label names within one event or function (illegal in SL, which
  scopes labels per handler)
- A global function DEFINED with the name of a function Second Life provides,
  which SL refuses with "Name previously declared within scope".  A bodyless
  PROTOTYPE of such a name is not refused: it compiles to nothing, so there is
  no emitted declaration to collide with, and it is how a script announces a
  function plain elslc does not know about -- see *The elslsim Simulator*.  A
  local variable or a parameter MAY take a builtin's name, because Second Life
  accepts those; a global variable may not, and already could not
- `$error("msg")` directives in source

## Development and Credits

**eLSL** was originally written by **Quark Idlemind** to make writing
LSL less painful, under the name **lslparse** -- which it outgrew, being
a transpiler, optimizer, simulator and editing environment rather than a
parser. The new syntax was heavily inspired by the
[Go programming language](https://golang.org). Over time it evolved to
include a comprehensive optimization pipeline.

More recently, Quark has used agentic coding techniques to refactor
and significantly enhance the tool. Quark also studied Sei Lisa's
excellent [LSL-PyOptimizer](https://github.com/Sei-Lisa/LSL-PyOptimizer)
for additional optimization ideas that were missing from **eLSL**.

## See Also

- [Full Grammar Reference](Documentation/BNF.md)
- [The LSL Nobody Told You About](Documentation/LSL-Oddities.md) -- how LSL really behaves, measured on the live grid: operators, floats, strings, lists, states, the event queue and memory.
- [Optimizer Safety Guide](Documentation/OptimizerSafety.md) -- required reading before adding or extending an optimization pass.
- [Floats in LSL and elslc](Documentation/Floats.md) -- how SL rounds floats, and what optimization does to them.

## License

Copyright 2026 Quark Idlemind

Licensed under the Apache License, Version 2.0 (the "License"); you may
not use this project except in compliance with the License.  A copy of
the License is in the [LICENSE](LICENSE) file and at
<http://www.apache.org/licenses/LICENSE-2.0>.

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
