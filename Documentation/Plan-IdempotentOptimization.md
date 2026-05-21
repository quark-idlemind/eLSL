# Implementation Plan: Using the `$idempotent` Annotation

**Audience:** anyone (human or Claude) extending the optimizer.
**Prerequisite reading:** `Documentation/OptimizerSafety.md`, `Documentation/Plan-NullaryCSE.md`.

## Overview

The new `$idempotent(name, state)` annotation declares that calling `name`
twice in a row returns the same value. Three states (defined in
`script/types.go`):

| State                | Meaning                                                        |
|----------------------|----------------------------------------------------------------|
| `IdempotentNever`    | (default) calling twice may return different values            |
| `IdempotentAlways`   | always returns the same value                                  |
| `IdempotentRezzed`   | returns the same value within a single script-rez instance     |

`$idempotent(f, ...)` sets `Source.Idempotent` on `f`'s source record (see
`scope.go`). The expansion is done in `ExpandPragmas` during `Translate()`,
so by the time any optimizer pass runs the field is already populated.

In LSL, re-rez does **not** restart the script. When an object is taken to
inventory and re-rezzed, the script's globals, current state, and execution
context are preserved; an `on_rez(integer start_param)` event fires in the
current state, but `state_entry` does **not**. `on_rez` also fires when an
object is attached. Re-rez and attach can change values like `llGetKey()`
(new asset instance, new UUID) and `llGetOwner()` (transferred or deeded
between rezzes), so a value cached in a global during `state_entry`
becomes stale and must be refreshed in `on_rez`.

This makes `IdempotentAlways` and `IdempotentRezzed` materially different:

- `IdempotentAlways`: cache once at script load. Never changes.
  The canonical example is `llGetCreator()`. Practically, this is the
  *only* built-in that fits universally.
- `IdempotentRezzed`: cache must be refreshed on every `on_rez` event in
  every state where the value is read. The standard "did the owner
  change?" pattern that scripts already use to handle transfer/deed is
  what we piggyback on; the user's existing `on_rez` is usually present
  and the init is just one statement prepended to it.

`llResetScript()` (or a user-initiated reset) does restart the script —
`default.state_entry` fires, the cached value is refreshed. That's
covered by the `state_entry` init.

#### User override: `llGetOwner` as `IdempotentAlways`

For scripts that will not be sold, given away, or deeded, `llGetOwner` is
effectively `IdempotentAlways`. The user can override the stdlib's
default `rezzed` declaration with `$idempotent(llGetOwner, always);` in
their own code, dropping the `on_rez` init overhead. The stdlib must
declare `llGetOwner` as `rezzed` (the safe default); the user opts in to
the cheaper form when their deployment guarantees no transfer.

This plan proposes two layered optimizations:

- **Layer 1 (small refactor):** make the existing CSE pass data-driven so
  any function the user marks idempotent becomes eligible for basic-block
  caching.
- **Layer 2 (new pass):** for functions called 3+ times across the entire
  script, hoist the cached value to a global initialized once in
  `default.state_entry`. This beats basic-block CSE for cross-block usage.

Layer 1 is a 10-line change. Layer 2 is a new pass.

## Why this is worth doing

The CSE pass shipped in `optimize-cse.go` has a hardcoded three-entry
whitelist (`llGetOwner`, `llGetKey`, `llGetCreator`). With `$idempotent`,
the standard library can declare its idempotent built-ins explicitly:

```
$idempotent(llGetCreator,    always);  /* never changes */
$idempotent(llGetOwner,      rezzed);  /* changes on transfer/deed, observed at on_rez */
$idempotent(llGetKey,        rezzed);  /* changes on re-rez */
$idempotent(llGetScriptName, always);  /* see "Optimizer notes" below */
```

