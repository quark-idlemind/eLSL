# Implementation Plan: Variable Reuse via Liveness Analysis

**Audience:** Claude Sonnet (or any contributor) implementing this optimization.
**Prerequisite reading:** `Documentation/OptimizerSafety.md`.

## Overview

When two local variables of the same type in the same function have
**non-overlapping live ranges**, they can be merged into a single
variable.  The merge eliminates one local declaration.  At ~56 bytes
per integer local declaration (code + runtime frame; bench-frame,
2026-05-22), every successful merge saves about 56 bytes.

A variable's *live range* is the set of program points between its
first write (or declaration with an initializer) and its last read.
Two variables *interfere* if their live ranges overlap at any program
point.

Two variables that do not interfere can share the same storage slot
in the compiled bytecode by simply renaming them to the same name in
the lslparse output — Mono then allocates one slot instead of two.

## Why this is worth doing

Byte costs (measured empirically on Mono):

| Operation | Bytes | Source |
|-----------|-------|--------|
| Local declaration `integer x;` (code + runtime frame) | ~56 | bench-frame |
| Local variable write (slot 1–4)                       |   8 | bench-int  |
| Local variable read (slot 1–4)                        |  14 | bench-int  |
| Local variable read (slot 5+)                         |  15 | bench-int  |

Per-merge cost-benefit:
- Saved: one declaration = ~56 bytes (code + runtime frame; integer
  measured via bench-frame, 2026-05-22; other types not yet measured
  but expected similar order of magnitude).
- Added: possibly a fresh assignment to re-initialize the slot before
  the second variable's use, if the source code relied on
  zero-initialization.  An assignment is ~8 bytes.
- Bonus: if one of the merged variables was in slot 5+ and the merged
  slot falls within slots 1–4, every access to that variable becomes
  1 byte cheaper (15 → 14 bytes).  LSL assigns slots sequentially and
  does not reuse slots across parallel sub-scopes (bench-par, 2026-05-22),
  so this bonus applies when a merge pulls the second variable back
  into the fast-slot window.
- Note: even locals in UNEXECUTED branches (else/dead code) are
  pre-allocated in the frame at call time (bench-frame, 2026-05-22).
  The variable-reuse pass eliminates the slot in all cases.
- Net: ~48 bytes per merge, minimum; potentially more if the merge
  also lowers a variable's slot number into the fast-slot range.

Real example from `/tmp/s.lsl`'s `chooseBackdrop`:

```lsl
chooseBackdrop(key id) {
    ...
    for (i = 0; i < n; i++) {
        ...
        list info = getObjectInfo(id, pos);   // (1)
        ...
    }
    ...
    for (i = 0; i < len(backdrops); i++) {
        list info = getObjectInfo(backdrops[i], pos);   // (2)
        ...
    }
    ...
}
```

The two `list info` variables (1) and (2) have disjoint live ranges:
(1) is dead after the first loop ends; (2) starts fresh in the second
loop.  Merging them eliminates one declaration (~56 bytes for integer;
list locals will differ but are expected to be at least as costly).
A script with many such patterns saves accordingly.

## Scope and non-goals

In scope:
- Local variables declared inside a function or event handler body
  (including any nested block).
- Same-type merges only.  Never merge across types.

Out of scope (defer to later passes):
- Global variables.  Globals live for the script's whole run; their
  interference is non-trivial and merging them changes externally
  observable state.
- Function parameters.  Parameters have caller-determined values and
  cannot be merged with anything.
- Cross-function merging.  Each function is analyzed independently.
- `$reference`d variables (`Source.Referenced == true`).  The user
  pinned them; honour that.
- Variables that escape through `$reference`, `$noSideEffect`,
  `$hasSideEffect`, `$preserve`, or appear in a `#preserve` directive.

## File layout

Create `script/optimize-varreuse.go`.  Register the pass in
`script/optimize.go` inside the main `Optimize()` loop, after
`CheckVars()` (which has already populated `Source.Read` and
`Source.Write` counts and run dead-store elimination — there's no
point merging variables that the elision pass is about to remove).

The pass name: `MergeLocalVariables`.

## Algorithm

This is the classic register-allocation problem applied to local
variables.  Implement greedy graph coloring keyed by type.

### Step 1: Collect candidates per function

For each `*Function` and `*Event` in the script:

