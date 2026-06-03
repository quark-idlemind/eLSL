# CIL cost-model validation (anonymized)

`results.tsv` records the 2026-06-02 validation of the recalibrated CIL cost
model (`script/cilcost.go`) against in-world `autobench` measurements, over 121
functions/events drawn from four real scripts.  Function/event names are
anonymized (`S<script>-<NNN>`); the real-name mapping is in `NAMES.tsv`, which is
gitignored (not checked in) because the source scripts are private.

Columns:
- `anon_id`            anonymized id (script S1-S4, then a per-script index)
- `kind`              fn (function) or ev (event handler, measured as a void fn)
- `real_autobench`    measured Mono bytes (llGetUsedMemory units), +/- margin
- `margin`            autobench error bar
- `model`             script/cilcost.go estimate (current, all fixes applied)
- `lslcomp_codesize`  ground-truth structural CIL code size (clean CIL; excludes
                      Linden-inserted per-call/migration/return-if-else overhead)
- `lslcomp_bodysize`  structural method body size (12 + codesize, 4-aligned)
- `nParams nLocals nCalls nLoops`  AST feature counts

The model is ~7% low on this corpus and uniformly conservative.  See memory
`project-cilcost-calibration` for methodology and the lslcomp instrument.