`llGetScriptName` *can* change — `llSetScriptName` exists, and the script
name can also be changed via the viewer's edit-script dialog. Declaring
it `always` is a reasonable shortcut because the typical handling is to
reset the script when the name changes; but the optimizer must emit a
**note** alongside the hoist so the script writer knows the assumption
has been baked in. See "Optimizer notes" below.

`llGetCreator` is the only universally safe `IdempotentAlways` built-in.

`llGetAttached` is deliberately omitted: it returns the attach point, which
changes on attach (covered by `on_rez`) AND on detach (which does *not*
fire `on_rez`). Cache invalidation requires the `attach` event, which is
out of scope for this plan.

`llGetObjectName` and `llGetRegionName` are deliberately omitted: a script
calling `llSetObjectName` or an object crossing region boundaries would
invalidate the cache. Users can opt in for their specific scripts.

and user code can mark its own pure helpers:

```
$idempotent(getConfig, always);
list getConfig() { return [1, 2, 3]; }
```

The optimizer no longer needs source edits to extend coverage.

Beyond that, Layer 2 unlocks savings the per-block CSE cannot reach: a
function called once each in four different event handlers gets called
zero times after Layer 2 (the result is precomputed in `state_entry`),
which Layer 1 cannot do.

## Layer 1: data-driven CSE

### Change

Replace the whitelist in `script/optimize-cse.go`:

```go
var idempotentBuiltins = map[string]bool{
    "llGetOwner":   true,
    "llGetKey":     true,
    "llGetCreator": true,
}

func isNullaryPureBuiltin(c *Call) bool {
    if len(c.Parameters) != 0 {
        return false
    }
    if !idempotentBuiltins[c.Name] {
        return false
    }
    ...
}
```

with a check on the source field:

```go
func isNullaryPureBuiltin(c *Call) bool {
    if len(c.Parameters) != 0 {
        return false
    }
    if c.Source == nil || c.Source.Idempotent == IdempotentNever {
        return false
    }
    ...
}
```

`IdempotentAlways` and `IdempotentRezzed` are both safe here, because
the basic-block CSE caches within a single function/event body where
no `on_rez` can fire between the cached calls.

### Reliability of `Source.Idempotent`

`Source.Idempotent` is set by `ExpandPragmas`, which runs in `Translate()`
before any optimizer pass. By the time `CSENullaryBuiltins` runs (inside
the `Optimize()` main loop, after `CheckSideEfects()`), the field is
authoritative.

Mirrors `Source.Referenced` and `Source.SideEffect` in this regard
(see `OptimizerSafety.md` §2.1, §5).

### Safety

Identical to the current pass. The only change is the source of truth
for the whitelist. Risk: a user (or future stdlib edit) marks a function
`$idempotent` incorrectly. The optimizer then silently caches calls that
should have run multiple times. This is the user's responsibility, the
same way `$noSideEffect` allows a user to lie about purity.

### Tests

- **`test-output-cse-user-idempotent`:** user-declared `$idempotent`
  function with 3+ nullary calls in one block should be coalesced.
- **`test-result-cse-user-idempotent-bump`:** function marked
  `$idempotent` with a side-effect inside (the user is lying) should be
  called exactly once, proving the optimization fires. Mirrors the
  optional follow-up test described in `Plan-NullaryCSE.md`.
- **Existing `test-output-cse-llGetOwner-hoist`** continues to pass once
  the standard library adds `$idempotent(llGetOwner, rezzed);`.

### Migration

If the standard library doesn't yet have `$idempotent` declarations for
`llGetOwner`/`llGetKey`/`llGetCreator`, removing the hardcoded map regresses
the existing tests. Either:

1. Add the declarations to the standard library file (preferred). See
   `script/scope.go` `initScope` for where built-in functions are
   declared; the `$idempotent` lines belong in a sibling import.
2. Or keep the hardcoded map as a fallback: `if !idempotentBuiltins[c.Name]
   && (c.Source == nil || c.Source.Idempotent == IdempotentNever)`.

