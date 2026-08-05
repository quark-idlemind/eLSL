# Plan: Introduce `LSLParse` type to eliminate package-level mutable state

This plan is self-contained.  Read it top to bottom before writing any code.
It is intended for Sonnet 4.6 to implement without further input.

---

## 0. Goal

Today the `script` package keeps per-parse mutable state in package-level
`var` declarations.  This means:

- `script.Parse(...)` is **not safe** to call from multiple goroutines.
- Counters (`labelIndex`, `varIndex`) grow forever; identical inputs
  produce different output across calls in the same process.
- The `#pragma enhanced` directive permanently mutates the package-level
  `identifiers` keyword table; subsequent parses in the same process see
  the enabled keywords whether they asked for them or not.
- The shared `False`, `True`, `Zero`, etc. AST templates have already
  caused at least one bug (see comment at `script/optimize-check.go:155`).

The fix is to introduce a new public type `LSLParse` that owns every piece
of per-parse mutable state.  The new public API is:

```go
p := script.New(defs)         // construct, passing Definitions
p.Pragmas = ...               // set per-parse fields on p
p.Defines = ...
p.ImportPaths = ...
r := p.Parse(path, input)     // run
```

The existing package-level `script.Parse(...)` is **deleted**; the CLI
in `main.go` is updated to use the new API (about 10 lines change).
This is cleaner than keeping a back-compat wrapper.

**Hard constraint:** `~/lsl/eLSL/cmd/elslc/main.go` (the `elslc`
CLI binary) must continue to produce **byte-identical output** for any
given input after the migration.  Its current API surface changes (the
config globals and `script.Parse` are gone), but its behaviour does not.
`script.DecodeTest` and `script.Define` stay as-is.

---

## 1. Inventory

Before writing any code, confirm the inventory below by running:

```
grep -n "^var\b\|^func init" script/*.go | \
    grep -v "_test.go\|grammar.go\|types_generated.go\|types_all.go\|side-effect.go"
```

### 1.1 Per-parse mutable state (MUST migrate)

| Symbol              | File:Line                  | Notes |
|---------------------|----------------------------|-------|
| `eventSources`      | `scope.go:75`              | reset by `initScope`; cross-parse leakage |
| `renameMap`         | `display.go:9`             | obfuscation map; never reset, grows forever |
| `labelIndex`        | `optimize-labels.go:5`     | counter; `ResetLabels` exists but unused |
| `varIndex`          | `optimize-inline.go:7`     | counter; `ResetVars` exists but unused |
| `identifiers`       | `lex.go:45`                | keyword table; **mutated by `enhanced` pragma**; needs per-parse copy |
| `num2ident`         | `lex.go:106`               | derived from `identifiers`; needs same treatment |
| `Obfuscate`         | `lex.go:17`                | set by `obfuscate` pragma; also exported var read by `main.go` |
| `False`, `True`, `One`, `End64K`, `ZeroInt`, `Zero`, `OneFloat` | `types_util.go:20-28` | shared AST node templates; set in `newLexer` |
| `initialized`       | `lex.go:158`               | per-parse latch in `_get`; reset top of `Parse` |
| `maxloop1`, `maxloop2`, `tloop` | `optimize.go:30`   | debug counters; **just delete** (see §6.1) |

### 1.2 Configuration set by caller before parsing

| Symbol         | File:Line              | Used by `main.go`? |
|----------------|------------------------|--------------------|
| `Verbose`      | `lex.go:156`           | yes (line 171)     |
| `Debug`        | `lex.go:157`           | no (debug only)    |
| `ShowDebug`    | `lex.go:159`           | no                 |
| `ImportPaths`  | `lex.go:19`            | yes (line 172)     |
| `Indent`       | `types_util.go:30`     | yes (line 168)     |
| `Newline`      | `types.go:51`          | yes (line 167)     |
| `Space`        | `types.go:52`          | yes (line 169)     |

### 1.3 Dead globals (delete unconditionally)

| Symbol                          | File:Line              | Why dead |
|---------------------------------|------------------------|----------|
| `aliases` (package-level)       | `lex.go:23`            | shadowed by `yyLex.aliases` field; package-level one is never read |
| `_ = fmt.Printf`                | `optimize-elide.go:5`  | force-import vestige; `fmt` is actually used in the file |
| `maxloop1`, `maxloop2`, `tloop` | `optimize.go:30`       | debug counters with commented-out `fmt.Printf`; replace with `Result.Passes1`/`Passes2` (already returned) |
| `ResetLabels()`                 | `optimize-labels.go:12`| Never called; new design makes counters per-parse |
| `ResetVars()`                   | `optimize-inline.go:14`| Same |

