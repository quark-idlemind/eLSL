# Tasks

Open issues, newest survey first.  Status vocabulary: NEW (not started),
STARTED, CODED, TESTED (verified to 100%), DONE.

Everything below was reproduced against `5a70bf3`+ (the branch tip after the
2026-07-25 audit session and its review) unless the entry says otherwise.
`lslcomp` is the ground-truth SL front end; "emits" always means what lslparse
writes, which is what Second Life actually compiles.

Entries that also appear in `Audit-2026-07-25.md` name the section there rather
than repeating its detail.

---

## Correctness -- lslparse refuses valid input

### T1. Labels are scoped per BLOCK by SL, per FUNCTION by lslparse  -- NEW

lslparse rejects valid LSL, including LSL it emitted itself.

```lsl
default {
    state_entry() {
        integer i = 1;
        { if (i) jump L;  @ L;  llOwnerSay("one"); }
          if (i) jump L;  @ L;  llOwnerSay("two");
    }
}
```

`lslcomp` accepts it; lslparse answers `duplicate label L in one event or
function`.  Two labels in the *same* block do collide and SL says so, so
`CheckLabels` is right to reject that -- it is the block nesting it ignores.

Reachable from lslparse's own output: independent lowerings in one function can
each mint `L_00001` at different nesting depths, and 29 of 291 emissions in an
external-corpus sweep failed to re-parse this way.  `lslcomp` accepts all 29, so
nothing wrong ships; the cost is a broken emit-then-recompile invariant and a
confusing error on valid input.

*Fix:* scope the duplicate check to the enclosing block, matching SL.
*Detail:* `Audit-2026-07-25.md`, P1.

### T2. False "missing return statement" on valid eLSL  -- NEW

```lsl
$inline integer imax(integer a, integer b) { if (a > b) return a; return b; }
integer f2(integer p0) { if (TRUE) { return imax(p0, 1); } return 6; }
default { state_entry() { llOwnerSay("RESULT: f2 " + (string)f2(5)); } }
```

`lslparse` refuses with `f2: missing return statement` and emits nothing;
`--noopt` compiles it and `lslsim` runs it.  Needs all three of a constant-true
`if`, an `$inline` call as the returned expression, and a trailing `return` the
optimizer removes as unreachable -- `CheckReturns` then sees a body it believes
can fall through.

A refusal, not a miscompile.  Still reproduces at the branch tip.
*Detail:* `Audit-2026-07-25.md`, R1.

### T3. `$inline` in a loop condition is a hard error  -- NEW

```lsl
$inline integer imax(integer a, integer b) { if (a > b) return a; return b; }
default { state_entry() { while (imax(g, 1) && 0) { g = 0; } } }
```

`$inline function imax() could not be inlined at this call site`, exit 1.  The
same call in an `if`, an argument, an initializer or a `&&`/`||` operand is
fine; only the loop-condition position fails.  `autoInLoopCond` correctly
refuses the general strategy there (the setup would run once before the loop and
leave the result stale), but a forced `$inline` has no fallback, so the compile
dies instead of emitting a real function.  Fired on ~7% of randomly generated
programs.

*Fix:* emit the callee as an ordinary function at that call site, or hoist the
condition into the loop body.  Either beats refusing the program.
*Detail:* `Audit-2026-07-25.md`, R2.

## Correctness -- lslparse reports success on bad output

### T4. A script with no states emits nothing and exits 0  -- NEW

```
$ printf '// just a comment\n' > c.lsl && lslparse c.lsl; echo $?
0            # and no output at all
```

`Script.HasStates` exists and its doc comment says "An lsl script must have
states in order to compile", but nothing calls it.  `cmd/lslparse/main.go`
prints `r.Script` and returns 0 whenever `len(r.Errors) == 0`; an empty script
renders as the empty string.  A build script sees success and ships an empty
file.

Reachable in practice -- any source whose body is entirely commented out lands
here.  A genuine syntax error is handled correctly (exit 1), so this is
specifically the no-states case.

*Fix:* make "no states" a fatal error, or at minimum refuse to exit 0 with an
empty emission.
*Detail:* `Audit-2026-07-25.md`, P2.

## Testing and infrastructure

### T5. `go test -race ./script` fails on the layout globals  -- NEW

`TestBasic` runs its cases as parallel subtests; each calls `Parse`, which writes
the package-level `Newline`/`Indent`/`Space`, while a peer's render reads them
(`indent()`, `types_util.go`).  Every subtest uses identical values so the output
is correct, but the detector is right and the suite fails.