Option 1 is cleaner; option 2 lets the change land independently of the
stdlib edit. Recommend option 1.

## Optimizer notes (prerequisite for `llGetScriptName`)

Some `$idempotent(name, always)` declarations rest on a soft assumption
that the rest of the script obeys: e.g., `llGetScriptName` is `always`
*only as long as nothing calls `llSetScriptName`*. When the optimizer
acts on such an assumption it should emit a **note** — a comment
inserted into the generated code — so the script writer can see what
was assumed and react.

A note is distinct from:

- **Errors:** stop compilation. The script is wrong.
- **Warnings:** don't stop, but the user should look. Printed to stderr.
- **Notes:** informational. Appear in the output as a comment near the
  relevant code. They document the optimizer's assumptions and help
  the user diagnose mismatches between their intent and the optimizer's
  behaviour.

### Sketch of the mechanism

The existing `Comment` node (`script/types.go:456`) already renders as
a comment in output and survives the optimizer passes. The simplest
implementation reuses it:

```go
// When hoisting a function whose "always" status is conditional:
block.Statements = append([]Statement{
    &AStatement{Node: &Comment{Val: fmt.Sprintf(
        "// note: %s cached at script load; reset if you change it via %s",
        funcName, mutatorName)}},
    declStmt,
    ...
}, block.Statements...)
```

A cleaner long-term design adds a dedicated `Note` type and a `Notes`
field on `Script` that aggregates them:

```go
type Note struct {
    parent  Node
    yy      yySymType
    Message string
    About   *Source  // optional: the function/variable the note concerns
}

// Script.Notes is printed as a leading block of comments at the top of
// the output, before globals.
```

The dedicated type lets the optimizer programmatically enumerate its
notes (useful for testing: "did this hoist emit the expected note?")
and avoids commingling optimizer notes with user-written comments.

### Out-of-scope variants

- `$note "free-form text"` user-level annotation. Would let scripts
  embed their own notes that survive optimization. Separate plan.
- Severity levels (info/hint/warn-but-not-fail). For now just one
  flavour: informational.

### When this plan needs the mechanism

Only the `llGetScriptName` hoist requires it (for the stdlib's default
declarations). Other hoists do not depend on it. So:

- **Layer 1 (data-driven CSE):** does *not* need the note mechanism.
  The basic-block CSE is observationally equivalent.
- **Layer 2a (`IdempotentAlways` hoisting):** *does* need it, but only
  if `llGetScriptName` is in the default stdlib list. The first
  iteration of Layer 2a can omit `llGetScriptName` from the stdlib
  list (only `llGetCreator` is hoisted by default) and defer the note
  mechanism to a follow-up. Users who explicitly declare
  `$idempotent(llGetScriptName, always)` accept responsibility.
- **Layer 2b (`IdempotentRezzed` hoisting):** does *not* need it.
  Rezzed semantics are observationally honest: the cache is refreshed
  on `on_rez`.

## Layer 2: global hoisting

### What it does

For each function `f` where:
- `f.Source.Idempotent != IdempotentNever`, AND
- `f` is called N times across the entire script with N ≥ threshold, AND
- All call sites are nullary, AND
- The return type is primitive

declare one global variable, initialize it once in `default.state_entry`,
and replace every call with a read of the global.

### Byte costs (Mono, approximate)

| Operation                      | Bytes |
|--------------------------------|-------|
| Built-in call                  | 32    |
| Global variable declaration    | 24    |
| Global write (init)            | 7     |
| Global variable read           | 7     |
| Local variable read            | 2     |

One init site costs `32 (call) + 7 (store) = 39` bytes.

#### `IdempotentAlways`: one init site

Init only in `default.state_entry`. Value never changes thereafter.

Without hoisting: `32N`
With hoisting:   `24 + 39 + 7N = 63 + 7N`
Break-even:      `32N = 63 + 7N → N ≈ 2.52 → threshold = 3`