### 1.4 Truly immutable (no change needed)

`bTypes`, `assignment`, `allowedOps`, `enhancedIdentifiers`, `str2type`,
`builtinConstants`, `idempotentBuiltins`, `bail` sentinel, `NullUniqueID`,
interface anchors (`NodeInterface`, etc.), constants in `const ( ... )`
blocks, `Home` (computed once from `os.Getenv`).  Leave these alone.

---

## 2. Target Design

### 2.1 Public type and API

Add a new file `script/lslparse.go`:

```go
package script

import "github.com/quark-idlemind/elsl/script/definitions"

// LSLParse is a configured parser instance.  Construct one via New(),
// optionally populate the per-parse fields (Pragmas, Defines, ImportPaths,
// output formatting, Verbose), then call Parse(path, input).
//
// An LSLParse instance is single-use-friendly but reusable: call Parse
// multiple times if desired.  Safe to call Parse concurrently on
// different *LSLParse instances; not safe to call Parse concurrently
// on the same instance.
type LSLParse struct {
    // Definitions for built-in functions, events, and constants.
    // Set by New(); required.
    Definitions *definitions.Definitions

    // Per-parse configuration.  Mutate freely between Parse calls;
    // do not mutate during a Parse call.
    Pragmas     []string
    Defines     []Define
    ImportPaths []string

    // Output formatting.
    Indent  string // default "    "
    Newline string // default "\n"
    Space   string // default " "

    // Diagnostic output.
    Verbose   bool   // print additional progress information
    ShowDebug bool   // print internal debug() trace output

    // Obfuscate is set by Parse to true if the parsed script contained
    // `#pragma obfuscate`.  Callers may also set it before Parse to
    // request obfuscated output; in that case Newline/Space/Indent
    // should also be set to "".
    Obfuscate bool
}

// New returns an LSLParse configured with the given Definitions and
// sensible formatting defaults.
func New(defs *definitions.Definitions) *LSLParse {
    return &LSLParse{
        Definitions: defs,
        ImportPaths: []string{"."},
        Indent:      "    ",
        Newline:     "\n",
        Space:       " ",
    }
}

