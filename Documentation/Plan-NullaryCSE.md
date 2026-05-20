# Implementation Plan: CSE for Nullary Pure Built-in Calls

**Audience:** Claude Sonnet (or any contributor) implementing this optimization.
**Prerequisite reading:** `Documentation/OptimizerSafety.md`.

## Overview

Add a new optimizer pass that, within a single basic block of a function or event handler, replaces repeated calls to **nullary pure built-in functions** with a single call cached in a local variable.

A call qualifies as "nullary pure built-in" when:
- It is a `Call` node with zero `Parameters`.
- Its `Source.SideEffect == NoSideEffect` (either built-in pureness from the definitions file, or user-marked via `$noSideEffect`).
- The return type is a primitive (`INTEGER`, `FLOAT`, `STRING`, `LLKEY`, `VECTOR`, `QUATERNION`, `LIST`).

A "basic block" for this pass is a `*Block` (`script/types.go`) whose statements run sequentially without any branch (`*If`, `*While`, `*For`, `*Do`, `*Switch`, `*SwitchState`, `*Jump`, `*Label`, `*Return`, `*Break`) interrupting the cached-call's validity.

## Why this is worth doing

Byte costs (measured empirically on Mono):

| Operation | Bytes |
|-----------|-------|
| Built-in call (e.g. `llGetOwner()`) | ~32 |
| Local declaration `key x;` | 48 |
| Local read (used in expression) | 8 |

Replacing N occurrences of a nullary pure call with N reads of one cached local:
- Without CSE: `N * 32 = 32N`
- With CSE: `48 (decl) + 32 (init call) + 8 (init store) + N * 8 = 88 + 8N`
- Break-even: `32N = 88 + 8N → 24N = 88 → N = 4` (round up)

So the pass should only fire when the same call appears **4 or more times** in a basic block.

In the user's reference script (`/tmp/s.lsl`), `startup()` calls `llGetOwner()` five times in one basic block — savings ~32 bytes from that single function alone.

## Scope and non-goals

In scope:
- Calls with zero parameters where `Source.SideEffect == NoSideEffect`.
- Coalescing within a single `*Block` whose statements do not include branches.

Out of scope for this pass (deliberately, to avoid the bug classes from the audit):
- Calls with parameters. Parameter-bearing CSE requires proving that no parameter expression has side effects and that no aliasing write occurs — a much deeper analysis. Defer to a future pass.
- Coalescing across basic blocks. If a call appears in both branches of an `if`, that's fine but should not be the first version. Defer.
- Repeated `Typecast` expressions like `string(n)`. Typecasts are cheap (probably 2-4 bytes vs 8 for a local access); they need separate cost analysis.
- User-defined function calls. User functions have higher overhead but also more risk; only consider these when `$noSideEffect` is explicit, in a separate pass.

## File layout

Create `script/optimize-cse.go`. Register the pass in `script/optimize.go` inside the main `Optimize()` loop, after `CheckSideEfects()` (which sets `Source.SideEffect` accurately).

The pass name: `CSENullaryBuiltins`.

## Algorithm

```
for each Function/Event in script:
    walk Body in pre-order; for each *Block:
        coalesceCallsInBlock(block)

coalesceCallsInBlock(block):
    let groups = empty map[string][]*Call    // keyed by call.Name
    let stmts  = block.Statements

    for stmt in stmts:
        if stmt is a branch boundary (If, While, For, Do, Switch,
                                       SwitchState, Jump, Label, Return,
                                       Break, Continue):
            // basic block ends here — apply pending groups, then restart.
            for name, calls in groups where len(calls) >= 4:
                hoistCallGroup(block, name, calls, beforeStmt=stmt)
            groups = empty
            continue
        walk stmt; for each *Call c found:
            if !isNullaryPureBuiltin(c): continue
            groups[c.Name] = append(groups[c.Name], c)

    // tail: end of block
    for name, calls in groups where len(calls) >= 4:
        hoistCallGroup(block, name, calls, beforeStmt=nil /* prepend */)
```

`hoistCallGroup` creates one fresh local `__cse_<name>_NNN` (use `nextVar()` for the suffix, same naming convention as `optimize-inline.go`), declares it with the call's return type, initializes it with one fresh copy of the call, prepends the declaration before the first call's enclosing statement, and replaces every collected `*Call` node with an `*LValue` reading the new local.

### Why "before the first call's enclosing statement"

If you prepend the declaration to the start of the block, the temp init runs before any earlier statements. That can reorder side effects of those earlier statements relative to whatever logic depended on the call's return value — even though the call itself is pure, an earlier `llSomeWrite(...)` statement might change global state that the call would observe.

