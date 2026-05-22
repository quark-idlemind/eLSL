# LSL Optimizer Validation Brief

## Context

`lslparse` is an LSL parser and optimizer whose goal is to reduce the bytecode size of LSL scripts compiled to Second Life Mono.  We have completed 14 rounds of empirical benchmarks measured directly in Second Life to characterize the actual byte cost of every common LSL construct.

This document distills the findings into a form you can use to validate that the optimizations `lslparse` currently performs will actually reduce script size, to identify gaps, and to flag any "optimizations" that would in fact hurt.

The full measurement data is in `sl_bench/results.txt`.  Its top section (lines 1-200) is the synthesis used to derive this brief; lines 200-980 are per-round measurement tables and observations.

## How the measurements were taken

For each pattern, two LSL scripts were uploaded to Second Life:

* A **baseline** with an unreferenced `probe()` function containing 0 copies of the statement under test.
* A **test** ("N512") with the same script but `probe()` containing 512 copies of that statement.

The LSL Mono compiler does not do dead-code elimination ("statements after `return` are not elided"), so the 512 copies contribute their full code size even though `probe()` is never called.  The per-statement byte cost is then `(test_memory - baseline_memory) / 512`, where memory is read from `llGetUsedMemory()`.  The diff cancels out everything except the statement under test, giving byte-precision numbers.

For measurements that cannot be reduced to a per-statement diff (declaration cost, event-handler overhead, cross-event scope, loop unrolling), a multi-baseline series was used: each script reports its absolute `llGetUsedMemory()` and the differences across scripts give the cost.

## The cost model

For any single LSL statement, bytes-per-instance code cost decomposes as:

```
cost = type-tax (literal load) + storage-tax (access) + op-cost
```

### Type tax (literal-load cost)

| Type   | Bytes per literal load                                |
|--------|-------------------------------------------------------|
| int    | ~1 (compact opcode; SAME for `1` and `1000000`)       |
| float  | ~5 (= int + 4)                                        |
| vector | ~28 (= int + 27)                                      |
| string | 1 + 2*chars (UTF-16: 2 bytes per source character)    |

The tax travels with the literal, not the destination.  Storing a vector literal into a global, into an arg, into a local -- all pay the same +27 vector tax.

### Storage tax (access cost; type-independent for reads)

| Storage location | Read | Write       |
|------------------|------|-------------|
| local-of-1-to-4  |  14  |  14         |
| local-of-5+      |  15  |  15         |
| global           |  19  | +5 over local |
| LSD              |  57  | (Write call ~48 discarded / 62 captured) |

Reads are TYPE-INDEPENDENT.  Reading an integer, vector, key, float, or string from the same storage class all cost the same.

### Function call cost

```
cost = base + sum(per_arg) + return_handling
```

| Component                          | Bytes               |
|------------------------------------|---------------------|
| base_builtin                       | 31                  |
| base_user_fn                       | 46 (+15 over builtin) |
| per int or string arg              | ~5                  |
| per float arg                      | 9                   |
| per vector arg                     | 32 (= 5 + 27 vec tax) |
| return discarded                   | +7                  |
| return captured (to global)        | +21 (= +7 + 14 store) |

Return TYPE is irrelevant for captured calls -- int, key, string, float, vector all add the same +21 when captured to a same-typed global.

### Declaration cost (storage)

Locals are allocated from 512-byte chunks; globals are linear with a one-time setup cost.

| Item                                   | Bytes                                |
|----------------------------------------|--------------------------------------|
| First int local                        | 0 (free; fits in chunk slack)        |
| Each additional int local              | ~5 (about 100 fit per 512-byte chunk) |
| Each vector local                      | ~36 (about 14 fit per chunk)         |
| First global (any type)                | ~520 (one-time globals-table setup) |
| Each additional int global             | ~19.5                                |
| Each additional vector global          | ~58.5 (= int + 39 = 12 storage + 27 init tax) |
| First non-state_entry event handler    | 1024 (event-dispatch table + handler) |
| Each additional event handler          | 512                                  |

### Chunked allocation (THE crucial caveat)

LSL/Mono allocates script memory in 512-byte chunks.  An optimization saving N bytes will NOT reduce `llGetUsedMemory()` unless cumulative savings cross a 512-byte boundary.  The byte numbers in this brief are precise at the bytecode level; the VISIBLE memory effect is a step function with 512-byte steps.

Implication for `lslparse`: continue pursuing per-statement byte savings.  They DO matter -- they accumulate across the script -- but the user will see savings appear as discrete -512 jumps, not a smooth shrink.

## Optimizer transformations validated by the empirical data

These are patterns the LSL/Mono compiler does NOT optimize.  Each row is a measured code-size win.

### Increment / decrement

| Pattern                       | Current | Optimized form | Savings |
|-------------------------------|---------|----------------|---------|
| `x = x + 1;` or `x += 1;`     | 25      | `++x;` (21)    | 4       |
| `x++;` (value discarded)      | 28      | `++x;` (21)    | 7       |

