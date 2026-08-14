# LSL Second Life Memory Benchmark Results

## Synthesis

*Read this section first; detailed per-round data follows below.*

### Scope

18 rounds of probes covering: variable access (int/vec/float; global vs local-of-N),
declaration cost, function call overhead (builtin and user), control flow, operators
(arithmetic, comparison, logical, bitwise, compound), constant folding, strings, lists,
linkset data, applied caching scenarios, cross-event scope, loop unrolling,
storage-class-dependent strength reduction (x\*2 vs x+x), parallel sub-scope slot
assignment, function frame pre-allocation for unexecuted branches, parameter-vs-local
fast-slot interaction, and the full per-function definition cost model
(autobench + lslcomp validated).

---

### The Cost Model

For any single statement, bytes-per-instance code cost:

    cost = type-tax (literal load) + storage-tax (access) + op-cost

#### Type Tax (literal load)

| Type   | Cost                  | Notes                        |
|--------|-----------------------|------------------------------|
| int    | ~1 byte               | same for 1 and 1000000       |
| float  | ~5 bytes              | int + 4                      |
| vector | ~28 bytes             | int + 27                     |
| string | 1 + 2\*chars bytes    | UTF-16; +2 per character     |

#### Storage Tax (access, type-independent for reads)

| Storage class    | Cost        | Notes                              |
|------------------|-------------|------------------------------------|
| local-of-1-to-4  | 14 bytes    | read or write; fast slots          |
| local-of-5+      | 15 bytes    | +1 over fast slots; heap-resident  |
| global           | 19 bytes    | read; write is +5 over local       |
| LSD              | 57 bytes    | read; call overhead dominates      |

Reads are **type-independent**. An integer read, a vector read, a key read, and a float
read of a same-storage variable all cost the same.

The fast-slot budget (slots 1–4) is **per function frame**, not per sub-scope. Parallel
(non-nested) sub-scopes do not each get an independent slot-1-4 window. Slot assignment
is sequential across the entire function: if a function has 3 outer locals (slots 1–3)
and two parallel sub-scopes each declaring one local, the first sub-scope's local is slot
4 (14 bytes) and the second's is slot 5 (15 bytes). The sub-scope boundary does not reset
the counter. (Verified: bench-par round.)

**The entire function frame is allocated at call time.** Locals declared in an unexecuted
branch (e.g., the `else` of `if (1)`) still consume memory. Adding 128 integer locals to
a never-executed else branch increased `llGetUsedMemory()` by 7168 bytes (14 × 512) when
the function was called. There is no scoping trick to declare variables "for free" in dead
branches. (Verified: bench-frame round.)

**Function parameters do NOT consume local fast slots.** A function with 2 integer
parameters `p1, p2` and 3 integer locals `a, b, c` gives `c` a read cost of 14 bytes
(fast slot), not 15. Locals have their own independent 1-4 slot window; parameters are
in a separate region. `ReorderDecls` therefore uses `fast_slots_available = 4` regardless
of parameter count. (Verified: bench-param-slot round, 2026-05-23.)

#### Function Call Cost

    cost = base + sum(per-arg) + return-handling

| Component             | Cost                             |
|-----------------------|----------------------------------|
| base_builtin          | 31 bytes                         |
| base_user_fn          | 46 bytes (+15 over builtin)      |
| per int/string arg    | ~5 bytes                         |
| per float arg         | 9 bytes                          |
| per vector arg        | 32 bytes (= 5 + 27 vec tax)      |
| return discarded      | +7 bytes                         |
| return captured       | +21 bytes (= +7 + 14 global-store)|

Return **type** is irrelevant for captured calls — int, key, string, float, vector all
cost the same +21 if captured to a same-typed global.

#### Declaration Cost (storage)

| Item                          | Cost                                       |
|-------------------------------|--------------------------------------------|
| First int local               | 0 (free; fits in slack)                    |
| Each additional int local     | ~5 (100 fit per chunk)                     |
| Each vector local             | ~36 (14 fit per chunk)                     |
| First global                  | ~520 (one-time globals-table setup + value)|
| Additional int global         | ~19.5                                      |
| Additional vector global      | ~58.5 (int + 39 = 12 storage + 27 init tax)|
| First non-state_entry handler | 1024 (dispatch table + handler)            |
| Each additional handler       | 512                                        |

---

### Chunked Allocation (the crucial caveat)

LSL allocates 512-byte chunks. An optimization saving N bytes will **not** shrink
`llGetUsedMemory()` unless cumulative savings cross a chunk boundary. The byte-level
numbers below are precise; the **visible** memory effect is a step function with
512-byte steps.

Implication for the optimizer: pursue per-statement savings. They *do* matter — they
accumulate across the script — but the user will see savings appear as discrete
+/-512 jumps, not a smooth shrink.

---

### Optimizer Transformations Validated

Each row: pattern the LSL/Mono compiler does NOT optimize, current cost, optimized
form, per-occurrence saving. All costs in bytes.

**Increment / decrement**

| Pattern                  | Current | Optimized form | Saving |
|--------------------------|---------|----------------|--------|
| `x = x + 1;` or `x += 1;` | 25    | `++x;`         | 4      |
| `x++;` (value discarded) | 28      | `++x;`         | 7      |

**Constant folding (arithmetic)**

| Pattern       | Current | Optimized form | Saving |
|---------------|---------|----------------|--------|
| `x = 1 + 1;`  | 24      | `x = 2;`       | 6      |
| `x = 2 * 3;`  | 24      | `x = 6;`       | 6      |
| `x = 1 + 2 * 3;` | 30  | `x = 7;`       | 12     |

**Algebraic / identity elimination**

| Pattern                   | Current | Optimized form | Saving |
|---------------------------|---------|----------------|--------|
| `x = x;`                  | 19      | (eliminated)   | 19     |
| `x + 0` in assignment     | 25      | `x = x;`       | 6      |
| `x * 1` in assignment     | 25      | `x = x;`       | 6      |
| `x * 0` in assignment     | 25      | `x = 0;`       | 7      |
| `x & 0` in assignment     | 25      | `x = 0;`       | 7      |
| `x \| 0` in assignment    | 25      | `x = x;`       | 6      |
| `x << 0` in assignment    | 29      | `x = x;`       | 10     |
| `x & x` in assignment     | 26      | `x = x;`       | 7      |
| `x \| x` in assignment    | 26      | `x = x;`       | 7      |
| `x - x` in assignment     | 30      | `x = 0;`       | 12     |
| `x = -(-1);`              | 20      | `x = 1;`       | 2      |
| `x = x + 1 - 1;`          | 35      | `x = x;`       | 16     |
| `(integer)((string)x)`    | 29      | `x = x;`       | 10     |

**Strength reduction (storage-class dependent)**

| Pattern                      | Current | Optimized form | Saving |
|------------------------------|---------|----------------|--------|
| `x - C` (constant C)         | 29      | `x + (-C)`     | 3      |
| `x % 2^k` (non-negative x)   | 29      | `x & (2^k-1)`  | 4      |
| `x * 2` (local-of-1-4 x)     | 20      | `x + x`        | 4      |
| `x * 2` (local-of-5+ x)      | 21      | `x + x`        | 3      |

> **NOTE — do NOT apply these for global x:**
> `x * 2 -> x + x`: global 25 -> 26 (+1, worse for global x).
> `x * 2 -> x << 1`: global 25 -> 29 (+4, worse regardless of storage).
> `x / 2 -> x >> 1`: global 29 -> 29 (no change AND wrong for negative numbers).

**Boolean simplifications**

| Pattern              | Current | Optimized form | Saving |
|----------------------|---------|----------------|--------|
| `(x == 0)` in expr   | 26      | `!x`           | 4      |
| `if (x != 0)`        | 39      | `if (x)`       | 10     |
| `if (x == 0)`        | 36      | `if (!x)`      | 4      |
| `if (!!x)`           | 35      | `if (x)`       | 6      |

**Dead-branch elimination**

| Pattern         | Current | Optimized form | Saving |
|-----------------|---------|----------------|--------|
| `if (1) body;`  | 28      | body           | 10     |
| `if (0) body;`  | 28      | (eliminated)   | 28     |

**Loop restructuring — RETRACTED, the saving is zero**

`for (i=0; i<N; ++i) body;` (105 bytes) does *not* get cheaper as
`i = 0; while(i<N){body; ++i;}`. Both measure `106 ±1` at the same copy count, and
`for (;cond;) body;` and `while (cond) body;` both measure `66 ±0` — the constructs cost
the same and the rewrite only moves the init and update from one place to another.

The original ~28-byte saving came from comparing `bench-flow-for` against
`bench-flow-while`, which are not the same shape: the `for` probe carries an init, a
comparison condition and an update that the `while` probe does not. See Round 6 for the
corrected comparison and the measurements. **Not an optimizer target.**

**Larger structural wins**

- Two adjacent `x = x + 1; x = x + 1;` -> `x = x + 2;`: saves ~20 bytes per pair
  (eliminates one full assignment).
- Multiple uses of `llGetOwner()` in one function -> cache in a local. Local cache is
  free in slack; each use saves 38 bytes vs inline.

---

### Compiler Features Already in Place (no optimizer work needed)

- **Same-type cast (no-op):** `(T)x` where x is already T emits 0 extra bytes.
  Confirmed for `(integer)g` and `(string)s`.
- **Compound rewrite:** `x += 1` compiles identically to `x = x + 1`. Either form
  yields 25 bytes; do not bother converting between them.
- **Integer literal magnitude is free:** `x + 1 == x + 1000 == x + 1000000`.
  All cost 25 bytes.

---

### Unary Op Ranking (cheapest to most expensive)

