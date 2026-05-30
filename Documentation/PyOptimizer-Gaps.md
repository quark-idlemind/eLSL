# Implementation Plan: LSL-PyOptimizer Gaps

Three optimizations that LSL-PyOptimizer performs which lslparse does not:

1. ShrinkNames  -- rename identifiers to minimal-length names
2. Signs        -- encode negative literals more compactly
3. UnusedParams -- remove unused function parameters

Each section below is self-contained and can be implemented independently.
Implement in the order listed: UnusedParams is easiest, Signs is medium,
ShrinkNames is hardest and benefits from UnusedParams being done first.

---

## Background: Key Files and Structures

All optimization code lives in `script/optimize-*.go`.
The main orchestration is in `script/optimize.go` (`Optimize()` function, ~line 75).
The final output is produced by recursive `String()` methods on AST nodes
defined in `script/types.go`.

Identifiers are stored as plain `string` fields:
- `Variable.Name`    -- local/global variables and function parameters
- `Function.Name`    -- function name
- `LValue.Name`      -- references to variables (reads and writes)
- `Call.Name`        -- function call targets
- `State.Name`       -- state names (type `AState`)

The `Source` struct (`script/scope.go`) is the central metadata record for
every declared identifier.  Fields used by these passes:
- `Source.Name`        -- canonical name string
- `Source.Read`        -- count of read references
- `Source.Write`       -- count of write references
- `Source.IsParameter` -- true when the source is a function parameter
- `Source.Uid`         -- unique ID, used as a stable key
- `Source.Refs`        -- []Ref, detailed reference locations (for patching)

The walk utilities used throughout the optimizer:
- `DepthFirst(node, func(Node) bool)` -- post-order walk
- `Replace(old, new Node)`            -- in-place substitution in parent

Pipeline insertion point for all three passes: after `Simplify()` in
`Optimize()` (currently the last statement before the final `reparent(s)`
call, around line 172).  These are single-pass, non-iterative transformations.

---

## Pass 1: UnusedParams

### What it does

Remove parameters from function declarations when no call site reads
that parameter's value.  Update every call site to drop the corresponding
argument.  The result is a smaller stack frame and smaller bytecode at
every call site.

Only applies to user-defined functions, not to event handlers (which have
fixed LSL signatures).

This feature is enabled with `#pragma unused-params` and is disabled by
default.  Enabling by default will like require many test cases to be
re-written.

### Preconditions

`CheckVars` already runs in the fixed-point loop and elides unused local
variables.  By the time `UnusedParams` runs (after `Simplify()`), the
`Source.Read` counter for each parameter is accurate.

### Implementation

Create `script/optimize-params.go`.

#### Step 1: Collect removable parameters

Walk all `Function` nodes (not event handlers; check `Function.Event == false`).
For each parameter in `Function.Parameters`:
- Skip if `param.Source == nil`.
- Skip if `param.Source.Read > 0`.
- Mark the parameter's index for removal.

Build a map:  `map[string][]int`  keyed by function name, value is the
sorted list of parameter indices to remove.

#### Step 2: Remove from declaration

For each function with removable parameters:
- Build a new `[]*Variable` slice omitting the marked indices.
- Assign back to `Function.Parameters`.

#### Step 3: Remove from call sites

Walk all `Call` nodes.  For each call whose `Call.Name` appears in the map:
- The call's `Args` slice must have arguments removed at the same indices.
- For each removed argument, first check whether it has side effects
  (call `hasSideEffect(arg)`; this helper exists in `optimize-vars.go`).
  - If the argument IS side-effect-free: simply drop it.
  - If the argument HAS side effects: keep the expression as a standalone
    `AStatement` node inserted immediately before the `Call` statement.
    Use the existing pattern from `optimize-autoinline.go` for inserting
    statements before a call: wrap in a `CompoundExpression` or insert into
    the parent `Block` before the call's statement.

    NOTE: The simpler approach for v1 is to conservatively skip removal
    of any parameter whose corresponding argument at ANY call site has a
    side effect.  Revisit later.

#### Step 4: Bookkeeping

After mutations, call `CountVars(s)` (already in `optimize-vars.go`) to
recount all `Source.Read` / `Source.Write` values.

#### Insertion in pipeline

In `Optimize()` (`script/optimize.go`), after the `Simplify(s)` call:

```go
s.UnusedParams()
```

#### Testing

- A function with an unused parameter should have it stripped.
- All callers should have the corresponding argument dropped.
- A function with no unused parameters must be unchanged.
- Parameters used in only one branch of an if still count as used.
- Event handlers must be unchanged.
- Conservative case: argument with side effect --> skip the parameter.
- Test that `CountVars` is accurate after the pass.

---

## Pass 2: Signs

### What it does

In Mono LSL bytecode, the unary-minus operator costs an extra byte in most
expression contexts.  When a negative literal appears as a direct operand
(not already the sole operand of a negation), encoding the sign inside a
type cast is cheaper:

