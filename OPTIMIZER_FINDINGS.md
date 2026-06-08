# Optimizer Audit Findings

Audit of the lslparse optimizer against `OPTIMIZER_VALIDATION.md`.  Two new
in-world probes corrected errors in that brief.  This file summarises what was
found and what needs to be done.

---

## 1. Bug: Missing isGlobal Guard (FIXED 2026-06-08)

Resolved: `isGlobalVar` added to `optimize-math.go` and applied to every
add-chain reduction (MUL_ASSIGN 2/3/4, mathBinop `*` 2/3/4 both operand
sides, and the SHIFT_LEFT `isIntLV` closure).  Globals now keep the multiply
form; shifts on globals lower to multiply-by-power-of-two (a single read,
cheaper than the shift call) instead of an add chain.  Verified in-world via
autobench (global integer): `I*=2` 25 vs add-chain 26; `I=I*3` 25 vs 33;
`I<<1`/`I<<2` 29 each lower to `I*2`/`I*4` at 25.  Regression test:
`script/test_cases/test-global-strength-reduction` (OUTPUT pins the kept
forms) and `test-adversarial-global-arith`.

Section 2 refinements (FIXED 2026-06-08): the `x * 4` add-chain reduction is
removed entirely (MUL_ASSIGN case 4, mathBinop `*` case 4 both sides, and the
SHIFT_LEFT case-2 LValue add chain -- `x << 2` now lowers to `x * 4`).
Re-measured in-world: `x*4` add chain is a tie on a fast slot (10 vs 10) and a
regression on a slow slot (56 vs 58), so multiply is kept everywhere.  The
`x * 3` reduction is left applied to all locals: it is a +2 win on fast slots
(10 vs 8) and a measured tie on slot-5+ (56 vs 56), never a regression, and
the final slot is not known when the reduction runs (ReorderDecls is later),
so a slot gate would save nothing and risk losing the fast-slot win.

The `x * N` and `x << 1/2` rewrites carried this guard:

```go
lv.Expr == nil && lv.GetType() == INTEGER
```

`lv.Expr == nil` excludes inlined parameters only -- it does **not** exclude
global variables.  These rewrites therefore fire on global integer LValues and
produce a regression (measured: `x * 2 → x + x` saves 4 bytes for local-1-4,
3 bytes for local-5+, but costs +1 for globals; `x * 3` variant regresses by
8 bytes for globals and saves 0 for local-5+).

### Lines affected

Every entry below needs `&& !isGlobalVar(lv)` added to its local-variable guard.

| File / line | Pattern |
|---|---|
| `optimize-math.go:184` | `x *= 2 → x += x` (mathStmt, MUL_ASSIGN case 2) |
| `optimize-math.go:194` | `x *= 3 → x = (x+x)+x` (mathStmt, MUL_ASSIGN case 3) |
| `optimize-math.go:205` | `x *= 4 → x = (x+x)+(x+x)` (mathStmt, MUL_ASSIGN case 4) |
| `optimize-math.go:520` | `x * 2 → x + x` (mathBinop, `'*'` right=2) |
| `optimize-math.go:526` | `x * 3 → (x+x)+x` (mathBinop, `'*'` right=3) |
| `optimize-math.go:534` | `x * 4 → (x+x)+(x+x)` (mathBinop, `'*'` right=4) |
| `optimize-math.go:572` | `2 * x → x + x` (mathBinop, `'*'` left=2) |
| `optimize-math.go:677` | `x << 1 → x + x` (mathBinop, SHIFT_LEFT case 1, via isIntLV) |
| `optimize-math.go:689` | `x << 2 → (x+x)+(x+x)` (mathBinop, SHIFT_LEFT case 2, via isIntLV) |

### Fix

Add this helper (e.g. at the top of `optimize-math.go`):

```go
func isGlobalVar(lv *LValue) bool {
    if lv.Source == nil {
        return false
    }
    vd, ok := lv.Source.Node.(*VariableDecl)
    if !ok {
        return false
    }
    _, ok = vd.Parent().(*GlobalList)
    return ok
}
```

The `mathBinop` cases already use `lv.Expr == nil`; add `&& !isGlobalVar(lv)`.
The `mathStmt` MUL_ASSIGN cases only check `lv.GetType() == INTEGER`; add
`&& !isGlobalVar(lv)` there too.

The `isIntLV` closure inside the SHIFT_LEFT case currently reads:

```go
isIntLV := func(e Expression) (*LValue, bool) {
    lv, ok := e.(*LValue)
    return lv, ok && lv.Expr == nil && lv.GetType() == INTEGER
}
```

Add `&& !isGlobalVar(lv)` to that closure as well.

---

## 2. Empirical Corrections to OPTIMIZER_VALIDATION.md

### x * 2 → x + x was incorrectly listed as a negative

The brief's "Strength reduction NEGATIVES" table claimed `x * 2 → x + x` costs
+1 byte because the benchmark used a global variable.  Probes across all three
storage classes (bench-arith2) show the result is storage-class dependent:

| Pattern | global x | local-1-4 x | local-5+ x |
|---|---|---|---|
| `x * 2` | 25 | 20 | 21 |
| `x + x` | 26 | 16 | 18 |
| saving (positive = x+x wins) | **-1** (regression) | **+4** | **+3** |
| `x * 3` (predicted, lit magnitude free) | 25 | 20 | 21 |
| `x + x + x` (bench-arith2-add3) | 33 | 18 | 21 |
| saving for x*3 → x+x+x | **-8** (regression) | **+2** | **0** (tied) |

The optimizer's existing guard restricts these rewrites to plain local LValues,
so the direction is correct -- but the guard must also exclude local-5+ for the
x*3 rewrite (which is neutral for local-5+ and a regression for globals).

**Action:** update OPTIMIZER_VALIDATION.md (done).  Original plan was to refine
the `case 3` arms to local-1-4 only.  Superseded 2026-06-08: re-measurement put
`x*3` at a tie on slot-5+ (56 vs 56), not a regression, and the final slot is
unknown when the reduction runs (ReorderDecls is later), so the `case 3` arms
are left applied to all locals (a +2 win on fast slots, harmless on slow).  The
`case 2` arms remain applied to all locals.  Both are global-guarded (Section 1).

### x * 4 -- resolved without a new probe

The bench-arith2-add3 probes measure the marginal cost of each additional `+ x`
term directly:

| Storage class | Marginal cost per extra `+ x` |
|---|---|
| global | +7 bytes (global_read + add) |
| local-1-4 | +2 bytes |
| local-5+ | +3 bytes |

From these marginals, `x + x + x + x` costs:

| Storage class | x+x (measured) | +2 terms | x+x+x+x | x*4 (predicted) | Saving |
|---|---|---|---|---|---|
| local-1-4 | 16 | +2, +2 | 20 | 20 | **0** (tied) |
| local-5+ | 18 | +3, +3 | 24 | 21 | **-3** (regression) |

The `x * 4 → (x+x)+(x+x)` rewrite saves 0 bytes for local-1-4 and causes a
3-byte regression for local-5+.  DONE 2026-06-08: the `case 4` arms (statement
and both expression sides) and the SHIFT_LEFT case-2 LValue add chain are
removed; `x * 4` and `x << 2` now stay/lower to a multiply.  Direct in-world
re-measurement confirmed the add chain is a fast-slot tie (10 vs 10) and a
slow-slot regression (56 vs 58).

---

## 3. Missing Optimizations (gaps)

These validated savings are not yet implemented.  Listed by byte saving.

| Pattern | Saving | Natural location |
|---|---|---|
| `x - x → 0` (same side-effect-free LValue) | 12 bytes | `mathBinop`, case `'-'` |
| `x & 0 → 0` (no side effects on x) | 7 bytes | `mathBinop`, new case `'&'` |
| `x & x → x` (same side-effect-free LValue) | 7 bytes | `mathBinop`, new case `'&'` |
| `x \| x → x` (same side-effect-free LValue) | 7 bytes | `mathBinop`, new case `'\|'` |
| `x \| 0 → x` | 6 bytes | `mathBinop`, new case `'\|'` |
| `for(init;cond;update)` → `{init; while(cond){body;update;}}` | ~26 bytes/loop | `ExpandForSimple` in `optimize-expand.go` |
| `x % 2^k → x & (2^k-1)` (non-negative x only) | 4 bytes | `mathBinop`, new case `'%'`; needs sign guard |
| `x - C → x + (-C)` (C a nonzero integer constant) | 3 bytes | `mathBinop`, case `'-'` |
| `(integer)((string)x) → x` (integer x) | 10 bytes | `optimizeTypecast` in `optimize-rewrite.go` |

For `x % 2^k`: the rewrite is only correct when x ≥ 0.  Without static sign
analysis, restrict to provably non-negative subexpressions (results of
`llGetListLength`, `llStringLength`, comparison operators).  Run a probe to
confirm the 4-byte saving holds before implementing.

---

## 4. Minor Documentation Bugs

**CSE threshold:** `CSENullaryBuiltins` (`optimize-cse.go:84`) fires at 3+
calls.  README line 1209 says "four or more times" -- off by one.  Fix the
README to say "three or more times."

The empirical brief says the cache setup is free in chunk slack and each use
saves 38 bytes (52 inline vs 14 local-read), which implies break-even at 2
calls.  The threshold of 3 is therefore conservative by one; consider lowering
to 2 after a confirming probe.

**512-byte chunked allocation:** Not documented in the README or in code
comments.  Add a note to the "Optimization Pipeline" section of `README.md`:

> LSL/Mono allocates script memory in 512-byte chunks.  The optimizer's
> per-statement byte savings are real at the bytecode level but
> `llGetUsedMemory()` only decreases in discrete −512 steps.  Savings
> accumulate silently until they cross a chunk boundary.
