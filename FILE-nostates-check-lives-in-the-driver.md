NEW -- "an LSL script must have a default state" is enforced by `cmd/elslc`, not by the language, so `script.Parse` accepts a script that references an undefined state

This is [[T18]] part 1, verified and costed.  It is filed separately because the
fix is not the one-line move the entry implies: `script/` cannot make the check
unconditional without breaking every state-less fragment it is asked to parse,
and 386 of the suite's own 2364 cases are exactly that.

## Repro

    $ printf 'f() { state two; }\n' | elslc /dev/stdin
    /dev/stdin: no states defined; an LSL script must have at least a default state
    exit 1

    $ printf 'f() { state two; }\n' | elslc --errors /dev/stdin
    // /dev/stdin: no states defined; an LSL script must have at least a default state
    f() {
        if (1) {
            state two;
        }
    }
    exit 0

`--errors` prints that line only when `len(r.Errors) == 0` (`cmd/elslc/main.go`
around :423), so the second run proves the `Result` came back CLEAN: no error,
no warning, and a populated `Result.Script`.  A library consumer calling
`LSLParse.Parse` gets that Result and nothing else.

Add a `default` state and the language does have something to say:

    $ printf 'f() { state two; }\ndefault { state_entry() { f(); } }\n' | elslc /dev/stdin
    /dev/stdin:1:6 E1025: state two is not defined
    exit 1

So whether E1025 is reported depends on whether a `default` state happens to
exist, which is the M7 signature the audit named: `CheckStates`
(`script/optimize-states.go`) returns early on `s.States == nil`, and E1025 fires
on ABSENCE from the very table that guard tests.

## Why it is not a move

`CheckStates` is the natural home -- it is the pass named for state validity and
it already runs on both the optimized and the `no-optimize` paths.  But making
it refuse a state-less script refuses every state-less INPUT, and `script/` is
asked to parse those all the time:

  - 386 of the 2364 `INPUT:` blocks in `script/test_cases` contain neither
    `default` nor `state ` -- e.g. `test-len` case `err-len1`, whose whole input
    is `integer a = $len("a", "b");`
  - `cmd/elslc/main_test.go` has four cases pinning the driver message
    (`TestRun...NoStates`, `TestRunNoStatesAsComment`), and
    `TestRunCXRefNoStates` pins that `--cxref` stays usable on a state-less
    include file.  That last one is why the check ended up in the driver.

So the fix needs a way for a caller to say "this is a whole script" rather than
"this is a fragment": an `LSLParse` field (`RequireStates bool`, set by
`cmd/elslc`) or a pragma.  Until there is one, `script/` has no basis for the
refusal and the disagreement between the library and the tool stands.

## A second finding from the same read: E4041 is dead

`E4041` ("may not change state" in a function) is at
`script/optimize-states.go:82` and is unreachable.  `ShieldStateChanges` runs
IMMEDIATELY before `CheckStates` on both paths (`script/optimize.go:321-322` and
`:504-505`) and wraps every unshielded `*SwitchState` in a function in
`if (1) { ... }`, after which `shieldedFromStateCheck` is true for all of them.
The only way to reach the diagnostic is through `ShieldStateChanges`' own
E7023 "could not shield" failure path.  There is no test anywhere for E4041 --
`grep -rl "may not change state"` matches only `optimize-states.go` and
`diagnostics.go`.

Decide whether E4041 is retired or whether the shielding is what should be
conditional; do not leave a diagnostic whose call site cannot fire, which is the
[[M8]] shape.

---

Verified 2026-08-06 by the batch-19 agent against `a1dbb8b`, from T18's report.