| Op     | Bytes | Notes                         |
|--------|-------|-------------------------------|
| `-g`   | 20    | cheapest unary                |
| `~g`   | 20    | tied with negate              |
| `++g`  | 21    | `--g` same expected           |
| `!g`   | 22    |                               |
| `g++`  | 28    | preserves old value; avoid as statement |

---

### Answering the Three Original Questions

**Q1: When should `llGetOwner()` be stored in a global, a local, or used inline?**

Per-use costs:

| Storage       | Cost per use | Saves vs inline |
|---------------|--------------|-----------------|
| inline call   | 52 bytes     | —               |
| local cache   | 14 bytes     | 38/use          |
| global cache  | 19 bytes     | 33/use          |

Setup costs:

- Local cache `key own = llGetOwner();`: ~0 bytes (fits in chunk slack)
- Global cache `key g_own; g_own = ...`: +512 bytes if it crosses a chunk boundary,
  ~24 otherwise

Recommendations:

- **1 use:** cache locally (setup is free in slack; saves 38 bytes)
- **2+ uses in one function:** always cache locally
- **Across handlers:** cache in a global (only ~8–24 bytes marginal, plus consistency
  guarantee)
- At chunk granularity, per-use savings only appear when cumulative savings cross
  512 bytes.

**Q2: When does it make sense to forgo a local and use a global across multiple
functions/event handlers?**

Always, for values shared across handlers. At chunk granularity the marginal cost of
one extra global is negligible (~8–24 bytes), and caching across handlers saves 33
bytes per use (52 inline vs 19 cached global read). Even when small savings are
absorbed by chunk slack, the consistency guarantee alone justifies the global.

**Q3: Other situations to reduce total memory used?**

Beyond the optimizer transformations above:

- Prefer locals 1–4 over globals: 5 bytes/access cheaper, and the first int local is
  free at declaration.
- Consolidate to fewer event handlers when possible: each one beyond `state_entry` is
  at least 512 bytes.
- Move large or rarely-accessed state to Linkset Data: lives outside the 64 KB budget.
  Don't move tight-loop data; LSD reads are 57 bytes each.
- Avoid vector globals when a local will do: vec globals pay a 27-byte init tax for
  the implicit `<0,0,0>` initialization.
- Watch for adjacent same-side-effect statements that could be combined (two +1s, two
  writes of constants, etc.).

---

## Detailed Per-Round Data

### Methodology

Paired scripts per probe: a baseline with 0 copies of the statement under test and a
"N512" script with 512 copies, both inside an unreferenced `probe()` function.
`state_entry()` reads `llGetUsedMemory()` and calls a `result()` helper that, on the
baseline run, writes the value to linkset data key `"mem"` (and the test name to key
`"name"`); on the test run, reads both back, verifies the names match, and prints test
memory plus the per-statement size: `(test - base) / 512`.

For local-of-N variants the test variable `L` is declared last so its slot index is
N-1 (the Nth local). All filler locals in a probe share the test variable's type.

Numbers are bytes per statement as reported by Individual.

---

### Round 1: Integer Variable Access (bench-int)

| Variant                 | Bytes/stmt |
|-------------------------|-----------|
| bench-int-read-global   | 19        |
| bench-int-write-global  | 18        |
| bench-int-read-local1   | 14        |
| bench-int-write-local1  | 8         |
| bench-int-read-local4   | 14        |
| bench-int-write-local4  | 8         |
| bench-int-read-local5   | 15        |
| bench-int-write-local5  | 9         |
| bench-int-read-local10  | 15        |
| bench-int-write-local10 | 9         |

*(bench-int-write-local10 was reported as "write-local5" in source; assumed typo)*

---

### Round 2: Vector Variable Access (bench-vec)

| Variant                  | Bytes/stmt |
|--------------------------|-----------|
| bench-vec-read-global    | 19        |
| bench-vec-write-global   | 45        |
| bench-vec-read-local1    | 14        |
| bench-vec-write-local1   | 35        |
| bench-vec-read-local10   | 15        |
| bench-vec-write-local10  | 36        |

*(local4 and local5 not run; integer pattern confirms the step happens between local4
and local5, so local1 stands in for the register tier and local10 for the heap tier.)*

**Read/write model (validated for integer and vector)**

Read cost depends only on storage class, not on the type being read:

    read = 14 + (5 if global) + (1 if 5th-or-later local)

Write cost is the sum of a type-specific literal-store cost plus the same
storage-class adjustments:

    write = type_lit + (10 extra for global) + (1 if 5th-or-later local)

| type_lit                     | Bytes |
|------------------------------|-------|
| `g = 1;` (integer)           | 8     |
| `g = <1.0,2.0,3.0>;` (vector)| 35    |

**`type_lit` is a component of the formula above, not the cost of the statement.** 8 is
the local-slot-1 figure — it is `bench-int-write-global`'s local twin, `bench-int-write-local1`
— and the *same* `g = 1;` written to a **global** costs **18**. That is Round 1's own
`bench-int-write-global`, and it was re-measured live on 2026-08-03 at `18 ±0`
(`autobench --ipad 413 --globals x --statement 'x = 1;'`). Read this table only through
the formula; on its own it has already misled a reader into quoting 8 as a statement cost.

*(The global adjustment above reads 10, not the 5 this section originally gave: 5 is the
read adjustment. Round 1 has write-global 18 against write-local1 8, and Round 2 has
45 against 35 — +10 both times, which is also what the Notes below say. The 5 was a
transcription slip, and it is the other half of why 8 did not reconcile with 18.)*

Writing a vector literal costs about 27 bytes more than writing an integer literal at
the same storage class — the type tax is independent of where you store it.

Notes:
- Reads are type-independent because the source/sink assignment compiles to a typed
  copy; the cost paid is per "load + store" indirection, not per byte moved.
- The "+1 byte past the 4th local" step held identically for integer and vector,
  supporting the hypothesis that locals 1–4 are in fast slots (registers) and
  locals 5+ are on the heap.
- Globals cost ~5 bytes more than locals for reads and ~10 more for writes; the larger
  write penalty was visible in both types.

---

### Round 3: Function Call Overhead (bench-call)

| Variant                        | Bytes/stmt |
|--------------------------------|-----------|
| bench-call-builtin-void-0arg   | 31        |
| bench-call-builtin-void-1str   | 36        |
| bench-call-builtin-void-3arg   | 77        |
| bench-call-builtin-int-discarded | 38      |
| bench-call-builtin-key-discarded | 38      |
| bench-call-user-void-0arg      | 46        |
| bench-call-user-void-1int      | 51        |
| bench-call-user-void-2int      | 56        |
| bench-call-user-void-1vec      | 78        |
| bench-call-user-int-discarded  | 58        |

*(bench-call-builtin-void-3arg uses `llSetText("", <1.0,2.0,3.0>, 1.0)` — string +
vector + float arguments together.)*

**Call cost model**

Base call cost:

| Type             | Base cost |
|------------------|-----------|
| builtin, void, 0 args | 31   |
| user fn, void, 0 args | 46   |

Per-argument cost (same for builtin and user call sites):

| Arg type                       | Cost  | Notes          |
|--------------------------------|-------|----------------|
| int, literal `1`               | 5     |                |
| string, literal `""`           | 5     |                |
| vector, literal `<1.0,2.0,3.0>`| 32    | 5 + 27 vec tax |
| float, literal `1.0`           | 9     | inferred from 3-arg |

Verification: 3-arg builtin = 31 + 5 (str) + 32 (vec) + 9 (float) = 77. ✓  
Linearity holds: user-void-2int = 46 + 2×5 = 56 (exact). ✓

Return value handling (value discarded as expression statement):

| Return type                | Extra cost |
|----------------------------|-----------|
| builtin returning int or key | +7      |
| user fn returning int      | +12       |

Notes:
- Per-arg push cost is type-independent in the same sense reads are: paying for "push a
  value of type T" plus the type-specific literal-load tax. The +27 vector tax appears
  wherever a vector literal is loaded (write target, arg, ...), so the tax travels with
  the literal, not the destination.
- For caching tradeoffs: inline `llGetOwner()` as a discarded expression is 38 bytes;
  cached read is 19 (global) or 14 (local), so two-or-more uses already favor caching
  before declaration cost is added.

---

### Round 4: Declaration Cost (bench-decl)

Methodology differs: each script is baseline-only (count=0), no test statements.
Raw `llGetUsedMemory()` values compared across scripts varying declaration counts.

| Variant                    | Base memory |
|----------------------------|-------------|
| bench-decl-N0              | 4900        |
| bench-decl-int-local-N1    | 4900        |
| bench-decl-int-local-N4    | 5412        |
| bench-decl-int-local-N5    | 5412        |
| bench-decl-int-local-N10   | 5412        |
| bench-decl-int-local-N100  | 5412        |
| bench-decl-int-global-N1   | 5420        |
| bench-decl-int-global-N100 | 7348        |
| bench-decl-vec-local-N1    | 5412        |
| bench-decl-vec-local-N4    | 5412        |
| bench-decl-vec-local-N5    | 5412        |
| bench-decl-vec-local-N100  | 8996        |
| bench-decl-vec-global-N1   | 5428        |
| bench-decl-vec-global-N100 | 11220       |

**Locals — chunked allocation observable**

- `int local N0 == N1 = 4900`. The **first integer local is free** — it fits in
  whatever slack the empty shell already has.
- `int local N1->N4`: +512 (one chunk allocated somewhere between the 2nd and 4th
  local).
- `int local N4..N100`: zero growth. 96 additional integer locals cost nothing. Integer
  locals are effectively free at declaration; marginal cost is 0 except at chunk
  boundaries. Implied size per int local: ~5 bytes (100 fit in one chunk).