// Parse parses input as LSL source.  See LSLParse for concurrency rules.
// On return, p.Obfuscate reflects whether the parsed script contained
// `#pragma obfuscate`.
func (p *LSLParse) Parse(path string, input []byte) Result {
    // ... see §3.3
}
```

Note what is **not** on LSLParse:

- **`Debug`** stays as a package-level `var Debug = false`.  Setting
  `yyDebug` for the generated parser is an `init()`-time decision (see
  §4.9); per-instance debug isn't meaningful given goyacc emits a
  single `yyDebug` global we can't shadow.
- **Old per-parse internal counters** (`labelIndex`, `varIndex`,
  `eventSources`, `renameMap`, `identifiers`/`num2ident` copies, AST
  singleton templates) live on `yyLex` -- they're implementation
  detail, not public configuration.

### 2.2 Where each migrated symbol lives

All symbols in §1.1 move to either `yyLex` (implementation detail,
constructed once per Parse call) or `LSLParse` (public configuration,
owned by the caller).

| Symbol                          | New home                  |
|---------------------------------|---------------------------|
| `eventSources`                  | `yyLex.eventSources`      |
| `renameMap`                     | `yyLex.renameMap`         |
| `labelIndex`, `varIndex`        | `yyLex.labelIndex`, `yyLex.varIndex` |
| `identifiers`, `num2ident`      | `yyLex.identifiers`, `yyLex.num2ident` (copy of package default at `newLexer` time; see §3.6) |
| `Obfuscate` (package var)       | **deleted**; replaced by `LSLParse.Obfuscate` field, surfaced from the pragma via `applyResults` (§3.3) |
| `False`, `True`, ...            | `yyLex.False`, etc.  -- or delete entirely; see §6.2 |
| `initialized`                   | `yyLex.initialized` (was already per-parse semantically) |
| `Verbose`, `ShowDebug`          | `LSLParse.Verbose`, `LSLParse.ShowDebug`; copied into yyLex at `newLexer` time |
| `ImportPaths`                   | `LSLParse.ImportPaths`; copied into yyLex at `newLexer` time |
| `Indent`, `Newline`, `Space`    | `LSLParse.Indent`, etc.; copied into yyLex at `newLexer` time |
| `Debug` (package var)           | **stays as package var**; consumed by `init()` to set `yyDebug` (see §4.9) |

### 2.3 Reading config from `yyLex`

The existing code reads `script.Indent`, `script.Newline`, `script.Space`,
etc. from many places inside `display.go`, `types.go`, etc.  These reads
need a `*yyLex` in scope.  Most code already has access to a `yySymType`
(which carries `lex *yyLex`).  Where it doesn't, the AST node's `yy` field
provides one.

Concretely, `types.go` has many methods like:

```go
func (b *Block) String() string {
    // ... uses Newline, Indent
}
```

The `String()` method on AST nodes is called from outside the parser
(e.g. by callers stringifying `Result.Script`).  This is the trickiest
migration point.  See §3.5 for the resolution.

---

## 3. Implementation phases

Implement in the order below.  After each phase, run the full test suite
and confirm it passes.

### 3.1 Phase 1: Delete dead code

Remove §1.3 symbols.  No callers exist; the deletes should compile
cleanly.  Verify with:

```
cd script && go build ./... && go test
```

For `maxloop1`/`maxloop2`/`tloop`: the values they track (per-loop
iteration counts) are already exposed via `Result.Passes1` and
`Result.Passes2`.  Delete the package vars and the commented-out
`fmt.Printf` lines at `optimize.go:144` and `optimize.go:187`.

### 3.2 Phase 2: Move counters and per-parse maps to `yyLex`

Add fields to `yyLex` (in `lex.go` after the existing field block,
around line 333):

```go
type yyLex struct {
    // ... existing fields ...
    labelIndex   int
    varIndex     int
    eventSources map[string]*Source
    renameMap    map[string]string
}
```

Initialize them in `newLexer` (`lex.go:489`):

```go
x := &yyLex{
    // ... existing init ...
    eventSources: map[string]*Source{},
    renameMap:    map[string]string{},
}
```

Then update every reader/writer:

**`nextVar`** (`optimize-inline.go:9`) becomes a method:
```go
func (x *yyLex) nextVar() string {
    x.varIndex++
    return fmt.Sprintf("__v_%05d", x.varIndex)
}
```
Update every call site: `nextVar()` -> `<some-yy>.lex.nextVar()`.
Call sites: search with `grep -rn "nextVar()" script/`.

**`nextLabel`** (`optimize-labels.go:7`): same treatment.

**`eventSources`** is referenced in:
- `scope.go:109` (reset in `initScope`)
- `scope.go:303` (write in `Scope.add`)
- `scope.go:318` (read in `Scope.Lookup`)

`Scope` already has access to `s.lex` (its parent yyLex).  Replace
package-level `eventSources` with `s.lex.eventSources`.  Delete the
package-level declaration.

**`renameMap`** is referenced in:
- `display.go:9` (declaration)
- `display.go:13-23` (read/write in `Obfuscate`)
- `lex.go:1833` (write in `#preserve` directive)

`Script.Obfuscate` is a method on `*Script`, which has `s.yy.lex`.
Move `getName` into a method or inject `lex` into the closure.

For the `#preserve` case (`lex.go:1833`), `x` is the `*yyLex`; just
replace `renameMap[sname] = sname` with `x.renameMap[sname] = sname`.

### 3.3 Phase 3: Introduce `LSLParse` type and `(*LSLParse).Parse`

Create `script/lslparse.go` with the type and `New(defs)` per §2.1.
Implement `(*LSLParse).Parse` by extracting the body of the existing
package `Parse(...)` function (`lex.go:377`):

```go
func (p *LSLParse) Parse(path string, input []byte) Result {
    if p.Definitions == nil {
        panic("elsl: LSLParse.Definitions is nil; construct via New(defs)")
    }
    lex := newLexer(path, input, p.Definitions)
    lex.applyConfig(p)            // copy p's fields into lex

    for _, d := range p.Defines {
        if d.Name == "TRACE_FILE" && lex.trace == nil {
            // ... existing TRACE_FILE handling moved here ...
        }
        lex.defines[d.Name] = []byte(d.Value)
    }
    for _, pragma := range p.Pragmas {
        lex.pragma(pragma)
    }
    code := lex.parse()
    if code == 0 {
        lex.optimize()
    }
    r := lex.results(code)
    // Surface the post-parse value of `#pragma obfuscate` back to the
    // caller via the LSLParse instance (since they own it) and Result.
    p.Obfuscate = lex.obfuscate
    return r
}