### Constant folding (arithmetic)

| Pattern                       | Current | Optimized form | Savings |
|-------------------------------|---------|----------------|---------|
| `x = 1 + 1;`                  | 24      | `x = 2;` (18)  | 6       |
| `x = 2 * 3;`                  | 24      | `x = 6;` (18)  | 6       |
| `x = 1 + 2 * 3;`              | 30      | `x = 7;` (18)  | 12      |

### Algebraic / identity elimination

| Pattern                       | Current | Optimized form    | Savings |
|-------------------------------|---------|-------------------|---------|
| `x = x;`                      | 19      | (eliminated)      | 19      |
| `x + 0` in assignment         | 25      | `x = x;` (19)     | 6       |
| `x * 1` in assignment         | 25      | `x = x;` (19)     | 6       |
| `x * 0` in assignment         | 25      | `x = 0;` (18)     | 7       |
| `x & 0` in assignment         | 25      | `x = 0;` (18)     | 7       |
| `x \| 0` in assignment        | 25      | `x = x;` (19)     | 6       |
| `x << 0` in assignment        | 29      | `x = x;` (19)     | 10      |
| `x & x` in assignment         | 26      | `x = x;` (19)     | 7       |
| `x \| x` in assignment        | 26      | `x = x;` (19)     | 7       |
| `x - x` in assignment         | 30      | `x = 0;` (18)     | 12      |
| `x = -(-1);`                  | 20      | `x = 1;` (18)     | 2       |
| `x = x + 1 - 1;`              | 35      | `x = x;` (19)     | 16      |
| `(integer)((string)x)`        | 29      | `x = x;` (19)     | 10      |

### Strength reduction (DO this)

| Pattern                               | Storage class | Current | Optimized form        | Savings |
|---------------------------------------|---------------|---------|------------------------|---------|
| `x - C` (constant C)                  | any           | 29      | `x + (-C)` (26)        | 3       |
| `x % 2^k` (non-negative x)            | any           | 29      | `x & (2^k - 1)` (25)   | 4       |
| `x * 2` → `x + x`                     | local-1-4     | 20      | `x + x` (16)           | 4       |
| `x * 2` → `x + x`                     | local-5+      | 21      | `x + x` (18)           | 3       |
| `x * 3` → `x + x + x`                 | local-1-4     | 20      | `x + x + x` (18)       | 2       |

The x*2 and x*3 rewrites are **storage-class-dependent**: apply ONLY when x is a local
variable.  For global x both are regressions (see negatives below).  The cost of
integer literals 2 and 3 are identical (literal magnitude is free), so x*2 and x*3
have the same base cost for a given storage class.

### Strength reduction NEGATIVES (DO NOT do these -- they HURT or break even)

| Pattern                      | Storage class | Current | "Optimized" form  | Cost change              |
|------------------------------|---------------|---------|-------------------|--------------------------|
| `x * 2` → `x + x`            | global        | 25      | `x + x` (26)      | +1 (worse)               |
| `x * 3` → `x + x + x`        | global        | 25      | `x + x + x` (33)  | +8 (much worse)          |
| `x * 3` → `x + x + x`        | local-5+      | 21      | `x + x + x` (21)  | 0 (tied, no benefit)     |
| `x * 4` → `(x+x)+(x+x)`      | local-1-4     | 20      | `(x+x)+(x+x)` (20)| 0 (tied, no benefit)     |
| `x * 4` → `(x+x)+(x+x)`      | local-5+      | 21      | `(x+x)+(x+x)` (24)| +3 (worse)               |
| `x * 2` → `x << 1`           | any           | 25/20/21| `x << 1` (29/+)   | +4 or worse              |
| `x / 2` → `x >> 1`           | any           | 29      | `x >> 1` (29)     | no change AND wrong for negative numbers |

The x*4 row is derived from the measured marginal cost of each extra `+ x` term:
+2 bytes/term for local-1-4, +3 bytes/term for local-5+.  A fourth read of x costs
more than the multiply saves.  Remove the `x * 4` rewrite from `lslparse`.

### Boolean simplifications

| Pattern                       | Current | Optimized form     | Savings |
|-------------------------------|---------|--------------------|---------|
| `(x == 0)` in expression      | 26      | `!x` (22)          | 4       |
| `if (x != 0)`                 | 39      | `if (x)` (29)      | 10      |
| `if (x == 0)`                 | 36      | `if (!x)` (32)     | 4       |
| `if (!!x)`                    | 35      | `if (x)` (29)      | 6       |

### Dead-branch elimination

| Pattern                       | Current | Optimized form     | Savings |
|-------------------------------|---------|--------------------|---------|
| `if (1) body;`                | 28      | `body;` (18)       | 10      |
| `if (0) body;`                | 28      | (eliminated)       | 28      |