- `vec local N0->N1`: +512 (first vector local immediately triggers a chunk allocation
  — vectors are too big to share the empty shell's slack).
- `vec local N1..N5`: flat at 5412 (5 vectors fit in the first chunk).
- `vec local N5->N100`: +3584 = 7 more chunks for 95 added vectors → ~36 bytes per
  vector local, ~14 fit per chunk.

**Globals — linear, with a one-time setup cost**

- `int global N0->N1`: 4900 → 5420 = +520 (first global pays ~500 bytes of one-time
  overhead plus its own ~20 bytes).
- `int global N1->N100`: +1928 / 99 → ~19.5 bytes per additional int.
- Total per-global average across 100: 2448 / 100 = ~24.5 bytes/global. Matches the
  original observation of "24 bytes for a global integer".
- `vec global N0->N1`: +528; `N1->N100` = +5792 / 99 → ~58.5 bytes per additional
  vector global. Total avg: 6320 / 100 = ~63.2 bytes.
- `vec_global - int_global` marginal = ~39 bytes = 12 bytes of storage (3 floats × 4
  bytes) + 27 bytes of init tax (loading the default `<0,0,0>` at script load).

Notes:
- Globals are persistent (saved across attach/detach), so they get statically packed at
  script load — no chunk granularity visible. Locals live in pre-allocated function
  frames carved from 512-byte chunks.
- The +27 vector-literal tax appears every time a vector literal is loaded, including
  the implicit `<0,0,0>` initialization of a vector global. Locals do NOT pay it at
  declaration time.
- Practical: declaring 100 unused integer locals costs the same as declaring 1.
  Declaring 100 unused vector locals costs ~3.5 KB. Prefer locals for many small
  "buckets" where the values do not need to survive function exit.

---

### Round 5: llGetOwner Caching (bench-cache)

| Variant                  | Base mem | Test mem | Per-use cost |
|--------------------------|----------|----------|-------------|
| bench-cache-inline-use   | 5420     | 32044    | 52 bytes    |
| bench-cache-local-use    | 5420     | 12588    | 14 bytes    |
| bench-cache-global-use   | 5932     | 15660    | 19 bytes    |

The 14- and 19-byte per-use figures exactly match the read costs from Round 1,
confirming that "read cost is type-independent" extends to keys.

Setup cost (from Base memory diffs against the inline baseline):

| Cache type                                     | Setup cost |
|------------------------------------------------|-----------|
| Local `key own = llGetOwner();`                | +0 bytes  |
| Global `key g_own;` + `g_own = llGetOwner();` | +512 bytes|

Breakeven analysis (N = number of uses):

| Cache vs     | Break-even |
|--------------|-----------|
| Local vs inline | N ≥ 1 (saves 38 bytes at N=1, grows linearly) |
| Global vs inline | N = 16 (solve: 52N = 512 + 19N) |
| Global vs local | Local always wins (more setup AND more per-use) |

Reasons to choose global over local (non-cost):
- Value must survive function exit or cross event handlers
- Function is already at a chunk boundary (local cache would force another +512)

Bottom line for `llGetOwner`-style values:
- **1 use:** use inline (or local, which is free in slack)
- **2+ uses in one function:** cache in a local
- **Across multiple events:** cache in a global; break-even at 16 uses, but the
  consistency guarantee often justifies the setup even below break-even.

---

### Round 6: Control Flow Cost (bench-flow)

Each probe's per-rep cost includes both the construct AND its body (uniformly `g = 0;`
= 18 bytes for the loops and if-then branch). If-else has two bodies; jump and return
have no body.

| Variant                        | Per-rep | Construct overhead |
|--------------------------------|---------|--------------------|
| bench-flow-return (`return;`)  | 1       | 1                  |
| bench-flow-jump (`jump l;`)    | 5       | 5                  |
| bench-flow-if-then             | 29      | 11 (= 29 - 18)     |
| bench-flow-if-else             | 52      | 16 (= 52 - 36)     |
| bench-flow-while               | 59      | 41 (= 59 - 18)     |
| bench-flow-do-while            | 61      | 43 (= 61 - 18)     |
| bench-flow-for                 | 105     | ~87 (includes init, cond, update) |

**The `for` and `while` rows are not the same shape, and the "overhead" column must not
be compared across them.** The probes are

    bench-flow-for-test.lsl      for (g = 0; g < 1; ++g) g = 0;
    bench-flow-while-test.lsl    while (g) g = 0;

so the `for` pays for an init, a *comparison* condition and an update, and the `while`
pays for none of the three — its condition is a bare variable. Subtracting only the
shared 18-byte body leaves all of that inside the `for`'s ~87 and nothing of it inside
the `while`'s 41. See the corrected comparison below.

Observations:
- `return` is essentially free (1 byte/instance). Statements after return are not
  elided — they cost their own bytes — but `return;` itself is nearly nothing.
- `jump` is very cheap (5 bytes) and is the cheapest unconditional control transfer.
- `if (cond) body;` adds ~11 bytes over the body.
- Adding `else` adds ~5 more bytes than `if-then` alone — exactly the cost of one
  unconditional jump past the else block. So `if-else` is cheap relative to two
  separate ifs.
- Loops are ~41–43 bytes of overhead before the body. `while` and `do-while` are
  essentially equivalent (do-while is +2 bytes).
- `for` and `while` cost **the same**. Rewriting a `for` as a `while` with a manual
  update saves nothing. See below.
- Optimizer-relevant: if/else collapse is cheaper than two separate ifs; do-while vs
  while is a wash. for→while is **not** a win and is not an optimizer target.

**Corrected: `for` vs `while`, measured apples-to-apples (live 2026-08-03)**

Measured with autobench copy mode — the same 512-copies-in-an-unreferenced-function
construction these probes use — at the same copy count for both, so the two readings are
directly comparable:

| statement                                | Bytes    |
|------------------------------------------|----------|
| `for (x = 0; x < 1; ++x) x = 0;`         | `106 ±1` |
| `x = 0; while (x < 1) { x = 0; ++x; }`   | `106 ±1` |

The rewrite saves **0 bytes**, not the ~28 this section originally claimed. The
constructs themselves are the same price; strip the `for` of the two parts a `while` does
not have and they are byte-identical:

| statement                | Bytes   |
|--------------------------|---------|
| `for (; x < 1; ) x = 0;` | `66 ±0` |
| `while (x < 1) x = 0;`   | `66 ±0` |

So the whole 105-vs-59 gap is work the loop does either way, not `for` overhead:

| part                                          | Bytes |
|-----------------------------------------------|-------|
| `while (x) x = 0;` (bare condition)           | 59    |
| condition `x < 1` instead of bare `x`         | +7    |
| init `x = 0;`                                 | +18   |
| update `++x;`                                 | +21   |
| **total**                                     | 105   |

against 106 ±1 measured for the `for` itself; the residual byte is the braced block the
rewrite needs where the `for` had a braceless body.

`script/cilcost.go` already models it this way and always has: `While` is
`cond + 5 + body + cilLoopBack`, `For` is `init + cond + 5 + body + post + cilLoopBack`
— the same expression plus exactly the two parts a `for` names. Only the prose here ever
claimed a difference.

---

### Round 7: Operator Cost, Part 1 (bench-op, round 1)

All probes use `integer g;` as a global; per-rep cost from a 512-rep pair.

| Variant               | Per-rep | Statement      |
|-----------------------|---------|----------------|
| bench-op-add-preinc   | 21      | `++g;`         |
| bench-op-not          | 22      | `g = !g;`      |
| bench-op-add-compound | 25      | `g += 1;`      |
| bench-op-add-explicit | 25      | `g = g + 1;`   |
| bench-op-add-zero     | 25      | `g = g + 0;`   |
| bench-op-mul-by-0     | 25      | `g = g * 0;`   |
| bench-op-mul-by-1     | 25      | `g = g * 1;`   |
| bench-op-mul-by-2     | 25      | `g = g * 2;`   |
| bench-op-eq-zero      | 26      | `g = (g == 0);`|
| bench-op-add-postinc  | 28      | `g++;`         |
| bench-op-div-by-2     | 29      | `g = g / 2;`   |
| bench-op-sub          | 29      | `g = g - 1;`   |

Findings:
- `++g;` is the cheapest add (21). `+= 1` and `g = g + 1` tie at 25 — the compiler
  does NOT specialize compound assignment. `g++;` is most expensive at 28.
  → **Optimizer:** `x = x + 1;` (or `x += 1;` or `x++;` when discarded) → `++x;`
  saves 4–7 bytes.
- No constant folding: `g + 0`, `g * 1`, `g * 0` all cost 25. Folded forms would save
  6–7 bytes each.
- `!g` (22) is 4 bytes cheaper than `(g == 0)` (26). Prefer logical-not in boolean
  contexts.
- Subtract (29) is 4 bytes more than add (25); divide (29) tied with subtract. No
  sub-immediate or div-immediate specialization — the constant is loaded separately.

---

### Round 8: Operator Cost, Part 2 (bench-op, round 2)

| Variant                             | Per-rep | Statement              |
|-------------------------------------|---------|------------------------|
| bench-op-negate                     | 20      | `g = -g;`              |
| bench-op-add-neg                    | 26      | `g = g + -1;`          |
| bench-op-add-self                   | 26      | `g = g + g;`           |
| bench-op-and-zero                   | 25      | `g = g & 0;`           |
| bench-op-or-zero                    | 25      | `g = g \| 0;`           |
| bench-op-shl-one                    | 29      | `g = g << 1;`          |
| bench-op-shl-zero                   | 29      | `g = g << 0;`          |
| bench-op-shr-one                    | 29      | `g = g >> 1;`          |
| bench-op-and-bool                   | 34      | `g = g && 1;`          |
| bench-op-if-not (`if (!g)`)         | 32      | `if (!g) g = 0;`       |
| bench-op-if-eq-zero (`if (g == 0)`) | 36      | `if (g == 0) g = 0;`   |
| bench-op-if-truthy-neq (`if (g != 0)`) | 39   | `if (g != 0) g = 0;`   |
| bench-flow-if-then (`if (g)`)       | 29      | `if (g) g = 0;`        |