// applyConfig copies LSLParse fields into the yyLex.  This is the single
// place where LSLParse crosses into yyLex; once Parse is running, all
// reads come from yyLex.
func (x *yyLex) applyConfig(p *LSLParse) {
    x.verbose = p.Verbose
    x.showDebug = p.ShowDebug
    x.importPaths = p.ImportPaths
    x.indent = p.Indent
    x.newline = p.Newline
    x.space = p.Space
    x.obfuscate = p.Obfuscate
}
```

Note `p.Debug` is intentionally **not** copied; goyacc's `yyDebug`
global is wired from package-level `Debug` in `init()` (see §4.9).

Move `Verbose`/`ShowDebug` reads inside the package from package vars
to `yyLex` fields (`x.verbose`, etc.).  Most are in `lex.go` itself.
The `Newline`/`Indent`/`Space` reads in `display.go` and `types.go`
print methods are the trickiest -- see §3.5.

### 3.4 Phase 4: Delete the package-level `Parse` and update `main.go`

The package-level `Parse(path, data, pragmas, defines, defs)` function
(`lex.go:377-400`) becomes redundant once `(*LSLParse).Parse` exists.
Delete it.  The package-level configuration globals (`Verbose`,
`ShowDebug`, `ImportPaths`, `Indent`, `Newline`, `Space`, `Obfuscate`)
also become unreachable from outside the package once nothing reads
them -- delete those too.

`Debug` stays (it feeds `init()`; see §4.9).

Update `main.go` to use the new API:

```go
// Before:
//   if flags.Obfuscate {
//       script.Newline = ""
//       script.Indent = ""
//       script.Space = ""
//   }
//   script.Verbose = flags.Verbose
//   script.ImportPaths = flags.Include
//   ...
//   r := script.Parse(path, data, flags.Pragma, defines, defs)
//   ...
//   if script.Obfuscate { flags.Obfuscate = true }

// After:
p := script.New(defs)
p.Verbose = flags.Verbose
p.ImportPaths = flags.Include
p.Pragmas = flags.Pragma
p.Defines = defines
if flags.Obfuscate {
    p.Obfuscate = true
    p.Newline = ""
    p.Indent = ""
    p.Space = ""
}
r := p.Parse(path, data)
if p.Obfuscate {
    flags.Obfuscate = true
}
```

This change is small (replaces lines 166-172, 253, and 306 in main.go)
and produces identical CLI behaviour.

The grep verification

```
grep -rn "script\.\(Verbose\|ShowDebug\|ImportPaths\|Indent\|Newline\|Space\|Obfuscate\|Parse\)\b" .
```

run from the repo root should now show only `main.go` references (via
the `script.New`/`script.Parse` method names), or nothing if those
have been migrated to method-call form.

### 3.5 Phase 5: Stringification — the Newline/Indent/Space problem

DONE (task I1).  Option B shipped as the interim it was described as, and
`go test -race ./script` reported it on every run from then on; Option A has
now replaced it.  What landed differs from the sketch below in one detail: the
layout is a value (`emitLayout`, `script/layout.go`) on the **yyLex**, not on
the Script, so no `lex.script` back-pointer was needed -- there is exactly one
lexer per tree, and every node already points at it.  `layoutOf(n)` is the
`formatConfig` helper below; its fallback is a `defaultLayout` constant rather
than package vars, because the package vars are gone.  Option C, threading the
config through every `String()`, is still rejected for the reason given.

`Result.Script.String()` is called from `main.go:331` *after* `Parse`
returns.  At that point we no longer hold a `*yyLex`, but the AST
nodes still need `Newline`/`Indent`/`Space` to format themselves.

Three options, in order of preference:

**Option A (recommended): snapshot formatting config onto the Script.**

`Script` (defined in `types.go`) gains three fields:

```go
type Script struct {
    // ... existing fields ...
    Newline string
    Space   string
    Indent  string
}
```

`newLexer` (or `LSLParse.Parse`) sets `lex.script.Newline = p.Newline`
etc. at the same time as `applyConfig`.  Every `String()` method on
AST nodes finds its owning Script via the chain (`n.YY().lex.script`)
or via a getter helper.  Replace `Newline` references in `display.go`,
`types.go`, `types_util.go`, `comments.go` with the chained read.

For nodes where the chain is unreachable (rare, e.g. test scaffolding
constructing nodes by hand), fall back to package vars.  Use a helper:

```go
func formatConfig(n Node) (newline, space, indent string) {
    if yy := n.YYp(); yy != nil && yy.lex != nil && yy.lex.script != nil {
        s := yy.lex.script
        return s.Newline, s.Space, s.Indent
    }
    return Newline, Space, Indent
}
```

**Option B (simpler, less strict):** keep `Newline`/`Indent`/`Space`
as package vars and document that stringification reads them.  This
preserves the existing bug for the stringification phase, but limits
the race to a narrow, output-only window.  Acceptable as an interim.

**Option C:** make `String()` methods take a config argument.  Massive
diff (every signature changes); rejected.

**Recommendation:** ship Option B in the LSLParse PR, file a follow-up
issue for Option A.  The races on stringification are vanishingly rare
in practice (output happens after Parse returns; if no one mutates
globals after that, no race).

### 3.6 Phase 6: Per-parse identifier table

The trickiest case.  `identifiers` (`lex.go:45`) is mutated by:

- `pragma "enhanced"` (`lex.go:1751-1753`): `identifiers[pragma[1:]] = identifiers[pragma]`
- `pragma "$keyword"` and `-$keyword` (`lex.go:1764-1771`): adds/removes
  bare-keyword spellings.

Solution: `yyLex` gets its own `identifiers` and `num2ident` maps, copied
from the package defaults at `newLexer` time.

```go
type yyLex struct {
    // ... existing fields ...
    identifiers map[string]int
    num2ident   map[int]string
}

