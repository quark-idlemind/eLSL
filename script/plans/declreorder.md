# Plan: Declaration Reordering for Fast-Slot Promotion (`ReorderDecls`)

This plan is self-contained.  Read it top to bottom before writing any code.
It is intended for Sonnet 4.6 to implement without further input.

---

## 0. Prerequisites

Read `script/plans/varmerge.md` first.  This pass is a follow-on to `MergeVars`
and is most effective when run after it.  Understanding `MergeVars` is required
to understand why this pass has easy work to do on its primary target.

---

## 1. Background

LSL/Mono allocates all local variables at function entry in sequential slot
order.  Measured access costs (from `sl_bench/results.md`):

| Storage class  | Read/write cost |
|----------------|-----------------|
| local slot 1–4 | 14 bytes        |
| local slot 5+  | 15 bytes        |
| global         | 19 bytes        |

Slot assignment is sequential across the entire function frame in declaration
order (lexical / depth-first), confirmed by bench-par (Round 15).  Sub-scope
boundaries do not reset the slot counter.  A variable in a never-executed
branch still takes a slot.

**The optimization:** a variable accessed N times that is in slot 5+ costs N
bytes more than if it were in slot 1–4.  By reordering declarations so the
most-frequently accessed variables are declared first, we promote them into the
fast-slot window.

**Interaction with `MergeVars`:** After `MergeVars` runs, all merged variables
are already hoisted to the top of the function body as bare declarations with
no initializers (e.g. `integer _sl0;`).  These can be reordered freely with
no dependency or side-effect concerns.  `ReorderDecls` is therefore easiest
and most impactful when run immediately after `MergeVars`.

---

## 2. Open Question: Do Parameters Consume Fast Slots?

The bench data does not directly measure whether function parameters occupy
slot numbers before the function's local variables.  If a function has K
parameters, those may take slots 1–K, leaving only slots K+1 through 4 in
the fast window for declared locals.

**Before implementing, run a quick bench to verify:**

Probe: a function with 2 integer parameters `p1, p2` and 3 integer locals
`a, b, c`.  Measure read cost of `c` (the 5th declared name in the frame).
If `c` costs 15 bytes, parameters DO occupy fast slots.  If it costs 14 bytes,
parameters are counted separately and locals get their own 1–4 window.

This changes the slot budget the optimizer has available per function.  The
plan below assumes parameters consume fast slots (conservative); adjust the
accounting if the bench shows otherwise.

---

## 3. Algorithm

### 3.1 Per-function slot budget

```
fast_slots_used_by_params = count of parameters in the function
fast_slots_available = max(0, 4 - fast_slots_used_by_params)
```

If `fast_slots_available == 0`, there is nothing to promote; skip the function.

### 3.2 Collect top-level declarations

Walk `fn.Body.Statements` (direct children only, not recursive).  Collect every
`*AStatement` whose `Node` is a `*VariableDecl`.  These are the only
declarations whose slot order we can control by reordering.

Variables declared in nested blocks (inside `if`, `while`, etc.) have their
slot numbers determined by their depth-first position relative to all other
declarations.  They cannot be safely moved to the function body top without
changing their scope.  Leave them where they are.

### 3.3 Separate no-init from init declarations

Split the collected top-level declarations into two groups:

- **Group A — no initializer** (`vd.Value == nil`): no dependencies, no side
  effects; can be reordered freely.  After `MergeVars`, the synthetic
  `_sl*` declarations all fall here.
- **Group B — with initializer** (`vd.Value != nil`): may have init-order
  dependencies; require dependency analysis before reordering (see 3.4).

### 3.4 Build init dependency graph for Group B