**If-form equivalence (major optimizer wins)**

- `if (g)` = 29 vs `if (g != 0)` = 39 (+10 bytes). → Replace `if (x != 0)` with
  `if (x)`, saves 10 bytes.
- `if (!g)` = 32 vs `if (g == 0)` = 36 (+4 bytes). → Replace `if (x == 0)` with
  `if (!x)`, saves 4 bytes.

**`x * 2` strength reduction is storage-class dependent**

- `g * 2` (global) = 25; `g + g` (global) = 26. Do **not** replace for global x.
- `g << 1` = 29 — never apply this shift rewrite.
- For LOCAL x, see Round 14 for measured data.

**Sub vs add-negative**

- `g - 1` = 29; `g + -1` = 26.
- → **Optimizer:** `x - C` → `x + (-C)` saves 3 bytes per occurrence.

**No constant folding for bitwise identities**

- `g & 0` = 25 (folded: `g = 0;` = 18, save 7)
- `g | 0` = 25 (folded: `g = g;` ~19, save 6)
- `g << 0` = 29 (folded: `g = g;` ~19, save 10)

**Short-circuit overhead**

- `g && 1` = 34 (+9 over `g + 1`). The branch and conditional eval are expensive.

**Cumulative optimizer transformations validated (after rounds 1–8)**

| Pattern              | Rewrite to         | Bytes saved/use |
|----------------------|--------------------|-----------------|
| `x = x + 1;`         | `++x;`             | 4               |
| `x++;` (discarded)   | `++x;`             | 7               |
| `x + 0` in assign    | `x` (fold)         | 6–7             |
| `x * 1` in assign    | `x` (fold)         | 6               |
| `x * 0` in assign    | `0` (fold)         | 7               |
| `x & 0` in assign    | `0` (fold)         | 7               |
| `x \| 0` in assign   | `x` (fold)         | 6               |
| `x << 0` in assign   | `x` (fold)         | 10              |
| `x - C` (const C)    | `x + (-C)` (fold)  | 3               |
| `x == 0` in expr     | `!x`               | 4               |
| `if (x != 0)`        | `if (x)`           | 10              |
| `if (x == 0)`        | `if (!x)`          | 4               |

---

### Round 9: Constant Folding (bench-fold)

| Variant                  | Per-rep | Statement           |
|--------------------------|---------|---------------------|
| bench-fold-cast-int      | 19      | `g = (integer)g;`   |
| bench-fold-self-assign   | 19      | `g = g;`            |
| bench-fold-neg-neg       | 20      | `g = -(-1);`        |
| bench-fold-const-add     | 24      | `g = 1 + 1;`        |
| bench-fold-const-mul     | 24      | `g = 2 * 3;`        |
| bench-fold-not-not       | 25      | `g = !!g;`          |
| bench-fold-if-false      | 28      | `if (0) g = 0;`     |
| bench-fold-if-true       | 28      | `if (1) g = 0;`     |
| bench-fold-const-mixed   | 30      | `g = 1 + 2 * 3;`    |
| bench-fold-add-sub-id    | 35      | `g = g + 1 - 1;`    |
| bench-fold-str-concat    | ??      | `s = "a" + "b";` *(not reported)* |

The compiler does **one** folding step (no-op cast) and almost nothing else.
`g = (integer)g;` (19) compiles identically to `g = g;` (19). Every other tested fold
is NOT performed — each is an optimizer target.

**Optimizer targets validated this round**

| Pattern            | Current | Folded          | Bytes saved |
|--------------------|---------|-----------------|-------------|
| `g = g;`           | 19      | 0 (eliminated)  | 19          |
| `g = 1 + 1;`       | 24      | 18 (= `g = 2;`) | 6           |
| `g = 2 * 3;`       | 24      | 18 (= `g = 6;`) | 6           |
| `g = 1 + 2 * 3;`   | 30      | 18 (= `g = 7;`) | 12          |
| `g = g + 1 - 1;`   | 35      | 0 (= g) or 19   | 35 (or 16)  |
| `if (1) g = 0;`    | 28      | 18 (body)       | 10          |
| `if (0) g = 0;`    | 28      | 0 (eliminated)  | 28          |
| `g = -(-1);`       | 20      | 18 (= `g = 1;`) | 2           |

Observations:
- "Statements after return are not elided" extends to `if (0)`: the body of an
  unreachable branch is still emitted in full. Eliminating dead `if (0)` blocks is a
  28-byte-per-occurrence win.
- `g = !!g;` (25) = 3 bytes more than `g = !g;` (22). The outer `!` is NOT folded in
  assignment context. In a boolean context `if (!!x)` should fold to `if (x)`.
- `g = -(-1);` (20) is identical to `g = -g;` (20) — the literal -1 followed by
  negate. Folded to `g = 1;` it would be 18.

---

### Round 10: String and List Operations (bench-str)

| Variant                   | Per-rep | Statement                     |
|---------------------------|---------|-------------------------------|
| bench-str-cast-int        | 24      | `s = (string)g;`              |
| bench-str-concat-lit      | 28      | `s = "a" + "b";`              |
| bench-str-concat-var      | 29      | `s = s + "x";`                |
| bench-str-list-lit        | 33      | `lst = [1];`                  |
| bench-str-list-append     | 44      | `lst = lst + [1];`            |
| bench-str-len             | 58      | `g = llStringLength(s);`      |
| bench-str-list-len        | 58      | `g = llGetListLength(lst);`   |
| bench-str-list-elem-int   | 64      | `g = llList2Integer(lst, 0);` |
| bench-str-list-elem-str   | 64      | `s = llList2String(lst, 0);`  |
| bench-str-substr          | 68      | `s = llGetSubString(s, 0, 1);`|

**Call-shape equivalence (validates the call model)**

- `llStringLength(s)` (58) == `llGetListLength(lst)` (58). Same call shape gives
  identical cost. Return type does not matter.
- `llList2Integer(lst, 0)` (64) == `llList2String(lst, 0)` (64). Same with 2 args.

**String operations**

- String literal concat is **not** folded: `s = "a" + "b";` (28) does not compile to
  `s = "ab";`. The runtime concat runs on every execution.
  → **Optimizer:** `lit + lit` → `lit` saves bytes per occurrence.
- Adding a second arg costs +6 (58 → 64); a third arg costs only +4 (64 → 68). Per-arg
  cost is not perfectly linear — later args appear slightly cheaper.

**Optimizer targets from this round**

| Pattern           | Current | Folded          | Saving |
|-------------------|---------|-----------------|--------|
| `s = "a" + "b";`  | 28      | `s = "ab";` (~24–25) | 3–5 |

---

### Round 11: Cross-Event Variable Scope (bench-scope)

Multi-baseline series: each script reports `llGetUsedMemory()` directly. Uses spread
across event handlers (state_entry + touch_start, +listen, +timer, +collision_start
as N grows).

| Variant              | Total memory | Delta from base |
|----------------------|--------------|-----------------|
| bench-scope-base     | 3364         | —               |
| bench-scope-inline-1 | 4388         | +1024 (2 chunks)|
| bench-scope-inline-2 | 4900         | +1536 (3 chunks)|
| bench-scope-inline-4 | 5924         | +2560 (5 chunks)|
| bench-scope-global-1 | 4396         | +1032 (= +1024 + 8)|
| bench-scope-global-2 | 4908         | +1544 (= +1536 + 8)|
| bench-scope-global-4 | 5932         | +2568 (= +2560 + 8)|

Findings:
- The **first** added event handler past `state_entry` costs +1024 bytes (2 chunks).
  Subsequent handlers cost +512 each (1 chunk). Adding any non-state_entry handler
  triggers a one-time +512 of infrastructure (event-dispatch table), on top of the
  per-handler +512.
- Inline-N and global-N differ by exactly +8 bytes at every N (just the marginal
  storage cost of declaring `key g_own;`).
- The expected per-use code-size saving (52 inline vs 19 cached = 33 bytes/use) is
  **invisible** here because chunk allocation absorbs it.
- For cross-event sharing: caching in a global is "free" at `llGetUsedMemory()`
  granularity (+8 bytes marginal) AND gives the consistency guarantee.

Implications for the optimizer:
- Per-statement savings accumulate, but a single small saving will NOT shrink
  `llGetUsedMemory()`. Visible wins require ~512 bytes of cumulative savings.
- For cross-event scope: prefer caching in a global when sharing a value across
  handlers. Essentially free in script memory AND gives functional benefits.

---

### Round 12: Loop Unrolling (bench-unroll)

All 9 variants reported the same memory: 3884 bytes (a negative result that sharpens
the chunk-allocation model).

| Variant             | Total memory | Notes                   |
|---------------------|--------------|-------------------------|
| bench-unroll-base   | 3884         | empty probe             |
| bench-unroll-flat-N1| 3884         | 1 copy of `g = 0;`      |
| bench-unroll-flat-N2| 3884         | 2 copies (+18 of code)  |
| bench-unroll-flat-N3| 3884         | 3 copies                |
| bench-unroll-flat-N4| 3884         | 4 copies                |
| bench-unroll-flat-N5| 3884         | 5 copies (+90 of code)  |
| bench-unroll-flat-N6| 3884         | 6 copies                |
| bench-unroll-flat-N8| 3884         | 8 copies (+144 of code) |
| bench-unroll-loop   | 3884         | for loop + body (+105)  |

Findings:
- Up to ~144 bytes of added code in `probe()` ALL fits within chunk slack. The
  byte-level break-even between flat-N and loop (predicted at N=5.8) is **invisible**
  at chunk granularity.
- To see loop-unrolling tradeoffs in actual script memory, cumulative code-size delta
  must cross a 512-byte chunk boundary. For an 18-byte body, that requires ~28+
  unrolled copies.
