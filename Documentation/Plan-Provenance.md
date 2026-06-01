# Plan: Provenance comments (`#pragma provenance`)

Status: PLANNED (2026-05-31).  Tracking: see `Tasks.md`.

## Goal

Add an opt-in mode that appends a trailing comment to each emitted output line
tying it back to the original source it came from -- file, line, the original
function/event it was written in, and (for variable declarations) the original
identifier name(s).  The motivating need: after optimization (constant folding,
merge-vars, auto-inline) the generated LSL no longer resembles the source, and
it is hard to tell where a given line originated -- especially lines pulled in
from an inlined library function.

This is a debugging aid for humans (and AIs reading the output).  It is not
uploaded to Second Life as-is; the LSL compiler strips comments anyway.

## Output format

A distinct marker -- the package constant `provMarker` (default `//#`), so it is
defined once and never hardcoded at a call site -- making the comments trivially
greppable:

```
//# File:Line:Function                      -- a statement line
//# File:Line:Function:Name[, File:Line:Function:Name]...   -- a variable decl
```

- `File` is the path **as the parser sees it**.  The main file's name is
  **empty** (`//# :151:foo`); only `#include`/`#import` files carry a name
  (`//# lib.h:14:bar`).
- `Line` is the 1-based source line the node started on.
- `Function` is the original function or event the line was **written in**.  For
  inlined code this is the inlined function, not the host event.
- `Name` appears only on variable declarations.  When merge-vars folds several
  originals into one slot, every origin is listed, comma-separated.

Worked example (illustrative):

```
if (expression) {              //# :151:foo
    statement_1;               //# :152:foo
    if (expression) {          //# lib.h:14:bar     (inlined function "bar")
        statement_2;           //# lib.h:15:bar
        statement_3;           //# lib.h:19:bar
    } else {                   //# lib.h:21:bar
        statement_4;           //# lib.h:22:bar
    }                          //# lib.h:14:bar      (closing brace == opener)
}                              //# :151:foo
integer aX;                    //# :100:foo:x, :110:foo:found, lib.h:42:myInln:x
```

Rules:
- A comment is emitted for every line-emitting construct: simple statements,
  variable decls, compound-statement **headers** (`if (...) {`, `while`, `for`),
  `} else {`, and **closing braces** (a closing brace inherits its opener's
  origin -- same file and function as the construct it closes).
- **No** comment is emitted when a node has no recoverable origin (truly
  synthetic lines) or on the interior lines of a multi-line string literal (the
  comment lands on the structural line where the construct ends).

## Activation

A pragma, not a CLI flag: in normal use lslparse is invoked indirectly, so a
pragma is the programmer's only lever.

```
#pragma provenance
```

Stored in the existing `lex.pragmas` map (same mechanism as `merge-vars`,
`no-optimize`, etc.).  Most useful together with the optimizer on -- the whole
point is to map mangled/inlined output back to source -- but it must also work
with `#pragma no-optimize`.

## Design

### Why a per-node slice, populated early, copied by Clone

The data is carried on the nodes themselves:

```go
type Provenance struct {
    File     string // include path; "" for the main file
    Line     int    // 1-based source line (matches yy.line)
    Function string // original function/event this node was written in
    Name     string // original identifier; "" except on variable decls
}
```

Each line-emitting node type gains a field:

```go
Provenance []Provenance
```

A slice (not a single value) because a merge-vars slot decl carries one entry
per merged original, each possibly from a different file/function.  An **empty**
slice means "no comment".

A **value** slice `[]Provenance` (not `[]*Provenance`) is correct and simpler --
verified empirically (regenerate + build) given the two generator changes in
"Generator changes" below.  The `Provenance` *type* must be defined in its own
file, **not** in `types.go`.

Key property that makes this cheap: the generated `Clone()`
(`script/types_generated.go`, produced by `generators/generate/generate.go`)
copies every field except `parent`.  So if provenance is stamped on the
un-optimized tree, **auto-inline carries it through for free** -- a cloned
(inlined) node already holds the inlined function's origin, with no
inliner-specific code.  This is why the field lives on the node and is filled
before optimization.

Only two kinds of pass then do extra work:
- **merge-vars** appends each merged variable's `Provenance` onto the slot
  decl's slice (with a fresh copy, so it never mutates a backing array shared
  via `Clone`).
- **Other synthesizers** (inliner argument/return temps, inserted labels/jumps,
  switch/break/continue lowering) copy the `Provenance` of the AST node they
  derive from -- "use the node that caused it".

### Recovering the function name