func newLexer(path string, data []byte, defs *definitions.Definitions) *yyLex {
    // ... existing init ...
    x.identifiers = make(map[string]int, len(identifiers))
    for k, v := range identifiers {
        x.identifiers[k] = v
    }
    x.num2ident = make(map[int]string, len(num2ident))
    for k, v := range num2ident {
        x.num2ident[k] = v
    }
    // ... rest of newLexer ...
}
```

Then update:

- `lex.go:163` (`init()`): leave as-is; it populates the package defaults.
- `lex.go:1601` (`getIdentifier`): `identifiers[s]` -> `x.identifiers[s]`
- `lex.go:1751-1753`, `1764-1771` (`pragma` cases): operate on
  `x.identifiers` only.
- `lex.go:259-263` (`token.String`): currently reads `num2ident`; this
  method is called for debug/trace output where the lexer is in scope
  via the token's path/data, but `token` doesn't carry a `*yyLex`.
  Either (a) add `*yyLex` to `token`, or (b) accept that debug
  stringification uses the package defaults (acceptable -- debug-only).
- `lex.go:1843` (`pragma "$keyword"` lookup): `if _, ok := identifiers[string(name)]; ok` in `#define`
  validation -- replace with `x.identifiers`.  This one is in `cpp`
  (lex.go:1776), where `x` is in scope.

Verify every `identifiers[` and `num2ident[` reference is migrated:

```
grep -n "\bidentifiers\[\|\bnum2ident\[" script/*.go
```

### 3.7 Phase 7: Concurrent test

Add `script/lslparse_concurrent_test.go`:

```go
package script

import (
    "sync"
    "testing"
    "time"

    "github.com/quark-idlemind/elsl/script/definitions"
)

// TestConcurrentParse runs the same test inputs in parallel to verify
// that *LSLParse instances do not share mutable state.  Run under -race.
func TestConcurrentParse(t *testing.T) {
    defs, err := definitions.Load(definitions.Source, definitions.Cache, time.Hour*24)
    if err != nil {
        t.Fatal(err)
    }

    inputs := []string{
        `default { state_entry() { llOwnerSay("a"); } }`,
        `default { state_entry() { llOwnerSay("b"); } }`,
        // 'enhanced' pragma mutates the per-yyLex identifier table copy;
        // ensures the per-parse copy is isolated from peers.
        `#pragma enhanced
default { state_entry() { integer i = 1; llOwnerSay((string)i); } }`,
    }

    var wg sync.WaitGroup
    for i := 0; i < 8; i++ {
        for _, in := range inputs {
            wg.Add(1)
            go func(src string) {
                defer wg.Done()
                p := New(defs)
                r := p.Parse("test.lsl", []byte(src))
                if r.Fatal {
                    t.Errorf("parse failed for %q: %v", src, r.Errors)
                }
            }(in)
        }
    }
    wg.Wait()
}
```

Run with:

```
cd script && go test -race -run TestConcurrentParse
```

Then run the full suite under `-race`:

```
cd script && go test -race ./...
```

The latter is the real validation; expect to find missed races.

---

## 4. Tricky areas and what to watch for

### 4.1 `initScope` calls `eventSources = map[string]*Source{}`

Currently at `scope.go:109`.  After migration this needs to set
`x.eventSources` (where `x` is the surrounding `*yyLex`).  But
`initScope` is a method on `*yyLex`, so this is just
`x.eventSources = map[string]*Source{}`.  Already easy.

### 4.2 `Scope.Lookup` calls `eventSources[name]`

`Scope` has `s.lex` (which is `*yyLex`).  Replace with `s.lex.eventSources[name]`.

### 4.3 `(*Script).Obfuscate` reads/writes `renameMap`