- Chunk slack acts as a "free zone" of ~500 bytes per script. Code-size optimizations
  only pay off in visible memory when they sum across the script to a chunk boundary.

**Methodology note — multi-baseline scripts and string lengths**

- LSL stores strings as UTF-16: 2 bytes per source character.
- In paired baseline/N512 tests, both halves share identical strings, so string cost
  cancels in the diff. Safe.
- In multi-baseline tests where each script embeds its own name, name-length variation
  contaminates the measurement (+2 bytes per character). For multi-baseline rounds: use
  a single fixed-length identifier across all scripts, or omit the name and rely on
  run order.

---

### Round 13: Linkset Data Calls (bench-lsd)

| Variant                     | Per-rep | Statement                           |
|-----------------------------|---------|-------------------------------------|
| bench-lsd-reset             | 30      | `llLinksetDataReset();`             |
| bench-lsd-delete-discarded  | 43      | `llLinksetDataDelete("k");`         |
| bench-lsd-write-discarded   | 48      | `llLinksetDataWrite("k", "v");`     |
| bench-lsd-available         | 52      | `g = llLinksetDataAvailable();`     |
| bench-lsd-delete-captured   | 57      | `g = llLinksetDataDelete("k");`     |
| bench-lsd-read              | 57      | `s = llLinksetDataRead("k");`       |
| bench-lsd-write-captured    | 62      | `g = llLinksetDataWrite("k", "v");` |

Every probe matched the call-cost model exactly:

    cost = base_builtin (~31) + per_arg + return_handling

where per_string_arg (short literal) = 5, per_int_arg = 5–6,
return discarded = +7, return captured to global = +21.

Each prediction within 1 byte of measured.

Findings:
- Return **type** is irrelevant for captured calls: `llLinksetDataRead` returning
  string (57) costs the same as `llLinksetDataDelete` returning int (57).
- Discard → capture costs exactly +14 bytes (the global store cost).
- LSD calls are 30–62 bytes — comparable to any other builtin.

**LSD vs global storage tradeoff**

| Metric                                    | Value   |
|-------------------------------------------|---------|
| Per-access cost, LSD read                 | 57 bytes|
| Per-access cost, global read              | 19 bytes|
| Saving per use by caching LSD in global   | 38 bytes|
| One-time cost of global decl + initial capture | ~61 bytes |
| Break-even (N uses)                       | N = 1.6 → cache after 2+ reads |

When to use LSD vs globals:
- **Use LSD when:** data must survive script reset, is shared across scripts in the
  linkset, or is too large for the 64 KB script budget.
- **Use globals when:** data only needs to live during the current script run, or is
  accessed frequently (>1 time per state).

---

### Round 13b: Gap-Fill Operators (bench-gap)

| Variant                  | Per-rep | Statement                |
|--------------------------|---------|--------------------------|
| bench-gap-string-noop    | 19      | `s = (string)s;`         |
| bench-gap-bit-not        | 20      | `g = ~g;`                |
| bench-gap-large-const    | 25      | `g = g + 1000;`          |
| bench-gap-huge-const     | 25      | `g = g + 1000000;`       |
| bench-gap-self-and       | 26      | `g = g & g;`             |
| bench-gap-self-or        | 26      | `g = g \| g;`             |
| bench-gap-int-cast-round | 29      | `g = (integer)((string)g);` |
| bench-gap-modulo         | 29      | `g = g % 2;`             |
| bench-gap-sub-compound   | 29      | `g -= 1;`                |
| bench-gap-self-sub       | 30      | `g = g - g;`             |
| bench-gap-if-double-not  | 35      | `if (!!g) g = 0;`        |

**`g` here is `integer g;`, and the type is load-bearing.** Re-measured live 2026-08-03,
`bench-gap-int-cast-round` is **29**, confirming this table
(`autobench --globals x --statement 'x = (integer)((string)x);'` → `Size: 29 ±0`,
`COUNT=512`, the same divisor these probes use). The same statement on a **float**
measures **30** — the round trip is then float→string→integer→float and costs one byte
more. An audit reported 30 against this row; it had run `autobench --globals g`, whose
`mkVar` types any name beginning `f` or `g` as a float. Quote these figures with the
declaration attached.

**Compiler features confirmed already in place**

- Integer literal magnitude is free: `g + 1` (25) == `g + 1000` (25) == `g + 1000000`
  (25). NOT an optimizer target.
- Same-type cast is a no-op: `(string)s` when s is string = 19 (same as `g = g;`).
  Also true for integers: `g = (integer)g;` on an `integer g` measures 19, byte-identical
  to `g = g;` (live 2026-08-03, `19 ±0`). A same-type cast costs nothing in either.

**New optimizer targets validated**

| Pattern                | Current | Folded                     | Saving |
|------------------------|---------|----------------------------|--------|
| `(integer)((string)g)` | 29      | `g` (= `g = g;` = 19)      | 10     |
| `g & g`                | 26      | `g`                        | 7      |
| `g \| g`               | 26      | `g`                        | 7      |
| `g - g`                | 30      | `0` (= `g = 0;` = 18)      | 12     |
| `g % 2`                | 29      | `g & 1` (= 25) *(non-neg)* | 4      |
| `if (!!x) ...`         | 35      | `if (x) ...` (= 29)        | 6      |

The `(integer)((string)g)` row folds all the way to bare `g`, and 19 is right for it:
with `integer g`, both `g = g;` and the half-folded `g = (integer)g;` measure 19, so the
redundant integer cast is free and folding it away is worth nothing on its own — the 10
bytes are all in dropping the `(string)`. Do not read 19 as a float figure: `float g;
g = (integer)g;` measures **25**, and there the cast is not redundant at all but a real
truncation toward zero, in line with Round 13c's float→int cast at 24. (Live 2026-08-03:
`19 ±0` integer, `25 ±0` float.)

Compound assignment confirmed equivalent to explicit:
- `g += 1` (25) == `g = g + 1` (25)
- `g -= 1` (29) == `g = g - 1` (29)

`~g` and `-g` are both 20 bytes but mean different things (`~x = -x-1` in two's
complement). Not interchangeable in general.

---

### Round 13c: Float Operations (bench-float)

| Variant               | Per-rep | Statement         | Int equiv | Delta |
|-----------------------|---------|-------------------|-----------|-------|
| bench-float-read      | 19      | `sink = g;`       | 19        | 0     |
| bench-float-from-int  | 20      | `g = (float)i;`   | —         | —     |
| bench-float-write-lit | 22      | `g = 1.0;`        | 18        | +4    |
| bench-float-to-int    | 24      | `i = (integer)g;` | —         | —     |
| bench-float-add       | 29      | `g = g + 1.0;`    | 25        | +4    |
| bench-float-mul       | 29      | `g = g * 2.0;`    | 25        | +4    |
| bench-float-eq-zero   | 30      | `i = (g == 0.0);` | 26        | +4    |
| bench-float-div       | 33      | `g = g / 2.0;`    | 29        | +4    |
| bench-float-sub       | 33      | `g = g - 1.0;`    | 29        | +4    |
| bench-float-abs       | 58      | `g = llFabs(g);`  | —         | —     |

**Float tax: +4 bytes per operation** (vs int equivalent). Driven by the float-literal
load cost being +4 bytes over int-literal load (probably `ldc.r4` (5 bytes) vs
`ldc.i4.<small>` (1 byte)).

Read of a float global = 19, identical to int. **Type-independent read confirmed for
floats.**

**Cast costs**

| Cast                      | Cost | Notes                           |
|---------------------------|------|---------------------------------|
| `(float)i` int→float      | 20   | +1 over no-op; nearly free      |
| `(integer)g` float→int    | 24   | +5 over no-op; real conversion  |

`llFabs(g)` (58) is identical to `llStringLength`, `llGetListLength`,
`llLinksetDataRead` — the call-cost model is type-agnostic on both arg and return for
the captured-to-global case.

**Type tax model (cumulative across all rounds)**

| Literal type  | Cost     | Notes                           |
|---------------|----------|---------------------------------|
| int           | ~1 byte  | same for small and large values |
| float         | ~5 bytes | int + 4                         |
| vector        | ~28 bytes| int + 27                        |

The tax is the **literal load**, not the storage class. Once a value is in a
register/slot, reads of it are type-independent (always 14 / 15 / 19 by storage).

---

### Round 14: x\*2 vs x+x vs x+x+x by Storage Class (bench-arith2)

**Question:** Is `x * 2` cheaper than `x + x` for all storage classes, or does the
answer depend on whether x is global vs local? And how does `x + x + x` compare?

Probe design: paired baseline/test. Each test repeats the statement 512 times.
`g_result` is always a global (write sink, cost constant across variants). `x` varies
by storage class:

- `global` — x is a global integer
- `local1` — x is the first (only) local in `probe()`, position 1 of 1–4
- `local5` — x is local #5; preceded by four dummy locals a, b, c, d

**Results**

| Probe                    | Per-rep | Statement                            |
|--------------------------|---------|--------------------------------------|
| bench-arith2-global-mul  | 25      | `g_result = x * 2;` (global x)       |
| bench-arith2-global-add  | 26      | `g_result = x + x;` (global x)       |
| bench-arith2-global-add3 | 33      | `g_result = x + x + x;` (global x)   |
| bench-arith2-local1-mul  | 20      | `g_result = x * 2;` (local-1-4 x)    |
| bench-arith2-local1-add  | 16      | `g_result = x + x;` (local-1-4 x)    |
| bench-arith2-local1-add3 | 18      | `g_result = x + x + x;` (local-1-4 x)|
| bench-arith2-local5-mul  | 21      | `g_result = x * 2;` (local-5+ x)     |
| bench-arith2-local5-add  | 18      | `g_result = x + x;` (local-5+ x)     |
| bench-arith2-local5-add3 | 21      | `g_result = x + x + x;` (local-5+ x) |

