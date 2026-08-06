NEW -- "an LSL script must have at least a default state" is still enforced only by `cmd/elslc`; `script/` cannot say it without a way to tell a whole script from a fragment

This is the REMAINDER of T31.  The half that could be fixed without new API has
been: `CheckStates` no longer returns early on `s.States == nil`, so `f() { state
two; }` now reports E1025 whether or not the file happens to declare a `default`
state, and `LSLParse.Parse` no longer hands a library consumer a clean `Result`
for it.  That closes the M7 asymmetry T31 named.

What is left is the other claim, and it is genuinely a different one: not "you
named a state that does not exist" but "this file is not a whole script".

## Why it cannot move as it stands

`script/` is asked to parse fragments all the time and has no way to know it is
looking at one:

  - 386 of the 2364 `INPUT:` blocks in `script/test_cases` contain neither
    `default` nor `state ` -- e.g. `test-len` case `err-len1`, whose whole input
    is `integer a = $len("a", "b");`
  - `cmd/elslc/main_test.go` pins the driver message in `TestRunNoStates` (three
    shapes), `TestRunNoStatesAsComment` (the `--errors` comment form elslhelper
    relies on) and `TestRunCXRefNoStates` (`--cxref` stays usable on a state-less
    include file).

## What the fix needs

An `LSLParse.RequireStates bool`, copied into the lexer by `applyConfig` and
consulted where `CheckStates` now builds its empty `defined` map.  `cmd/elslc`
sets it -- but NOT unconditionally, and this is the part that makes it more than
a move:

  - `--cxref` and `--decode` are query modes that emit no code and return before
    the driver's current check; `TestRunCXRefNoStates` pins that.
  - `--pp` skips Translate entirely, so `CheckStates` never runs on that path at
    all and the driver check would still be needed for it.  Whether `--pp`
    SHOULD refuse a fragment is an open question -- today it does, because the
    driver check does not exempt it, and reformatting an include file is a
    reasonable thing to want.

So the flag has to be set from the same predicate that decides "elslc is about
to emit a script", which today is spread across the early returns of `run()`.
Deciding that predicate is the work; the library side is four lines.

## Also settled by this batch

`E4041` is confirmed dead as a user diagnostic -- zero firings over the whole
suite (which does exercise the shielding: 21 wrappers applied) and over 984
corpus files, and `ShieldStateChanges` runs immediately before `CheckStates` on
both paths asking the identical predicate about the identical nodes.  It was NOT
retired: the arm is the only thing standing between a shielding failure and an
upload SL refuses, so it was re-aimed as an internal-invariant assert and is
tested as one (`TestCheckStatesUnshieldedIsInternal`).

---

Filed 2026-08-06 by the batch-20 agent, from T31.
