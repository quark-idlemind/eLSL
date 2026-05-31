# Optimizer Consolidation Plan

Goal: find places where an optimizer (or a Translate-time lowering) does work
that a *later* pass already does, and move the work to the single later pass.
The emitted LSL must never get larger; a consolidation may *expose* a previously
hidden win, which is welcome. Where output can change, the change is verified
with the built-in CIL estimator: compare `(*Script).CILScriptCost().Total`
(see `script/cilcost.go`) across the `script/test_cases` corpus before and
after, and require it to never increase.

Status legend per item:

* TAG: `neutral` (emitted LSL byte-identical) or `changing` (output may change,
  must be CIL-equal-or-smaller).
* RISK: rough implementation risk.
* Each item is independent; approve them individually.

---

## Pipeline recap (current order)

Translate (once): ExpandAlias, ExpandPragmas, ExpandForSimple, ExpandConst,
ExpandRange, ExpandLen, ExpandStructs, CollectInits, BasicChecks, SetTypes,
ExpandSwitchAndSlice, ExpandLeftToRight, CheckSources, CheckSwitchesAndSlices,
**FixBreaks**, **FixContinues**, inlineForced.

Optimize loop 1 (to fixpoint): **Optimize1**, **Rewrite**, CheckUndefined,
CheckSideEfects, CSENullaryBuiltins, ExpandPureAndIf, FoldStructInit,
FoldWriteChains, FoldGlobalWriteChains, CheckVars, [AutoInline].

Then CheckErrors, CheckInit.

Optimize loop 2 (to fixpoint): Optimize1, Rewrite, FoldStructInit,
[ElideUnusedAssignments].

Final (once): **WalkStates**, CheckVars, MergeVars, ElideDeadInits, ReorderDecls,
HoistConstants, RewriteListAppends, RewriteListLiterals, CheckGlobalConstants,
CheckReturns, **Simplify**, **ElideDeadLabels**, UnusedParams, ShrinkNames.

Two passes own "drop a no-op control-flow construct" today: `ElideDeadLabels`
(drop a label nothing jumps to) and the `jump X; @X` rule inside `Optimize1`.
Several earlier passes hand-produce or hand-remove jumps to avoid leaning on
them. That is the core of this plan.

---

## C1 -- Generalize the `jump X; @X` rule (decouple jump-drop from label-drop)

TAG: `changing` (exposes a currently-missed win) -- RISK: low -- **DONE**

DONE (2026-05-30). Implemented as the clean decoupled design: Optimize1
(`script/optimize-const.go`) drops *only* the redundant jump (no jump-count
bookkeeping); ElideDeadLabels owns all label removal and now runs **inside both
optimize loops** (`optimize.go`) as well as once at the end. Running the
dead-label pass in the loop is what makes the decoupling correct -- a label
freed by removing its last jump is reaped promptly, so the emptied body is seen
by the remaining loop passes (preserving e.g. a `foo()` elision). The
end-of-loop run is still needed because loop *break* labels are not real Label
nodes until Simplify lowers them.

(First sketch -- "drop the jump, let the *end-of-pipeline* ElideDeadLabels
remove the label" -- was wrong: the dead label survived the whole loop, lost
downstream elisions, and could be buried by Simplify as a bare loop body the
scan cannot reach. Moving ElideDeadLabels into the loop fixes all three.)

Tests: `test_cases/test-continue` case "trailing continue drops jump even with
other continues" (the newly exposed win). CIL check: demo snippet 789 -> 785
(one fewer jump); full `test_cases` corpus output unchanged (suite green), so
corpus CIL total unchanged-or-smaller.

---

Original sketch (kept for context):

Today, `Optimize1` (`script/optimize-const.go:253-278`) removes a
`jump X; @X;` pair, but only `if count == 1` (no other jump targets `X`), and it
removes *both* statements at once.

That conflates two independent facts:

* A `jump X` immediately followed by its own label `@X` is **always**
  removable -- falling through reaches exactly where the jump went, regardless
  of how many other jumps target `X`.
* The label `@X` is removable only when nothing targets it -- which is already
  `ElideDeadLabels`' job (`script/optimize-labels.go:26`).

Proposed change: in that `Optimize1` block, drop just the redundant *jump*
unconditionally when it is immediately followed by its target label; do not
touch the label. `ElideDeadLabels` (run once at the end) then removes the label
if the jump we just dropped was its last reference -- giving byte-identical
output in the old `count == 1` case.

Newly exposed win (the `count > 1` case): a loop body ending in a `$continue`
when the loop has two or more `$continue`s. `FixContinues`
(`script/optimize-continue.go`) turns each `continue` into `jump L` and appends
`@L` at the body end, so the trailing one becomes `...; jump L; @L;` with
`count >= 2`. Today that trailing `jump L` survives; after C1 it is dropped and
`@L` stays (still targeted by the other continue). Net: a few bytes saved, never
added.