**Analysis — x+x vs x\*2**

The break-even comes from the cost of one extra read of x vs one integer literal load
(~1 byte). `x + x` reads x twice; `x * 2` reads x once and loads the literal 2.

| Storage class | x+x vs x*2                                               |
|---------------|----------------------------------------------------------|
| global        | add is 1 byte **worse** (extra global read = 1 more than lit) |
| local-of-1-4  | add is 4 bytes **better** (5 bytes saved on extra local read vs 1 byte for literal = net 4 saved) |
| local-of-5+   | add is 3 bytes **better** (4 bytes saved on extra local read vs 1 byte for literal = net 3 saved) |

**Analysis — x+x+x marginal cost per extra term**

Each additional `+ x` in the expression adds one read of x and one add operation.
The marginal cost of this (read + add) by storage class:

| Storage class | x+x+x vs x+x | Derivation              |
|---------------|:------------:|-------------------------|
| global        | +7 bytes     | global_read(2) + add(5) |
| local-of-1-4  | +2 bytes     | local1_read + add       |
| local-of-5+   | +3 bytes     | local5_read + add       |

(The absolute split between read cost and add cost is not independently observable
from these probes, but the sum is exact.)

**Crossover: x+x+x vs x\*2 by storage class**

| Storage class | x+x+x | x*2 | Winner         |
|---------------|------:|----:|----------------|
| global        |    33 |  25 | `x*2` by 8     |
| local-of-1-4  |    18 |  20 | `x+x+x` by 2   |
| local-of-5+   |    21 |  21 | **tied**       |