```
candidates = empty list
walk body in pre-order; for each *VariableDecl decl:
    if decl is global: skip
    if decl.Source == nil: skip
    if decl.Source.Referenced: skip
    if decl is a function parameter: skip
    candidates.append(decl)
```

Function parameters are visible as `*Variable` (not `*VariableDecl`)
in the parameter list — they won't appear in the walk of the body's
`*VariableDecl` nodes.  Confirm by checking that `decl.Parent()` is
an `*AStatement` inside the body's block, not the function's
parameter list.

### Step 2: Compute live ranges

For each candidate `v`, find:

- **First use point**: the AST node of `v.Source.Node` (the
  `*VariableDecl` itself).  This is the start of the live range.  If
  the decl has an initializer with side effects, the start is the
  decl statement; otherwise the start is the decl statement too
  (declarations are reserved at the slot from then on).
- **Last use point**: walk the body in source order; remember the
  last `*LValue` (read or write) whose `Source.Uid == v.Source.Uid`.
  This is the end of the live range.

Live range = the linear range of statements between first and last
use, inclusive.

Encoding: assign each statement a sequential `position` number in
source order via a single pre-order walk before the analysis.  A
variable's live range is then `[firstStmtPos, lastStmtPos]`.

### Step 3: Refine for control flow

The "linear range" computed above is correct for straight-line code.
For control flow:

- A variable defined inside an `*If`/`*For`/`*While`/`*Do` body and
  read after that block: extend the live range through the outer
  control-flow statement.
- A variable defined before a loop and read inside: extend through
  the loop body (since each iteration may read it).
- A variable defined inside a loop and used only inside: live range
  is the loop body, but every iteration is a re-init.  Two such
  variables in *different* loops do not interfere.