#### `IdempotentRezzed`: init sites in default.state_entry + every on_rez

The cache must be refreshed on every `on_rez` event in every state the
script declares (or in every state the cached value is *read* in — see
"Reducing on_rez cost" below). For a script with S relevant states:

Without hoisting: `32N`
With hoisting:   `24 + 39 (default.state_entry) + S * 39 (on_rez per state) + 7N`
             = `63 + 39S + 7N`

Break-even:
- S = 1: `25N = 102 → N ≈ 4.08 → threshold = 5`
- S = 2: `25N = 141 → N ≈ 5.64 → threshold = 6`
- S = 3: `25N = 180 → N ≈ 7.2  → threshold = 8`
- S = 4: `25N = 219 → N ≈ 8.76 → threshold = 9`

For a typical single-state script, Rezzed needs 5+ calls before the
hoist pays off. Multi-state scripts need substantially more.

#### Reducing on_rez cost

The S × 39 cost can be lowered by only inserting `on_rez` init in states
that actually *read* the global. A state that never references the
hoisted function doesn't need to refresh its cache (the stale value is
never observed). This reduces S to the number of states with at least
one reference — usually 1-2 in practice.

Even cheaper: if the state already has an `on_rez` handler that calls
the hoisted function (the common "did-owner-change?" pattern), the
init we prepend replaces what would have been a 32-byte call in the
handler with a 7-byte read at the user's check site. The marginal cost
of the init is ~14 bytes (39 for our init minus 25 saved at the user's
own call site), not 39. This brings the effective Rezzed break-even
much closer to the Always case in real scripts.

This is a worthwhile follow-up but adds complexity; the simple version
inserts everywhere unconditionally.

### Interaction with Layer 1 (basic-block CSE)

For a function with K total calls all in one block:

|  K   | No opt | BB-CSE  | Global hoist | Best     |
|------|--------|---------|--------------|----------|
|  3   |   96   |    88   |      84      | global   |
|  4   |  128   |    90   |      91      | BB-CSE   |
|  5   |  160   |    92   |      98      | BB-CSE   |
|  6   |  192   |    94   |     105      | BB-CSE   |

