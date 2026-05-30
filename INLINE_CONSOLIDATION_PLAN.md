# Inline Consolidation Plan

Status: DONE (implemented 2026-05-30).  $inline is now a forced directive
implemented by autoInlineOne (driven by inlineForced from Translate),
$no_inline was added, and the old optimize-inline.go Inline() pass was deleted.
Notable deviations from the plan below: a latent Sweep/elide bug (NoStatement
placeholders created without a yy) had to be fixed; candidate collection was
switched to DepthFirst (innermost-first) and the autoInlineOne Binop "safety
net" temp was removed so $inline output stays clean; the void-path end-label is
now registered in scope like the value path.  Kept as a design/rationale record.
Author context: written 2026-05-30; self-contained.

## Goal

1. Make `$inline` a *forced* ("always inline regardless of cost") directive
   that is implemented by the **same** machinery as `auto-inline`
   (`autoInlineOne` in `script/optimize-autoinline.go`).
2. **Delete** the separate, duplicate, buggy inliner in
   `script/optimize-inline.go` (`func (s *Script) Inline()`).
3. Add a new `$no_inline` directive that marks a function so that
   `auto-inline` will **never** inline it.

The end state: one inlining implementation (`autoInlineOne`), driven by one
policy function (`shouldInline`), with three per-function dispositions:
**forced** (`$inline`), **cost-decided** (`auto-inline` pragma), and
**never** (`$no_inline`).

## Why (motivation)

`$inline` (in `optimize-inline.go`) and `auto-inline` (in
`optimize-autoinline.go`) are two independent inliners. `auto-inline` is the
newer, correct one: it creates temps for side-effecting / written / binop
arguments, fixes argument evaluation order, renames cloned labels
(`autoRelabel`), and eliminates dead labels. The old `Inline()` has known
correctness bugs, e.g. substituting a literal into a *written* parameter
produces invalid LSL like `2 = 1`, because it does not create a temp the way
`autoInlineOne` does. Folding `$inline` into the good path removes the buggy
duplicate and gives `$inline` all of `auto-inline`'s correctness fixes for
free.

## Current architecture (verified facts, with locations)

- **Grammar** (`script/grammar.y`):
  - Token `INLINE` declared at line ~166; rule `INLINE global_function` at
    line ~448 sets `$2.Inlined = true`. (`$inline` is a *prefix* on a function
    definition.)
  - Annotation precedents for the *other* style (resolve a name to a flag):
    `NOSIDEEFFECT '(' identifier ')' ';'` (line ~478) ->
    `NoSideEffectDecl`; `REFERENCE '(' identifier ')' ';'` (line ~488 global,
    and ~1166 statement) sets `src.Referenced = true`.
- **Lexer** (`script/lex.go`): `$inline` is in `enhancedIdentifiers`
  (line ~28) and mapped to token `INLINE` in `identifiers` (line ~59).
  Camel-case convention for multiword `$` keywords: `$noSideEffect`,
  `$hasSideEffect`.
- **AST** (`script/types.go`):
  - `Function` struct (line ~793) has `Inlined bool` (line ~802).
  - `Function.String()` (line ~814) returns `""` when `f.Inlined` is true --
    i.e. an `$inline` function emits **nothing** to output. THIS IS A TRAP:
    if a `$inline` function is *not* actually inlined, its definition vanishes
    but its calls remain -> output references an undefined function.
- **Pipeline**:
  - `yyLex.optimize()` (`script/lex.go` ~422): always calls
    `script.Translate()`; calls `script.Optimize()` only when the
    `no-optimize` pragma is absent (line ~427).
  - `Translate()` (`script/optimize.go` ~30): returns early when the
    `standard` pragma is set (so `--std`/`--pp` never inline -- fine, standard
    LSL has no `$inline`). Otherwise runs lowering and ends with
    `s.FixBreaks(); s.FixContinues(); s.Inline()` (line ~72-74). So **`$inline`
    currently runs unconditionally, including under `--noopt`.**
  - `Optimize()` (`script/optimize.go` ~79): first fixpoint loop calls
    `s.AutoInline()` only when the `auto-inline` pragma is set (line ~131-133).