Verification: corpus CIL total must not increase (expected: equal or smaller).

---

## C2 -- Fall-through-jump pass; let AutoInline stop hand-removing its tail jump

TAG: `neutral` -- RISK: medium -- **DONE**

DONE (2026-05-30).  Rather than a whole new pass, extended C1's fall-through-jump
rule in Optimize1 to also handle the cross-block shape: a `jump X` that is the
last statement of a nested block whose enclosing-block successor is `@X`.  With
that in place, AutoInline's bespoke tail-jump removal (the old `optimize-
autoinline.go:886-893`) is redundant and was deleted -- the trailing `jump
endLabel` it used to strip is now dropped by Optimize1 (the in-block case once a
scopeless body merges into the enclosing block, or the cross-block case when the
body keeps its own scope).  Verified: full suite green (all OUTPUT-pinned inline
tests unchanged); before/after CIL on a two-site multi-return inline equal
(592 == 592); new regression `test_cases/test-result-autoinline-crossblock`
pins the cross-block case (which no prior OUTPUT test exercised -- RESULT-only
inline tests cannot detect a surviving redundant jump).

---

Original sketch (kept for context):

`AutoInline` lowers a value-returning inline by turning every `return e` into
`__result = e; jump __end` and appending `@__end` after the inlined body. It
then explicitly deletes the *last* `jump __end` because the label follows it
(`script/optimize-autoinline.go:886-893`); the void path reasons about the same
"falls through to the end label naturally" case
(`script/optimize-autoinline.go:760-772`). `TailRecursion` and the
`ElideDeadLabels` header comment also talk about a "trailing jump ... dropped".

Each site reinvents a narrow fall-through-jump removal. With a single late pass
`ElideFallThroughJumps` that removes a `jump X` whose target `@X` is the next
statement *executed* -- including the cross-block case where the jump is the
last statement of a nested block and `@X` is the enclosing block's next
statement -- those lowering sites can simply emit the jump for every return and
let the late pass clean up. C1 is the in-block subset of this; C2 adds the
cross-block reach that AutoInline currently needs.

Note: AutoInline runs inside loop 1, so either the new pass runs in the loop
(cheap, it is a single targeted walk) or AutoInline keeps its removal and we
only adopt C2 for clarity. Because AutoInline already removes its own tail jump,
C2 is a code-simplification (fewer bespoke jump edits) rather than a size win;
keep it `neutral` and prove with CIL equality.

Recommendation: do C1 first; treat C2 as a follow-up only if C1 lands cleanly.

---

## C3 -- Share constant-`if` folding between Optimize1 and WalkStates/sweep

TAG: `neutral` -- RISK: low-medium -- **DONE**

DONE (2026-05-30). Rather than extract a shared helper (the two bodies diverge:
Optimize1 handles side-effecting constant conditions and unwraps the condition;
sweep only pruned pure ones, interleaved with its reachability walk), the
duplication was *eliminated*: sweep's structural pruning (the `Replace` calls in
its `*If` case, `script/optimize-elide.go`) was removed, leaving its
branch-walking untouched. Optimize1 is now the sole constant-`if` folder.

Why neutral: sweep's pruning only ever removed constant `if`s that Optimize1
also removes, and Optimize1 always runs after the first WalkStates (in the
optimize loop) and folds every constant `if` there; by the final WalkStates no
constant `if` survives the loop, so that run's pruning never fired. The walk
conditions (`!isFalse` / `!isTrue`) are unchanged, so which branches are marked
reachable -- and therefore which functions/states survive elision -- is
identical. Verified: full suite green; targeted reachability/elision cases pass;
explicit before/after on a constant-`if` program with a dead-branch-only
function gives identical output and CIL total (416 == 416), with that function
still elided.

---

Original sketch (kept for context):

Constant-condition `if` folding is implemented twice:

* `Optimize1` (`script/optimize-const.go:377-419`): `if(true)`, `if(false)`,
  with the side-effect-preserving variants.
* The reachability walker `sweep` (`script/optimize-elide.go:195-219`):
  `isFalse(t.Expr)` -> replace with `Else`/empty, `isTrue(t.Expr)` -> replace
  with `Body`, also gated on `!hasSideEffect`.

`WalkStates` is fundamentally a whole-program reachability + dead-function pass;
the `if`-folding embedded in its walker duplicates `Optimize1`. The first
`WalkStates` (`optimize.go:111`) is immediately followed by loop 1, so its
folding is redundant with `Optimize1`. The final `WalkStates`
(`optimize.go:165`) has no `Optimize1` after it, so its folding can be
load-bearing for conditions that turned constant late.

Proposed change: extract one `foldConstIf(*If) bool` helper and call it from
both sites (no behavioural change), removing the duplicated logic. Do **not**
delete the folding from `WalkStates` outright -- the final call may be the only
folder for late-constant conditions; confirm via CIL equality if attempted.

---

## C4 -- Deduplicate block/empty-statement compaction (Optimize1 vs Simplify)

TAG: `neutral` -- RISK: low-medium -- **DONE**

DONE (2026-05-30). Investigation found that Optimize1's single-statement-block
collapse (`script/optimize-const.go`, the `case *Block:` tail) was **dead
code**: it was guarded by `if len(t.yy.scope.Identifiers) >= 0 { break }`, and a
map length is never negative, so the guard always broke before the collapse ran.
It duplicated -- in stale, less-correct form -- the live collapse in `Simplify`.
Removed the dead code; `Simplify` is now the sole owner of single-statement
collapse. Provably neutral (unreachable code cannot affect output); full suite
green, corpus output unchanged.

The empty-statement removal that remains in both passes was left as-is: the
loops drop different placeholder types by design (Optimize1 drops
EmptyStatement/NoStatement and merges scopeless sub-blocks in the same pass;
Simplify drops EmptyStatement/`AStatement{nil}`), reflecting their different
pipeline positions. Factoring out the shared one-liner is not worth the churn.

NEW CANDIDATE -- INVESTIGATED AND REJECTED (2026-05-30): the always-true guard
looked like a typo for `> 0`, which would make Optimize1 collapse single-
statement scopeless blocks inside the loop.  Prototyped and measured: it exposes
no win and actively regresses.  (1) Context fragility: an Init body is typed
*Block and cannot hold a bare statement; Init nodes still exist mid-loop (they
are lowered later by CheckInit), so the collapse panics on `Replace`.  (2) Even
with a parent allow-list, collapsing `{ @L }` into a bare `@L` loop body hides a
soon-to-be-dead continue label from ElideDeadLabels (which only scans Block
statements) -- the label and its enclosing function then survive elision
(test-continue "single-statement while body" regressed: foo no longer elided).
Simplify does this safely only because it runs after both hazards are gone.
Conclusion: leave single-statement collapse to Simplify (as C4 did).  Finding
recorded in the code comment at the collapse site so it is not re-attempted.

---

Original sketch (kept for context):

Three places maintain their own "compact a block's statement list" loop:

* `Optimize1` (`script/optimize-const.go:231-307`): drop `*EmptyStatement` /
  `*NoStatement`, merge a scopeless sub-block, collapse a single-statement
  block.
* `Simplify` (`script/optimize-simplify.go:83-127`): drop `*AStatement{Node:nil}`
  / `*EmptyStatement`, collapse a single-statement block (with the If-specific
  guards).
* `WalkStates`/`Sweep` only *produce* `NoStatement` placeholders, relying on
  the above to remove them.

`Optimize1` runs to fixpoint, so by the time `Simplify` runs almost all empties
are already gone; `Simplify` re-implements removal mainly to clean the empties
*it* creates (for-init/incr emptied to `()`; loop labels lowered via
`appendLabel`). The single-statement-block collapse exists in both with subtly
different guards.

Proposed change: factor the shared compaction (empty-removal + single-statement
collapse, with the If-context guards) into one helper used by both passes.
Output stays identical; one source of truth for block shape.

---

## C5 -- Remove now-dead "restore float type" guards in the fold passes

TAG: `neutral` -- RISK: medium (needs a proof) -- **INVESTIGATED: guards are LIVE, not removed**

DONE (2026-05-30) -- premise was wrong, no guards removed.  Disabling all four
restores and exercising each path empirically corrupted float -> int in every
case (`"6.000000"` -> `"6"`, `"5.000000"` -> `"5"`, vector field `"2.000000"` ->
`"2"`).  They are all live.  The `IntConstant` they restore does NOT come from a
`mathFloat` narrowing of a float-decl init (floatTypeObserved does prevent that);
it comes from legitimate integers in a float context: `float f = 5;`,
`float f = 1+1;`, a float reassigned to an int constant, and vector/quaternion
components (which `mathFloat` *is* allowed to narrow -- floatTypeObserved returns
false there).  They looked dead only because no test exercised the
integer-in-float case (the corpus had only `0.0`-style inits).

Actions taken instead of removal:
  - Fixed the misleading comments (the "Optimize1 converted the float init"
    attribution was wrong) to state the real cause.
  - Added five OUTPUT-only regression cases to
    `test_cases/test-result-float-type-preservation`, one per guard path, so the
    guards can no longer look dead / be silently removed.

Side finding (now FIXED in lslsim): the simulator did not promote an integer
stored into a float slot -- `float c = 5; (string)c` yielded `"5"` instead of
SL's `"5.000000"`.  Fixed in lslsim commit b8d9e26 (add a coerce helper applied
at the five storage/binding boundaries that lacked it).  With the sim fixed,
the five new regression cases are now RESULT-checked (verified in both optimized
and no-optimize modes), not just OUTPUT-checked.

---

Original sketch (kept for context):

`Rewrite`'s `mathFloat` (`script/optimize-math.go:253-316`) narrows a
whole-valued `FloatConstant` to `IntConstant`, but only when
`floatTypeObserved` says it is safe -- and that guard already returns true for a
`float`-typed `VariableDecl` initializer
(`script/optimize-math.go:290-295`), i.e. it will **not** narrow the `0.0` in
`float f = 0.0;`.

Yet `FoldWriteChains` and `FoldGlobalWriteChains` still carry compensating code
to *undo* a narrowing they attribute to "Optimize1"
(`script/optimize-fold.go:55-61`, `:655-660`, and the `toFloat` restores in
`foldGetField`/`foldEvalWrite`). The comments are stale (`mathFloat` lives in
`Rewrite`, not `Optimize1`).

Task: determine which of these restores are still reachable now that `mathFloat`
respects `floatTypeObserved`. The chain passes track a *computed* `currentVal`
through `constEval`, so some restores may guard arithmetic results rather than
the initializer and stay necessary; others (the decl-initializer restore at
`:57-61`) look dead. Remove only the provably-dead ones; keep CIL equal.

---

## C6 -- Deduplicate `x += 1 -> ++x` between mathStmt and mathBinop

TAG: `neutral` -- RISK: low -- **DONE**

DONE (2026-05-30). Extracted `reduceIncDecAssign(n *Binop, allowReadZero bool)`
in `script/optimize-math.go`; both the transform and its Read>0 guard now live
there. `mathStmt` calls it with the `noElide` flag (preserving the no-elide
override); `mathBinop`'s ADD_ASSIGN/SUB_ASSIGN cases collapse to a single
`return reduceIncDecAssign(t, false)`. Pure refactor: full suite green, no
`test_cases` output changed (corpus CIL total unchanged). Existing coverage:
`test-result-optimizer-edge` asserts `G += 1; return G;` -> `++G; return G;`,
which (Rewrite visiting the Binop before its AStatement) exercises the helper
via the mathBinop path.

The `+= 1 -> ++x` / `-= 1 -> --x` strength reduction exists twice in
`script/optimize-math.go`:

* `mathStmt` (`:134-165`) -- statement context, with the `noElide` override.
* `mathBinop` (`:718-751`) -- expression context, gated on `lv.Source.Read > 0`,
  with a comment that it defers the elision-sensitive case to `mathStmt`.

They cover slightly different contexts (statement vs sub-expression), so neither
can simply be deleted, but the transform and its guards can live in one shared
helper called from both, removing the copy-paste and the drift risk between the
two guard conditions.

---

## Noted, but NOT recommended (kept here so they are not re-investigated)

* **Constant-fold call/slice/chain split** (`foldConstCall`, `foldConstSlice`,
  `foldChainListOp` in `optimize-rewrite.go`): the overlap is by design --
  partitioned by argument shape (fully-constant / `*List` literal / `+`-chain).
  Merging them would not reduce output and would raise risk.

* **CompoundExpression unwrapping** (`Optimize1` if/AStatement/Call cases vs
  `Rewrite`'s `unwrapCompound`): looks duplicated but is not -- `Optimize1`
  additionally unwraps a parenthesized `*Binop` in boolean/condition context,
  which `unwrapCompound` deliberately leaves alone. Removing it would lose
  optimization.

* **Two reachability analyses** (`Sweep` in the loop vs `WalkStates` at the
  ends): different scopes (intra-body dead code vs whole-program reachable
  states/functions). Unifying them is high-risk for little gain; only the
  embedded `if`-folding is worth sharing (see C3).

* **Dead-assignment / unused-variable family** (`CheckVars`,
  `ElideUnusedAssignments`, `ElideDeadInits`, `FoldWriteChains`): related but
  genuinely distinct transforms with different enabling pragmas and positions.
  Consolidation here is high-risk; leave as-is.

---

## Suggested order

1. **C1** (small, safe, exposes a real win) -- do first.
2. **C6**, **C4**, **C3** (neutral dedups, one source of truth).
3. **C5** (needs the reachability proof first).
4. **C2** (only after C1, optional).

Each lands as its own commit with a `test_cases/` addition (per project rules)
and a corpus CIL-total check.
