# Plan: README Audit and Update -- DONE 2026-05-23

This plan is self-contained.  Read it top to bottom before editing
anything.  It is intended for Sonnet 4.6 to execute without further
input from the user.

---

## 0. Goal

The README has drifted.  New pragmas, optimizer passes, command-line
flags, and language features have been added without corresponding
documentation updates.  Your job is a one-shot audit: read every
authoritative source listed in section 2, cross-reference each claim in
README.md against the code, fix every drift point you find, and stop.

Conservative edits only.  Do not restructure sections, rewrite prose,
or invent new sections that don't have direct evidence in the code.
Add missing entries, correct wrong ones, remove stale ones.  Match the
existing tone and format exactly.

---

## 1. Known Drift (Start Here)

These are confirmed gaps already identified.  Fix them first; they
will warm you up on the README's formatting conventions before the
systematic audit in section 3.

### 1.1 Pragma table missing entries

`README.md` section "Pragmas" lists 20+ pragmas in a markdown table.
The whitelist in `script/lex.go` (`func (x *yyLex) pragma`, around
line 1722) contains two pragmas not in the README:

| Pragma         | What it does                                       |
|----------------|----------------------------------------------------|
| `merge-vars`    | Merge sibling-scope locals of the same type into one slot, and reuse parameter slots for body-level locals declared after the parameter's last read.  See `script/optimize-varmerge.go`. |
| `reorder-decls` | Reorder the leading run of body-level declarations by usage frequency so most-used locals land in the cheap 1-4 fast-slot window.  Respects data dependencies and side-effect order.  See `script/optimize-declreorder.go`. |

Add both rows to the pragma table in alphabetical-by-spirit order
(the existing table is roughly grouped: optimization pragmas first,
debug/show pragmas later).

### 1.2 Optimization Pipeline section missing passes

The "Optimization Pipeline" section in README.md walks through
individual optimizer passes (Constant Folding, Constant Propagation,
Write Chain Folding, Dead Code Elimination, etc.).  Three recent
passes are not described:

- **Local Variable Slot Merging** (`MergeVars`, gated on
  `#pragma merge-vars`).  Implementation in
  `script/optimize-varmerge.go`.  Sibling-scope merge (phase 1) plus
  parameter slot reuse (phase 2).
- **Dead Init Elimination** (`ElideDeadInits`, runs unconditionally).
  Implementation in `script/optimize-elidedead.go`.  Folds
  `integer x; x = pure_expr;` at body level into
  `integer x = pure_expr;` when the RHS is transportable.
- **Declaration Reordering for Fast-Slot Promotion** (`ReorderDecls`,
  gated on `#pragma reorder-decls`).  Implementation in
  `script/optimize-declreorder.go`.  Frequency-ordered placement of
  the leading run of declarations, with optional init separation when
  byte savings exceed implicit zero-init cost.

For each, add a subsection to "Optimization Pipeline" that matches
the style of the surrounding subsections (heading, one or two short
paragraphs, optional small example or table).  Keep each new
subsection short -- 6 to 15 lines.  Include the pragma name when one
exists.

### 1.3 Reserved Identifier Prefix is already documented

A "Reserved Identifier Prefix" subsection was added in the previous
commit explaining that `__ZZ` is reserved for synthetic slot names.
Do not duplicate this.  Just verify it exists and reads correctly.

---

## 2. Authoritative Sources of Truth

When in doubt about whether something in the README is correct, the
code wins.  These are the canonical sources for each topic:

| README claim type          | Source of truth                                    |
|----------------------------|----------------------------------------------------|
| Command-line flags         | `main.go` (look for the flag setup)                |
| Pragmas (the whitelist)    | `script/lex.go` `func (x *yyLex) pragma` switch    |
| Optimizer pass behavior    | `script/optimize-*.go` (one file per major pass)   |
| Optimizer pipeline order   | `script/optimize.go` `func (s *Script) Optimize()` |
| Pre-optimization transforms| `script/optimize.go` `func (s *Script) Translate()`|
| Built-in function folding  | `script/optimize-fold.go`, `script/optimize-const.go` |
| Side-effect annotations    | `script/side-effect.go`                            |
| `$reference`, `$alias`, etc.| Grep for `Referenced`, `Alias` in `script/*.go`    |
| Pre-defined constants      | `script/scope.go` `initScope`                      |
| Language extensions        | `script/grammar.go` (generated; readable for tokens) |
| Test cases for a feature   | `script/test_cases/test-<feature>`                 |

Confirm the README's claims by reading these files, not by trusting
your training data or the README itself.

---

## 3. Systematic Audit Checklist

After the known-drift fixes in section 1, walk the README top to
bottom one section at a time.  For each section, do the checks below.
Do not skip sections even if they look unchanged.