- **`Inline()`** (`script/optimize-inline.go` ~162-456): the duplicate inliner.
  Called only from `optimize.go:74`. Uses its own clone+substitute logic.
- **`AutoInline()` / `autoInlineOne()`** (`script/optimize-autoinline.go`): the
  good inliner. `AutoInline` Phase 2/3 currently **skips** `f.Inlined`
  (`if !ok || f.Inlined || f.Body == nil`) and skips recursive functions
  (`autoIsRecursive`). `shouldAutoInline(f, n)` (line ~194) decides by CIL cost.
- **Helpers that live in `optimize-inline.go` but are shared** (MUST be kept
  when `Inline()` is deleted -- they are not part of `Inline()`):
  `nextVar`, `decodeLSLString`, `encodeLSLString`, `getConstFloat`,
  `getConstString`, `mkFloat`, `mkFloat32`, `mkInt`, `mkString`,
  `mkQuaternion`. (`mkVector`, `FindElides`, `Revive` already appear unused --
  confirm and drop if dead, but that is independent cleanup.)
- **`checkTypesInline`** (`script/optimize-check.go` ~449): used **only** by
  `Inline()`. After deletion it is dead -> remove it (or fold its
  float->integer-allowance into the type check `autoInlineOne` relies on, if
  any; verify whether `autoInlineOne` needs the looser check for `$inline`'s
  implicit conversions).

## Key design decisions (resolve before/while implementing)

- **D1 -- where forced `$inline` runs (the `--noopt` + `String()==""` trap).**
  `$inline` must keep working under `--noopt`, and a non-inlined `$inline`
  function produces broken output (see TRAP above). RECOMMENDATION: keep a
  forced-inline sweep at the **end of `Translate()`** (replacing the current
  `s.Inline()` call), reusing `autoInlineOne`. Cost-based inlining stays in the
  `Optimize()` loop. Both share `autoInlineOne`; the *duplicate logic*, not the
  call site, is what gets deleted.
- **D2 -- recursion.** `auto-inline` skips recursive functions
  (`autoIsRecursive`). A *forced* `$inline` recursive function cannot be
  inlined. RECOMMENDATION: emit a clear compile error
  (`"$inline function %s is recursive and cannot be inlined"`), do not silently
  keep it (its definition is dropped by `String()`).
- **D3 -- forced inline must succeed or error.** `autoInlineOne` returns
  `false` for contexts it cannot handle (e.g. a void function used as an
  expression, or an unhandled parent in `autoSubstituteExpr`). For a *forced*
  function a `false` return must become a compile error, because the definition
  will not be emitted. (For cost-based, a `false` return is fine -- the call is
  simply left as a call.)
- **D4 -- `$no_inline` syntax + spelling.** Use the **prefix** style to
  parallel `$inline`: `$no_inline foo() { ... }`. Spelling: the user asked for
  `$no_inline`; note the existing multiword `$` keywords are camelCase
  (`$noSideEffect`). DECISION NEEDED: ship `$no_inline`, or `$noInline`, or
  accept both as aliases. Default to `$no_inline` per the request unless we
  decide to standardize on camelCase.
- **D5 -- temp/heuristic differences change output.** `autoInlineOne`'s
  "legacy safety net" makes a temp for **any** `*Binop` argument
  (`optimize-autoinline.go` ~457 `case isBinop:`). The old `Inline()` often
  substituted a binop argument directly (e.g. `foo("a"+s)` -> `llOwnerSay("a"+s)`
  with no temp). So migrating `$inline` to `autoInlineOne` will change the
  output of several existing tests (extra temp vars) and may grow output
  slightly. The temps are *safe*; the differences are cosmetic. OPTIONS:
  (a) accept and regenerate test expectations; (b) additionally tighten the
  Binop safety net so a *pure*, *single-use* binop argument is substituted
  without a temp (matches old quality, smaller output). Recommend (a) first,
  consider (b) as a follow-up so this change stays reviewable.