Anchor the declaration to the **first call site's enclosing top-level statement** inside the block (walk up the chain from the call node until you find a direct child of the block).

## Safety guards

Apply these checks in order. If any fails, skip the group.

1. **Nullary**: `len(c.Parameters) == 0`. Calls with arguments are out of scope.
2. **Pure**: `c.Source != nil && c.Source.SideEffect == NoSideEffect`. Without this, the call may have observable side effects we'd be coalescing away.
3. **Built-in only**: `c.Source.Node` must be `nil` or a built-in declaration (i.e. not a user `*Function`). User functions are out of scope.
4. **Return type is primitive**: `c.Return` must be one of `INTEGER`, `FLOAT`, `STRING`, `LLKEY`, `VECTOR`, `QUATERNION`, or `LIST`. (Note: `LIST` caches the reference, which is cheap; this is fine because the call is pure so it always returns the same list.)
5. **At least 4 occurrences in this basic block**.
6. **No write to a variable named in any call's arguments** between the chosen declaration anchor and any of the call sites. For nullary calls this guard is trivially satisfied (no arguments to alias), but write the helper to leave room for the parameter-bearing extension later.
7. **The declaration anchor is not in global scope**. Globals can't have arbitrary initializers in LSL.

## Coding style: mirror existing passes

Read these three files first to internalize the codebase's conventions:
- `script/optimize-inline.go` — example of cloning function body, allocating temp variables via `nextVar()`, adding declarations to scope (`block.yy.scope.Add(...)`), and walking to substitute LValue references.
- `script/optimize-fold.go` — example of write-chain analysis that walks a block's statements, tracks side-effect-relevant state per statement, and bails when it can't prove safety.
- `script/optimize-vars.go` — example of CheckVars-style multi-pass cleanup and `removeIdentifier` use.

Specifically, your `hoistCallGroup` should follow `optimize-inline.go` lines 221-244 for the temp-declaration prologue pattern:

```go
vd := &VariableDecl{
    yy:    /* yy of first call */,
    Type:  c.Return,
    Name:  tempName,
    Value: firstCallClone,  // a fresh Clone() of the original call
}
vd.Source = block.yy.scope.Add(&vd.yy, vd.Type, vd.Name, vd)
// prepend an AStatement wrapping vd before the chosen anchor in
// block.Statements (use a slice splice; mirror optimize-rewrite.go's
// RewriteListAppends for the splice pattern).
```

For each `*Call` node to replace, build an `*LValue` referencing the new `*Source` and call `Replace(call, lvalue)`. Mirror `optimize-fold.go` line 193's `Replace(lv, currentVal.Clone().(Expression))` pattern.

## Tests to write FIRST

Write these in `script/test_cases/`. Run each with
`go test ./script/ -run "TestBasic/<name>" -v`.

### test-result-cse-nullary-basic

Verifies that hoisting preserves the call count.

```
NAME:	cse nullary pure built-in called many times
INPUT:
	integer G = 0;
	integer pureBump() { G++; return 7; }
	$noSideEffect(pureBump);
	default {
	    state_entry() {
	        integer a = pureBump();
	        integer b = pureBump();
	        integer c = pureBump();
	        integer d = pureBump();
	        // CSE should hoist: G should bump only once
	        llOwnerSay((string)(a + b + c + d));
	        llOwnerSay((string)G);
	    }
	}
RESULT:
	28
	1
```

The user is lying about `pureBump` being side-effect-free (it bumps G), but that's exactly what the test is checking: when the optimizer trusts `$noSideEffect`, it should hoist, and the test verifies the call count.

### test-result-cse-not-pure

A side-effecting nullary built-in must NOT be coalesced.

```
NAME:	cse must not coalesce side-effecting calls
INPUT:
	integer G = 0;
	integer impureBump() { G++; return 1; }
	$hasSideEffect(impureBump);
	default {
	    state_entry() {
	        integer a = impureBump();
	        integer b = impureBump();
	        integer c = impureBump();
	        integer d = impureBump();
	        llOwnerSay((string)(a + b + c + d));
	        llOwnerSay((string)G);
	    }
	}
RESULT:
	4
	4
```

### test-result-cse-branch-boundary

Calls in different basic blocks should not coalesce across the boundary.

```
NAME:	cse respects basic block boundaries
INPUT:
	integer G = 0;
	integer pureBump() { G++; return 1; }
	$noSideEffect(pureBump);
	default {
	    state_entry() {
	        integer a = pureBump();
	        integer b = pureBump();
	        integer total = a + b;
	        if (total > 0) {
	            integer c = pureBump();
	            integer d = pureBump();
	            total += c + d;
	        }
	        llOwnerSay((string)total);
	        // Two basic blocks (outer body, then if-body) each had 2 calls -
	        // not enough to coalesce at N=4. G must reflect 4 actual calls.
	        llOwnerSay((string)G);
	    }
	}
RESULT:
	4
	4
```