The parser builds inner statements (bottom-up) before the enclosing
`FunctionDecl`/`EventDecl` is reduced, so the function name is not reliably
available at reduction time.  Instead, fill provenance in a **post-parse
initialization pass** (after `Parse`, before `Optimize`): walk the tree and for
each line-emitting node set a one-entry slice from `yy.file`/`yy.line`, the
nearest enclosing `FunctionDecl`/`EventDecl` (found by walking `parent`), and
the decl name for variable decls.  This sidesteps yacc timing entirely and is
independently testable on the un-optimized tree.

### Distinguishing the main file from includes

`yyLex` embeds `input`, whose `path` field is the **current** file and is
swapped as `#include`s are pushed/popped on `lex.stack`.  Add a separate
`basePath string` on `yyLex`, set once at construction to the original path.
(Do not name it `path`: that would shadow the embedded `input.path`, which
`x.path` references throughout lex.go for error locations.)  The init pass emits
`File == ""` when a node's `yy.file == lex.basePath`, else the include path.

### Printing mechanism (the hard part)

The `String()` methods call the comment emitter **unconditionally** and let it
return `""` when the feature is off, so no on/off checks litter the printing
code.  The emitter lives on the lexer, which already owns the pragma state:

```go
func (lex *yyLex) provComment(p []Provenance) string {
    if lex == nil || !lex.pragmas["provenance"] || len(p) == 0 {
        return ""
    }
    // " " + provMarker + " " + entries joined ", " as File:Line:Function[:Name]
}
```

A node reaches its lexer through `yy.lex` (every node carries `yy`, and
`yySymType` holds `lex *yyLex`).  The **generator** emits a thin per-type wrapper
for every type that has a `Provenance` field, so `String()` just calls a method
on the node itself:

```go
func (n *T) ProvComment() string { return n.yy.lex.provComment(n.Provenance) }
```

Reading `pragmas["provenance"]` per call means there is no separate package-level
toggle to set and clear, and -- because each node uses *its own* lexer -- it is
concurrency-safe across scripts without `formatMu` (unlike the shared
`Newline`/`Space` globals).  The marker is the `provMarker` constant, never a
literal at the call site.

The remaining subtlety is brace ownership.  A `if (cond) {` line is
`If.String()` emitting `if (cond) ` followed by the body `Block`, whose
`String()` emits `{`+Newline -- so the *header line's* terminating newline (and
the closing `}` line's) is emitted by **Block**, not the construct.  Therefore:

- `AStatement` (expression statement) and `VariableDecl` append their own
  `ProvComment()` before their `;`+Newline.  `VariableDecl` may list several
  entries (the merged-origin case).
- `Block.String()` tags the opening `{` and closing `}` lines with the **owning
  construct's** comment.  `Block` already inspects `b.parent` (for else
  spacing); reuse that: when the parent is `If`/`While`/`For`/`Function`/
  `DoWhile`, call the parent's `ProvComment()`; for a bare block, use the
  block's own.  (Block therefore also carries a `Provenance` field.)
- Braceless bodies (`if (cond)\n  stmt;`), single-line `if`/`else`, labels
  (`@L;`), `jump`, `return`, `state`, `do`/`while`, and the
  `FunctionDecl`/`EventDecl` headers each have their own line-terminating
  newline site that must append the relevant node's `ProvComment()`.

Multi-line string literals need no special handling: the newlines inside a
string are part of the `StringConstant`'s rendered text, not the structural
`Newline`, so a comment (only appended at structural newlines) naturally skips
them and tags the line where the construct ends.

### Generator changes

Two concrete changes are required (both verified by a throwaway add-field +
regenerate + build):

1. **Add `"Provenance"` to the `specials` map** in `generators/generate/generate.go`
   (alongside `Source`, `yy`, `parent`, ...).  The generic slice path in
   `genClone` emits `nilClone(x).(T)` and -- for a value slice -- `if x == nil`;
   neither compiles, because `Provenance` is not a `Node` (`nilClone` takes a
   `Node`) and a struct value cannot be compared to `nil`.  This is *why* a bare
   field breaks the generator (the concern that prompted the `[]*Provenance`
   question -- but a pointer slice fails the same `nilClone`/Node check, so the
   fix is `specials`, not pointers).  With it in `specials`, `Clone` emits
   `Provenance: n.Provenance,` (a shallow header copy, correct for a value
   slice), `Compare` skips it (structural comparison must ignore provenance, or
   the OUTPUT re-parse+`Compare` step fails), and `Walk`/`Replace`/`Tree`/
   `Source` skip it anyway because its element type does not implement `Node`.

2. **Define the `Provenance` type in its own file, not `types.go`.** The
   type-list and `fake` generators read `types.go` (via stdin) and would
   register `Provenance` as an AST node, emitting `YY()`/`Parent()`/`Clone()`/...
   methods that reference the nonexistent `yy`/`parent` fields (observed:
   `*Provenance has no field or method yy`).  Defining it elsewhere keeps it out
   of `AllTypes`/fakes while the *field* (declared in `types.go`) is still
   handled via `specials`.

