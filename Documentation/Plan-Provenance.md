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

A distinct marker `//#` so the comments are trivially greppable:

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

Comments are produced at print time, by the `String()` methods, gated by a
package-level toggle (e.g. `ShowProvenance bool`) set under `formatMu` next to
`Newline`/`Space` in `(*LSLParse).Parse`.

The subtlety is brace ownership.  A `if (cond) {` line is `If.String()` emitting
`if (cond) ` followed by the body `Block`, whose `String()` emits `{`+Newline.
So the *header line's* terminating newline is emitted by **Block**, not the
construct.  Likewise the closing `}` line.  Therefore:

- Introduce a helper `provTag(node) string` returning ` //# ...` (or `""` when
  the mode is off or the slice is empty), formatting each entry as
  `File:Line:Function[:Name]`, comma-joined.
- In `Block.String()`, tag the opening `{` and closing `}` lines with the
  **owning construct's** provenance.  `Block` already inspects `b.parent` (for
  else spacing); reuse that: when the parent is `If`/`While`/`For`/`Function`/
  `DoWhile`, tag braces with the parent's provenance; for a bare block, use the
  block's own.
- `AStatement` (expression statement) and `VariableDecl` tag their own
  `;`+Newline.  `VariableDecl` uses the `:Name` form and may list multiple
  entries.
- Braceless bodies (`if (cond)\n  stmt;`), single-line `if`/`else`, labels
  (`@L;`), `jump`, `return`, `state`, `do`/`while`, and the
  `FunctionDecl`/`EventDecl` headers each have their own line-terminating
  newline site that must call `provTag`.

Multi-line string literals need no special handling: the newlines inside a
string are part of the `StringConstant`'s rendered text, not the structural
`Newline`, so `provTag` (which is only inserted at structural newlines)
naturally skips them and tags the line where the construct ends.

### Generator changes

`generators/generate/generate.go` walks struct fields by reflection to emit
`Clone`, `Walk`, `Replace`, `Compare`, `Source`, `Tree`.  The new field must be
classified as a non-Node scalar (like `yy`), so that:
- `Clone` shallow-copies the slice (it must **not** try to element-`Clone`
  `Provenance`, which has no `Clone` method);
- `Walk`/`Replace`/`Tree`/`Source` ignore it (it is not a child node);
- `Compare` **ignores** it -- structural comparison must treat two trees as
  equal regardless of provenance, or the OUTPUT-test re-parse+`Compare` step
  would fail (re-parsed output has no provenance).  Extend the existing skip set
  (the `"parent": true` map in the generator).

## Phases

Each phase builds, keeps the full suite green, and is independently reviewable.

### Phase 1 -- Infrastructure (no behavior change)
- Add the `Provenance` type and the `Provenance []Provenance` field to the
  line-emitting node types in `types.go`.
- Add `basePath` to `yyLex`; set it at construction.
- Register `provenance` as a known pragma; add the `ShowProvenance` print toggle
  (set under `formatMu`, default off).
- Teach the generator to treat `Provenance`/`[]Provenance` as a non-Node scalar
  (shallow `Clone`, ignored by `Walk`/`Replace`/`Compare`/`Source`/`Tree`); run
  `cd script && make`.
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
- Implement `provTag` and insert it at every line-terminating newline site in
  the line-emitting `String()` methods, with `Block` consulting its parent for
  brace ownership.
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
  continue lowering <- source.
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