### test-result-cse-threshold

3 calls is below the threshold; do NOT hoist.

```
NAME:	cse threshold: 3 calls is below break-even
INPUT:
	integer G = 0;
	integer pureBump() { G++; return 1; }
	$noSideEffect(pureBump);
	default {
	    state_entry() {
	        integer a = pureBump();
	        integer b = pureBump();
	        integer c = pureBump();
	        llOwnerSay((string)(a + b + c));
	        llOwnerSay((string)G);
	    }
	}
RESULT:
	3
	3
```

Both no-optimize and optimized must give `3\n3` — i.e. the user's lie about `pureBump` being pure must NOT have been exploited (because the pass didn't fire below threshold).

### test-output-cse-shape (OPTIONAL — only after pass works correctly)

A small OUTPUT test pinning the post-optimize shape. This is brittle if naming changes; write it only after the RESULT tests pass and the pass output is stable. Example:

```
NAME:	cse hoists 4 calls into a single temp
INPUT:
	$noSideEffect(llGetOwner);
	default {
	    state_entry() {
	        key a = llGetOwner();
	        key b = llGetOwner();
	        key c = llGetOwner();
	        key d = llGetOwner();
	        llOwnerSay((string)a + (string)b + (string)c + (string)d);
	    }
	}
OUTPUT:
	default {
	    state_entry() {
	        key __v_00001 = llGetOwner();
	        key a = __v_00001;
	        key b = __v_00001;
	        key c = __v_00001;
	        key d = __v_00001;
	        llOwnerSay((string)a + (string)b + (string)c + (string)d);
	    }
	}
```

(The exact temp name will depend on `nextVar()` state; check the actual output after the pass runs and adjust the OUTPUT block to match.)

Note: `llGetOwner` is already marked `$noSideEffect` by lsl-definitions, so the explicit `$noSideEffect(llGetOwner)` in the source is redundant — kept here for clarity.

## Pre-commit checklist

This is a subset of `OptimizerSafety.md` §9 specialized to this pass.

- [ ] All four RESULT tests pass under both `no-optimize` and optimized.
- [ ] Full `go test ./script/` still passes.
- [ ] The new pass is registered inside `Optimize()`'s main loop **after** `CheckSideEfects()` (otherwise `Source.SideEffect` is unreliable — see `OptimizerSafety.md` §2.1).
- [ ] The `Clone()` of the call expression in `hoistCallGroup` is annotated with a one-line comment explaining why it's safe: "Clone is safe because the call has zero parameters; there is no user expression to duplicate, only the call node itself."
- [ ] The pass name appears in `README.md`'s Optimization Pipeline section, briefly described in the same style as adjacent rows.
- [ ] Commit message follows the convention in `git log` — sentence-case subject, then a paragraph explaining the *why* and the *break-even calculation* with the byte-cost numbers.

## Out of scope — future passes (do NOT mix into this commit)

After this pass is merged and stable, two natural follow-ons:

1. **Parameter-bearing CSE for pure built-ins** (e.g. `llStringLength(s)` called repeatedly with the same `s` LValue). Requires proving no aliasing write between call sites; needs a careful argument-tracking pass.
2. **`Typecast` CSE** (e.g. `string(n)` appearing 4+ times). Different cost calculation: typecast bytecode is much cheaper than a call, so the break-even threshold is higher.

Both extensions should reuse `coalesceCallsInBlock`'s scaffolding but with their own validity rules. Keep the helper polymorphic on a "value-of expression is reproducible without side effects" predicate so it can be extended.

## What was deliberately cut from the optimization wishlist

These were on the original list but the byte-cost data showed they are not profitable for code size:

| Idea | Why cut |
|------|---------|
| Loop-invariant `len(s)` hoisting | `len(s)` appears once in source; hoisting adds 48+ bytes for declaration. Only saves runtime, not code size. |
| String constant hoisting | Mono already interns strings. |
| Integer constant hoisting to globals | Global access (18 bytes) is worse than inline literal for any small constant; for large constants the global-decl (24) + access (18N) only beats inline (5N) when N is large and the constant is rare. Marginal. |
| `int(x + 0.5)` → `llRound(x)` | The two rewrites differ at half-integer values (`int(0.5+0.5)=1` vs `llRound(0.5)=0` because `llRound` does banker's rounding). Not safe in general. |

If any of these becomes interesting again (e.g. for a runtime-cost mode), revisit the calculus then.
