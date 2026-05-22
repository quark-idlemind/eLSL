# Implementation Plan: CSE for Nullary Pure Built-in Calls

**Audience:** Claude Sonnet (or any contributor) implementing this optimization.
**Prerequisite reading:** `Documentation/OptimizerSafety.md`.

## Overview

Add a new optimizer pass that, within a single basic block of a function or event handler, replaces repeated calls to **nullary pure built-in functions** with a single call cached in a local variable.

A call qualifies as "nullary pure built-in" when:
- It is a `Call` node with zero `Parameters`.
- Its name is on the **idempotent whitelist** (see below).  `Source.SideEffect == NoSideEffect` is **not** sufficient: `llGetScale()` is `NoSideEffect` (it doesn't modify state) but returns different values if the script or an external resize event changes scale between calls.  CSE requires the stronger property *"calling twice returns the same value"*.
- The return type is a primitive (`INTEGER`, `FLOAT`, `STRING`, `LLKEY`, `VECTOR`, `QUATERNION`, `LIST`).

### The idempotent whitelist

A function is **idempotent within a basic block** if:
- It does not modify state (i.e. `NoSideEffect`), AND
- The state it reads cannot be modified between the start and end of any basic block that contains the call.

For a single-threaded LSL script, "the state it reads cannot be modified between two adjacent calls" means: no statement between the two calls can invoke any other function (because any function could in principle change observable state).

The simplest safe whitelist is functions whose return value is invariant for the script's lifetime:

| Function       | Returns                         | Why invariant within a script run |
|----------------|---------------------------------|-----------------------------------|
| `llGetOwner`   | key of the prim's owner         | Owner only changes on transfer/deed, both of which reset the script |
| `llGetKey`     | this prim's UUID                | Prim UUID is stable from rez to delete |
| `llGetCreator` | original creator's UUID         | Never changes |

These three are the only functions safe to coalesce across arbitrary intervening statements.  Other built-ins like `llGetScale`, `llGetPos`, `llGetRot`, `llGetWallclock`, `llGetGMTclock` are `NoSideEffect` but return time- or state-dependent values — they MUST NOT be coalesced unless the implementer adds a separate, more careful "no intervening mutator call" analysis.

The whitelist lives in `optimize-cse.go` as `var idempotentBuiltins = map[string]bool{"llGetOwner": true, "llGetKey": true, "llGetCreator": true}`.  Extending the list is a separate change with its own justification per function.

### Future extension: more invasive script-lifetime caching

The three idempotent built-ins above are not just invariant within a basic block — they are invariant for the script's entire run.  A separate, more invasive optimization (out of scope for this plan) would hoist them to globals initialized once in `default.state_entry` and in `on_rez` of every state.  That would beat in-function CSE for any function called from more than one event handler.

This per-block CSE pass is a stepping stone; do it first because it's local and easy to verify.

A "basic block" for this pass is a `*Block` (`script/types.go`) whose statements run sequentially without any branch (`*If`, `*While`, `*For`, `*Do`, `*Switch`, `*SwitchState`, `*Jump`, `*Label`, `*Return`, `*Break`) interrupting the cached-call's validity.

## Why this is worth doing

Byte costs (measured empirically on Mono):

| Operation | Bytes | Source |
|-----------|------:|--------|
| `sink = llGetOwner();` (inline call, global sink) | 53 | bench-cache |
| Local declaration `key x;` (code + runtime frame) | ~56 | bench-frame (integer); key not yet measured separately |
| Local read, slot 1–4 (e.g. `sink = own;`)         | 14 | bench-cache / bench-int |
| Local read, slot 5+                                | 15 | bench-int |

Note: the `key x = llGetOwner();` init step (call + store to local) costs approximately
the same as the inline form (~53 bytes); the per-local declaration overhead (~56 bytes)
is charged on top of that.

Replacing N occurrences of a nullary pure call with N reads of one cached local:
- Without CSE: `N * 53`
- With CSE: `56 (decl/frame) + 53 (init call to local) + N * 14 (local reads)`
- Break-even: `53N = 109 + 14N → 39N = 109 → N ≈ 2.8` → **N = 3**

So the pass should only fire when the same call appears **3 or more times** in a basic
block.  (Previous estimate was 4; the corrected cost model shifts the break-even down
by one.)

In the user's reference script (`/tmp/s.lsl`), `startup()` calls `llGetOwner()` five
times in one basic block — savings ≈ `5*53 − (56 + 53 + 5*14)` = `265 − 179` = **86
bytes** from that single function alone.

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
2. **On the idempotent whitelist**: `idempotentBuiltins[c.Name] == true`.  `Source.SideEffect == NoSideEffect` is NOT sufficient (see explanation above re `llGetScale`).
3. **Return type is primitive**: `c.Return` must be one of `INTEGER`, `FLOAT`, `STRING`, `LLKEY`, `VECTOR`, `QUATERNION`, or `LIST`.
4. **At least 4 occurrences in this basic block**.
5. **The declaration anchor is not in global scope**. Globals can't have arbitrary initializers in LSL.

(The "no write to a variable named in any call's arguments" guard from earlier drafts is unneeded for nullary calls — there are no arguments to alias.  When the pass is later extended to parameter-bearing calls, that guard becomes essential.)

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

The whitelist-based design rules out using the user-function `bump()` tracer pattern directly (user functions aren't on the whitelist).  Tests fall into two categories:

- **OUTPUT tests** verify the rewrite shape: that the post-optimize source contains exactly one call where the input had four.
- **RESULT tests** verify behavioural equivalence: the cached value used in subsequent uses matches the original call's return value.

Write these in `script/test_cases/`.  Run each with
`go test ./script/ -run "TestBasic/<name>" -v`.

### test-output-cse-llGetOwner-hoist

Pins the shape: four `llGetOwner()` calls in one basic block coalesce to one.

```
NAME:	cse hoists 4 llGetOwner calls into a single temp
INPUT:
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

The exact temp name will depend on `nextVar()` state at test time; check the actual output and adjust the OUTPUT block accordingly.  Mirror the trick used in `test-result-autoinline-arg-order` where the temp name was determined empirically.

### test-result-cse-llGetOwner-equivalence

Verifies that no-optimize and optimized produce the same string.  Both should run and produce the owner key concatenated four times.

```
NAME:	cse llGetOwner behaviour matches no-optimize
INPUT:
	default {
	    state_entry() {
	        key a = llGetOwner();
	        key b = llGetOwner();
	        key c = llGetOwner();
	        key d = llGetOwner();
	        // Equal-pair comparisons: should all be 1 (true) in either mode.
	        integer ab = (a == b);
	        integer cd = (c == d);
	        integer ac = (a == c);
	        llOwnerSay((string)(ab + cd + ac));
	    }
	}
RESULT:
	3
```

### test-output-cse-not-llGetScale

`llGetScale` is `NoSideEffect` but NOT on the idempotent whitelist (scale can change).  Four calls must remain four calls in the output.

```
NAME:	cse must not coalesce llGetScale (not idempotent)
INPUT:
	default {
	    state_entry() {
	        vector a = llGetScale();
	        vector b = llGetScale();
	        vector c = llGetScale();
	        vector d = llGetScale();
	        llOwnerSay((string)(a + b + c + d));
	    }
	}
OUTPUT:
	default {
	    state_entry() {
	        vector a = llGetScale();
	        vector b = llGetScale();
	        vector c = llGetScale();
	        vector d = llGetScale();
	        llOwnerSay((string)(a + b + c + d));
	    }
	}
```

### test-output-cse-branch-boundary

Calls in different basic blocks must NOT coalesce across the boundary.  Two calls in the outer block plus two inside the `if` body is below threshold in each block — no hoist.

```
NAME:	cse respects basic block boundaries
INPUT:
	integer flag = 1;
	default {
	    state_entry() {
	        key a = llGetOwner();
	        key b = llGetOwner();
	        if (flag) {
	            key c = llGetOwner();
	            key d = llGetOwner();
	            llOwnerSay((string)(a == b) + (string)(c == d));
	        }
	    }
	}
OUTPUT:
	integer flag = 1;
	
	default {
	    state_entry() {
	        key a = llGetOwner();
	        key b = llGetOwner();
	        if (flag) {
	            key c = llGetOwner();
	            key d = llGetOwner();
	            llOwnerSay((string)(a == b) + (string)(c == d));
	        }
	    }
	}
```

### test-output-cse-threshold

3 calls is below the threshold; the pass must NOT hoist.

```
NAME:	cse threshold: 3 calls below break-even, no hoist
INPUT:
	default {
	    state_entry() {
	        key a = llGetOwner();
	        key b = llGetOwner();
	        key c = llGetOwner();
	        llOwnerSay((string)(a == b) + (string)(b == c));
	    }
	}
OUTPUT:
	default {
	    state_entry() {
	        key a = llGetOwner();
	        key b = llGetOwner();
	        key c = llGetOwner();
	        llOwnerSay((string)(a == b) + (string)(b == c));
	    }
	}
```

### Optional follow-up: opt-in `$idempotent(name)` annotation

To enable the `bump()` tracer pattern for user-function testing and to let users opt in to CSE for their own pure-and-idempotent helpers, add a `$idempotent(name)` annotation.  Grammar work mirrors `$noSideEffect` in `grammar.y` and `optimize-expand.go` `ExpandPragmas`.  Add a `Source.Idempotent bool` field.  Extend the whitelist check in the CSE pass:

```go
if !idempotentBuiltins[c.Name] && !(c.Source != nil && c.Source.Idempotent) {
    continue
}
```

With that, write a fifth test using the `bump()` tracer:

```
NAME:	cse hoists user $idempotent function (bump tracer)
INPUT:
	integer G = 0;
	integer userPure() { G++; return 7; }
	$idempotent(userPure);
	default {
	    state_entry() {
	        integer a = userPure();
	        integer b = userPure();
	        integer c = userPure();
	        integer d = userPure();
	        llOwnerSay((string)(a + b + c + d));
	        llOwnerSay((string)G);
	    }
	}
RESULT:
	28
	1
```

This is the only test that can actually count calls (because the user lies about idempotence and we observe the discrepancy).  Without `$idempotent`, the other tests above can only verify shape and value equivalence — call-count verification is impossible for built-ins.

The `$idempotent` annotation is *not* a prerequisite for the CSE pass; it can be added in a follow-up commit if desired.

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
