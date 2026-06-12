# lslparse vs LSL-PyOptimizer: Feature Comparison

**lslparse** compiles eLSL (extended LSL) to standard LSL while applying an
optimizer.  **LSL-PyOptimizer** (https://github.com/Sei-Lisa/LSL-PyOptimizer)
optimizes existing standard LSL scripts written by hand or produced by another
tool.  The two programs overlap substantially in their optimizer cores but
differ sharply in their design goals and language coverage.

---

## 1. Design Philosophy

| Aspect                  | lslparse                                             | LSL-PyOptimizer                                      |
|-------------------------|------------------------------------------------------|------------------------------------------------------|
| Primary role            | Transpiler + optimizer (eLSL -> LSL)                 | Optimizer only (LSL -> optimized LSL)                |
| Input language          | eLSL (extended LSL superset)                         | Standard LSL (plus opt-in syntax extensions)         |
| Implementation language | Go                                                   | Python 2 / Python 3                                  |
| Preprocessor            | Built-in, no external tool needed                    | External (cpp / mcpp), invoked as subprocess         |
| Source preservation     | Embeds original eLSL source for round-trip re-import | Embeds original LSL in Firestorm header format       |
| Optimizer target        | Mono runtime (bytecode size)                         | Mono runtime only (explicitly not LSO or Luau)       |
| Platform support        | Second Life (Mono)                                   | Second Life (Mono)                                   |
| LSO support             | No                                                   | No (explicitly deprecated)                           |
| Luau support            | No                                                   | No (explicitly unsupported, will become obsolete)    |

---

## 2. Language Extensions

### 2.1 Extensions present in lslparse only

| Feature                             | Description                                                                                      |
|-------------------------------------|--------------------------------------------------------------------------------------------------|
| `$const` / `$enum`                  | Compile-time constants and auto-incrementing enumerations; substituted as literals at every use  |
| `$const ... ?= value`               | Conditional constant assignment; assigns only if the constant is not yet defined                 |
| `$int` type alias                   | `$int` is a shorthand for `integer`                                                              |
| Numeric literal separators          | Underscores allowed inside integer and float literals for readability: `1_000_000`, `0xFF_00_FF` |
| `$switch` / `$ifSwitch` / `$returnSwitch` | Three switch variants: if/else-chain, independent-if, and early-return forms           |
| Boolean `$switch`                   | `$switch` without a parenthesized expression (or with `TRUE`) tests each `$case` as a full boolean condition |
| `$range` / `$egnar`                 | Foreach-style iteration over plain lists and strided lists; `$egnar` iterates in reverse         |
| `$inline` functions                 | Fully supported; forced (always expanded, ignores cost); shares the `auto-inline` inliner, so side-effect/written args are bound to a temp and labels are rewritten; `$return` inside body; recursive or void-used-as-expression `$inline` is an error |
| `$no_inline` functions              | Marks a function so the `auto-inline` cost heuristic never inlines it                              |
| `auto-inline` pragma                | Automatically inlines functions using a CIL break-even formula: inline when `N*(C-I) < D` (N=call-sites, C=body code-size, I=per-call-site cost removed by inlining (~48, or ~61 value-returning), D=Mono method heap cost); cost model autobench-calibrated; simple wrappers always inlined; `$inline` forces, `$no_inline` forbids |
| `$init` blocks                      | Run-once initialization blocks, guarded against re-entry on `state_entry`                        |
| String/list slicing (`s[i:j]`)      | Go-style slice notation expanded to `llGetSubString`, `llList2List`, etc.                        |
| Formatted strings (`%"...%{expr}"`) | Inline expressions inside string literals; avoids manual casting and concatenation               |
| Raw strings (backtick)              | Backtick-delimited strings require no escaping of embedded double quotes                         |
| Linkset Data native syntax (`$data[k]`) | Concise read/write/delete/find/keys/cap/len syntax for the Linkset Data API               |
| `$len(expr)`                        | Compile-time or runtime length of string, list, or `$data` key count                            |
| `$char(N)`                          | Integer -> single-character string literal at compile time                                       |
| `__LINE__`, `__PATH__`, `__DATE__`  | Source location and build-time constants                                                         |
| `$error("msg")`                     | Emit a compile-time error and halt compilation                                                   |
| `$getPrimNames(...)`                | Generate prim-detection helper functions                                                         |
| `$noSideEffect(f)` / `$reference(f)` | Annotate user functions as side-effect-free (for dead-call elimination) or prevent removal    |
| Predefined constants (`NULL`, `SEPARATOR`, etc.) | Injected automatically without declaration                                      |
| `#import "PATH"`                    | Like `#include` but unwraps eLSL source stored inside a compiled output file                     |
| `#repeat N` / `#endrepeat`          | Repeat the enclosed block N times at pre-process time                                            |
| `#preserve ID`                      | Prevent an identifier from being renamed by obfuscation                                          |
| `.lslrc` configuration files        | Project-wide settings searched upward from the home directory                                    |
| `goto` / C-style labels (`label:`)  | `goto` as alias for `jump`; labels may use `label:` as well as `@label;`                        |
| `for (; cond; )` -> `while`         | Empty-init, empty-increment `for` simplified to `while` during parse                            |
| `for` init/post side-effect elision | Side-effect-free `for` init/increment expressions (e.g. `0` left by `elide-assignments`) are removed at `Simplify` time, producing `for (; cond; incr)` or `for (init; cond; )` |
| `$struct`                           | Compile-time record type mapping to a flat LSL list; field reads/writes lower to `llList2X` / `llListReplaceList`; singleton and array forms; struct decls emit nothing to output |
| `$find(arr, Field: value)`          | Locates the first entry of a `$struct` array whose field matches; expression form yields the matched entry (or `[]`); two-target statement form `idx, e = $find(...)` also binds the index (`-1` if not found); either target may be `$_`/`_` to discard. Lowers to `llListFindStrided` |

### 2.2 Extensions present in LSL-PyOptimizer only

| Feature                    | Default | Description                                                                               |
|----------------------------|---------|-------------------------------------------------------------------------------------------|
| `AllowKeyConcat`           | On      | `string + key` and `key + string` produce a string (LSL normally rejects this)            |
| `AllowMultiStrings`        | On      | Adjacent string literals are concatenated: `"ab" "cd"` means `"abcd"` (C preprocessor style) |
| `ExtendedGlobalExpr`       | On      | Arbitrary expressions in global initializers (constant folding makes the result compilable) |
| `DupLabels`                | Off     | Renames duplicate labels within a function so the server accepts the script                |
| `FuncOverride`             | Off     | Allows a duplicate function definition to silently override the previous one               |
| `LazyLists`                | Off     | `mylist[index] = value` syntax, implemented for Firestorm compatibility; not recommended   |
| `ErrMissingDefault`        | On      | Reports an error when a `switch` statement lacks a `default:` label                       |
| Constant blacklist (`-B`)  | NAK, JSON_* | Named constants that are never expanded in output; avoids expanding symbolic names  |
| Prettify mode (`--prettify`) | Off   | Reformats script without any optimization (useful for code that must remain readable)      |
| Firestorm header (`-H`)    | Off     | Adds the original script as a Firestorm-compatible comment block at the top of output      |
| Timestamp (`-T`)           | Off     | Adds a generation timestamp comment to the output                                          |
| BOM (`--bom`)              | Off     | Prefixes output with a UTF-8 byte-order mark                                               |
| External preprocessor      | Off     | Invokes system `cpp` or `mcpp` before parsing; passes LSL-specific macros to it           |
| `--avid`, `--avname`, etc. | -       | Provide avatar/asset metadata injected as preprocessor macros                             |

### 2.3 Extensions present in both (same feature, independent implementations)

| Feature                    | lslparse                                  | LSL-PyOptimizer                               |
|----------------------------|-------------------------------------------|-----------------------------------------------|
| Extended assignment ops    | `&=` `^=` `\|=` `<<=` `>>=`             | Same operators via `ExtendedAssignment` (on)  |
| Extended typecast syntax   | `string(n)` etc.                          | `ExtendedTypeCast` (on): `(string)(integer)a` |
| `break` / `continue`       | `$break` / `$continue` (always available) | `BreakCont` option (off by default)           |
| `switch` statement         | Three variants, no fall-through           | `EnableSwitch` option (off, limited)          |
| Inline functions           | `$inline` keyword, fully supported        | `Inline` option (off, experimental)           |

---

## 3. Preprocessor

| Feature                      | lslparse                                          | LSL-PyOptimizer                                      |
|------------------------------|---------------------------------------------------|------------------------------------------------------|
| Preprocessor model           | Built-in, single-pass, no external dependency     | External subprocess (cpp, mcpp, or user-supplied)    |
| `#include`                   | Yes                                               | Via external preprocessor                            |
| `#define` / `#undef`         | Yes                                               | Via external preprocessor                            |
| `#ifdef` / `#ifndef`         | Yes                                               | Via external preprocessor                            |
| `#else` / `#endif`           | Yes                                               | Via external preprocessor                            |
| `#error`                     | Yes                                               | Via external preprocessor                            |
| `#line`                      | Yes                                               | Processed internally via `ProcessPre`                |
| `#pragma`                    | Yes (controls optimizer passes)                   | Processed internally via `ProcessPre`                |
| `#repeat` / `#endrepeat`     | Yes                                               | No                                                   |
| `#import`                    | Yes (unwraps embedded eLSL source)                | No                                                   |
| `#path`                      | Yes (overrides diagnostic path)                   | No                                                   |
| `#preserve`                  | Yes (protect identifier from renaming)            | No                                                   |
| Predefined macros            | None by default                                   | `__AGENTKEY__`, `__AGENTID__`, `__AGENTIDRAW__`, `__AGENTNAME__`, `__ASSETID__`, `__SHORTFILE__`, `__OPTIMIZER__`, `__OPTIMIZER_VERSION__` |
| Trigraph support             | No                                                | Yes (via external cpp / mcpp)                        |
| Portable (no system cpp)     | Yes                                               | No (requires cpp or mcpp for macro preprocessing)    |

---

## 4. Optimization Passes

### 4.1 Constant Folding

Both tools fold constant expressions at compile time.

| Sub-feature                                          | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Integer / float arithmetic                           | Yes      | Yes             |
| String concatenation                                 | Yes      | Yes (via `AddStrings`, off by default) |
| Vector / rotation arithmetic                         | Yes      | Yes             |
| Comparison operators                                 | Yes      | Yes             |
| Typecast of constants                                | Yes      | Yes             |
| `(string)` float cast precision                      | Yes (SL's lossy 7 significant digits; `full-float` pragma opts out to full precision) | Yes |
| Non-finite (NaN/Infinity) constant folds              | Bail to source form -- LSL has no `NaN`/`Infinity` literal token; `(string)` of a non-finite float prints `"NaN"`/`"Infinity"`/`"-Infinity"`, matching Mono | Unknown |
| Unary minus on constants                             | Yes      | Yes             |
| Adjacent string literal merging (same as `AddStrings`) | Yes (always, when both are constants) | Off by default (can increase size) |
| `llAbs`, `llFabs`                                    | Yes      | Yes             |
| `llSqrt`, `llPow`, `llLog`, `llLog10`               | Yes      | Yes             |
| Trigonometric functions (`llSin`, `llCos`, etc.)    | Yes (using LSL's float32 lib for exact match) | Yes |
| `llFloor`, `llCeil`, `llRound`                       | Yes (NaN/out-of-range saturate to `INT_MIN`, matching SL's Mono VM) | Yes |
| `llEuler2Rot`                                        | Yes      | Yes             |
| `llModPow`                                           | Yes (all 3 args treated as unsigned 32-bit, matching SL) | Yes |
| String functions (`llStringLength`, `llGetSubString`, etc.) | Yes | Yes          |
| `llToUpper`, `llToLower`                             | Yes (pure-ASCII constants only -- non-ASCII left as a runtime call to match Mono's casing tables) | Yes |
| `llChar`, `llOrd`                                    | Yes      | Yes             |
| List element extraction functions                    | Yes      | Yes             |
| `llList2List`                                        | Yes      | Yes             |
| Range tracking for integer/float nodes               | No       | Yes (`getMin`/`getMax` on nodes) |
| Subtree equivalence comparison                       | No       | Yes (`CompareTrees`) |

### 4.2 Constant Propagation

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Variables assigned exactly once propagated as constants | Yes   | Yes (via DCR + ConstFold) |
| Write chain folding (seq. of const ops folded away)  | Yes      | Partial (single-assignment propagation only) |
| Non-constant single-use list variable inlined at read site | Yes | No                       |
| Global variable propagation                          | Yes (single-function globals) | Yes |

### 4.3 Dead Code Elimination

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Unreachable functions removed                        | Yes      | Yes (DCR)       |
| Unreachable states removed                           | Yes      | Yes (DCR)       |
| Dead branches (`if(TRUE)`, `if(0)`)                 | Yes      | Yes (DCR + ConstFold) |
| Dead loops (`while(FALSE)`)                          | Yes      | Yes             |
| Unreachable statements after unconditional jump/return | Yes    | Yes             |
| Dead labels (no `jump` targets the label)            | Yes      | Yes (DCR)       |
| Unused local variables                               | Yes      | Yes (DCR)       |
| Unused global variables                              | Yes      | Yes (DCR)       |
| Dead expressions (SEF, result discarded)             | Yes      | Yes (DCR)       |
| Overwritten-before-read assignments (elide-assignments) | Yes (opt-in pragma) | Partial (via single-read tracking) |
| Unused function parameters (unused-params)            | Yes (opt-in pragma) | No              |

### 4.4 Boolean and Comparison Optimizations

| Transformation                               | lslparse | LSL-PyOptimizer |
|----------------------------------------------|----------|-----------------|
| `n == 0` -> `!n`                             | Yes      | Yes             |
| `n != 0` -> `n` (boolean context)            | Yes      | Yes             |
| `n != m` -> `n ^ m` (integer, boolean ctx)  | Yes      | No              |
| `a == a` -> `1`, `a != a` -> `0`            | Yes (INTEGER/STRING/KEY/LIST only -- excludes FLOAT/VECTOR/QUATERNION, where a NaN component compares unequal to itself) | Yes (via `CompareTrees`) |
| `1 == cmp` / `cmp == 1` -> `cmp`            | Yes      | No              |
| `!str` -> `str == ""`                        | Yes      | Yes             |
| `!list` -> `list == []`                      | Yes      | Yes             |
| `!vec` -> `vec == <0,0,0>`                   | Yes      | Yes             |
| `!rot` -> `rot == <0,0,0,1>`                | Yes      | Yes             |
| Negated comparison simplification            | Yes      | Yes             |
| `if/else` swap when negate is shorter        | Yes      | Yes (`IfElseSwap`, on by default) |
| `&&`-only condition expansion to nested `if` | Yes      | No              |

### 4.5 Arithmetic Strength Reductions

| Transformation                               | lslparse | LSL-PyOptimizer |
|----------------------------------------------|----------|-----------------|
| `x++` (stmt) -> `++x`                       | Yes      | No              |
| `x += 1` -> `++x`                           | Yes      | No              |
| `x -= 1` -> `--x`                           | Yes      | No              |
| `x *= -1` -> `x = -x`                       | Yes      | No              |
| `x *= 2` -> `x += x` (integer var)          | Yes      | No              |
| `x * 2` -> `x + x` (integer var)            | Yes      | No              |
| `x * 3` -> `(x+x)+x`, `x * 4` -> `(x+x)+(x+x)` | Yes | No            |
| `x * 0` -> `0` (SEF)                        | Yes      | Yes             |
| `x * 1` -> `x`                              | Yes      | Yes             |
| `x / 1` -> `x`                              | Yes      | Yes             |
| `x / c` -> `x * (1/c)` (float, power-of-two c only -- other reciprocals round, 1-ulp drift) | Yes | No |
| `x / 2^n` -> `x >> n` (integer)             | No (deliberate: shift truncates toward -inf, division toward 0) | No |
| `0 / x` -> `0` (SEF)                        | Yes      | No              |
| `x << 0` -> `x`                             | Yes      | No              |
| `x << 1` -> `x + x` (integer var)           | Yes      | No              |
| `x << 2` -> `(x+x)+(x+x)`                  | Yes      | No              |
| `x << n` -> `x * 2^n` (n >= 3)             | Yes      | No              |
| `e * 24 * 60 * 10` -> `e * 14400`, `e + 1 + 2 + 3` -> `e + 6` (associative integer chain const-folding, through parens) | Yes | No |

### 4.6 List and String Optimizations

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| `llGetListLength(x) > 0` -> `x != []`               | Yes      | Yes (ListLength, on) |
| `llGetListLength(x) != 0` -> `x != []`              | Yes      | Yes             |
| `llStringLength(s) == 0` -> `s == ""`               | Yes      | Yes             |
| `llStringLength(s) > 0` -> `s != ""`                | Yes      | Yes             |
| `[a,b,c]` -> `(list)a + b + c` (ListAdd)            | Yes      | Yes (ListAdd, on) |
| `a += [x,y,z]` -> `a += x; a += y; a += z` (1-3 elems) | Yes  | No              |
| `[] + list` -> `list`, `list + []` -> `list`         | Yes      | No              |
| `list + (list)T` -> `list + T` (redundant append cast) | Yes    | No              |
| `llList2X(chain, const_i)` element extraction from known-structure chain | Yes | No |
| `llGetListLength(chain)` -> exact count (known-length chain) | Yes | No          |
| `llList2List` / `llDeleteSubList` / `llListInsertList` / `llListReplaceList` on known-structure chains | Yes | No |
| `llGetSubString(s, 0, -1)` -> `s`                   | Yes      | Yes             |
| `llList2List(a, 0, -1)` -> `a`                      | Yes      | Yes             |
| Adjacent string constants concatenated               | Yes (for pure constants) | Yes (AddStrings, off by default) |

### 4.7 Numeric Literal Encoding

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Negative integers as unsigned 32-bit literals        | Yes      | Yes (OptSigns)  |
| Negative floats as `((float)-x)` for byte savings   | Yes      | Yes (OptSigns)  |
| Whole-valued floats as integer literals              | Yes      | Yes (OptFloats) |

### 4.8 Function-Argument Optimizations (LSL-PyOptimizer unique)

LSL-PyOptimizer has a dedicated function-argument optimizer that lslparse lacks:

| Feature                                                      | lslparse | LSL-PyOptimizer |
|--------------------------------------------------------------|----------|-----------------|
| NULL_KEY / invalid key -> `""` for most function parameters  | No       | Yes             |
| Sensor range > pi -> `4.0` (sensors accept anything > pi)   | No       | Yes             |
| Typed-list return analysis (`llGetObjectDetails`, `llGetPrimitiveParams`, etc.) | No | Yes |

### 4.9 Miscellaneous Code-Level Optimizations

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Redundant self-assignment (`a = a`) removal          | Yes      | Yes             |
| Jump whose fall-through successor is its target label removed | Yes | Yes        |
| Jump to a body-tail label -> `return` (void context)  | Yes      | No              |
| Empty statement removal                              | Yes      | Yes             |
| Single-statement block unwrapping                    | Yes      | Yes             |
| Nested block merging (no variable decls)             | Yes      | Yes             |
| Tail-recursion elimination (self-tail-call -> loop)  | Yes      | No              |
| Typecast to same type removed                        | Yes      | Yes             |
| Explicit cast insertion (`ExplicitCast`)             | No       | Yes (off, diagnostic use) |
| Tab-in-string warning / handling                     | No       | Yes (WarnTabs / FoldTabs) |

### 4.10 Linkset Data Optimizations

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| `llLinksetDataWrite(k, "")` -> `llLinksetDataDelete(k)` | Yes | No             |
| `llLinksetDataWriteProtected(k, "", p)` -> `llLinksetDataDeleteProtected(k, p)` | Yes | No             |


### 4.11 Name Shrinking

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Rename identifiers to shortest names by usage freq  | Yes (`shrink-names` pragma) | Yes (`ShrinkNames` option, off by default) |
| Skip names that collide with LSL keywords/builtins  | Yes      | Yes             |
| Rename local variables separately from globals       | Yes      | Yes             |
| `#preserve` to protect specific names from renaming | Yes      | No              |

### 4.12 Constant Hoisting (lslparse only)

With `#pragma hoist`, frequently repeated float constants are promoted to
global variables.  A global variable reference costs fewer bytes than
repeating the same float literal at every use site.  PyOptimizer has no
equivalent.

### 4.13 Unused Parameter Removal (lslparse only)

With `#pragma unused-params`, function parameters that are never read inside
the function body are removed from both the declaration and every call site,
as long as no removed argument position contains a side-effect-producing
expression.  PyOptimizer has no equivalent.

### 4.14 Common Subexpression Elimination for Idempotent Built-ins (lslparse only)

When a nullary built-in whose return value is invariant for the script's
lifetime (`llGetOwner`, `llGetKey`, `llGetCreator`) appears three or more
times in a single basic block, lslparse hoists one call into a local variable
and replaces subsequent occurrences with reads of that local.  Break-even is
N=3 calls.  PyOptimizer has no equivalent.

### 4.15 Local Variable Slot Merging (lslparse only)

With `#pragma merge-vars`, local variables in non-overlapping (sibling) scopes
of the same type are merged into a single slot, reducing per-call memory.
Phase 1 collapses sibling-scope locals into a synthetic `__ZZ*` slot.
Phase 2 reuses parameter slots for body-level locals declared after the
parameter's last read.  PyOptimizer has no equivalent.

### 4.16 Dead Init Elimination (lslparse only)

When a body-level variable is declared with no initializer (or an implicit
zero) and its first use is a simple write with a side-effect-free RHS,
lslparse folds the assignment into the declaration and removes the separate
statement.  This runs unconditionally as part of the default pipeline.
PyOptimizer does not perform this specific transformation.

### 4.17 Declaration Reordering for Fast-Slot Promotion (lslparse only)

With `#pragma reorder-decls`, lslparse reorders the leading run of body-level
declarations by usage frequency so the most-used locals land in the four
fast-access slots (14 bytes/access) rather than slower slots (15 bytes/access).
Dependency edges between initializers are respected; a high-frequency
declaration may have its initializer separated into a standalone assignment
when the byte saving exceeds the zero-init overhead.  PyOptimizer has no
equivalent.

---

## 5. Inline Functions

Both tools support inlining, but with different maturity and scope.

| Aspect                            | lslparse                                    | LSL-PyOptimizer                           |
|-----------------------------------|---------------------------------------------|-------------------------------------------|
| Mechanism                         | `$inline` keyword on function definition    | `/* pragma inline */` comment on function |
| Status                            | Fully supported                             | Experimental (off by default)             |
| `auto-inline` (break-even CIL formula) | Yes (opt-in pragma; inlines small functions at multiple call sites when profitable) | No |
| `$return` inside inline body      | Yes (required; `return` is a compile error) | Uses ordinary `return`                    |
| Recursive inline detection        | Yes (compile-time error)                    | Yes (`EExpansionLoop` exception)          |

---

## 6. Semantic Checking

| Check                                                | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Type mismatch in expressions and assignments         | Yes      | Yes             |
| Undefined identifiers                                | Yes      | Yes             |
| Missing or mismatched return types                   | Yes      | Yes             |
| Use of variable before assignment                    | Yes      | Partial         |
| Global initializer not a compile-time constant       | Yes      | Relaxed via `ExtendedGlobalExpr` |
| Incorrect argument count to built-in functions       | Yes      | Yes             |
| Compile-time `$error("msg")` directive               | Yes      | No (use `#error` via external preprocessor) |
| Switch statement missing `default:`                  | No       | Yes (`ErrMissingDefault`, on) |

---

## 7. Obfuscation

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Rename all identifiers to short names                | Yes (`obfuscate` pragma) | Yes (`ShrinkNames`) |
| Strip all whitespace / newlines from output          | Yes      | No (PyOptimizer preserves formatting) |
| Output unreadable but functionally identical         | Yes      | Partial (readable but shorter names) |

---

## 8. Output and Tooling

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Source embedded in output for re-import              | Yes (`-c`/`--comment`, then `#import`) | Yes (`-H`, Firestorm format) |
| Firestorm-compatible header format                   | Yes (same format)                       | Yes              |
| Timestamp comment in output                          | No       | Yes (`-T`)       |
| UTF-8 BOM prefix                                     | No       | Yes (`--bom`)    |
| Cross-reference dump                                 | Yes (`show-refs` pragma)                | No               |
| AST dump (pre/post optimization)                     | Yes (`print-tree-pre`, `print-tree-post`) | No             |
| Call tree dump                                       | Yes (`print-call-tree` pragma)           | No               |
| Show-elides (list eliminated items)                  | Yes (`show-elides` / `--elides`)         | No               |
| Show-source (per-statement source location)          | Yes (`show-source` pragma)               | No               |
| Provenance (per-line origin: file:line:function[:name], traces inlining and merge-vars) | Yes (`provenance` pragma) | No |
| Identifier cross-reference and exit                  | Yes (`--cxref`)                          | No               |
| Decode embedded source and exit                      | Yes (`--decode`)                         | No               |
| Output to file                                       | Stdout only (redirect required)          | Yes (`-o`)       |
| Error messages for automated processing              | No                                       | Yes (`--emap`)   |
| Pretty-print without optimization                    | Yes (`--pp`)                             | Yes (`--prettify`) |
| Separate builtins / function-data files              | No                                       | Yes (`-b`, `-L`) |
| Resource limits for sandboxed execution              | No                                       | Yes (undocumented `-O rsrclimit`) |

---

## 9. Configuration

| Feature                                              | lslparse | LSL-PyOptimizer |
|------------------------------------------------------|----------|-----------------|
| Per-project configuration file                       | Yes (`.lslrc`, searched upward from home) | No              |
| Per-option enable/disable on command line            | Yes (`-P pragma`)                         | Yes (`-O +opt,-opt`) |
| Pre-define macros on command line                    | Yes (`-D`)                                | Via external preprocessor |
| Add include paths                                    | Yes (`-I`)                                | Via external preprocessor |
| Preamble files parsed before main source             | Yes (`--preamble`)                        | No               |

---

## 10. Summary: What Each Tool Does Better

### lslparse advantages

- **Language richness.** eLSL adds constants, enums, slicing, formatted
  strings, linkset data syntax, `$init` blocks, `$range`, and more.  Writing
  complex scripts in eLSL is substantially easier than writing standard LSL,
  and the output is still standard LSL.

- **Integrated preprocessor.** No dependency on an external `cpp` or `mcpp`
  binary; works identically on all platforms.

- **`#import` round-trip.** The compiled output can be re-imported and edited
  as eLSL source, making the tool usable as part of a development workflow.

- **Strength reductions.** lslparse applies a wider set of arithmetic
  strength reductions: increment/decrement normalization, `x*2 -> x+x`,
  shift-to-multiply conversions, and reciprocal-multiply for float division
  by a power-of-two constant (other divisors are kept: the rounded
  reciprocal would drift the result by 1 ulp).

- **Constant hoisting and unused-parameter removal.** Both are opt-in passes
  with no PyOptimizer equivalent.

- **Write chain folding.** A sequence of constant writes to a local variable
  is collapsed and the variable eliminated entirely.  A constant global used
  in a single function is folded only when that function never writes it (a
  written global carries state across calls).

- **CSE for idempotent built-ins.** Repeated calls to `llGetOwner`,
  `llGetKey`, or `llGetCreator` within a basic block are hoisted into a
  single local cache at three or more uses.

- **Variable slot merging and declaration reordering.** `#pragma merge-vars`
  merges locals in sibling scopes and reuses parameter slots; `#pragma
  reorder-decls` promotes the most-used locals into the four cheap fast-access
  slots.  Both reduce per-call bytecode cost.

- **AND-expansion.** `if (a && b && c)` with side-effect-free operands is
  rewritten as nested `if` statements for smaller bytecode.

- **Diagnostic tooling.** AST dumps, call-tree dumps, cross-reference output,
  per-statement source annotations, and a built-in source decoder give
  better introspection.

- **Obfuscation.** Full whitespace stripping in addition to identifier
  renaming produces maximally compact output.

- **Project configuration.** `.lslrc` files allow project-wide settings
  without repeating flags on every invocation.

- **Pretty-print and standard-mode validation.** `--pp` (implies `--std` +
  `--noopt`) reformats standard LSL without any optimization, identical in
  purpose to PyOptimizer's `--prettify`.  `--std` alone enforces strict
  standard LSL syntax without disabling optimization, which is useful for
  validating that a script uses no eLSL extensions before submitting it.

- **ListAdd transformation.** Both optimizers convert `[a, b, c]` to
  `(list)a + b + c`, which is shorter in Mono bytecode.  lslparse applies
  this as a final post-optimization pass so that compile-time constant
  folding can first eliminate lists that reduce to a single value.


### LSL-PyOptimizer advantages

- **Function-argument specialization.** Invalid / null keys are replaced by
  `""` for most function parameters, and sensor ranges above pi are
  normalized to `4.0`.  These domain-specific optimizations require no user
  annotation.

- **Subtree equivalence (`a == a` detection).** PyOptimizer's `CompareTrees`
  can detect that both sides of a comparison are structurally identical even
  when they are not simple identifiers.

- **Value range tracking.** Integer and float expression nodes carry minimum
  and maximum value bounds, enabling range-aware constant folding that
  lslparse does not perform.

- **External preprocessor integration.** Using `cpp` or `mcpp` gives access
  to C99 features (variadic macros, token pasting, etc.) that lslparse's
  built-in preprocessor does not support.

- **Constant blacklist.** Named constants like `NAK` or `JSON_*` can be
  kept symbolic rather than expanded to their numeric values, preserving
  readability in the output.

- **Output flexibility.** Timestamp comments, UTF-8 BOM, output to file
  (`-o`), machine-readable error messages (`--emap`), and Firestorm avatar
  metadata are all built-in options.

---

## 11. Feature Matrix at a Glance

| Category                           | lslparse | LSL-PyOptimizer |
|------------------------------------|----------|-----------------|
| eLSL language extensions           | Yes      | No              |
| Built-in preprocessor              | Yes      | No (external only) |
| Constant folding                   | Yes      | Yes             |
| Constant propagation               | Yes      | Yes             |
| Write chain folding                | Yes      | No              |
| Dead code elimination              | Yes      | Yes             |
| Arithmetic strength reductions     | Extensive| Minimal         |
| IfElseSwap                         | Yes      | Yes             |
| ListAdd ([a,b] -> (list)a+b)       | Yes      | Yes             |
| List append splitting (a+=[x,y,z]) | Yes      | No              |
| Function-argument specialization   | No       | Yes             |
| Value range tracking               | No       | Yes             |
| Boolean / comparison simplification| Yes      | Yes             |
| List/string length shortcuts       | Yes      | Yes             |
| Numeric literal encoding           | Yes      | Yes             |
| Linkset Data write optimization    | Yes      | No              |
| AND-expansion optimization         | Yes      | No              |
| Inline functions                   | Yes (full)| Yes (experimental) |
| Unused parameter removal           | Yes      | No              |
| Constant hoisting                  | Yes      | No              |
| CSE for idempotent built-ins       | Yes      | No              |
| Variable slot merging              | Yes      | No              |
| Dead init elimination              | Yes      | No              |
| Declaration reordering (fast-slot) | Yes      | No              |
| Name shrinking                     | Yes      | Yes             |
| Full obfuscation (+ whitespace)    | Yes      | No              |
| Semantic type checking             | Yes      | Yes             |
| Diagnostic / debug output          | Extensive| Minimal         |
| Project config files               | Yes      | No              |
| Pretty-print mode                  | Yes      | Yes             |
| Source round-trip (#import)        | Yes      | Partial (header) |
