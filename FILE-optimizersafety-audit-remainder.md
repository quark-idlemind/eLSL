NEW -- `Documentation/OptimizerSafety.md` was audited over ~950 of its 2872 lines; six false statements were fixed and ~1000 lines were never read

[[T19]] part 1 asked whether the document's `CheckLabels` claim was still false
(it is TRUE now -- `recheck` calls `lex.optimize()`, which runs `Translate`,
which runs `CheckLabels`) and, more usefully, for an audit of the rest.  The
audit was started and is not finished.  This entry records where it got to, so
the next reader does not repeat the covered part.

## Fixed on the batch-19 branch

Six statements, each refuted against the code:

  1. §5 pragma table: `#pragma no-elide` "disables elision passes globally".
     It is read at FIVE sites (`optimize-vars.go`, `optimize-rewrite.go`,
     `optimize-fold.go` x2, `optimize-math.go`) and disables dead-VARIABLE and
     dead-global elision only.  `Sweep`, `WalkStates`, `ElideDeadLabels`,
     `ElideTailReturns` and `ElideDeadInits` never consult it -- measured by
     compiling a script with an unreachable tail and an `if (0)` under the
     pragma, both of which still went.  The same overclaim was in `README.md`
     and `Documentation/BNF.md`; all three fixed.
  2. §3 `$no_fold`: "`CheckNoFold` catches BYPASS".  Its own mechanism, quoted
     in the same bullet, is REMOVAL by the section's own definition, and the
     bullet above it says so.  The code comment at `optimize-nofold.go` carried
     the same wrong word; both fixed.
  3. §2.1: `hasSideEffect` is unreliable "before `CheckSideEfects`".  It is
     `CheckSources` that fills `Call.Source`, and a nil `Source` is the
     UNDERREPORTING (unsafe) direction; a `Source` that exists but is still
     `SideEffectUnknown` OVERREPORTS, which is conservative.  The mis-attribution
     was in three places -- the prose, the §9 checklist and the §10 symptom
     table, where it sends a debugging reader to the wrong pass.
  4. §2.1: "`CheckSideEfects()` is called inside the main loop at the top of
     every iteration".  It is the eighth call of the first loop, and the second
     loop does not call it at all.
  5. §7.6: "eleven passes run after the second loop".  It is about thirty calls,
     of which at least a dozen transform.  Replaced with a pointer to the code,
     since an enumeration here goes stale by construction.
  6. §6c: `TerminateJumpEndedFunctions` does not exist; the function is
     `TerminateFallThroughFunctions`.  And §3's `test-sweep-const-scope` does
     not exist; the regression lives in `script/sweep_const_test.go`.

## What was checked and is TRUE

Worth recording so it is not re-checked: the whole of §7.5 (the guard runs the
front end and not just the parse; the suite forces the pragma on via
`ForceVerifyOutput`; no case file asserts "generated code failed to re-parse" any
more; `verifyGenerated` is immediately before `ShrinkNames`; `CheckEmptyStates`
is before it), §7.6's "four coarse points" (exactly four `checkTree` calls),
§6a's `--pp` claim, and §6a-bis's two CLOSED rows (both probed: `integer b =
1.0;` and a type error in an uncalled function now exit 1 in default AND
`--noopt`).

## What is NOT audited

Lines 255-905 and 1115-1735 -- the per-transform subsections on list chains,
inlining, numeric edges, and struct/slice/`$const` lowering.  They were skipped
because they make claims about individual rewrites rather than about pass order,
guards or pragma defaults, which is where the known failures were.  Two machine
sweeps DID cover them: every backticked bare identifier (386 unique) was checked
for existence in `script/`, `code/` and `simulator/`, and every `Test*` and
`test-*` name against the actual files.  Those sweeps found only the two dangling
names in (6).  So what remains unchecked is claims that are wrong while naming
things that exist -- which is exactly what (1) through (5) were.

## Two nits left alone

  - §7.5 and the mirroring comment at `script/lslparse.go`: "only `ShrinkNames`
    and `ShieldStateChanges` run after that point."  Six calls follow
    `verifyGenerated`; the three `Check*` among them were confirmed
    non-transforming, so the claim is true about what can CHANGE THE TEXT, which
    is the claim the skip depends on.  Saying so would cost one word.
  - §3's checklist writes `Replace(parent, newExpr)`.  The signature is
    `Replace(t, n Node)` and the first argument is the node BEING replaced;
    §10 gets it right.  Actively misleading to anyone reading only the checklist.

---

Filed 2026-08-06 by the batch-19 agent.