`Script` is reachable from `s.yy.lex` (where `yy yySymType`).  But
`Script` is sometimes accessed *after* parse via the `Result`.  The
`renameMap` is per-parse; it's set by both the `#preserve` cpp directive
during parse and by `(*Script).Obfuscate` (called from main.go *after*
parse).  Both have a `*yyLex` reachable.

If `Script.Obfuscate` is ever called on a `Script` whose `yy.lex` has
been GCed... no, the `yyLex` is kept alive by AST node references.  Safe.

### 4.4 `#pragma obfuscate` mutates global `Obfuscate`

Today (`lex.go:1754-1758`) the obfuscate pragma writes four package
vars.  After migration:

```go
case "obfuscate":
    x.obfuscate = true
    x.space = ""
    x.newline = ""
    x.indent = ""
```

Surface the post-parse state back to the caller in two ways:

1. `(*LSLParse).Parse` already copies `lex.obfuscate` back to `p.Obfuscate`
   at the end (see §3.3).  The caller's `LSLParse` instance reflects what
   the parsed script asked for.
2. For callers who only retain the `Result`, also expose it there:

   ```go
   type Result struct {
       // ... existing fields ...
       Obfuscate bool
   }
   ```

   `results()` (`lex.go:452`) sets `r.Obfuscate = x.obfuscate`.

`main.go` reads `p.Obfuscate` after the call (simpler than reading
`r.Obfuscate`).  Either works.

### 4.5 `yyToknames` and the `INTEGER..INITIALIZER` range

`token.String` (`lex.go:259`) reads `yyToknames`, which is generated
by goyacc.  Generated code is off-limits to edit.  This is fine; we
only need to fix the `num2ident` reference at `lex.go:256`.

### 4.6 `aliases` package-level var is dead

Confirmed via grep: `script/lex.go:23` declares
`var aliases = map[string]string{}` but no code outside that line ever
reads or writes the package-level name.  The `aliases` used in
`optimize-expand.go:6` is a local variable.  The `aliases` field on
`yyLex` (line 326) is the live one.  Delete the package-level line.

### 4.7 Generators

`script/generators/` contains Go programs that emit `grammar.go`,
`types_generated.go`, etc.  Verify none of them reference the symbols
being deleted (`maxloop1`, `ResetLabels`, etc.):

```
grep -rn "ResetLabels\|ResetVars\|maxloop1\|maxloop2\|tloop" script/generators/
```

Expect empty output.  If non-empty, treat as a stop-and-think moment.

### 4.8 `False`/`True`/`ZeroInt`/etc. singletons (§6.2 below)

39 references across 4 files.  Defer the full migration to a separate
PR; for the LSLParse PR, just move them onto `yyLex` and update the
references to read from the yyLex chain.  See §6.2.

### 4.9 `grammar.go` (generated by goyacc) -- two real races, both fixable

`grammar.go` cannot be edited (it is regenerated by `goyacc`), but it
must be audited for package-level mutable state that goyacc emits.

**Read-only tables (safe; no action needed):**
`yyToknames`, `yyStatenames`, `yyExca`, `yyAct`, `yyPact`, `yyPgo`,
`yyR1`, `yyR2`, `yyChk`, `yyDef`, `yyTok1`, `yyTok2`, `yyTok3`,
`yyErrorMessages` are all `[...]` literal initializers, never mutated.

**Unused extension hooks (safe; no action needed):**
`yyTokenNames []string` and `yyStates []string` (`grammar.go:397-398`)
are declared as goyacc extension points for caller-supplied name tables.
Confirmed via grep that no code in this repo writes them.  Leave alone.

**Per-parse parser state (safe; already isolated):**
`yyParserImpl` (`grammar.go:1068`) is allocated fresh on every
`yyParse` call via `yyNewParser()` (`grammar.go:1201-1203`); its `lval`,
`stack`, and `char` fields are local to that allocation.  `Nerrs` and
`Errflag` inside the `Parse` method (`grammar.go:1212-1213`) are
function-local.  Concurrent `yyParse` invocations don't share parser
state.

**Real mutable globals -- TWO of them:**

```go
// grammar.go:1053-1056
var (
    yyDebug        = 0
    yyErrorVerbose = false
)
```

Both are written from our hand-written `Lex` method (`lex.go:694-697`):

```go
if Debug {
    yyDebug = 3
}
yyErrorVerbose = true
```

This write happens on **every token fetched** during a parse.  Under
`-race`, this is a data race even though `yyErrorVerbose` is always
written to the same value (`true`) and `yyDebug` is only written when
the caller's `Debug` flag is set.

**Fix:** wire both globals from a single `init()` in `lex.go`:

```go
// Debug controls verbose goyacc parser tracing.  Process-wide
// (because the generated parser keeps the trace level in a package-
// level yyDebug global).  Set before package init runs -- e.g. via a
// _test.go init() or by editing this var -- not at runtime.  Debug
// mode is therefore all-or-nothing for the process; concurrent parses
// share the same trace level.
var Debug = false

func init() {
    yyErrorVerbose = true
    if Debug {
        yyDebug = 3
    }
}
```

Delete the `if Debug { yyDebug = 3 }; yyErrorVerbose = true` block at
`lex.go:694-697`.  After this fix, neither `yyDebug` nor `yyErrorVerbose`
is written at runtime -- they're set once at program start and stable
forever.  `go test -race ./...` should report no races on these globals.

Debug mode is intentionally all-or-nothing for the process; per-instance
debug would require either editing the generated `grammar.go` or
serializing all parses behind a mutex, neither of which is worth it for
a diagnostic feature.

### 4.10 Tests that reset the world

Check whether any existing test code resets package globals between
runs (e.g. `labelIndex = 0`):

```
grep -n "labelIndex\|varIndex\|renameMap\|eventSources" script/*_test.go
```

If found, the test scaffolding may rely on specific counter values.
After migration, every test gets a fresh counter automatically; old
test resets become dead code and should be deleted.

---

## 5. File-by-file change list

This is the suggested commit ordering (one commit per phase).  Within
each phase, each file is a small focused diff.

**Phase 1 (delete dead code):**
- `script/optimize.go`: delete `maxloop1`, `maxloop2`, `tloop`, and
  the `if cnt > max*` blocks and commented `fmt.Printf` lines that use them.
- `script/optimize-elide.go`: delete `var _ = fmt.Printf`.
- `script/optimize-labels.go`: delete `ResetLabels`.
- `script/optimize-inline.go`: delete `ResetVars`.
- `script/lex.go`: delete `var aliases = map[string]string{}` at line 23.

**Phase 2 (counters and per-parse maps to `yyLex`):**
- `script/lex.go`: add `labelIndex`, `varIndex`, `eventSources`,
  `renameMap` fields to `yyLex`; initialize in `newLexer`.
- `script/optimize-labels.go`: `nextLabel` becomes `(x *yyLex) nextLabel()`.
- `script/optimize-inline.go`: `nextVar` becomes `(x *yyLex) nextVar()`.
- `script/optimize-cse.go`, `script/optimize-autoinline.go`,
  `script/optimize-labels.go`, `script/optimize-continue.go`,
  `script/optimize-inline.go`: all `nextVar()` and `nextLabel()` calls
  become `<yy>.lex.nextVar()` / `<yy>.lex.nextLabel()`.  Grep first to
  find every call site.
- `script/scope.go`: delete package-level `eventSources`; rewrite
  `initScope`, `Scope.add`, `Scope.Lookup` to use `s.lex.eventSources`
  (and similar).
- `script/display.go`: rewrite `(*Script).Obfuscate` to use a
  closure-captured `*yyLex.renameMap` (reachable via `s.yy.lex`).
- `script/lex.go:1833` (`#preserve` directive): write to `x.renameMap`.

**Phase 3 (LSLParse type and `(*LSLParse).Parse`):**
- new file `script/lslparse.go`: `LSLParse`, `New(defs)`,
  `(*LSLParse).Parse(path, input)`, `(*yyLex).applyConfig`.
- `script/lex.go`: add `verbose`, `showDebug`, `importPaths`, `indent`,
  `newline`, `space`, `obfuscate` fields to `yyLex`; populate via
  `applyConfig`.  Replace internal reads of the package vars with
  reads from `x.verbose`, etc.
- `script/lex.go`: add the `init()` that wires `yyErrorVerbose` and
  conditionally `yyDebug` (§4.9).  Delete the per-Lex write at
  `lex.go:694-697`.

**Phase 4 (delete the package-level `Parse` and config vars; update main.go):**
- `script/lex.go`: delete package `Parse(path, data, pragmas, defines, defs)`.
- `script/lex.go` / `script/types.go` / `script/types_util.go`: delete
  the now-unreachable package-level `Verbose`, `ShowDebug`,
  `ImportPaths`, `Indent`, `Newline`, `Space`, `Obfuscate`.  (Keep
  `Debug` -- it feeds `init()`.)
- `main.go`: rewrite to construct `script.New(defs)`, populate
  `p.Verbose`, `p.ImportPaths`, `p.Pragmas`, `p.Defines`, then call
  `p.Parse(path, data)`.  Read `p.Obfuscate` after the call instead
  of `script.Obfuscate`.  Remove the `script.Newline = ""` etc. block;
  set `p.Newline = ""` etc. directly instead.