For a function with K calls spread across blocks (BB-CSE doesn't apply):

|  K   | No opt | Global hoist | Best   |
|------|--------|--------------|--------|
|  2   |   64   |      77      | no opt |
|  3   |   96   |      84      | global |
|  4   |  128   |      91      | global |
|  5   |  160   |      98      | global |

**Recommendation:** When global hoisting fires (K ≥ 3 *across the script*),
exclude that function from basic-block CSE. The basic-block CSE pass
then only fires for the K = 3 in-one-block edge case the global hoist
would have *also* covered with marginally worse savings (88 vs 84) —
which is acceptable because the BB-CSE pass already exists and works.

Simplest implementation order:
1. Layer 2 runs first; marks all hoisted functions.
2. Layer 1 (existing CSE) runs next; skips already-hoisted functions.

### Where to put the initializer

#### `IdempotentAlways`

`default.state_entry` always runs at script load (and on every
`llResetScript`). The value never changes, so one init there covers
everything: state changes preserve globals, re-rez doesn't change the
value, so the cache stays valid.

If `default.state_entry` doesn't exist, synthesize one (just the init).
If `default` itself doesn't exist, skip (script is invalid).

Edge case: a state change in `default.state_entry` itself:

```
default {
    state_entry() {
        state foo;
    }
}

state foo {
    state_entry() {
        llOwnerSay((string)llGetOwner());
    }
}
```

The hoisted init must run *before* `state foo;` for the global to be
valid when `foo.state_entry` reads it. Prepend the init at the very top
of `default.state_entry`, ahead of all existing statements.

#### `IdempotentRezzed`

Two init sites per state where the value is read:

1. `default.state_entry` — initial script load, `llResetScript`,
   user-initiated reset.
2. `on_rez(integer start_param)` in every state where the value is read
   — re-rez or attach updates the underlying value (e.g., new prim UUID,
   transferred owner), so the cache must refresh. `on_rez` fires on both
   re-rez and attach, so a single insertion point covers both.

If a state lacks `on_rez`, synthesize one containing only the init. If
present, prepend the init to its existing body (so the cache is fresh
before any user code in `on_rez` runs — e.g., the common
"did-owner-change?" check pattern reads `llGetOwner()` first thing).

The two events are *not* redundant. `state_entry` fires at script load
but not on re-rez. `on_rez` fires on re-rez/attach but not at script load.
Both must initialize for the cache to always be valid.

**Note on the common owner-change pattern.** Scripts commonly already do:
```
on_rez(integer start_param) {
    if (llGetOwner() != stored_owner) llResetScript();
}
```
Our prepended `__ih_llGetOwner = llGetOwner();` ends up *before* the
user's check, which is exactly what's wanted: the check reads the fresh
value, and any subsequent reads of `llGetOwner()` in the user's code
through global propagation see the same fresh value.

Edge case: a state change before any read of the global (same as the
Always case). Init must be the first statement of `default.state_entry`.

Edge case: an `on_rez` in a state that's reached only via `state foo;`
(never started in) — still needed if that state reads the global, because
re-rez can happen while in that state.

### Algorithm

```
for each function f in the script where f.Source.Idempotent != IdempotentNever:
    if return type not primitive: continue
    callSites := collect all *Call nodes c where:
        - c.Name == f.Name
        - len(c.Parameters) == 0
    threshold := 3 if f.Source.Idempotent == IdempotentAlways
                 else 5 + (number of states with reads of f - 1)
                 // simplified; see byte-cost table above
    if len(callSites) < threshold: continue

    g := new global variable __ih_<f.Name>_NNN of type matching f.Return
    decl := VariableDecl with no initializer, added to Globals

    initStmt := AStatement(Binop{Op: '=', Left: LValue(g), Right: Call(f)})

    // initial-load site
    prepend initStmt (cloned) to default.state_entry.Body.Statements
    if default.state_entry doesn't exist: synthesize it with just initStmt

    // re-rez sites (Rezzed only)
    if f.Source.Idempotent == IdempotentRezzed:
        for each state s where callSites reference f from within s:
            if s has on_rez handler:
                prepend initStmt (cloned) to s.on_rez.Body.Statements
            else:
                synthesize on_rez(integer __start_param) with just initStmt
                (the parameter must exist even if unused; LSL signature)

    for each c in callSites:
        Replace(c, LValue(g))
```

The clone of `initStmt` per site is safe because the call has zero
parameters; there is no user expression to duplicate.

### Safety

The Clone-of-user-expression bug class (see `OptimizerSafety.md` §1.1)
does not apply: nullary calls have no parameters, so the only "clone" is
re-emitting the call node itself in the init.

The pass must run **after `CheckSideEfects()`** so `c.Source` is reliable.

The pass must run **before `FoldGlobalWriteChains`** so the new global
isn't immediately folded away (it has a single write, but the value is a
non-constant call, so it should survive — verify this).

Order in `Optimize()` main loop:
```
s.CheckSideEfects()
s.CSEHoistIdempotent()      // new: Layer 2
s.CSENullaryBuiltins()      // existing: Layer 1
s.ExpandPureAndIf()
s.FoldStructInit()
s.FoldWriteChains()
s.FoldGlobalWriteChains()
s.CheckVars()
```

### Tests

- **`test-output-hoist-always-cross-event`:** `IdempotentAlways` function
  called 3 times across blocks gets one global, init only in
  `default.state_entry`.
- **`test-output-hoist-rezzed-cross-event`:** `IdempotentRezzed` function
  called 5 times in a one-state script gets init in both
  `default.state_entry` AND `default.on_rez`.
