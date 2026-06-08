# Variable Storage Classes in LSL

**Three classes of variables, with different access costs in the final LSL bytecode:**

- **Globals** (script-level)
- **Fast locals** (the first 4 locals in a function frame)
- **Regular locals** (locals 5+, including all function parameters)

These costs are empirically measured via `autobench` (see sl_bench/ and `~/bin/autobench`).

**Key sources (read these for raw data):**
- `sl_bench/results.txt` (synthesized costs)
- `sl_bench/results.md` (detailed round writeups)
- `sl_bench/Raw Results.md`
- `Documentation/CILCostModel.md` (higher-level Mono costs; this doc is the LSL bytecode layer)

## Access Costs (Storage Tax)

Reads are type-independent. An int read, vector read, key read, or float read of a variable in the same storage class costs the same.

| Storage Class     | Read Cost | Write Cost          | Notes |
|-------------------|-----------|---------------------|-------|
| Fast local (1-4)  | 14 bytes  | 14 bytes            | "Fast slots" (registers in the VM). Cheapest. |
| Regular local (5+) | 15 bytes | 15 bytes            | +1 byte over fast slots; heap-resident. |
| Global            | 19 bytes  | 19 + 5 = 24 bytes   | Most expensive. Write tax is +5 over a local write. |

**Read cost formula (approximate, from results.txt):**
```
read = 14 + (5 if global) + (1 if 5th-or-later local)
```

**Write cost formula:**
```
write = type-literal-tax + (5 if global) + (1 if 5th-or-later local)
```

Type literal taxes (for the value being stored) are separate:
- int: ~1 byte
- float: ~5 bytes
- vector: ~28 bytes
- string: 1 + 2*UTF-16 chars

See `sl_bench/results.txt` "Type tax" and "Storage tax" sections for full tables.

## Fast Slot Rules (Critical for Optimizers)

- There are **exactly 4 fast slots per function frame**.
- Fast slots are assigned **sequentially across the entire function**, including nested/parallel sub-scopes.
  - Example: 3 outer locals (slots 1-3) + two parallel sub-scopes each with 1 local → first sub-scope local gets slot 4 (fast, 14B), second gets slot 5 (slow, 15B).
  - Restructuring into parallel sub-scopes does **not** give you extra fast windows.
- **Function parameters do NOT consume fast slots.**
  - Parameters are always accessed with the more expensive `ldarg.s` forms (never the 1-byte `ldarg.0..3`).
  - Locals in the function body start their fast-slot numbering at 1, regardless of how many parameters the function has.
  - Verified in `sl_bench` (bench-param-slot, Raw Results.md, results.md).
- `reorder-decls` pragma exists specifically to move the most-used body-level locals into the cheap 1-4 fast slots (by reordering declarations at the start of a block). See `script/optimize-declreorder.go` and `Documentation/README-audit-plan.md`.

## Globals vs. Locals Trade-offs

- Globals have high per-access cost but are **visible across events/states**.
- Prefer fast locals (1-4) whenever possible: 5 bytes/access cheaper than a global read.
- Vector/rotation globals are especially painful: they pay the vector tax (~27-28B init) + global write tax on every assignment.
- Caching a frequently-read global into a local can pay off quickly (see `sl_bench/results.md` Q1/Q2 on caching `llGetOwner` etc.).
- Declaration cost: First few locals are nearly free (fit in 512-byte chunk slack). Globals have a one-time setup cost (~500B for the first global's table entry).

## How This Affects lslparse Optimizations

- `reorder-decls`: Reorders body declarations to maximize fast-slot usage. Respects data dependencies and side effects. Does **not** touch parameters.
- `merge-vars`: Can merge locals (including across some scopes) but must respect fast-slot economics and liveness.
- `merge-vars-inline`: Special handling because inlining creates nested blocks; fast slots are still per-outermost function frame.
- Inlining decisions (auto-inline, $inline): The cost model in `script/cilcost.go` is at the CIL/Mono layer. The LSL access costs above are what the final emitted LSL pays. Inlining a small wrapper often wins because it eliminates call overhead + repeated global/local accesses.
- Strength reduction / math opts (`optimize-math.go`): Some reductions (e.g. `*2` → `+ self`) are storage-class dependent. On globals they ~~can be neutral or regressions~~ <u>are regressions (+1/+8/+11 bytes for `*2`/`*3`/`<<2`, measured)</u> (see `OPTIMIZER_FINDINGS.md` and the global-arith adversarial tests). <u>As of commits 2b1f759 / 34345a5 the optimizer suppresses these on globals (`isGlobalVar`) and the `*4` add-chain is removed entirely (it was a tie on fast slots, a regression on slot-5+).</u>
- `shrink-names`, obfuscation, etc.: Mostly orthogonal to storage class, but name length affects global declaration cost slightly.

## Related Documents (read selectively)

- `Documentation/CILCostModel.md` — The Mono/IL layer cost model used for auto-inline break-even. Complements (does not replace) the LSL bytecode costs in this document.
- `sl_bench/results.md` and `sl_bench/results.txt` — Raw empirical data and lessons from dozens of rounds.
- `script/optimize-declreorder.go` + `plans/declreorder.md` — Implementation and history of fast-slot reordering.
- `OptimizerSafety.md` — Invariants that must hold when rewriting expressions involving variables.
- `script/cilcost.go` — Where the CIL estimator lives (for reference when changing cost rules).
- `README.md` (Optimization Pipeline section) — High-level description of passes that care about variable costs.

## Practical Tips for Future Sessions

- When reviewing or adding a pass that touches variables (fold, CSE, inlining, decl reordering, etc.), always ask: "What storage class is this variable in the final emitted code, and does the transform respect the 4-fast-slot limit?"
- For size regressions on globals: the 5-byte write tax + 19-byte read tax often makes "optimizations" that look good on locals become losses on globals.
- Fast slots are **not** reset by blocks or parallel scopes — this is a common source of incorrect assumptions in new code.
- When writing new `RESULT:` tests or `sl_bench/` probes, prefer constructs that exercise the boundary between fast locals (1-4), slow locals (5+), and globals.
- Parameters are "regular locals" for access cost purposes (flat expensive access) but do **not** steal from the body's fast-slot budget.

## ASCII Notes

All data in this document comes from direct `autobench` measurements on real Second Life Mono. Costs are approximate but stable within the reported margins in the bench files.

Last major update: after the 2026-06 calibration rounds and the addition of the global-arith / struct-range adversarial tests.

(End of core document. See linked files above for deeper dives.)
