# CIL Cost Model

Working notes for `script/cilcost.go` -- the per-function CIL-byte and Mono-heap
cost estimator that feeds the auto-inline break-even formula.  Validation
procedure and lessons from the 2026-05 calibration round.

## What the estimator outputs

- **CodeSize**: CIL instruction bytes in the method body.  Validated byte-exact
  against `lslcomp` (the cgo-wrapped real Linden compiler).
- **RuntimeBytes**: per-function `llGetUsedMemory()` cost.  Validated within
  the measurement margin against in-world `autobench`.

Formula:

```
RuntimeBytes = 16 + len(Name) + BodySize + N_params*6
             + (HasCalls ? 297 + sum(localMig[localtype])
                         + sum(localMig[paramtype]) : 0)
BodySize     = (12 + CodeSize + 3) & ~3
```

`localMig` per type (applies to locals AND params when HasCalls):
int 37, float 40, string 36, key 40, vector 40, rotation 40, list 36.

## Validation procedure

Whenever you change a cost rule in `cilcost.go`, validate both halves before
trusting it:

1. **CodeSize via lslcomp.**  In `~/lsl/lslcomp/`, drop a
   `probe_scratch_test.go` that calls `Compile(src, "test")` then `CILSizes`.
   Each user function `f` shows up as `gf` in the CIL output.  This is the
   authoritative byte-exact ground truth.
2. **Estimator value.**  In `script/`, parse the same source with pragma
   `no-optimize` and call `CILFunctionCost`.  Compare to the lslcomp number.
3. **RuntimeBytes via autobench** (skill `autobench`, binary `~/bin/autobench`).
   `autobench --code "f_COUNT(){...}"` returns per-copy memory with a printed
   `±M` margin.  Requires the SL environment live; never two in parallel.
4. Delete the scratch tests before committing.

`sl_bench/results.md` Round 18 records the validated RuntimeBytes numbers.

## Non-obvious traps (lessons from real bugs)

These are the things that bit the calibration round.  Future debugging will
land here too.

- **Built-ins and user functions both resolve to `*Function` via
  `Source.Node`.**  The discriminator is `Body == nil` (built-ins are
  signatures only).  `c.yy.Lookup` is NOT useful here -- it returns non-nil
  for both.  Mis-classifying built-ins as user instance methods adds a
  spurious `ldarg.0` (+1 byte) on every built-in call.
- **The "first 4 cheap, 5th +1 byte" slot boundary is locals-only.**  Linden
  emits a 2-byte `ldarg.s N` for *every* parameter, never the 1-byte
  `ldarg.0..3` short forms.  Parameter access is flat regardless of
  position.  Locals do use `ldloc.0..3` (1 byte) up to slot 3 and `ldloc.s`
  (2 bytes) from slot 4 -- `loadBySlot` / `storeBySlot` handle that.
- **Parameters incur per-type migration the same as locals** when HasCalls,
  in addition to the flat 6-byte PE Param row that applies even without
  calls.  Both contributions are real and orthogonal.
- **The trailing `ret` is appended only when control can fall off the end.**
  A literal last-statement `Return` is not the only terminator; an
  `if`/`else` where both arms terminate also prevents the trailing ret.
  Use the `stmtTerminates` recursion (handles `*If` with else, `*Block`'s
  last statement, `*AStatement` wrapping), not a flat last-statement check.
- **`exprCost` returns the value-on-stack cost.**  The statement-discard
  `pop` lives in exactly one place: `exprStmtCost` (called by
  `stmtCost`'s `AStatement` expression case, by `For` init/post, and by
  `ExprList` per element).  Store helpers (`assignStoreCost`,
  `incDecCost`) must not bake the pop in -- doing so double-counts when
  used as a statement, or under-counts when used as a sub-expression.
- **`AStatement` can wrap a nested `Statement`** (most commonly a `Block`
  used as an `if`/`while`/`for` body), not just a `VariableDecl` or
  `Expression`.  Missing the Statement-recursion case causes the
  conservative 5-byte fallback to swallow entire loop bodies.
- **String / list / vector / rotation `+` and `+=` compile to a runtime call
  (~5 bytes), not the 1-byte `add` opcode.**  The vector dot/cross products
  also take vector operands even when the result is float, so key the
  operator cost on operand type, not result type.  See `arithOpCost`.
- **Shift (`<<` / `>>`) costs 5 bytes**, not 1 -- the LSL compiler masks
  the shift count before the shift opcode.
- **`&&` op overhead = 10, `||` op overhead = 7** (short-circuit branches +
  0/1 materialisation).  They are NOT equal; calibrate separately.
- **List literal per-element overhead is 10 for value types
  (int/float/vector/rotation) and 5 for already-boxed reference types
  (string/key/list)**, on top of `exprCost(elem)`.
- **Linden does no dead-code elimination.**  Statements after a `return`
  are still emitted, `if(0) {body}` still emits the body.  Do not assume
  reachability optimisations when reasoning about emitted bytes.

## Gaps still on trust (not validated in the 2026-05 round)

- `do` / `while` individual byte costs (only the buildList while-loop case
  was measured end-to-end).
- Value-returning functions inlined via the result-variable path (multi-
  return).
- Vector / rotation literal construction (`<1,2,3>`, `<1,2,3,4>`).
- Typecasts to `list` and `key`.
- `key`-type-specific operations.

Any of these can be calibrated by the same lslcomp / autobench procedure
above.

## Tools

| Tool | Location | What it gives you |
|------|----------|-------------------|
| `lslcomp` | `~/lsl/lslcomp/` | Byte-exact CodeSize via `Compile` + `CILSizes` (monodis-verified) |
| `autobench` | `~/bin/autobench` (skill `autobench`) | In-world per-copy `llGetUsedMemory()` with `±M` |
| `sl_bench/` | `~/lsl/lslparse/sl_bench/` | Historical bench data + per-round writeups |

## Recent calibration commits (for the audit trail)

```
bc89eb0 Tighten CIL cost: builtin calls, &&/||/shift, terminator analysis
f3cffc4 sl_bench Round 18: function definition cost model
fca9b10 Add parameter migration cost to CIL RuntimeBytes estimate
c37e8f7 Fix CIL cost of concat operators, list elements, and nested bodies
05e017f Fix CIL cost double-counting of trailing ret and assignment pop
```