### 3.1 Table of Contents

- Every `## Heading` and `### Subheading` in the file is linked in
  the TOC.
- Every link in the TOC points to a heading that actually exists.
- Section ordering in the TOC matches the document body.

### 3.2 Command-Line Flags table

Cross-check against `main.go`:

- Every flag in the README table is parsed by `main.go`.
- Every user-facing flag in `main.go` appears in the README table
  (developer-only or debug flags may be intentionally omitted; if in
  doubt, leave them out).
- Default values mentioned in the README match the defaults in code.

### 3.3 Configuration Files section

- The `.lslrc` key list matches the keys actually honored by the rc
  loader.  Grep for `.verbose`, `.include`, `.pragma`, `.preamble`
  in the codebase to find the parser.

### 3.4 Language Extensions

For each extension (constants, enumerations, multi-decl, type
shorthands, numeric separators, extended assignment, conditional
assignment, modern typecast, character literals, forward declarations):

- The example code in the README parses.  Optional but useful: copy
  the example into `/tmp/check.lsl` and run `./lslparse /tmp/check.lsl`
  to confirm.  You may need to wrap a snippet in a `default { ... }`
  state to get a complete script.
- The described semantics match what `script/grammar.go`,
  `script/optimize-expand.go`, and the relevant `optimize-*.go`
  actually do.

### 3.5 Control Flow

Same drill: each construct (`if` without parens, `$switch`,
`$ifSwitch`, `$returnSwitch`, `$break`/`$continue`, `for` short
forms, `$range`/`$egnar`, `goto`) is implemented as described.
Look for the keyword in `script/grammar.go` and the implementation
in the appropriate `optimize-*.go`.

### 3.6 Inline Functions, Initialization Blocks, Slicing, Structures

Verify the described limitations are still the actual limitations
(check the corresponding `optimize-*.go` and test cases).  If a
limitation has been lifted in code but the README still states it,
remove the stale claim.  If a new limitation has been added (look
for `Errorf` calls in the relevant pass), add it.

### 3.7 Formatted/Raw Strings, Linkset Data

Each row in the eLSL-to-LSL translation tables: confirm the
right-hand side is what the current code actually produces.  When
in doubt, write a one-line eLSL snippet, run it through `lslparse`,
and compare.

### 3.8 Preprocessor and Metaprogramming

Verify the directive table (`#include`, `#import`, `#define`,
`#undef`, `#ifdef`, `#ifndef`, `#else`, `#endif`, `#error`,
`#repeat`, `#endrepeat`, `#pragma`, `#path`, `#line`, `#preserve`)
against the cpp/preprocessor handler in `script/lex.go`
(`func (x *yyLex) cpp` and nearby).  Add any missing directive; flag
any documented directive that no longer exists.

### 3.9 Pragmas table

After fixing 1.1, verify every remaining pragma row:

- Exists in the `script/lex.go` whitelist.
- The effect description matches what the code actually does.  For
  optimization pragmas the implementation lives in
  `script/optimize-*.go` -- read the pass and confirm.

The "`#pragma enhanced`" subsection lists 17+ identifiers.  Compare
against `enhancedIdentifiers` in `script/lex.go` (or wherever the
list is defined) and reconcile both directions (missing in README,
missing in code).

### 3.10 Compile-Time Builtins

`$len`, `$char`, `__LINE__`, `__PATH__`, `__DATE__`, `$error`,
`$getPrimNames`.  Each should still exist; grep the codebase for
each name.  Add any that have been introduced and missed.

### 3.11 Optimization Pipeline -- pass-by-pass audit

This is the largest section of the README and the most likely to
have drifted.  For each subsection (Constant Folding, Constant
Propagation, Write Chain Folding, Dead Code Elimination, Identity
Simplifications, Typecast Removal, Float-to-Integer Promotion,
Boolean Expression Optimization, List Literal Encoding, List Append
Splitting, List-Chain Variable Inlining, Known-Structure List
Function Folding, List and String Length Shortcuts, Arithmetic
Strength Reductions, Negative Integer Literals, Negative Float
Literals, Linkset Data Write Optimization, Builtin Function Constant
Folding, Redundant Self-Assignment Removal, Jump-Label Pair Elision,
Empty Statement and Block Cleanup, Side-Effect-Free AND Expansion,
CSE for Idempotent Built-ins, Constant Hoisting, Name Shrinking,
Unused Parameter Removal):

- The pass still exists in `script/optimize-*.go` (grep for the
  function name; the README's section title is usually a near-match
  for the Go func name).