Conservative simplification: treat a variable's live range as
`[firstStmt, lastStmt]` in source-order positions.  Two variables
interfere if their `[first, last]` ranges overlap.  This will
over-approximate interference (saying some pairs interfere that
actually don't), which is safe — we lose a few merge opportunities
but never produce incorrect code.

Start with the conservative implementation.  Sharpen it only if
benchmark data shows leaving real wins on the table.

### Step 4: Build the interference graph

Build per-type adjacency lists:

```
for each type T:
    typeCandidates = candidates of type T
    for each pair (u, v) in typeCandidates:
        if rangesOverlap(u, v):
            graph[u].insert(v)
            graph[v].insert(u)
```

`rangesOverlap` is `!(u.last < v.first || v.last < u.first)`.

### Step 5: Greedy coloring

For each type independently:

```
sort typeCandidates by firstStmtPos ascending
groups = empty list of lists
for v in typeCandidates:
    placed = false
    for g in groups:
        if no member of g interferes with v:
            g.append(v); placed = true; break
    if not placed:
        groups.append([v])
```

Each `group` becomes one merged variable.

### Step 6: Rewrite

For each group with > 1 member:

- Pick a representative variable (the one with the smallest
  `firstStmtPos`, i.e., declared earliest).  Keep its declaration.
- For each non-representative `v` in the group:
  - **Drop** `v`'s `*VariableDecl` from its enclosing block.  Use
    `s.elide(declNode, "merged into representative")` so the existing
    sweep cleans it up.
  - **Rewrite** every `*LValue` in the body with
    `Source.Uid == v.Source.Uid` to refer to the representative's
    `Source` instead.  Mirror the rewrite pattern in
    `optimize-fold.go:766-789` (which already does this for
    constant propagation).
  - If `v`'s declaration had an initializer that the representative's
    didn't, prepend an assignment statement at `v`'s original
    declaration site to preserve the initial value.

### Step 7: Re-init at the second user's start

LSL gives `integer = 0`, `float = 0.0`, `string = ""`, `key = ""`,
`list = []`, `vector = ZERO_VECTOR`, `rotation = ZERO_ROTATION`
implicitly to fresh-declared variables.

If the merged variable is reused after the representative's last
write, the second user may rely on the implicit zero from its
original declaration.  When merging, the representative's slot holds
whatever value the first user left behind — NOT the zero default.

To preserve semantics, when the second user (originally declared
without an explicit initializer) starts using the slot, emit an
explicit assignment to the type's zero value at the merge point
(replacing what was the second user's declaration).

Implementation: when rewriting `v`'s declaration, if
`v.Value == nil` (no explicit initializer), replace the
`VariableDecl` with an assignment `representative = <zero>` in place.

When `v.Value != nil`, just emit `representative = v.Value` in
place.

## Safety guards

Apply these checks in order; if any fails, exclude the variable from
consideration.

1. **Not global**: walk up to confirm the enclosing scope is a
   function/event body, not the global scope.
2. **Not a parameter**: parameters are `*Variable` in the function's
   parameter list, not `*VariableDecl` in the body — they won't be
   reached by the candidate walk, but assert this defensively.
3. **Not `Source.Referenced`**: `$reference`d variables are pinned by
   the user for external observation; do not merge.
4. **Not appearing in `#preserve`**: if the lslparse `preserve`
   mechanism marks a name, exclude it.
5. **Type match exact**: never merge `INTEGER` with `FLOAT` even
   though both are 4 bytes in some encoding.
6. **No use as the LHS of an assignment via aliasing**: in lslparse
   today this is not a concern (no pointer/alias mechanism), but
   confirm there's no `Source` field that's read indirectly.

## Coding style: mirror existing passes

Read these files first:

- `script/optimize-vars.go` — `CheckVars` walks `*VariableDecl`
  nodes, checks `Source.Read`/`Source.Write`, and elides via
  `s.elide(node, reason)`.  Mirror the `removeIdentifier` call when
  dropping a merged variable's declaration.
- `script/optimize-fold.go:166-200` — the read-site walk that
  replaces every `*LValue` for a given UID with a substitute.  Adapt
  the same pattern but substitute a new `*LValue` referring to the
  representative's `Source`, not a constant.
- `script/optimize-shrink.go` — handles name shrinking and the
  `forbidden` set.  Useful for understanding how identifier rewriting
  interacts with scope.

## Tests to write FIRST

Write these in `script/test_cases/`.  Run each with
`go test ./script/ -run "TestBasic/<name>" -v`.

### test-output-varreuse-disjoint-blocks

The canonical case: two variables in disjoint blocks merge.

```
NAME:	varreuse merges two list locals in disjoint blocks
INPUT:
	default {
	    state_entry() {
	        {
	            list a = [1, 2, 3];
	            llOwnerSay((string)llGetListLength(a));
	        }
	        {
	            list b = [10, 20];
	            llOwnerSay((string)llGetListLength(b));
	        }
	    }
	}
OUTPUT:
	default {
	    state_entry() {
	        {
	            list a = (list)1 + 2 + 3;
	            llOwnerSay((string)(a != []));
	        }
	        {
	            a = (list)10 + 20;
	            llOwnerSay((string)(a != []));
	        }
	    }
	}
```

(Adjust the exact post-list-rewrite shape to match what the optimizer
actually produces.  The key invariant: only one `list` declaration
survives, named after the first variable.)

### test-output-varreuse-different-types-no-merge

Different types must NOT merge even when live ranges are disjoint.

```
NAME:	varreuse must not merge across types
INPUT:
	default {
	    state_entry() {
	        {
	            integer a = 5;
	            llOwnerSay((string)a);
	        }
	        {
	            string b = "hi";
	            llOwnerSay(b);
	        }
	    }
	}
OUTPUT:
	default {
	    state_entry() {
	        {
	            integer a = 5;
	            llOwnerSay((string)a);
	        }
	        {
	            string b = "hi";
	            llOwnerSay(b);
	        }
	    }
	}
```

### test-output-varreuse-overlapping-no-merge

Overlapping live ranges must NOT merge.

```
NAME:	varreuse must not merge overlapping ranges
INPUT:
	default {
	    state_entry() {
	        integer a = 5;
	        integer b = 7;
	        llOwnerSay((string)(a + b));
	    }
	}
OUTPUT:
	default {
	    state_entry() {
	        integer a = 5;
	        integer b = 7;
	        llOwnerSay((string)(a + b));
	    }
	}
```

### test-result-varreuse-correctness

End-to-end RESULT test: merged variables produce the same observable
behaviour as un-merged.

```
NAME:	varreuse correctness: behaviour matches unmerged
INPUT:
	default {
	    state_entry() {
	        integer total = 0;
	        {
	            integer x = 10;
	            x = x * 2;
	            total += x;
	        }
	        {
	            integer y = 7;
	            y += 3;
	            total += y;
	        }
	        llOwnerSay((string)total);
	    }
	}
RESULT:
	30
```

Verifies that whether the optimizer merges `x` and `y` or not, the
final value is `20 + 10 = 30`.

### test-output-varreuse-reference-pinned

`$reference` must prevent merging.

```
NAME:	varreuse must honour $reference
INPUT:
	integer a;
	$reference(a);
	default {
	    state_entry() {
	        a = 5;
	        {
	            integer b = 7;
	            llOwnerSay((string)b);
	        }
	    }
	}
```

(This is a global vs local case for `$reference` — globals are not
candidates anyway.  Construct a more targeted local-`$reference` case
if/when lslparse supports `$reference` on locals.)

### test-output-varreuse-implicit-zero

If a second-user variable was previously default-initialized, the
merge must preserve the zero semantics via an explicit assignment.

```
NAME:	varreuse re-initializes a previously default-zero second user
INPUT:
	default {
	    state_entry() {
	        {
	            integer a;
	            a = 5;
	            llOwnerSay((string)a);
	        }
	        {
	            integer b;     // implicit zero
	            llOwnerSay((string)b);
	        }
	    }
	}
RESULT:
	5
	0
```

If the merge produced `integer a; a = 5; ...; ...; llOwnerSay((string)a);` without
re-zeroing, the second `llOwnerSay` would print `5` instead of `0`.
The RESULT test catches that regression.  The output should be either:
- Unmerged (safe, no savings), or
- Merged with explicit `a = 0;` before the second use.

Both produce `5\n0`.  The test verifies behavioural correctness, not
shape.

## Pre-commit checklist

This is a subset of `OptimizerSafety.md` §9 specialized to this pass.

- [ ] All five tests pass under both `no-optimize` and optimized.
- [ ] Full `go test ./script/` still passes.
- [ ] The new pass is registered inside `Optimize()`'s main loop
      **after** `CheckVars()` (which has populated `Source.Read` /
      `Source.Write` and elided dead stores; there's no point merging
      variables that are about to be removed entirely).
- [ ] Each merge is annotated with a one-line comment in
      `s.elide(declNode, "merged into <repr-name>")` so the
      elision log is informative.
- [ ] When a second-user variable's declaration lacked an explicit
      initializer, the rewrite inserts `representative = <zero>` at
      that point.  Comment justifying this: "preserve the implicit
      zero-init that the merged-away declaration provided."
- [ ] The pass does not run when `#pragma no-elide` is set
      (consistent with other size-reducing passes).
- [ ] `README.md`'s Optimization Pipeline section gains a new entry
      naming the pass and explaining the cost calculation.
- [ ] Commit message explains the byte-cost math (~56 bytes per
      eliminated declaration vs ~8 bytes for the re-init assignment).

## What this pass deliberately does not attempt

| Idea | Why deferred |
|------|--------------|
| Merging across functions / globals | Cross-function liveness is non-trivial; globals are externally observable |
| Re-using parameter slots | Parameters have semantic meaning and arity must match call sites |
| Splitting one user variable into multiple slots (the inverse) | This is a separate, less profitable optimization |
| Merging across types via union/coercion | Type punning is unsafe in LSL; would need correctness proofs per type pair |
| Sharper interference based on per-statement liveness with PHI nodes | Significantly more complex; the simple conservative version captures most wins |

## Interaction with other passes

The merge changes user-facing variable names and removes some
declarations.  Subsequent passes must continue to function:

- **`ShrinkNames`** (`optimize-shrink.go`) re-names everything after
  this pass anyway, so any names produced here are temporary.  No
  interaction problem.
- **`CheckVars`** runs *before* this pass and has already removed
  dead-store/never-read variables.  After this pass runs, no
  reanalysis is needed.
- **`FoldWriteChains`**, `FoldStructInit`, `FoldGlobalWriteChains`
  all operate on individual variables' write chains.  Running them
  before this pass means we never merge variables that have already
  been folded away.  Running them after this pass would let them
  fold the re-init `representative = 0` if the next use is also
  constant — a secondary benefit.

A safe ordering inside the main `Optimize()` loop:

```
s.Optimize1()
s.Rewrite()
s.CheckSideEfects()
s.ExpandPureAndIf()
s.FoldStructInit()
s.FoldWriteChains()
s.FoldGlobalWriteChains()
s.CheckVars()             // produces Source.Read/Write counts
s.MergeLocalVariables()   // NEW PASS, here
```

After the merge, the next iteration of the loop will see the merged
variable and may fold further.  No correctness concern.
