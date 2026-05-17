**LSL-PyOptimizer performs a range of memory-focused optimizations (no runtime speed optimizations) targeted at Mono-compiled LSL scripts in Second Life.** It uses full syntactic analysis, constant evaluation, and code transformations. The tool also includes several syntax extensions (some disabled by default).

### Core Optimizations
These are the main memory-saving transformations:

- **Constant Folding and Expression Simplification** — Evaluates constant expressions at "compile" time (e.g., `llPow(llSin(40*DEG_TO_RAD), 2)` becomes a literal float). Simplifies arithmetic, boolean expressions, and some statements (e.g., `a+3+1` → `a+4`; `if (FALSE)` blocks removed; `if (TRUE)` else branches pruned; `if (llListFindList(...) != -1)` → `if (~llListFindList(...))`). Supports most LSL functions for folding.

- **Dead Code Removal (DCR)** — Removes unused global/local variables, functions, parameters, and unreachable code (e.g., after `return` or `jump`). Replaces read-only integer/string/key variables with their literal values. More precise than Firestorm's string-based optimizer.

- **Shrinking Identifiers (ShrinkNames)** — Mangling/shortening of global variables, functions, states, and parameters. Reuses short names (including some system keywords) for maximum savings. This can yield very significant memory reductions in large scripts but makes output nearly unreadable.

- **Floats to Integers** — Converts float constants to integers where possible (e.g., `llSetTimerEvent(0.0)` → `llSetTimerEvent(0)`), since integers are smaller in Mono bytecode and integer-to-float casts are cheap.

- **Signs in Numbers** — Wraps negative numbers with type casts and parentheses (e.g., `((float)-1.5)`) to avoid the extra byte cost of the unary minus sign in most contexts.

- **String Constant Concatenation/Folding** (off by default) — Joins adjacent string literals. Can be counterproductive if it duplicates long unique strings (Mono deduplicates identical strings), so it's disabled unless explicitly enabled.

Additional internal passes include expression/statement simplification, handling of specific LSL builtins via `fndata.txt`, and more aggressive constant propagation.

### Syntax Extensions (Not Strictly Optimizations)
These improve usability and can enable further optimizations when combined with the above:
- Extended global expressions (with constant folding).
- `break`/`continue` (including multi-level).
- Extended assignment operators (`&=`, `|=`, etc.).
- Key + string concatenation.
- C-style string juxtaposition (`"a" "b"`).
- Extended type casts.
- Duplicate labels/functions (for compatibility).
- `switch` statements (Firestorm-compatible, legacy).
- Lazy list syntax (`list[index]`).
- Manual function inlining (`inline` keyword).
- Preprocessor integration (`#pragma OPT`, `#line`, etc.).

### Optimizer Control Options
Run with `-O help` (or `--optimizer-options=help`) for the full toggleable list. Many are enabled by default (`+`). Key ones include:
- `ConstantFolding` / expression simplifications.
- `DeadCodeRemoval`.
- `ShrinkNames`.
- `FloatToInt`, `Signs`, `StringConcat` (off by default), etc.
- Extension toggles like `ExtendedGlobalExpr`, `BreakCont`, `Inline`, etc.