- Bytecode-savings numbers cited in tables: do not edit without
  re-measuring (they came from `sl_bench/`).  If the README cites a
  saving that contradicts `sl_bench/results.md`, prefer
  `sl_bench/results.md` and update the README.
- Builtin function constant-folding table: verify by reading
  `script/optimize-fold.go`.  Functions can have been added or
  removed.

After this section, **also** insert the three new pass subsections
identified in 1.2 in pipeline order.  Their order in `Optimize()`
is: `MergeVars`, `ElideDeadInits`, `ReorderDecls` (between
`CheckVars` and `HoistConstants`).  Place the new subsections so the
narrative roughly matches pipeline order, but you do not need to
re-sort the entire section.

### 3.12 Developer Tools and Annotations

Side-effect annotations (`$noSideEffect`, `$hasSideEffect`,
`$reference`), elidable event handlers (`%eventName`), preserved
comments (`//@`), L2R marker (`$(`), predefined constants (`NULL`,
`SEPARATOR`, `SEPARATOR1`-`SEPARATOR4`), reserved identifier prefix
(`__ZZ`), function aliasing (`$alias`), custom event declarations
(`$event`):

- Each is still implemented (grep for the name).
- The example/behavior matches reality.

### 3.13 Semantic Checks, Obfuscation, Development and Credits

- Semantic Checks: list each kind of check the README claims; verify
  the corresponding `Errorf` exists somewhere in the codebase.
- Obfuscation: confirm the described behavior (rename + whitespace
  strip) matches what `--obs`/`#pragma obfuscate` actually does.
- Development and Credits: no changes unless factually wrong.

### 3.14 See Also

Confirm `Documentation/BNF.md` and
`Documentation/OptimizerSafety.md` exist at the linked paths.  If a
linked file is missing, either remove the link or note it.

---

## 4. Editorial Rules

- **ASCII only.**  No smart quotes, em-dashes, ellipses, or other
  Unicode.  Use `--` for em-dash, `'...'` or `"..."` for quotes,
  `...` for ellipsis, `>=`/`<=` for inequality.  Existing README is
  ASCII; do not introduce Unicode.
- **No emoji**, even in headings or list bullets.
- **Match existing formatting**: pipe tables with header separators,
  fenced code blocks with no language tag where the rest of the file
  uses none, headings at the existing depths.
- **Examples must be runnable LSL/eLSL.**  If you add an example,
  test it: write it to `/tmp/x.lsl`, run `./lslparse /tmp/x.lsl`,
  and confirm no errors.  Use `_new_integer(n)` style helpers when
  you need a value the optimizer cannot constant-fold (see
  `script/scope.go` `initScope` for the available helpers).
- **Keep new prose terse.**  README is a reference, not a tutorial.
  One or two sentences of description per pass; one short example
  when the syntax is non-obvious.
- **Do not rename existing sections or anchors.**  Other docs may
  link to them.
- **Do not change the Table of Contents structure** -- only add new
  entries where new sections are added.

---

## 5. What NOT to Touch

- The Introduction and "Why use lslparse?" section.
- The Development and Credits section.
- Any wording the user clearly authored (first-person voice, jokes,
  Quark's bio).  Preserve voice; fix facts only.
- The `sl_bench/` byte counts.  If a README claim contradicts
  `sl_bench/results.md`, update the README; never edit the bench
  numbers without a re-measurement.
- The plan files under `script/plans/` and
  `Documentation/README-audit-plan.md` (this file).

---

## 6. Verification

After all edits:

1. Run `go test ./...` from the repo root.  All tests must still
   pass.  (The README is not parsed by tests, so this is just a
   sanity check that no unrelated change leaked in.)
2. For every code example you added or changed, run it through
   `lslparse` and confirm no errors:
   ```
   echo '<your example>' > /tmp/check.lsl
   ./lslparse /tmp/check.lsl
   ```
   (You may need to build the binary first: `go build -o lslparse .`)
3. Re-read the diff before finishing.  Confirm:
   - Every change has a reason traceable to a source file in
     section 2.
   - No section was rewritten when a small fix would have done.
   - No new Unicode characters were introduced.
4. Commit with a message in the project's existing style (see
   `git log --oneline -10`).  Keep the subject under 70 characters;
   put detail in the body.  Suggested form:
   ```
   README: document recent passes; sync pragma table with lex.go
   ```
   plus a body listing the categories of changes (pragma rows added,
   optimizer-pipeline subsections added, stale claims removed, etc.).

---

## 7. Files Modified

| File                                   | Change                          |
|----------------------------------------|---------------------------------|
| `README.md`                            | Audit edits described above     |

This task should not require modifying any code files.  If you find
a code bug while auditing (e.g. a pragma listed in `lex.go` that
isn't actually wired into anything), report it but do not fix it;
that is a separate task.