- **D6 -- `$inline` + `$no_inline` on the same function** is contradictory ->
  compile error.

## Implementation steps (each independently verifiable)

### Step 0 -- Branch
Create a feature branch off `main` (e.g. `inline-consolidation`). Do not work
on `main`.

### Step 1 -- Add the `$no_inline` directive (grammar + lexer + AST)
1. `script/types.go`: add `NoInline bool` to `Function` (next to `Inlined`).
2. `script/lex.go`: add `"$no_inline"` to `enhancedIdentifiers` and map
   `"$no_inline": NOINLINE` in `identifiers`.
3. `script/grammar.y`:
   - declare `%token NOINLINE` near the `INLINE` token (~166);
   - add a rule mirroring the `INLINE` rule (~448):
     `| NOINLINE global_function { setScope(...); $2.NoInline = true; $$ = $2 }`.
4. Regenerate: `cd script && make` (rebuilds `grammar.go`, `types_generated.go`,
   `types_all.go`). NEVER hand-edit generated files.
5. `script/display.go` / `Function.String()`: a `$no_inline` function emits
   **normally** (unlike `$inline`); confirm `String()` only special-cases
   `Inlined`, not `NoInline`. No change expected, just verify.
6. Add error for D6 (both flags set) -- put it in a checks pass
   (`BasicChecks` or `CheckUndefined`) or right where flags are consumed.

VERIFY: `cd script && make` succeeds; a script with `$no_inline foo(){...}`
parses and re-emits the function unchanged with `--noopt`.

### Step 2 -- Generalize the inlining *policy*
In `script/optimize-autoinline.go`, replace/extend `shouldAutoInline` with a
policy that encodes all three dispositions. Suggested shape:

```
// shouldInline reports whether a call to f (with n total call sites) should be
// inlined.  forced ($inline) always inlines; $no_inline never inlines;
// otherwise inline only when the auto-inline pragma is set AND the CIL
// break-even formula says it saves memory.
func (s *Script) shouldInline(f *Function, n int) bool {
    if f.NoInline { return false }
    if f.Inlined  { return true }            // forced
    if !s.lexer.pragmas["auto-inline"] { return false }
    ... existing CIL break-even logic ...
}
```

Keep the existing CIL math intact for the cost-decided branch.

### Step 3 -- Generalize the `AutoInline` driver
In `AutoInline()` (Phase 2/3):
- Stop skipping `f.Inlined`; route every disposition through `shouldInline`.
- Still skip `f.Body == nil`.
- Recursion: for a *forced* recursive function, raise the D2 error; for a
  cost-decided one, keep skipping (current behavior).
- The `show-inlines` accounting can keep working for forced inlines, or skip
  the cost numbers for them (cosmetic).

### Step 4 -- Drive forced inlining from `Translate()` (D1)
- Add `func (s *Script) inlineForced()` (or a parameter on the driver) that
  inlines *only* functions with `f.Inlined`, looping to a fixpoint (inlining a
  forced function can pull calls to other forced functions into the caller).
  Build it on `autoInlineOne` (same candidate-collection pattern as
  `AutoInline`, filtered to `f.Inlined`).
- In `script/optimize.go` `Translate()`, replace `s.Inline()` (line ~74) with
  `s.inlineForced()`. Keep it AFTER `FixBreaks`/`FixContinues` so loop
  break/continue labels are already lowered and `autoRelabel` covers them.
- Leave the cost-based `s.AutoInline()` call in the `Optimize()` loop as-is; it
  will now also pick up any stray forced calls (idempotent) because
  `shouldInline` returns true for them.

### Step 5 -- Guarantee forced success or error (D2/D3)
In `autoInlineOne`, when the function being inlined is forced (`f.Inlined`) and
the routine would `return false` (unhandled void-as-expression, unhandled
`autoSubstituteExpr` parent, etc.), raise a compile error instead of silently
declining, since the definition will be dropped from output. Cost-decided calls
keep returning `false` quietly.

