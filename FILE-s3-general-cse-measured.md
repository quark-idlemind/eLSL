NEW -- general-call CSE pays at N=2, not N=5 or N=11; the measurements and the
corpus census [[S3]] was waiting for, and the reason it is still not built

Measured live 2026-08-06 (see the heap-model entry for the raw tables).  What
one eliminated call site is worth, in `llGetUsedMemory` bytes, against a cached
local read:

    nullary builtin  llGetOwner()      36 bytes    break-even N = 1.8
    1-arg user fn    g_0(1)            61 bytes    break-even N = 1.7

The temp costs about 64 (one call site kept, plus the local's declaration and
its 40-byte migration).  Both break-evens are under 2, so **every group of two
or more identical invariant calls in one basic block pays**, and the pass S3 asks
for is worth having.  The models that said otherwise (1.6 on IL, 5 and 11 on
lslsize heap) all omit the per-call-site term; that is the whole disagreement.

## Corpus census

Groups of syntactically identical calls to a `NoSideEffect` callee inside one
basic block, over 1227 corpus files with the corpus's own pragmas, counted on
the OPTIMIZED tree (so `CSENullaryBuiltins` has already collapsed what it takes):

    N \ args       0     1     2     3     4      total
      2          227   348   549   402    13      1539
      3           10    14   187    41    13       265
      4            3     6    20     2     0        31
      5            6     2     4     5     0        17
      6+           0     0    40    21     0        61

Dropping nullary groups (already covered) and callees that are pure but NOT
invariant across a block -- `llGetTime`, `llGetPos`, `llLinksetDataRead`,
`llFrand` and friends -- leaves **1615 groups and 2336 removable call sites**.
The callees are dominated by exactly what you would hope: `llList2String` 444,
`llGetSubString` 299, `llFabs` 208, `llList2Integer` 188, `llParseString2List`
90.

At the measured rates that is roughly **39,000 bytes, about 0.5% of corpus
heap** -- larger than `MergeVars` (0.44%) and about what all four opt-in pragmas
are worth together.  Treat it as an upper bound: it does not yet apply
args-unwritten-between-uses or no-intervening-non-pure-call, and both will cut
it.  Even halved it is the biggest unclaimed lever after method-frame overhead.

## Why it is not built yet

S3 specifies the gate as `saved > localMigCost(type)`.  `saved` has to come from
a cost model, and every cost model in the tree computes it without a
per-call-site term -- which is 36 of the 36, or 61 of the 61.  Building the pass
now means gating it on a number measured to be 2.4x wrong in the direction that
makes it fire too rarely, and then having to re-tune it after the model is
fixed, with the corpus baseline moving underneath.  Fix the model first
([[C57]] and the heap-model entry), then build this against a gate that has been
calibrated in world.

The other reason is the shape of the correctness work, which is larger than the
entry implies:

  - The existing `idempotentBuiltins` whitelist means "pure AND invariant", and
    is nullary-only.  Extending it needs a per-builtin judgement of
    determinism for callees WITH arguments -- `NoSideEffect` does not imply it
    (`llFrand` is pure and not deterministic; `llGetTime` is pure and not
    invariant).  `reference_linksetdata_cse` records why widening this
    particular whitelist is dangerous.
  - Arguments unwritten between uses has to see through calls, because a callee
    can write a global that an argument reads.
  - The intervening-call rule has to be about what the CACHED callee reads, not
    just about purity of what sits between.

## Recommended sequence

  1. Add a per-call-site term to the heap model and recalibrate in world.
  2. Re-run the S9 sweep; several small passes will change sign, not just CSE.
  3. Build general CSE, gated on the recalibrated model, with the whitelist
     grown one callee at a time and a corpus diff behind each.