`LSLParse`'s doc comment documents the limitation and offers "use identical
settings or serialize such calls" -- which is exactly what the suite does, and it
is still a race.  The practical cost is that `-race` cannot validate concurrency
work on this package without wading past a known failure (`-run` a single test to
work around it).

Distinct from `emitGlobalInit`, fixed in `6c7718b` by having `Script.Bytes` hold
`formatMu`: that flag was toggled mid-render, so identical settings did not save
it.

*Fix:* pass the layout through the render instead of via package globals, which
also retires the `formatMu` dance in `FormatAttributed`.
*Detail:* `Audit-2026-07-25.md`, P3.

### T6. `cmd/lslparse` and `cmd/lslsim` tests are not hermetic  -- NEW

`go test ./...` fails 9 tests in `cmd/lslparse` and 3 in `cmd/lslsim`, all with
several hundred lines of `$side effects$:N: $noSideEffect: unknown identifier
llAbs` etc.  `cmd/lslparse/main_test.go` sets `HOME` to a temp dir (21 sites), so
the definitions cache at `$HOME/.cache/lslparse/lsl_definitions.yaml` is
unreachable and the builtin table never loads; the built-in side-effect
declarations then fail to resolve.  `cmd/lslsim/main_test.go` does not set `HOME`
and fails the same way, so its cause needs its own look.

Pre-existing and unrelated to any recent change (identical at `5a70bf3`), but it
means `go test ./...` is not a usable gate -- only `go test ./script` is.

*Fix:* give the cmd tests a definitions fixture (`definitions_test.go` already
has a `minimalCache` constant to model on) instead of depending on a populated
user cache.

### T7. Installed binaries are stale  -- NEW

`~/bin/lslparse` and `~/bin/lslsim` are from 2026-07-23, predating the whole
2026-07-25 audit session and its review.  `automate`/`autobench` resolve these
from `PATH`, so any in-world measurement run against them tests old code -- the
installed `lslsim` still has the folded-vector `<<nil>` defect fixed in
`827bd32`.

*Fix:* `make install` before the next benchmarking or in-world session.

## Hygiene

### T8. Machine-specific absolute paths in tracked files  -- NEW

Roughly a dozen tracked files cite paths on one development machine:
`Documentation/CILCostModel.md` (3), `script/cilcost_test.go`,
`sl_bench/results.md`, `sl_bench/verify-listsem.lsl`, `script/plans/*.md`,
`simulator/Fix-Plan.md`, and `Audit-2026-07-25.md:315`, which names a *different*
user's home directory.

Distinct from the user-script scrub finished in `b741806`: these are tool
locations rather than someone's scripts, which is why `hygiene_test.go`
deliberately does not ban `/Users/` outright -- a check that fired on them would
be switched off within a week.  Still worth settling, and the guard's pattern
list should grow to cover whatever convention replaces them.

*Fix:* decide on a convention (a named env var, or "wherever you checked it
out"), apply it, then extend `hygienePatterns`.

### T9. Untracked files awaiting a decision  -- NEW

- `Documentation/optimization-matrix.html` -- untracked in the main repo,
  predates the review.  Checked for user-project references while scrubbing and
  it is clean ("production eLSL corpus", no path or script name), so it can be
  committed as-is if it is meant to be kept.
- `.claude/scheduled_tasks.lock` -- a runtime lock file showing as untracked in
  the nested `.claude` repo; belongs in that repo's `.gitignore`.

## Missed optimization (minor)

### T10. `$warn` as a braceless body leaves an empty `if`  -- NEW

```lsl
integer g;
default { state_entry() { g = (integer)llFrand(2); if (g) $warn("dep"); ... } }
```

emits `if (g) { }`.  `CheckWarns` replaces the directive with an
`EmptyStatement` -- correct, and deliberate: the `NoStatement` it used to emit
printed nothing and let the dangling `if` swallow the following statement
(fixed in `14f56bd`).  The residue is an ordering artifact: `CheckWarns` runs at
`optimize.go:272`, after the `Optimize1()` fixpoint loops at 218 and 250, so the
empty branch it creates is never revisited.  A hand-written `if (g) { }` in the
same script *is* removed.

Costs a few bytes and only in scripts using `$warn`, so it is low priority --
noted because the code comment at the substitution site now describes the
symptom and this explains it.

*Fix:* run the branch elision once more after `CheckWarns`, or have `CheckWarns`
drop the enclosing `if` when the body becomes empty and the condition is pure.