For each variable `b` in Group B, inspect `b.Value` for references to other
top-level locals.  If `b.Value` references local `a` (i.e., there is an
`*LValue` whose `Source` matches `a`'s `Source`), add a directed edge `a → b`
(a must be declared before b).

Edges can also arise from:
- Field reads: `a.x` in `b.Value`
- Nested expressions of any depth

Use a recursive walk of `b.Value` collecting all `*LValue` nodes whose
`Source` is in the top-level local set.

### 3.5 Decide whether to separate an init

When a dependency edge `a → b` would force `b` to a lower-frequency slot than
it could otherwise occupy, we have two options:

1. **Keep together:** place `b` after `a`.  `b` gets a higher slot number.
   Cost: 1 extra byte per access to `b`.

2. **Separate init:** hoist `integer b;` (no initializer) to its desired
   position, then insert `b = expr_b;` at `b`'s original declaration point
   (which becomes an `*AStatement` holding a `*Binop` assignment, replacing
   the `*VariableDecl`).
   Cost: the implicit zero-init that LSL performs on `b` before the explicit
   assignment — approximately the write cost of one zero value of `b`'s type
   (see `sl_bench/results.md` for per-type write costs).  For INTEGER that is
   roughly 18 bytes.

**Decision rule:** separate the init only when the frequency savings exceed the
separation cost.

```
savings = (accesses_to_b) * 1 byte
cost    = zero_init_write_cost(b.Type)   // ~18 for int, more for vector etc.

separate_init = (savings > cost)
```

For INTEGER: break-even at 18 accesses.  For VECTOR: zero-init write is ~53
bytes (35 bytes base write + 18 overhead), so break-even is 53 accesses.

In practice, most variables that would benefit from being in slots 1–4 have
high enough frequency that this threshold is crossed.  But the check must be
done; do not unconditionally separate.

### 3.6 Compute new declaration order

Apply a priority-queue topological sort over Group A ∪ Group B:

1. Start with all nodes that have no unsatisfied dependencies (initially all
   of Group A, and any Group B nodes with no local dependencies, or Group B
   nodes whose init will be separated).
2. At each step, take the eligible node with the highest frequency
   (`Source.Read + Source.Write`) and assign it the next slot.
3. After placing node `a`, add any node `b` where `a` was `b`'s last
   unsatisfied dependency to the eligible set.
4. If a Group B node `b` is blocking higher-frequency nodes:
   - Compute savings vs. separation cost (3.5).
   - If separation is worthwhile: break the dependency by hoisting `b`'s
     declaration and converting its init to a standalone assignment.  This
     makes `b` eligible immediately.
   - If not: leave `b` in its dependency-ordered position.

This gives a declaration list ordered by frequency subject to dependency
constraints.

### 3.7 Apply the reordering

Replace the initial segment of `fn.Body.Statements` that consists of
`*AStatement / *VariableDecl` entries with the reordered list.

Non-declaration statements (the first statement that is not a variable
declaration) and everything after it stay in their original order.

For any Group B variable whose init was separated:
- Its position in the reordered list gets `*AStatement{Node: *VariableDecl{Value: nil}}`
  (bare declaration, no initializer).
- Its original position in `fn.Body.Statements` (among non-declaration
  statements, or wherever it originally was) gets an `*AStatement{Node: *Binop{
  Op: '=', Left: *LValue{...slot...}, Right: cloned_original_init_expr}}`.

Set `s.needsReparent = true` after any structural change.

---

## 4. Pipeline Placement

This pass runs immediately after `MergeVars` and its follow-up `CheckVars`:

```go
// In Optimize(), after the second loop:
s.CheckVars()
s.MergeVars()
if s.changed {
    s.changed = false
    s.CheckVars()
}
s.ReorderDecls()    // <-- ADD HERE
s.HoistConstants()
```

`ReorderDecls` does NOT need a `CheckVars` run after it: it only moves
declarations and optionally separates initializers into assignments.  The
separated assignments are correct as-is; no dead code is introduced that
`CheckVars` would need to clean up (the separated init IS used — that is why
we separated it rather than omitting it).

---

## 5. Pragma Gate

Gate on `#pragma reorder-decls`.  Pattern identical to `MergeVars`, `ShrinkNames`, etc.

```go
if !s.lexer.pragmas["reorder-decls"] {
    return
}
```

---

## 6. New File

Create `script/optimize-declreorder.go` in the `script` package.  It contains
the `(s *Script) ReorderDecls()` function and its helpers.

Modify `script/optimize.go` to add the one call site (section 4 above).

---

## 7. Edge Cases

| Situation | Handling |
|-----------|----------|
| Function has ≥4 parameters | `fast_slots_available = 0`; skip function |
| All top-level decls have no initializer | Pure sort by frequency; no dependency graph needed |
| Circular dependency in inits (should be impossible in valid LSL) | Detect cycle during toposort; leave involved nodes in original order |
| `$reference`-pinned variable | Must not be reordered; treat as having max dependency constraints (exclude from reorder) |
| Struct-backed variable (`vd.StructName != ""`) | Exclude from reorder; these are managed by `ExpandStructs` and depend on ordering |
| Single top-level declaration | Nothing to reorder; skip |
| Init expr has side effects (`hasSideEffect(vd.Value)`) | Cannot safely separate even if savings > cost; keep together |
| `ShrinkNames` also runs | No conflict; `ShrinkNames` runs last and renames everything uniformly |
| Variable whose `Source.Read + Source.Write == 0` | Already dead; `CheckVars` should have removed it; skip if encountered |

---

## 8. Test Cases

Add `script/test_cases/test-reorder-decls`.

### 8.1 Basic reorder (no-init declarations)

Two no-init declarations; the one used more often should end up first.

```
NAME:   basic-reorder-no-init
INPUT:
    #pragma reorder-decls
    myFunc() {
        integer rare;
        integer frequent;
        frequent = 1;
        frequent = frequent + 1;
        frequent = frequent + 1;
        rare = frequent;
        llOwnerSay((string)frequent + " " + (string)rare);
    }
    default { state_entry() { myFunc(); } }
OUTPUT:
    myFunc() {
        integer frequent;
        integer rare;
        frequent = 1;
        ++frequent;
        ++frequent;
        rare = frequent;
        llOwnerSay((string)frequent + " " + (string)rare);
    }
    default { state_entry() { myFunc(); } }
```

### 8.2 Init dependency respected (no separation)

`b` depends on `a`; `b` is more frequent.  If moving `b` before `a` would
require separation and savings < cost, keep them in original order.

```
NAME:   init-dependency-kept
INPUT:
    #pragma reorder-decls
    myFunc() {
        integer a = 5;
        integer b = a + 1;
        llOwnerSay((string)b);
    }
    default { state_entry() { myFunc(); } }
OUTPUT:
    myFunc() {
        integer a = 5;
        integer b = a + 1;
        llOwnerSay((string)b);
    }
    default { state_entry() { myFunc(); } }
```

(`b` is referenced once; savings = 1 byte < 18-byte separation cost; no
separation; original order preserved.)

### 8.3 Init dependency separated (savings exceed cost)

Use a helper to make `b` referenced many more times than the separation
threshold.  The init is separated and `b` is promoted.

This test may need `integer condition();` forward declaration to prevent
constant folding from changing the reference count.

### 8.4 No pragma (pass skipped)

```
NAME:   no-pragma
INPUT:
    myFunc() {
        integer rare;
        integer frequent;
        frequent = 1;
        frequent = frequent + 1;
        rare = frequent;
        llOwnerSay((string)(frequent + rare));
    }
    default { state_entry() { myFunc(); } }
OUTPUT:
    myFunc() {
        integer rare;
        integer frequent;
        frequent = 1;
        ++frequent;
        rare = frequent;
        llOwnerSay((string)(frequent + rare));
    }
    default { state_entry() { myFunc(); } }
```

### 8.5 Combined MergeVars + ReorderDecls

With both pragmas, merged slots should be sorted by frequency so the
most-referenced merged slot gets slot 1.

```
NAME:   merge-then-reorder
INPUT:
    #pragma merge-vars
    #pragma reorder-decls
    myFunc() {
        integer result;
        if (llGetAgentCount() > 0) {
            integer a = 10;
            result = result + a + a + a;
        } else {
            integer b = 20;
            result = result + b;
        }
        llOwnerSay((string)result);
    }
    default { state_entry() { myFunc(); } }
```

After `MergeVars`, `result` stays (it is at function scope, not a sibling-
scope pair), and `a` and `b` merge into `_sl0`.  After `ReorderDecls`,
`result` (referenced ~5 times) should be compared against `_sl0` (referenced
~4 times for a, 1 for b) and the more-referenced one placed first.

---

## 9. Bench Required Before Implementation

Before writing any code, run the open-question bench from section 2 to
determine whether parameters count against the 4 fast slots.  The result
changes the slot budget formula in section 3.1.  Record the result in
`sl_bench/results.md` and `sl_bench/Raw Results.md`.

If parameters DO consume fast slots, the optimization is still valid but
requires subtracting the parameter count from 4 to get the available fast
slots for locals.

---

## 10. Files Modified

| File | Change |
|------|--------|
| `script/optimize-declreorder.go` | **Create (new file)** |
| `script/optimize.go` | Add 1 line after `MergeVars` block (section 4) |
| `script/test_cases/test-reorder-decls` | **Create (new file)** |