```
Before:  -1.5          (unary minus + float literal)
After:   (float)-1.5   (cast of negative literal, no unary op)
```

LSL-PyOptimizer applies this to float literals.  For integers, unary minus
is effectively free in Mono (stored as two's complement), so limit this
pass to float values.

This only applies when the `FloatConstant` carries a negative `Val` AND is
not already wrapped in a `Prefix` node with op `-`.  Since the grammar stores
`-1.5` directly as `FloatConstant{Val: -1.5}` (per grammar.y line
`'- ' FP_CONSTANT { $$ = &FloatConstant{Val: -$2} }`), we need to detect
this and wrap it in a cast.

Actually, re-examine: the grammar produces a bare negative FloatConstant.
The `String()` method on `FloatConstant` (types.go ~line 725) is what emits
the text.  If it emits `-1.5` literally that already costs the unary minus
byte in bytecode.  The fix is: in `FloatConstant.String()`, when `Val < 0`,
emit `((float)-1.5)` instead of `-1.5`.

However, changing `String()` would affect ALL negative float literals, which
is what we want, but we should verify there are no contexts where the cast
form is invalid LSL (e.g., global initializers -- casts may not be allowed
there).

Check: in LSL, global variables may only be initialized with constant
expressions, and type casts are legal in constant expressions.  Confirmed
safe.

### Implementation

This pass requires no new file.  It is a one-line change to
`FloatConstant.String()` in `script/types.go`.

Locate `FloatConstant.String()` (around line 725-749).
Current behavior: formats `Val` as a float string with the sign embedded.

Change the formatting to:
- If `Val >= 0`: emit as before (e.g., `1.5`).
- If `Val < 0`: emit `((float)` + abs(Val) formatted + `)`.

```go
func (f *FloatConstant) String() string {
    if f.Val < 0 {
        return fmt.Sprintf("((float)%s)", formatFloat(-f.Val))
    }
    return formatFloat(f.Val)
}
```

Where `formatFloat` is whatever the existing float-formatting helper is
(look at the current implementation; it handles Inf, NaN, whole numbers,
scientific notation, etc.).  The negative path just negates `Val` before
passing it in.

NOTE: Do not change `IntConstant.String()`.  Integer sign encoding in Mono
is not helped by this transformation.

#### Testing

- `-1.5` in a local variable initializer emits `((float)1.5)`.  (Wait,
  that is wrong -- should be `((float)-1.5)`.  The abs(Val) is `1.5`,
  and the cast source is `-1.5`, so the full string is `((float)-1.5)`.
  Clarification: the format is `((float)` + formatFloat(abs(val)) but
  with a leading minus: `((float)-` + formatFloat(abs(val)) + `)`.
  Simpler: `((float)` + formatFloat(-f.Val) + `)` where `-f.Val` is
  positive, then prepend the minus sign inside: emit
  `fmt.Sprintf("((float)-%s)", formatFloat(-f.Val))`.
- Positive floats are unchanged.
- `0.0` is unchanged (not negative).
- Global initializers with negative floats compile correctly.
- A negative float inside a vector/quaternion literal (`<1.0, -2.0, 3.0>`)
  emits the wrapped form.
- Existing test outputs that contain negative float literals will need
  their expected output updated.

---

## Pass 3: ShrinkNames

### What it does

Rename every user-defined identifier to the shortest available name.
This is the largest potential memory saving for large scripts.
Identifiers shortened: global variables, local variables, function names,
state names (except `default`), and function parameters.
System-defined names (LSL builtins, keywords, event names) are never renamed.

The renamed script is semantically identical but nearly unreadable.

This pass should be **opt-in**, gated behind a pragma or command-line flag,
because it destroys debuggability.  Suggested flag: `$shrink-names` pragma
at the top of the script, or a `-shrink` CLI flag.

### Name alphabet

Short names in priority order:
1. Single lowercase letters: `a` through `z` (26 names)
2. Single uppercase letters: `A` through `Z` (26 names)
3. Two-character names: `aa`, `ab`, ..., `zZ`, `Aa`, ..., `ZZ`
4. Continue until the namespace is exhausted.

Skip any candidate name that is:
- An LSL keyword (`if`, `else`, `for`, `while`, `do`, `return`, `state`,
  `jump`, `default`, etc.)
- An LSL built-in function name (from the functions table in
  `script/functions/builtin.go`)
- An LSL type keyword (`integer`, `float`, `string`, `key`, `vector`,
  `rotation`, `list`)
- An LSL constant name (`TRUE`, `FALSE`, `PI`, `DEG_TO_RAD`, etc.)
- An LSL event name (`state_entry`, `touch_start`, etc.)
- The state name `default` (cannot be renamed; LSL requires it)

The forbidden-name set can be pre-computed once at startup from the existing
function/keyword tables already present in the lslparse codebase.

### Scoping rules

Each identifier lives in a scope.  Two identifiers in different scopes
may be assigned the same short name, provided they are never simultaneously
in scope (i.e., their live ranges do not overlap).

A conservative correct v1 implementation uses a SINGLE global namespace
for all identifiers.  This wastes some short names but is correct.
A more aggressive v2 could do live-range analysis per function scope.

For v1: assign short names globally, never reusing a name.

### Ordering heuristic

To maximize savings, rename the most frequently referenced identifiers to
the shortest names.  Sort identifiers by `Source.Read + Source.Write` in
descending order, then assign names from the alphabet.

### What NOT to rename

- `default` state.
- Event handler names (`state_entry`, `touch_start`, etc.).  These are
  fixed by the LSL runtime.
- Built-in function calls.
- Variables declared with `$reference` pragma (Source.Referenced == true).
- Identifiers not owned by user code (Source == nil).

### Implementation

Create `script/optimize-shrink.go`.

#### Step 1: Build forbidden name set

```go
func buildForbiddenNames(s *Script) map[string]bool {
    // Pull keywords from the lexer table (lex.go, keyword map)
    // Pull function names from functions.BuiltinFunctions (or equivalent)
    // Pull constant names from definitions
    // Pull event names from the event table
    // Add "default"
}
```

#### Step 2: Collect all user Sources

Walk the script tree with `DepthFirst`.  Collect every distinct `*Source`
pointer where:
- `Source.Name` is non-empty
- The name is not in the forbidden set
- The source is not an event handler (`Function.Event == false` for functions)
- `Source.Referenced == false`

Use a `map[UniqueID]*Source` to deduplicate (the same Source may be
encountered many times during the walk).

#### Step 3: Assign short names

Sort the collected sources by `Source.Read + Source.Write` descending.
Generate candidate names from the alphabet sequence; skip forbidden names.
Build a map `map[UniqueID]string` from old UID to new name.

#### Step 4: Patch the AST

Walk the tree again with `DepthFirst`.  For each node that contains a
user-defined name:
- `Variable`:      rename `Variable.Name` and `Variable.Source.Name`
- `VariableDecl`:  rename `VariableDecl.Name` and `VariableDecl.Source.Name`
- `LValue`:        rename `LValue.Name` (look up via `LValue.Source.Uid`)
- `Function`:      rename `Function.Name` and `Function.Source.Name`
- `Call`:          rename `Call.Name` (look up via `Call.Source.Uid`)
- `AState`:        rename `AState.Name` (skip if `"default"`)
- `StateChange`:   rename `StateChange.Name`

IMPORTANT: Always look up the new name via the `Source.Uid` key, not the
old string.  Multiple nodes share the same Source (all reads of a variable
point to the same Source object); renaming via Uid is the safe approach.

#### Step 5: Gate (pragma)

Add a field to `Script` or the optimizer options struct:
```go
ShrinkNames bool
```

In `Optimize()`, after `Simplify(s)`:
```go
if s.Options.ShrinkNames {
    s.ShrinkNames()
}
```

Use the `#pragma shrink-names` to set set this field.  It is parsed
in `optimize-expand.go` (alongside other pragmas like `$noSideEffect`).

#### Insertion in pipeline

In `Optimize()` (`script/optimize.go`), after `UnusedParams()` (if
implemented) and after `Simplify()`:

```go
if s.Options.ShrinkNames {
    s.ShrinkNames()
}
```

ShrinkNames must run LAST because it makes all identifiers unreadable;
no subsequent optimization pass should run after it.

#### Testing

- A function with one parameter becomes `function a(integer b)`.
- The most-read variable gets the first available short name.
- Two variables in non-overlapping scopes may get distinct short names
  (v1 conservative: they do; v2 aggressive: they could share one).
- `default` state is never renamed.
- Event handler names are never renamed.
- LSL keyword `if` is never used as an identifier.
- Built-in `llSay` is never replaced.
- `$reference`-marked variables are not renamed.
- The script compiles and runs identically after renaming (functional test).
- Test with a large script to measure size reduction.

---

## Integration Order and Shared Test Strategy

Implement in this order:

1. **UnusedParams** first -- simpler, useful on its own, and reduces the
   number of identifiers that ShrinkNames has to process.
2. **Signs** second -- trivial change, good confidence booster, verify
   no test regressions before moving on.
3. **ShrinkNames** last -- most complex, depends on having clean identifier
   metadata which UnusedParams helps ensure.

For all three, the existing test suite in `script/formatted_test.go` and
`script/types_test.go` provides regression coverage.  Add new test cases
to `formatted_test.go` (which tests formatted LSL output) using the
existing pattern of input LSL -> expected output LSL.

For ShrinkNames specifically, add a separate test file
`script/optimize-shrink_test.go` with tests that enable the flag via #pragma.
