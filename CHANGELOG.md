# Changelog

Notable changes to eLSL.  Dates are the day the work landed on `main`.

Entries say what changes for someone compiling scripts, so a fix that only
moves bytes around is summarised rather than itemised.  Where a rule about
Second Life is stated, it was measured against the live grid, not taken from
the documentation -- twice in this release the documentation was wrong.

## v0.10.1 -- 2026-07-27

### Added

- **A state change may now appear anywhere in a global function.**  SL accepts
  one only in some positions -- its checker walks statement lists, bare blocks
  and both branches of an `if`/`else`, and never descends into an `if` without
  an else or a loop body -- so elslc wraps a state change SL would refuse in
  `if (1) { ... }`, the smallest transparent change that works.  Only the
  statement is wrapped, never the function body, so declarations and returns
  stay where you put them.  See "State Changes" in the README.
- `elslc --version` prints the release, the commit it was built from, and when.
  `make` stamps the version from `git describe`.

### Fixed

- **Global initializers that read a later global no longer compute garbage.**
  `string a = "X" + b;` above an unfoldable `b` silently produced `a == "X"`.
  Hoisted initializers now run in dependency order; a cycle is an error, and a
  forward reference whose initializer has side effects is reported rather than
  silently reordered.
- **A compiler-minted label can no longer collide with one the script wrote.**
  A script using `@L_00001` and `$break` could emit two labels of one name --
  under `--noopt` with exit 0 and no diagnostic -- which SL refuses to compile.
- **`vector /= rotation` had the wrong result type**, so `vector w = (v /= r);`
  was refused (SL compiles it) and `rotation q = (v /= r);` was accepted (SL
  refuses it).  A table test now holds every assignment row to the rule that an
  assignment yields its left operand's type.
- **`state X;` naming a state that does not exist is now a compile error**
  instead of an upload failure.
- **A script with no states is now a fatal error.**  It used to print nothing
  and exit 0, so a build could ship an empty file.
- **Code after a state change is no longer elided.**  Nothing after one runs,
  but SL's all-paths-return check is syntactic: eliding removed the `return` it
  looks for, and `integer f(integer x) { state two; return 1; }` failed with
  "missing return statement".
- **The optimizer no longer folds away an always-true `if` that guards a state
  change in a function** -- `if (1) { state two; }` is the idiom for changing
  state from a function, and folding it emitted a script SL refuses.
- **An incomplete definitions cache no longer fails the compile.**  elslc names
  every builtin it knows in its internal side-effect declarations, but resolves
  them against `lsl_definitions.yaml`, which is fetched and cached separately
  and may legitimately not define one -- an older cache predating a new builtin.
  That produced hundreds of `$noSideEffect: unknown identifier` errors and no
  output, with nothing the author could do about it.  An unresolved *generated*
  declaration is now skipped and the builtin keeps the safe (side-effecting)
  classification; a `$noSideEffect` you wrote yourself still errors on a typo.
- Two grammar sites shared one AST node between slots (the literal `1`/`0`
  singletons used by `for()` and `$range`, and the lvalue in the `&=`, `|=`,
  `^=`, `<<=`, `>>=` desugarings).  A node has one parent, so this was a latent
  miscompile; `Script.SharedNodes()` now detects the class.

### Changed

- `--help` wording fixes ("do not optimize", "pretty print", "cross reference").
- `make` no longer hands back a stale binary: the phony targets are declared as
  such, so `make elslc` rebuilds instead of finding the file already there.
- Emitted output changes for scripts that change state inside a function (the
  `if (1)` wrapper) and for scripts with code after a state change (it is kept).
  A surviving assignment after a state change also stops that variable folding
  to a constant, so such scripts may grow slightly.
- **`--comment` output now carries two provenance lines** above the embedded
  source, recording which elslc produced it and when it ran:

  ```
  //:: elslc built 2026-07-27 16:56:28 CDT from 1fe2c39 (clean)
  //:: compiled 2026-07-27 16:56:28 CDT
  ```

  `//::` is a reserved *signature comment*: a comment about a script rather than
  part of it.  It travels to the viewer -- which is the point, it says when that
  file was last written -- and is stripped from anything that archives or
  compares the script, so elslhelper's store still deduplicates identical code
  and a recompile that changed nothing does not churn the mirror.

### Notes

- The state-change wrapping leans on a quirk of SL's checker rather than a
  documented feature.  It is a durable one -- many live scripts already depend
  on it, and Linden Lab treats any deviation from how LSL works on Mono today
  as a bug to fix -- but `$inline` remains the quirk-free way to change state
  from a function.
- The simulator models a state change inside a FUNCTION incorrectly.  SL defers
  it -- the function returns, the rest of the event handler runs, and the switch
  happens at the end -- while `elslsim` aborts the handler at the state change.
  A state change directly in an event aborts immediately in both.  Measured
  in-world; tracked as divergence D49.  It affects `--sim` output for scripts
  using the new feature, not the code elslc emits.
- `TestLLEuler2Rot` fails on Intel macOS by 1 ULP.  It is a platform
  floating-point difference, accepted and unrelated to script correctness.

## v0.10.0 and earlier

Release notes live in the annotated git tags (`git show v0.10.0`).