- **`test-output-hoist-rezzed-multistate`:** `IdempotentRezzed` function
  read in two states gets `on_rez` init in both states (synthesized if
  absent).
- **`test-output-hoist-rezzed-existing-on_rez`:** if `default.on_rez`
  exists, init is prepended (not appended), preserving user code's
  side-effect order.
- **`test-output-hoist-no-default-state-entry`:** script has `default`
  but no `state_entry`; pass synthesizes one.
- **`test-output-hoist-state-change-before-read`:** init must be
  prepended above a `state foo;` statement in `default.state_entry`.
- **`test-result-hoist-always-bump`:** bump-tracer pattern with an
  `IdempotentAlways` function called 5 times across two events; expect G
  to be 1 (init only), proving all 5 calls collapsed.
- **`test-result-hoist-rezzed-bump`:** same, but `IdempotentRezzed`;
  expect G = 1 if `on_rez` doesn't fire during the test (simulator
  starts with `state_entry` only).
- **`test-output-hoist-threshold-always`:** 2 calls of an
  `IdempotentAlways` function must NOT trigger hoisting.
- **`test-output-hoist-threshold-rezzed`:** 4 calls of an
  `IdempotentRezzed` function in a one-state script must NOT trigger
  hoisting (below break-even of 5).

### Out of scope

- `$idempotent` for functions with parameters. Requires a deeper analysis
  to prove the argument expressions are constant and side-effect-free.
- Cross-script-run persistence (where `IdempotentAlways` matters more
  than `IdempotentRezzed`).
- Hoisting list or vector return types. They're large; the global decl
  for a list is more expensive and the break-even shifts.
- `attach` event handling. `llGetAttached` and similar functions whose
  return value depends on attachment state change on detach, which does
  *not* fire `on_rez`. Caching them would require also inserting init in
  the `attach` event. Out of scope for this plan; such functions should
  not appear in the stdlib's `$idempotent` declarations.
  Note that `on_rez` *does* fire on attach, so `llGetOwner`/`llGetKey`
  (whose values don't depend on attachment direction) are correctly
  refreshed via the on_rez init alone.

## Pre-commit checklist

For Layer 1:

- [ ] All `test-output-cse-*` and `test-result-cse-*` tests still pass.
- [ ] Standard library declares `$idempotent` for the three built-ins
      that were in the hardcoded map.
- [ ] New `test-output-cse-user-idempotent` test passes.
- [ ] `README.md` Optimization Pipeline section mentions `$idempotent`
      as the trigger for the CSE pass.

For Layer 2:

- [ ] All Layer 1 tests still pass with Layer 2 enabled.
- [ ] New `test-output-hoist-*` and `test-result-hoist-*` tests pass.
- [ ] `go test ./script/` is green.
- [ ] Pass registered after `CheckSideEfects()`, before `CSENullaryBuiltins`.
- [ ] `README.md` adds a new section for the global-hoisting pass.

## Recommendation

Do Layer 1 first; it's a 10-line refactor with immediate user-visible
value (extensibility). Land it alone, prove it works.

Then do Layer 2 in two stages:

1. **`IdempotentAlways` only.** Simple model: one init in
   `default.state_entry`. No `on_rez` synthesis. Break-even N=3.
   Validate the global-hoisting machinery works. Initial stdlib list
   contains only `llGetCreator` — defer `llGetScriptName` until the
   note mechanism lands.
2. **`IdempotentRezzed`.** Adds `on_rez` synthesis per state. Higher
   break-even. More invasive.

The Always-only stage is much simpler to implement and review. The
Rezzed stage builds on it. Do not implement both at once.

Also do not implement Layer 2 in the same commit as Layer 1 — they
have very different risk profiles.

The note mechanism is orthogonal: it unlocks `llGetScriptName` in the
default stdlib list but is not on the critical path for any other
optimization here. Plan it separately when the first concrete need
materializes — most likely as part of Layer 2a follow-up.