The `if (0)` case is large because the LSL compiler emits the body code even though it is unreachable.  Whole-block elimination is a big win.

### Loop restructuring

`for (i = 0; i < N; ++i) body;` (105 bytes overhead + body) vs `i = 0; while (i < N) { body; ++i; }` (~41 + body + 18 for the manual increment).  Net saving for small body: ~26 bytes per loop.

### Larger structural wins

* Combine adjacent `x = x + 1; x = x + 1;` into `x = x + 2;`: saves ~25 bytes per pair (eliminate one full assignment).
* Multiple uses of a builtin call (e.g. `llGetOwner()`) in one function: cache the result in a local.  The cache setup is free in chunk slack; each use saves 38 bytes (52 inline vs 14 local-read).

## What the LSL/Mono compiler already handles correctly

These are NOT optimizer targets -- the compiler already does them.  Do not waste effort here.

* **Same-type cast is a no-op**: `(T)x` where x is already type T emits zero extra bytes.  Confirmed for `(integer)g` (integer g) and `(string)s` (string s).
* **Compound rewrite is automatic**: `x += 1` compiles identically to `x = x + 1`.  Both yield 25 bytes; converting between them saves nothing.
* **Integer literal magnitude is FREE**: `x + 1`, `x + 1000`, and `x + 1000000` all cost 25 bytes.  Encoding small constants more efficiently is already done.

## Unary op ranking (cheapest to most expensive)

| Op    | Bytes |
|-------|-------|
| `-g`  | 20    |
| `~g`  | 20    |
| `++g` | 21    |
| `!g`  | 22    |
| `g++` | 28    |

`-g` and `~g` are tied but mean different things (`~x = -x - 1` for two's-complement integers); not interchangeable in general.

## Answers to the original questions (for design context)

1. **When should `llGetOwner()` be stored in a global, a local, or used inline?**
   * 1 use: cache in a local (38-byte saving, fits in slack).
   * 2+ uses in one function: cache in a local.
   * Across handlers: cache in a global (33-byte saving per use, ~24 bytes setup).

2. **When does it make sense to use a global vs re-derive across handlers?**
   * Almost always use a global for cross-handler shared values.  Marginal cost is ~8-24 bytes; the 33-byte-per-use saving plus consistency guarantee justifies it.

3. **Other situations to reduce total memory?**
   * Prefer locals 1-4 over globals (5-byte/access saving, first int local is free at declaration).
   * Consolidate to fewer event handlers (+512 per handler beyond state_entry).
   * Move large or rarely-accessed state to Linkset Data (lives outside the 64KB budget; LSD reads are 57 bytes each so don't move tight-loop data).
   * Avoid vector globals when a local will do (27-byte init tax for implicit `<0,0,0>`).

## Your task

Analyze the `lslparse` codebase and produce a report with the following sections.

### 1. Validated optimizations

For each transformation in the lists above, determine whether `lslparse` currently implements it.  For each:

* Cite the file path, function name, and line number where it is implemented.
* Confirm the implementation matches the empirical data (would produce the expected per-occurrence savings).
* Note any caveats or partial implementations.

### 2. Gaps -- transformations MISSING from `lslparse`

Of the validated transformations, which are not currently performed?  Prioritize by:
* Per-occurrence byte savings (from the tables above).
* Estimated frequency in real LSL scripts (your judgment).

For each gap, propose where in the codebase the new pass would naturally fit.

### 3. False positives -- transformations to REMOVE

Does `lslparse` currently apply any of the "DO NOT do these" strength reductions (`x * 2` -> `x + x`, `x * 2` -> `x << 1`, `x / 2` -> `x >> 1`)?  Or any other "optimization" that this empirical data shows would not in fact save bytes?  If so, flag for removal and cite the location.

### 4. Chunked-allocation documentation

Where in `lslparse` documentation, README, or compiler output would it be appropriate to note that per-statement byte savings only become VISIBLE memory wins when cumulative savings cross 512 bytes?  Propose the wording and the location.

### Conventions for the report

* Cite empirical numbers from this brief when making your case.
* Use file paths and line numbers.
* Be specific about which code does what.  Avoid hand-waving.
* If anything in this brief is unclear or you need additional measurement data not present in `sl_bench/results.txt`, say so explicitly -- we can run more probes.

## Source data

* `~/lsl/lslparse/sl_bench/results.txt` -- the full measurement report.  The synthesis at the top is the source for this brief; subsequent sections are detailed per-round tables and observations.
* `~/lsl/lslparse/sl_bench/results.md` -- Markdown version of the same report.
* `~/lsl/lslparse/sl_bench/Raw Results.md` -- tabulated raw measurements from the most recent run, one row per probe.
* `~/lsl/lslparse/sl_bench/bench-*.lsl` -- the actual probe scripts run in Second Life (over 280 files across 14 rounds).