Additionally, for every type that has a `Provenance` field, the generator emits
the `ProvComment()` wrapper described above (`return n.yy.lex.provComment(
n.Provenance)`), so the hand-written `String()` methods stay simple.

## Phases

Each phase builds, keeps the full suite green, and is independently reviewable.

### Phase 1 -- Infrastructure (no behavior change)
- Define the `Provenance` type in **its own file** (e.g. `script/provenance.go`),
  not `types.go` (see Generator changes, reason 2).
- Add the `Provenance []Provenance` field (value slice) to the line-emitting
  node types in `types.go`.
- Add `basePath` to `yyLex`; set it at construction.
- Register `provenance` as a known pragma.  Add the `provMarker` constant and
  the lexer method `provComment([]Provenance) string` (reads
  `pragmas["provenance"]`; returns "" when off or the slice is empty).  Have the
  generator emit a per-type `ProvComment()` wrapper for each type with a
  `Provenance` field.
- Add `"Provenance"` to the generator's `specials` map (see Generator changes,
  reason 1); run `cd script && make`.
- Done: builds; `go test ./...` unchanged; toggling the pragma does nothing yet.

### Phase 2 -- Initialization pass (post-parse, pre-optimize)
- New `script/provenance.go` with `InitProvenance(s *Script)`: walk the tree,
  stamp a one-entry slice on each line-emitting node (File relative to
  `basePath`, Line from `yy`, Function from nearest enclosing decl, Name for var
  decls).
- Call it after `Parse`, before `Optimize`, so unoptimized output is annotated.
- Decide the Function value for top-level/global decls (proposal: `""`).
- Done: every eligible node has a populated slice after parse (unit-tested).

### Phase 3 -- Printing
- Append `n.ProvComment()` (generated in Phase 1) at every line-terminating
  newline site in the line-emitting `String()` methods -- unconditionally; the
  emitter returns "" when off.  `Block` calls its parent's `ProvComment()` for
  brace lines.
- Tests (with `#pragma provenance` + `#pragma no-optimize`): exact-output checks
  for a nested if/else/brace block mirroring the example above; a multi-line
  string case; a variable decl.  Add as `test_cases/` OUTPUT tests.
- Done: unoptimized output is correctly annotated; suite green.

### Phase 4 -- Preservation through the optimizer
- Confirm `Clone` carries provenance (inlined lines show the callee).
- merge-vars: append each merged origin to the slot decl (defensive copy).
- Synthesizers: arg-temp decl <- call-site argument; return-temp decl <- call
  site; each `__v = expr;` <- the `return expr;` it replaced (already via
  Clone); inserted label/jump <- the statement that forced it; switch/break/
  continue lowering <- source.  Copying the source node's `yy` (the usual
  pattern) brings both its provenance baseline and its `yy.lex`, so the
  synthesized node's `ProvComment()` resolves.
- Tests (with `#pragma provenance`, optimizer on): inline a function and check
  the inlined lines name the callee; merge two locals and check the slot decl
  lists both; reproduce the `a user script` `showMenu` temp shape.
- Done: optimized-output annotations point to true origins.

### Phase 5 -- Integration, docs, polish
- Run on `a user script` with `#pragma provenance`; eyeball end-to-end.
- README: document the pragma.  Cross-reference from
  `Documentation/LSLPyOptimizer-Comparison.md` if appropriate.
- Mark the Tasks.md item DONE.

## Risks / open questions
- **Preprocessor line accuracy.**  `yy.line` must reflect the original source
  line, not a post-`#define`/`%{}`-expansion position.  Verify on a user script (which
  uses `#define`, `%"..."` interpolation, `$range`); if expansion shifts lines,
  the init pass may need the pre-expansion token location.
- **`Compare` must ignore provenance** (see generator note) or OUTPUT re-parse
  tests break.  Treat as a correctness gate in Phase 1.
- **One-line `if (cond) stmt;` without braces.**  The single physical line is
  terminated by the inner statement's newline, so it carries the statement's
  provenance rather than the `if`'s.  Acceptable (usually same origin); note it.
- **Lexer field naming.**  Use `basePath`, not `path`, to avoid shadowing the
  embedded `input.path`.
- **Aliasing.**  `Clone` shallow-copies the slice header; merge-vars and other
  appenders must copy-on-append so they never mutate a shared backing array.
- **Nil lexer.**  `ProvComment()` resolves through `yy.lex`; a node built from a
  bare `yySymType{}` would have a nil lexer.  The emitter guards `lex == nil`
  (returns ""), and synthesizers copy `yy` from their source node, so this only
  affects nodes that have no provenance to print anyway.