**Phase 5 (formatting config on Script -- pick Option A or B):**
- If Option A: `script/types.go` adds `Newline`/`Space`/`Indent` to
  `Script`; rewrite every `String()` method to read from the Script
  via the AST chain.  ~40 sites; mechanical.
- If Option B: keep `Newline`/`Indent`/`Space` as package vars *only*
  for use by `String()` methods (they have no other readers after
  Phase 4).  `(*LSLParse).Parse` writes them at the start of each
  parse from `p.Newline` etc. -- still racy if two parses overlap
  with different formatting settings, but covers the single-parse
  case.  Document the limitation in `script/lslparse.go` godoc.

  Option B is the pragmatic compromise; document and ship.  File a
  follow-up issue for Option A.

**Phase 6 (per-parse identifier table):**
- `script/lex.go`: add `identifiers`/`num2ident` to `yyLex`; copy from
  package defaults in `newLexer`.
- Replace every reference to package `identifiers` and `num2ident`
  inside the package with `x.identifiers` / `x.num2ident`.

**Phase 7 (concurrent test + `Result.Obfuscate`):**
- new file `script/lslparse_concurrent_test.go`: see §3.7.
- `script/lex.go`: add `Obfuscate bool` to `Result`; set in `results()`
  (also surfaced via `LSLParse.Obfuscate` after `Parse` returns).

---

## 6. Out of scope (file follow-ups)

### 6.1 Deeper cleanups not blocked by this work

These are listed in `CodeReview.md` but should not be done in this PR
to keep the diff focused:

- Splitting `types.go` into category files.
- Consolidating `Inline()` and `AutoInline()`.
- Deleting the legacy `Sweep()` in favour of `WalkStates`.
- Sharing the body-iteration helper across MergeVars / ElideDeadInits /
  ReorderDecls.

### 6.2 AST singleton templates (`False`, `True`, `Zero`, ...)

The 39 references are in `lex.go`, `optimize-check.go`, `types.go`,
`types_util.go`.  Move them onto `yyLex` for this PR (they're
per-parse state) but file a follow-up to delete them entirely in
favour of constructor helpers like `newIntConst(0, yy)`.  See the
existing comment at `script/optimize-check.go:155` describing the bug
they have already caused.

### 6.3 `Result.Code int`

`Result` has a `Code int` field (`lex.go:353`) that nothing reads.
Out of scope for this PR; flag as cleanup.

---

## 7. Acceptance criteria

The PR is complete when:

1. `cd script && go build ./...` succeeds.
2. `cd script && go test` passes.
3. `cd script && go test -race ./...` passes.
4. The new `TestConcurrentParse` passes under `-race`.
5. `cd ~/lsl/eLSL && go build ./...` succeeds.
6. Running `./elslc <some.lsl>` produces byte-identical output to
   the pre-PR binary for at least one non-trivial input.  Suggested
   regression input: any existing test case from `script/test_cases/`
   with a `INPUT:` and `OUTPUT:` section.
7. `grep -rn "labelIndex\|varIndex\|ResetLabels\|ResetVars\|maxloop1\|maxloop2\|tloop" script/`
   returns no package-level definitions (only the new `yyLex` fields).
8. `grep -rn "^var eventSources\|^var renameMap\|^var aliases" script/`
   returns no results.
9. `grep -n "^func Parse\b\|^var Verbose\b\|^var Obfuscate\b\|^var ImportPaths\b" script/*.go`
   returns no results (these symbols are gone; only `LSLParse` fields
   remain, plus `var Debug` and -- if Phase 5 Option B was used --
   `Newline`/`Indent`/`Space`).
10. `grep -n "yyDebug\b\|yyErrorVerbose\b" script/*.go | grep -v grammar.go`
    returns only the assignments inside `init()` (no runtime writes).

---

## 8. Estimated effort

Reading the codebase first: 1-2 hours (this plan is large but the
underlying code is well-organized).

Phase 1 (deletes): 30 minutes.
Phase 2 (counter migration): 1-2 hours -- mostly grep-and-replace.
Phase 3 (LSLParse type + init wiring): 1.5 hours.
Phase 4 (delete package-level Parse + globals, update main.go): 1 hour.
Phase 5 Option B: 30 minutes (configure per-parse formatting copy).
Phase 5 Option A: 3-4 hours -- touches every String() method.
Phase 6 (identifier table): 1 hour.
Phase 7 (concurrent test + Result.Obfuscate): 30 minutes.

Total: 6-8 hours if Option B; 10-12 hours if Option A.

Recommend shipping Option B first to unlock concurrent test runs,
then a follow-up PR for Option A.