### Step 6 -- Delete the old inliner
- Remove `func (s *Script) Inline()` from `script/optimize-inline.go`
  (~162-456). Keep all shared helpers listed above.
- Remove `checkTypesInline` from `script/optimize-check.go` if now unused
  (confirm with `grep`). If `autoInlineOne` needs the looser float->integer
  argument acceptance that `$inline` allowed, port that into the type check it
  uses, otherwise `$inline`'s implicit numeric widening may now error.
- `go build` and `go vet` to catch newly-dead code.

### Step 7 -- Tests
- The 7 existing `$inline` test cases will likely change output (D5):
  `test_cases/{test-inline, test-init, test-misc-pass, test-return,
  test-result-empty-inline-keeps-se, test-result-inline-bailed-keeps-func,
  test-result-inline-sideeffect}`.
  For each: run it, inspect the new optimized output, confirm it is *correct*
  (not just different), then update `OUTPUT:`/`RESULT:`. Pay special attention
  to `test-result-inline-bailed-keeps-func` (its whole point is that a
  side-effect arg made the old inliner *bail* and keep the function -- under
  the new path `autoInlineOne` makes a temp instead of bailing, so the expected
  behavior CHANGES; re-derive what is correct).
- Add new `$no_inline` tests: (a) a function that the cost model *would* inline
  is kept when marked `$no_inline`; (b) `$no_inline` + `$inline` on one
  function errors; (c) `$inline` recursive errors (D2).
- Add a test proving the old `$inline` literal-into-written-param bug
  (`integer addOne(integer x){x=x+1;return x;}` used inline) now produces a temp
  instead of `2 = 1`.
- Keep `RESULT` tests (behavioral) paired with `OUTPUT` where label/temp
  determinism matters (the simulator tolerates many invalid constructs).

### Step 8 -- Documentation
- `README.md`: update the `$inline` description -- it is still fully supported,
  now implemented by the unified inliner (forced, ignores the cost formula),
  and emits nothing to output. Document `$no_inline`. Cross-link the
  `auto-inline` section.
- `Documentation/LSLPyOptimizer-Comparison.md`: note `$inline` is forced and
  shares the `auto-inline` machinery; add `$no_inline` to the extensions table
  (closest LSL-PyOptimizer analogue: none / inverse of `Inline`).
- `Documentation/OptimizerSafety.md`: the "Cloning a body duplicates its
  labels" note already covers the shared path; add a line that `$inline` now
  routes through `autoInlineOne` (so its temp/label handling is the same).
- Update `Documentation/BNF.md` if it enumerates `$inline` (add `$no_inline`).

### Step 9 -- Full verification
- `cd script && make` (generated files current).
- `gofmt -w` on changed `.go` files; `gofmt -l script/` clean.
- `go build -buildvcs=false -o lslparse .`
- `go vet ./script/` (ignore the pre-existing unreachable-code warnings in
  `lex.go`/`grammar_test.go`).
- `cd script && go test` (all green).
- Regression spot-checks: `./lslparse test/loop.lsl` (no dup/orphan labels,
  all jumps resolve), and at least one real script that uses `$inline`.
- Confirm `--noopt` still inlines `$inline` functions (forced sweep runs in
  `Translate`), and that `$no_inline` is a no-op under `--noopt`.

## Out of scope (do NOT do as part of this)
- D5 option (b) (smarter binop-temp avoidance) -- separate follow-up.
- Removing already-dead helpers (`mkVector`/`FindElides`/`Revive`) -- separate
  cleanup unless they block the build.
- Promoting `auto-inline` out of "experimental" -- separate decision.

## Rollback / risk
The riskiest change is Step 6 (deleting `Inline()`); do Steps 1-5 and get tests
green on the *new* path before deleting the old one, so you can diff behavior.
The `--noopt` + `String()==""` trap (D1) and the `bailed-keeps-func` semantics
change (Step 7) are the two places most likely to surprise.