The local-5+ tie is exact: both forms cost 21 bytes. The global preference for `x*2`
grows stronger as the expression gets longer (each extra term costs 7 bytes for a
global read, vs 1 byte for the multiply's integer literal).

**Optimizer implications**

Apply `x * 2` → `x + x` **only when x is a local variable** (saves 4 bytes for
local-1-4, 3 bytes for local-5+). Skip or reverse when x is global.

For `x + x + x` vs `x * 3` (not yet measured), these results predict:
- For global x, `x * 3` is likely much cheaper (the pattern already favors multiply).
- For local x, `x + x + x` may be competitive or cheaper depending on multiply cost.

**Consistency check**

- global-mul = 25 matches bench-op-mul-by-2 = 25 (global g). ✓
- global-add = 26 matches bench-op-add-self = 26 (global g). ✓

---

### Round 15: Parallel Sub-Scope Slot Assignment (bench-par)

**Question:** Does the fast-slot window (slots 1–4 = 14 bytes/access) apply
independently to each parallel sub-scope, or is it a single budget for the whole
function frame?

**Probe structure:** A function with 3 outer integer locals (a, b, c = slots 1–3),
then N parallel sub-scopes each declaring one integer local. The measured statement
is `g_result = <local>;` (read local, write global), repeated 512 times in the
sub-scope under test.

#### Results

| Probe          | Structure                                     | RESULT     |
|----------------|-----------------------------------------------|-----------|
| bench-par-ref4 | 3 outer + 1 sub-scope, 512 reads of x         | 14.0 bytes |
| bench-par-ref5 | 4 outer + 1 sub-scope, 512 reads of x         | 15.0 bytes |
| bench-par-sub2 | 3 outer + 2 parallel sub-scopes, 512 reads in 2nd | 15.0 bytes |
| bench-par-sub3 | 3 outer + 3 parallel sub-scopes, 512 reads in 3rd | 15.0 bytes |

ref4 and ref5 are anchors (known: slot 4 = 14, slot 5 = 15). sub2 and sub3 are the
key measurements.

#### Findings

- The fast-slot budget is a **single pool for the entire function frame**. Sub-scope
  boundaries do not reset the slot counter.
- After 3 outer locals (slots 1–3), the first sub-scope's local takes slot 4 (fast).
  The second sub-scope's local takes slot 5 (slow), paying +1 byte per access.
- **No slot reuse.** Even though sub-scope 1's variable and sub-scope 2's variable are
  never live simultaneously, LSL/Mono assigns them distinct sequential slots. The
  compiler does not perform liveness analysis or dead-slot recycling.

#### Optimizer implication

Restructuring locals into parallel sub-scopes does not extend the fast-slot window.
To maximize fast-slot benefit, keep the total local count across all scopes within
a function to 4 or fewer. The 5th local and beyond each cost 15 bytes per access
regardless of how the code is structured.

---

### Round 16: Function Frame Pre-Allocation for Unexecuted Branches (bench-frame)

**Question:** When a function is called, are locals in an unexecuted branch (the `else`
of `if (1)`) pre-allocated in the frame, or only allocated if that branch actually runs?

**Method:** Multi-baseline scripts. The function `test()` is called from `state_entry`.
It reports `llGetUsedMemory()` from *inside* the running function, after the if/else
block. Structure: `if (1) { scope1 } else { scope2 }`. Only scope1 runs. All variables
in both scopes are declared and assigned.

#### Results

| Script              | Memory  | Delta  | Notes                                    |
|---------------------|--------:|-------:|------------------------------------------|
| bench-frame-base    |   3876  |  —     | Empty branches; anchor                   |
| bench-frame-0001    |   3876  |    0   | 1 local in each scope                    |
| bench-frame-0129    |  11044  | +7168  | 1 in scope1, 129 in scope2 (else branch) |

All three probe names are 16 characters (equal length) to prevent UTF-16 string
contamination.

#### Findings

- `bench-frame-base` equals `bench-frame-0001` (both 3876). Adding one local to each
  scope with an assignment fits in existing chunk slack — zero visible cost.
- `bench-frame-0129` is 7168 bytes larger. The 128 extra locals in the **never-executed**
  else branch caused a 14-chunk increase.
- **Conclusion: YES, else-branch locals count.** LSL/Mono pre-allocates the entire
  function frame — all declared variable slots across all branches — at the moment the
  function is called. The frame does not grow or shrink dynamically as branches are taken.
- Per-extra-local cost: 7168 / 128 = **56 bytes** (combined static bytecode + runtime
  frame; this measurement cannot separate the two contributions).

#### Optimizer implication

Local variables in dead branches still consume frame memory. There is no way to declare
variables "for free" by putting them in an unexecuted else block. Every declared local
in any branch contributes to the function frame charged by `llGetUsedMemory()`. The
variable-reuse pass (`Plan-VariableReuse.md`) is therefore even more valuable: merging
two disjoint-range locals into one eliminates not just the declaration byte cost but also
the runtime frame slot for the eliminated variable.

---

### Round 17: Parameter Fast-Slot Interaction (bench-param-slot)

**Question:** Do function parameters consume fast slots (slots 1-4) for local variables?
If a function has K parameters, do locals start at slot K+1 (leaving 4-K fast slots),
or do locals have an independent 1-4 window?

**Probe:** `probe(integer p1, integer p2)` with 3 integer locals `a, b, c`.  Measured
read cost of `c` (the 3rd local, which would be slot 5 if params consumed fast slots,
slot 3 if independent).

| Probe             | Result   |
|-------------------|----------|
| bench-param-slot  | 14 bytes |

**Interpretation:** `c` costs 14 bytes (fast-slot rate), not 15 (slow-slot rate).
Parameters do **not** consume local fast slots.  Locals start at slot 1 regardless
of how many parameters the function has.

**Implication for ReorderDecls:** `fast_slots_available = 4` for all functions
unconditionally; parameter count is not subtracted from the fast-slot budget.

### Round 18: Function Definition Cost Model (autobench + lslcomp validation)

**Question:** What is the exact per-function `llGetUsedMemory()` cost (the cost of
keeping a user function defined), and how do parameters and locals contribute?
This drives the auto-inline break-even formula in `script/cilcost.go`.

**Methodology:** Unlike the paired-baseline rounds above, this round used
`autobench` (per-copy memory of one top-level function) for RuntimeBytes and the
real Linden compiler (`lslcomp` + monodis, in `~/lsl/lslcomp/`) for the
CIL CodeSize.  Function name was `f_000` (5 chars) so the name-length term is held
constant.

**Cost model (all terms validated):**

```
RuntimeBytes = 16 + len(Name) + BodySize + N_params*6
             + (HasCalls ? 297 + sum(localMig[type]) + sum(paramMig[type]) : 0)
BodySize     = (12 + CodeSize + 3) & ^3      // fat header + code, 4-aligned
```

Per-type migration cost (applies to BOTH locals and params, only when HasCalls):
int 37, float 40, string 36, key 40, vector 40, rotation 40, list 36.

**RuntimeBytes measurements (autobench, name = f_000):**

| Probe                          | Bytes | Note                                  |
|--------------------------------|------:|---------------------------------------|
| `f(){}`                        |    37 | empty: 16 + 5 + 16 (BodySize)         |
| `f(){integer x; x=2;}`         |    45 | no call, no migration                 |
| `f(){llDie();}`                |   336 | one call: + 297 migration base        |
| `f(){integer x; ...llDie();}`  |   384 | + int local migration (~37)           |
| `f(){float x; ...llDie();}`    |   400 | + float local (~40)                   |
| `f(){string x; ...llDie();}`   |   392 | + string local (~36)                  |
| `f(){list x; ...llDie();}`     |   392 | + list local (~36)                    |
| `f(){vector x; ...llDie();}`   |   448 | + vector local (~40, + larger body)   |

**Parameter cost (the key result -- params are UNIFORM, no slot break):**

No-call, empty body, N int params (exact, +-0): 37, 43, 49, 55, 61, 67, 73 for
N=0..6, and 85 at N=8 -- a flat **+6 per parameter** (the PE Param table row), no
break at the 5th.

With a call, N int params: 336, 384, 416, 464, 512, 544, 592 for N=0..6 -- a flat
**~+43 per parameter** (6 PE row + ~37 migration, the same per-type rate as a
local), again no break at the 5th.  An int param and a string param with a call
both measure 384 at N=1, so param migration is type-keyed exactly like locals.

**Access cost by position (lslcomp CodeSize):** reading a parameter at positions
1 through 6 all cost the same 8 bytes -- the Linden compiler emits a 2-byte
`ldarg.s N` for EVERY parameter and never the 1-byte `ldarg.1/2/3` short forms, so
parameter access is position-independent.  By contrast, reading the 1st vs 5th
LOCAL is 20 vs 21 bytes: the 1-byte `ldloc.0-3` -> 2-byte `ldloc.s` boundary is real.

**Conclusion:** the "first 4 cheap, 5th+ +1 byte" register/heap boundary is a
LOCAL-variable effect only.  Parameters are uniform in every dimension: flat
2-byte access regardless of position, flat +6 PE row, and flat per-type migration
with no 5th-slot break.

**Implication for cilcost.go:** locals use `loadBySlot`/`storeBySlot` (1 byte for
slots 0-3, 2 for 4+); params use a flat 2-byte load and contribute migration the
same as locals when HasCalls.  The estimator matches autobench within the
measurement margin and lslcomp byte-exactly.

---

### Round `bench-ret-`: does a USER call's return value take a migratable slot?  (2026-08-13)

**No.  Zero bytes, byte-exact.**  The term C60 measured is real for a BUILT-IN
callee and does not exist for a user function.

Four multi-baseline scripts, 96 destination methods each, absolute
`llGetUsedMemory`.  `f0()`/`f1()` are textually identical but for the return
type, so the callee difference is a constant rather than an x96 term:

    bench-ret-v1  37668   96 methods, one void user call each
    bench-ret-v2  41764   two void user calls
    bench-ret-i1  38692   one int-returning user call, result discarded
    bench-ret-i2  43812   two
    bench-ret-f1  38692   float, one          (empty-script reference: 3364)
    bench-ret-f2  43812   float, two

The per-call cost cancels, which is the point of the four-script shape -- the
obvious "one call versus no call" probe is circular, since it needs the very cost
model under test to subtract the call:

    D = (i1-v1) - [(i2-i1) - (v2-v1)] = 1024 - (5120-4096) = 0
      = 0.0 bytes per method.  Predicted if real: 96 x 37 = 3552.

Every reading is `292 + 512k`; deltas are exact multiples of 512.

**Cross-check on a second instrument** (`autobench`, byte-exact per copy), which
agreed with the multi-baseline where they overlap:

    f0();f0();  398      f1();f1();  422      f0();f1();  410  <- exact average
    f1();f3();  418  <- likewise (int + string)

A per-method term would have put the mixed shapes ABOVE the average.

**Positive control**: adding `integer x` costs +45 (443 vs 398) on the same rig,
so it resolves a 37-45 byte slot cleanly.  The null is not insensitivity.

**And the law is not "per distinct return type" even for built-ins.**  A second
distinct type adds ~21, not ~40 (C60's own `ik` row shows the same halving: 408
measured against the 432 its fit predicts).  Not per distinct callee either --
`llGetFreeMemory` + `llGetUsedMemory` = 0.  And user-int + builtin-int, the SAME
type, costs +20.5, which no per-return-type rule can produce.  Something real is
keyed on the MIX of call classes; it is not the term the model charges.

> **The last sentence and the +20.5 are WRONG** -- corrected by the `bench-mix-`
> round below, 2026-08-13.  No probe of that shape was ever run; the number is
> the measured cost of a second distinct BUILT-IN return type, attached to the
> wrong shape.  Measured directly, the two call classes are purely ADDITIVE and
> there is no mix term.  The "a second distinct type adds ~21, not ~40" half is
> right and is the real (and still unexplained) effect.

Consequence: C81's two credits were reverted on this measurement, and the
forward charge is filed as C87.  See `Documentation/CILCostModel.md`.

---

### Round `bench-slot-`: the same question on the 51-shape rig  (2026-08-13)

**Same answer, second rig, and this one is the rig the cost model's acceptance
table is built on.**  `bench-ret-` above answered C87 with 96 destination methods
and a four-script cancellation.  This round asks it again in the shape
`script/cilcost_spill_test.go` uses -- 100 copies of an UNCALLED `fNN() { body }`
-- so the answer lands directly in that table, which had no value-returning user
call in it at all (its only user helpers, `g_0`/`g_1`, are void).

`bench-slot-b0` is the same script with the copies removed, so the helper
functions' own cost cancels instead of being spread over N.  That is an
improvement on the 2026-08-06 rows, whose `g_0`/`g_1` were never subtracted and
which consequently sit a few bytes high.  Resolution 512/100 = 5.12 per copy.

    absolute llGetUsedMemory      per copy, minus b0
    b0  4388  (baseline)
    bv 37668  llDie();                       332.8    built-in, void
    bi 42788  llGetFreeMemory();             384.0    built-in, int-returning
    uv 39716  u_void(1);                     353.3    user, void
    ui 41252  u_int(1);                      368.6    user, int-returning
    uf 41252  u_float(1);                    368.6    user, float-returning
    vL 44324  integer a; u_void(1);          399.4    positive control

The round in four numbers:

    built-in, void -> int-returning   +51.2   the return (~10) AND a temp (~40)
    USER,     void -> int-returning   +15.4   the return (~13) and nothing else
    USER,     void -> float           +15.4   identical to the byte
    one integer local, same method    +46.1   the rig DOES resolve a slot

`u_int`, `u_float` and `u_void` are the same body but for the return type, so a
shape's only variable is whether the user call brings a value back.

Against these six shapes the model as C60 left it read `ret_ui` **+36.4** and
`ret_uf` **+39.4** high -- one temp slot each, to within two bytes -- and every
other row to within 6.4.  C87's corrected model reads -0.6 on both.  All six are
now rows of `spillCases`, with the three deltas above pinned in `deltaCases`.

---

### Round `bench-mix-` / `bench-mix2-` / `bench-mix4-`: call CLASS x return TYPE x call COUNT  (2026-08-13)

**The return temp is FLAT -- the same slot whatever the type -- and the call
classes are purely additive.**  The C87 rig unchanged: 100 uncalled copies of
`f00`, baselined against the same script with the copies removed, so 5.12 bytes
per copy and the helpers cancel.  57 scripts over four sub-rounds (one at 90
copies, for the 4-type shape, which at 100 would sit at the 64 KB heap cap).
The baseline read 4388 in every round, and three shapes repeated across rounds
came back byte-identical (46372 / 48932 / 57636).

Absolute `llGetUsedMemory`, then per copy over the 4388 baseline:

    CALL COUNT at one type
      llDie();          x1 38180  x2 40740  x3 43812            337.92 363.52 394.24
      llGetFreeMemory() x1 42788  x2 46372  x3 50468  x4 54052  384.00 419.84 460.80 496.64
                        x5 58148                                537.60
      u_void(1);        x1 40228  x2 45348  x3 50468            358.40 409.60 460.80
      u_int(1);         x1 41252  x2 47396  x3 54052  x4 60196  368.64 430.08 496.64 558.08

    RETURN TYPE, one call each and two calls each
      llGetFreeMemory 42788 46372     llGetOwner      42788 46372
      llGetObjectName 42788 46372     llGetTime       42788 46372
      u_int 41252  u_key 41252  u_float 41252  u_str 40740  u_key x2 47396

    DISTINCT TYPES (built-in)
      2 types  int+key 48932  key+str 48932  key+flt 48932
               int+str 48420  int+flt 48420  str+flt 48420
      2 types at 3/4/5 calls   52516 / 56100 / 60196
      3 types  int+key+str 57636   key+str+flt 57636   at 4 calls 61732
      4 types  59172 at 90 copies = 608.71/copy   (C60's t4 read 608)
      2 distinct CALLEES one type  llGetFreeMemory+llGetUsedMemory 46372 = two of one

    CLASS MIX, same return type
      builtin-int + user-int          49444   450.56
      2 builtin-int + user-int        53028   486.40
      builtin-int + 2 user-int        55588   512.00

    LOCAL slots on a void-call method, same round
      1 int 42276  2 int 44836  3 int 49956  4 int 53540
      1 key 43300  int+key 45348  int+key+str 50980

**The fit.**  Method base 308.9; void built-in call 28.2; value-returning
built-in call 38.4 (so the return is 10.2, `cilBuiltinCallRet` to the byte);
user void call 51.2; user value call 63.5 (return 12.3, against
`cilUserCallRet` = 13).  Beyond that the first value-returning built-in call
carries 35.8 -- the migratable temp.

**Type-independent.**  Four return types, two call counts, eight readings, four
distinct values, all identical.  A LOCAL is not: one int local is +40.96 over
`llDie();` and one key local +51.20.  So the temp is not priced by the local
table, and `cilcost.go` now charges `cilRetTempCost = 36` (C88).

**Additive across classes.**  450.56 / 486.40 / 512.00 against 446.50 / 484.90 /
509.99 predicted from the single-class coefficients -- within one resolution unit
at three splits.  There is no mix term.  User calls carry no per-type term
either: `u_int(1); u_key(1);` = `u_key(1); u_key(1);` = `u_int(1);` twice.

**Count is distinct types only.**  Two types cost the same at 2, 3, 4 and 5
calls.  Two different int-returning built-ins cost exactly two calls of one.

**Host-independence control, and the repeat.**  This rig reads an ABSOLUTE
`llGetUsedMemory` and takes its baseline from a SEPARATE script, so it only works
if the reading belongs to the script and not to the object it runs in.  Twelve
shapes -- the baseline, the count series, both 2-type shapes and the whole local
series, i.e. everything the analysis leans on -- were re-run twice more: once on
`mge` again and once on `qi`, a different avatar holding a different group of
objects, the two concurrently.  **All three runs agree on all twelve, byte for
byte.**  So the reading is a property of the script, the multi-baseline design is
sound, and the n=2 dip below is not run-to-run noise: `bik` 48932, `bis` 48420
and the two-local `44836` each reproduced three times.

(Capacity on the box as configured is 2 concurrent runs, not 9: `slsh auto`
reports 6 objects worn on `mge` and 4 on `qi` -- one group of four each -- and 0
on `guardian`.  `auto -n 12` per avatar is what buys the other seven.)

**Still unexplained: the k-th migratable slot is not a constant.**  Increments,
each a difference of two readings in one round:

    return temps  1st ~36    2nd  20.5   3rd  51.2-56.3   4th  35.3
    plain locals  1st 40.96  2nd  25.6   3rd  51.2        4th  35.8

A constant per-slot cost is ruled out even after chunk quantisation: the 1st,
3rd and 4th int locals need 37.6-39.7 bytes per slot and the 2nd admits at most
35.8.  36 per distinct type reproduces n=1, n=3 and n=4 to within 2.2 bytes and
misses n=2 by 12-17.  The SAME dip, same place and size, appears in plain
locals, so it is a migration-frame property and not a return-temp one; it is
left unmodelled and wants its own round (locals by type at counts 1-6).

---

### Round `bench-kth-`: the k-th migratable slot  (2026-08-14)

**Locals, parameters and built-in return temps are ONE pool of migratable slots,
and a frame holding exactly two of them costs 16 bytes less than those two slots
do.**  That is the whole of the "dip at two" the previous round left open, and it
is the same 16 in every carrier and every mixture of them.

**Why this round needed a new instrument.**  The dip is 16 bytes and the previous
rig resolved 5.1, so the increments in dispute (20.5 against 51.2) were three
quantisation units apart and any number of laws fitted.  So: a VERNIER.  A script
of N uncalled copies of `f00` uses exactly `C + N*L`; hold N FIXED and replace m
of the copies of shape A with shape B, and the reading is a monotone staircase in
m whose step SPACING is `512/d`.  The spacing measures d and depends on neither C,
nor N, nor what A costs, nor where the chunk boundaries fall.  Two bisections
locate the first and last step; with j crossings between them
`512j/(span+1) < d < 512j/(span-1)`, under a byte wide over a 100-copy span.
Generator and analysis: `kthv.py` (three rounds of quantities; `kthv.py` alone
re-derives every figure here from the log, `kthv.py run ROUND` re-measures one in
world).  The straight readings come from `gen-kth.py` + `run-kth.sh` and are
bounded by `an-kth.py`.  Every reading of the round is in `kth-readings.txt`.

**Anchor on the SECOND step, not the first.**  Where B calls a built-in A does
not, the first copy of B also pays a one-time script-level cost for that callee,
so the crossing straddling m=0 -> m=1 is off the affine part of the line.  This
bit: first-anchored, the k=2 return temp read 23.0-23.5 at 100 copies against
21.9-22.3 at 125 -- a flat contradiction between two rigs.  Re-anchored on the
second step, both read 22.  The locals repeats, whose A and B call the same
built-in, reproduced to the byte either way (25 at 112 and 135 copies; 53 at 98
and 120; 30 at 105 and 130).

**Marginal cost of the k-th slot** (bytes; two values where the bound spans two
integers):

    k                1    2    3    4     5    6     7      8      9   10
    integer local   41   25   53   37    37   41    37    37/38  36/37  41
    key local       54   30   66   46  50/51  46  50/51  45/46
    string local    45   29   57
    float local     49   33   61
    return temp     41   22   49   33    38  41/42  38

The first return temp is 41 by two routes: `llDie();`x2 -> `llGetFreeMemory();`x2
is 57 and x3 -> x3 is 65, so a value-returning built-in call is 8 dearer than a
void one and the first temp is 41; and directly, `llDie();` -> `llGetFreeMemory();`
is 49 = 8 + 41.

**A flat rate plus the body's 4-byte padding, and one exception.**  A declaration
adds an odd number of code bytes (one per `integer`, two per `key`) and `bodySize`
rounds to 4, so the +4 bump falls every 4th integer slot and every 2nd key one.
Exactly:

    integer   cum(k) = 37k + 4 + 4*ceil((k-1)/4)     k = 1 and 3..10
    key       cum(k) = 48k + 4 + 2*(k odd)           k = 1 and 3..8

reproduce every count to the byte, and k=2 lands 16 below both.  The integer
series was carried to TEN counts on purpose: "a dip at exactly two" is only worth
believing if the line continues, and it does.

**One pool, not three.**  The same `integer a1;` costs 41 in an empty frame, 21
beside a return temp, 53 beside a temp and a local, 25 in a method that has a
PARAMETER, and 21 after a key local.  A return temp costs 41 in an empty frame,
and 29 / 57 beside one / two locals (8 of each being the call).  Mixed types sum
and commute: `key`-then-`integer` and `integer`-then-`key` both total 75 over
`llDie();`, and both read 40740 at 90 copies.

**A CONSUMED return value takes ONE slot** -- C60 charged one and said so was
inferred.  Adding `integer z;` to `llOwnerSay((string)llGetOwner());` costs 25,
the second-slot price, so that frame held one slot; adding it to
`key k; llOwnerSay((string)llGetOwner());` costs 53, the third-slot price, so that
one held two.  Same 53 with the call hoisted into the local
(`key k = llGetOwner();`), and 21 for the discarded control.

**Host independence, and the third avatar.**  The maintainer's 12-objects-each
change gives 9 concurrent runs, and this round used them: 178 + ~600 scripts
across `mge`, `qi` and `guardian` in roughly even thirds.  C88 had checked two
avatars; `guardian` had none at the time, so it was spot-checked here -- two
shapes pinned with `automate -a` to each of the three read 54564 nine times out of
nine.  The `-a`-less runs are logged with the avatar they landed on in
`kth-readings.txt`.

**Baseline.**  3364 in every run of the round, and 292 + 512k holds for every one
of the ~800 readings.

---

### Rounds `bench-c90-` and `bench-c90v-`: a key is not a string  (2026-08-14)

C90 asked where the ~16-byte under-charge on `argCall`/`argVar`/`flat1`/`flat3`/
`uArg0Flat`/`uArg1Flat` comes from, on the description "a local beside a CONSUMED
built-in return".  Neither half of the description holds.

**Two of the six were a RIG ARTIFACT.**  `sl_bench/c90.py`, 28 shapes on the
C87/C88/C89 rig -- 100 uncalled copies of `f00` over a fixed preamble, baselined
against the same script with the copies removed (`b0` = 4900), so 5.12 bytes per
copy and the preamble cancels.  Every 2026-08-06 row that did NOT declare the
`g_0`/`g_1` helpers reproduced within 0.05 eight days later:

    argCall 455.68 (was 455.7)   argVar 455.68 (455.7)   flat1  445.44 (445.4)
    flat3   517.12 (517.1)       arg2Call 445.44 (445.4) arg2Flat 450.56 (450.6)
    nested1 419.84 (419.8)       void1  337.92 (337.9)   key1   389.12 (389.1)

Every row that DID declare them fell by one or two 5.12 quanta, because that
round subtracted a bare empty-driver 3364 and spread ~900 bytes of helper over
100 copies:

    uPlain 358.40 (was 368.6)  uArg0Call 455.68 (465.9)  uArg0Flat 460.80 (471.0)
    uArg1Call 512.00 (522.2)   uArg1Flat 465.92 (471.0)

`g_0(0);` and `u_void(1);` are the same shape and now read the same number.
`results.md` had already flagged the spreading; nobody had re-read the rows.

**The real family is the KEY TYPE.**  Same rig, one type changed at a time:

    key k; llDie();                              389.12   model 380   -9.1
    key k; llOwnerSay((string)k);                394.24   model 380  -14.2
    integer x; llOwnerSay((string)x);            384.00   model 377   -7.0
    key k = llGetOwner(); llDie();               435.20   model 436   +0.8
    integer x = llGetFreeMemory(); llOwnerSay(...) 445.44 model 437   -8.4
    integer x = 7; llOwnerSay(...)               389.12   model 381   -8.1
    integer x = u_int(1); llOwnerSay(...)        445.44   model 445   -0.4

The shape that fits C90's description most exactly -- a key local receiving a
consumed built-in return, never mind the rest -- was already right.

**The vernier round `bench-c90v-`** (`sl_bench/c90v.py`, C89's instrument, ten
quantities, every one bounded to a single integer):

    36  one more llOwnerSay((string)k);   k a key local
    36  one more llOwnerSay(k);           the same, cast omitted -- identical at every m
    36  one more llOwnerSay((string)x);   x an integer local
    36  one more llOwnerSay((string)f);   f a float local
    28  one more llOwnerSay(s);           s a string local
    28  one more llOwnerSay((string)s);   the same, cast written -- identical at every m
    32  one more bare llDie();
    54  the FIRST key slot                (C89's k1 = 54, reproduced on a fresh rig)
    34  a key local as the 2nd slot beside a consumed key temp
    34  a key local as the 2nd slot beside a read key local

So a key -> string conversion costs 8 exactly like an integer's or a float's, a
string -> string conversion costs nothing, and writing the cast or leaving it
implicit makes no difference to what SL emits.  And the key slot is 46 with a
2-byte declaration, not the model's 40 with a 6-byte one -- which summed right on
average and put the 4-byte padding bump in the wrong place.

**Avatars.**  All three, roughly evenly: `mge` 97, `qi` 73, `guardian` 42 over the
vernier and `mge` 14, `guardian` 10, `qi` 6 over the absolutes.  Baseline 3364 for
a bare script and 4900 with the preamble, in every run.
