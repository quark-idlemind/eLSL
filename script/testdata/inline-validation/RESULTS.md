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
