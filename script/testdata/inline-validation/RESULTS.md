# Live validation of the auto-inline break-even (2026-08-08)

Method: each program was compiled four ways -- old-model elslc (main,
4bdd12f) with --noopt, with default optimization, and with -P auto-inline,
and new-model elslc (this branch) with -P auto-inline.  Each output's
`default { state_entry() {` was rewritten to `wmain_() {` so the whole
program becomes a function-only fragment, and each fragment was measured
outright with `autobench -1` against the plain base script (5412 bytes,
padding 473, Agni).  Units: llGetUsedMemory bytes.

| program | shape | noopt | opt | old auto-inline | new auto-inline |
|---|---|---|---|---|---|
| P1 | leaf helper, 1 site | 632 | 632 | 484 | 484 |
| P2 | small leaf, 4 sites | 1036 | 1040 | 832 | 832 |
| P3 | ~220-byte leaf, 3 sites | 1048 | 1048 | 1048 (kept) | 1048 (kept) |
| P3F | P3 with $inline forced | 1504 | 1488 | 1488 | 1488 |
| P4 | ~220-byte leaf, 2 sites, callers otherwise call-free | 2164 | 2160 | 2160 (kept) | 1448 (inlined) |
| P5 | param-heavy leaf, 3 sites | 836 | 836 | 564 | 564 |

Decisions: the new model is right in all six.  P3 vs P3F shows the keep
decision is worth 440 bytes (1048 vs 1488).  P4 is the case the branch
exists for: the raw break-even predicts inlining LOSES 62 bytes
(old_cost=382 vs inline_cost=444) and the old model therefore kept the
helper; measured, inlining saves 712.  The caller de-migration credit
(2 x (269 + 74) = 686) turns the prediction to +624, the right side and
within 12% of the measured 712.

Predicted vs measured saving from inlining (new model):

| program | predicted | measured |
|---|---|---|
| P1 | 99 | 148 |
| P2 | 160 | 208 |
| P3 (penalty of forcing) | 229 | 440 |
| P4 (with credit) | 624 | 712 |
| P5 | 161 | 272 |

The magnitudes are systematically conservative, in both directions: good
inlines save 30-40% more than predicted (the definition's unmodeled
once-costs -- name metadata, and for value-returning callees the shared
return machinery), and bad inlines cost about twice the predicted penalty
(the result-temp and block overhead of expanding a value-returning body
exceeds InlineCodeSize).  Both residuals push the two sides of the
break-even APART, so decisions are robust even where magnitudes are not.

The parameter-access recalibration was confirmed exactly:
`foo_000(integer p){ integer x; x = p + p + p; }` measures 65 a copy;
the recalibrated model says 65, the old model said 57.  See the new case
in cilcost_calib_test.go and the atoms in testdata/autobench-atoms.json.

## Round 2: the N-sweep and cascade (same day, later)

The first round never varied the call count to the flip point or crossed
an inlining level, so a second round did both (sweep/ has the programs).

**N-sweep.**  A six-statement leaf helper (one local, integer return),
N call sites summed inside one llOwnerSay in state_entry, measured both
ways at every N:

| N | inlined | kept | winner |
|---|---|---|---|
| 1 | 692 | 752 | inline |
| 2 | 912 | 820 | keep |
| 3 | 1124 | 940 | keep |
| 4 | 1344 | 1048 | keep |
| 5 | 1560 | 1164 | keep |
| 6 | 1776 | 1288 | keep |
| 7 | 1992 | 1412 | keep |
| 8 | 2212 | 1540 | keep |

The measured flip is at N=2.  The model flipped at N=4, wrongly inlining
N=2 and N=3 for a measured loss of ~100 and ~200 bytes.  The slopes give
the mechanism: inlined copies grow the script by ~217 each against a
modelled 89, and the missing ~110 is the migrating DESTINATION frame --
state_entry migrates, so the copy's local and its result temp each cost
~37 of migration state there, a charge the model applied only when the
CALLEE migrated.  shouldAutoInline now prices copy slots (locals, result
temp, and argument temps for side-effecting or written-parameter
arguments) per call site whose destination still migrates after
inlining; with that the model's flip lands at 2, matching measurement at
every N.  The kept side's ~120/site slope (against call base 61) is the
call-spill cost of summing call results -- real, unmodelled at the site,
and one of the offsetting residuals left alone.

**Cascade.**  g (the same six-statement leaf) called twice by m, m
called three times by state_entry, all four spellings measured:

| spelling | bytes |
|---|---|
| keep both | 1504 |
| force-inline both | 1960 |
| inline m, keep g | 1268 |
| inline g into m, keep m (auto's choice) | 1072-1096 |

Auto picks the best spelling: g inlines into m (2 sites), m's grown body
then fails its own re-check and stays.  The Phase-3 re-check and the
effectiveCopies cascade accounting both behave as designed.

**Chain.**  a -> b -> c, one site each: auto collapses all three levels,
512 bytes against 1644 kept -- three definitions and two migration bases
removed.

Regression tests: TestAutoInlineFlipPoint pins the sweep flip at 2;
test-inline-migrated-locals pins the argument-temp charge; the two
adversarial goldens were regenerated for the (now correct) keep
decisions their helpers get under the destination slot charge.

## Round 3: merge-vars composed with inlining

MergeVars (opt-in, #pragma merge-vars) merges same-type locals in
sibling scopes -- which is exactly what inlined copies' block locals
are -- and runs after AutoInline in the optimize fixpoint, so the two
passes do compose.  Measured, forced-inline spellings with and without
the pragma:

| program | kept | inlined | inlined + merge-vars |
|---|---|---|---|
| H4: 4-local leaf, 3 sites | 908 | 1396 | 1080 |
| N2 | 820 | 912 | 868 |
| N4 | 1048 | 1344 | 1200 |
| N8 | 1540 | 2212 | 1860 |

Merging recovers ~39-48 bytes per merged slot (H4's 316 is the eight
collapsed slots at ~37 plus declarations plus slot indexes staying in
the short encodings).  It flips no decision in these shapes: the result
temps are declared in the destination's own scope, which MergeVars does
not merge, and the remaining body duplication keeps the kept form ahead
from two sites even with every block local shared.

The break-even now knows the difference: with the pragma set,
autoCallerAccounting charges body locals once per destination instead
of per site (TestAutoInlineMergeVarsCharge pins both charges).
